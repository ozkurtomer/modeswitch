// Package engine turns a profile into an ordered plan of actions, executes
// it resiliently (one failing step never aborts the rest) and records what
// changed so it can be rolled back.
package engine

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/ozkurtomer/modeswitch/internal/config"
	"github.com/ozkurtomer/modeswitch/internal/platform"
	"github.com/ozkurtomer/modeswitch/internal/slack"
	"github.com/ozkurtomer/modeswitch/internal/state"
)

// Kind is the type of an action.
type Kind string

// Action kinds, in execution order.
const (
	KindExitHook Kind = "on_exit"
	KindDND      Kind = "dnd"
	KindQuit     Kind = "quit"
	KindLaunch   Kind = "launch"
	KindURL      Kind = "open"
	KindRun      Kind = "run"
	KindSlack    Kind = "slack"
	KindLayout   Kind = "layout"
	KindSpotify  Kind = "spotify"
)

// Action is a single step of a plan.
type Action struct {
	Kind   Kind
	Target string
	// DNDOn is the desired state for KindDND.
	DNDOn bool
	// Slack is the status to set for KindSlack.
	Slack *slack.Status
	// Rect is the window placement for KindLayout.
	Rect platform.Rect
	// Skip marks no-op steps (already running, already on, ...).
	Skip   bool
	Reason string
}

// Label returns the target shown to the user.
func (a Action) Label() string {
	if a.Kind == KindDND {
		if a.DNDOn {
			return "Do Not Disturb → on"
		}
		return "Do Not Disturb → off"
	}
	if a.Kind == KindSlack && a.Slack != nil {
		if a.Slack.Text == "" && a.Slack.Emoji == "" {
			return "clear status"
		}
		return strings.TrimSpace(a.Slack.Emoji + " " + a.Slack.Text)
	}
	if a.Kind == KindLayout {
		return fmt.Sprintf("%s → %.0f%%,%.0f%% %.0f%%×%.0f%%", a.Target, a.Rect.X*100, a.Rect.Y*100, a.Rect.W*100, a.Rect.H*100)
	}
	return a.Target
}

// Plan is the full set of actions for one switch.
type Plan struct {
	Mode    string
	Icon    string
	From    string
	Actions []Action
	// Warnings are non-fatal problems found while planning.
	Warnings []string
	// Rollback is true for plans produced by BackPlan.
	Rollback bool
	// Until makes the mode timed: it is rolled back once this passes.
	Until *time.Time
	// Trigger / TriggerID record what started the switch ("schedule",
	// "calendar"); empty for manual switches.
	Trigger, TriggerID string

	slackBefore *slack.Status

	dndBefore *bool
}

// hookEnv is the environment passed to run / on_exit commands so scripts
// can react to the switch.
func (p *Plan) hookEnv(k Kind) []string {
	action := "enter"
	switch {
	case k == KindExitHook:
		action = "exit"
	case p.Rollback:
		action = "back"
	}
	return []string{
		"MODESWITCH_MODE=" + p.Mode,
		"MODESWITCH_FROM=" + p.From,
		"MODESWITCH_ACTION=" + action,
	}
}

// kindAliases maps user-facing names for --only / --skip to action kinds.
var kindAliases = map[string][]Kind{
	"dnd":          {KindDND},
	"quit":         {KindQuit},
	"launch":       {KindLaunch},
	"apps":         {KindLaunch, KindQuit},
	"open":         {KindURL},
	"urls":         {KindURL},
	"run":          {KindRun},
	"on_exit":      {KindExitHook},
	"hooks":        {KindRun, KindExitHook},
	"slack":        {KindSlack},
	"spotify":      {KindSpotify},
	"layout":       {KindLayout},
	"integrations": {KindSlack, KindSpotify},
}

// ParseKinds turns names such as "apps,urls" into kinds.
func ParseKinds(names []string) ([]Kind, error) {
	var out []Kind
	for _, n := range names {
		n = strings.ToLower(strings.TrimSpace(n))
		if n == "" {
			continue
		}
		ks, ok := kindAliases[n]
		if !ok {
			return nil, fmt.Errorf("unknown step type %q (use: apps, launch, quit, urls, dnd, run, on_exit, hooks, slack, spotify, layout, integrations)", n)
		}
		out = append(out, ks...)
	}
	return out, nil
}

// Filter marks actions as skipped. With only set, everything else is
// skipped; kinds in skip are always skipped.
func (p *Plan) Filter(only, skip []Kind) {
	has := func(list []Kind, k Kind) bool {
		for _, x := range list {
			if x == k {
				return true
			}
		}
		return false
	}
	for i, a := range p.Actions {
		if a.Skip {
			continue
		}
		if (len(only) > 0 && !has(only, a.Kind)) || has(skip, a.Kind) {
			p.Actions[i].Skip, p.Actions[i].Reason = true, "filtered out"
		}
	}
}

