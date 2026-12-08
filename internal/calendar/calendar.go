// Package calendar reads iCalendar (.ics) feeds and finds the events that are
// happening at a given time. It supports the subset used by Google Calendar,
// Outlook and iCloud exports: timed events, TZID, UTC times, EXDATE and the
// common RRULE forms (DAILY / WEEKLY / MONTHLY with INTERVAL, BYDAY, COUNT and
// UNTIL). All-day and cancelled events are ignored.
package calendar

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// Event is a single VEVENT.
type Event struct {
	UID      string
	Summary  string
	Start    time.Time
	End      time.Time
	RRule    string
	ExDates  map[int64]bool
	AllDay   bool
	Canceled bool
}

// Occurrence is one concrete instance of an event.
type Occurrence struct {
	UID     string
	Summary string
	Start   time.Time
	End     time.Time
}

// ID identifies this instance (recurring events share a UID).
func (o Occurrence) ID() string { return o.UID + "@" + strconv.FormatInt(o.Start.Unix(), 10) }

// Fetch reads an .ics feed from an http(s)/webcal URL or a local file.
func Fetch(ctx context.Context, src string) ([]byte, error) {
	if strings.HasPrefix(src, "webcal://") {
		src = "https://" + strings.TrimPrefix(src, "webcal://")
	}
	if !strings.HasPrefix(src, "http://") && !strings.HasPrefix(src, "https://") {
		return os.ReadFile(src)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
	if err != nil {
		return nil, err
	}
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("calendar: %s", resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 20<<20))
}

// unfold joins RFC 5545 folded lines.
func unfold(r io.Reader) []string {
	var lines []string
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1024*1024), 10*1024*1024)
	for sc.Scan() {
		l := strings.TrimRight(sc.Text(), "\r")
		if (strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t")) && len(lines) > 0 {
			lines[len(lines)-1] += l[1:]
			continue
		}
		lines = append(lines, l)
	}
	return lines
}

// Parse reads all VEVENTs from an .ics document.
func Parse(r io.Reader) ([]Event, error) {
	var events []Event
	var cur *Event
	var dur time.Duration
	for _, line := range unfold(r) {
		switch line {
		case "BEGIN:VEVENT":
			cur, dur = &Event{ExDates: map[int64]bool{}}, 0
			continue
		case "END:VEVENT":
			if cur != nil {
				if cur.End.IsZero() && !cur.Start.IsZero() {
					cur.End = cur.Start.Add(dur)
				}
				if !cur.Start.IsZero() {
					events = append(events, *cur)
				}
			}
			cur = nil
			continue
		}
		if cur == nil {
			continue
		}
		name, params, value := splitLine(line)
		switch name {
		case "UID":
			cur.UID = value
		case "SUMMARY":
			cur.Summary = unescape(value)
		case "STATUS":
			cur.Canceled = strings.EqualFold(value, "CANCELLED")
		case "RRULE":
			cur.RRule = value
		case "DTSTART", "DTEND":
			t, allDay, err := parseTime(value, params)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			if name == "DTSTART" {
				cur.Start, cur.AllDay = t, allDay
			} else {
				cur.End = t
			}
		case "DURATION":
			dur = parseDuration(value)
		case "EXDATE":
			for _, v := range strings.Split(value, ",") {
				if t, _, err := parseTime(v, params); err == nil {
					cur.ExDates[t.Unix()] = true
				}
			}
		}
	}
	return events, nil
}

func splitLine(line string) (name string, params map[string]string, value string) {
	params = map[string]string{}
	i := strings.IndexByte(line, ':')
	if i < 0 {
		return line, params, ""
	}
	head, value := line[:i], line[i+1:]
	parts := strings.Split(head, ";")
	name = strings.ToUpper(parts[0])
	for _, p := range parts[1:] {
		if kv := strings.SplitN(p, "=", 2); len(kv) == 2 {
			params[strings.ToUpper(kv[0])] = strings.Trim(kv[1], `"`)
		}
	}
	return name, params, value
}

