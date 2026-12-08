# Contributing to modeswitch

Thanks for helping make context switching painless! 🎉

## Getting started

```bash
git clone https://github.com/ozkurtomer/modeswitch && cd modeswitch
make test     # unit tests — a fake platform backend makes them run on any OS
make lint     # gofmt + go vet
make cross    # make sure macOS, Linux and Windows still compile
make build    # ./bin/modeswitch
```

Requires Go 1.22+.

## Where things live

| Path | What |
|---|---|
| `internal/platform/` | One file per OS. New backends implement the `Platform` interface. |
| `internal/engine/` | Plan → apply → journal, and rollback. OS-agnostic. |
| `internal/config/` | TOML schema, validation, inheritance. |
| `internal/initgen/` | App classifier used by `modeswitch init`. |
| `internal/cli/` | Commands and output. |

## Good first contributions

- **App names for `init`** — add entries to the `known` map in `internal/initgen/initgen.go`.
- **Do Not Disturb backends** — KDE Plasma, Xfce, Windows Focus Assist.
- **Docs & recipes** — share a profile that works well for you.

## Pull requests

1. Open an issue first for larger changes so we can agree on the approach.
2. Keep PRs focused; add or update tests for behavior changes.
3. Run `make lint test cross` before pushing.
4. Use [Conventional Commits](https://www.conventionalcommits.org/) for titles (`feat:`, `fix:`, `docs:`…) — they feed the release notes.

## Releasing (maintainers)

```bash
git tag v0.2.0 && git push origin v0.2.0
```

The `release` workflow builds binaries for every OS with GoReleaser, publishes the GitHub
Release and updates the Homebrew cask in `Casks/`.
