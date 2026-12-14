#Requires -Version 7.0
<#
.SYNOPSIS
    Builds dist/seafile-cli.exe with the version stamped into main.version.

.EXAMPLE
    pwsh -NoProfile -File scripts/build.ps1
    pwsh -NoProfile -File scripts/build.ps1 -Version 0.1.0
#>
[CmdletBinding()]
param(
    [string]$Version = "dev",
    [string]$Out = "dist/seafile-cli.exe"
)

$ErrorActionPreference = "Stop"

$repoRoot = Split-Path -Parent $PSScriptRoot
Set-Location $repoRoot

if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    throw "go not found on PATH"
}

$outPath = if ([System.IO.Path]::IsPathRooted($Out)) { $Out } else { Join-Path $repoRoot $Out }
$outDir = Split-Path -Parent $outPath
if ($outDir) {
    New-Item -ItemType Directory -Force -Path $outDir | Out-Null
}

$ldflags = "-s -w -X main.version=$Version"
Write-Host "building $outPath (version $Version)"
go build -trimpath -ldflags $ldflags -o $outPath .
if ($LASTEXITCODE -ne 0) {
    throw "go build failed with exit code $LASTEXITCODE"
}

$artifact = Get-Item -LiteralPath $outPath
$sizeMb = $artifact.Length / 1MB
Write-Host ("built {0} ({1:N2} MB)" -f $artifact.FullName, $sizeMb)
