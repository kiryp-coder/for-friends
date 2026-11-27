param(
    [Parameter(Mandatory = $true)]
    [string]$Name
)
. (Join-Path $PSScriptRoot "common.ps1")

$existingVms = (multipass list --format json | ConvertFrom-Json).list.name
if ($existingVms -notcontains $Name) {
    New-Vm $Name
}

if (-not (Test-Path (Join-Path $PackageDirectory "agent"))) {
    Build-Package
}

$controllerIp = Get-VmIp $ControllerVm
Install-Agent $Name $controllerIp

Write-Host ""
Write-Host "Хост $Name ($(Get-VmIp $Name)) введён в работу, агент сам зарегистрируется у контроллера."
