param(
    [Parameter(Mandatory = $true)][string] $OutputDirectory,
    [Parameter(Mandatory = $true)][string] $PfxPath,
    [Parameter(Mandatory = $true)][securestring] $PfxPassword,
    [Parameter(Mandatory = $true)][string] $PublicCertPath,
    [string] $PackageVersion = '1.0.0.0'
)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$output = [IO.Path]::GetFullPath($OutputDirectory)
if ($PackageVersion -notmatch '^\d+\.\d+\.\d+\.\d+$' -or @($PackageVersion.Split('.') | Where-Object { [uint64]$_ -gt 65535 }).Count -ne 0) { throw 'Invalid MSIX version' }
$sdk = Join-Path ${env:ProgramFiles(x86)} 'Windows Kits\10\bin'
function Find-SdkTool([string] $Name) {
    $tool = Get-ChildItem -LiteralPath $sdk -Filter $Name -Recurse -File |
        Where-Object { $_.Directory.Name -eq 'x64' } |
        Sort-Object FullName -Descending | Select-Object -First 1
    if ($null -eq $tool) { throw "Windows SDK tool not found: $Name" }
    return $tool.FullName
}
$makeappx = Find-SdkTool 'makeappx.exe'
$signtool = Find-SdkTool 'signtool.exe'
$package = Join-Path $output 'age-gui-identity.msix'
$publicCert = Join-Path $output 'amgr-development.cer'
$expected = [System.Security.Cryptography.X509Certificates.X509Certificate2]::new($PublicCertPath)
$passwordPtr = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($PfxPassword)
try {
    $plain = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($passwordPtr)
    $pfx = [System.Security.Cryptography.X509Certificates.X509Certificate2]::new($PfxPath, $plain)
    try {
        if (-not $pfx.HasPrivateKey -or $pfx.Subject -ne 'CN=cc.amgr.development' -or $pfx.Thumbprint -ne $expected.Thumbprint) { throw 'Signing key does not match the configured public certificate' }
        $expectedThumbprint = $pfx.Thumbprint
        [IO.File]::WriteAllBytes($publicCert, $pfx.Export([System.Security.Cryptography.X509Certificates.X509ContentType]::Cert))
    } finally { $pfx.Dispose() }
} finally { $plain = $null; [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($passwordPtr); $expected.Dispose() }
$stage = Join-Path ([IO.Path]::GetTempPath()) ('age-gui-msix-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $stage | Out-Null
$certificate = $null
$imported = $false
try {
    $manifestPath = Join-Path $stage 'AppxManifest.xml'
    [xml]$manifest = Get-Content -Raw -LiteralPath (Join-Path $PSScriptRoot 'AppxManifest.xml')
    $manifest.Package.Identity.Version = $PackageVersion
    $ns = [System.Xml.XmlNamespaceManager]::new($manifest.NameTable)
    $ns.AddNamespace('com', 'http://schemas.microsoft.com/appx/manifest/com/windows10')
    $classes = @($manifest.SelectNodes('//com:Class', $ns))
    if ($classes.Count -ne 2) { throw 'Unexpected Explorer command declarations' }
    foreach ($class in $classes) { $class.SetAttribute('Path', "age-modern-$PackageVersion.dll") }
    $manifest.Save($manifestPath)
    Copy-Item -LiteralPath (Join-Path $PSScriptRoot 'Assets') -Destination (Join-Path $stage 'Assets') -Recurse
    $existingPath = 'Cert:\CurrentUser\My\' + $expectedThumbprint
    if (Test-Path -LiteralPath $existingPath) {
        $certificate = Get-Item -LiteralPath $existingPath
        if (-not $certificate.HasPrivateKey) { throw 'Existing certificate in personal store has no private key' }
    } else {
        $certificate = Import-PfxCertificate -FilePath $PfxPath -CertStoreLocation 'Cert:\CurrentUser\My' -Password $PfxPassword
        $imported = $true
    }
    & $makeappx pack /o /nv /d $stage /p $package
    if ($LASTEXITCODE -ne 0) { throw 'Sparse package build failed' }
    & $signtool sign /fd SHA256 /sha1 $certificate.Thumbprint $package
    if ($LASTEXITCODE -ne 0) { throw 'Sparse package signing failed' }
    $signature = Get-AuthenticodeSignature -LiteralPath $package
    if ($null -eq $signature.SignerCertificate -or $signature.SignerCertificate.Thumbprint -ne $certificate.Thumbprint) { throw 'Package signer verification failed' }
} finally {
    if ($imported -and $null -ne $certificate) { Remove-Item -LiteralPath $certificate.PSPath -Force }
    Remove-Item -LiteralPath $stage -Recurse -Force -ErrorAction SilentlyContinue
}
