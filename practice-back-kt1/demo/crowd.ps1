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
& $crowdProgram -url "http://${ControllerIp}:8080/api/club/price?zone=vip&hours=3" -rps $RequestsPerSecond -seconds $Seconds
