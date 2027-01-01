param(
    [string]$Version,
    [string]$Dir,
    [switch]$DryRun
)

# install.ps1 - Install anjir2.exe from GitHub releases on Windows.
# Usage: install.ps1 -Version X.Y.Z [-Dir DIR] [-DryRun]
#
# Environment variables:
#   ANJIR2_ARCH     - Override CPU detection (for tests)
#   ANJIR2_BASE_URL - Override release base (http/https URL or local folder)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

function Stop-WithError {
    param([string]$Message)
    [Console]::Error.WriteLine("Error: " + $Message)
    exit 1
}

function Get-RemoteFile {
    param([string]$Uri, [string]$Destination, [string]$Label)
    try {
        Invoke-WebRequest -Uri $Uri -OutFile $Destination -UseBasicParsing
    } catch {
        throw "Failed to download $Label from $Uri ($($_.Exception.Message))"
    }
}

function Copy-LocalFile {
    param([string]$Source, [string]$Destination, [string]$Label)
    if (-not [System.IO.File]::Exists($Source)) {
        throw "Failed to download $Label from $Source (file not found)"
    }
    try {
        [System.IO.File]::Copy($Source, $Destination, $true)
    } catch {
        throw "Failed to copy $Label from $Source ($($_.Exception.Message))"
    }
}

function Find-Checksum {
    param([string]$Path, [string]$Name)
    $lines = [System.IO.File]::ReadAllLines($Path)
    foreach ($line in $lines) {
        if ($line -match '^([0-9a-fA-F]{64})\s+(.+)$') {
            $hash = $Matches[1]
            $entry = $Matches[2].Trim()
            if ($entry.StartsWith('*')) {
                $entry = $entry.Substring(1)
            }
            if ($entry -eq $Name) {
                return $hash.ToLowerInvariant()
            }
        }
    }
    return $null
}

