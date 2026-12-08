// Package platform hides every OS-specific operation (processes, browser,
// Do Not Disturb, shell) behind a single interface. Adding a new OS means
// adding one file that implements Platform.
package platform

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ErrUnsupported is returned when the current OS / desktop environment
// cannot perform an action (e.g. DND on Windows).
var ErrUnsupported = errors.New("not supported on this platform")

// Platform is the contract every OS backend implements.
type Platform interface {
	// Name is a human readable backend name, e.g. "macOS".
	Name() string
	// RunningApps lists user-facing running applications / processes.
	RunningApps(ctx context.Context) ([]string, error)
	// LaunchApp starts an application without blocking.
	LaunchApp(ctx context.Context, app string) error
	// QuitApp asks an application to quit gracefully, waiting up to grace.
	// If force is true and the app is still alive, it is killed.
	QuitApp(ctx context.Context, app string, grace time.Duration, force bool) error
	// OpenURL opens a URL in the given browser (empty = system default).
	OpenURL(ctx context.Context, url, browser string) error
	// DND reports whether Do Not Disturb is currently on.
	DND(ctx context.Context) (bool, error)
	// SetDND turns Do Not Disturb on or off.
	SetDND(ctx context.Context, on bool) error
	// Shell runs a shell command with extra environment variables
	// ("KEY=value") and returns its combined output.
	Shell(ctx context.Context, command string, env []string) (string, error)
	// Notify shows a desktop notification (best effort).
	Notify(ctx context.Context, title, body string) error
	// PlaceWindow moves and resizes app's front window. r is in fractions
	// of the main screen's usable area. Returns ErrNoWindow while the app
	// has no window yet.
	PlaceWindow(ctx context.Context, app string, r Rect) error
	// Doctor reports which capabilities are available.
	Doctor(ctx context.Context) []Check
}

// ErrNoWindow means the app has no window (yet).
var ErrNoWindow = errors.New("no window found")

// Rect is a window placement in fractions of the screen (0.0–1.0).
type Rect struct{ X, Y, W, H float64 }

// Pixels converts r to pixel coordinates inside a screen area.
func (r Rect) Pixels(areaX, areaY, areaW, areaH int) (x, y, w, h int) {
	x = areaX + int(r.X*float64(areaW)+0.5)
	y = areaY + int(r.Y*float64(areaH)+0.5)
	w = int(r.W*float64(areaW) + 0.5)
	h = int(r.H*float64(areaH) + 0.5)
	return
}

// Check is a single line in `modeswitch doctor`.
type Check struct {
	Name string
	OK   bool
	Info string
}

// Options configure a backend.
type Options struct {
	// Shell overrides the shell used for hooks.
	Shell string
	// macOS Shortcuts names used to toggle Focus.
	MacDNDOnShortcut  string
	MacDNDOffShortcut string
}

// withDefaults fills in option values that were left empty.
func (o Options) withDefaults() Options {
	if o.MacDNDOnShortcut == "" {
		o.MacDNDOnShortcut = "modeswitch-dnd-on"
	}
	if o.MacDNDOffShortcut == "" {
		o.MacDNDOffShortcut = "modeswitch-dnd-off"
	}
	return o
}

// SameApp compares two application names loosely: case-insensitive and
// ignoring ".exe" / ".app" suffixes. Linux truncates process names to 15
// characters, so prefixes of that length also match.
func SameApp(a, b string) bool {
	na, nb := NormalizeApp(a), NormalizeApp(b)
	if na == nb {
		return true
	}
	if len(na) == 15 && strings.HasPrefix(nb, na) || len(nb) == 15 && strings.HasPrefix(na, nb) {
		return true
	}
	return false
}

// NormalizeApp lower-cases an app name and strips common suffixes / paths.
func NormalizeApp(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndexAny(s, `/\`); i >= 0 && !strings.HasSuffix(s, "/") {
		s = s[i+1:]
	}
	s = strings.ToLower(s)
	s = strings.TrimSuffix(s, ".exe")
	s = strings.TrimSuffix(s, ".app")
	return s
}

// Matcher is optionally implemented by backends whose launch entries are
// commands rather than app names (Linux: "code --new-window" runs as "code").
type Matcher interface {
	Matches(running, app string) bool
}

// IsRunning checks app against a running list using the backend's matcher.
func IsRunning(p Platform, running []string, app string) bool {
	m, ok := p.(Matcher)
	for _, r := range running {
		if SameApp(r, app) || ok && m.Matches(r, app) {
			return true
		}
	}
	return false
}

// ContainsApp reports whether list contains app (using SameApp).
func ContainsApp(list []string, app string) bool {
	for _, l := range list {
		if SameApp(l, app) {
			return true
		}
	}
	return false
}

// runner executes external commands; swapped out in tests.
type runner func(ctx context.Context, name string, args ...string) (string, error)

func execRun(ctx context.Context, name string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	res := strings.TrimSpace(string(out))
	if err != nil && res != "" {
		return res, errors.New(err.Error() + ": " + firstLine(res))
	}
	return res, err
}

// shellExec runs name with args and extra env, like execRun.
func shellExec(ctx context.Context, env []string, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	res := strings.TrimSpace(string(out))
	if err != nil && res != "" {
		return res, errors.New(err.Error() + ": " + firstLine(res))
	}
	return res, err
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func have(bin string) bool {
	_, err := exec.LookPath(bin)
	return err == nil
}

func check(name, bin, okInfo string) Check {
	if have(bin) {
		return Check{Name: name, OK: true, Info: okInfo}
	}
	return Check{Name: name, OK: false, Info: "`" + bin + "` not found in PATH"}
}

// waitGone polls until isRunning returns false or the grace period ends.
func waitGone(ctx context.Context, grace time.Duration, isRunning func() bool) bool {
	deadline := time.Now().Add(grace)
	for {
		if !isRunning() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(250 * time.Millisecond):
		}
	}
}

func userShell(override string) string {
	if override != "" {
		return override
	}
	if s := os.Getenv("SHELL"); s != "" {
		return s
	}
	return "/bin/sh"
}

// expand replaces a leading "~/" with the user's home directory.
func expand(p string) string {
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[2:])
		}
	}
	return p
}
