# ИЗМЕНИТЬ ЧИСЛО РЕПЛИК: .\demo\scale.ps1 -Replicas 5
# Отправляет POST /services/club/scale {"replicas": 5} — это «запрос к СК на увеличение/уменьшение».
# Обработчик — handleScale в cmd/controller/api.go.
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

# @{ replicas = 5 } | ConvertTo-Json → {"replicas": 5}
$body = @{ replicas = $Replicas } | ConvertTo-Json
Invoke-RestMethod -Method Post -Uri "http://${ControllerIp}:8080/services/$Service/scale" -Body $body -ContentType "application/json"
