<#
.SYNOPSIS
    Remove the MediaBridge Windows service.

.DESCRIPTION
    Stops and deletes the NSSM service. The binary, config and logs are left
    in place. Needs an elevated PowerShell prompt.

.EXAMPLE
    .\scripts\uninstall-service.ps1 -NssmPath 'C:\Tools\nssm.exe'
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [string] $NssmPath,

    [string] $ServiceName = 'MediaBridge'
)

$ErrorActionPreference = 'Stop'

function Test-Elevated {
    $id = [Security.Principal.WindowsIdentity]::GetCurrent()
    return (New-Object Security.Principal.WindowsPrincipal $id).IsInRole(
        [Security.Principal.WindowsBuiltInRole]::Administrator)
}

if (-not (Test-Elevated)) {
    throw 'This script needs an elevated PowerShell prompt.'
}

$svc = Get-Service -Name $ServiceName -ErrorAction SilentlyContinue
if (-not $svc) {
    Write-Host "service '$ServiceName' is not installed." -ForegroundColor Yellow
    return
}

Write-Host "stopping '$ServiceName'" -ForegroundColor Cyan
Stop-Service -Name $ServiceName -Force -ErrorAction SilentlyContinue

Write-Host "removing '$ServiceName'" -ForegroundColor Cyan
& $NssmPath remove $ServiceName confirm | Out-Null

Write-Host "removed." -ForegroundColor Green
Write-Host 'config.json and the log files were kept.' -ForegroundColor DarkGray
