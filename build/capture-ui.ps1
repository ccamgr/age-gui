param([Parameter(Mandatory = $true)][string] $Executable,
      [Parameter(Mandatory = $true)][string] $OutputFile)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing
Add-Type @'
using System;
using System.Runtime.InteropServices;
public static class CaptureWindow {
  [StructLayout(LayoutKind.Sequential)] public struct Rect { public int Left, Top, Right, Bottom; }
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out Rect r);
  [DllImport("user32.dll")] public static extern bool PrintWindow(IntPtr h, IntPtr dc, uint flags);
}
'@
# An empty disposable profile ensures screenshots never contain user settings.
$oldAppData = $env:APPDATA
$env:APPDATA = Join-Path $env:RUNNER_TEMP ('age-gui-ui-profile-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $env:APPDATA | Out-Null
$process = $null
try {
    $process = Start-Process -FilePath $Executable -PassThru
    $deadline = [DateTime]::UtcNow.AddSeconds(20)
    do {
        $process.Refresh()
        if ($process.HasExited) { throw 'Application exited before its window appeared' }
        if ($process.MainWindowHandle -ne [IntPtr]::Zero) { break }
        Start-Sleep -Milliseconds 200
    } while ([DateTime]::UtcNow -lt $deadline)
    if ($process.MainWindowHandle -eq [IntPtr]::Zero) { throw 'Application window did not appear' }
    Start-Sleep -Milliseconds 800
    $rect = [CaptureWindow+Rect]::new()
    if (-not [CaptureWindow]::GetWindowRect($process.MainWindowHandle, [ref]$rect)) { throw 'Cannot get window bounds' }
    $width = $rect.Right - $rect.Left
    $height = $rect.Bottom - $rect.Top
    if ($width -le 0 -or $height -le 0 -or $width -gt 4096 -or $height -gt 4096) { throw 'Invalid window bounds' }
    $bitmap = [Drawing.Bitmap]::new($width, $height)
    $graphics = [Drawing.Graphics]::FromImage($bitmap)
    try {
        $dc = $graphics.GetHdc()
        try { $ok = [CaptureWindow]::PrintWindow($process.MainWindowHandle, $dc, 2) } finally { $graphics.ReleaseHdc($dc) }
        if (-not $ok) { throw 'Windows could not render the application window' }
        $bitmap.Save($OutputFile, [Drawing.Imaging.ImageFormat]::Png)
    } finally { $graphics.Dispose(); $bitmap.Dispose() }
} finally {
    if ($process -and -not $process.HasExited) { $process.Kill(); $process.WaitForExit() }
    Remove-Item -LiteralPath $env:APPDATA -Recurse -Force -ErrorAction SilentlyContinue
    $env:APPDATA = $oldAppData
}