// Reporter receives one line per executed (or planned) step.
type Reporter interface {
	Step(status, verb, target, note string)
}

// Result summarises an execution.
type Result struct {
	Done, Failed, Skipped int
	// Unsupported counts steps the OS cannot do (warnings, not failures).
	Unsupported int
	Errors      []error
}

// OK reports whether every step succeeded.
func (r *Result) OK() bool { return r.Failed == 0 }

// Engine wires a config, a platform backend and the state file together.
type Engine struct {
	Cfg       *config.Config
	P         platform.Platform
	StatePath string
	Report    Reporter
	GOOS      string
	// Slack is nil when no token is configured.
	Slack SlackAPI
}

// New builds an engine for the running OS.
func New(cfg *config.Config, p platform.Platform, statePath string, r Reporter) *Engine {
	return &Engine{Cfg: cfg, P: p, StatePath: statePath, Report: r, GOOS: runtime.GOOS}
}

// Plan computes what switching to mode would do, without side effects.
func (e *Engine) Plan(ctx context.Context, mode string) (*Plan, error) {
	prof, err := e.Cfg.Resolve(mode, e.GOOS)
	if err != nil {
		return nil, err
	}
	st, err := state.Load(e.StatePath)
	if err != nil {
		return nil, err
	}
	plan := &Plan{Mode: prof.Name, Icon: prof.Icon}

	running, runErr := e.P.RunningApps(ctx)
	if runErr != nil {
		plan.Warnings = append(plan.Warnings, "could not list running apps: "+runErr.Error())
	}
	known := runErr == nil

	// 1. Leave the previous mode.
	if st.Current != nil {
		plan.From = st.Current.Mode
		if !strings.EqualFold(st.Current.Mode, prof.Name) {
			if prev, err := e.Cfg.Resolve(st.Current.Mode, e.GOOS); err == nil {
				for _, c := range prev.OnExit {
					plan.Actions = append(plan.Actions, Action{Kind: KindExitHook, Target: c})
				}
			}
		}
	}

	// 2. Do Not Disturb.
	if prof.DND != nil {
		want := *prof.DND
		cur, dndErr := e.P.DND(ctx)
		a := Action{Kind: KindDND, DNDOn: want}
		if dndErr == nil {
			before := cur
			plan.dndBefore = &before
			if cur == want {
				a.Skip, a.Reason = true, "already "+onOff(cur)
			}
		}
		plan.Actions = append(plan.Actions, a)
	}

	// 2b. Slack status.
	if prof.Slack != nil {
		st := slack.Status{Text: prof.Slack.Text, Emoji: prof.Slack.Emoji}
		if prof.Slack.ExpireMinutes > 0 {
			st.Expiration = time.Now().Add(time.Duration(prof.Slack.ExpireMinutes) * time.Minute).Unix()
		}
		plan.Actions = append(plan.Actions, Action{Kind: KindSlack, Slack: &st})
	}

	// 3. Quit distractions.
	for _, app := range prof.Quit {
		a := Action{Kind: KindQuit, Target: app}
		if known && !platform.IsRunning(e.P, running, app) {
			a.Skip, a.Reason = true, "not running"
		}
		plan.Actions = append(plan.Actions, a)
	}

	// 4. Launch apps.
	for _, app := range prof.Launch {
		a := Action{Kind: KindLaunch, Target: app}
		if known && platform.IsRunning(e.P, running, app) {
			a.Skip, a.Reason = true, "already running"
		}
		plan.Actions = append(plan.Actions, a)
	}

	// 4b. Window layout (after launching, so the windows exist).
	for _, w := range prof.Layout {
		plan.Actions = append(plan.Actions, Action{Kind: KindLayout, Target: w.App,
			Rect: platform.Rect{X: w.X, Y: w.Y, W: w.Width, H: w.Height}})
	}

	// 5. URLs, music and 6. hooks.
	for _, u := range prof.URLs {
		plan.Actions = append(plan.Actions, Action{Kind: KindURL, Target: u})
	}
	if prof.Spotify != "" {
		plan.Actions = append(plan.Actions, Action{Kind: KindSpotify, Target: prof.Spotify})
	}
	for _, c := range prof.Run {
		plan.Actions = append(plan.Actions, Action{Kind: KindRun, Target: c})
	}
	return plan, nil
}

