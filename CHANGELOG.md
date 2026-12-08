# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/).

## [0.1.1] - 2026-12-08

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

[0.1.1]: https://github.com/ozkurtomer/modeswitch/releases/tag/v0.1.1
[0.1.0]: https://github.com/ozkurtomer/modeswitch/releases/tag/v0.1.0
