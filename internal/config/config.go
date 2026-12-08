// Package config loads and validates modeswitch profile files (TOML).
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// EnvConfigPath overrides the default config location when set.
const EnvConfigPath = "MODESWITCH_CONFIG"

// ReservedNames cannot be used as profile names because they collide with
// built-in sub-commands.
var ReservedNames = map[string]bool{
	"status": true, "back": true, "init": true, "list": true, "ls": true,
	"doctor": true, "edit": true, "help": true, "version": true,
	"completion": true, "switch": true, "check": true, "undo": true, "prev": true,
	"daemon": true, "pick": true, "profile": true, "profiles": true, "bar": true, "timer": true,
}

var nameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*$`)

// Config is the root document of profiles.toml.
type Config struct {
	Settings Settings            `toml:"settings"`
	Profiles map[string]*Profile `toml:"profiles"`
	// Schedule switches modes automatically (needs `modeswitch daemon`).
	Schedule []ScheduleEntry `toml:"schedule"`
	// Calendar switches to a meeting mode while a calendar event is running.
	Calendar *Calendar `toml:"calendar"`

	// Path is the file the config was loaded from (not part of the TOML).
	Path string `toml:"-"`
}

// Settings are global knobs that apply to every profile.
type Settings struct {
	// Browser to open URLs with. Empty means the OS default browser.
	Browser string `toml:"browser"`
	// Seconds to wait for an app to quit gracefully.
	QuitGraceSeconds int `toml:"quit_grace_seconds"`
	// Show a desktop notification after each switch.
	Notify bool `toml:"notify"`
	// Force-kill apps that ignore the graceful quit request.
	ForceQuit bool `toml:"force_quit"`
	// Per-command timeout for run / on_exit hooks.
	CommandTimeoutSeconds int `toml:"command_timeout_seconds"`
	// Shell used for hooks. Defaults to $SHELL / sh on Unix, cmd on Windows.
	Shell string `toml:"shell"`
	// macOS only: names of the Shortcuts used to toggle Focus / DND.
	MacDNDOnShortcut  string `toml:"macos_dnd_on_shortcut"`
	MacDNDOffShortcut string `toml:"macos_dnd_off_shortcut"`
	// Name of the environment variable holding a Slack user token
	// (xoxp-…, scope users.profile:read + users.profile:write).
	SlackTokenEnv string `toml:"slack_token_env"`
}

// ScheduleEntry switches to Mode at a time of day.
type ScheduleEntry struct {
	Mode string `toml:"mode"`
	// At is a 24h local time, "09:00".
	At string `toml:"at"`
	// Days limits the entry to some weekdays: "mon".."sun", or "weekdays",
	// "weekends". Empty means every day.
	Days []string `toml:"days"`
	// For optionally reverts the switch after a duration, e.g. "50m".
	For string `toml:"for"`
}

// Calendar describes an iCalendar (.ics) feed used for automatic meeting mode.
type Calendar struct {
	// ICS is an https://, webcal:// URL or a local file path.
	ICS string `toml:"ics"`
	// Mode is the profile to activate during events (default "meeting").
	Mode string `toml:"mode"`
	// Keywords, if set, only match events whose title contains one of them.
	Keywords []string `toml:"keywords"`
	// LeadMinutes switches this many minutes before an event starts.
	LeadMinutes int `toml:"lead_minutes"`
}

// SlackStatus is set on the user's Slack profile while a mode is active.
type SlackStatus struct {
	Text  string `toml:"text"`
	Emoji string `toml:"emoji"`
	// ExpireMinutes clears the status automatically after a while (0 = never).
	ExpireMinutes int `toml:"expire_minutes"`
}

// Window places an app's front window on the main screen. Values are
// fractions of the usable screen area (0.0–1.0).
type Window struct {
	App    string  `toml:"app"`
	X      float64 `toml:"x"`
	Y      float64 `toml:"y"`
	Width  float64 `toml:"width"`
	Height float64 `toml:"height"`
}

// Profile describes a single mode such as "work" or "chill".
type Profile struct {
	Description string   `toml:"description"`
	Icon        string   `toml:"icon"`
	Extends     string   `toml:"extends"`
	DND         *bool    `toml:"dnd"`
	Launch      []string `toml:"launch"`
	Quit        []string `toml:"quit"`
	URLs        []string `toml:"urls"`
	Run         []string `toml:"run"`
	OnExit      []string `toml:"on_exit"`
	// Spotify is a Spotify URI or link to start playing, e.g.
	// "spotify:playlist:37i9dQZF1DWZeKCadgRdKQ".
	Spotify string       `toml:"spotify"`
	Slack   *SlackStatus `toml:"slack"`
	Layout  []Window     `toml:"layout"`

	// OS-specific overrides: [profiles.work.os.linux] launch = [...]
	OS map[string]*Override `toml:"os"`

	// Name is filled in after loading.
	Name string `toml:"-"`
}

// Override replaces list fields of a profile on a given OS
// (keys: "darwin", "linux", "windows").
type Override struct {
	Launch []string `toml:"launch"`
	Quit   []string `toml:"quit"`
	URLs   []string `toml:"urls"`
	Run    []string `toml:"run"`
	OnExit []string `toml:"on_exit"`
	Layout []Window `toml:"layout"`
}

// DefaultPath returns the config path, honouring $MODESWITCH_CONFIG and
// $XDG_CONFIG_HOME. On macOS and Linux it is ~/.config/modeswitch/profiles.toml;
// on Windows %AppData%\modeswitch\profiles.toml.
func DefaultPath() string {
	if p := os.Getenv(EnvConfigPath); p != "" {
		return ExpandHome(p)
	}
	return filepath.Join(Dir(), "profiles.toml")
}

// Dir returns the modeswitch configuration directory.
func Dir() string {
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "modeswitch")
	}
	if runtime.GOOS == "windows" {
		if d, err := os.UserConfigDir(); err == nil {
			return filepath.Join(d, "modeswitch")
		}
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "modeswitch")
}

// ExpandHome replaces a leading "~" with the user's home directory.
func ExpandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[1:])
		}
	}
	return p
}

// ErrNotFound is returned when the config file does not exist.
var ErrNotFound = errors.New("config file not found")

// Load reads and validates the config at path.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%w: %s (run `modeswitch init` to create one)", ErrNotFound, path)
		}
		return nil, err
	}
	cfg, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	cfg.Path = path
	return cfg, nil
}

// Parse decodes and validates TOML bytes.
func Parse(data []byte) (*Config, error) {
	var cfg Config
	md, err := toml.Decode(string(data), &cfg)
	if err != nil {
		return nil, err
	}
	if undec := md.Undecoded(); len(undec) > 0 {
		keys := make([]string, 0, len(undec))
		for _, k := range undec {
			keys = append(keys, k.String())
		}
		return nil, fmt.Errorf("unknown keys: %s", strings.Join(keys, ", "))
	}
	cfg.applyDefaults()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (c *Config) applyDefaults() {
	if c.Settings.QuitGraceSeconds <= 0 {
		c.Settings.QuitGraceSeconds = 5
	}
	if c.Settings.CommandTimeoutSeconds <= 0 {
		c.Settings.CommandTimeoutSeconds = 60
	}
	if c.Settings.MacDNDOnShortcut == "" {
		c.Settings.MacDNDOnShortcut = "modeswitch-dnd-on"
	}
	if c.Settings.SlackTokenEnv == "" {
		c.Settings.SlackTokenEnv = "SLACK_TOKEN"
	}
	if c.Calendar != nil && c.Calendar.Mode == "" {
		c.Calendar.Mode = "meeting"
	}
	if c.Settings.MacDNDOffShortcut == "" {
		c.Settings.MacDNDOffShortcut = "modeswitch-dnd-off"
	}
	if c.Profiles == nil {
		c.Profiles = map[string]*Profile{}
	}
	for name, p := range c.Profiles {
		if p == nil {
			p = &Profile{}
			c.Profiles[name] = p
		}
		p.Name = name
	}
}

// Validate checks names, inheritance and OS keys. All problems are reported
// at once so users can fix their file in one go.
func (c *Config) Validate() error {
	var problems []string
	if len(c.Profiles) == 0 {
		problems = append(problems, "no profiles defined (add a [profiles.<name>] table)")
	}
	for _, name := range c.Names() {
		p := c.Profiles[name]
		lower := strings.ToLower(name)
		switch {
		case !nameRe.MatchString(name):
			problems = append(problems, fmt.Sprintf("profile %q: names may only contain letters, digits, '-' and '_'", name))
		case ReservedNames[lower]:
			problems = append(problems, fmt.Sprintf("profile %q: name is reserved for a built-in command", name))
		}
		if p.Extends != "" {
			if _, ok := c.Profiles[p.Extends]; !ok {
				problems = append(problems, fmt.Sprintf("profile %q: extends unknown profile %q", name, p.Extends))
			} else if c.hasCycle(name) {
				problems = append(problems, fmt.Sprintf("profile %q: circular extends chain", name))
			}
		}
		for osName := range p.OS {
			if osName != "darwin" && osName != "linux" && osName != "windows" {
				problems = append(problems, fmt.Sprintf("profile %q: unknown os %q (use darwin, linux or windows)", name, osName))
			}
		}
		for _, u := range p.URLs {
			if !strings.Contains(u, "://") {
				problems = append(problems, fmt.Sprintf("profile %q: url %q must include a scheme like https://", name, u))
			}
		}
	}
	for i, s := range c.Schedule {
		where := fmt.Sprintf("schedule #%d", i+1)
		if _, ok := c.Lookup(s.Mode); !ok {
			problems = append(problems, fmt.Sprintf("%s: unknown mode %q", where, s.Mode))
		}
		if _, _, err := ParseClock(s.At); err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", where, err))
		}
		if _, err := ParseDays(s.Days); err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", where, err))
		}
		if s.For != "" {
			if d, err := time.ParseDuration(s.For); err != nil || d <= 0 {
				problems = append(problems, fmt.Sprintf("%s: for = %q is not a duration like \"50m\" or \"1h30m\"", where, s.For))
			}
		}
	}
	if cal := c.Calendar; cal != nil {
		if cal.ICS == "" {
			problems = append(problems, "calendar: ics must be set to an .ics URL or file")
		}
		if _, ok := c.Lookup(cal.Mode); !ok {
			problems = append(problems, fmt.Sprintf("calendar: unknown mode %q", cal.Mode))
		}
	}
	for _, name := range c.Names() {
		windows := append([]Window(nil), c.Profiles[name].Layout...)
		for _, ov := range c.Profiles[name].OS {
			if ov != nil {
				windows = append(windows, ov.Layout...)
			}
		}
		for _, w := range windows {
			if w.App == "" {
				problems = append(problems, fmt.Sprintf("profile %q: layout entry without app", name))
			}
			for _, v := range []float64{w.X, w.Y, w.Width, w.Height} {
				if v < 0 || v > 1 {
					problems = append(problems, fmt.Sprintf("profile %q: layout for %q uses fractions of the screen, values must be between 0 and 1", name, w.App))
					break
				}
			}
			if w.Width == 0 || w.Height == 0 || w.X+w.Width > 1.0001 || w.Y+w.Height > 1.0001 {
				problems = append(problems, fmt.Sprintf("profile %q: layout for %q must have width/height > 0 and fit on the screen", name, w.App))
			}
		}
	}
	if len(problems) > 0 {
		return &ValidationError{Problems: problems}
	}
	return nil
}

// ParseClock parses "HH:MM" (24h).
func ParseClock(s string) (hour, minute int, err error) {
	t, err := time.Parse("15:04", strings.TrimSpace(s))
	if err != nil {
		return 0, 0, fmt.Errorf("at = %q must be a 24h time like \"09:00\"", s)
	}
	return t.Hour(), t.Minute(), nil
}

// ParseDays turns day names into a set of weekdays. Empty means every day.
func ParseDays(days []string) (map[time.Weekday]bool, error) {
	all := map[string][]time.Weekday{
		"sun": {time.Sunday}, "mon": {time.Monday}, "tue": {time.Tuesday}, "wed": {time.Wednesday},
		"thu": {time.Thursday}, "fri": {time.Friday}, "sat": {time.Saturday},
		"weekdays": {time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday},
		"weekends": {time.Saturday, time.Sunday},
	}
	out := map[time.Weekday]bool{}
	if len(days) == 0 {
		for d := time.Sunday; d <= time.Saturday; d++ {
			out[d] = true
		}
		return out, nil
	}
	for _, d := range days {
		k := strings.ToLower(strings.TrimSpace(d))
		if len(k) > 3 && k != "weekdays" && k != "weekends" {
			k = k[:3] // "monday" → "mon"
		}
		ws, ok := all[k]
		if !ok {
			return nil, fmt.Errorf("unknown day %q (use mon..sun, weekdays or weekends)", d)
		}
		for _, w := range ws {
			out[w] = true
		}
	}
	return out, nil
}

func (c *Config) hasCycle(start string) bool {
	seen := map[string]bool{}
	for cur := start; cur != ""; {
		if seen[cur] {
			return true
		}
		seen[cur] = true
		p, ok := c.Profiles[cur]
		if !ok {
			return false
		}
		cur = p.Extends
	}
	return false
}

// ValidationError lists every problem found in a config file.
type ValidationError struct{ Problems []string }

func (e *ValidationError) Error() string {
	return "invalid config:\n  - " + strings.Join(e.Problems, "\n  - ")
}

// Names returns profile names sorted alphabetically.
func (c *Config) Names() []string {
	names := make([]string, 0, len(c.Profiles))
	for n := range c.Profiles {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// Lookup finds a profile by name (case-insensitive).
func (c *Config) Lookup(name string) (*Profile, bool) {
	if p, ok := c.Profiles[name]; ok {
		return p, true
	}
	for n, p := range c.Profiles {
		if strings.EqualFold(n, name) {
			return p, true
		}
	}
	return nil, false
}

// Resolve returns the effective profile for the given OS: parent profiles
// ("extends") are merged first, then OS overrides are applied.
func (c *Config) Resolve(name, goos string) (*Profile, error) {
	p, ok := c.Lookup(name)
	if !ok {
		return nil, fmt.Errorf("unknown mode %q (available: %s)", name, strings.Join(c.Names(), ", "))
	}
	out := &Profile{Name: p.Name}
	// Walk the chain from root ancestor to the profile itself.
	var chain []*Profile
	for cur := p; cur != nil; {
		chain = append([]*Profile{cur}, chain...)
		if cur.Extends == "" {
			break
		}
		cur = c.Profiles[cur.Extends]
	}
	for _, link := range chain {
		if link.Description != "" {
			out.Description = link.Description
		}
		if link.Icon != "" {
			out.Icon = link.Icon
		}
		if link.DND != nil {
			v := *link.DND
			out.DND = &v
		}
		if link.Spotify != "" {
			out.Spotify = link.Spotify
		}
		if link.Slack != nil {
			s := *link.Slack
			out.Slack = &s
		}
		if link.Layout != nil {
			out.Layout = append([]Window(nil), link.Layout...)
		}
		// A child's quit list removes inherited launches and vice versa.
		out.Launch = removeApps(out.Launch, link.Quit)
		out.Quit = removeApps(out.Quit, link.Launch)
		out.Launch = mergeList(out.Launch, link.Launch, true)
		out.Quit = mergeList(out.Quit, link.Quit, true)
		out.URLs = mergeList(out.URLs, link.URLs, true)
		out.Run = mergeList(out.Run, link.Run, false)
		out.OnExit = mergeList(out.OnExit, link.OnExit, false)
		if ov := link.OS[goos]; ov != nil {
			// OS overrides replace the merged list entirely.
			replace := func(dst *[]string, src []string) {
				if src != nil {
					*dst = append([]string{}, src...)
				}
			}
			replace(&out.Launch, ov.Launch)
			replace(&out.Quit, ov.Quit)
			replace(&out.URLs, ov.URLs)
			replace(&out.Run, ov.Run)
			replace(&out.OnExit, ov.OnExit)
			if ov.Layout != nil {
				out.Layout = append([]Window(nil), ov.Layout...)
			}
		}
	}
	// An app cannot be both launched and quit: launching wins.
	launching := map[string]bool{}
	for _, a := range out.Launch {
		launching[strings.ToLower(a)] = true
	}
	quit := out.Quit[:0:0]
	for _, a := range out.Quit {
		if !launching[strings.ToLower(a)] {
			quit = append(quit, a)
		}
	}
	out.Quit = quit
	return out, nil
}

func appendUnique(dst []string, items ...string) []string {
	seen := map[string]bool{}
	for _, d := range dst {
		seen[strings.ToLower(d)] = true
	}
	for _, it := range items {
		k := strings.ToLower(it)
		if it == "" || seen[k] {
			continue
		}
		seen[k] = true
		dst = append(dst, it)
	}
	return dst
}

// mergeList appends items to dst. An explicitly empty list (`urls = []`)
// clears everything inherited.
func mergeList(dst, items []string, unique bool) []string {
	if items != nil && len(items) == 0 {
		return nil
	}
	if unique {
		return appendUnique(dst, items...)
	}
	return append(dst, items...)
}

func removeApps(list, remove []string) []string {
	if len(remove) == 0 {
		return list
	}
	drop := map[string]bool{}
	for _, r := range remove {
		drop[strings.ToLower(r)] = true
	}
	out := list[:0:0]
	for _, l := range list {
		if !drop[strings.ToLower(l)] {
			out = append(out, l)
		}
	}
	return out
}
