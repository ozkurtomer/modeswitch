package cli

import (
	"bufio"
	"context"
	"encoding/json"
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
	"github.com/ozkurtomer/modeswitch/internal/initgen"
	"github.com/ozkurtomer/modeswitch/internal/state"
)

// ---------------------------------------------------------------- status

func (a *app) statusCmd() *cobra.Command {
	var asJSON, short bool
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show the active mode and what it changed",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := state.Load(a.stPath())
			if err != nil {
				return err
			}
			cfg, _ := a.loadConfig() // status works even with a broken config
			icon := ""
			if cfg != nil && st.Current != nil {
				if p, ok := cfg.Lookup(st.Current.Mode); ok {
					icon = p.Icon
				}
			}

			switch {
			case asJSON:
				return printJSON(a, st, icon)
			case short: // for shell prompts and status bars
				if st.Current != nil {
					a.out.Println(strings.TrimSpace(icon + " " + st.Current.Mode))
				}
				return nil
			}

			if st.Current == nil {
				a.out.Printf("%s No active mode. Try %s\n", a.out.Dim("○"), a.out.Bold("modeswitch list"))
				return nil
			}
			c := st.Current
			a.out.Header("%s  %s", a.modeLabel(icon, c.Mode), a.out.Dim("active for "+humanDuration(time.Since(c.ActivatedAt))))
			a.out.KV("since", c.ActivatedAt.Local().Format("Mon 15:04"))
			a.out.KV("launched", listOrDash(c.Launched))
			a.out.KV("closed", listOrDash(c.Quit))
			if c.Until != nil {
				left := time.Until(*c.Until)
				if left < 0 {
					left = 0
				}
				a.out.KV("ends", c.Until.Local().Format("15:04")+a.out.Dim("  ("+shortDuration(left)+" left)"))
			}
			if c.Trigger != "" {
				a.out.KV("trigger", c.Trigger)
			}
			if c.DNDSet {
				a.out.KV("dnd", "changed by modeswitch")
			}
			if c.SlackBefore != nil {
				a.out.KV("slack", "status set by modeswitch")
			}
			if cfg != nil {
				p := newPlatform(cfg)
				if on, err := p.DND(cmd.Context()); err == nil {
					a.out.KV("dnd now", map[bool]string{true: a.out.Green("on"), false: "off"}[on])
				}
			}
			if prev := st.Previous(); prev != "" {
				a.out.KV("back to", prev+a.out.Dim(fmt.Sprintf("  (%d in history)", len(st.History))))
			} else {
				a.out.KV("back to", a.out.Dim("original desktop"))
			}
			if ok, _ := daemon.Running(a.stPath()); ok {
				a.out.KV("daemon", a.out.Green("running"))
			} else if cfg != nil && (len(cfg.Schedule) > 0 || cfg.Calendar != nil) {
				a.out.KV("daemon", a.out.Yellow("not running")+a.out.Dim("  (schedule/calendar need `modeswitch daemon install`)"))
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")
	cmd.Flags().BoolVarP(&short, "short", "s", false, "print only the mode name (for prompts / status bars)")
	return cmd
}

func printJSON(a *app, st *state.State, icon string) error {
	out := map[string]any{"active": st.Current != nil, "history": len(st.History)}
	if st.Current != nil {
		out["mode"] = st.Current.Mode
		out["icon"] = icon
		out["since"] = st.Current.ActivatedAt
		out["launched"] = nonNil(st.Current.Launched)
		out["quit"] = nonNil(st.Current.Quit)
		out["previous"] = st.Previous()
		if st.Current.Until != nil {
			out["until"] = st.Current.Until
		}
		if st.Current.Trigger != "" {
			out["trigger"] = st.Current.Trigger
		}
	}
	out["daemon"], _ = daemon.Running(a.stPath())
	enc := json.NewEncoder(a.out.Out)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

// ---------------------------------------------------------------- back

func (a *app) backCmd() *cobra.Command {
	var dry bool
	cmd := &cobra.Command{
		Use:     "back",
		Aliases: []string{"undo", "prev"},
		Short:   "Undo the last switch and return to the previous mode",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runBack(cmd.Context(), dry)
		},
	}
	cmd.Flags().BoolVarP(&dry, "dry-run", "n", false, "show what would happen without changing anything")
	return cmd
}

// runBack rolls back the current mode.
func (a *app) runBack(ctx context.Context, dry bool) error {
	cfg, err := a.loadConfig()
	if err != nil {
		return err
	}
	if !dry {
		unlock, err := state.Lock(a.stPath())
		if err != nil {
			return err
		}
		defer unlock()
	}
	eng := a.engine(cfg)
	start := time.Now()
	plan, err := eng.BackPlan(ctx)
	if errors.Is(err, engine.ErrNoActiveMode) {
		a.out.Printf("%s Nothing to undo — no mode is active.\n", a.out.Dim("○"))
		return nil
	}
	if err != nil {
		return err
	}
	target := "original desktop"
	if plan.Mode != "" {
		target = a.modeLabel(plan.Icon, plan.Mode)
	}
	prefix := "Rolling back"
	if dry {
		prefix = "Dry run: rolling back"
	}
	a.out.Header("%s %s → %s", prefix, a.out.Bold(plan.From), target)
	plan2, res, err := eng.Back(ctx, dry)
	if err != nil {
		return err
	}
	name := plan2.Mode
	if name == "" {
		name = "original desktop"
	}
	a.dryRun = dry
	a.notify(ctx, cfg, eng, res, plan2.Icon, name, "restored")
	return a.summary(res, name, dry, time.Since(start), "restored")
}

// ---------------------------------------------------------------- list

func (a *app) listCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List available modes",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := a.loadConfig()
			if err != nil {
				return err
			}
			st, _ := state.Load(a.stPath())
			a.out.Header("Modes  %s", a.out.Dim(cfg.Path))
			for _, n := range cfg.Names() {
				p := cfg.Profiles[n]
				marker := "  "
				if st != nil && st.Current != nil && strings.EqualFold(st.Current.Mode, n) {
					marker = a.out.Green("● ")
				}
				icon := p.Icon
				if icon == "" {
					icon = "·"
				}
				a.out.Printf("  %s%s %s  %s\n", marker, icon, a.out.Bold(fmt.Sprintf("%-10s", n)), a.out.Dim(p.Description))
			}
			return nil
		},
	}
}

