package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/ozkurtomer/modeswitch/internal/config"
	"github.com/ozkurtomer/modeswitch/internal/daemon"
	"github.com/ozkurtomer/modeswitch/internal/engine"
	"github.com/ozkurtomer/modeswitch/internal/state"
)

func (a *app) daemonCmd() *cobra.Command {
	var every time.Duration
	cmd := &cobra.Command{
		Use:   "daemon",
		Short: "Run in the background: schedules, calendar meeting mode and timed modes",
		Long: `Runs modeswitch in the foreground as a background service would:

  • fires [[schedule]] entries from profiles.toml,
  • switches to your meeting mode while a [calendar] event is running,
  • switches back when a timed mode (--for 50m --detach) expires.

Use ` + "`modeswitch daemon install`" + ` to start it automatically at login.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if _, err := a.loadConfig(); err != nil {
				return err
			}
			d := daemon.New(a.loadConfig, &daemonSwitcher{a: a})
			return d.Run(cmd.Context(), every, daemon.HeartbeatPath(a.stPath()))
		},
	}
	cmd.Flags().DurationVar(&every, "interval", 20*time.Second, "how often to check schedules and the calendar")
	cmd.AddCommand(a.daemonInstallCmd(), a.daemonUninstallCmd())
	return cmd
}

// daemonSwitcher runs switches for the daemon with log-style output.
type daemonSwitcher struct{ a *app }

func (s *daemonSwitcher) engine() (*engine.Engine, *config.Config, error) {
	cfg, err := s.a.loadConfig()
	if err != nil {
		return nil, nil, err
	}
	return s.a.engine(cfg), cfg, nil
}

func (s *daemonSwitcher) Switch(ctx context.Context, mode, trigger, id string, until *time.Time) error {
	unlock, err := state.Lock(s.a.stPath())
	if err != nil {
		return err
	}
	defer unlock()
	eng, cfg, err := s.engine()
	if err != nil {
		return err
	}
	plan, err := eng.Plan(ctx, mode)
	if err != nil {
		return err
	}
	plan.Until, plan.Trigger, plan.TriggerID = until, trigger, id
	res, err := eng.Apply(ctx, plan, false)
	if err == nil {
		s.a.notify(ctx, cfg, eng, res, plan.Icon, plan.Mode, "active")
	}
	return err
}

func (s *daemonSwitcher) Back(ctx context.Context) error {
	unlock, err := state.Lock(s.a.stPath())
	if err != nil {
		return err
	}
	defer unlock()
	eng, cfg, err := s.engine()
	if err != nil {
		return err
	}
	plan, res, err := eng.Back(ctx, false)
	if err == nil {
		name := plan.Mode
		if name == "" {
			name = "original desktop"
		}
		s.a.notify(ctx, cfg, eng, res, plan.Icon, name, "restored")
	}
	if errors.Is(err, engine.ErrNoActiveMode) {
		return nil
	}
	return err
}

func (s *daemonSwitcher) Current() (*state.Snapshot, error) {
	st, err := state.Load(s.a.stPath())
	if err != nil {
		return nil, err
	}
	return st.Current, nil
}

// ---------------------------------------------------------------- service

const launchdLabel = "io.github.ozkurtomer.modeswitch"

type service struct {
	path    string
	content string
	start   [][]string
	stop    [][]string
}

func (a *app) service() (*service, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	args := []string{exe, "daemon"}
	if a.configPath != "" {
		args = append(args, "--config", config.ExpandHome(a.configPath))
	}
	if a.statePath != "" {
		args = append(args, "--state", config.ExpandHome(a.statePath))
	}
	home, _ := os.UserHomeDir()
	pathEnv := os.Getenv("PATH")

	switch runtime.GOOS {
	case "darwin":
		var progArgs strings.Builder
		for _, x := range args {
			fmt.Fprintf(&progArgs, "\t\t<string>%s</string>\n", xmlEscape(x))
		}
		plist := filepath.Join(home, "Library", "LaunchAgents", launchdLabel+".plist")
		logPath := filepath.Join(home, "Library", "Logs", "modeswitch.log")
		content := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>%s</string>
	<key>ProgramArguments</key>
	<array>
%s	</array>
	<key>EnvironmentVariables</key>
	<dict>
		<key>PATH</key>
		<string>%s</string>
	</dict>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<true/>
	<key>StandardOutPath</key>
	<string>%s</string>
	<key>StandardErrorPath</key>
	<string>%s</string>
</dict>
</plist>
`, launchdLabel, progArgs.String(), xmlEscape(pathEnv), xmlEscape(logPath), xmlEscape(logPath))
		uid := fmt.Sprint(os.Getuid())
		return &service{
			path: plist, content: content,
			start: [][]string{{"launchctl", "bootout", "gui/" + uid, plist}, {"launchctl", "bootstrap", "gui/" + uid, plist}},
			stop:  [][]string{{"launchctl", "bootout", "gui/" + uid, plist}},
		}, nil
	case "windows":
		startup := filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Start Menu", "Programs", "Startup")
		quoted := make([]string, len(args))
		for i, x := range args {
			quoted[i] = `""` + x + `""`
		}
		vbs := filepath.Join(startup, "modeswitch-daemon.vbs")
		content := fmt.Sprintf("CreateObject(\"WScript.Shell\").Run \"%s\", 0, False\r\n", strings.Join(quoted, " "))
		return &service{
			path: vbs, content: content,
			start: [][]string{{"wscript", vbs}},
			stop: [][]string{{"powershell", "-NoProfile", "-Command",
				`Get-CimInstance Win32_Process -Filter "Name='modeswitch.exe'" | Where-Object { $_.CommandLine -like '* daemon*' } | ForEach-Object { Stop-Process -Id $_.ProcessId -Force }`}},
		}, nil
	default:
		unit := filepath.Join(config.Dir(), "..", "systemd", "user", "modeswitch.service")
		if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
			unit = filepath.Join(x, "systemd", "user", "modeswitch.service")
		}
		unit = filepath.Clean(unit)
		quoted := make([]string, len(args))
		for i, x := range args {
			quoted[i] = systemdQuote(x)
		}
		content := fmt.Sprintf(`[Unit]
Description=modeswitch daemon (schedules, calendar meeting mode, timed modes)
After=graphical-session.target

[Service]
ExecStart=%s
Environment=PATH=%s
Restart=on-failure
RestartSec=10

[Install]
WantedBy=default.target
`, strings.Join(quoted, " "), pathEnv)
		return &service{
			path: unit, content: content,
			start: [][]string{{"systemctl", "--user", "daemon-reload"}, {"systemctl", "--user", "enable", "--now", "modeswitch.service"}},
			stop:  [][]string{{"systemctl", "--user", "disable", "--now", "modeswitch.service"}},
		}, nil
	}
}

