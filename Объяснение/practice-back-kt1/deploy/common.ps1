# Общие функции для скриптов развёртывания на Windows (deploy.ps1, add-node.ps1, demo\*.ps1).
# Подключается строкой `. (Join-Path $PSScriptRoot "common.ps1")` — точка в начале значит
# «выполнить в моей области видимости», после этого функции отсюда доступны в вызывающем скрипте.

# Папка проекта = родитель папки deploy. $PSScriptRoot — папка, где лежит этот скрипт.
$ProjectDirectory = Split-Path $PSScriptRoot -Parent
# Временная папка «посылки» для ВМ. Во %TEMP%, потому что multipass плохо копирует
# из путей с русскими буквами, а путь проекта как раз русский.
$PackageDirectory = Join-Path $env:TEMP "cluster-package"
# Имя ВМ с контроллером.
$ControllerVm = "vm1"

# Get-VmIp — узнать IP ВМ. multipass info выдаёт JSON, из него берём первый IPv4.
# IP в Hyper-V Default Switch может меняться после перезапуска ВМ/ПК — поэтому
# мы НИГДЕ не храним IP в файлах, а каждый раз спрашиваем у multipass.
function Get-VmIp([string]$VmName) {
    $info = multipass info $VmName --format json | ConvertFrom-Json
    return $info.info.$VmName.ipv4[0]
}

# New-Vm — создать ВМ: Ubuntu 24.04, 1 ядро, 1 ГБ памяти, 5 ГБ диска.
# --timeout 120: у ВМ в нашей сети нет интернета, cloud-init бесконечно пытается обновить пакеты,
# и launch ждал бы его вечно. Через 2 минуты launch сдаётся, но ВМ уже работает и принимает команды.
function New-Vm([string]$VmName) {
    Write-Host "Создаю ВМ $VmName..."
    multipass launch 24.04 --name $VmName --cpus 1 --memory 1G --disk 5G --timeout 120
}

# Build-Package — собрать программы и сложить «посылку» для ВМ.
function Build-Package {
    Write-Host "Собираю программы под Linux..."
    $binDirectory = Join-Path $ProjectDirectory "bin"
    # КРОСС-КОМПИЛЯЦИЯ: собираем на Windows программу для Linux.
    # GOOS — целевая ОС, GOARCH — процессор, CGO_ENABLED=0 — без C-библиотек,
    # тогда бинарник полностью самостоятельный и запустится на любом Linux.
    $env:GOOS = "linux"
    $env:GOARCH = "amd64"
    $env:CGO_ENABLED = "0"
    Push-Location $ProjectDirectory   # перейти в папку проекта (Pop-Location вернёт обратно)
    foreach ($program in @("controller", "agent", "club", "crowd")) {
        go build -o (Join-Path $binDirectory $program) "./cmd/$program"
        # $LASTEXITCODE — код завершения последней программы; не 0 = ошибка сборки.
        if ($LASTEXITCODE -ne 0) { throw "не удалось собрать $program" }
    }
    # crowd ещё и под Windows — нагрузку шлём с нашего ПК.
    $env:GOOS = "windows"
    go build -o (Join-Path $binDirectory "crowd.exe") "./cmd/crowd"
    Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED
    Pop-Location

    # Собираем посылку заново с нуля.
    if (Test-Path $PackageDirectory) { Remove-Item -Recurse -Force $PackageDirectory }
    New-Item -ItemType Directory -Path (Join-Path $PackageDirectory "services") | Out-Null
    foreach ($program in @("controller", "agent", "club")) {
        Copy-Item (Join-Path $binDirectory $program) $PackageDirectory
    }
    Copy-Item (Join-Path $ProjectDirectory "services\*.json") (Join-Path $PackageDirectory "services")
    Copy-Item (Join-Path $PSScriptRoot "install-*.sh") $PackageDirectory
    Copy-Item (Join-Path $PSScriptRoot "systemd\*.service") $PackageDirectory
}

# Write-ControllerConfig — сгенерировать controller.json с ОБЪЯВЛЕННЫМИ хостами (их IP известны только сейчас).
function Write-ControllerConfig([string[]]$DeclaredHosts) {
    # [ordered] — сохранить порядок полей в JSON, чтобы файл было удобно читать.
    $config = [ordered]@{
        listenAddress            = ":8080"
        servicesDirectory        = "services"
        artifactsDirectory       = "artifacts"
        hosts                    = $DeclaredHosts
        checkIntervalSeconds     = 2
        autoscaleIntervalSeconds = 5
    }
    # -Encoding ascii — без BOM (Go-шный json.Unmarshal не любит BOM в начале файла).
    $config | ConvertTo-Json | Set-Content (Join-Path $PackageDirectory "controller.json") -Encoding ascii
}

# Send-Package — скопировать посылку на ВМ (multipass transfer работает через SSH).
function Send-Package([string]$VmName) {
    Write-Host "Копирую файлы на $VmName..."
    # Сначала удалить старую посылку, иначе transfer положит папку внутрь существующей.
    multipass exec $VmName -- rm -rf /home/ubuntu/cluster-package
    multipass transfer --recursive $PackageDirectory "${VmName}:/home/ubuntu/"
}

# Install-Agent — скопировать посылку и запустить установку агента на ВМ.
function Install-Agent([string]$VmName, [string]$ControllerIp) {
    Send-Package $VmName
    multipass exec $VmName -- bash -c "cd /home/ubuntu/cluster-package && sudo bash install-agent.sh $ControllerIp"
}
