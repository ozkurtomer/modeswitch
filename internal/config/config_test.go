package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sample = `
[settings]
quit_grace_seconds = 3

[profiles.base]
dnd = true
quit = ["Discord", "Steam"]

[profiles.work]
extends = "base"
description = "Deep work"
icon = "💼"
launch = ["Visual Studio Code", "Slack"]
urls = ["https://github.com"]
run = ["echo hi"]

[profiles.work.os.linux]
launch = ["code", "slack"]

[profiles.chill]
dnd = false
launch = ["Spotify", "Discord"]
quit = ["Slack"]
`

func TestParseAndResolve(t *testing.T) {
	cfg, err := Parse([]byte(sample))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if cfg.Settings.QuitGraceSeconds != 3 || cfg.Settings.CommandTimeoutSeconds != 60 {
		t.Fatalf("defaults not applied: %+v", cfg.Settings)
	}
	if got := strings.Join(cfg.Names(), ","); got != "base,chill,work" {
		t.Fatalf("names = %s", got)
	}

	w, err := cfg.Resolve("work", "darwin")
	if err != nil {
		t.Fatal(err)
	}
	if w.DND == nil || !*w.DND {
		t.Fatal("dnd should be inherited from base")
	}
	if strings.Join(w.Quit, ",") != "Discord,Steam" {
		t.Fatalf("quit = %v", w.Quit)
	}
	if strings.Join(w.Launch, ",") != "Visual Studio Code,Slack" {
		t.Fatalf("launch = %v", w.Launch)
	}

	wl, _ := cfg.Resolve("WORK", "linux")
	if strings.Join(wl.Launch, ",") != "code,slack" {
		t.Fatalf("linux override not applied: %v", wl.Launch)
	}
}

func TestLaunchWinsOverQuit(t *testing.T) {
	cfg, err := Parse([]byte(`
[profiles.a]
launch = ["Discord"]
quit = ["discord", "Steam"]
`))
	if err != nil {
		t.Fatal(err)
	}
	p, _ := cfg.Resolve("a", "linux")
	if strings.Join(p.Quit, ",") != "Steam" {
		t.Fatalf("quit = %v", p.Quit)
	}
}

func TestValidation(t *testing.T) {
	cases := map[string]string{
		"reserved":     "[profiles.status]\n",
		"bad name":     "[profiles.\"my mode\"]\n",
		"bad extends":  "[profiles.a]\nextends = \"nope\"\n",
		"cycle":        "[profiles.a]\nextends = \"b\"\n[profiles.b]\nextends = \"a\"\n",
		"bad os":       "[profiles.a.os.beos]\nlaunch = []\n",
		"url scheme":   "[profiles.a]\nurls = [\"github.com\"]\n",
		"unknown key":  "[profiles.a]\nlauch = [\"x\"]\n",
		"no profiles":  "[settings]\n",
		"syntax error": "[profiles.a\n",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse([]byte(src)); err == nil {
				t.Fatalf("expected error for %q", src)
			}
		})
	}
}

func TestLoadNotFound(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "missing.toml"))
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestLoadFromDisk(t *testing.T) {
	p := filepath.Join(t.TempDir(), "profiles.toml")
	if err := os.WriteFile(p, []byte(sample), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Path != p {
		t.Fatalf("path = %s", cfg.Path)
	}
}

func TestDefaultPathEnv(t *testing.T) {
	t.Setenv(EnvConfigPath, "/tmp/x.toml")
	if DefaultPath() != "/tmp/x.toml" {
		t.Fatal(DefaultPath())
	}
}

// The shipped example must stay valid and behave as documented.
func TestExampleFile(t *testing.T) {
	cfg, err := Load(filepath.Join("..", "..", "examples", "profiles.toml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, goos := range []string{"darwin", "linux", "windows"} {
		f, err := cfg.Resolve("focus", goos)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range f.Launch {
			if strings.EqualFold(a, "slack") {
				t.Fatalf("%s: focus must not launch Slack: %v", goos, f.Launch)
			}
		}
		if len(f.URLs) != 0 {
			t.Fatalf("%s: focus clears urls, got %v", goos, f.URLs)
		}
		if !strings.Contains(strings.Join(f.Quit, ","), "Discord") {
			t.Fatalf("%s: focus should inherit quit list from calm: %v", goos, f.Quit)
		}
	}
}
