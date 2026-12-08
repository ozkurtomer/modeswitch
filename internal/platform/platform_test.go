package platform

import (
	"reflect"
	"testing"
)

func TestSameApp(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"Slack", "slack", true},
		{"Slack.exe", "slack", true},
		{"Visual Studio Code.app", "visual studio code", true},
		{"/usr/bin/code", "code", true},
		{"gnome-text-edit", "gnome-text-editor", true}, // /proc comm is truncated to 15 chars
		{"Slack", "Discord", false},
	}
	for _, c := range cases {
		if got := SameApp(c.a, c.b); got != c.want {
			t.Errorf("SameApp(%q,%q)=%v want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestParseAppleList(t *testing.T) {
	got := parseAppleList("Finder, Slack, Safari, slack\n")
	want := []string{"Finder", "Safari", "Slack"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
	if parseAppleList("  ") != nil {
		t.Fatal("expected nil")
	}
}

func TestParseTasklistCSV(t *testing.T) {
	out := `"System Idle Process","0","Services","0","8 K"
"Slack.exe","1234","Console","1","120,000 K"
"slack.exe","1235","Console","1","20,000 K"
"Code.exe","999","Console","1","300,000 K"
`
	got := parseTasklistCSV(out)
	want := []string{"Code", "Slack", "System Idle Process"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
	if len(parseTasklistCSV("INFO: No tasks are running which match the specified criteria.")) != 0 {
		t.Fatal("INFO line should be ignored")
	}
}

func TestParseGSettingsBool(t *testing.T) {
	if v, ok := parseGSettingsBool("false\n"); !ok || v {
		t.Fatal("false")
	}
	if v, ok := parseGSettingsBool("true"); !ok || !v {
		t.Fatal("true")
	}
	if _, ok := parseGSettingsBool("No such schema"); ok {
		t.Fatal("garbage")
	}
}

func TestMacDNDFromAssertions(t *testing.T) {
	on, err := macDNDFromAssertions([]byte(`{"data":[{"storeAssertionRecords":[{"assertionDetails":{}}]}]}`))
	if err != nil || !on {
		t.Fatalf("on=%v err=%v", on, err)
	}
	off, err := macDNDFromAssertions([]byte(`{"data":[{}]}`))
	if err != nil || off {
		t.Fatalf("off=%v err=%v", off, err)
	}
	if _, err := macDNDFromAssertions([]byte(`nope`)); err == nil {
		t.Fatal("expected error")
	}
}

func TestOptionDefaults(t *testing.T) {
	o := Options{}.withDefaults()
	if o.MacDNDOnShortcut != "modeswitch-dnd-on" || o.MacDNDOffShortcut != "modeswitch-dnd-off" {
		t.Fatalf("defaults: %+v", o)
	}
	o = Options{MacDNDOnShortcut: "x"}.withDefaults()
	if o.MacDNDOnShortcut != "x" {
		t.Fatal("explicit value overwritten")
	}
}

func TestWindowParsing(t *testing.T) {
	x, y, w, h, err := parseWmctrlWorkArea("0  - DG: 1x1  VP: 0,0  WA: 0,0 1x1  A\n1  * DG: 3840x2160  VP: 0,0  WA: 0,27 3840x2133  Desktop 2\n")
	if err != nil || x != 0 || y != 27 || w != 3840 || h != 2133 {
		t.Fatalf("got %d %d %d %d %v", x, y, w, h, err)
	}
	if _, _, _, _, err := parseWmctrlWorkArea("garbage"); err == nil {
		t.Fatal("expected error")
	}
	b, err := parseInts("0, 0, 1728, 1117\n", 4)
	if err != nil || b[2] != 1728 || b[3] != 1117 {
		t.Fatalf("got %v %v", b, err)
	}
	px, py, pw, ph := Rect{X: 0.5, Y: 0, W: 0.5, H: 1}.Pixels(0, 25, 1728, 1092)
	if px != 864 || py != 25 || pw != 864 || ph != 1092 {
		t.Fatalf("pixels: %d %d %d %d", px, py, pw, ph)
	}
}
