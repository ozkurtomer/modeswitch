<div align="center">

<img src="assets/banner.png" alt="modeswitch — one command to change your whole desktop's mood" width="100%">

Launch the apps you need, gently close the ones you don't, open your tabs,
silence notifications and run your scripts — then undo it all with `modeswitch back`.

[![CI](https://github.com/ozkurtomer/modeswitch/actions/workflows/ci.yml/badge.svg)](https://github.com/ozkurtomer/modeswitch/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/ozkurtomer/modeswitch?color=blue)](https://github.com/ozkurtomer/modeswitch/releases)
[![Go Report Card](https://goreportcard.com/badge/github.com/ozkurtomer/modeswitch)](https://goreportcard.com/report/github.com/ozkurtomer/modeswitch)
[![Go Reference](https://pkg.go.dev/badge/github.com/ozkurtomer/modeswitch.svg)](https://pkg.go.dev/github.com/ozkurtomer/modeswitch)
![Platforms](https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows-lightgrey)
[![License: MIT](https://img.shields.io/badge/license-MIT-green.svg)](LICENSE)
[![Stars](https://img.shields.io/github/stars/ozkurtomer/modeswitch?style=social)](https://github.com/ozkurtomer/modeswitch/stargazers)

<img src="assets/demo.gif" alt="modeswitch demo: dry-run, switching to work mode, status and rollback" width="820">

```bash
modeswitch work     # 💼  editor + Slack up, Discord & Steam down, DND on
modeswitch chill    # 🎮  Spotify + Discord up, work apps down, DND off
modeswitch focus --for 50m   # 🎯  pomodoro: focus now, everything comes back in 50 minutes
modeswitch back     # ↩️  undo the last switch, exactly
```

[Install](#install) · [Quick start](#quick-start) · [Configuration](#configuration) · [Automation](#automation) · [Integrations](#integrations) · [Community profiles](#community-profiles) · [Commands](#commands)

</div>

---

## Why?

You open the same 6 apps, 4 tabs and 2 Docker containers every morning — and close
Discord, Steam and Spotify by hand when it's time to focus. At 6 pm you do it all in
reverse. **modeswitch turns that ritual into a single command**, described in one
readable TOML file, with a dry-run preview and a real undo button.

- ⚡ **One command, whole context** — apps, browser tabs, Do Not Disturb and shell scripts.
- 🫶 **Gentle by default** — apps are *asked* to quit, so they can save your work. Nothing is force-killed unless you opt in.
- ↩️ **Real rollback** — every change is journaled; `modeswitch back` reverts exactly what was changed, nothing more.
- 👀 **Dry-run everything** — `--dry-run` shows the plan without touching a thing.
- 🧠 **Smart & idempotent** — already-running apps aren't relaunched, closed apps aren't re-closed.
- 🛡️ **Never crashes halfway** — one failing step is reported in red; every other step still runs.
- 🪄 **`modeswitch init`** — scans the apps you have open right now and writes a starter config for you.
- 🧬 **Profile inheritance & per-OS overrides** — one config file for your Mac, Linux box and Windows PC.
- ⏱️ **Timed modes** — `modeswitch focus --for 50m` rolls itself back when the timer ends.
- 📅 **Runs itself** — switch on a schedule or whenever your calendar says you're in a meeting.
- 🪟 **Window layouts** — put your editor left and your terminal right, every time.
- 💬 **Slack & Spotify** — set your Slack status and start the right playlist with the mode.
- 🧩 **Community profiles** — `modeswitch profile add pomodoro` and you're done.
- 📦 **Single static binary** — no runtime, starts in milliseconds; the background daemon is optional.

## How it compares

| | Doing it by hand | Shell aliases / scripts | OS Focus modes | **modeswitch** |
|---|:---:|:---:|:---:|:---:|
| Launch & quit apps | 😩 | ✅ | ❌ | ✅ |
| Open a set of tabs | 😩 | ✅ | ❌ | ✅ |
| Do Not Disturb | 😩 | ⚠️ per-OS hacks | ✅ | ✅ |
| Undo exactly what changed | ❌ | ❌ | ⚠️ DND only | ✅ |
| Dry-run preview | — | ❌ | ❌ | ✅ |
| Timed modes & schedules | ❌ | ⚠️ cron | ⚠️ schedules only | ✅ |
| Meeting mode from your calendar | ❌ | ❌ | ❌ | ✅ |
| Window layouts | 😩 | ❌ | ❌ | ✅ |
| Slack status & Spotify playlist | 😩 | ⚠️ | ❌ | ✅ |
| Same config on macOS, Linux & Windows | — | ❌ | ❌ | ✅ |
| Keeps going when one step fails | — | ⚠️ | — | ✅ |

## Demo

```console
$ modeswitch work
▸ Switching to 💼 work  (from chill)
  ✔ on_exit  docker compose -f ~/code/api/docker-compose.yml stop
  ✔ dnd      Do Not Disturb → on
  ✔ quit     Discord
  • quit     Steam                not running
  ✔ launch   Visual Studio Code
  • launch   Slack                already running
  ✔ open     https://github.com/pulls
  ✔ open     https://linear.app
  ✔ run      docker compose -f ~/code/api/docker-compose.yml up -d   Container api-db-1  Started

✨ work active in 2.4s
  7 done · 2 skipped · undo with `modeswitch back`
```

Something goes wrong? You get a clear, colored report — and the rest still happens:

```console
$ modeswitch meeting
▸ Switching to 🎥 meeting  (from work)
  ✔ dnd      Do Not Disturb → on
  ✔ quit     Spotify
  ✖ launch   zoom.us              Unable to find application named 'zoom.us'
  ✔ open     https://calendar.google.com

⚠ meeting active with 1 failed step(s)
  3 done · 0 skipped · run `modeswitch doctor` for help
```

Preview first, change nothing:

```console
$ modeswitch chill --dry-run
▸ Dry run: switching to 🎮 chill  (from work)
  ○ on_exit  docker compose -f ~/code/api/docker-compose.yml stop
  ○ dnd      Do Not Disturb → off
  ○ quit     Slack
  ○ quit     Visual Studio Code
  ○ launch   Spotify
  ○ launch   Discord
  ○ open     https://www.youtube.com

○ 7 step(s) would run, 0 skipped. Nothing was changed.
```

## Install

| Platform | Command |
|---|---|
| 🍎🐧 **macOS / Linux** | `curl -fsSL https://raw.githubusercontent.com/ozkurtomer/modeswitch/main/scripts/install.sh \| sh` |
| 🍺 **Homebrew** (macOS) | `brew tap ozkurtomer/modeswitch https://github.com/ozkurtomer/modeswitch && brew install --cask modeswitch` |
| 🪣 **Scoop** (Windows) | `scoop bucket add modeswitch https://github.com/ozkurtomer/modeswitch; scoop install modeswitch` |
| 🪟 **Windows** (PowerShell) | `irm https://raw.githubusercontent.com/ozkurtomer/modeswitch/main/scripts/install.ps1 \| iex` |
| 🐹 **Go** (any OS, 1.22+) | `go install github.com/ozkurtomer/modeswitch/cmd/modeswitch@latest` |
| 📦 **Binaries** | Download from [Releases](https://github.com/ozkurtomer/modeswitch/releases/latest) — macOS, Linux, Windows · amd64 & arm64 |

> **Note for Homebrew users:** the binary isn't notarized yet, so if macOS blocks the first run, allow it once with
> `xattr -d com.apple.quarantine "$(which modeswitch)"`. The curl installer doesn't need this.

Then enable tab completion for your mode names (optional):

```bash
modeswitch completion zsh  > "${fpath[1]}/_modeswitch"   # or bash / fish / powershell
```

## Quick start

```bash
modeswitch init              # scans your open apps → ~/.config/modeswitch/profiles.toml
modeswitch edit              # tweak it in $EDITOR (validated on save)
modeswitch work --dry-run    # see the plan
modeswitch work              # go!
modeswitch status            # what's active, since when, what changed
modeswitch back              # undo
```

<p align="center"><img src="assets/init.gif" alt="modeswitch init scanning running apps and generating profiles" width="760"></p>

## Configuration

Profiles live in **`~/.config/modeswitch/profiles.toml`** (`%AppData%\modeswitch\profiles.toml` on Windows).
Override with `--config <path>` or `$MODESWITCH_CONFIG`. Every `[profiles.<name>]` table becomes a command.

```toml
[settings]
browser = ""                  # "" = system default, or "Firefox", "Google Chrome"…
quit_grace_seconds = 5        # time apps get to close (and ask you to save)
force_quit = false            # kill apps that ignore the request? off by default
command_timeout_seconds = 60
notify = true                 # desktop notification after each switch

# Shared rules — other profiles inherit them with `extends`
[profiles.calm]
quit = ["Discord", "Steam", "Telegram"]

[profiles.work]
extends = "calm"
icon = "💼"
description = "Deep work: editor, terminal, team chat"
dnd = true
launch = ["Visual Studio Code", "iTerm", "Slack"]
urls = ["https://github.com/pulls", "https://linear.app"]
run = [
  "docker compose -f ~/code/api/docker-compose.yml up -d",
  "osascript -e 'set volume output volume 30'",
]
on_exit = ["docker compose -f ~/code/api/docker-compose.yml stop"]

# Same profile on Linux — app names differ, so override them
[profiles.work.os.linux]
launch = ["code", "gnome-terminal", "slack"]

[profiles.focus]
extends = "work"              # everything from work…
icon = "🎯"
quit = ["Slack", "Mail"]      # …but Slack is closed instead of opened
urls = []                     # and no tabs

[profiles.chill]
icon = "🎮"
dnd = false
launch = ["Spotify", "Discord", "Steam"]
quit = ["Slack", "Visual Studio Code"]
urls = ["https://www.youtube.com"]
```

👉 A complete, commented example lives in [`examples/profiles.toml`](examples/profiles.toml).

### Profile keys

| Key | Type | What it does |
|---|---|---|
| `icon` | string | Emoji shown in output, `list` and `status --short` |
| `description` | string | Shown in `modeswitch list` and shell completion |
| `extends` | string | Inherit another profile's settings (lists are merged) |
| `dnd` | bool | Turn Do Not Disturb on / off (omit to leave it alone) |
| `launch` | [string] | Apps to start (skipped if already running) |
| `quit` | [string] | Apps to close gracefully (skipped if not running) |
| `urls` | [string] | Tabs to open in your browser |
| `run` | [string] | Shell commands to run when entering the mode |
| `on_exit` | [string] | Shell commands to run when leaving the mode |
| `spotify` | string | Spotify URI or `open.spotify.com` link to start playing |
| `slack` | table | `{ text, emoji, expire_minutes }` — your Slack status while the mode is active |
| `[[layout]]` | [table] | `{ app, x, y, width, height }` — window placement as fractions of the screen |
| `os.<darwin\|linux\|windows>` | table | Per-OS replacement for `launch`, `quit`, `urls`, `run`, `on_exit`, `layout` |

**Hook environment:** `run` and `on_exit` commands receive `MODESWITCH_MODE` (the mode being entered),
`MODESWITCH_FROM` (the mode being left) and `MODESWITCH_ACTION` (`enter`, `exit` or `back`), so one
script can serve every mode:

```toml
run = ["~/bin/mode-hook.sh"]   # e.g. case "$MODESWITCH_MODE" in work) ... ;; esac
```

**Inheritance rules:** child lists are appended to the parent's; a child's `quit` removes the same app from an inherited `launch` (and vice-versa); an explicitly empty list (`urls = []`) clears what was inherited.

**App names per OS:**

- **macOS** — the app's name as in `/Applications` (`"Visual Studio Code"`, `"zoom.us"`), or a path.
- **Linux** — a command (`"code --new-window"`, `"firefox"`) or a `.desktop` file name.
- **Windows** — anything `start` understands (`"code"`, `"slack"`, a full `.exe` path). Quitting uses the image name (`"Slack"` → `Slack.exe`).

## Automation

<p align="center"><img src="assets/features.gif" alt="modeswitch picker, a 25-minute timed focus mode with window layout, Slack and Spotify, and installing a community profile" width="760"></p>

### Timed modes (pomodoro)

```bash
modeswitch focus --for 50m         # live countdown in the terminal, then `back` automatically
modeswitch focus --for 25m -d      # detach: return to your shell, the daemon reverts it on time
```

Ctrl+C during the countdown ends the session early and still rolls back.

### Schedules

```toml
[[schedule]]
mode = "work"
at = "09:00"
days = ["weekdays"]        # mon..sun, weekdays, weekends — empty = every day

[[schedule]]
mode = "focus"
at = "14:00"
days = ["mon", "wed", "fri"]
for = "90m"                # optional: switch back afterwards
```

### Meeting mode from your calendar

```toml
[calendar]
ics = "https://calendar.google.com/calendar/ical/…/basic.ics"   # secret iCal address, webcal:// or a local file
mode = "meeting"
keywords = ["standup", "sync", "1:1"]   # optional: only matching event titles
lead_minutes = 1                         # switch a minute early
```

While an event is running you're in `meeting`; when it ends, `modeswitch` rolls back to whatever you were doing.
Recurring events (`RRULE`), time zones and cancelled/all-day events are handled.

### The daemon

Schedules, calendars and detached timers are run by a tiny background process:

```bash
modeswitch daemon install      # start at login: launchd (macOS), systemd --user (Linux), Startup folder (Windows)
modeswitch daemon              # or run it in the foreground
modeswitch daemon uninstall
```

It wakes up every 20 seconds, never fires the same entry twice, and leaves you alone if you switched by hand.
`modeswitch status` shows whether it is running.

## Integrations

<details open>
<summary><b>💬 Slack status</b></summary>

```toml
[profiles.focus]
slack = { text = "Heads down", emoji = ":headphones:", expire_minutes = 90 }
```

Create a Slack app with the `users.profile:read` and `users.profile:write` **user** scopes, install it to your
workspace and export the user token (`xoxp-…`) as `SLACK_TOKEN` (or set `slack_token_env` in `[settings]`).
Your previous status is restored by `modeswitch back`. Without a token the step is shown as a warning, never a failure.
</details>

<details open>
<summary><b>🎵 Spotify</b></summary>

```toml
spotify = "https://open.spotify.com/playlist/37i9dQZF1DWZeKCadgRdKQ"   # links are converted to spotify: URIs
```
</details>

<details open>
<summary><b>🪟 Window layouts</b></summary>

```toml
[[profiles.focus.layout]]
app = "Visual Studio Code"
x = 0.0
y = 0.0
width = 0.65
height = 1.0

[[profiles.focus.layout]]
app = "iTerm"
x = 0.65
y = 0.0
width = 0.35
height = 1.0
```

Values are fractions of the main screen's usable area, so one layout works on every monitor.
macOS uses System Events (grant your terminal **Accessibility** access once), Linux uses `wmctrl` (X11 / XWayland),
Windows uses the Win32 API. Freshly launched apps are waited for up to 15 seconds.
</details>

## Community profiles

Ready-made modes from [`profiles/`](profiles/) — install one with a single command and tweak it afterwards:

```bash
modeswitch profile list
modeswitch profile add pomodoro            # 🍅 25-minute sprint
modeswitch profile add streaming --as live # install under another name
modeswitch profile add ./my-mode.toml      # or from a file / URL
```

`deep-work` · `pomodoro` · `meeting` · `writing` · `shutdown` · `presentation` · `streaming` · `study` · `gaming` — [share yours](profiles/README.md)!

## Menu bar & picker

Run `modeswitch` with no arguments for an interactive picker (↑/↓ or `j`/`k`, Enter, or press `1`–`9`).

`modeswitch bar` prints a ready-to-use menu for status-bar tools:

```bash
# macOS — SwiftBar / xbar: one click switches modes
printf '#!/bin/sh\nexec %s bar\n' "$(which modeswitch)" > ~/SwiftBar/modeswitch.10s.sh
chmod +x ~/SwiftBar/modeswitch.10s.sh
```

```jsonc
// Linux — Waybar
"custom/modeswitch": { "exec": "modeswitch bar --format waybar", "return-type": "json", "interval": 10 }
```

## Commands

| Command | Description |
|---|---|
| `modeswitch <mode>` | Switch to a mode (alias: `modeswitch switch <mode>`) |
| `modeswitch <mode> --dry-run` | Show the plan, change nothing |
| `modeswitch <mode> --skip urls,hooks` | Switch, but leave out some step types (`apps`, `launch`, `quit`, `urls`, `dnd`, `run`, `on_exit`, `hooks`, `slack`, `spotify`, `layout`, `integrations`) |
| `modeswitch <mode> --only dnd` | Run only the given step types |
| `modeswitch <mode> --for 50m` | Timed mode: roll back automatically (`-d` to detach) |
| `modeswitch` / `modeswitch pick` | Interactive mode picker |
| `modeswitch back` | Undo the last switch (aliases: `undo`, `prev`), supports `--dry-run` |
| `modeswitch status` | Active mode, duration, what changed, where `back` goes |
| `modeswitch status --short` | Just `💼 work` — perfect for your prompt, tmux, SketchyBar or Waybar |
| `modeswitch status --json` | Machine-readable state for scripts |
| `modeswitch list` | All modes, the active one marked with `●` |
| `modeswitch init` | Generate a config from your running apps (`--print`, `--force`, `--yes`) |
| `modeswitch edit` | Open the config in `$EDITOR` and validate it |
| `modeswitch check` | Validate the config and show what every mode resolves to (great in dotfiles CI) |
| `modeswitch doctor` | Check what's supported on this machine and how to fix the rest |
| `modeswitch daemon [install\|uninstall]` | Background runner for schedules, calendar and timers |
| `modeswitch profile list` / `add <name>` | Browse and install community profiles |
| `modeswitch bar [--format waybar]` | Menu for SwiftBar / xbar / Waybar |

Typos are forgiven: `modeswitch wrk` → *did you mean "work"?*

## How rollback works

Each switch writes a small journal to `~/.local/state/modeswitch/state.json`:
which apps **modeswitch** launched, which ones it closed, what the DND state and your Slack status were before.

`modeswitch back` then:

1. runs the current mode's `on_exit` hooks,
2. restores Do Not Disturb to what it was,
3. closes only the apps this mode **launched** (apps you already had open are left alone),
4. reopens the apps this mode **closed**,
5. re-runs the previous mode's `run` hooks if its `on_exit` hooks had stopped something.

Up to 20 switches are remembered, so you can step back several times. The state file is plain JSON and safe to delete.
A small lock file prevents two switches (say, the daemon and you) from running at the same time.

## Platform support

| Feature | macOS | Linux | Windows |
|---|:---:|:---:|:---:|
| Launch apps | ✅ `open -a` | ✅ detached process / `gtk-launch` | ✅ `start` |
| Gentle quit | ✅ AppleScript `quit` | ✅ `SIGTERM` | ✅ `taskkill` (WM_CLOSE) |
| Open URLs | ✅ | ✅ `xdg-open` | ✅ |
| Do Not Disturb | ✅ via Shortcuts¹ | ✅ GNOME / dunst | ⚠️ use a `run` hook² |
| Shell hooks | ✅ `$SHELL` | ✅ `$SHELL` | ✅ `cmd` / PowerShell |
| Notifications | ✅ Notification Center | ✅ `notify-send` | ✅ balloon tip |
| `init` app scan | ✅ | ✅ | ✅ |
| Window layouts | ✅ System Events | ✅ `wmctrl` (X11) | ✅ Win32 `MoveWindow` |
| Daemon at login | ✅ launchd | ✅ systemd `--user` | ✅ Startup folder |
| Slack · Spotify · calendar | ✅ | ✅ | ✅ |

¹ macOS has no public Focus API. Create two one-action shortcuts in **Shortcuts.app** named
`modeswitch-dnd-on` / `modeswitch-dnd-off` (*Set Focus → Do Not Disturb → On/Off*). `modeswitch doctor` checks this for you.
Reading the current Focus state needs Full Disk Access for your terminal; without it, rollback simply leaves DND as is.<br>
² Windows doesn't expose Focus Assist programmatically; unsupported steps show as a yellow warning, never as a failure.

## Architecture

```
cmd/modeswitch/          main.go — signal-aware entry point
internal/
├── cli/                 cobra commands, output formatting, exit codes
├── config/              TOML parsing, validation, inheritance, per-OS overrides
├── engine/              plan → apply → journal; rollback planning
├── platform/            the OS abstraction
│   ├── platform.go      Platform interface + shared helpers
│   ├── darwin.go        macOS backend      (//go:build darwin)
│   ├── linux.go         Linux backend      (//go:build linux)
│   ├── windows.go       Windows backend    (//go:build windows)
│   ├── other.go         best-effort BSD backend
│   └── fake.go          in-memory backend used by tests
├── state/               JSON journal with atomic writes + lock file
├── daemon/              schedule / calendar / timer loop
├── calendar/            dependency-free iCalendar parser (RRULE, TZID, EXDATE)
├── slack/               tiny Slack profile-status client
├── initgen/             app classifier + starter config generator
└── ui/                  zero-dependency colored output (honors NO_COLOR)
```

Every OS-specific operation sits behind one small interface, so adding a new platform (or a new
desktop environment) is a single file:

```go
type Platform interface {
    Name() string
    RunningApps(ctx context.Context) ([]string, error)
    LaunchApp(ctx context.Context, app string) error
    QuitApp(ctx context.Context, app string, grace time.Duration, force bool) error
    OpenURL(ctx context.Context, url, browser string) error
    DND(ctx context.Context) (bool, error)
    SetDND(ctx context.Context, on bool) error
    Shell(ctx context.Context, command string, env []string) (string, error)
    PlaceWindow(ctx context.Context, app string, r Rect) error
    Notify(ctx context.Context, title, body string) error
    Doctor(ctx context.Context) []Check
}
```

The engine first builds a **plan** (a list of actions, with no-ops already marked as skipped),
then executes it step by step. `--dry-run` simply prints the plan. Failures are collected,
never thrown, and the exit code is `1` if any step failed.

## Recipes

<details>
<summary><b>Show the active mode in your prompt / status bar</b></summary>

```bash
# zsh / bash prompt
PS1='$(modeswitch status --short 2>/dev/null) '"$PS1"

# tmux
set -g status-right '#(modeswitch status --short)'
```
</details>

<details>
<summary><b>Volume & brightness</b></summary>

```toml
# macOS
run = ["osascript -e 'set volume output volume 20'"]
# Linux
run = ["pactl set-sink-volume @DEFAULT_SINK@ 20%", "brightnessctl set 40%"]
```
</details>

<details>
<summary><b>Pomodoro loop in one line</b></summary>

```bash
while modeswitch focus --for 25m && sleep 300; do :; done   # 25 on, 5 off, until Ctrl+C
```
</details>

<details>
<summary><b>Change wallpaper per mode (macOS)</b></summary>

```toml
run = ["osascript -e 'tell application \"System Events\" to set picture of every desktop to \"~/Pictures/focus.jpg\"'"]
```
</details>

## Roadmap

- [x] Window layouts (move/resize apps per mode)
- [x] Scheduled & calendar-triggered switching
- [x] Timed modes, Slack status, Spotify, community profiles
- [x] Menu-bar menus for SwiftBar / xbar / Waybar
- [ ] Native tray app (no plugin host needed)
- [ ] KDE Plasma and Windows Focus Assist DND backends
- [ ] Per-mode Wi-Fi / VPN / audio-device switching

Ideas welcome — [open an issue](https://github.com/ozkurtomer/modeswitch/issues)!

## Contributing

```bash
git clone https://github.com/ozkurtomer/modeswitch && cd modeswitch
make test     # unit tests (a fake platform makes them run anywhere)
make lint     # gofmt + go vet
make cross    # make sure every OS still compiles
make build    # ./bin/modeswitch
```

New OS backends, desktop-environment DND support and app-name mappings for `init` are especially welcome.
See [CONTRIBUTING.md](CONTRIBUTING.md) — and please follow the [Code of Conduct](CODE_OF_CONDUCT.md).

## Share your setup

Got a profile you love — a streaming mode, a "kids are asleep" mode, a pomodoro hook?
Open a PR adding it to [`examples/`](examples/) or show it off in an issue. The best ones get featured here.

## License

[MIT](LICENSE) © Ömer ([@ozkurtomer](https://github.com/ozkurtomer))

<div align="center">

If modeswitch saves you a few clicks every day, a ⭐ helps others find it.

</div>

<p align="center">
  <a href="https://star-history.com/#ozkurtomer/modeswitch&Date">
    <img src="https://api.star-history.com/svg?repos=ozkurtomer/modeswitch&type=Date" alt="Star history" width="600">
  </a>
</p>
