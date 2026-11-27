# СКРИПТ-РЕПЕТИЦИЯ ДЕМОНСТРАЦИИ. Запуск: .\demoehearsal.ps1  (с -NoPause — без пауз, для отчёта)
# Идёт по всем сценариям задания по порядку. Перед каждым шагом печатает, ЧТО ГОВОРИТЬ
# преподавателю, и ждёт Enter. После шага показывает сжатую карту состояния кластера
# (тот же /status, но в виде таблички): сервисы, хосты, реплики, последние события.
# Show-Step  — заголовок шага + текст «говорим» + пауза.
# Show-Status — GET /status и печать в читаемом виде.
# Set-Replicas — POST /services/club/scale {"replicas": N}.

param(
    [switch]$NoPause
)
. (Join-Path $PSScriptRoot "..\deploy\common.ps1")

$controllerIp = Get-VmIp $ControllerVm
$controllerUrl = "http://${controllerIp}:8080"

function Show-Step([string]$Title, [string]$WhatToSay) {
    Write-Host ""
    Write-Host "==================================================================" -ForegroundColor Cyan
    Write-Host " $Title" -ForegroundColor Cyan
    Write-Host "==================================================================" -ForegroundColor Cyan
    Write-Host "ГОВОРИМ: $WhatToSay" -ForegroundColor Yellow
    if (-not $NoPause) {
        Read-Host "Нажми Enter, чтобы выполнить шаг" | Out-Null
    }
}

function Show-Command([string]$CommandText) {
    Write-Host "> $CommandText" -ForegroundColor Green
}

function Show-Status([int]$EventsCount = 5) {
    $status = Invoke-RestMethod "$controllerUrl/status"
    foreach ($service in $status.services) {
        Write-Host ("Сервис {0}: нужно {1} (база {2} + под нагрузку {3}), работает {4}, здоровых {5}, запросов/с {6}" -f `
            $service.name, $service.desiredReplicas, $service.baseReplicas, $service.extraReplicasForLoad, `
            $service.runningReplicas, $service.healthyReplicas, $service.requestsPerSecond)
    }
    foreach ($statusHost in $status.hosts) {
        Write-Host ("Хост {0,-5} {1,-22} {2,-5} реплик: {3}" -f $statusHost.name, $statusHost.address, $statusHost.state, $statusHost.replicas)
    }
    foreach ($replica in $status.replicas) {
        Write-Host ("  {0,-13} {1,-5} {2,-22} {3,-9} работает {4}" -f $replica.id, $replica.host, $replica.address, $replica.state, $replica.uptime)
    }
    Write-Host "Последние события:"
    foreach ($clusterEvent in ($status.events | Select-Object -First $EventsCount)) {
        Write-Host ("  {0} {1}" -f $clusterEvent.time, $clusterEvent.message)
    }
}

