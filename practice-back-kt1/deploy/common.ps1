$ProjectDirectory = Split-Path $PSScriptRoot -Parent
$PackageDirectory = Join-Path $env:TEMP "cluster-package"
$ControllerVm = "vm1"

function Get-VmIp([string]$VmName) {
    $info = multipass info $VmName --format json | ConvertFrom-Json
    return $info.info.$VmName.ipv4[0]
}

function New-Vm([string]$VmName) {
    Write-Host "Создаю ВМ $VmName..."
    multipass launch 24.04 --name $VmName --cpus 1 --memory 1G --disk 5G --timeout 120
}

function Build-Package {
    Write-Host "Собираю программы под Linux..."
    $binDirectory = Join-Path $ProjectDirectory "bin"
    $env:GOOS = "linux"
    $env:GOARCH = "amd64"
    $env:CGO_ENABLED = "0"
    Push-Location $ProjectDirectory
    foreach ($program in @("controller", "agent", "club", "crowd")) {
        go build -o (Join-Path $binDirectory $program) "./cmd/$program"
        if ($LASTEXITCODE -ne 0) { throw "не удалось собрать $program" }
    }
    $env:GOOS = "windows"
    go build -o (Join-Path $binDirectory "crowd.exe") "./cmd/crowd"
    Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED
    Pop-Location

    if (Test-Path $PackageDirectory) { Remove-Item -Recurse -Force $PackageDirectory }
    New-Item -ItemType Directory -Path (Join-Path $PackageDirectory "services") | Out-Null
    foreach ($program in @("controller", "agent", "club")) {
        Copy-Item (Join-Path $binDirectory $program) $PackageDirectory
    }
    Copy-Item (Join-Path $ProjectDirectory "services\*.json") (Join-Path $PackageDirectory "services")
    Copy-Item (Join-Path $PSScriptRoot "install-*.sh") $PackageDirectory
    Copy-Item (Join-Path $PSScriptRoot "systemd\*.service") $PackageDirectory
}

function Write-ControllerConfig([string[]]$DeclaredHosts) {
    $config = [ordered]@{
        listenAddress            = ":8080"
        servicesDirectory        = "services"
        artifactsDirectory       = "artifacts"
        hosts                    = $DeclaredHosts
        checkIntervalSeconds     = 2
        autoscaleIntervalSeconds = 5
    }
    $config | ConvertTo-Json | Set-Content (Join-Path $PackageDirectory "controller.json") -Encoding ascii
}

function Send-Package([string]$VmName) {
    Write-Host "Копирую файлы на $VmName..."
    multipass exec $VmName -- rm -rf /home/ubuntu/cluster-package
    multipass transfer --recursive $PackageDirectory "${VmName}:/home/ubuntu/"
}

function Install-Agent([string]$VmName, [string]$ControllerIp) {
    Send-Package $VmName
    multipass exec $VmName -- bash -c "cd /home/ubuntu/cluster-package && sudo bash install-agent.sh $ControllerIp"
}
