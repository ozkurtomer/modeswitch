# Community profiles

Ready-made modes you can install with one command:

```sh
modeswitch profile list            # see what's here
modeswitch profile add pomodoro    # append it to your profiles.toml
modeswitch profile add streaming --as live
```

| Profile | What it does |
| --- | --- |
| 🧠 `deep-work` | Editor + terminal side by side, every chat app closed |
| 🍅 `pomodoro` | 25-minute sprint — run it with `--for 25m` |
| 🎤 `presentation` | Hide chats and mail, silence notifications, open your slides |
| 🔴 `streaming` | OBS + stream chat, personal apps closed |
| 📚 `study` | Notes app + lo-fi, games and chats closed |
| 🎮 `gaming` | Close work apps, open Steam + Discord |
| 📞 `meeting` | Zoom + notes up, music and games closed, Slack says you're in a call |
| ✍️ `writing` | Distraction-free writing: editor centred, browsers and chats closed |
| 🌙 `shutdown` | End the workday: close work apps, stop dev containers |

## Sharing your own

1. Add `profiles/<name>.toml` with exactly one `[profiles.<name>]` table (the file name must match).
2. Use OS overrides (`[profiles.<name>.os.linux]`) so it works everywhere.
3. No `[settings]` — they are stripped on install anyway.
4. Run `go test ./...` (it validates every file here) and open a pull request.

Installed profiles are plain TOML in your own config: review the `run` hooks before you use one.
