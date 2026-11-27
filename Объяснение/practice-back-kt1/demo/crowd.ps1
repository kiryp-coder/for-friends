# «ТОЛПА В КЛУБЕ» — нагрузка для демонстрации автомасштабирования:
# .\demo\crowd.ps1 -RequestsPerSecond 150 -Seconds 25
# Запускает bin\crowd.exe (собран из cmd/crowd) и шлёт запросы расчёта цены через контроллер.
param(
    [int]$RequestsPerSecond = 120,
    [int]$Seconds = 40,
    [string]$ControllerIp = ""
)
. (Join-Path $PSScriptRoot "..\deploy\common.ps1")

if ($ControllerIp -eq "") {
    $ControllerIp = Get-VmIp $ControllerVm
}

$crowdProgram = Join-Path $ProjectDirectory "bin\crowd.exe"
# & — «запустить программу по пути из переменной».
& $crowdProgram -url "http://${ControllerIp}:8080/api/club/price?zone=vip&hours=3" -rps $RequestsPerSecond -seconds $Seconds
