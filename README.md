# Instalink

Lightweight phone ↔ PC bridge: links, files, a synced notepad, and quick convert/compress tools.
One small Windows exe (tray app) + a web page your phone opens. LAN only, no account, no cloud.

## Run

```
.\build.ps1      # tests + builds instalink.exe
.\install.ps1    # optional: installs for your user and starts it
```

1. Start `instalink.exe`. A tray icon appears (maybe under the `^` arrow). Allow **Private networks** in the Windows Firewall prompt.
2. Tray → **Open Instalink** → **Devices** tab → scan the QR with your iPhone camera (same Wi-Fi). Each code works once, for 5 minutes.
3. In Safari: Share → **Add to Home Screen** for an app-like icon.

## iPhone share sheet

Safari can't receive shares from other apps, so use a Shortcut (Devices tab shows the exact URLs):
new Shortcut → *Show in Share Sheet* → **Get Contents of URL** → URL `http://<pc-ip>:8765/api/send?t=<your token>`, Method POST, Request Body *File* = *Shortcut Input*.

## Features

| | |
|---|---|
| Inbox | Send links/text/files either way; live updates; history |
| Notes | Synced, autosaved; simultaneous edits keep a "conflict copy"; edits made while offline queue and sync on reconnect |
| Watch folder | Drop a file in the *send folder* (tray menu) → it appears on the phone |
| Convert | Per-file **Convert ▾**: HEIC/WebP/PNG→JPG, PNG, resize, compress; PDF merge / extract pages / compress; video compress, audio→MP3 (needs FFmpeg; auto-detected, or one-click install) |
| Clipboard | **Ctrl+Alt+C** sends the PC clipboard to the phone. Optional auto-sync in settings (off by default) |
| Quick note | **Ctrl+Alt+N** |
| Tray | Start with Windows, auto-open links from phone, open folders |

## Security model

- Binds to the LAN. Anything not on the PC itself needs a device token (issued by QR pairing); revoke devices on the PC.
- Settings, pairing and installing tools are PC-only.
- Traffic is plain HTTP on your Wi-Fi. Don't use on untrusted networks.

## Known limits

- iOS can't push to a closed page: items appear when you open Instalink again.
- The page itself isn't cached for offline use (that requires HTTPS on iOS); only note edits made while the page is open are queued.
- Data lives in `%APPDATA%\Instalink`; received files in `Downloads\Instalink` (configurable).
