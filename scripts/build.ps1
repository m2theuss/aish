[CmdletBinding()]
param(
    [switch]$SkipTests,
    [ValidateSet("amd64", "arm64")]
    [string]$Arch = "amd64"
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$RepoRoot = Split-Path -Parent $PSScriptRoot
Push-Location $RepoRoot
try {
    $goCmd = Get-Command go -ErrorAction SilentlyContinue
    if (-not $goCmd) {
        Write-Error "Go toolchain ('go') not found in PATH. Install Go 1.25.1+ from https://go.dev/dl/ and try again."
        exit 1
    }

    Write-Host "==> Checking Go version..." -ForegroundColor Cyan
    & go version
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    $icoPath = Join-Path $RepoRoot "packaging\aish.ico"
    $pngPath = Join-Path $RepoRoot "assets\aish-logo.png"
    if (-not (Test-Path $icoPath) -and -not (Test-Path $pngPath)) {
        Write-Error "Missing icon source: expected packaging\aish.ico or assets\aish-logo.png."
        exit 1
    }

    $env:CGO_ENABLED = "0"
    $env:GOOS = "windows"
    $env:GOARCH = $Arch

    Write-Host "==> Running go vet ./..." -ForegroundColor Cyan
    & go vet ./...
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    if (-not $SkipTests) {
        Write-Host "==> Running go test -count=1 ./..." -ForegroundColor Cyan
        & go test -count=1 ./...
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    } else {
        Write-Host "==> Skipping go test (-SkipTests)" -ForegroundColor Yellow
    }

    $distDir = Join-Path $RepoRoot "dist"
    if (-not (Test-Path $distDir)) {
        New-Item -ItemType Directory -Path $distDir | Out-Null
    }

    $sysoPath = Join-Path $RepoRoot ("cmd\aish\rsrc_windows_{0}.syso" -f $Arch)
    $distExe = Join-Path $distDir ("aish-windows-{0}.exe" -f $Arch)
    $rootExe = Join-Path $RepoRoot "aish.exe"

    try {
        Write-Host "==> Generating mandatory Windows icon resource (.syso)..." -ForegroundColor Cyan
        & go run ./cmd/aish-winres -ico $icoPath -png $pngPath -arch $Arch -out $sysoPath
        if ($LASTEXITCODE -ne 0) {
            Write-Error "Failed to generate Windows .syso icon resource."
            exit $LASTEXITCODE
        }
        if (-not (Test-Path $sysoPath)) {
            Write-Error "Expected generated resource file at $sysoPath."
            exit 1
        }

        Write-Host "==> Building Windows GUI binary ($distExe and aish.exe)..." -ForegroundColor Cyan
        & go build -trimpath -ldflags="-s -w -H windowsgui" -o $distExe ./cmd/aish
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

        Copy-Item -Force -Path $distExe -Destination $rootExe

        Write-Host "==> Verifying embedded executable icon..." -ForegroundColor Cyan
        & go run ./cmd/aish-winres -verify "$distExe,$rootExe"
        if ($LASTEXITCODE -ne 0) {
            Write-Error "Icon resource verification failed on built executable."
            exit $LASTEXITCODE
        }

        if (-not ("AishWinIconCheck" -as [type])) {
            Add-Type -TypeDefinition @"
using System;
using System.Runtime.InteropServices;
public static class AishWinIconCheck {
    [DllImport("shell32.dll", CharSet = CharSet.Unicode)]
    public static extern uint ExtractIconExW(string lpszFile, int nIconIndex, IntPtr[] phiconLarge, IntPtr[] phiconSmall, uint nIcons);
    [DllImport("user32.dll")]
    public static extern bool DestroyIcon(IntPtr hIcon);
    public static uint Count(string path) {
        IntPtr[] large = new IntPtr[1];
        IntPtr[] small = new IntPtr[1];
        uint n = ExtractIconExW(path, 0, large, small, 1);
        if (large[0] != IntPtr.Zero) DestroyIcon(large[0]);
        if (small[0] != IntPtr.Zero) DestroyIcon(small[0]);
        return n;
    }
}
"@
        }
        foreach ($exe in @($distExe, $rootExe)) {
            if ([AishWinIconCheck]::Count($exe) -lt 1) {
                Write-Error "Win32 ExtractIconExW failed to extract an icon from $exe"
                exit 1
            }
        }
    }
    finally {
        if (Test-Path $sysoPath) {
            Remove-Item -Force -ErrorAction SilentlyContinue $sysoPath
        }
    }

    Write-Host "==> Build complete:" -ForegroundColor Green
    Write-Host "    $distExe"
    Write-Host "    $rootExe"
}
finally {
    Pop-Location
}
