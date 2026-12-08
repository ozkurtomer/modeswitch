package engine

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ozkurtomer/modeswitch/internal/config"
	"github.com/ozkurtomer/modeswitch/internal/platform"
	"github.com/ozkurtomer/modeswitch/internal/state"
)

const cfgSrc = `
[settings]
quit_grace_seconds = 1

[profiles.work]
icon = "💼"
dnd = true
launch = ["Code", "Slack"]
quit = ["Discord", "Steam"]
urls = ["https://github.com"]
run = ["docker compose up -d"]
on_exit = ["docker compose stop"]

[profiles.chill]
dnd = false
launch = ["Spotify", "Discord"]
quit = ["Slack"]
`

type rec struct{ lines []string }

func (r *rec) Step(status, verb, target, note string) {
	r.lines = append(r.lines, status+" "+verb+" "+target)
}

func setup(t *testing.T, running ...string) (*Engine, *platform.Fake, *rec) {
	t.Helper()
	cfg, err := config.Parse([]byte(cfgSrc))
	if err != nil {
		t.Fatal(err)
	}
	fake := platform.NewFake(running...)
	r := &rec{}
	e := New(cfg, fake, filepath.Join(t.TempDir(), "state.json"), r)
	e.GOOS = "linux"
	return e, fake, r
}

