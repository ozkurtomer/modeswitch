// Package daemon runs modeswitch in the background: it fires scheduled
// switches, follows a calendar for automatic meeting mode and rolls back
// timed modes when they expire.
package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ozkurtomer/modeswitch/internal/calendar"
	"github.com/ozkurtomer/modeswitch/internal/config"
	"github.com/ozkurtomer/modeswitch/internal/state"
)

// Switcher performs switches on behalf of the daemon.
type Switcher interface {
	// Switch activates mode. until may be nil.
	Switch(ctx context.Context, mode, trigger, triggerID string, until *time.Time) error
	// Back rolls back the current mode.
	Back(ctx context.Context) error
	// Current returns the active snapshot (nil when none).
	Current() (*state.Snapshot, error)
}

// Daemon holds the scheduler state between ticks.
type Daemon struct {
	// Config returns the current config; it is called every tick so edits
	// to profiles.toml are picked up without a restart.
	Config func() (*config.Config, error)
	S      Switcher
	Now    func() time.Time
	Logf   func(format string, args ...any)
	// FetchCalendar loads and parses the calendar feed.
	FetchCalendar func(ctx context.Context, src string) ([]calendar.Event, error)
	// CalendarRefresh is how often the feed is downloaded again.
	CalendarRefresh time.Duration

	fired      map[string]string // schedule key -> date it fired
	handled    map[string]bool   // calendar occurrence IDs already acted on
	events     []calendar.Event
	fetchedAt  time.Time
	fetchedSrc string
}

// New returns a daemon with default hooks.
func New(cfg func() (*config.Config, error), s Switcher) *Daemon {
	return &Daemon{
		Config: cfg, S: s, Now: time.Now,
		Logf: func(f string, a ...any) { fmt.Fprintf(os.Stderr, time.Now().Format("15:04:05 ")+f+"\n", a...) },
		FetchCalendar: func(ctx context.Context, src string) ([]calendar.Event, error) {
			data, err := calendar.Fetch(ctx, src)
			if err != nil {
				return nil, err
			}
			return calendar.Parse(strings.NewReader(string(data)))
		},
		CalendarRefresh: 5 * time.Minute,
	}
}

// Run ticks until ctx is cancelled.
func (d *Daemon) Run(ctx context.Context, every time.Duration, heartbeat string) error {
	d.Logf("modeswitch daemon started (pid %d)", os.Getpid())
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		d.Tick(ctx)
		if heartbeat != "" {
			writeHeartbeat(heartbeat)
		}
		select {
		case <-ctx.Done():
			if heartbeat != "" {
				os.Remove(heartbeat)
			}
			d.Logf("modeswitch daemon stopped")
			return nil
		case <-t.C:
		}
	}
}

// Tick runs one scheduling round.
func (d *Daemon) Tick(ctx context.Context) {
	if d.fired == nil {
		d.fired, d.handled = map[string]string{}, map[string]bool{}
	}
	now := d.Now()
	cfg, err := d.Config()
	if err != nil {
		d.Logf("config error: %v", err)
		return
	}
	cur, err := d.S.Current()
	if err != nil {
		d.Logf("state error: %v", err)
		return
	}

	// 1. Timed modes.
	if cur != nil && cur.Until != nil && !now.Before(*cur.Until) {
		d.Logf("%s timer ended, switching back", cur.Mode)
		if err := d.S.Back(ctx); err != nil {
			d.Logf("back failed: %v", err)
		}
		if cur, err = d.S.Current(); err != nil {
			return
		}
	}

	// 2. Schedule.
	today := now.Format("2006-01-02")
	for i, e := range cfg.Schedule {
		key := fmt.Sprintf("%d:%s@%s", i, e.Mode, e.At)
		if d.fired[key] == today || !Due(e, now) {
			continue
		}
		d.fired[key] = today
		if cur != nil && strings.EqualFold(cur.Mode, e.Mode) {
			continue
		}
		var until *time.Time
		if e.For != "" {
			if dur, err := time.ParseDuration(e.For); err == nil {
				u := now.Add(dur)
				until = &u
			}
		}
		d.Logf("schedule: switching to %s (%s)", e.Mode, e.At)
		if err := d.S.Switch(ctx, e.Mode, "schedule", key, until); err != nil {
			d.Logf("switch to %s failed: %v", e.Mode, err)
		}
		cur, _ = d.S.Current()
	}

	// 3. Calendar.
	if cal := cfg.Calendar; cal != nil {
		d.calendarTick(ctx, cal, now, cur)
	}
}

// Due reports whether a schedule entry should fire at now. An entry fires
// during the two minutes after its time so a sleeping laptop or a slow tick
// doesn't miss it.
func Due(e config.ScheduleEntry, now time.Time) bool {
	days, err := config.ParseDays(e.Days)
	if err != nil || !days[now.Weekday()] {
		return false
	}
	h, m, err := config.ParseClock(e.At)
	if err != nil {
		return false
	}
	at := time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, now.Location())
	return !now.Before(at) && now.Before(at.Add(2*time.Minute))
}

func (d *Daemon) calendarTick(ctx context.Context, cal *config.Calendar, now time.Time, cur *state.Snapshot) {
	if d.fetchedSrc != cal.ICS || now.Sub(d.fetchedAt) >= d.CalendarRefresh {
		events, err := d.FetchCalendar(ctx, cal.ICS)
		if err != nil {
			d.Logf("calendar: %v", err)
		} else {
			d.events = events
		}
		d.fetchedAt, d.fetchedSrc = now, cal.ICS
	}
	lead := time.Duration(cal.LeadMinutes) * time.Minute
	for _, occ := range calendar.Active(d.events, now, lead) {
		if !matches(occ.Summary, cal.Keywords) || d.handled[occ.ID()] {
			continue
		}
		d.handled[occ.ID()] = true
		if cur != nil && strings.EqualFold(cur.Mode, cal.Mode) {
			return
		}
		end := occ.End
		d.Logf("calendar: %q — switching to %s until %s", occ.Summary, cal.Mode, end.Format("15:04"))
		if err := d.S.Switch(ctx, cal.Mode, "calendar", occ.ID(), &end); err != nil {
			d.Logf("switch to %s failed: %v", cal.Mode, err)
		}
		return
	}
}

func matches(title string, keywords []string) bool {
	if len(keywords) == 0 {
		return true
	}
	t := strings.ToLower(title)
	for _, k := range keywords {
		if strings.Contains(t, strings.ToLower(k)) {
			return true
		}
	}
	return false
}

// Heartbeat is written by a running daemon so `status` can report it.
type Heartbeat struct {
	PID     int       `json:"pid"`
	Updated time.Time `json:"updated"`
}

// HeartbeatPath returns the heartbeat file next to the state file.
func HeartbeatPath(statePath string) string {
	return filepath.Join(filepath.Dir(statePath), "daemon.json")
}

func writeHeartbeat(path string) {
	data, _ := json.Marshal(Heartbeat{PID: os.Getpid(), Updated: time.Now()})
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = os.WriteFile(path, data, 0o644)
}

// Running reports whether a daemon wrote a heartbeat recently.
func Running(statePath string) (bool, *Heartbeat) {
	data, err := os.ReadFile(HeartbeatPath(statePath))
	if err != nil {
		return false, nil
	}
	var hb Heartbeat
	if json.Unmarshal(data, &hb) != nil {
		return false, nil
	}
	return time.Since(hb.Updated) < 2*time.Minute, &hb
}
