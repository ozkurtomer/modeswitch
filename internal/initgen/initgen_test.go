package initgen

import (
	"strings"
	"testing"

	"github.com/ozkurtomer/modeswitch/internal/config"
)

func TestClassify(t *testing.T) {
	cases := map[string]Category{
		"Slack": Comms, "Code.exe": Dev, "Visual Studio Code": Dev,
		"Discord": Social, "steam": Gaming, "Spotify": Media, "Foobar": Unsorted,
	}
	for app, want := range cases {
		if got := Classify(app); got != want {
			t.Errorf("Classify(%q) = %s, want %s", app, got, want)
		}
	}
}

// The generated file must always be valid config, on every OS.
func TestGenerateIsValidConfig(t *testing.T) {
	running := []string{"Slack", "Visual Studio Code", "Discord", "Spotify", "zoom.us", "Steam", "Foobar"}
	for _, goos := range []string{"darwin", "linux", "windows"} {
		for _, apps := range [][]string{running, nil} {
			out := Generate(Detect(apps), goos)
			cfg, err := config.Parse([]byte(out))
			if err != nil {
				t.Fatalf("%s: generated config invalid: %v\n%s", goos, err, out)
			}
			for _, n := range []string{"work", "focus", "meeting", "chill"} {
				if _, ok := cfg.Profiles[n]; !ok {
					t.Fatalf("%s: missing profile %s", goos, n)
				}
			}
		}
	}
	out := Generate(Detect(running), "darwin")
	if !strings.Contains(out, `quit = ["Discord", "Steam", "Spotify"]`) {
		t.Fatalf("work should quit distractions:\n%s", out)
	}
	if !strings.Contains(out, "Foobar") {
		t.Fatal("unsorted apps should be listed as a comment")
	}
}