function Set-Replicas([int]$Count) {
    Show-Command "POST $controllerUrl/services/club/scale {`"replicas`": $Count}"
    $body = @{ replicas = $Count } | ConvertTo-Json
    Invoke-RestMethod -Method Post -Uri "$controllerUrl/services/club/scale" -Body $body -ContentType "application/json" | Out-Null
}

Show-Step "1. Кластер стартует в штатном режиме (3 реплики по умолчанию)" `
    "Контроллер сам нашёл агентов на объявленных хостах и поднял 3 реплики из конфига services/club.json, распределив их по хостам."
Show-Command "GET $controllerUrl/status"
Show-Status

Show-Step "2. Запрос к API клуба через контроллер (прокси + балансировщик)" `
    "Клиент знает только адрес контроллера. Каждый следующий запрос попадает в следующую реплику по кругу — видно по replicaId."
for ($requestNumber = 1; $requestNumber -le 4; $requestNumber++) {
    Show-Command "GET $controllerUrl/api/club/price?zone=vip&hours=5"
    $answer = Invoke-RestMethod "$controllerUrl/api/club/price?zone=vip&hours=5"
    Write-Host ("  ответила {0} на {1}: итого {2} руб. (скидка {3}%)" -f $answer.replicaId, $answer.host, $answer.data.total, $answer.data.discountPercent)
}

Show-Step "3. Прямой доступ к сервисам извне закрыт" `
    "Агенты и реплики закрыты firewall'ом ufw — снаружи открыт только порт 8080 контроллера."
$vm2Ip = Get-VmIp "vm2"
Show-Command "GET http://${vm2Ip}:9000/replicas  (агент на vm2 напрямую)"
try {
    Invoke-RestMethod "http://${vm2Ip}:9000/replicas" -TimeoutSec 3 | Out-Null
    Write-Host "  ответил — firewall НЕ работает!" -ForegroundColor Red
}
catch {
    Write-Host "  нет ответа (таймаут) — доступ закрыт" -ForegroundColor Green
}

Show-Step "4. СК принимает запрос на увеличение числа реплик (3 -> 5)" `
    "Меняем желаемое состояние, контроллер сам доводит кластер до него и ставит новые реплики на менее загруженные хосты."
Set-Replicas 5
Start-Sleep -Seconds 6
Show-Status

Show-Step "5. СК принимает запрос на уменьшение числа реплик (5 -> 2)" `
    "Лишние реплики удаляются с самых загруженных хостов."
Set-Replicas 2
Start-Sleep -Seconds 6
Show-Status

Show-Step "6. Реплика останавливается, кластер поднимает замену" `
    "Убиваем процесс реплики на vm2. Агент замечает, что процесс завершился, контроллер видит это в /status и запускает новую реплику."
Show-Command 'multipass exec vm2 -- sudo pkill -n -f "[a]rtifacts/club"'
multipass exec vm2 -- sudo pkill -n -f '[a]rtifacts/club'
Start-Sleep -Seconds 5
Show-Status 4

Show-Step "7. Хост с агентом останавливается" `
    "Выключаем ВМ vm2 целиком. Контроллер не может достучаться до агента, помечает хост как down и поднимает потерянные реплики на живых хостах."
Show-Command "multipass stop vm2"
multipass stop vm2
Start-Sleep -Seconds 6
Show-Status 5

Show-Step "8. Хост возвращается" `
    "Включаем vm2. Агент стартует сам через systemd, контроллер видит хост снова и выравнивает реплики между хостами."
Show-Command "multipass start vm2"
multipass start vm2
Start-Sleep -Seconds 12
Show-Status 5

Show-Step "9. Вводим в работу новый хост vm3 и увеличиваем число реплик до 6" `
    "Ставим агента на новую ВМ. Агент сам регистрируется у контроллера, и новые реплики поднимаются на новой ноде."
Show-Command ".\deploy\add-node.ps1 -Name vm3"
& (Join-Path $PSScriptRoot "..\deploy\add-node.ps1") -Name vm3
Start-Sleep -Seconds 12
Set-Replicas 6
Start-Sleep -Seconds 8
Show-Status 8

Show-Step "10. Рост нагрузки — автоматическое увеличение реплик" `
    "Пятница вечер, в клуб пришла толпа: 150 запросов в секунду. Когда на одну реплику больше 15 запросов/с, контроллер добавляет реплики."
Show-Command ".\demo\crowd.ps1 -RequestsPerSecond 150 -Seconds 25"
& (Join-Path $PSScriptRoot "crowd.ps1") -RequestsPerSecond 150 -Seconds 25 -ControllerIp $controllerIp | Select-Object -Last 3
Show-Status 6

Show-Step "11. Нагрузка упала — лишние реплики убираются" `
    "Толпа ушла. Нагрузка ниже 5 запросов/с на реплику — контроллер по одной убирает добавленные реплики, но не ниже базового числа 6."
Start-Sleep -Seconds 30
Show-Status 6

Write-Host ""
Write-Host "Демонстрация закончена." -ForegroundColor Cyan
