// Package cli wires the cobra commands together.
package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime/debug"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/ozkurtomer/modeswitch/internal/config"
	"github.com/ozkurtomer/modeswitch/internal/daemon"
	"github.com/ozkurtomer/modeswitch/internal/engine"
	"github.com/ozkurtomer/modeswitch/internal/platform"
	"github.com/ozkurtomer/modeswitch/internal/slack"
	"github.com/ozkurtomer/modeswitch/internal/state"
	"github.com/ozkurtomer/modeswitch/internal/ui"
)

// Build information, injected with -ldflags at release time.
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

func init() {
	// `go install ...@vX.Y.Z` builds carry their version in the build info.
	if Version != "dev" {
		return
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return
	}
	if v := info.Main.Version; v != "" && v != "(devel)" {
		Version = strings.TrimPrefix(v, "v")
	}
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			if Commit == "none" && len(s.Value) >= 7 {
				Commit = s.Value[:7]
			}
		case "vcs.time":
			if Date == "unknown" {
				Date = s.Value
			}
		}
	}
}

// ExitError carries a process exit code without printing anything extra.
type ExitError struct{ Code int }

func (e *ExitError) Error() string { return fmt.Sprintf("exit status %d", e.Code) }

type app struct {
	configPath string
	statePath  string
	noColor    bool
	dryRun     bool
	only, skip []string
	forDur     time.Duration
	detach     bool
	trigger    string
	triggerID  string
	until      *time.Time

	out *ui.Printer
}

// newPlatform is a seam for tests.
var newPlatform = func(cfg *config.Config) platform.Platform {
	opts := platform.Options{}
	if cfg != nil {
		opts.Shell = cfg.Settings.Shell
		opts.MacDNDOnShortcut = cfg.Settings.MacDNDOnShortcut
		opts.MacDNDOffShortcut = cfg.Settings.MacDNDOffShortcut
	}
	return platform.New(opts)
}

// NewRootCmd builds the command tree.
func NewRootCmd() *cobra.Command {
	a := &app{}
	root := &cobra.Command{
		Use:   "modeswitch [mode]",
		Short: "Switch your whole desktop between work, focus, meeting and chill — in one command",
		Long: `modeswitch launches the apps you need, gently closes the ones you don't,
opens your tabs, toggles Do Not Disturb and runs your scripts — all from one
profile file. Every change is recorded, so ` + "`modeswitch back`" + ` undoes it.`,
		Example: `  modeswitch init              # scan running apps and create profiles.toml
  modeswitch work              # switch to the "work" mode
  modeswitch focus --dry-run   # preview what would happen
  modeswitch status            # show the active mode
  modeswitch back              # undo the last switch`,
		Args:          cobra.MaximumNArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		Version:       Version,
		PersistentPreRun: func(cmd *cobra.Command, args []string) {
			a.out = ui.New(a.noColor)
		},
		ValidArgsFunction: a.completeModes,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				// `modeswitch` alone opens the picker in a terminal.
				if term.IsTerminal(int(os.Stdin.Fd())) && fileExists(a.cfgPath()) {
					return a.runPick(cmd)
				}
				return cmd.Help()
			}
			return a.runSwitch(cmd.Context(), args[0])
		},
	}
	root.SetVersionTemplate(fmt.Sprintf("modeswitch %s (commit %s, built %s)\n", Version, Commit, Date))

	pf := root.PersistentFlags()
	pf.StringVarP(&a.configPath, "config", "c", "", "path to profiles.toml (default "+config.DefaultPath()+")")
	pf.StringVar(&a.statePath, "state", "", "path to the state file (default "+state.DefaultPath()+")")
	pf.BoolVar(&a.noColor, "no-color", false, "disable colored output")
	a.switchFlags(root)

	root.AddCommand(
		a.switchCmd(),
		a.statusCmd(),
		a.backCmd(),
		a.listCmd(),
		a.initCmd(),
		a.doctorCmd(),
		a.editCmd(),
		a.checkCmd(),
		a.daemonCmd(),
		a.pickCmd(),
		a.profileCmd(),
		a.barCmd(),
	)
	return root
}

// Execute runs the CLI and returns the process exit code.
func Execute(ctx context.Context, args []string) int {
	root := NewRootCmd()
	root.SetArgs(args)
	err := root.ExecuteContext(ctx)
	if err == nil {
		return 0
	}
	var ee *ExitError
	if errors.As(err, &ee) {
		return ee.Code
	}
	ui.New(false).Errorf("%v", err)
	if strings.Contains(err.Error(), "unknown command") || strings.Contains(err.Error(), "unknown flag") {
		return 2
	}
	return 1
}

