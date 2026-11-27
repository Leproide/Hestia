<#
.SYNOPSIS
    Builds the Hestia Android APK on Windows.

.DESCRIPTION
    Hestia - shared lists for small groups
    Copyright (C) 2026 Leproide
    Author: https://github.com/Leproide
    SPDX-License-Identifier: GPL-3.0-or-later

    This program is free software: you can redistribute it and/or modify it
    under the terms of the GNU General Public License as published by the Free
    Software Foundation, either version 3 of the License, or (at your option)
    any later version. See the LICENSE file.

    - Finds a JDK 17+ (JAVA_HOME, then Android Studio's bundled JBR, then java in PATH).
    - Finds the Android SDK (ANDROID_HOME / ANDROID_SDK_ROOT, then %LOCALAPPDATA%\Android\Sdk)
      and writes android\local.properties if missing.
    - Release build: signs with -Keystore if given (passwords asked without echo,
      kept only in this process' environment), otherwise produces an unsigned APK.
    - Copies the APK to dist\ and prints its SHA-256.

.PARAMETER DebugBuild
    Build the debug variant (signed with the local debug key) instead of release.

.PARAMETER Keystore
    Path to the release keystore (.jks / .keystore). Optional.

.PARAMETER KeyAlias
    Alias of the signing key inside the keystore. Required with -Keystore.

.EXAMPLE
    .\scripts\build-android.ps1 -DebugBuild

.EXAMPLE
    .\scripts\build-android.ps1 -Keystore "C:\keys\release.jks" -KeyAlias release
#>
[CmdletBinding()]
param(
    [switch]$DebugBuild,
    [string]$Keystore,
    [string]$KeyAlias
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$repo    = Split-Path -Parent $PSScriptRoot
$android = Join-Path $repo 'android'
$dist    = Join-Path $repo 'dist'

function Get-JavaMajor([string]$javaExe) {
    # "java -version" writes to stderr. In Windows PowerShell 5.1 redirected
    # native stderr becomes an error record, which is fatal with
    # ErrorActionPreference=Stop: relax it locally and stringify the records.
    $prev = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    try {
        $out = (& $javaExe -version 2>&1 | ForEach-Object { "$_" }) -join "`n"
    } finally {
        $ErrorActionPreference = $prev
    }
    if ($out -match 'version "(\d+)(\.\d+)*') { return [int]$Matches[1] }
    return 0
}

# ---- JDK ----
$javaHome = $env:JAVA_HOME
$candidates = @()
if ($javaHome) { $candidates += $javaHome }
$candidates += @(
    (Join-Path $env:ProgramFiles 'Android\Android Studio\jbr'),
    (Join-Path ${env:ProgramFiles(x86)} 'Android\Android Studio\jbr')
)
$javaHome = $null
foreach ($c in $candidates) {
    if ($c -and (Test-Path (Join-Path $c 'bin\java.exe'))) {
        if ((Get-JavaMajor (Join-Path $c 'bin\java.exe')) -ge 17) { $javaHome = $c; break }
    }
}
if (-not $javaHome) {
    $javaCmd = Get-Command java -ErrorAction SilentlyContinue
    if ($javaCmd -and (Get-JavaMajor $javaCmd.Source) -ge 17) {
        $javaHome = Split-Path -Parent (Split-Path -Parent $javaCmd.Source)
    }
}
if (-not $javaHome) { throw 'JDK 17+ not found. Install Android Studio or set JAVA_HOME to a JDK 17+.' }
$env:JAVA_HOME = $javaHome
Write-Host "JDK: $javaHome"

# ---- Android SDK ----
$sdk = $env:ANDROID_HOME
if (-not $sdk) { $sdk = $env:ANDROID_SDK_ROOT }
if (-not $sdk) { $sdk = Join-Path $env:LOCALAPPDATA 'Android\Sdk' }
if (-not (Test-Path (Join-Path $sdk 'platform-tools'))) {
    throw "Android SDK not found at '$sdk'. Install it with Android Studio or set ANDROID_HOME."
}
$localProps = Join-Path $android 'local.properties'
if (-not (Test-Path $localProps)) {
    # Backslashes and the drive colon must be escaped in .properties files.
    $escaped = $sdk.Replace('\', '\\').Replace(':', '\:')
    Set-Content -Path $localProps -Value "sdk.dir=$escaped" -Encoding ASCII
    Write-Host "Written $localProps"
}
Write-Host "SDK: $sdk"

# ---- Signing (release only) ----
$signingVars = 'HESTIA_KEYSTORE_PATH', 'HESTIA_KEYSTORE_PASSWORD', 'HESTIA_KEY_ALIAS', 'HESTIA_KEY_PASSWORD'
function ConvertFrom-Secure([Security.SecureString]$s) {
    $b = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($s)
    try { return [Runtime.InteropServices.Marshal]::PtrToStringBSTR($b) }
    finally { [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($b) }
}
if (-not $DebugBuild -and $Keystore) {
    if (-not (Test-Path -LiteralPath $Keystore -PathType Leaf)) { throw "Keystore not found: $Keystore" }
    if (-not $KeyAlias) { throw '-KeyAlias is required with -Keystore.' }
    $env:HESTIA_KEYSTORE_PATH = (Resolve-Path -LiteralPath $Keystore).Path
    $env:HESTIA_KEY_ALIAS = $KeyAlias
    $env:HESTIA_KEYSTORE_PASSWORD = ConvertFrom-Secure (Read-Host 'Keystore password' -AsSecureString)
    $keyPw = ConvertFrom-Secure (Read-Host 'Key password (Enter = same as keystore)' -AsSecureString)
    if ([string]::IsNullOrEmpty($keyPw)) { $keyPw = $env:HESTIA_KEYSTORE_PASSWORD }
    $env:HESTIA_KEY_PASSWORD = $keyPw
    Remove-Variable keyPw
} elseif (-not $DebugBuild) {
    Write-Warning 'No -Keystore given: the release APK will be UNSIGNED (not installable as is).'
}

# ---- Build ----
$task = if ($DebugBuild) { 'assembleDebug' } else { 'assembleRelease' }
$variant = if ($DebugBuild) { 'debug' } else { 'release' }
Push-Location $android
try {
    & .\gradlew.bat --no-daemon $task
    if ($LASTEXITCODE -ne 0) { throw "Gradle failed with exit code $LASTEXITCODE" }
} finally {
    Pop-Location
    # Do not leave secrets in the session environment.
    foreach ($v in $signingVars) { Remove-Item "Env:$v" -ErrorAction SilentlyContinue }
}

$apkDir = Join-Path $android "app\build\outputs\apk\$variant"
$apk = Get-ChildItem -Path $apkDir -Filter '*.apk' | Sort-Object LastWriteTime -Descending | Select-Object -First 1
if (-not $apk) { throw "No APK found in $apkDir" }

$gradleFile = Get-Content (Join-Path $android 'app\build.gradle.kts') -Raw
$version = if ($gradleFile -match 'versionName\s*=\s*"([^"]+)"') { $Matches[1] } else { 'dev' }
New-Item -ItemType Directory -Force -Path $dist | Out-Null
$suffix = if ($apk.Name -like '*unsigned*') { '-unsigned' } else { '' }
$target = Join-Path $dist "hestia-$version-$variant$suffix.apk"
Copy-Item -LiteralPath $apk.FullName -Destination $target -Force

$hash = (Get-FileHash -Algorithm SHA256 -LiteralPath $target).Hash.ToLower()
Write-Host ''
Write-Host "APK:    $target"
Write-Host "SHA256: $hash"
