# ВВОД В РАБОТУ НОВОГО ХОСТА: .\deploy\add-node.ps1 -Name vm3
# Создаёт ВМ (если нет) и ставит на неё только агента. Больше ничего делать не нужно:
# агент сам зарегистрируется у контроллера (POST /hosts/register), а контроллер сам
# поставит на новый хост реплики (балансировка) и агент сам скачает бинарник клуба.
param(
    # Mandatory — без -Name скрипт не запустится и спросит имя.
    [Parameter(Mandatory = $true)]
    [string]$Name
)
. (Join-Path $PSScriptRoot "common.ps1")

$existingVms = (multipass list --format json | ConvertFrom-Json).list.name
if ($existingVms -notcontains $Name) {
    New-Vm $Name
}

# Если посылки ещё нет (например, после перезагрузки ПК очистился %TEMP%) — собрать.
if (-not (Test-Path (Join-Path $PackageDirectory "agent"))) {
    Build-Package
}

$controllerIp = Get-VmIp $ControllerVm
Install-Agent $Name $controllerIp

Write-Host ""
Write-Host "Хост $Name ($(Get-VmIp $Name)) введён в работу, агент сам зарегистрируется у контроллера."
