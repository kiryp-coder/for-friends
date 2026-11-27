param(
    [Parameter(Mandatory = $true)]
    [int]$Replicas,
    [string]$Service = "club",
    [string]$ControllerIp = ""
)
. (Join-Path $PSScriptRoot "..\deploy\common.ps1")

if ($ControllerIp -eq "") {
    $ControllerIp = Get-VmIp $ControllerVm
}

$body = @{ replicas = $Replicas } | ConvertTo-Json
Invoke-RestMethod -Method Post -Uri "http://${ControllerIp}:8080/services/$Service/scale" -Body $body -ContentType "application/json"