func unescape(s string) string {
	return strings.NewReplacer(`\n`, " ", `\N`, " ", `\,`, ",", `\;`, ";", `\\`, `\`).Replace(s)
}

func parseTime(v string, params map[string]string) (time.Time, bool, error) {
	v = strings.TrimSpace(v)
	if params["VALUE"] == "DATE" || len(v) == 8 {
		t, err := time.ParseInLocation("20060102", v, time.Local)
		return t, true, err
	}
	if strings.HasSuffix(v, "Z") {
		t, err := time.Parse("20060102T150405Z", v)
		return t, false, err
	}
	loc := time.Local
	if tz := params["TZID"]; tz != "" {
		if l, err := time.LoadLocation(tz); err == nil {
			loc = l
		}
	}
	t, err := time.ParseInLocation("20060102T150405", v, loc)
	return t, false, err
}

// parseDuration handles the common "PT1H30M" / "P1D" forms.
func parseDuration(v string) time.Duration {
	v = strings.TrimPrefix(strings.TrimPrefix(v, "+"), "P")
	var d time.Duration
	num := ""
	inTime := false
	for _, r := range v {
		switch {
		case r >= '0' && r <= '9':
			num += string(r)
		case r == 'T':
			inTime = true
		default:
			n, _ := strconv.Atoi(num)
			num = ""
			switch {
			case r == 'W':
				d += time.Duration(n) * 7 * 24 * time.Hour
			case r == 'D':
				d += time.Duration(n) * 24 * time.Hour
			case r == 'H' && inTime:
				d += time.Duration(n) * time.Hour
			case r == 'M' && inTime:
				d += time.Duration(n) * time.Minute
			case r == 'S' && inTime:
				d += time.Duration(n) * time.Second
			}
		}
	}
	return d
}

// Active returns the event occurrences overlapping [at, at+lead] — i.e.
// running now or starting within lead.
func Active(events []Event, at time.Time, lead time.Duration) []Occurrence {
	var out []Occurrence
	for _, e := range events {
		if e.AllDay || e.Canceled || !e.End.After(e.Start) {
			continue
		}
		for _, o := range occurrences(e, at.Add(-48*time.Hour), at.Add(lead+time.Minute)) {
			if !o.Start.After(at.Add(lead)) && o.End.After(at) {
				out = append(out, o)
			}
		}
	}
	return out
}

var weekdays = map[string]time.Weekday{"SU": time.Sunday, "MO": time.Monday, "TU": time.Tuesday,
	"WE": time.Wednesday, "TH": time.Thursday, "FR": time.Friday, "SA": time.Saturday}

// occurrences expands e into instances that start before `to` and end after `from`.
func occurrences(e Event, from, to time.Time) []Occurrence {
	length := e.End.Sub(e.Start)
	mk := func(s time.Time) Occurrence {
		return Occurrence{UID: e.UID, Summary: e.Summary, Start: s, End: s.Add(length)}
	}
	if e.RRule == "" {
		if e.Start.Before(to) && e.End.After(from) {
			return []Occurrence{mk(e.Start)}
		}
		return nil
	}
	rule := map[string]string{}
	for _, p := range strings.Split(e.RRule, ";") {
		if kv := strings.SplitN(p, "=", 2); len(kv) == 2 {
			rule[strings.ToUpper(kv[0])] = kv[1]
		}
	}
	interval, _ := strconv.Atoi(rule["INTERVAL"])
	if interval < 1 {
		interval = 1
	}
	count, _ := strconv.Atoi(rule["COUNT"])
	var until time.Time
	if u := rule["UNTIL"]; u != "" {
		until, _, _ = parseTime(u, map[string]string{})
	}
	var byDay []time.Weekday
	for _, d := range strings.Split(rule["BYDAY"], ",") {
		d = strings.TrimLeft(d, "+-0123456789")
		if wd, ok := weekdays[d]; ok {
			byDay = append(byDay, wd)
		}
	}

	var out []Occurrence
	emitted := 0
	ok := func(s time.Time) bool { // returns false to stop
		if count > 0 && emitted >= count {
			return false
		}
		if !until.IsZero() && s.After(until) {
			return false
		}
		emitted++
		if !e.ExDates[s.Unix()] && s.Before(to) && s.Add(length).After(from) {
			out = append(out, mk(s))
		}
		return s.Before(to)
	}
	const maxIter = 5000
	switch rule["FREQ"] {
	case "DAILY":
		for i, s := 0, e.Start; i < maxIter; i, s = i+1, s.AddDate(0, 0, interval) {
			if !ok(s) {
				break
			}
		}
	case "WEEKLY":
		if len(byDay) == 0 {
			byDay = []time.Weekday{e.Start.Weekday()}
		}
		weekStart := e.Start.AddDate(0, 0, -int(e.Start.Weekday()))
		for i := 0; i < maxIter; i++ {
			week := weekStart.AddDate(0, 0, 7*interval*i)
			stop := false
			for d := time.Sunday; d <= time.Saturday && !stop; d++ {
				if !contains(byDay, d) {
					continue
				}
				s := week.AddDate(0, 0, int(d))
				if s.Before(e.Start) {
					continue
				}
				stop = !ok(s)
			}
			if stop {
				break
			}
		}
	case "MONTHLY":
		for i, s := 0, e.Start; i < maxIter; i, s = i+1, e.Start.AddDate(0, interval*(i+1), 0) {
			if !ok(s) {
				break
			}
		}
	case "YEARLY":
		for i, s := 0, e.Start; i < maxIter; i, s = i+1, e.Start.AddDate(interval*(i+1), 0, 0) {
			if !ok(s) {
				break
			}
		}
	}
	return out
}

func contains(l []time.Weekday, d time.Weekday) bool {
	for _, x := range l {
		if x == d {
			return true
		}
	}
	return false
}
