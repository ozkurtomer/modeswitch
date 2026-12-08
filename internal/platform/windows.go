//go:build windows

package platform

import (
	"context"
	"fmt"
	"strings"
	"time"
)

type windows struct {
	opts Options
	run  runner
}

// New returns the backend for the current OS.
func New(opts Options) Platform { return &windows{opts: opts.withDefaults(), run: execRun} }

func (w *windows) Name() string { return "Windows" }

// RunningApps prefers processes that own a visible window (what users think
// of as "apps") and falls back to the full tasklist.
func (w *windows) RunningApps(ctx context.Context) ([]string, error) {
	out, err := w.run(ctx, "powershell", "-NoProfile", "-Command",
		`Get-Process | Where-Object { $_.MainWindowTitle } | Select-Object -ExpandProperty ProcessName`)
	if err == nil {
		var apps []string
		for _, l := range strings.Split(out, "\n") {
			if l = strings.TrimSpace(l); l != "" {
				apps = append(apps, l)
			}
		}
		return dedupeSorted(apps), nil
	}
	return w.allProcesses(ctx)
}

func (w *windows) allProcesses(ctx context.Context) ([]string, error) {
	out, err := w.run(ctx, "tasklist", "/FO", "CSV", "/NH")
	if err != nil {
		return nil, err
	}
	return parseTasklistCSV(out), nil
}

func (w *windows) LaunchApp(ctx context.Context, app string) error {
	// `start` resolves App Paths (e.g. "chrome", "code") and full paths.
	_, err := w.run(ctx, "cmd", "/C", "start", "", expand(app))
	return err
}

func image(app string) string {
	if strings.HasSuffix(strings.ToLower(app), ".exe") {
		return app
	}
	return app + ".exe"
}

func (w *windows) QuitApp(ctx context.Context, app string, grace time.Duration, force bool) error {
	// Without /F taskkill sends WM_CLOSE, which lets apps close gracefully.
	_, _ = w.run(ctx, "taskkill", "/IM", image(app))
	gone := waitGone(ctx, grace, func() bool {
		procs, err := w.allProcesses(ctx)
		return err == nil && ContainsApp(procs, app)
	})
	if gone {
		return nil
	}
	if force {
		_, err := w.run(ctx, "taskkill", "/F", "/IM", image(app))
		return err
	}
	return fmt.Errorf("%s did not quit within %s", app, grace)
}

func (w *windows) OpenURL(ctx context.Context, url, browser string) error {
	if browser != "" {
		_, err := w.run(ctx, "cmd", "/C", "start", "", browser, url)
		return err
	}
	_, err := w.run(ctx, "rundll32", "url.dll,FileProtocolHandler", url)
	return err
}

// Windows exposes no supported API for Focus Assist / DND.
func (w *windows) DND(ctx context.Context) (bool, error) { return false, ErrUnsupported }

func (w *windows) SetDND(ctx context.Context, on bool) error {
	return fmt.Errorf("%w: Windows has no public Focus Assist API; use a run hook", ErrUnsupported)
}

func (w *windows) Shell(ctx context.Context, command string, env []string) (string, error) {
	switch strings.ToLower(w.opts.Shell) {
	case "powershell", "pwsh":
		return shellExec(ctx, env, w.opts.Shell, "-NoProfile", "-Command", command)
	case "":
		return shellExec(ctx, env, "cmd", "/C", command)
	default:
		return shellExec(ctx, env, w.opts.Shell, "-c", command)
	}
}

// PlaceWindow moves the main window of the app's process with user32.
func (w *windows) PlaceWindow(ctx context.Context, app string, r Rect) error {
	name := strings.TrimSuffix(strings.TrimSuffix(app, ".exe"), ".EXE")
	script := fmt.Sprintf(`Add-Type -AssemblyName System.Windows.Forms
Add-Type @"
using System; using System.Runtime.InteropServices;
public class MSWin { [DllImport("user32.dll")] public static extern bool MoveWindow(IntPtr h, int x, int y, int w, int hh, bool r);
[DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr h, int c); }
"@
$a = [System.Windows.Forms.Screen]::PrimaryScreen.WorkingArea
$p = Get-Process -Name '%s' -ErrorAction SilentlyContinue | Where-Object { $_.MainWindowHandle -ne 0 } | Select-Object -First 1
if (-not $p) { 'nowindow'; exit }
[void][MSWin]::ShowWindow($p.MainWindowHandle, 9)
$x = $a.X + [int](%f * $a.Width); $y = $a.Y + [int](%f * $a.Height)
[void][MSWin]::MoveWindow($p.MainWindowHandle, $x, $y, [int](%f * $a.Width), [int](%f * $a.Height), $true)
'ok'`, strings.ReplaceAll(name, "'", "''"), r.X, r.Y, r.W, r.H)
	out, err := w.run(ctx, "powershell", "-NoProfile", "-Command", script)
	if err != nil {
		return err
	}
	if strings.TrimSpace(out) == "nowindow" {
		return ErrNoWindow
	}
	return nil
}

// Notify uses a balloon tip from Windows Forms (no extra modules needed).
func (w *windows) Notify(ctx context.Context, title, body string) error {
	esc := func(s string) string { return strings.ReplaceAll(s, "'", "''") }
	script := `Add-Type -AssemblyName System.Windows.Forms;` +
		`$n = New-Object System.Windows.Forms.NotifyIcon;` +
		`$n.Icon = [System.Drawing.SystemIcons]::Information; $n.Visible = $true;` +
		`$n.ShowBalloonTip(4000, '` + esc(title) + `', '` + esc(body) + `', 'None');` +
		`Start-Sleep -Seconds 4; $n.Dispose()`
	_, err := w.run(ctx, "powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", script)
	return err
}

func (w *windows) Doctor(ctx context.Context) []Check {
	return []Check{
		check("list apps", "powershell", "via Get-Process"),
		check("quit apps", "taskkill", "via taskkill"),
		{Name: "launch / open URLs", OK: true, Info: "via start / url.dll"},
		{Name: "Do Not Disturb", OK: false, Info: "no public API; use a run hook"},
	}
}
