package calendar

import (
	"strings"
	"testing"
	"time"
)

const ics = "BEGIN:VCALENDAR\r\n" +
	"BEGIN:VEVENT\r\nUID:one\r\nSUMMARY:Design review\r\nDTSTART:20261208T100000Z\r\nDTEND:20261208T110000Z\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:standup\r\nSUMMARY:Daily standup\\, team\r\nDTSTART;TZID=Europe/Istanbul:20261201T093000\r\n" +
	"DURATION:PT15M\r\nRRULE:FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR\r\nEXDATE;TZID=Europe/Istanbul:20261209T093000\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:allday\r\nSUMMARY:Holiday\r\nDTSTART;VALUE=DATE:20261208\r\nDTEND;VALUE=DATE:20261209\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:gone\r\nSUMMARY:Cancelled sync\r\nSTATUS:CANCELLED\r\nDTSTART:20261208T100000Z\r\nDTEND:20261208T110000Z\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:long\r\nSUMMARY:A very long\r\n  folded title\r\nDTSTART:20261210T150000Z\r\nDTEND:20261210T160000Z\r\nEND:VEVENT\r\n" +
	"END:VCALENDAR\r\n"

func mustParse(t *testing.T) []Event {
	t.Helper()
	ev, err := Parse(strings.NewReader(ics))
	if err != nil {
		t.Fatal(err)
	}
	return ev
}

func at(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestParse(t *testing.T) {
	ev := mustParse(t)
	if len(ev) != 5 {
		t.Fatalf("events = %d", len(ev))
	}
	if ev[1].Summary != "Daily standup, team" || ev[1].End.Sub(ev[1].Start) != 15*time.Minute {
		t.Fatalf("standup = %+v", ev[1])
	}
	if ev[4].Summary != "A very long folded title" {
		t.Fatalf("unfold: %q", ev[4].Summary)
	}
}

func TestActive(t *testing.T) {
	ev := mustParse(t)
	cases := []struct {
		now  string
		lead time.Duration
		want string
	}{
		{"2026-12-08T10:30:00Z", 0, "one"},               // single event in progress
		{"2026-12-08T09:59:00Z", 2 * time.Minute, "one"}, // lead time
		{"2026-12-08T09:59:00Z", 0, ""},                  // not yet
		{"2026-12-08T06:35:00Z", 0, "standup"},           // 09:35 Istanbul, Tuesday
		{"2026-12-09T06:35:00Z", 0, ""},                  // Wednesday excluded by EXDATE
		{"2026-12-12T06:35:00Z", 0, ""},                  // Saturday: not in BYDAY
		{"2026-12-14T06:40:00Z", 0, "standup"},           // next Monday
		{"2026-12-08T12:00:00Z", 0, ""},                  // all-day + cancelled ignored
	}
	for _, c := range cases {
		got := Active(ev, at(c.now), c.lead)
		ids := []string{}
		for _, o := range got {
			ids = append(ids, o.UID)
		}
		if strings.Join(ids, ",") != c.want {
			t.Errorf("%s lead=%s: got %v want %q", c.now, c.lead, ids, c.want)
		}
	}
}

func TestRRuleCountUntilDaily(t *testing.T) {
	src := "BEGIN:VEVENT\nUID:d\nDTSTART:20261201T080000Z\nDTEND:20261201T083000Z\nRRULE:FREQ=DAILY;INTERVAL=2;COUNT=3\nEND:VEVENT\n" +
		"BEGIN:VEVENT\nUID:m\nDTSTART:20261001T120000Z\nDTEND:20261001T130000Z\nRRULE:FREQ=MONTHLY;UNTIL=20261201T000000Z\nEND:VEVENT\n"
	ev, _ := Parse(strings.NewReader(src))
	hits := func(now string) int { return len(Active(ev, at(now), 0)) }
	if hits("2026-12-03T08:10:00Z") != 1 || hits("2026-12-02T08:10:00Z") != 0 || hits("2026-12-07T08:10:00Z") != 0 {
		t.Fatal("daily interval/count wrong")
	}
	if hits("2026-11-01T12:30:00Z") != 1 || hits("2026-12-01T12:30:00Z") != 0 {
		t.Fatal("monthly until wrong")
	}
}

func TestParseDuration(t *testing.T) {
	if parseDuration("PT1H30M") != 90*time.Minute || parseDuration("P1D") != 24*time.Hour || parseDuration("P1W") != 7*24*time.Hour {
		t.Fatal("durations")
	}
}
