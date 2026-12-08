package daemon

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ozkurtomer/modeswitch/internal/calendar"
	"github.com/ozkurtomer/modeswitch/internal/config"
	"github.com/ozkurtomer/modeswitch/internal/state"
)

type fakeSwitcher struct {
	st  state.State
	log []string
}

func (f *fakeSwitcher) Switch(ctx context.Context, mode, trigger, id string, until *time.Time) error {
	f.log = append(f.log, "switch:"+mode+":"+trigger)
	f.st.Push(state.Snapshot{Mode: mode, Until: until, Trigger: trigger, TriggerID: id})
	return nil
}

func (f *fakeSwitcher) Back(ctx context.Context) error {
	f.log = append(f.log, "back")
	f.st.Pop()
	return nil
}

func (f *fakeSwitcher) Current() (*state.Snapshot, error) { return f.st.Current, nil }

const cfgSrc = `
[profiles.work]
[profiles.focus]
[profiles.meeting]

[[schedule]]
mode = "work"
at = "09:00"
days = ["weekdays"]

[[schedule]]
mode = "focus"
at = "14:00"
for = "50m"

[calendar]
ics = "test.ics"
keywords = ["sync", "review"]
lead_minutes = 1
`

func setup(t *testing.T, now *time.Time, events []calendar.Event) (*Daemon, *fakeSwitcher) {
	cfg, err := config.Parse([]byte(cfgSrc))
	if err != nil {
		t.Fatal(err)
	}
	sw := &fakeSwitcher{}
	d := New(func() (*config.Config, error) { return cfg, nil }, sw)
	d.Now = func() time.Time { return *now }
	d.Logf = func(string, ...any) {}
	d.FetchCalendar = func(context.Context, string) ([]calendar.Event, error) { return events, nil }
	return d, sw
}

func TestScheduleAndTimer(t *testing.T) {
	ctx := context.Background()
	loc := time.Local
	now := time.Date(2026, 12, 8, 8, 59, 30, 0, loc) // Tuesday
	d, sw := setup(t, &now, nil)

	d.Tick(ctx)
	if len(sw.log) != 0 {
		t.Fatalf("fired early: %v", sw.log)
	}
	now = now.Add(time.Minute) // 09:00:30
	d.Tick(ctx)
	d.Tick(ctx) // must not fire twice
	if strings.Join(sw.log, ",") != "switch:work:schedule" {
		t.Fatalf("log: %v", sw.log)
	}

	now = time.Date(2026, 12, 8, 14, 0, 5, 0, loc)
	d.Tick(ctx)
	if sw.st.Current.Mode != "focus" || sw.st.Current.Until == nil {
		t.Fatalf("timed focus not set: %+v", sw.st.Current)
	}
	now = now.Add(49 * time.Minute)
	d.Tick(ctx)
	if sw.st.Current.Mode != "focus" {
		t.Fatal("reverted too early")
	}
	now = now.Add(2 * time.Minute)
	d.Tick(ctx)
	if sw.st.Current.Mode != "work" {
		t.Fatalf("timer did not revert: %+v", sw.st.Current)
	}

	// Saturday: weekday entry must not fire.
	now = time.Date(2026, 12, 12, 9, 0, 10, 0, loc)
	sw.log = nil
	d.Tick(ctx)
	for _, l := range sw.log {
		if l == "switch:work:schedule" {
			t.Fatal("weekday entry fired on Saturday")
		}
	}
}

func TestCalendar(t *testing.T) {
	ctx := context.Background()
	start := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	events := []calendar.Event{
		{UID: "a", Summary: "Weekly sync", Start: start, End: start.Add(30 * time.Minute)},
		{UID: "b", Summary: "Lunch", Start: start.Add(2 * time.Hour), End: start.Add(3 * time.Hour)},
	}
	now := start.Add(-30 * time.Second) // within 1 minute lead
	d, sw := setup(t, &now, events)
	sw.st.Push(state.Snapshot{Mode: "work"})

	d.Tick(ctx)
	if sw.st.Current.Mode != "meeting" || sw.st.Current.Trigger != "calendar" {
		t.Fatalf("calendar did not switch: %+v %v", sw.st.Current, sw.log)
	}
	// User leaves the meeting mode manually: don't force it back.
	sw.Back(ctx)
	now = start.Add(5 * time.Minute)
	d.Tick(ctx)
	if sw.st.Current.Mode != "work" {
		t.Fatal("re-switched an event the user already left")
	}
	// Lunch has no keyword match.
	now = start.Add(2*time.Hour + time.Minute)
	d.Tick(ctx)
	if sw.st.Current.Mode != "work" {
		t.Fatal("keyword filter ignored")
	}
}

func TestDue(t *testing.T) {
	e := config.ScheduleEntry{Mode: "x", At: "18:30", Days: []string{"friday"}}
	fri := time.Date(2026, 12, 11, 18, 31, 0, 0, time.Local)
	if !Due(e, fri) || Due(e, fri.Add(2*time.Minute)) || Due(e, fri.AddDate(0, 0, 1)) {
		t.Fatal("Due wrong")
	}
}
