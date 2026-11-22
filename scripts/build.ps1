<#
.SYNOPSIS
    Build the mediabridge binary.

.DESCRIPTION
    Produces a single self-contained executable. The web assets are embedded at
    compile time, so the output has no runtime dependencies beyond config.json.

.EXAMPLE
    .\scripts\build.ps1
    .\scripts\build.ps1 -OutputDir ..\dist -Version 1.2.3
#>
[CmdletBinding()]
param(
    # Left null on purpose: $PSScriptRoot is not yet populated when PowerShell
    # evaluates parameter defaults via -File, so it is resolved in the body.
    [string] $OutputDir = '',
    [string] $Version   = '',
    [switch] $CrossCompile
)

$ErrorActionPreference = 'Stop'

$RepoRoot = Split-Path -Parent $PSScriptRoot
Set-Location $RepoRoot

if (-not $OutputDir) {
    $OutputDir = Join-Path $RepoRoot 'dist'
}

$ldflags = @('-s', '-w')
if ($Version) {
    $ldflags += "-X moreno.mediabridge/app.version=$Version"
}
$ldflagsStr = ($ldflags -join ' ')

New-Item -ItemType Directory -Path $OutputDir -Force | Out-Null
$OutputDir = (Resolve-Path $OutputDir).Path

function Invoke-Build {
    param(
        [string] $Label,
        [string] $Goos,
        [string] $Goarch,
        [string] $Suffix = ''
    )

    $name = "mediabridge$Suffix.exe"
    if ($Goos -ne 'windows') { $name = "mediabridge$Suffix" }
    $out = Join-Path $OutputDir $name

    Write-Host "building $Label -> $out" -ForegroundColor Cyan
    $env:GOOS = $Goos
    $env:GOARCH = $Goarch
    $env:CGO_ENABLED = '0'

    go build -trimpath -ldflags $ldflagsStr -o $out .
    if ($LASTEXITCODE -ne 0) {
        throw "build failed for $Label"
    }

    $size = [math]::Round((Get-Item $out).Length / 1KB, 1)
    Write-Host "  ok ($size KB)" -ForegroundColor Green
}

try {
    if ($CrossCompile) {
        Invoke-Build -Label 'linux/amd64' -Goos 'linux'   -Goarch 'amd64'
        Invoke-Build -Label 'linux/arm64' -Goos 'linux'   -Goarch 'arm64'
        Invoke-Build -Label 'windows/amd64' -Goos 'windows' -Goarch 'amd64' -Suffix '-windows-amd64'
    }
    else {
        Invoke-Build -Label 'native' -Goos 'windows' -Goarch 'amd64'
    }
}
finally {
    Remove-Item Env:GOOS      -ErrorAction SilentlyContinue
    Remove-Item Env:GOARCH    -ErrorAction SilentlyContinue
    Remove-Item Env:CGO_ENABLED -ErrorAction SilentlyContinue
}

Write-Host "done. output in $OutputDir" -ForegroundColor Green