// Apply executes a plan. In dry-run mode nothing is executed and the state
// file is left untouched.
func (e *Engine) Apply(ctx context.Context, plan *Plan, dryRun bool) (*Result, error) {
	snap := state.Snapshot{Mode: plan.Mode, ActivatedAt: time.Now(), Until: plan.Until,
		Trigger: plan.Trigger, TriggerID: plan.TriggerID}
	res := e.execute(ctx, plan, dryRun, func(a Action) {
		switch a.Kind {
		case KindLaunch:
			snap.Launched = append(snap.Launched, a.Target)
		case KindQuit:
			snap.Quit = append(snap.Quit, a.Target)
		case KindDND:
			snap.DNDSet = true
			snap.DNDBefore = plan.dndBefore
		case KindSlack:
			if plan.slackBefore != nil {
				snap.SlackBefore = &state.SlackStatus{Text: plan.slackBefore.Text, Emoji: plan.slackBefore.Emoji, Expiration: plan.slackBefore.Expiration}
			}
		}
	})
	if dryRun {
		return res, nil
	}

	st, err := state.Load(e.StatePath)
	if err != nil {
		return res, err
	}
	if st.Current != nil && strings.EqualFold(st.Current.Mode, plan.Mode) {
		// Re-activating the same mode: merge so `back` still undoes everything.
		cur := st.Current
		cur.Launched = mergeApps(cur.Launched, snap.Launched)
		cur.Quit = mergeApps(cur.Quit, snap.Quit)
		if snap.DNDSet && !cur.DNDSet {
			cur.DNDSet, cur.DNDBefore = true, snap.DNDBefore
		}
		if snap.SlackBefore != nil && cur.SlackBefore == nil {
			cur.SlackBefore = snap.SlackBefore
		}
		cur.Until, cur.Trigger, cur.TriggerID = snap.Until, snap.Trigger, snap.TriggerID
	} else {
		st.Push(snap)
	}
	return res, st.Save(e.StatePath)
}

// Switch is Plan + Apply.
func (e *Engine) Switch(ctx context.Context, mode string, dryRun bool) (*Plan, *Result, error) {
	plan, err := e.Plan(ctx, mode)
	if err != nil {
		return nil, nil, err
	}
	res, err := e.Apply(ctx, plan, dryRun)
	return plan, res, err
}

// ErrNoActiveMode is returned by Back when there is nothing to undo.
var ErrNoActiveMode = errors.New("no active mode to roll back (switch to a mode first)")

// BackPlan computes the rollback of the current mode.
func (e *Engine) BackPlan(ctx context.Context) (*Plan, error) {
	st, err := state.Load(e.StatePath)
	if err != nil {
		return nil, err
	}
	if st.Current == nil {
		return nil, ErrNoActiveMode
	}
	cur := st.Current
	plan := &Plan{Mode: st.Previous(), From: cur.Mode, Rollback: true}
	if prof, err := e.Cfg.Resolve(cur.Mode, e.GOOS); err == nil {
		for _, c := range prof.OnExit {
			plan.Actions = append(plan.Actions, Action{Kind: KindExitHook, Target: c})
		}
	}
	running, runErr := e.P.RunningApps(ctx)
	known := runErr == nil
	if cur.DNDSet && cur.DNDBefore != nil {
		plan.Actions = append(plan.Actions, Action{Kind: KindDND, DNDOn: *cur.DNDBefore})
	}
	if sb := cur.SlackBefore; sb != nil {
		plan.Actions = append(plan.Actions, Action{Kind: KindSlack, Slack: &slack.Status{Text: sb.Text, Emoji: sb.Emoji, Expiration: sb.Expiration}})
	}
	for _, app := range cur.Launched {
		a := Action{Kind: KindQuit, Target: app}
		if known && !platform.IsRunning(e.P, running, app) {
			a.Skip, a.Reason = true, "already closed"
		}
		plan.Actions = append(plan.Actions, a)
	}
	for _, app := range cur.Quit {
		a := Action{Kind: KindLaunch, Target: app}
		if known && platform.IsRunning(e.P, running, app) {
			a.Skip, a.Reason = true, "already running"
		}
		plan.Actions = append(plan.Actions, a)
	}
	// Re-enter the previous mode: its on_exit hooks ran when we left it.
	if plan.Mode != "" {
		if prev, err := e.Cfg.Resolve(plan.Mode, e.GOOS); err == nil {
			plan.Icon = prev.Icon
			if len(prev.OnExit) > 0 {
				for _, c := range prev.Run {
					plan.Actions = append(plan.Actions, Action{Kind: KindRun, Target: c})
				}
			}
		}
	}
	return plan, nil
}