func TestSwitchSkipsNoOps(t *testing.T) {
	e, fake, _ := setup(t, "Slack", "Discord")
	_, res, err := e.Switch(context.Background(), "work", false)
	if err != nil || !res.OK() {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	want := []string{
		"dnd:true", "quit:Discord", "launch:Code",
		"url:https://github.com", "shell:docker compose up -d",
	}
	if strings.Join(fake.Calls, "|") != strings.Join(want, "|") {
		t.Fatalf("calls:\n got %v\nwant %v", fake.Calls, want)
	}
	if res.Skipped != 2 { // Steam not running, Slack already running
		t.Fatalf("skipped = %d", res.Skipped)
	}
	st, _ := state.Load(e.StatePath)
	if st.Current.Mode != "work" || strings.Join(st.Current.Launched, ",") != "Code" ||
		strings.Join(st.Current.Quit, ",") != "Discord" || !st.Current.DNDSet || *st.Current.DNDBefore {
		t.Fatalf("snapshot: %+v", st.Current)
	}
}

func TestDryRunChangesNothing(t *testing.T) {
	e, fake, r := setup(t)
	_, _, err := e.Switch(context.Background(), "work", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.Calls) != 0 {
		t.Fatalf("dry-run executed: %v", fake.Calls)
	}
	if len(r.lines) == 0 || !strings.HasPrefix(r.lines[0], "plan ") {
		t.Fatalf("report: %v", r.lines)
	}
	st, _ := state.Load(e.StatePath)
	if st.Current != nil {
		t.Fatal("dry-run wrote state")
	}
}

func TestFailuresDoNotAbort(t *testing.T) {
	e, fake, _ := setup(t)
	fake.FailOn["launch:Code"] = errors.New("boom")
	fake.FailOn["dnd:true"] = platform.ErrUnsupported
	_, res, err := e.Switch(context.Background(), "work", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Failed != 1 || res.Unsupported != 1 || res.OK() {
		t.Fatalf("res = %+v", res)
	}
	// Later steps still ran.
	if !contains(fake.Calls, "launch:Slack") || !contains(fake.Calls, "shell:docker compose up -d") {
		t.Fatalf("calls = %v", fake.Calls)
	}
	st, _ := state.Load(e.StatePath)
	if contains(st.Current.Launched, "Code") || st.Current.DNDSet {
		t.Fatalf("failed steps must not be recorded: %+v", st.Current)
	}
}

func TestSwitchRunsOnExitAndBackRestores(t *testing.T) {
	ctx := context.Background()
	e, fake, _ := setup(t, "Discord")
	if _, _, err := e.Switch(ctx, "work", false); err != nil {
		t.Fatal(err)
	}
	fake.Calls = nil
	if _, _, err := e.Switch(ctx, "chill", false); err != nil {
		t.Fatal(err)
	}
	if fake.Calls[0] != "shell:docker compose stop" {
		t.Fatalf("on_exit should run first: %v", fake.Calls)
	}

	fake.Calls = nil
	plan, res, err := e.Back(ctx, false)
	if err != nil || !res.OK() {
		t.Fatalf("back: %v %+v", err, res)
	}
	if plan.Mode != "work" || plan.From != "chill" {
		t.Fatalf("plan: %+v", plan)
	}
	// chill launched Spotify + Discord and quit Slack; DND was on before chill.
	for _, c := range []string{"dnd:true", "quit:Spotify", "quit:Discord", "launch:Slack", "shell:docker compose up -d"} {
		if !contains(fake.Calls, c) {
			t.Fatalf("missing %s in %v", c, fake.Calls)
		}
	}
	st, _ := state.Load(e.StatePath)
	if st.Current.Mode != "work" {
		t.Fatalf("current = %s", st.Current.Mode)
	}

	// Back again: undo work entirely.
	fake.Calls = nil
	if _, _, err := e.Back(ctx, false); err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"shell:docker compose stop", "dnd:false", "quit:Code", "launch:Discord"} {
		if !contains(fake.Calls, c) {
			t.Fatalf("missing %s in %v", c, fake.Calls)
		}
	}
	if _, _, err := e.Back(ctx, false); !errors.Is(err, ErrNoActiveMode) {
		t.Fatalf("want ErrNoActiveMode, got %v", err)
	}
}

func TestReactivateSameModeMerges(t *testing.T) {
	ctx := context.Background()
	e, fake, _ := setup(t)
	e.Switch(ctx, "work", false)
	fake.Running = nil // user closed everything manually
	e.Switch(ctx, "work", false)
	st, _ := state.Load(e.StatePath)
	if len(st.History) != 0 {
		t.Fatalf("same mode should not grow history: %+v", st.History)
	}
	if len(st.Current.Launched) != 2 {
		t.Fatalf("launched = %v", st.Current.Launched)
	}
}

func TestUnknownMode(t *testing.T) {
	e, _, _ := setup(t)
	if _, _, err := e.Switch(context.Background(), "party", false); err == nil {
		t.Fatal("expected error")
	}
}

func contains(list []string, s string) bool {
	for _, l := range list {
		if l == s {
			return true
		}
	}
	return false
}

func TestHookEnv(t *testing.T) {
	ctx := context.Background()
	e, fake, _ := setup(t)
	e.Switch(ctx, "work", false)
	if got := strings.Join(fake.LastEnv, " "); got != "MODESWITCH_MODE=work MODESWITCH_FROM= MODESWITCH_ACTION=enter" {
		t.Fatalf("enter env: %s", got)
	}
	fake.Calls = nil
	e.Switch(ctx, "chill", false)
	// chill has no run hooks, so the last shell call was work's on_exit.
	if got := strings.Join(fake.LastEnv, " "); got != "MODESWITCH_MODE=chill MODESWITCH_FROM=work MODESWITCH_ACTION=exit" {
		t.Fatalf("exit env: %s", got)
	}
}

func TestFilter(t *testing.T) {
	ctx := context.Background()
	e, fake, _ := setup(t)
	plan, err := e.Plan(ctx, "work")
	if err != nil {
		t.Fatal(err)
	}
	skip, err := ParseKinds([]string{"urls", "hooks"})
	if err != nil {
		t.Fatal(err)
	}
	plan.Filter(nil, skip)
	if _, err := e.Apply(ctx, plan, false); err != nil {
		t.Fatal(err)
	}
	for _, c := range fake.Calls {
		if strings.HasPrefix(c, "url:") || strings.HasPrefix(c, "shell:") {
			t.Fatalf("filtered step ran: %v", fake.Calls)
		}
	}

	only, _ := ParseKinds([]string{"dnd"})
	plan2, _ := e.Plan(ctx, "chill")
	plan2.Filter(only, nil)
	for _, a := range plan2.Actions {
		if a.Kind != KindDND && !a.Skip {
			t.Fatalf("--only dnd left %s active", a.Kind)
		}
	}
	if _, err := ParseKinds([]string{"bogus"}); err == nil {
		t.Fatal("expected error for unknown kind")
	}
}
