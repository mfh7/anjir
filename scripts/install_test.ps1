$ErrorActionPreference = 'Stop'

$scriptDir = $PSScriptRoot
$repoRoot = Split-Path -Parent $scriptDir
$script:installScript = Join-Path $scriptDir 'install.ps1'
$version = '0.0.0-test'

$script:passed = 0
$script:failed = 0

function Pass {
    param([string]$Name)
    Write-Host "PASS: $Name"
    $script:passed++
}

function Fail {
    param([string]$Name)
    Write-Host "FAIL: $Name"
    $script:failed++
}

function Check {
    param([string]$Name, [bool]$Condition)
    if ($Condition) {
        Pass $Name
    } else {
        Fail $Name
    }
}

function Quote-Argument {
    param([string]$Value)
    if ($Value.Length -eq 0) {
        return '""'
    }
    if ($Value -notmatch '[\s"]') {
        return $Value
    }
    $sb = New-Object System.Text.StringBuilder
    [void]$sb.Append('"')
    $backslashes = 0
    foreach ($ch in $Value.ToCharArray()) {
        if ($ch -eq '\') {
            $backslashes++
            [void]$sb.Append('\')
        } elseif ($ch -eq '"') {
            for ($i = 0; $i -lt $backslashes; $i++) {
                [void]$sb.Append('\')
            }
            [void]$sb.Append('\"')
            $backslashes = 0
        } else {
            [void]$sb.Append($ch)
            $backslashes = 0
        }
    }
    for ($i = 0; $i -lt $backslashes; $i++) {
        [void]$sb.Append('\')
    }
    [void]$sb.Append('"')
    return $sb.ToString()
}

function Invoke-Installer {
    param([string[]]$Arguments, [string]$WorkingDirectory)
    $hostExe = (Get-Process -Id $PID).Path
    if (-not $hostExe) {
        if ($PSVersionTable.PSEdition -eq 'Core') {
            $hostExe = Join-Path $PSHOME 'pwsh.exe'
        } else {
            $hostExe = Join-Path $PSHOME 'powershell.exe'
        }
    }
    $all = @('-NoLogo', '-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', $script:installScript) + $Arguments
    $parts = @()
    foreach ($arg in $all) {
        $parts += (Quote-Argument $arg)
    }
    $psi = New-Object System.Diagnostics.ProcessStartInfo
    $psi.FileName = $hostExe
    $psi.Arguments = ($parts -join ' ')
    $psi.UseShellExecute = $false
    $psi.CreateNoWindow = $true
    $psi.RedirectStandardOutput = $true
    $psi.RedirectStandardError = $true
    if ($WorkingDirectory) {
        $psi.WorkingDirectory = $WorkingDirectory
    }
    $p = [System.Diagnostics.Process]::Start($psi)
    $outTask = $p.StandardOutput.ReadToEndAsync()
    $errTask = $p.StandardError.ReadToEndAsync()
    if (-not $p.WaitForExit(120000)) {
        try { $p.Kill() } catch { }
        throw "installer timed out"
    }
    return [pscustomobject]@{
        ExitCode = $p.ExitCode
        Output = $outTask.Result
        Error = $errTask.Result
    }
}

function Set-BaseUrl {
    param([string]$Path)
    $env:ANJIR2_BASE_URL = $Path
}

$tmp = Join-Path ([System.IO.Path]::GetTempPath()) ("anjir2-install-test-" + [System.Guid]::NewGuid().ToString('N'))
$proc = $null
$exitCode = 0

try {
    if (Test-Path Env:ANJIR2_ARCH) {
        Remove-Item Env:ANJIR2_ARCH
    }

    $arch = $null
    try {
        $osArch = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString()
        if ($osArch -eq 'X64' -or $osArch -eq 'Amd64') {
            $arch = 'amd64'
        } elseif ($osArch -eq 'Arm64') {
            $arch = 'arm64'
        }
    } catch {
    }
    if (-not $arch) {
        $rawArch = $env:PROCESSOR_ARCHITEW6432
        if (-not $rawArch) {
            $rawArch = $env:PROCESSOR_ARCHITECTURE
        }
        if ($rawArch -eq 'AMD64' -or $rawArch -eq 'X64') {
            $arch = 'amd64'
        } elseif ($rawArch -eq 'ARM64') {
            $arch = 'arm64'
        } else {
            throw "Unsupported CPU for testing: $rawArch"
        }
    }

    if (-not (Test-Path -LiteralPath (Join-Path $repoRoot 'go.mod'))) {
        throw "repository root not found at $repoRoot"
    }

    [System.IO.Directory]::CreateDirectory($tmp) | Out-Null

    $folderName = "anjir2_${version}_windows_${arch}"
    $zipRoot = Join-Path $tmp 'ziproot'
    $archiveDir = Join-Path $zipRoot $folderName
    [System.IO.Directory]::CreateDirectory($archiveDir) | Out-Null
    $exePath = Join-Path $archiveDir 'anjir2.exe'

    $oldGoos = $env:GOOS
    $oldGoarch = $env:GOARCH
    $oldCgo = $env:CGO_ENABLED
    try {
        $env:GOOS = 'windows'
        $env:GOARCH = $arch
        $env:CGO_ENABLED = '0'
        Push-Location $repoRoot
        try {
            & go build -o $exePath ./cmd/anjir2
            if ($LASTEXITCODE -ne 0) {
                throw "go build for windows/$arch failed with exit code $LASTEXITCODE"
            }
        } finally {
            Pop-Location
        }
    } finally {
        if ($oldGoos) { $env:GOOS = $oldGoos } else { Remove-Item Env:GOOS -ErrorAction SilentlyContinue }
        if ($oldGoarch) { $env:GOARCH = $oldGoarch } else { Remove-Item Env:GOARCH -ErrorAction SilentlyContinue }
        if ($oldCgo) { $env:CGO_ENABLED = $oldCgo } else { Remove-Item Env:CGO_ENABLED -ErrorAction SilentlyContinue }
    }

    $baseDir = Join-Path $tmp 'base'
    [System.IO.Directory]::CreateDirectory($baseDir) | Out-Null
    $archiveName = "$folderName.zip"
    $archivePath = Join-Path $baseDir $archiveName
    Compress-Archive -LiteralPath $archiveDir -DestinationPath $archivePath
    $archiveHash = (Get-FileHash -LiteralPath $archivePath -Algorithm SHA256).Hash.ToLowerInvariant()
    [System.IO.File]::WriteAllLines((Join-Path $baseDir 'checksums.txt'), @("$archiveHash  $archiveName"))

    $corruptBase = Join-Path $tmp 'corrupt-base'
    [System.IO.Directory]::CreateDirectory($corruptBase) | Out-Null
    $corruptArchive = Join-Path $corruptBase $archiveName
    [System.IO.File]::Copy($archivePath, $corruptArchive, $true)
    $stream = [System.IO.File]::Open($corruptArchive, [System.IO.FileMode]::Append)
    try {
        $stream.WriteByte(0)
        $stream.WriteByte(1)
    } finally {
        $stream.Close()
    }
    [System.IO.File]::WriteAllLines((Join-Path $corruptBase 'checksums.txt'), @("$archiveHash  $archiveName"))

    $noChecksumBase = Join-Path $tmp 'nochecksum-base'
    [System.IO.Directory]::CreateDirectory($noChecksumBase) | Out-Null
    [System.IO.File]::Copy($archivePath, (Join-Path $noChecksumBase $archiveName), $true)
    $otherName = "anjir2_other_windows_${arch}.zip"
    $fakeHash = '0' * 64
    [System.IO.File]::WriteAllLines((Join-Path $noChecksumBase 'checksums.txt'), @("$fakeHash  $otherName"))

    Write-Host ""
    Write-Host "=== Test 1: first install ==="
    $dir1 = Join-Path $tmp 'test1\bin'
    Set-BaseUrl $baseDir
    $r1 = Invoke-Installer @('-Version', $version, '-Dir', $dir1)
    $bin1 = Join-Path $dir1 'anjir2.exe'
    if ($r1.ExitCode -ne 0) {
        Fail "First install: exited $($r1.ExitCode): $($r1.Error)"
    } elseif (-not [System.IO.File]::Exists($bin1)) {
        Fail "First install: anjir2.exe not installed"
    } else {
        Pass "First install: anjir2.exe installed"
    }

    Write-Host ""
    Write-Host "=== Test 2: dry run creates nothing ==="
    $dir2 = Join-Path $tmp 'test2\bin'
    $r2 = Invoke-Installer @('-Version', $version, '-Dir', $dir2, '-DryRun')
    $planOk = ($r2.Output -match 'Dry run') -and ($r2.Output -match 'OS:') -and ($r2.Output -match 'CPU:') -and ($r2.Output -match 'Archive URL:')
    Check "DryRun: exits zero and prints plan" (($r2.ExitCode -eq 0) -and $planOk)
    Check "DryRun: creates nothing" (-not (Test-Path -LiteralPath (Join-Path $tmp 'test2')))

    Write-Host ""
    Write-Host "=== Test 3: corrupt archive is rejected ==="
    $dir3 = Join-Path $tmp 'test3\bin'
    Set-BaseUrl $corruptBase
    $r3 = Invoke-Installer @('-Version', $version, '-Dir', $dir3)
    $bin3 = Join-Path $dir3 'anjir2.exe'
    Check "Corrupt archive: exits nonzero" ($r3.ExitCode -ne 0)
    Check "Corrupt archive: nothing installed" (-not [System.IO.File]::Exists($bin3))

    Write-Host ""
    Write-Host "=== Test 4: missing checksum line is rejected ==="
    $dir4 = Join-Path $tmp 'test4\bin'
    Set-BaseUrl $noChecksumBase
    $r4 = Invoke-Installer @('-Version', $version, '-Dir', $dir4)
    $bin4 = Join-Path $dir4 'anjir2.exe'
    Check "Missing checksum: exits nonzero" ($r4.ExitCode -ne 0)
    Check "Missing checksum: nothing installed" (-not [System.IO.File]::Exists($bin4))

    Write-Host ""
    Write-Host "=== Test 5: update while installed anjir2.exe runs, then cleanup ==="
    $dir5 = Join-Path $tmp 'test5\bin'
    $bin5 = Join-Path $dir5 'anjir2.exe'
    Set-BaseUrl $baseDir
    $first = Invoke-Installer @('-Version', $version, '-Dir', $dir5)
    if ($first.ExitCode -ne 0 -or -not [System.IO.File]::Exists($bin5)) {
        Fail "Running update: first install failed"
    } else {
        $unrelated = Join-Path $dir5 'keep-me.txt'
        [System.IO.File]::WriteAllText($unrelated, 'keep')

        $runPsi = New-Object System.Diagnostics.ProcessStartInfo
        $runPsi.FileName = $bin5
        $runPsi.Arguments = 'serve --port 0'
        $runPsi.WorkingDirectory = $repoRoot
        $runPsi.UseShellExecute = $false
        $runPsi.CreateNoWindow = $true
        $runPsi.RedirectStandardOutput = $true
        $runPsi.RedirectStandardError = $true
        $proc = [System.Diagnostics.Process]::Start($runPsi)
        $lineTask = $proc.StandardOutput.ReadLineAsync()
        $started = $false
        if ($lineTask.Wait(15000)) {
            $line = $lineTask.Result
            if ($line -and ($line -match 'serving') -and (-not $proc.HasExited)) {
                $started = $true
            }
        }
        if (-not $started) {
            Fail "Running update: could not start installed anjir2.exe serve"
            try {
                if (-not $proc.HasExited) { $proc.Kill() }
            } catch {
            }
        } else {
            $second = Invoke-Installer @('-Version', $version, '-Dir', $dir5)
            $oldAfterSecond = @([System.IO.Directory]::GetFiles($dir5, 'anjir2.exe.old-*'))
            Check "Running update: second install exits zero" ($second.ExitCode -eq 0)
            Check "Running update: new binary in place" ([System.IO.File]::Exists($bin5))
            Check "Running update: running old binary renamed beside it" ($oldAfterSecond.Count -ge 1)

            try {
                if (-not $proc.HasExited) {
                    $proc.Kill()
                    [void]$proc.WaitForExit(10000)
                }
            } catch {
            }
            Start-Sleep -Milliseconds 300

            $third = Invoke-Installer @('-Version', $version, '-Dir', $dir5)
            $oldAfterThird = @([System.IO.Directory]::GetFiles($dir5, 'anjir2.exe.old-*'))
            Check "Running update: third install exits zero" ($third.ExitCode -eq 0)
            Check "Running update: no renamed file left" ($oldAfterThird.Count -eq 0)
            Check "Running update: unrelated file kept" ([System.IO.File]::Exists($unrelated))
        }
    }

    Write-Host ""
    Write-Host "=== Test 6: leading v in version ==="
    $dir6 = Join-Path $tmp 'test6\bin'
    Set-BaseUrl $baseDir
    $r6 = Invoke-Installer @('-Version', ('v' + $version), '-Dir', $dir6)
    Check "Leading v: exits zero" ($r6.ExitCode -eq 0)
    Check "Leading v: binary installed" ([System.IO.File]::Exists((Join-Path $dir6 'anjir2.exe')))

    Write-Host ""
    Write-Host "=== Test 7: relative -Dir and relative ANJIR2_BASE_URL ==="
    [System.IO.Directory]::CreateDirectory((Join-Path $tmp 'relative-root')) | Out-Null
    Set-BaseUrl 'base'
    $r7 = Invoke-Installer @('-Version', $version, '-Dir', 'relative\bin') -WorkingDirectory $tmp
    Check "Relative paths: exits zero" ($r7.ExitCode -eq 0)
    Check "Relative paths: installed under working directory" ([System.IO.File]::Exists((Join-Path $tmp 'relative\bin\anjir2.exe')))

    Write-Host ""
    Write-Host "===================="
    Write-Host "Results: $($script:passed) passed, $($script:failed) failed"
    if ($script:failed -gt 0) {
        $exitCode = 1
    }
} catch {
    Write-Host "FAIL: unhandled error: $($_.Exception.Message)"
    $exitCode = 1
} finally {
    if ($proc) {
        try {
            if (-not $proc.HasExited) {
                $proc.Kill()
                [void]$proc.WaitForExit(10000)
            }
        } catch {
        }
    }
    if (Test-Path -LiteralPath $tmp) {
        for ($i = 0; $i -lt 20 -and (Test-Path -LiteralPath $tmp); $i++) {
            try {
                Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction Stop
            } catch {
                Start-Sleep -Milliseconds 200
            }
        }
    }
}

exit $exitCode
