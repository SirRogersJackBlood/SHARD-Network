# Install and enroll a SHARD node on Windows, then start it at every logon.
#   Run from an elevated PowerShell (enrollment needs administrator rights):
#   powershell -ExecutionPolicy Bypass -File install-node.ps1 -Verifier URL -Operator 0x... [-Name NAME]
# The node itself runs without elevation, as you, because its attestation key lives in your key store.
param(
    [Parameter(Mandatory)] [string] $Verifier,
    [Parameter(Mandatory)] [string] $Operator,
    [string] $Name = ''
)
$ErrorActionPreference = 'Stop'
$admin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole(
    [Security.Principal.WindowsBuiltInRole]::Administrator)
if (-not $admin) { throw 'Run this from an elevated PowerShell ("Run as administrator").' }

$src = Join-Path $PSScriptRoot 'shard-node.exe'
if (-not (Test-Path $src)) { $src = Join-Path (Split-Path $PSScriptRoot) 'shard-node.exe' }
$bin = Join-Path $env:LOCALAPPDATA 'SHARD\node\bin'
New-Item -ItemType Directory -Force $bin | Out-Null
Copy-Item $src (Join-Path $bin 'shard-node.exe') -Force
$exe = Join-Path $bin 'shard-node.exe'

$state = Join-Path $env:LOCALAPPDATA 'SHARD\node\state.json'
if (-not (Test-Path $state)) {
    & $exe enroll -verifier $Verifier -operator $Operator -name $Name
    if ($LASTEXITCODE -ne 0) { throw 'Enrollment failed; see the messages above.' }
}

$user = "$env:USERDOMAIN\$env:USERNAME"
$action = New-ScheduledTaskAction -Execute $exe -Argument 'run'
$trigger = New-ScheduledTaskTrigger -AtLogOn -User $user
$settings = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries `
    -RestartCount 999 -RestartInterval (New-TimeSpan -Minutes 1) -ExecutionTimeLimit ([TimeSpan]::Zero)
$principal = New-ScheduledTaskPrincipal -UserId $user -LogonType Interactive -RunLevel Limited
Register-ScheduledTask -TaskName 'SHARD node' -Action $action -Trigger $trigger -Settings $settings `
    -Principal $principal -Description 'Answers one TPM challenge per SHARD epoch.' -Force | Out-Null
Start-ScheduledTask -TaskName 'SHARD node'
Write-Host "Running as scheduled task 'SHARD node'. Status: & '$exe' status"
Write-Host "To remove: Unregister-ScheduledTask -TaskName 'SHARD node' -Confirm:`$false"
