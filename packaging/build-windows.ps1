# One-click Windows build + package for DeskBrain.
# Requires: Visual Studio 2022 Build Tools (MSVC x64), CMake 3.25+, Ninja.
# Optional: Inno Setup 6 (ISCC) for the installer.
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$build = Join-Path $root 'build-artifacts\windows'

foreach ($tool in 'cmake', 'ninja', 'cl') {
    if (-not (Get-Command $tool -ErrorAction SilentlyContinue)) {
        throw "$tool not found. Run from a Visual Studio 2022 x64 developer shell (MSVC on PATH) with CMake and Ninja installed."
    }
}

Write-Host '== Configure (CMake + Ninja, Release) =='
cmake -S $root -B $build -G Ninja -DCMAKE_BUILD_TYPE=Release
if ($LASTEXITCODE -ne 0) { throw 'cmake configure failed' }

Write-Host '== Build desk-brain.exe + core tests =='
cmake --build $build --parallel
if ($LASTEXITCODE -ne 0) { throw 'build failed' }

Write-Host '== Run core tests =='
ctest --test-dir $build --output-on-failure
if ($LASTEXITCODE -ne 0) { throw 'tests failed' }

$exe = Join-Path $build 'desk-brain.exe'
if (-not (Test-Path $exe)) { $exe = Join-Path $build 'Release\desk-brain.exe' }
Write-Host "Built: $exe"

$iscc = Get-Command ISCC -ErrorAction SilentlyContinue
if ($iscc) {
    Write-Host '== Package installer (Inno Setup) =='
    & $iscc.Source (Join-Path $root 'packaging\desk-brain.iss')
    if ($LASTEXITCODE -ne 0) { throw 'installer packaging failed' }
} else {
    Write-Host 'Inno Setup (ISCC) not found; skipping installer packaging.'
}
