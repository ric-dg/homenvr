# HomeNVR v2

Cross-platform rewrite of [HomeNVR v1](https://github.com/ric-dg/homenvr-v1)
in Go. v1 (Python, v0.1.1) is complete and kept as the reference.

**Status: feature-complete.** A single static Go daemon (`homenvrd`) replaces
all v1 Python glue: config, supervisor (go2rtc + per-camera ffmpeg/mic
processes), motion/sound gating for event recordings, continuous/combined
recording, retention, watchdog, and an embedded control panel with the
recordings browser. `-gen-yaml` output is byte-identical to v1's go2rtc.yaml,
and it was smoke-tested live (go2rtc spawn, status/recordings/shutdown API,
clean exit). ffmpeg and go2rtc remain external tools; the mic capture,
motion detector and audio capture are native Go.

## Quick start (Windows)

1. Install [Go](https://go.dev/dl/) and [WinSW](https://github.com/winsw/winsw/releases) (any recent 2.x).
2. From the repo root, in an **elevated** PowerShell:

   ```powershell
   .\packaging\service\install-service.ps1 -WinSW C:\path\to\WinSW-x64.exe -ServiceDir C:\Tools\homenvr
   ```

   This builds both binaries, registers the `homenvrd` service, and creates a
   **HomeNVR Tray** shortcut in your Startup folder.
3. Copy `config.example.jsonc` to `C:\Tools\homenvr\config.jsonc` and edit
   paths/cameras, then start the service:

   ```powershell
   sc.exe start homenvrd
   ```

4. Log out/in (or run the Startup shortcut once) — the tray icon appears in
   your system tray. Right-click it → **Open Panel**.

The tray auto-detects a `tray.json` next to its exe; if none exists, use
tray menu → **Setup Config**, or just let it use the defaults
(panel `https://127.0.0.1:8080`, browser opens `http://127.0.0.1:8080`).

## Tray helper

`cmd/homenvrd-tray` is a small cross-platform status icon that runs in the
user session and talks to the panel API (built on
[fyne.io/systray](https://github.com/fyne-io/systray)):

| Feature | Detail |
|---|---|
| Status icon | green = all cameras up, orange = partial, red = disconnected, blue = starting |
| Theme-aware | darker palette when Windows light mode is on |
| Tooltip | camera count + names (up to 4) |
| Toast notifications | server down / back online / camera issue state changes |
| Open Panel / Logs | default browser via configurable URL (`open_url`) |
| Open Live View | go2rtc web UI (port read from `/api/status`) |
| Service actions | Stop / Start / Restart, Run Retention |
| Log peek | last 5 lines of service/go2rtc/alert logs as a toast |
| Config | Edit Config (default editor), Reload Config (no restart), Setup Config (creates starter file) |
| Auto-start | per-user registry Run key toggle, right from the menu |

Configuration resolves in order: defaults → `tray.json` (next to the exe,
or `-config`) → flags. Example `tray.json`:

```json
{
  "panel": "https://192.168.1.10:8080",
  "open_url": "http://192.168.1.10:8080",
  "skip_verify": true
}
```

Flags: `-panel`, `-open-url`, `-skip-verify`, `-config`, `-print-config`,
`-no-singleton`. The tray keeps ~16 MB RSS idle.

## Why a rewrite

- One static binary per platform, no Python runtime to install.
- Same config + daemon surface on Windows (WinSW), Linux (systemd),
  macOS (launchd).
- Typed supervisor/watchdog instead of script glue.

ffmpeg and go2rtc stay for capture (they do the real work); v2 reimplements
the glue: config, supervisor, watchdog, motion/sound gating, retention,
control panel, and the per-OS service layer.

## Layout

```
cmd/homenvrd/        entry point (CLI, service mode, version)
cmd/homenvrd-tray/   cross-platform tray helper (fyne.io/systray)
internal/config/     JSONC config load/validate/hot-reload
internal/proc/       process tree management + graceful kill (taskkill)
internal/sleepctx/   cancellable timers for supervisor loops
internal/supervisor/ child process management (ffmpeg, go2rtc, mic)
internal/mic/        audio capture + level gating (native Go, no deps)
internal/motion/     motion/sound gating for event recordings
internal/recorder/   event / continuous / combined recording loops
internal/retention/  rolling deletion by retain_hours
internal/watchdog/   health probes + alerts (ntfy)
internal/web/        control panel (embedded HTTP server)
packaging/service/   WinSW service install + shared helper module
scripts/             dev-ops helpers (status/probe/deploy/restart/...)
```

On Windows the mic is captured natively by the daemon: WASAPI by default,
with a WDM-KS (kernel streaming) fallback when the audio policy layer exposes
no endpoint for the configured device (see `mic.backend` in the config:
`"ks"`, `"wasapi"`, or `""` for auto). The Brio-class webcam mic is never a
DirectShow device, so the old ffmpeg `-f dshow` path cannot open it.

## Run

```powershell
cp config.example.jsonc config.jsonc   # edit paths/cameras
.\homenvrd.exe -config config.jsonc -yaml go2rtc.yaml
```

- Control panel: `http://localhost:8080` (config `web.port`, `web.bind`).
- Live view + go2rtc web UI: `http://localhost:1984` (config `go2rtc.api_port`).
- Recordings: `GET /api/recordings`, playback via
  `GET /api/recordings/{camera}[/combined]/{file}` (Range-supported MP4).
- Stop gracefully: `POST /api/shutdown` (panel "Shutdown" button).

### Web-only operations (no desktop, no UAC)

The panel covers service administration, because the daemon runs as the
service account - every operation below works from any browser, fully
headless:

| Action | Endpoint | Panel |
|---|---|---|
| Config edit + hot reload | `GET/PUT /api/config` | Config tab |
| Restart service | `POST /api/restart` | Status → Restart service |
| Run retention now | `POST /api/retention/run` | Status → Run retention |
| Log tails | `GET /api/logs?name=service\|alert\|go2rtc\|go2rtc.err` | Logs tab |
| Stop service | `POST /api/shutdown` | Status |
| Self-update binary | `POST /api/update` (raw exe body) | Status → Upload & restart |

Restart works because the daemon exits with a reserved non-zero code that
WinSW's `onfailure action="restart"` turns into a restart. Self-update stages
the uploaded exe, spawns a detached PowerShell helper, then exits; the helper
swaps the binary and starts the service (`update.log` next to the exe records
its progress). Set `web.bind` to `0.0.0.0` or a LAN/VPN IP to reach the panel
remotely - keep `127.0.0.1` unless the network is trusted, since the panel
can restart and replace the daemon.

## Windows service

Requires [WinSW](https://github.com/winsw/winsw/releases) (any recent 2.x).
From an elevated shell, with `go` available in PATH:

```powershell
.\packaging\service\install-service.ps1 -WinSW C:\path\to\WinSW-x64.exe -ServiceDir C:\Tools\homenvr
.\packaging\service\homenvr-on.ps1 -Confirm
.\packaging\service\homenvr-off.ps1 -Confirm
```

`install-service.ps1` builds `homenvrd.exe` and `homenvrd-tray.exe`, stages
them under `-ServiceDir` with the WinSW binary and rendered XML, and registers
service `homenvrd` (Automatic start, restart on failure, rolled logs). By
default it also creates a `HomeNVR Tray.lnk` in the startup folder and on the
desktop pointing at the tray; tick them off with
`-StartupShortcut:$false`/`-DesktopShortcut:$false`. The scripts derive their
paths dynamically - install dir, log dir and ports all come from the
installed service and `config.jsonc`, so nothing is host-specific.
`-ServiceDir` is only required for a fresh install; an existing service is
relocated automatically. `-NoBuild` skips the build, `-Uninstall` removes the
service and the tray shortcuts, and `-ConfigPath`/`-YAMLPath` override where
config and the generated go2rtc.yaml are staged. The daemon runs under
LocalSystem and resolves ffmpeg/ffprobe/go2rtc by bundled copy, PATH, then
scoop, so no service-specific environment is required.

### Dev-ops helpers

`scripts/homenvr.ps1` wraps the service scripts and adds diagnostics. Run it
from a normal prompt; the commands that touch the service elevate themselves
(accept the UAC prompt):

```powershell
.\scripts\homenvr.ps1 status            # service state + process tree
.\scripts\homenvr.ps1 probe             # + log tails + go2rtc /api/streams
.\scripts\homenvr.ps1 det-repro         # run the detector's ffmpeg pipe standalone
.\scripts\homenvr.ps1 start | stop      # start/stop the service
.\scripts\homenvr.ps1 restart           # stop, kill orphans, start
.\scripts\homenvr.ps1 deploy            # build, swap binary, restart
```

`det-repro` runs the motion detector's exact ffmpeg command with stderr
captured (the daemon discards it) and reports frames per second - it tells
you whether a "detector stream lost" problem is the RTSP/go2rtc feed or the
daemon's frame reading.

## Build & test

```powershell
go build ./...
go vet ./...
go test ./...
go build -o homenvrd.exe ./cmd/homenvrd
```

Useful right now:

```powershell
homenvrd.exe -dump-config -config path\to\config.jsonc   # effective config as JSON
homenvrd.exe -validate-config -config path\to\config.jsonc
homenvrd.exe -gen-yaml -config path\to\config.jsonc      # go2rtc.yaml output
```

Cross-compile (no CGO):

```powershell
$env:GOOS="linux"; $env:GOARCH="arm64"; go build -o homenvrd ./cmd/homenvrd
```

`go build ./...` passes on Windows and Linux. The tray helper builds natively
on Windows (pure Go) and Linux (needs `libayatana-appindicator` + pkg-config
for CGO); macOS needs a Mac (Cocoa). On machines without those, the tray is
simply not built — the daemon itself has no such requirement.

## Roadmap

Kept deliberately cheap and settings-gated; nothing here runs unless you turn
it on.

- **Federation** - multiple HomeNVR hosts share a timeline and clips. The
  panel API is the seam: cross-host config is untrusted by design, so
  federation peers would be read-only (status + recordings, no admin).
- **Per-camera tray actions** - the panel API exposes only stop-all/start-all;
  per-camera endpoints would unlock a per-camera tray submenu.
- **Pre-roll buffer** - a short pre-event buffer via libx264 flat .ts or the
  recorder's ring buffer. Breaking change: event and live would share one
  timeline clock, so multi-camera timestamps interleave.
- **Detection zones + object detection** - would follow lightNVR, but object
  detection (ONNX) conflicts with the stdlib-only + efficiency goals, so it
  stays deferred unless the requirement appears.

## Conventions

- Stdlib-first: third-party modules only where the platform demands it
  (`fyne.io/systray` for the tray, `golang.org/x/sys` for registry/Win32,
  `fsnotify` for log tailing, compression libs for static asset serving).
- `internal/` packages are not importable outside the module.
- Live config and logs are never committed (see `.gitignore`).
