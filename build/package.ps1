param(
    [Parameter(Mandatory = $true)][string] $OutputDirectory,
    [string] $SigsumVerifier = 'sigsum-verify',
    [string] $PfxPath,
    [securestring] $PfxPassword,
    [string] $PublicCertPath,
    [string] $PackageVersion = '1.0.0.0',
    [switch] $SkipSigning,
    [switch] $SkipGuiIntegration
)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$root = Split-Path -Parent $PSScriptRoot
$output = [IO.Path]::GetFullPath($OutputDirectory)
if ($PackageVersion -notmatch '^\d+\.\d+\.\d+\.\d+$' -or @($PackageVersion.Split('.') | Where-Object { [uint64]$_ -gt 65535 }).Count -ne 0) { throw 'Invalid package version' }
$shellName = "age-shell-$PackageVersion.dll"
$modernName = "age-modern-$PackageVersion.dll"
if (Test-Path -LiteralPath $output) { throw 'OutputDirectory must not already exist' }
New-Item -ItemType Directory -Path $output | Out-Null
$oldLocation = Get-Location
try {
    Set-Location $root
    & (Join-Path $PSScriptRoot 'fetch-age.ps1') -Architecture amd64 -Destination $output -Verifier $SigsumVerifier
    $oldAge = $env:AGE_GUI_TEST_AGE
    try {
        $env:AGE_GUI_TEST_AGE = Join-Path $output 'age.exe'
        & go test ./...
        if ($LASTEXITCODE -ne 0) { throw 'Tests failed' }
    } finally { $env:AGE_GUI_TEST_AGE = $oldAge }
    $version = (Get-Content -Raw -LiteralPath (Join-Path $PSScriptRoot 'age-version.txt')).Trim()
    if ($version -notmatch '^v\d+\.\d+\.\d+$') { throw 'Invalid pinned age version' }
    & go build -buildvcs=false -ldflags "-H=windowsgui -X=main.ageVersion=$version -X=age-gui/internal/shellmenu.ShellDLLName=$shellName" -o (Join-Path $output 'age-gui.exe') ./cmd/age-gui
    if ($LASTEXITCODE -ne 0) { throw 'Build failed' }
    & go build -buildvcs=false -ldflags '-H=windowsgui' -o (Join-Path $output 'age-upgrade-helper.exe') ./cmd/age-upgrade-helper
    if ($LASTEXITCODE -ne 0) { throw 'Upgrade helper build failed' }
    $oldGui = $env:AGE_GUI_TEST_GUI
    try {
        $env:AGE_GUI_TEST_GUI = Join-Path $output 'age-gui.exe'
        & go test -count=1 -run '^TestExecutableManifest$' ./cmd/age-gui
        if ($LASTEXITCODE -ne 0) { throw 'Executable manifest check failed' }
    } finally { $env:AGE_GUI_TEST_GUI = $oldGui }
    if (-not $SkipGuiIntegration) {
        $oldGui = $env:AGE_GUI_TEST_GUI
        $oldAge = $env:AGE_GUI_TEST_AGE
        try {
            $env:AGE_GUI_TEST_GUI = Join-Path $output 'age-gui.exe'
            $env:AGE_GUI_TEST_AGE = Join-Path $output 'age.exe'
            & go test -count=1 ./cmd/age-gui
            if ($LASTEXITCODE -ne 0) { throw 'GUI integration test failed' }
        } finally { $env:AGE_GUI_TEST_GUI = $oldGui; $env:AGE_GUI_TEST_AGE = $oldAge }
    }
    $shellDLL = Join-Path $output $shellName
    $shellObject = Join-Path $output 'age-shell.obj'
    $shellTest = Join-Path $output 'age-shell-test.exe'
    $testObject = Join-Path $output 'age-shell-test.obj'
    & cl.exe /nologo /std:c++17 /EHsc /utf-8 /MT (Join-Path $root 'shell-extension/age_shell_test.cpp') "/Fo$testObject" "/Fe$shellTest" /link ole32.lib shell32.lib user32.lib uuid.lib
    if ($LASTEXITCODE -ne 0) { throw 'Explorer extension test build failed' }
    & $shellTest
    if ($LASTEXITCODE -ne 0) { throw 'Explorer extension tests failed' }
    & cl.exe /nologo /std:c++17 /EHsc /utf-8 /MT /LD (Join-Path $root 'shell-extension/age_shell.cpp') "/Fo$shellObject" "/Fe$shellDLL" /link ole32.lib shell32.lib user32.lib uuid.lib
    if ($LASTEXITCODE -ne 0) { throw 'Explorer extension build failed' }
    & cl.exe /nologo /std:c++17 /EHsc /utf-8 /MT /LD (Join-Path $root 'shell-extension/age_modern.cpp') "/Fo$(Join-Path $output 'age-modern.obj')" "/Fe$(Join-Path $output $modernName)" /link ole32.lib shell32.lib user32.lib uuid.lib
    if ($LASTEXITCODE -ne 0) { throw 'Modern Explorer extension build failed' }
    & cl.exe /nologo /std:c++17 /EHsc /utf-8 /MT (Join-Path $root 'shell-extension/age_modern_test.cpp') "/Fo$(Join-Path $output 'age-modern-test.obj')" "/Fe$(Join-Path $output 'age-modern-test.exe')" /link ole32.lib shell32.lib user32.lib uuid.lib
    if ($LASTEXITCODE -ne 0) { throw 'Modern Explorer extension test build failed' }
    & (Join-Path $output 'age-modern-test.exe')
    if ($LASTEXITCODE -ne 0) { throw 'Modern Explorer extension tests failed' }
    if (-not $SkipSigning) {
        if (-not $PfxPath -or -not $PfxPassword -or -not $PublicCertPath) { throw 'Signing requires PfxPath, PfxPassword and PublicCertPath' }
        & (Join-Path $PSScriptRoot 'sparse/build.ps1') -OutputDirectory $output -PfxPath $PfxPath -PfxPassword $PfxPassword -PublicCertPath $PublicCertPath -PackageVersion $PackageVersion
    }
    Copy-Item -LiteralPath (Join-Path $PSScriptRoot 'sparse/menu.ps1') -Destination (Join-Path $output 'age-modern-menu.ps1')
    Copy-Item -LiteralPath (Join-Path $PSScriptRoot 'sparse/Assets') -Destination (Join-Path $output 'Assets') -Recurse
    $licenseDir = Join-Path $output 'licenses'
	Copy-Item -LiteralPath (Join-Path $root 'README.md') -Destination (Join-Path $output 'README.md')
    New-Item -ItemType Directory -Path $licenseDir | Out-Null
    Move-Item -LiteralPath (Join-Path $output 'age-distribution-LICENSE.txt') -Destination (Join-Path $licenseDir 'age-LICENSE.txt')
    foreach ($module in @('github.com/lxn/walk','github.com/lxn/win','github.com/Microsoft/go-winio','golang.org/x/sys','gopkg.in/Knetic/govaluate.v3')) {
        $metadata = & go list -m -json $module
        if ($LASTEXITCODE -ne 0) { throw "Cannot locate license for $module" }
        $dir = ($metadata | ConvertFrom-Json).Dir
        $name = ($module -replace '[^a-zA-Z0-9.-]', '_') + '-LICENSE.txt'
        Copy-Item -LiteralPath (Join-Path $dir 'LICENSE') -Destination (Join-Path $licenseDir $name)
    }
    Write-Host "Prepared files at $output. Build the installer using build/installer.iss."
} finally { Set-Location $oldLocation }
