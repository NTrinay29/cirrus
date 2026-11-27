# Cirrus

**Turn any old phone, laptop or PC into your own Google Drive.** Install one app, sign in once, and your files are reachable from any browser, anywhere in the world.

- **One install:** Android, Windows or macOS (Linux and Raspberry Pi work too)
- **Drive-style web app:** upload (files, folders, drag-and-drop), download, zip download, photo and video previews, thumbnails, search, rename, move, Trash
- **Access from anywhere:** an embedded Tailscale node gives each device a private link plus an optional **public HTTPS link** (Tailscale Funnel). No router setup or port forwarding, and it works behind Jio/Airtel CGNAT
- **Share links:** send a file or folder to anyone, with optional expiry and a download count
- **Works as a drive:** built-in WebDAV for Finder, Windows Explorer and phone file managers
- **Runs on its own:** starts at boot/login, keeps the device awake, restarts itself if it crashes

## How it works

```
┌──────────── storage device (old phone / PC / Mac) ────────────┐
│  Cirrus app                                                   │
│   └─ cirrus (one Go binary)                                   │
│       ├─ web UI + file API + share links + WebDAV  (:8080)    │
│       └─ embedded Tailscale node (tsnet)                      │
│            ├─ http://<device>.<tailnet>.ts.net   (private)    │
│            └─ https://<device>.<tailnet>.ts.net  (public)     │
│  Storage folder  e.g. /storage/emulated/0/Cirrus  or ~/Cirrus  │
└───────────────────────────────────────────────────────────────┘
          ▲                         ▲
   any browser, anywhere     your devices on Tailscale
```

The same Go program runs on every platform. On Android it's bundled inside a small native app that keeps it running as a foreground service. Tailscale's `androidbin` support lets it run there as a plain binary, so there's no Java/Go bridge.

## First run

1. Install and open Cirrus.
   - **Android:** allow notifications, "All files access" and "unrestricted battery" when asked.
   - **Windows/macOS:** your browser opens the setup page.
2. Name the device, choose the storage folder, and set a password.
3. Click **Connect**, then **Sign in to Tailscale** (Google, Microsoft, GitHub or Apple; free).
4. Copy **your link**, e.g. `https://old-pixel.tail1234.ts.net`. Open it on any phone or computer and sign in with your Cirrus password.

If the public link needs one more step, Cirrus shows a one-click link to turn on HTTPS/Funnel for your Tailscale account and picks the change up automatically.

## Building

All installers are built by GitHub Actions (`.github/workflows/build.yml`):

1. Push this folder to a GitHub repository.
2. Open the **Actions** tab. Each push builds Windows `.exe`, macOS `.app` (Apple Silicon and Intel), Linux binaries and the Android `.apk` as downloadable artifacts.
3. Push a tag like `v0.1.0` to publish them as a GitHub Release.

Locally:

```bash
scripts/build.sh            # all platforms → dist/ (needs Go; downloads a newer toolchain automatically)
scripts/build-android.sh    # APK → dist/Cirrus-android.apk (needs Android SDK + Gradle, or open android/ in Android Studio)

# quick dev run on your computer, no Tailscale:
go run -tags notailscale ./cmd/cirrus --data-dir ./.dev --storage ./.dev/files
go test -tags notailscale ./...
```

## Project layout

| Path | What |
|---|---|
| `cmd/cirrus` | Entry point: flags, single-instance check, autostart, logging |
| `internal/server` | HTTP API, sessions, files, uploads, zip, thumbnails, Trash, shares, WebDAV |
| `internal/tunnel` | Embedded Tailscale: sign-in flow, private and public (Funnel) listeners |
| `internal/config` | Settings in `config.json`, password hashing (PBKDF2-SHA256) |
| `internal/autostart` | Start at login (Windows Run key, macOS LaunchAgent, Linux XDG); keep awake |
| `internal/webdav` | Vendored `golang.org/x/net/webdav` (BSD licence) |
| `web/` | The web UI: plain HTML/CSS/JS, embedded in the binary, no build step |
| `android/` | Kotlin app: foreground service, boot receiver, permission flow, WebView |

## Security notes

- Setup can only be completed **on the device itself**, so nobody else on your Wi-Fi can claim it.
- Login is rate-limited (10 tries per 15 minutes per IP), sessions are signed and HttpOnly, and changing the password signs out every other device.
- Mutating API calls need an `X-Cirrus` header (CSRF protection). Uploaded HTML/SVG files are served sandboxed.
- Paths are confined to the storage folder, including through symlinks.
- With the public link on, **your password is what protects your files**. Use a strong one. The private Tailscale link is safer if you only use your own devices.

## Known limits (v0.1)

- One user per device. Each device is its own cloud, with no merged view across devices yet.
- Thumbnails cover JPEG, PNG and GIF. HEIC/WebP show the original image instead.
- iPhone/iPad can open Cirrus in the browser but can't host it (iOS stops background servers).
- Installers are unsigned: Windows SmartScreen and macOS Gatekeeper warn on first open ("More info → Run anyway" / System Settings → "Open Anyway"). Code signing needs paid developer certificates.
- Funnel has bandwidth limits set by Tailscale. Large media streams best over the private link.