// ---------------------------------------------------------------- init

func (a *app) initCmd() *cobra.Command {
	var force, yes, print bool
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Scan running apps and generate a starter profiles.toml",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			p := newPlatform(nil)
			running, err := p.RunningApps(cmd.Context())
			if err != nil {
				a.out.Warnf("could not scan running apps (%v); using sensible defaults", err)
			}
			detected := initgen.Detect(running)
			content := initgen.Generate(detected, runtime.GOOS)
			if print {
				a.out.Printf("%s", content)
				return nil
			}

			a.out.Header("Scanning your desktop… found %d running apps", len(running))
			for _, c := range []initgen.Category{initgen.Dev, initgen.Comms, initgen.Meeting, initgen.Browser,
				initgen.Notes, initgen.Social, initgen.Media, initgen.Gaming} {
				if apps := detected[c]; len(apps) > 0 {
					a.out.KV(string(c), strings.Join(apps, ", "))
				}
			}
			a.out.Println()

			path := a.cfgPath()
			if fileExists(path) && !force {
				if yes || !a.confirm(fmt.Sprintf("%s already exists. Overwrite it (a .bak copy is kept)?", path), false) {
					a.out.Printf("%s Left %s untouched. Use %s to preview.\n", a.out.Dim("○"), path, a.out.Bold("modeswitch init --print"))
					return nil
				}
			} else if !yes && !force && !a.confirm("Write profiles to "+path+"?", true) {
				return nil
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			if fileExists(path) {
				if old, err := os.ReadFile(path); err == nil {
					_ = os.WriteFile(path+".bak", old, 0o644)
				}
			}
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				return err
			}
			a.out.Success("Created %s", path)
			a.out.Printf("  Modes: %s\n", a.out.Bold("work, focus, meeting, chill"))
			a.out.Printf("  Next:  %s  then  %s\n", a.out.Cyan("modeswitch edit"), a.out.Cyan("modeswitch work --dry-run"))
			return nil
		},
	}
	cmd.Flags().BoolVarP(&force, "force", "f", false, "overwrite an existing config without asking")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "answer yes to prompts (never overwrites without --force)")
	cmd.Flags().BoolVar(&print, "print", false, "print the generated config to stdout instead of writing it")
	return cmd
}