func (a *app) cfgPath() string {
	if a.configPath != "" {
		return config.ExpandHome(a.configPath)
	}
	return config.DefaultPath()
}

func (a *app) stPath() string {
	if a.statePath != "" {
		return config.ExpandHome(a.statePath)
	}
	return state.DefaultPath()
}

func (a *app) loadConfig() (*config.Config, error) {
	return config.Load(a.cfgPath())
}

func (a *app) engine(cfg *config.Config) *engine.Engine {
	e := engine.New(cfg, newPlatform(cfg), a.stPath(), a.out)
	if c := newSlack(cfg); c != nil {
		e.Slack = c
	}
	return e
}

// newSlack is a seam for tests; it returns nil without a token.
var newSlack = func(cfg *config.Config) engine.SlackAPI {
	if tok := os.Getenv(cfg.Settings.SlackTokenEnv); tok != "" {
		return slack.New(tok)
	}
	return nil
}

func (a *app) switchCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:               "switch <mode>",
		Short:             "Switch to a mode (same as `modeswitch <mode>`)",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: a.completeModes,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runSwitch(cmd.Context(), args[0])
		},
	}
	a.switchFlags(cmd)
	return cmd
}

func (a *app) switchFlags(cmd *cobra.Command) {
	cmd.Flags().BoolVarP(&a.dryRun, "dry-run", "n", false, "show what would happen without changing anything")
	cmd.Flags().StringSliceVar(&a.only, "only", nil, "run only these step types (apps, launch, quit, urls, dnd, run, on_exit, hooks)")
	cmd.Flags().StringSliceVar(&a.skip, "skip", nil, "skip these step types, e.g. --skip urls,hooks")
	cmd.Flags().DurationVar(&a.forDur, "for", 0, "timed mode: switch back automatically after this long, e.g. --for 50m")
	cmd.Flags().BoolVarP(&a.detach, "detach", "d", false, "with --for: return immediately and let `modeswitch daemon` switch back")
}

// runSwitch switches modes and, for timed modes, waits and switches back.
func (a *app) runSwitch(ctx context.Context, mode string) error {
	if a.forDur < 0 {
		return fmt.Errorf("--for must be positive")
	}
	if a.forDur > 0 {
		u := time.Now().Add(a.forDur).Round(time.Second)
		a.until = &u
	}
	err := a.switchOnce(ctx, mode)
	var ee *ExitError
	if (err != nil && !errors.As(err, &ee)) || a.until == nil || a.dryRun {
		return err
	}
	if a.detach {
		a.out.Printf("  %s back at %s", a.out.Cyan("⏱"), a.until.Local().Format("15:04"))
		if ok, _ := daemon.Running(a.stPath()); !ok {
			a.out.Printf("  %s", a.out.Yellow("(start `modeswitch daemon` so this happens automatically)"))
		}
		a.out.Println()
		return err
	}
	if a.countdown(ctx, mode, *a.until) {
		a.out.Println()
	}
	a.out.Println()
	return a.runBack(context.Background(), false)
}

// countdown blocks until until passes or ctx is cancelled (Ctrl+C).
func (a *app) countdown(ctx context.Context, mode string, until time.Time) (interrupted bool) {
	tty := a.out.Color
	if !tty {
		a.out.Printf("  ⏱ %s until %s — Ctrl+C to end early\n", mode, until.Local().Format("15:04"))
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		left := time.Until(until)
		if left <= 0 {
			if tty {
				a.out.Printf("\r\033[K")
			}
			return false
		}
		if tty {
			a.out.Printf("\r\033[K  %s %s %s", a.out.Cyan("⏱"), a.out.Bold(fmtClock(left)),
				a.out.Dim(fmt.Sprintf("left in %s · Ctrl+C to end early", mode)))
		}
		select {
		case <-ctx.Done():
			if tty {
				a.out.Printf("\r\033[K")
			}
			return true
		case <-tick.C:
		}
	}
}