function Test-OnPath {
    param([string]$Folder)
    $normalized = $Folder.TrimEnd([char[]]@('\', '/'))
    $entries = $env:PATH -split ';'
    foreach ($entry in $entries) {
        $candidate = $entry.Trim().TrimEnd([char[]]@('\', '/'))
        if ($candidate -and [string]::Equals($candidate, $normalized, [System.StringComparison]::OrdinalIgnoreCase)) {
            return $true
        }
    }
    return $false
}

function Remove-OldCopies {
    param([string]$Folder)
    try {
        $paths = [System.IO.Directory]::GetFiles($Folder, 'anjir2.exe.old-*')
    } catch {
        return
    }
    foreach ($path in $paths) {
        $name = [System.IO.Path]::GetFileName($path)
        if ($name -notmatch '^anjir2\.exe\.old-[0-9a-f]{32}$') {
            continue
        }
        try {
            [System.IO.File]::Delete($path)
        } catch {
        }
    }
}

function Get-MachineArch {
    try {
        $osArch = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString()
        if ($osArch -eq 'X64' -or $osArch -eq 'Amd64') {
            return 'amd64'
        }
        if ($osArch -eq 'Arm64') {
            return 'arm64'
        }
    } catch {
    }
    $rawArch = $env:PROCESSOR_ARCHITEW6432
    if (-not $rawArch) {
        $rawArch = $env:PROCESSOR_ARCHITECTURE
    }
    if ($rawArch -eq 'AMD64' -or $rawArch -eq 'X64') {
        return 'amd64'
    }
    if ($rawArch -eq 'ARM64') {
        return 'arm64'
    }
    throw "Unsupported CPU: $rawArch (only amd64 and arm64 are supported)"
}

if (-not $Version) {
    Stop-WithError "-Version is required"
}

if (-not $Dir) {
    $homeDir = $HOME
    if (-not $homeDir) {
        $homeDir = $env:USERPROFILE
    }
    $Dir = Join-Path $homeDir '.local\bin'
}
try {
    $Dir = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Dir)
} catch {
    Stop-WithError "Invalid -Dir path: $Dir ($($_.Exception.Message))"
}

if ($Version.StartsWith('v')) {
    $Version = $Version.Substring(1)
}
if (-not $Version) {
    Stop-WithError "-Version is empty"
}

$arch = $env:ANJIR2_ARCH
if (-not $arch) {
    try {
        $arch = Get-MachineArch
    } catch {
        Stop-WithError $_.Exception.Message
    }
}
if ($arch -eq 'amd64' -or $arch -eq 'arm64') {
    $arch = $arch.ToLowerInvariant()
} else {
    Stop-WithError "Unsupported CPU: $arch (only amd64 and arm64 are supported)"
}

if ($env:ANJIR2_BASE_URL) {
    $BaseUrl = $env:ANJIR2_BASE_URL
} else {
    $BaseUrl = "https://github.com/mfh7/anjir/releases/download/v$Version"
}
$isHttp = $BaseUrl -match '^https?://'
if (-not $isHttp) {
    try {
        $BaseUrl = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($BaseUrl)
    } catch {
        Stop-WithError "Invalid ANJIR2_BASE_URL path: $BaseUrl ($($_.Exception.Message))"
    }
}

$archiveName = "anjir2_${Version}_windows_${arch}.zip"
$checksumsName = 'checksums.txt'
if ($isHttp) {
    $base = $BaseUrl.TrimEnd([char[]]@('/'))
    $archiveSource = "$base/$archiveName"
    $checksumsSource = "$base/$checksumsName"
} else {
    $archiveSource = Join-Path $BaseUrl $archiveName
    $checksumsSource = Join-Path $BaseUrl $checksumsName
}

$targetPath = Join-Path $Dir 'anjir2.exe'

if ($DryRun) {
    Write-Output "Dry run mode"
    Write-Output "============"
    Write-Output "OS: windows"
    Write-Output "CPU: $arch"
    Write-Output "Version: $Version"
    Write-Output "Archive URL: $archiveSource"
    Write-Output "Checksums URL: $checksumsSource"
    Write-Output "Target directory: $Dir"
    Write-Output "Target path: $targetPath"
    Write-Output ""
    Write-Output "Steps that would be taken:"
    Write-Output "  1. Create directory: $Dir (if missing)"
    Write-Output "  2. Download: $archiveSource"
    Write-Output "  3. Download: $checksumsSource"
    Write-Output "  4. Verify SHA256 checksum"
    Write-Output "  5. Extract archive"
    Write-Output "  6. Copy anjir2.exe to $targetPath"
    Write-Output "  7. Run: $targetPath version (unless ANJIR2_ARCH is set)"
    exit 0
}

$work = $null
$tempNew = $null
$exitCode = 0
try {
    $work = Join-Path ([System.IO.Path]::GetTempPath()) ("anjir2-install-" + [System.Guid]::NewGuid().ToString('N'))
    [System.IO.Directory]::CreateDirectory($work) | Out-Null

    if ($isHttp) {
        try {
            [System.Net.ServicePointManager]::SecurityProtocol = [System.Net.ServicePointManager]::SecurityProtocol -bor [System.Net.SecurityProtocolType]::Tls12
        } catch {
        }
    }

    $archivePath = Join-Path $work $archiveName
    $checksumsPath = Join-Path $work $checksumsName

    if ($isHttp) {
        Get-RemoteFile -Uri $archiveSource -Destination $archivePath -Label 'archive'
        Get-RemoteFile -Uri $checksumsSource -Destination $checksumsPath -Label 'checksums'
    } else {
        Copy-LocalFile -Source $archiveSource -Destination $archivePath -Label 'archive'
        Copy-LocalFile -Source $checksumsSource -Destination $checksumsPath -Label 'checksums'
    }

    $expected = Find-Checksum -Path $checksumsPath -Name $archiveName
    if (-not $expected) {
        throw "Checksum for $archiveName not found in $checksumsName"
    }
    $actual = (Get-FileHash -LiteralPath $archivePath -Algorithm SHA256).Hash.ToLowerInvariant()
    if ($expected -ne $actual) {
        throw "Checksum mismatch for $archiveName (expected $expected, got $actual)"
    }

    $extractDir = Join-Path $work 'extract'
    try {
        Expand-Archive -LiteralPath $archivePath -DestinationPath $extractDir -Force
    } catch {
        throw "Failed to extract archive $archiveName ($($_.Exception.Message))"
    }

    $expectedDir = Join-Path $extractDir "anjir2_${Version}_windows_${arch}"
    $extractedExe = Join-Path $expectedDir 'anjir2.exe'
    if (-not [System.IO.File]::Exists($extractedExe)) {
        throw "anjir2.exe not found in archive"
    }

    [System.IO.Directory]::CreateDirectory($Dir) | Out-Null

    $tempNew = Join-Path $Dir (".anjir2.tmp-" + [System.Guid]::NewGuid().ToString('N'))
    [System.IO.File]::Copy($extractedExe, $tempNew, $true)

    if ([System.IO.File]::Exists($targetPath)) {
        $oldPath = Join-Path $Dir ("anjir2.exe.old-" + [System.Guid]::NewGuid().ToString('N'))
        [System.IO.File]::Move($targetPath, $oldPath)
        try {
            [System.IO.File]::Move($tempNew, $targetPath)
        } catch {
            $moveError = $_.Exception.Message
            try {
                [System.IO.File]::Move($oldPath, $targetPath)
            } catch {
                throw "Failed to move new binary into place ($moveError) and failed to restore old binary to $targetPath ($($_.Exception.Message)); old binary is at $oldPath"
            }
            throw "Failed to move new binary into place: $moveError; old binary restored"
        }
        $tempNew = $null
        try {
            [System.IO.File]::Delete($oldPath)
        } catch {
        }
    } else {
        [System.IO.File]::Move($tempNew, $targetPath)
        $tempNew = $null
    }

    Remove-OldCopies -Folder $Dir

    Write-Output "Installed: $targetPath"

    if (-not (Test-OnPath -Folder $Dir)) {
        Write-Output "Note: $Dir is not on PATH. Add it with:"
        Write-Output "  `$env:PATH = `"$Dir;`$env:PATH`""
    }

    if (-not $env:ANJIR2_ARCH) {
        Write-Output "Running version check..."
        $verPsi = New-Object System.Diagnostics.ProcessStartInfo
        $verPsi.FileName = $targetPath
        $verPsi.Arguments = 'version'
        $verPsi.UseShellExecute = $false
        $verProc = [System.Diagnostics.Process]::Start($verPsi)
        $verProc.WaitForExit()
        if ($verProc.ExitCode -ne 0) {
            throw "anjir2.exe version failed with exit code $($verProc.ExitCode)"
        }
    }
} catch {
    [Console]::Error.WriteLine("Error: " + $_.Exception.Message)
    $exitCode = 1
} finally {
    if ($tempNew -and [System.IO.File]::Exists($tempNew)) {
        try {
            [System.IO.File]::Delete($tempNew)
        } catch {
        }
    }
    if ($work -and [System.IO.Directory]::Exists($work)) {
        try {
            [System.IO.Directory]::Delete($work, $true)
        } catch {
        }
    }
}
exit $exitCode
