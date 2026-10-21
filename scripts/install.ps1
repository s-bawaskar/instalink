# Per-user install (no admin needed): copies the exe, adds a Start Menu shortcut, starts it.
# Remove with:  .\install.ps1 -Uninstall
param([switch]$Uninstall)
$ErrorActionPreference = 'Stop'
$dest = Join-Path $env:LOCALAPPDATA 'Programs\Instalink'
$lnk  = Join-Path $env:APPDATA 'Microsoft\Windows\Start Menu\Programs\Instalink.lnk'

Get-Process instalink -ErrorAction SilentlyContinue | Stop-Process -Force
Start-Sleep -Milliseconds 500

if ($Uninstall) {
    Remove-Item $lnk -ErrorAction SilentlyContinue
    reg delete 'HKCU\Software\Microsoft\Windows\CurrentVersion\Run' /v Instalink /f 2>$null | Out-Null
    Remove-Item $dest -Recurse -Force -ErrorAction SilentlyContinue
    'Removed. Your notes and history are kept in %APPDATA%\Instalink (delete it to wipe them).'
    return
}

New-Item -ItemType Directory -Force $dest | Out-Null
Copy-Item (Join-Path (Split-Path $PSScriptRoot) 'instalink.exe') $dest -Force
$s = (New-Object -ComObject WScript.Shell).CreateShortcut($lnk)
$s.TargetPath = Join-Path $dest 'instalink.exe'
$s.Save()
Start-Process (Join-Path $dest 'instalink.exe')
'Installed to ' + $dest + '. Look for the Instalink icon in the system tray (it may be under the ^ arrow).'
'Right-click it -> "Start with Windows" to launch at login.'
