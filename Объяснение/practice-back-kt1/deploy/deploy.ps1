# РАЗВЁРТЫВАНИЕ КЛАСТЕРА одной командой: .\deploy\deploy.ps1
# Что делает: создаёт ВМ (если их нет) → собирает программы → ставит контроллер и агента на vm1
# → ставит агентов на остальные ноды (по умолчанию vm2).
# vm3 сюда специально НЕ входит — её вводим в работу во время демонстрации (add-node.ps1).
param(
    # Список нод с агентами. Можно так: .\deploy\deploy.ps1 -Nodes vm2,vm3
    [string[]]$Nodes = @("vm2")
)
. (Join-Path $PSScriptRoot "common.ps1")

# 1. Создать недостающие ВМ. .list.name — имена уже существующих ВМ.
$existingVms = (multipass list --format json | ConvertFrom-Json).list.name
foreach ($vmName in @($ControllerVm) + $Nodes) {
    if ($existingVms -notcontains $vmName) {
        New-Vm $vmName
    }
}

# 2. Собрать программы под Linux и сложить посылку.
Build-Package

# 3. Объявленные хосты для controller.json: локальный агент vm1 + агенты нод.
$controllerIp = Get-VmIp $ControllerVm
$declaredHosts = @("127.0.0.1:9000")   # агент на той же машине, что и контроллер
foreach ($node in $Nodes) {
    $declaredHosts += "$(Get-VmIp $node):9000"
}
Write-ControllerConfig $declaredHosts

# 4. vm1: контроллер + агент (агенту говорим, что контроллер на 127.0.0.1).
Send-Package $ControllerVm
multipass exec $ControllerVm -- bash -c "cd /home/ubuntu/cluster-package && sudo bash install-controller.sh && sudo bash install-agent.sh 127.0.0.1"

# 5. Ноды: только агент, указываем IP контроллера.
foreach ($node in $Nodes) {
    Install-Agent $node $controllerIp
}

Write-Host ""
Write-Host "Кластер развёрнут."
Write-Host "Состояние кластера: http://${controllerIp}:8080/status"
Write-Host "API клуба:          http://${controllerIp}:8080/api/club/tariffs"
