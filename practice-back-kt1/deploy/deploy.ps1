param(
    [string[]]$Nodes = @("vm2")
)
. (Join-Path $PSScriptRoot "common.ps1")

$existingVms = (multipass list --format json | ConvertFrom-Json).list.name
foreach ($vmName in @($ControllerVm) + $Nodes) {
    if ($existingVms -notcontains $vmName) {
        New-Vm $vmName
    }
}

Build-Package

$controllerIp = Get-VmIp $ControllerVm
$declaredHosts = @("127.0.0.1:9000")
foreach ($node in $Nodes) {
    $declaredHosts += "$(Get-VmIp $node):9000"
}
Write-ControllerConfig $declaredHosts

Send-Package $ControllerVm
multipass exec $ControllerVm -- bash -c "cd /home/ubuntu/cluster-package && sudo bash install-controller.sh && sudo bash install-agent.sh 127.0.0.1"

foreach ($node in $Nodes) {
    Install-Agent $node $controllerIp
}

Write-Host ""
Write-Host "Кластер развёрнут."
Write-Host "Состояние кластера: http://${controllerIp}:8080/status"
Write-Host "API клуба:          http://${controllerIp}:8080/api/club/tariffs"
