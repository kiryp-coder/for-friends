# ЖИВАЯ КАРТА СОСТОЯНИЯ КЛАСТЕРА. Запуск в отдельном окне: .\demo\watch-status.ps1
# Каждые 2 секунды запрашивает GET /status у контроллера и рисует таблички.
# На защите держи это окно открытым рядом — все изменения видно «вживую».
param(
    # Можно указать IP вручную; по умолчанию узнаём IP vm1 через multipass.
    [string]$ControllerIp = ""
)
# Подключаем общие функции (Get-VmIp, $ControllerVm).
. (Join-Path $PSScriptRoot "..\deploy\common.ps1")

if ($ControllerIp -eq "") {
    $ControllerIp = Get-VmIp $ControllerVm
}
$statusUrl = "http://${ControllerIp}:8080/status"

while ($true) {
    try {
        # Invoke-RestMethod сам разбирает JSON в объекты PowerShell.
        $status = Invoke-RestMethod $statusUrl -TimeoutSec 2
    }
    catch {
        # Контроллер недоступен (vm1 выключена / служба упала) — пишем и пробуем снова.
        Clear-Host
        Write-Host "Контроллер $statusUrl недоступен"
        Start-Sleep -Seconds 2
        continue
    }

    Clear-Host
    Write-Host "Карта состояния кластера ($statusUrl), $(Get-Date -Format 'HH:mm:ss')"
    Write-Host ""
    Write-Host "СЕРВИСЫ"
    # Format-Table — вывести выбранные поля таблицей. Out-String | Write-Host — чтобы таблица
    # напечаталась сразу, а не в конце.
    $status.services | Format-Table name, baseReplicas, extraReplicasForLoad, desiredReplicas, healthyReplicas, requestsPerSecond -AutoSize | Out-String | Write-Host
    Write-Host "ХОСТЫ"
    $status.hosts | Format-Table name, address, state, replicas -AutoSize | Out-String | Write-Host
    Write-Host "РЕПЛИКИ"
    $status.replicas | Format-Table id, host, address, state, uptime -AutoSize | Out-String | Write-Host
    Write-Host "ПОСЛЕДНИЕ СОБЫТИЯ"
    $status.events | Select-Object -First 10 | Format-Table time, message -AutoSize -Wrap | Out-String | Write-Host

    Start-Sleep -Seconds 2
}
