# Instalink

Lightweight phone ↔ PC bridge: links, files, a synced notepad, and quick convert/compress tools.
One small Windows exe (tray app) + a web page your phone opens. LAN by default, no account, no cloud (an optional self-hosted relay is described below).

## Why this exists

Two everyday annoyances:

1. **Moving things between phone and PC.** Links, snippets, photos and files ended up in WhatsApp "message yourself" chats, email drafts or cables, just to get from one device to the other.
2. **Converting files.** HEIC photos, PDFs and videos meant opening a converter website and uploading private files to a stranger's server, usually behind ads and size limits.

Instalink replaces both with one small program on the PC: send anything to the other device, and convert it on the spot. It stays on the home Wi-Fi, needs no account, and nothing is uploaded anywhere.

## How it was built

The problem, the constraints and the product decisions are mine: lightweight (one small exe), LAN-only, no cloud, and nothing that needs a separate install unless it is optional (FFmpeg is downloaded on demand). I use it every day on my own PC and iPhone, and most of the later work came from what broke there: the PC page not updating when the phone sent something, the home-screen icon losing its login (iOS gives home-screen apps their own empty storage), and iOS refusing background clipboard access, which is why phone-to-PC clipboard sync was dropped.

I wrote this with AI assistance (Claude Code); the design, testing on real devices and decisions are mine, and I take responsibility for the code.

The tests in `internal/` cover the parts that are easiest to get subtly wrong: image orientation, crop/resize, PDF tools and conversions.

## Install

**Easiest:** download `instalink-windows.zip` from the [Releases](../../releases) page, unzip, and run `install.ps1`
(right-click → *Run with PowerShell*). It installs for your user (no admin) and starts the app. Or just run `instalink.exe` directly.

**From source** (needs Go: `winget install GoLang.Go`):

```
.\scripts\build.ps1      # tests + builds instalink.exe in the repo root
.\scripts\install.ps1    # optional: installs for your user and starts it
```

Windows only. The exe isn't code-signed, so SmartScreen may warn on first run: click **More info → Run anyway**. Building from source needs Go 1.27 or newer (see `go.mod`). Uninstall with `.\scripts\install.ps1 -Uninstall`.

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
| Convert | Format tiles (JPG/PNG/WebP/BMP/TIFF/PDF, MP3/WAV/OGG/M4A/MP4/WebM, zip/unzip, md→html, csv↔json), resize, compress, **crop**; PDF merge / extract pages / compress; batch + zip-all. Video/audio need FFmpeg (auto-detected, or one-click install) |
| Radial wheel | **Ctrl+press and slide** (mouse), **right-click**, or **long-press** (touch) on a file in the Inbox → a wheel of everything it can become; release on one to run it |
| Presets | One-tap recipes (chat, Instagram, thumbnail, best-quality JPG, small video…) in every convert menu; add your own in Devices → Presets |
| Auto-convert folders | Devices → Auto-convert folders: drop a file in the folder and it's converted (results in `Converted`, originals in `Done`), optionally sent to the phone |
| Explorer | Devices → *Explorer right-click menu & Send to*: right-click any file → **Convert with Instalink** (opens the Convert tab with it loaded) or **Send to phone**. Windows 11: under *Show more options* |
| Command line | `instalink convert photo.heic jpg`, `instalink convert a.png --preset chat`, `instalink compress file.pdf`, `instalink formats file` — `--out`, `--max`, `--quality`, `--send`. Works from any terminal |
| Paste & copy | Paste text/images/files into the message box (Ctrl+V; long-press → Paste on iPhone); the copy button on a received file puts it on the PC clipboard (file + image) |
| Clipboard | **Ctrl+Alt+C** sends the PC clipboard to the phone. Optional auto-sync in settings (off by default) |
| Quick note | **Ctrl+Alt+N** |
| Tray | Start with Windows, auto-open links from phone, open folders |

## Project layout

```
cmd/instalink/       entry point: flags, single-instance check, wiring
internal/app/        server: state (store.go), HTTP API grouped by feature (pair, inbox, tools,
                     notes, events, settings, ext, static), background loops (watch, rules,
                     clipboard) and the tray (desktop_windows.go)
internal/convert/    conversion engine — images, PDF, FFmpeg, archives, text, presets.
                     No server dependency: the app, the CLI and the folder rules all call convert.Run
internal/cli/        instalink convert | compress | formats
internal/winos/      Windows-only glue: clipboard (text, files, images), Explorer menu, autostart, hotkeys
web/                 the UI the phone and PC load: index.html, app.css, app.js (embedded in the exe)
scripts/             build.ps1, install.ps1
```

Data lives in `%APPDATA%\Instalink` (state, logs, optional FFmpeg); received files in `Downloads\Instalink` (configurable).

## Optional: permanent address via your own VPS

By default the phone reaches the PC at its Wi-Fi address, which changes when your router hands out a new IP (and breaks the home-screen icon). If you have a small VPS with a domain, the PC can dial out to it over SSH and publish itself at a fixed `https://` address that works from anywhere. Nothing runs unless you create the config file.

1. **VPS:** create a restricted user and put a *new* key pair's public key in its `authorized_keys` with
   `restrict,port-forwarding,permitlisten="127.0.0.1:18765"` in front (no shell). Add an nginx server block for your domain that proxies to `http://127.0.0.1:18765` (get TLS with certbot). Turn off the access log for it: pairing tokens appear in URLs.
2. **PC:** save the private key somewhere safe and create `%APPDATA%\Instalink\tunnel.json`:

```json
{
  "host": "your.vps.example.com",
  "user": "tunneluser",
  "keyFile": "tunnel_key",
  "hostKey": "ssh-ed25519 AAAA... (the VPS host key, from ssh-keyscan)",
  "remotePort": 18765,
  "publicUrl": "https://link.example.com"
}
```

3. Restart Instalink. The pairing QR now uses `publicUrl`. The host key is pinned, so a fake server can't take over the tunnel.

Tunnelled requests are always treated as remote (never as "this PC"), so they need a paired device token like any other phone. Use a dedicated key for this; never reuse your admin key.

## Security model

- Binds to the LAN. Anything not on the PC itself needs a device token (issued by QR pairing); revoke devices on the PC.
- Settings, pairing and installing tools are PC-only.
- Traffic is plain HTTP on your Wi-Fi. Don't use on untrusted networks. (Over the optional relay it is HTTPS.)

## Known limits

- iOS can't push to a closed page: items appear when you open Instalink again.
- The page itself isn't cached for offline use (that requires HTTPS on iOS); only note edits made while the page is open are queued.

## License

[MIT](LICENSE)