// Back rolls back the current mode and makes the previous one current.
func (e *Engine) Back(ctx context.Context, dryRun bool) (*Plan, *Result, error) {
	plan, err := e.BackPlan(ctx)
	if err != nil {
		return nil, nil, err
	}
	res := e.execute(ctx, plan, dryRun, nil)
	if dryRun {
		return plan, res, nil
	}
	st, err := state.Load(e.StatePath)
	if err != nil {
		return plan, res, err
	}
	st.Pop()
	return plan, res, st.Save(e.StatePath)
}

// execute runs actions one by one; failures are reported, never fatal.
func (e *Engine) execute(ctx context.Context, plan *Plan, dryRun bool, onSuccess func(Action)) *Result {
	res := &Result{}
	grace := time.Duration(e.Cfg.Settings.QuitGraceSeconds) * time.Second
	for _, a := range plan.Actions {
		verb := string(a.Kind)
		if a.Skip {
			res.Skipped++
			e.report("skip", verb, a.Label(), a.Reason)
			continue
		}
		if dryRun {
			e.report("plan", verb, a.Label(), "")
			res.Done++
			continue
		}
		var err error
		note := ""
		switch a.Kind {
		case KindLaunch:
			err = e.P.LaunchApp(ctx, a.Target)
		case KindQuit:
			err = e.P.QuitApp(ctx, a.Target, grace, e.Cfg.Settings.ForceQuit)
		case KindURL:
			err = e.P.OpenURL(ctx, a.Target, e.Cfg.Settings.Browser)
		case KindDND:
			err = e.P.SetDND(ctx, a.DNDOn)
		case KindRun, KindExitHook:
			note, err = e.runHook(ctx, a.Target, plan.hookEnv(a.Kind))
		case KindSpotify:
			err = e.P.OpenURL(ctx, spotifyURI(a.Target), "")
		case KindLayout:
			err = e.placeWindow(ctx, a.Target, a.Rect)
		case KindSlack:
			err = e.setSlack(ctx, plan, *a.Slack)
		}
		if errors.Is(err, platform.ErrUnsupported) {
			res.Unsupported++
			e.report("warn", verb, a.Label(), err.Error())
			continue
		}
		if err != nil {
			res.Failed++
			res.Errors = append(res.Errors, fmt.Errorf("%s %s: %w", verb, a.Label(), err))
			e.report("fail", verb, a.Label(), err.Error())
			continue
		}
		res.Done++
		if onSuccess != nil {
			onSuccess(a)
		}
		e.report("ok", verb, a.Label(), note)
	}
	return res
}

// WindowWait is how long layout steps wait for a freshly launched app's window.
var WindowWait = 15 * time.Second

func (e *Engine) placeWindow(ctx context.Context, app string, r platform.Rect) error {
	deadline := time.Now().Add(WindowWait)
	for {
		err := e.P.PlaceWindow(ctx, app, r)
		if !errors.Is(err, platform.ErrNoWindow) || time.Now().After(deadline) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// SlackAPI is the part of the Slack client the engine needs.
type SlackAPI interface {
	Get(ctx context.Context) (slack.Status, error)
	Set(ctx context.Context, s slack.Status) error
}

func (e *Engine) setSlack(ctx context.Context, plan *Plan, s slack.Status) error {
	if e.Slack == nil {
		return fmt.Errorf("%w: set $%s to a Slack user token", platform.ErrUnsupported, e.Cfg.Settings.SlackTokenEnv)
	}
	if !plan.Rollback {
		before, err := e.Slack.Get(ctx)
		if err != nil {
			return err
		}
		plan.slackBefore = &before
	}
	return e.Slack.Set(ctx, s)
}

// spotifyURI turns open.spotify.com links into spotify: URIs so the
// desktop app opens them directly.
func spotifyURI(s string) string {
	const web = "https://open.spotify.com/"
	if strings.HasPrefix(s, web) {
		p := strings.SplitN(strings.TrimPrefix(s, web), "?", 2)[0]
		return "spotify:" + strings.ReplaceAll(strings.Trim(p, "/"), "/", ":")
	}
	return s
}

func (e *Engine) runHook(ctx context.Context, command string, env []string) (string, error) {
	timeout := time.Duration(e.Cfg.Settings.CommandTimeoutSeconds) * time.Second
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := e.P.Shell(cctx, command, env)
	if cctx.Err() == context.DeadlineExceeded {
		return "", fmt.Errorf("timed out after %s", timeout)
	}
	return lastLine(out), err
}

func (e *Engine) report(status, verb, target, note string) {
	if e.Report != nil {
		e.Report.Step(status, verb, target, note)
	}
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		s = s[i+1:]
	}
	if len(s) > 80 {
		s = s[:77] + "..."
	}
	return s
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func mergeApps(a, b []string) []string {
	out := append([]string(nil), a...)
	for _, x := range b {
		if !platform.ContainsApp(out, x) {
			out = append(out, x)
		}
	}
	return out
}
