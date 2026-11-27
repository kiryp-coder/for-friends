param(
    [string]$ControllerIp = ""
)
. (Join-Path $PSScriptRoot "..\deploy\common.ps1")

if ($ControllerIp -eq "") {
    $ControllerIp = Get-VmIp $ControllerVm
}
$statusUrl = "http://${ControllerIp}:8080/status"

while ($true) {
    try {
        $status = Invoke-RestMethod $statusUrl -TimeoutSec 2
    }
    catch {
        Clear-Host
        Write-Host "Контроллер $statusUrl недоступен"
        Start-Sleep -Seconds 2
        continue
    }

    Clear-Host
    Write-Host "Карта состояния кластера ($statusUrl), $(Get-Date -Format 'HH:mm:ss')"
    Write-Host ""
    Write-Host "СЕРВИСЫ"
    $status.services | Format-Table name, baseReplicas, extraReplicasForLoad, desiredReplicas, healthyReplicas, requestsPerSecond -AutoSize | Out-String | Write-Host
    Write-Host "ХОСТЫ"
    $status.hosts | Format-Table name, address, state, replicas -AutoSize | Out-String | Write-Host
    Write-Host "РЕПЛИКИ"
    $status.replicas | Format-Table id, host, address, state, uptime -AutoSize | Out-String | Write-Host
    Write-Host "ПОСЛЕДНИЕ СОБЫТИЯ"
    $status.events | Select-Object -First 10 | Format-Table time, message -AutoSize -Wrap | Out-String | Write-Host

    Start-Sleep -Seconds 2
}
