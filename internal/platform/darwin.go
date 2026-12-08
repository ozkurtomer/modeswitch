//go:build darwin

package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type darwin struct {
	opts Options
	run  runner
}

// New returns the backend for the current OS.
func New(opts Options) Platform { return &darwin{opts: opts.withDefaults(), run: execRun} }

func (d *darwin) Name() string { return "macOS" }

func (d *darwin) RunningApps(ctx context.Context) ([]string, error) {
	out, err := d.run(ctx, "osascript", "-e",
		`tell application "System Events" to get name of every application process whose background only is false`)
	if err != nil {
		return nil, err
	}
	return parseAppleList(out), nil
}

func (d *darwin) LaunchApp(ctx context.Context, app string) error {
	// Paths and bundle files are opened directly, names via `open -a`.
	if strings.Contains(app, "/") {
		_, err := d.run(ctx, "open", expand(app))
		return err
	}
	_, err := d.run(ctx, "open", "-a", app)
	return err
}

func (d *darwin) QuitApp(ctx context.Context, app string, grace time.Duration, force bool) error {
	_, err := d.run(ctx, "osascript", "-e", fmt.Sprintf(`tell application %q to quit`, app))
	if err != nil {
		return err
	}
	gone := waitGone(ctx, grace, func() bool {
		out, err := d.run(ctx, "osascript", "-e", fmt.Sprintf(`application %q is running`, app))
		return err == nil && strings.TrimSpace(out) == "true"
	})
	if gone {
		return nil
	}
	if force {
		_, err := d.run(ctx, "pkill", "-x", app)
		return err
	}
	return fmt.Errorf("%s did not quit within %s (it may be asking to save work)", app, grace)
}

func (d *darwin) OpenURL(ctx context.Context, url, browser string) error {
	if browser != "" {
		_, err := d.run(ctx, "open", "-a", browser, url)
		return err
	}
	_, err := d.run(ctx, "open", url)
	return err
}

func (d *darwin) assertionsPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "DoNotDisturb", "DB", "Assertions.json")
}

func (d *darwin) DND(ctx context.Context) (bool, error) {
	data, err := os.ReadFile(d.assertionsPath())
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return false, fmt.Errorf("%w: grant Full Disk Access to your terminal to read Focus state", ErrUnsupported)
		}
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return macDNDFromAssertions(data)
}

// SetDND uses the Shortcuts app because macOS offers no public API for Focus.
// Users create two one-step shortcuts ("Set Focus: Do Not Disturb On/Off").
func (d *darwin) SetDND(ctx context.Context, on bool) error {
	name := d.opts.MacDNDOffShortcut
	if on {
		name = d.opts.MacDNDOnShortcut
	}
	if !have("shortcuts") {
		return fmt.Errorf("%w: `shortcuts` CLI requires macOS 12+", ErrUnsupported)
	}
	if _, err := d.run(ctx, "shortcuts", "run", name); err != nil {
		return fmt.Errorf("shortcut %q failed (create it in Shortcuts.app, see `modeswitch doctor`): %w", name, err)
	}
	return nil
}

func (d *darwin) Shell(ctx context.Context, command string, env []string) (string, error) {
	return shellExec(ctx, env, userShell(d.opts.Shell), "-c", command)
}

// PlaceWindow uses System Events (needs Accessibility permission for the
// terminal running modeswitch).
func (d *darwin) PlaceWindow(ctx context.Context, app string, r Rect) error {
	out, err := d.run(ctx, "osascript", "-e", `tell application "Finder" to get bounds of window of desktop`)
	if err != nil {
		return err
	}
	b, err := parseInts(out, 4)
	if err != nil {
		return err
	}
	const menuBar = 25
	x, y, w, h := r.Pixels(b[0], b[1]+menuBar, b[2]-b[0], b[3]-b[1]-menuBar)
	script := fmt.Sprintf(`tell application "System Events"
	if not (exists process %q) then return "nowindow"
	tell process %q
		if (count of windows) is 0 then return "nowindow"
		set position of window 1 to {%d, %d}
		set size of window 1 to {%d, %d}
	end tell
end tell
return "ok"`, app, app, x, y, w, h)
	res, err := d.run(ctx, "osascript", "-e", script)
	if err != nil {
		if strings.Contains(err.Error(), "-1719") || strings.Contains(err.Error(), "-25211") {
			return fmt.Errorf("allow your terminal under System Settings → Privacy & Security → Accessibility: %w", err)
		}
		return err
	}
	if strings.TrimSpace(res) == "nowindow" {
		return ErrNoWindow
	}
	return nil
}

func (d *darwin) Notify(ctx context.Context, title, body string) error {
	_, err := d.run(ctx, "osascript", "-e", fmt.Sprintf("display notification %q with title %q", body, title))
	return err
}

func (d *darwin) Doctor(ctx context.Context) []Check {
	checks := []Check{
		check("launch / open URLs", "open", "via `open`"),
		check("list & quit apps", "osascript", "via AppleScript (System Events)"),
	}
	c := check("Do Not Disturb (set)", "shortcuts", "")
	if c.OK {
		out, _ := d.run(ctx, "shortcuts", "list")
		missing := []string{}
		for _, n := range []string{d.opts.MacDNDOnShortcut, d.opts.MacDNDOffShortcut} {
			if !strings.Contains("\n"+out+"\n", "\n"+n+"\n") {
				missing = append(missing, n)
			}
		}
		if len(missing) == 0 {
			c.Info = "via Shortcuts"
		} else {
			c.OK = false
			c.Info = "create shortcuts named: " + strings.Join(missing, ", ")
		}
	}
	checks = append(checks, c)
	if _, err := d.DND(ctx); err != nil {
		checks = append(checks, Check{Name: "Do Not Disturb (read)", OK: false, Info: err.Error()})
	} else {
		checks = append(checks, Check{Name: "Do Not Disturb (read)", OK: true, Info: "via Focus assertions"})
	}
	return checks
}
