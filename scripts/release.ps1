#Requires -Version 7.3
<#
.SYNOPSIS
    Cross-compiles seafile-cli for six targets and packages them for release.

.DESCRIPTION
    Builds windows/linux/darwin on amd64/arm64 with CGO disabled, writes
    seafile-cli_<version>_<os>_<arch>.zip (windows) or .tar.gz (others) into
    dist/release/, and emits checksums.txt (sha256, two spaces, file name).
    The version goes into file names without a leading "v".
    Each archive holds a plain seafile-cli (.exe) binary, which is what the
    npm installer and manual downloads expect.

.EXAMPLE
    pwsh -NoProfile -File scripts/release.ps1 -Version 0.1.0

.EXAMPLE
    pwsh -NoProfile -File scripts/release.ps1 -Version 0.1.0 -Commit 9dc5f43
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [string]$Version,

    [string]$Commit
)

$ErrorActionPreference = "Stop"

function Format-Size([long]$Bytes) {
    if ($Bytes -ge 1MB) { return ("{0:N2} MB" -f ($Bytes / 1MB)) }
    if ($Bytes -ge 1KB) { return ("{0:N1} KB" -f ($Bytes / 1KB)) }
    return "$Bytes B"
}

# Add a gzip-compressed tar entry with USTAR headers so the stored mode is
# executable on unix-like systems (Windows files have no exec bit to copy).
function New-TarGz {
    param(
        [Parameter(Mandatory = $true)][string]$Source,
        [Parameter(Mandatory = $true)][string]$EntryName,
        [Parameter(Mandatory = $true)][string]$Destination
    )

    $sourceStream = [System.IO.File]::OpenRead($Source)
    $fileStream = [System.IO.File]::Create($Destination)
    $gzipStream = [System.IO.Compression.GZipStream]::new(
        $fileStream, [System.IO.Compression.CompressionLevel]::Optimal)
    try {
        $tarWriter = [System.Formats.Tar.TarWriter]::new($gzipStream, $false)
        try {
            $entry = [System.Formats.Tar.PaxTarEntry]::new(
                [System.Formats.Tar.TarEntryType]::RegularFile, $EntryName)
            $entry.DataStream = $sourceStream
            $entry.Mode = [System.IO.UnixFileMode]0x1ED # 0755
            $entry.ModificationTime = [DateTimeOffset]::UtcNow
            $tarWriter.WriteEntry($entry)
        }
        finally {
            $tarWriter.Dispose()
        }
    }
    finally {
        $sourceStream.Dispose()
        $gzipStream.Dispose()
        $fileStream.Dispose()
    }
}

