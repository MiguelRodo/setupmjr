#!/usr/bin/env pwsh
# install.ps1 - Install setupmjr CLI into a predictable user-local directory.

param(
    [switch]$Uninstall,
    [string]$InstallDir = $env:SETUPMJR_INSTALL_DIR
)

$ErrorActionPreference = "Stop"
$localAppData = if ($env:LOCALAPPDATA) {
    $env:LOCALAPPDATA
} elseif ($env:HOME) {
    Join-Path $env:HOME ".local/share"
} else {
    [System.IO.Path]::GetTempPath()
}
$stateDir = Join-Path $localAppData "setupmjr"
$stateFile = Join-Path $stateDir "install-dir.txt"

function Get-ArchName {
    $arch = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture
    switch ($arch.ToString()) {
        "X64" { return "amd64" }
        "Arm64" { return "arm64" }
        default { throw "Unsupported architecture: $arch" }
    }
}

if ($Uninstall) {
    $removed = $false
    $installDir = $null
    if (Test-Path -LiteralPath $stateFile -PathType Leaf) {
        $installDir = Get-Content -LiteralPath $stateFile -TotalCount 1
    }
    if ($installDir -and [System.IO.Path]::IsPathRooted($installDir)) {
        $candidate = Join-Path $installDir "setupmjr.exe"
        if (Test-Path -LiteralPath $candidate -PathType Leaf) {
            try {
                Remove-Item -LiteralPath $candidate -Force
                Write-Host "Removed $candidate" -ForegroundColor Green
                $removed = $true
            } catch {
                Write-Warning "Could not remove ${candidate}: $($_.Exception.Message)"
            }
        }
    }

    if (-not $removed) {
        Write-Host "No setupmjr.exe found at recorded install location." -ForegroundColor Yellow
    }
    if (Test-Path -LiteralPath $stateFile -PathType Leaf) {
        Remove-Item -LiteralPath $stateFile -Force -ErrorAction SilentlyContinue
    }
    exit 0
}

$releaseRepo = if ($env:SETUPMJR_RELEASE_REPO) { $env:SETUPMJR_RELEASE_REPO } else { "MiguelRodo/setupmjr" }
$binaryName = if ($env:SETUPMJR_BINARY_NAME) { $env:SETUPMJR_BINARY_NAME } else { "setupmjr" }
$osName = "windows"
$archName = Get-ArchName
function Get-UserBinDirectory {
    $allowed = @(".local\bin", "bin", ".bin") | ForEach-Object {
        [System.IO.Path]::GetFullPath((Join-Path $HOME $_))
    }
    foreach ($entry in ($env:Path -split ";")) {
        if (-not $entry -or -not [System.IO.Path]::IsPathFullyQualified($entry)) { continue }
        try {
            $dir = [System.IO.Path]::TrimEndingDirectorySeparator([System.IO.Path]::GetFullPath($entry))
            if ($allowed -notcontains $dir -or -not (Test-Path -LiteralPath $dir -PathType Container)) { continue }
            $probe = Join-Path $dir ".setupmjr-write-test-$([guid]::NewGuid()).tmp"
            New-Item -ItemType File -Path $probe -ErrorAction Stop | Out-Null
            Remove-Item -LiteralPath $probe -Force -ErrorAction Stop
            return $dir
        } catch {
            continue
        }
    }
    return (Join-Path $HOME ".local\bin")
}
if ($InstallDir -and -not [System.IO.Path]::IsPathFullyQualified($InstallDir)) { throw "InstallDir must be an absolute path." }
if ($releaseRepo -notmatch '^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$' -or $binaryName -notmatch '^[A-Za-z0-9_-]+$') {
    throw "Invalid release repository or binary name."
}
$downloadBase = $env:SETUPMJR_DOWNLOAD_BASE_URL
$assets = @(
    "${binaryName}_${osName}_${archName}.exe",
    "${binaryName}-${osName}-${archName}.exe"
)
function Invoke-DownloadAsset([string]$Url, [string]$OutFile) {
    if ($Url -match '^file:///(.+)$') {
        # Convert forward slashes to OS path separators and handle Windows drive
        # letters (e.g. file:///C:/path → C:\path).
        $localPath = $Matches[1] -replace '/', [System.IO.Path]::DirectorySeparatorChar
        Copy-Item -LiteralPath $localPath -Destination $OutFile -Force
        return
    }
    Invoke-WebRequest -Uri $Url -OutFile $OutFile
}

