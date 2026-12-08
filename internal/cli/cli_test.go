package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ozkurtomer/modeswitch/internal/config"
	"github.com/ozkurtomer/modeswitch/internal/platform"
)

const testCfg = `
[profiles.work]
icon = "💼"
description = "Deep work"
dnd = true
launch = ["Code"]
quit = ["Discord"]

[profiles.chill]
launch = ["Spotify"]
`

// run executes the CLI against a fake platform and captures stdout.
func run(t *testing.T, fake *platform.Fake, dir string, args ...string) (string, error) {
	t.Helper()
	old := newPlatform
	newPlatform = func(*config.Config) platform.Platform { return fake }
	defer func() { newPlatform = old }()

	root := NewRootCmd()
	root.SetArgs(append([]string{
		"--no-color",
		"--config", filepath.Join(dir, "profiles.toml"),
		"--state", filepath.Join(dir, "state.json"),
	}, args...))

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = w
	runErr := root.ExecuteContext(context.Background())
	w.Close()
	os.Stdout = stdout
	var buf bytes.Buffer
	buf.ReadFrom(r)
	return buf.String(), runErr
}

func writeCfg(t *testing.T) string {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "profiles.toml"), []byte(testCfg), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestEndToEnd(t *testing.T) {
	dir := writeCfg(t)
	fake := platform.NewFake("Discord")

	out, err := run(t, fake, dir, "work", "--dry-run")
	if err != nil || !strings.Contains(out, "Dry run") || len(fake.Calls) != 0 {
		t.Fatalf("dry-run: err=%v calls=%v\n%s", err, fake.Calls, out)
	}

	out, err = run(t, fake, dir, "work")
	if err != nil || !strings.Contains(out, "work active") {
		t.Fatalf("switch: %v\n%s", err, out)
	}

	out, _ = run(t, fake, dir, "status")
	if !strings.Contains(out, "💼") || !strings.Contains(out, "Code") {
		t.Fatalf("status:\n%s", out)
	}
	out, _ = run(t, fake, dir, "status", "--short")
	if strings.TrimSpace(out) != "💼 work" {
		t.Fatalf("status --short: %q", out)
	}

	out, _ = run(t, fake, dir, "list")
	if !strings.Contains(out, "● 💼") {
		t.Fatalf("list should mark active mode:\n%s", out)
	}

	fake.Calls = nil
	out, err = run(t, fake, dir, "back")
	if err != nil || !strings.Contains(out, "restored") {
		t.Fatalf("back: %v\n%s", err, out)
	}
	if strings.Join(fake.Calls, ",") != "dnd:false,quit:Code,launch:Discord" {
		t.Fatalf("back calls: %v", fake.Calls)
	}

	out, _ = run(t, fake, dir, "back")
	if !strings.Contains(out, "Nothing to undo") {
		t.Fatalf("second back:\n%s", out)
	}
}

func TestFailureExitCode(t *testing.T) {
	dir := writeCfg(t)
	fake := platform.NewFake()
	fake.FailOn["launch:Code"] = errors.New("not installed")
	out, err := run(t, fake, dir, "work")
	var ee *ExitError
	if !errors.As(err, &ee) || ee.Code != 1 {
		t.Fatalf("want exit 1, got %v\n%s", err, out)
	}
	if !strings.Contains(out, "not installed") || !strings.Contains(out, "1 failed") {
		t.Fatalf("output:\n%s", out)
	}
}

func TestUnknownModeAndMissingConfig(t *testing.T) {
	dir := writeCfg(t)
	if _, err := run(t, platform.NewFake(), dir, "party"); err == nil || !strings.Contains(err.Error(), "available: chill, work") {
		t.Fatalf("err = %v", err)
	}
	empty := t.TempDir()
	if _, err := run(t, platform.NewFake(), empty, "work"); !errors.Is(err, config.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestInitWritesValidConfig(t *testing.T) {
	dir := t.TempDir()
	fake := platform.NewFake("Slack", "Visual Studio Code", "Discord")
	out, err := run(t, fake, dir, "init", "--force")
	if err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	cfg, err := config.Load(filepath.Join(dir, "profiles.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Profiles) != 4 {
		t.Fatalf("profiles: %v", cfg.Names())
	}
}

func TestSkipAndCheck(t *testing.T) {
	dir := writeCfg(t)
	fake := platform.NewFake("Discord")
	if _, err := run(t, fake, dir, "work", "--skip", "apps"); err != nil {
		t.Fatal(err)
	}
	for _, c := range fake.Calls {
		if strings.HasPrefix(c, "launch:") || strings.HasPrefix(c, "quit:") {
			t.Fatalf("--skip apps ignored: %v", fake.Calls)
		}
	}
	if _, err := run(t, fake, dir, "work", "--only", "nonsense"); err == nil {
		t.Fatal("expected error for unknown step type")
	}
	out, err := run(t, fake, dir, "check")
	if err != nil || !strings.Contains(out, "is valid") || !strings.Contains(out, "1 launch") {
		t.Fatalf("check: %v\n%s", err, out)
	}
}

func TestNotifyAndLock(t *testing.T) {
	dir := writeCfg(t)
	cfgPath := filepath.Join(dir, "profiles.toml")
	data, _ := os.ReadFile(cfgPath)
	os.WriteFile(cfgPath, append([]byte("[settings]\nnotify = true\n"), data...), 0o644)

	fake := platform.NewFake()
	if _, err := run(t, fake, dir, "chill"); err != nil {
		t.Fatal(err)
	}
	if len(fake.Notifications) != 1 || !strings.HasPrefix(fake.Notifications[0], "chill active") {
		t.Fatalf("notifications: %v", fake.Notifications)
	}

	lock := filepath.Join(dir, "modeswitch.lock")
	os.WriteFile(lock, []byte("1"), 0o644)
	if _, err := run(t, fake, dir, "work"); err == nil || !strings.Contains(err.Error(), "already running") {
		t.Fatalf("expected lock error, got %v", err)
	}
	// Dry runs never need the lock.
	if _, err := run(t, fake, dir, "work", "--dry-run"); err != nil {
		t.Fatalf("dry-run blocked by lock: %v", err)
	}
}
