param(
    [Parameter(Mandatory = $true)][ValidateSet('register','unregister')][string] $Operation,
    [Parameter(Mandatory = $true)][string] $InstallDirectory
)
$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [System.Text.UTF8Encoding]::new()
if ([Environment]::OSVersion.Version.Build -lt 19041) { exit 0 }
if ($Operation -eq 'register') {
    $package = Join-Path $InstallDirectory 'age-gui-identity.msix'
    Add-AppxPackage -Path $package -ExternalLocation $InstallDirectory -ErrorAction Stop
} else {
    Get-AppxPackage -Name 'cc.amgr.apps.age-gui' | Where-Object { $_.Publisher -eq 'CN=cc.amgr.development' } | ForEach-Object {
        Remove-AppxPackage -Package $_.PackageFullName -ErrorAction Stop
    }
}
