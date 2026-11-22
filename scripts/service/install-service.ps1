<#
.SYNOPSIS
    Install MediaBridge as a Windows service using NSSM.

.DESCRIPTION
    Registers an auto-start service running mediabridge.exe. Logs are written
    under the install directory so they survive a reboot and are easy to tail.

    Run this from an elevated PowerShell prompt.

.EXAMPLE
    .\scripts\install-service.ps1 -NssmPath 'C:\Tools\nssm.exe'

.EXAMPLE
    .\scripts\install-service.ps1 -ServiceName MediaBridge -NssmPath 'C:\Tools\nssm.exe' -DisplayName 'Transfers'
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [string] $NssmPath,

    [string] $ServiceName    = 'MediaBridge',
    [string] $DisplayName    = 'MediaBridge',
    [string] $Description    = 'Jellyfin-authenticated downloads, library, and requests dashboard',
    [string] $InstallDir     = '',
    [string] $ConfigPath     = 'config.json',
    [string] $StartType      = 'SERVICE_AUTO_START'
)

$ErrorActionPreference = 'Stop'

# Resolved here rather than as a parameter default: $PSScriptRoot is not yet
# populated when PowerShell evaluates defaults via -File.
$RepoRoot = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
if (-not $InstallDir) {
    $InstallDir = $RepoRoot
}

function Test-Elevated {
    $id = [Security.Principal.WindowsIdentity]::GetCurrent()
    return (New-Object Security.Principal.WindowsPrincipal $id).IsInRole(
        [Security.Principal.WindowsBuiltInRole]::Administrator)
}

if (-not (Test-Elevated)) {
    throw 'This script needs an elevated PowerShell prompt. Right-click PowerShell and choose Run as administrator.'
}

if (-not (Test-Path $NssmPath)) {
    throw "nssm.exe not found at: $NssmPath"
}

$exe = Join-Path $InstallDir 'mediabridge.exe'
if (-not (Test-Path $exe)) {
    throw "mediabridge.exe not found at: $exe`nBuild it first with .\scripts\build.ps1"
}

$config = Join-Path $InstallDir $ConfigPath
if (-not (Test-Path $config)) {
    Write-Warning "config.json not found at $config - copying the example."
    Copy-Item (Join-Path $InstallDir 'config.example.json') $config
    Write-Warning "Edit $config before using the service."
}

if (Get-Service -Name $ServiceName -ErrorAction SilentlyContinue) {
    throw "Service '$ServiceName' already exists. Run scripts\uninstall-service.ps1 first."
}

Write-Host "installing '$ServiceName' from $exe" -ForegroundColor Cyan

& $NssmPath install $ServiceName $exe | Out-Null
& $NssmPath set $ServiceName DisplayName  $DisplayName  | Out-Null
& $NssmPath set $ServiceName Description  $Description  | Out-Null
& $NssmPath set $ServiceName Start        $StartType    | Out-Null
& $NssmPath set $ServiceName AppDirectory $InstallDir   | Out-Null
& $NssmPath set $ServiceName AppParameters "-config `"$config`"" | Out-Null

# Log to file rather than the NSSM console so `Get-Content -Wait` works.
& $NssmPath set $ServiceName AppStdout (Join-Path $InstallDir 'mediabridge.out.log') | Out-Null
& $NssmPath set $ServiceName AppStderr (Join-Path $InstallDir 'mediabridge.err.log') | Out-Null
& $NssmPath set $ServiceName AppRotateFiles 1 | Out-Null
& $NssmPath set $ServiceName AppRotateBytes  10485760 | Out-Null

# Restart the service if it exits, so a crash does not silently stop the
# dashboard.
& $NssmPath set $ServiceName AppExit Default Restart | Out-Null
& $NssmPath set $ServiceName AppRestartDelay 5000 | Out-Null

Start-Service $ServiceName

$svc = Get-Service -Name $ServiceName
Write-Host "installed. status: $($svc.Status)" -ForegroundColor Green
Write-Host "logs: $(Join-Path $InstallDir 'mediabridge.err.log')" -ForegroundColor DarkGray