$tmpDir = Join-Path ([System.IO.Path]::GetTempPath()) "setupmjr-$([guid]::NewGuid().ToString())"
New-Item -ItemType Directory -Path $tmpDir | Out-Null
$tmpFile = Join-Path $tmpDir "binary.exe"
try {
    $downloadedAsset = $null
    $expectedSum = $null
    if (-not $InstallDir) { $InstallDir = Get-UserBinDirectory }
    $target = Join-Path $InstallDir "$binaryName.exe"
    if ($target -match '[\\/](scoop|apps|shims)[\\/]') {
        throw "Managed directory. Use scoop update $binaryName."
    }
    if ((Test-Path Env:SETUPMJR_VERSION) -and !$env:SETUPMJR_VERSION) {
        throw "SETUPMJR_VERSION must be latest or X.Y.Z, not empty."
    }
    foreach ($existing in @(Get-Command $binaryName -All -ErrorAction SilentlyContinue)) {
        if ($existing.CommandType -ne "Application" -or $existing.Source -ne $target) {
            throw "Found $($existing.Source). Use its existing upgrade path, including scoop update for managed installations."
        }
    }
    if (-not $downloadBase) {
        $selector = "latest"
        if ($env:SETUPMJR_VERSION -and $env:SETUPMJR_VERSION -ne "latest") {
            if ($env:SETUPMJR_VERSION -notmatch '^[0-9]+\.[0-9]+\.[0-9]+$') { throw "Expected SETUPMJR_VERSION=X.Y.Z." }
            $selector = "tags/v$env:SETUPMJR_VERSION"
        }
        # Resolve the release once; bind the selected asset and hash to that tag.
        $release = Invoke-RestMethod -Uri "https://api.github.com/repos/$releaseRepo/releases/$selector"
        $tag = $release.tag_name
        if ($release.draft -or $release.prerelease -or ($selector -ne "latest" -and $selector -cne "tags/$tag")) {
            throw "Expected the requested stable release."
        }
        if ($tag -notmatch '^v[0-9]+\.[0-9]+\.[0-9]+$') { throw "Invalid release tag." }
        foreach ($asset in $assets) {
            $matching = @($release.assets | Where-Object { $_.name -ceq $asset })
            if ($matching.Count -eq 0) { continue }
            if ($matching.Count -ne 1 -or $matching[0].state -ne "uploaded" -or $matching[0].digest -notmatch '^sha256:([0-9a-fA-F]{64})$') {
                throw "Missing, duplicate or invalid SHA-256 release digest; refusing installation."
            }
            $expectedSum = $Matches[1]
            $downloadedAsset = $asset
            break
        }
        if (-not $downloadedAsset) { throw "Release binary not found." }
        $downloadBase = "https://github.com/$releaseRepo/releases/download/$tag"
        Invoke-DownloadAsset -Url "$downloadBase/$downloadedAsset" -OutFile $tmpFile
    } else {
        if ($env:SETUPMJR_VERSION) { throw "Use SETUPMJR_VERSION with GitHub Releases." }
        # An explicit mirror/fixture must supply exact-name checksums.txt.
        foreach ($asset in $assets) {
            try {
                Invoke-DownloadAsset -Url "$downloadBase/$asset" -OutFile $tmpFile
                $downloadedAsset = $asset
                break
            } catch {
                $statusCode = $null
                if ($_.Exception.Response -and $_.Exception.Response.StatusCode) {
                    $statusCode = [int]$_.Exception.Response.StatusCode
                }
                if ($statusCode -eq 404 -or $_.Exception.Message -match '404' -or
                    $_.Exception -is [System.Management.Automation.ItemNotFoundException]) { continue }
                throw
            }
        }
        if (-not $downloadedAsset) { throw "Release binary not found." }
        $manifest = Join-Path $tmpDir "checksums.txt"
        Invoke-DownloadAsset -Url "$downloadBase/checksums.txt" -OutFile $manifest
        $hashes = @(Get-Content -LiteralPath $manifest | ForEach-Object {
            $fields = $_.Trim() -split '\s+'
            if ($fields.Count -eq 2 -and $fields[1].TrimStart('*') -ceq $downloadedAsset) { $fields[0] }
        })
        if ($hashes.Count -ne 1) { throw "Expected exactly one checksum for $downloadedAsset." }
        $expectedSum = $hashes[0]
    }
    if ($expectedSum -notmatch '^[0-9a-fA-F]{64}$' -or
        (Get-FileHash -LiteralPath $tmpFile -Algorithm SHA256).Hash -ne $expectedSum) {
        throw "Checksum verification failed for $downloadedAsset; refusing installation."
    }
    if ($release -and $release.immutable) {
        if (Get-Command gh -ErrorAction SilentlyContinue) {
            $namedAsset = Join-Path $tmpDir $downloadedAsset
            Move-Item -LiteralPath $tmpFile -Destination $namedAsset
            $tmpFile = $namedAsset
            gh release verify-asset $tag $tmpFile --repo "github.com/$releaseRepo"
            if ($LASTEXITCODE -ne 0) { throw "Release attestation verification failed." }
        } else {
            Write-Warning "GitHub CLI unavailable. Verified the release API digest only."
        }
    }
    Write-Host "Verified SHA-256 for $downloadedAsset."

    New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
    New-Item -ItemType Directory -Path $stateDir -Force | Out-Null
    foreach ($directory in @($InstallDir, $stateDir)) {
        $parent = Get-Item -LiteralPath $directory -Force
        while ($parent) {
            if ($parent.Attributes -band [System.IO.FileAttributes]::ReparsePoint) {
                throw "Refusing a linked directory at $($parent.FullName)."
            }
            $parent = $parent.Parent
        }
    }
    foreach ($file in @($target, $stateFile)) {
        if (Test-Path -LiteralPath $file) {
            $existing = Get-Item -LiteralPath $file -Force
            if ($existing.PSIsContainer -or ($existing.Attributes -band [System.IO.FileAttributes]::ReparsePoint)) {
                throw "Refusing a directory or reparse point at $file."
            }
        }
    }
    $backup = Join-Path $InstallDir ".$binaryName-self-update"
    if (Test-Path -LiteralPath $backup) {
        throw "Existing update data at $backup. Use self-update or move the backup aside before reinstalling."
    }
    if (Test-Path -LiteralPath $stateFile -PathType Leaf) {
        $previousDir = Get-Content -LiteralPath $stateFile -TotalCount 1
        if ($previousDir -and $previousDir -ne $InstallDir) {
            Write-Warning "Previous recorded install directory: $previousDir. Its binary was not removed; check Get-Command $binaryName -All."
        }
    }
    $id = [guid]::NewGuid().ToString()
    $stage = Join-Path $InstallDir ".$id.new"
    $old = Join-Path $InstallDir ".$id.old"
    $record = Join-Path $stateDir ".$id.record"
    try {
        Set-Content -LiteralPath $record -Value $InstallDir -Encoding utf8
        [IO.File]::Copy($tmpFile, $stage)
        if (Test-Path -LiteralPath $target) {
            [IO.File]::Replace($stage, $target, $old)
        } else {
            [IO.File]::Move($stage, $target)
        }
        try {
            [IO.File]::Move($record, $stateFile, $true)
        } catch {
            if (Test-Path -LiteralPath $old) {
                [IO.File]::Move($old, $target, $true)
            } else {
                [IO.File]::Delete($target)
            }
            throw
        }
        [IO.File]::Delete($old)
    } finally {
        [IO.File]::Delete($stage)
        [IO.File]::Delete($record)
    }
    Write-Host "Installed $binaryName ($downloadedAsset) to $target" -ForegroundColor Green
} finally {
    Remove-Item -LiteralPath $tmpDir -Recurse -Force -ErrorAction SilentlyContinue
}

Write-Host "Installing bundled dependencies..."
if (!(Get-Command repos -ErrorAction SilentlyContinue)) {
    & "$target" install --repos
    if ($LASTEXITCODE -ne 0) {
        throw "Failed to install repos dependency (exit code $LASTEXITCODE)."
    }
}
$resolved = Get-Command $binaryName -ErrorAction SilentlyContinue
if (-not $resolved -or $resolved.Source -ne $target) {
    Write-Warning "The command does not resolve to $target. Add $InstallDir to your user PATH ahead of old copies, then open a new terminal."
}
Write-Host "Run: $binaryName --help"