func (a *app) daemonInstallCmd() *cobra.Command {
	var noStart bool
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Start the daemon automatically at login (launchd / systemd / Windows Startup)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			svc, err := a.service()
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(svc.path), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(svc.path, []byte(svc.content), 0o644); err != nil {
				return err
			}
			a.out.Step("ok", "write", svc.path, "")
			if noStart {
				return nil
			}
			for i, c := range svc.start {
				out, err := exec.Command(c[0], c[1:]...).CombinedOutput()
				// The first launchctl bootout fails harmlessly when nothing is loaded yet.
				if err != nil && !(runtime.GOOS == "darwin" && i == 0) {
					a.out.Step("fail", "run", strings.Join(c, " "), strings.TrimSpace(string(out)))
					return &ExitError{Code: 1}
				}
				if err == nil {
					a.out.Step("ok", "run", strings.Join(c, " "), "")
				}
			}
			a.out.Success("Daemon installed — it now starts at login")
			return nil
		},
	}
	cmd.Flags().BoolVar(&noStart, "no-start", false, "only write the service file")
	return cmd
}

func (a *app) daemonUninstallCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "uninstall",
		Short: "Stop the background daemon and remove it from login items",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			svc, err := a.service()
			if err != nil {
				return err
			}
			for _, c := range svc.stop {
				if out, err := exec.Command(c[0], c[1:]...).CombinedOutput(); err != nil {
					a.out.Step("warn", "run", strings.Join(c, " "), strings.TrimSpace(string(out)))
				}
			}
			if err := os.Remove(svc.path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			a.out.Success("Daemon removed")
			return nil
		},
	}
}

func xmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

func systemdQuote(s string) string {
	if !strings.ContainsAny(s, " \t\"'\\") {
		return s
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}
