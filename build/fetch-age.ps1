param(
    [ValidateSet('amd64', 'arm64')]
    [string] $Architecture = 'amd64',
    [Parameter(Mandatory = $true)]
    [string] $Destination,
    [string] $Verifier = 'sigsum-verify'
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

# The version and trust keys are reviewed as source, never obtained from the
# same response as the archive. Verification must succeed before extraction.
$version = (Get-Content -Raw -LiteralPath (Join-Path $PSScriptRoot 'age-version.txt')).Trim()
if ($version -notmatch '^v\d+\.\d+\.\d+$') { throw 'Invalid pinned age version' }
$keys = Join-Path $PSScriptRoot 'age-sigsum-keys.pub'
$policy = Join-Path $PSScriptRoot 'age-sigsum-policy.txt'
$name = "age-$version-windows-$Architecture.zip"
$base = "https://github.com/FiloSottile/age/releases/download/$version"
$stage = Join-Path ([IO.Path]::GetTempPath()) ('age-gui-fetch-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $stage | Out-Null
try {
    $archive = Join-Path $stage $name
    $proof = "$archive.proof"
    Invoke-WebRequest -Uri "$base/$name" -OutFile $archive
    Invoke-WebRequest -Uri "$base/$name.proof" -OutFile $proof

    # Invoke with redirected file input without shell parsing of any path.
    $start = [Diagnostics.ProcessStartInfo]::new()
    $start.FileName = (Get-Command $Verifier -ErrorAction Stop).Source
    $start.UseShellExecute = $false
    $start.RedirectStandardInput = $true
    foreach ($arg in @('-k', $keys, '-p', $policy, $proof)) { $start.ArgumentList.Add($arg) }
    $process = [Diagnostics.Process]::Start($start)
    $inputFile = [IO.File]::OpenRead($archive)
    $pipeError = $null
    try { $inputFile.CopyTo($process.StandardInput.BaseStream) }
    catch { $pipeError = $_ }
    finally {
        $inputFile.Dispose()
        try { $process.StandardInput.Close() }
        catch { if ($null -eq $pipeError) { $pipeError = $_ } }
    }
    $process.WaitForExit()
    if ($process.ExitCode -ne 0) { throw 'Sigsum verification failed' }
    if ($null -ne $pipeError) { throw "Could not provide the archive to the verifier: $pipeError" }

    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $zip = [IO.Compression.ZipFile]::OpenRead($archive)
    try {
        $entries = @($zip.Entries | Where-Object { $_.FullName -eq 'age/age.exe' })
        $licenses = @($zip.Entries | Where-Object { $_.FullName -eq 'age/LICENSE' })
        if ($entries.Count -ne 1 -or $licenses.Count -ne 1) { throw 'Expected exactly one age executable and license in verified archive' }
        New-Item -ItemType Directory -Force -Path $Destination | Out-Null
        $target = Join-Path $Destination 'age.exe'
        $created = @()
        try {
            foreach ($part in @(@($entries[0], $target), @($licenses[0], (Join-Path $Destination 'age-distribution-LICENSE.txt')))) {
                $nameOut = $part[1]
                # CreateNew does not silently overwrite an earlier build.
                $output = [IO.File]::Open($nameOut, [IO.FileMode]::CreateNew, [IO.FileAccess]::Write, [IO.FileShare]::None)
                $created += $nameOut
                try {
                    $source = $part[0].Open()
                    try { $source.CopyTo($output) } finally { $source.Dispose() }
                } finally { $output.Dispose() }
            }
        } catch {
            foreach ($createdFile in $created) { Remove-Item -LiteralPath $createdFile -Force -ErrorAction SilentlyContinue }
            throw
        }
        [PSCustomObject]@{ Version = $version; Architecture = $Architecture; ArchiveSHA256 = (Get-FileHash -Algorithm SHA256 $archive).Hash; Executable = $target }
    } finally { $zip.Dispose() }
} finally {
    Remove-Item -LiteralPath $stage -Recurse -Force -ErrorAction SilentlyContinue
}
