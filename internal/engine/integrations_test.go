package engine

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ozkurtomer/modeswitch/internal/config"
	"github.com/ozkurtomer/modeswitch/internal/platform"
	"github.com/ozkurtomer/modeswitch/internal/slack"
	"github.com/ozkurtomer/modeswitch/internal/state"
)

const integrationsCfg = `
[profiles.focus]
launch = ["Code"]
spotify = "https://open.spotify.com/playlist/37i9dQZF1DWZeKCadgRdKQ?si=abc"
slack = { text = "Heads down", emoji = ":headphones:", expire_minutes = 60 }

[[profiles.focus.layout]]
app = "Code"
x = 0.0
y = 0.0
width = 0.6
height = 1.0

[[profiles.focus.layout]]
app = "Terminal"
x = 0.6
y = 0.0
width = 0.4
height = 1.0
`

type fakeSlack struct {
	cur  slack.Status
	sets []slack.Status
}

func (f *fakeSlack) Get(context.Context) (slack.Status, error) { return f.cur, nil }
func (f *fakeSlack) Set(_ context.Context, s slack.Status) error {
	f.sets = append(f.sets, s)
	f.cur = s
	return nil
}

func setupIntegrations(t *testing.T) (*Engine, *platform.Fake, *fakeSlack) {
	t.Helper()
	cfg, err := config.Parse([]byte(integrationsCfg))
	if err != nil {
		t.Fatal(err)
	}
	fake := platform.NewFake("Terminal")
	e := New(cfg, fake, filepath.Join(t.TempDir(), "state.json"), &rec{})
	e.GOOS = "linux"
	sl := &fakeSlack{cur: slack.Status{Text: "Lunch", Emoji: ":taco:"}}
	e.Slack = sl
	return e, fake, sl
}

func TestIntegrationsApplyAndRollback(t *testing.T) {
	e, fake, sl := setupIntegrations(t)
	ctx := context.Background()
	_, res, err := e.Switch(ctx, "focus", false)
	if err != nil || !res.OK() {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	calls := strings.Join(fake.Calls, " ")
	for _, want := range []string{
		"launch:Code",
		"place:Code:0.00,0.00,0.60,1.00",
		"place:Terminal:0.60,0.00,0.40,1.00",
		"url:spotify:playlist:37i9dQZF1DWZeKCadgRdKQ",
	} {
		if !strings.Contains(calls, want) {
			t.Errorf("missing %q in %v", want, fake.Calls)
		}
	}
	if len(sl.sets) != 1 || sl.sets[0].Text != "Heads down" || sl.sets[0].Expiration == 0 {
		t.Fatalf("slack set: %+v", sl.sets)
	}
	st, _ := state.Load(e.StatePath)
	if st.Current.SlackBefore == nil || st.Current.SlackBefore.Text != "Lunch" {
		t.Fatalf("slack before not saved: %+v", st.Current)
	}

	if _, _, err := e.Back(ctx, false); err != nil {
		t.Fatal(err)
	}
	if sl.cur.Text != "Lunch" || sl.cur.Emoji != ":taco:" {
		t.Fatalf("slack not restored: %+v", sl.cur)
	}
}

func TestSlackWithoutTokenIsSkippedNotFatal(t *testing.T) {
	e, _, _ := setupIntegrations(t)
	e.Slack = nil
	_, res, err := e.Switch(context.Background(), "focus", false)
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK() || res.Unsupported != 1 {
		t.Fatalf("missing token should be a warning: %+v", res)
	}
}

func TestFilterIntegrations(t *testing.T) {
	e, fake, sl := setupIntegrations(t)
	plan, err := e.Plan(context.Background(), "focus")
	if err != nil {
		t.Fatal(err)
	}
	skip, err := ParseKinds([]string{"integrations", "layout"})
	if err != nil {
		t.Fatal(err)
	}
	plan.Filter(nil, skip)
	if _, err := e.Apply(context.Background(), plan, false); err != nil {
		t.Fatal(err)
	}
	if len(sl.sets) != 0 || strings.Contains(strings.Join(fake.Calls, " "), "place:") {
		t.Fatalf("filtered steps ran: %v %v", fake.Calls, sl.sets)
	}
}

func TestSpotifyURI(t *testing.T) {
	for in, want := range map[string]string{
		"spotify:album:1":                         "spotify:album:1",
		"https://open.spotify.com/track/abc?si=x": "spotify:track:abc",
		"https://open.spotify.com/playlist/xyz/":  "spotify:playlist:xyz",
	} {
		if got := spotifyURI(in); got != want {
			t.Errorf("spotifyURI(%q) = %q, want %q", in, got, want)
		}
	}
}
