# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/).

## [0.3.0] - 2026-12-08

### Added
- **Timed modes:** `modeswitch focus --for 50m` shows a countdown and rolls back when it ends; `-d/--detach` hands the timer to the daemon.
- **Schedules:** `[[schedule]]` entries switch modes at a time of day, on chosen weekdays, optionally `for` a duration.
- **Calendar:** `[calendar]` switches to a meeting mode while an `.ics` event is running (recurring events, time zones, exclusions).
- **Daemon:** `modeswitch daemon` plus `daemon install` / `uninstall` for launchd, systemd `--user` and the Windows Startup folder.
- **Slack status** per mode, restored on `back` (`slack = { text, emoji, expire_minutes }`).
- **Spotify:** start a playlist, album or track with `spotify = "…"`.
- **Window layouts:** `[[profiles.<mode>.layout]]` moves and resizes windows on macOS, Linux (wmctrl) and Windows.
- **Community profiles:** `modeswitch profile list` and `profile add <name|url|file> [--as name]`, with nine profiles in `profiles/`: `deep-work`, `pomodoro`, `meeting`, `writing`, `shutdown`, `presentation`, `streaming`, `study`, `gaming`.
- **Interactive picker:** `modeswitch` with no arguments (or `modeswitch pick`).
- **Menu bar:** `modeswitch bar` for SwiftBar / xbar, `--format waybar` for Waybar.
- `status` shows timers, what triggered the mode and whether the daemon is running; `check` lists schedules and the calendar.
- New step types for `--only` / `--skip`: `slack`, `spotify`, `layout`, `integrations`.

## [0.2.0] - 2026-12-08

### Added
- `--only` / `--skip` flags to run part of a mode, e.g. `modeswitch work --skip urls,hooks`.
- `run` / `on_exit` hooks receive `MODESWITCH_MODE`, `MODESWITCH_FROM` and `MODESWITCH_ACTION`.
- Optional desktop notification after each switch (`notify = true`).
- `modeswitch check` validates the config and summarises every mode.
- A lock file prevents two switches from running at once.
- ANSI colours on classic Windows consoles.

### Fixed
- `modeswitch doctor` showed empty Shortcut names on macOS when no config existed yet.
- `go install` builds now report their real version in `modeswitch --version`.
- CI: macOS race tests and release builds use the latest stable Go.

## [0.1.0] - 2026-12-08

### Added
- `modeswitch <mode>` — launch apps, gently quit apps, open URLs, toggle Do Not Disturb and run shell hooks from a TOML profile.
- `--dry-run` preview for every switch and rollback.
- `modeswitch back` — journaled rollback of exactly what the last switch changed (20 levels of history).
- `modeswitch status` with `--short` (for prompts / status bars) and `--json`.
- `modeswitch init` — scans running apps and generates a starter config.
- `modeswitch list`, `doctor`, `edit` and shell completion with mode descriptions.
- Profile inheritance (`extends`) and per-OS overrides (`[profiles.x.os.linux]`).
- macOS, Linux (GNOME / dunst DND) and Windows backends.

[0.3.0]: https://github.com/ozkurtomer/modeswitch/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/ozkurtomer/modeswitch/releases/tag/v0.2.0
[0.1.0]: https://github.com/ozkurtomer/modeswitch/releases/tag/v0.1.0
