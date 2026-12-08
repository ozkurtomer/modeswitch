package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ozkurtomer/modeswitch/internal/platform"
	"github.com/ozkurtomer/modeswitch/internal/state"
	"github.com/ozkurtomer/modeswitch/internal/ui"
)

func TestTimedDetachAndStatus(t *testing.T) {
	dir := writeCfg(t)
	fake := platform.NewFake()
	out, err := run(t, fake, dir, "work", "--for", "50m", "--detach")
	if err != nil || !strings.Contains(out, "back at") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	st, _ := state.Load(filepath.Join(dir, "state.json"))
	if st.Current == nil || st.Current.Until == nil || time.Until(*st.Current.Until) < 49*time.Minute {
		t.Fatalf("until not saved: %+v", st.Current)
	}
	out, _ = run(t, fake, dir, "status")
	if !strings.Contains(out, "ends") || !strings.Contains(out, "left") {
		t.Fatalf("status missing timer:\n%s", out)
	}
	out, _ = run(t, fake, dir, "bar", "--format", "waybar")
	var wb map[string]string
	if err := json.Unmarshal([]byte(out), &wb); err != nil || wb["class"] != "work" || !strings.Contains(wb["text"], "work") {
		t.Fatalf("waybar: %v %q", err, out)
	}
}

func TestBarXbar(t *testing.T) {
	dir := writeCfg(t)
	out, err := run(t, platform.NewFake(), dir, "bar")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(out, "\n")
	if lines[0] != "◐" || lines[1] != "---" {
		t.Fatalf("header:\n%s", out)
	}
	if !strings.Contains(out, "💼 work | shell=") || !strings.Contains(out, "param1=chill") {
		t.Fatalf("items:\n%s", out)
	}
	if strings.Contains(out, "Back") {
		t.Fatalf("no back item without an active mode:\n%s", out)
	}
}

func TestPickLoop(t *testing.T) {
	a := &app{out: ui.New(true)}
	items := []pickItem{{name: "work"}, {name: "focus"}, {name: "chill"}}
	cases := map[string]int{
		"\r":             0,
		"j\r":            1,
		"jjj\r":          0, // wraps
		"\x1b[B\x1b[B\r": 2,
		"k\r":            2,
		"3":              2,
	}
	for in, want := range cases {
		got, err := a.pickLoop(strings.NewReader(in), &bytes.Buffer{}, items, 0)
		if err != nil || got != want {
			t.Errorf("pickLoop(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	if _, err := a.pickLoop(strings.NewReader("q"), &bytes.Buffer{}, items, 0); err != errPickCancelled {
		t.Errorf("q should cancel, got %v", err)
	}
}

const communityProfile = `# A shared profile
[settings]
force_quit = true

[profiles.pomodoro]
icon = "🍅"
description = "25 minutes, one task"
dnd = true
quit = ["Slack"]

[[profiles.pomodoro.layout]]
app = "Code"
x = 0.0
y = 0.0
width = 1.0
height = 1.0
`

func TestProfileAddAndList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/raw/pomodoro.toml":
			w.Write([]byte(communityProfile))
		case "/api":
			w.Write([]byte(`[{"name":"pomodoro.toml","type":"file"},{"name":"README.md","type":"file"}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	oldRaw, oldAPI := profilesRawURL, profilesAPIURL
	profilesRawURL, profilesAPIURL = srv.URL+"/raw/", srv.URL+"/api"
	defer func() { profilesRawURL, profilesAPIURL = oldRaw, oldAPI }()

	dir := writeCfg(t)
	fake := platform.NewFake()

	out, err := run(t, fake, dir, "profile", "list")
	if err != nil || !strings.Contains(out, "pomodoro") || !strings.Contains(out, "25 minutes") || strings.Contains(out, "README") {
		t.Fatalf("list: %v\n%s", err, out)
	}

	if _, err := run(t, fake, dir, "profile", "add", "pomodoro", "--yes"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "profiles.toml"))
	if !strings.Contains(string(data), "[profiles.pomodoro]") || strings.Contains(string(data), "force_quit") {
		t.Fatalf("config after add:\n%s", data)
	}
	if !strings.Contains(string(data), "[profiles.work]") {
		t.Fatal("existing profiles lost")
	}

	// Same name again is refused; --as renames every table header.
	if _, err := run(t, fake, dir, "profile", "add", "pomodoro", "--yes"); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("duplicate: %v", err)
	}
	if _, err := run(t, fake, dir, "profile", "add", "pomodoro", "--as", "tomato", "--yes"); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(filepath.Join(dir, "profiles.toml"))
	if !strings.Contains(string(data), "[[profiles.tomato.layout]]") {
		t.Fatalf("rename:\n%s", data)
	}
	if _, err := run(t, fake, dir, "profile", "add", "nope", "--yes"); err == nil || !strings.Contains(err.Error(), "no community profile") {
		t.Fatalf("missing: %v", err)
	}
	if out, err := run(t, fake, dir, "check"); err != nil {
		t.Fatalf("config invalid after installs: %v\n%s", err, out)
	}
}

func TestCommunityProfilesAreValid(t *testing.T) {
	files, _ := filepath.Glob("../../profiles/*.toml")
	if len(files) == 0 {
		t.Skip("no community profiles")
	}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".toml")
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		_, got, err := loadProfileSource(context.Background(), f)
		if err != nil || got != name {
			t.Errorf("%s: name=%q err=%v (file name must match the profile)", f, got, err)
		}
		_ = data
	}
}
