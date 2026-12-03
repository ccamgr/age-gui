param(
    [Parameter(Mandatory = $true)][string] $OutputDirectory,
    [string] $SigsumVerifier = 'sigsum-verify'
)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$root = Split-Path -Parent $PSScriptRoot
$output = [IO.Path]::GetFullPath($OutputDirectory)
if (Test-Path -LiteralPath $output) { throw 'OutputDirectory must not already exist' }
New-Item -ItemType Directory -Path $output | Out-Null
$oldLocation = Get-Location
$oldAge = $env:AGE_GUI_TEST_AGE
$oldGui = $env:AGE_GUI_TEST_GUI
try {
    Set-Location $root
    & (Join-Path $PSScriptRoot 'fetch-age.ps1') -Architecture amd64 -Destination $output -Verifier $SigsumVerifier
    $env:AGE_GUI_TEST_AGE = Join-Path $output 'age.exe'
    & go test ./...
    if ($LASTEXITCODE -ne 0) { throw 'Tests failed' }
    & go vet ./...
    if ($LASTEXITCODE -ne 0) { throw 'Go static analysis failed' }
    $env:AGE_GUI_TEST_GUI = Join-Path $output 'age-gui.exe'
    & go build -buildvcs=false -ldflags '-H=windowsgui' -o $env:AGE_GUI_TEST_GUI ./cmd/age-gui
    if ($LASTEXITCODE -ne 0) { throw 'GUI test executable build failed' }
    & go test -count=1 ./cmd/age-gui
    if ($LASTEXITCODE -ne 0) { throw 'GUI integration or manifest test failed' }
    foreach ($name in @('age_shell', 'age_modern')) {
        $testExe = Join-Path $output "$name-test.exe"
        $testObj = Join-Path $output "$name-test.obj"
        & cl.exe /nologo /std:c++17 /EHsc /utf-8 /MT (Join-Path $root "shell-extension/${name}_test.cpp") "/Fo$testObj" "/Fe$testExe" /link ole32.lib shell32.lib user32.lib uuid.lib
        if ($LASTEXITCODE -ne 0) { throw "Explorer extension test build failed: $name" }
        & $testExe
        if ($LASTEXITCODE -ne 0) { throw "Explorer extension tests failed: $name" }
    }
} finally {
    $env:AGE_GUI_TEST_GUI = $oldGui
    $env:AGE_GUI_TEST_AGE = $oldAge
    Set-Location $oldLocation
}