func (a *app) confirm(question string, def bool) bool {
	hint := "[y/N]"
	if def {
		hint = "[Y/n]"
	}
	a.out.Printf("%s %s %s ", a.out.Cyan("?"), question, a.out.Dim(hint))
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && line == "" {
		a.out.Println()
		return def
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes", "e", "evet":
		return true
	case "n", "no", "h", "hayır", "hayir":
		return false
	}
	return def
}

// ---------------------------------------------------------------- doctor

func (a *app) doctorCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Check what modeswitch can do on this machine",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, cfgErr := a.loadConfig()
			p := newPlatform(cfg)
			a.out.Header("modeswitch %s on %s (%s/%s)", Version, p.Name(), runtime.GOOS, runtime.GOARCH)

			switch {
			case cfgErr == nil:
				a.out.Step("ok", "config", cfg.Path, fmt.Sprintf("%d modes", len(cfg.Profiles)))
			case errors.Is(cfgErr, config.ErrNotFound):
				a.out.Step("warn", "config", a.cfgPath(), "missing — run `modeswitch init`")
			default:
				a.out.Step("fail", "config", a.cfgPath(), "")
				a.out.Printf("%s\n", indent(cfgErr.Error(), "      "))
			}
			a.out.Step("ok", "state", a.stPath(), "")

			allOK := true
			for _, c := range p.Doctor(cmd.Context()) {
				status := "ok"
				if !c.OK {
					status, allOK = "warn", false
				}
				a.out.Step(status, "check", c.Name, c.Info)
			}
			if runtime.GOOS == "darwin" && !allOK {
				a.out.Println()
				a.out.Printf("%s To toggle Focus on macOS, open Shortcuts.app and create two shortcuts:\n", a.out.Cyan("tip"))
				a.out.Printf("    %s → action \"Set Focus\" · Do Not Disturb · On\n", a.out.Bold("modeswitch-dnd-on"))
				a.out.Printf("    %s → action \"Set Focus\" · Do Not Disturb · Off\n", a.out.Bold("modeswitch-dnd-off"))
			}
			if cfgErr != nil && !errors.Is(cfgErr, config.ErrNotFound) {
				return &ExitError{Code: 1}
			}
			return nil
		},
	}
}

// ---------------------------------------------------------------- edit

func (a *app) editCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "edit",
		Short: "Open profiles.toml in your $EDITOR",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			path := a.cfgPath()
			if !fileExists(path) {
				return fmt.Errorf("%s does not exist yet — run `modeswitch init` first", path)
			}
			editor := os.Getenv("VISUAL")
			if editor == "" {
				editor = os.Getenv("EDITOR")
			}
			var c *exec.Cmd
			switch {
			case editor != "":
				parts := strings.Fields(editor)
				c = exec.Command(parts[0], append(parts[1:], path)...)
			case runtime.GOOS == "darwin":
				c = exec.Command("open", "-t", path)
			case runtime.GOOS == "windows":
				c = exec.Command("notepad", path)
			default:
				c = exec.Command("xdg-open", path)
			}
			c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
			if err := c.Run(); err != nil {
				return err
			}
			if _, err := config.Load(path); err != nil {
				a.out.Warnf("%v", err)
				return &ExitError{Code: 1}
			}
			a.out.Success("Config is valid")
			return nil
		},
	}
}