$repoRoot = Split-Path -Parent $PSScriptRoot
Push-Location $repoRoot
try {
    if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
        throw "go not found on PATH"
    }

    $Version = $Version.Trim()
    if ($Version.StartsWith("v") -or $Version.StartsWith("V")) {
        $Version = $Version.Substring(1)
    }
    if ([string]::IsNullOrWhiteSpace($Version)) {
        throw "-Version must not be empty"
    }
    # Keep the value safe for file names, linker arguments and tar paths.
    if ($Version -notmatch '^[0-9A-Za-z][0-9A-Za-z._+-]{0,63}$') {
        throw "-Version may only contain letters, digits, dot, underscore, plus and dash"
    }
    if (-not $Version.Contains('.')) {
        Write-Warning "version '$Version' does not look like semver"
    }

    if ([string]::IsNullOrWhiteSpace($Commit)) {
        $Commit = (& git rev-parse --short HEAD).Trim()
        if ($LASTEXITCODE -ne 0 -or [string]::IsNullOrWhiteSpace($Commit)) {
            throw "could not resolve commit; pass -Commit explicitly"
        }
    }
    if ($Commit -notmatch '^[0-9A-Za-z][0-9A-Za-z._+-]{0,63}$') {
        throw "-Commit may only contain letters, digits, dot, underscore, plus and dash"
    }

    $releaseDir = Join-Path $repoRoot "dist/release"
    New-Item -ItemType Directory -Force -Path $releaseDir | Out-Null
    # Build into a throwaway directory so a failure never damages existing
    # release files; only a complete run touches dist/release.
    $stageDir = Join-Path ([System.IO.Path]::GetTempPath()) ("seafile-cli-release-" + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Force -Path $stageDir | Out-Null

    $targets = @(
        @{ OS = "windows"; Arch = "amd64" },
        @{ OS = "windows"; Arch = "arm64" },
        @{ OS = "linux";   Arch = "amd64" },
        @{ OS = "linux";   Arch = "arm64" },
        @{ OS = "darwin";  Arch = "amd64" },
        @{ OS = "darwin";  Arch = "arm64" }
    )

    $ldflags = "-s -w -X main.version=$Version -X main.commit=$Commit"
    Write-Host "release $Version (commit $Commit)"

    $artifacts = @()
    $previousGoos = $env:GOOS
    $previousGoarch = $env:GOARCH
    $previousCgo = $env:CGO_ENABLED
    try {
        foreach ($target in $targets) {
            $os = $target.OS
            $arch = $target.Arch
            $env:GOOS = $os
            $env:GOARCH = $arch
            $env:CGO_ENABLED = "0"

            # The binary inside each archive is plain seafile-cli (.exe); the
            # npm installer and manual unpackers look for exactly that name.
            $binaryName = if ($os -eq "windows") { "seafile-cli.exe" } else { "seafile-cli" }
            $targetDir = Join-Path $stageDir "${os}_${arch}"
            New-Item -ItemType Directory -Force -Path $targetDir | Out-Null
            $binaryPath = Join-Path $targetDir $binaryName

            Write-Host "  building $os/$arch"
            & go build -trimpath -ldflags $ldflags -o $binaryPath .
            if ($LASTEXITCODE -ne 0) {
                throw "go build failed for $os/$arch (exit $LASTEXITCODE)"
            }
            if (-not (Test-Path -LiteralPath $binaryPath)) {
                throw "go build produced no file for $os/$arch"
            }

            $baseName = "seafile-cli_${Version}_${os}_${arch}"
            if ($os -eq "windows") {
                $artifactName = "$baseName.zip"
                $artifactPath = Join-Path $stageDir $artifactName
                Compress-Archive -LiteralPath $binaryPath -DestinationPath $artifactPath -Force
            }
            else {
                $artifactName = "$baseName.tar.gz"
                $artifactPath = Join-Path $stageDir $artifactName
                New-TarGz -Source $binaryPath -EntryName $binaryName -Destination $artifactPath
            }

            $artifacts += [pscustomobject]@{ Name = $artifactName; StagedPath = $artifactPath }
        }
    }
    finally {
        $env:GOOS = $previousGoos
        $env:GOARCH = $previousGoarch
        $env:CGO_ENABLED = $previousCgo
    }

    # Every target built: publish the new set, dropping archives from earlier
    # versions so checksums.txt describes exactly the files beside it.
    Get-ChildItem -LiteralPath $releaseDir -File -Filter "seafile-cli_*" |
        Remove-Item -Force
    foreach ($artifact in $artifacts) {
        $artifact | Add-Member -NotePropertyName Path -NotePropertyValue (Join-Path $releaseDir $artifact.Name)
        Move-Item -LiteralPath $artifact.StagedPath -Destination $artifact.Path -Force
    }

    $checksumLines = foreach ($artifact in $artifacts) {
        $hash = (Get-FileHash -LiteralPath $artifact.Path -Algorithm SHA256).Hash.ToLowerInvariant()
        "$hash  $($artifact.Name)"
    }
    $checksumPath = Join-Path $releaseDir "checksums.txt"
    [System.IO.File]::WriteAllText(
        $checksumPath, (($checksumLines -join "`n") + "`n"),
        [System.Text.UTF8Encoding]::new($false))

    $total = 0L
    Write-Host ""
    Write-Host ("{0,-52} {1,12}" -f "artifact", "size")
    foreach ($artifact in $artifacts) {
        $length = (Get-Item -LiteralPath $artifact.Path).Length
        $total += $length
        Write-Host ("{0,-52} {1,12}" -f $artifact.Name, (Format-Size $length))
    }
    $checksumLength = (Get-Item -LiteralPath $checksumPath).Length
    Write-Host ("{0,-52} {1,12}" -f "checksums.txt", (Format-Size $checksumLength))
    Write-Host ("{0,-52} {1,12}" -f "total (incl. checksums)", (Format-Size ($total + $checksumLength)))
    Write-Host ""
    Write-Host "wrote $(@($artifacts).Count) archives and checksums.txt to $releaseDir"
}
finally {
    if ($stageDir -and (Test-Path -LiteralPath $stageDir)) {
        Remove-Item -LiteralPath $stageDir -Recurse -Force -ErrorAction SilentlyContinue
    }
    Pop-Location
}