func fmtClock(d time.Duration) string {
	d = d.Round(time.Second)
	h, m, s := int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

func (a *app) switchOnce(ctx context.Context, mode string) error {
	cfg, err := a.loadConfig()
	if err != nil {
		return err
	}
	only, err := engine.ParseKinds(a.only)
	if err != nil {
		return err
	}
	skip, err := engine.ParseKinds(a.skip)
	if err != nil {
		return err
	}
	if !a.dryRun {
		unlock, err := state.Lock(a.stPath())
		if err != nil {
			return err
		}
		defer unlock()
	}
	eng := a.engine(cfg)
	start := time.Now()

	plan, err := eng.Plan(ctx, mode)
	if err != nil {
		if s := a.suggest(mode, cfg); s != "" {
			return fmt.Errorf("%w\n       did you mean %q?", err, s)
		}
		return err
	}
	title := fmt.Sprintf("Switching to %s", a.modeLabel(plan.Icon, plan.Mode))
	if a.dryRun {
		title = fmt.Sprintf("Dry run: switching to %s", a.modeLabel(plan.Icon, plan.Mode))
	}
	if plan.From != "" && !strings.EqualFold(plan.From, plan.Mode) {
		title += a.out.Dim("  (from " + plan.From + ")")
	}
	a.out.Header("%s", title)
	for _, w := range plan.Warnings {
		a.out.Warnf("%s", w)
	}

	plan.Filter(only, skip)
	plan.Until, plan.Trigger, plan.TriggerID = a.until, a.trigger, a.triggerID
	res, err := eng.Apply(ctx, plan, a.dryRun)
	if err != nil {
		return err
	}
	a.notify(ctx, cfg, eng, res, plan.Icon, plan.Mode, "active")
	return a.summary(res, plan.Mode, a.dryRun, time.Since(start), "active")
}

// notify shows a desktop notification when enabled in settings.
func (a *app) notify(ctx context.Context, cfg *config.Config, eng *engine.Engine, res *engine.Result, icon, mode, verb string) {
	if !cfg.Settings.Notify || a.dryRun || res == nil {
		return
	}
	body := fmt.Sprintf("%d done · %d skipped", res.Done, res.Skipped)
	if res.Failed > 0 {
		body = fmt.Sprintf("%d step(s) failed — run modeswitch status", res.Failed)
	}
	_ = eng.P.Notify(ctx, strings.TrimSpace(icon+" "+mode+" "+verb), body)
}

func (a *app) summary(res *engine.Result, mode string, dry bool, took time.Duration, verb string) error {
	a.out.Println()
	switch {
	case dry:
		a.out.Printf("%s %d step(s) would run, %d skipped. %s\n",
			a.out.Blue("○"), res.Done, res.Skipped, a.out.Dim("Nothing was changed."))
		return nil
	case res.OK():
		a.out.Success("%s %s in %s", mode, verb, took.Round(100*time.Millisecond))
		detail := fmt.Sprintf("%d done · %d skipped", res.Done, res.Skipped)
		if res.Unsupported > 0 {
			detail += fmt.Sprintf(" · %d not supported here", res.Unsupported)
		}
		if verb == "active" {
			detail += " · undo with `modeswitch back`"
		}
		a.out.Printf("  %s\n", a.out.Dim(detail))
		return nil
	default:
		a.out.Printf("%s %s %s with %s\n", a.out.Yellow("⚠"), a.out.Bold(mode), verb,
			a.out.Red(fmt.Sprintf("%d failed step(s)", res.Failed)))
		a.out.Printf("  %s\n", a.out.Dim(fmt.Sprintf("%d done · %d skipped · run `modeswitch doctor` for help", res.Done, res.Skipped)))
		return &ExitError{Code: 1}
	}
}

func (a *app) modeLabel(icon, name string) string {
	if icon != "" {
		return icon + " " + a.out.Bold(name)
	}
	return a.out.Bold(name)
}

func (a *app) completeModes(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	cfg, err := a.loadConfig()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var out []string
	for _, n := range cfg.Names() {
		desc := cfg.Profiles[n].Description
		if desc != "" {
			out = append(out, n+"\t"+desc)
		} else {
			out = append(out, n)
		}
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}

// suggest returns the closest mode or sub-command name for a typo.
func (a *app) suggest(input string, cfg *config.Config) string {
	candidates := append(cfg.Names(), "status", "back", "list", "init", "doctor", "edit", "check")
	best, bestDist := "", 3
	for _, c := range candidates {
		if d := levenshtein(strings.ToLower(input), strings.ToLower(c)); d < bestDist {
			best, bestDist = c, d
		}
	}
	return best
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