// ---------------------------------------------------------------- helpers

func humanDuration(d time.Duration) string {
	d = d.Round(time.Minute)
	h, m := int(d.Hours()), int(d.Minutes())%60
	switch {
	case h > 0:
		return fmt.Sprintf("%dh %dm", h, m)
	case m > 0:
		return fmt.Sprintf("%dm", m)
	}
	return "less than a minute"
}

func listOrDash(l []string) string {
	if len(l) == 0 {
		return "—"
	}
	return strings.Join(l, ", ")
}

func indent(s, prefix string) string {
	return prefix + strings.ReplaceAll(s, "\n", "\n"+prefix)
}

func nonNil(l []string) []string {
	if l == nil {
		return []string{}
	}
	return l
}

// ---------------------------------------------------------------- check

func (a *app) checkCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "Validate profiles.toml and show what every mode resolves to",
		Long: `Validates the config file and resolves every mode (inheritance and per-OS
overrides) for macOS, Linux and Windows. Exits non-zero on errors, so it is
handy in CI for dotfiles repositories.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := a.loadConfig()
			if err != nil {
				return err
			}
			a.out.Header("%s is valid", cfg.Path)
			for _, n := range cfg.Names() {
				p, err := cfg.Resolve(n, runtime.GOOS)
				if err != nil {
					a.out.Step("fail", "mode", n, err.Error())
					continue
				}
				parts := []string{}
				add := func(label string, l []string) {
					if len(l) > 0 {
						parts = append(parts, fmt.Sprintf("%d %s", len(l), label))
					}
				}
				add("launch", p.Launch)
				add("quit", p.Quit)
				add("urls", p.URLs)
				add("run", p.Run)
				add("on_exit", p.OnExit)
				if len(p.Layout) > 0 {
					parts = append(parts, fmt.Sprintf("%d windows", len(p.Layout)))
				}
				if p.DND != nil {
					parts = append(parts, "dnd "+map[bool]string{true: "on", false: "off"}[*p.DND])
				}
				if p.Slack != nil {
					parts = append(parts, "slack")
				}
				if p.Spotify != "" {
					parts = append(parts, "spotify")
				}
				if len(parts) == 0 {
					a.out.Step("warn", "mode", strings.TrimSpace(p.Icon+" "+n), "does nothing yet")
					continue
				}
				a.out.Step("ok", "mode", strings.TrimSpace(p.Icon+" "+n), strings.Join(parts, " · "))
			}
			for _, e := range cfg.Schedule {
				when := e.At
				if len(e.Days) > 0 {
					when += " " + strings.Join(e.Days, ",")
				}
				if e.For != "" {
					when += " for " + e.For
				}
				a.out.Step("ok", "schedule", e.Mode, when)
			}
			if c := cfg.Calendar; c != nil {
				a.out.Step("ok", "calendar", c.Mode, "during events in "+redactURL(c.ICS))
			}
			if len(cfg.Schedule) > 0 || cfg.Calendar != nil {
				if ok, _ := daemon.Running(a.stPath()); !ok {
					a.out.Step("warn", "daemon", "not running", "run `modeswitch daemon install` so schedule/calendar fire")
				}
			}
			return nil
		},
	}
}

// redactURL hides the secret part of a calendar URL.
func redactURL(s string) string {
	if i := strings.Index(s, "://"); i >= 0 {
		rest := s[i+3:]
		if j := strings.Index(rest, "/"); j >= 0 {
			return s[:i+3] + rest[:j] + "/…"
		}
	}
	return s
}
