//go:build linux

package platform

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type linux struct {
	opts Options
	run  runner
}

// New returns the backend for the current OS.
func New(opts Options) Platform { return &linux{opts: opts.withDefaults(), run: execRun} }

func (l *linux) Name() string {
	if de := os.Getenv("XDG_CURRENT_DESKTOP"); de != "" {
		return "Linux (" + de + ")"
	}
	return "Linux"
}

type proc struct {
	pid  int
	comm string
}

// userProcs lists processes owned by the current user by reading /proc.
func userProcs() ([]proc, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	uid := uint32(os.Getuid())
	self := os.Getpid()
	var out []proc
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid == self {
			continue
		}
		info, err := os.Stat(filepath.Join("/proc", e.Name()))
		if err != nil {
			continue
		}
		if st, ok := info.Sys().(*syscall.Stat_t); !ok || st.Uid != uid {
			continue
		}
		comm, err := os.ReadFile(filepath.Join("/proc", e.Name(), "comm"))
		if err != nil {
			continue
		}
		out = append(out, proc{pid: pid, comm: strings.TrimSpace(string(comm))})
	}
	return out, nil
}

func (l *linux) RunningApps(ctx context.Context) ([]string, error) {
	procs, err := userProcs()
	if err != nil {
		return nil, err
	}
	var apps []string
	for _, p := range procs {
		if p.comm == "" || noiseProcesses[p.comm] || strings.HasPrefix(p.comm, "kworker") {
			continue
		}
		apps = append(apps, p.comm)
	}
	return dedupeSorted(apps), nil
}

// LaunchApp starts the command detached from the terminal. Entries ending in
// ".desktop" are launched through gtk-launch so desktop files work too.
func (l *linux) LaunchApp(ctx context.Context, app string) error {
	var cmd *exec.Cmd
	if strings.HasSuffix(app, ".desktop") && have("gtk-launch") {
		cmd = exec.Command("gtk-launch", strings.TrimSuffix(filepath.Base(app), ".desktop"))
	} else {
		fields := strings.Fields(expand(app))
		if len(fields) == 0 {
			return fmt.Errorf("empty app name")
		}
		if _, err := exec.LookPath(fields[0]); err != nil {
			return fmt.Errorf("%q not found in PATH", fields[0])
		}
		cmd = exec.Command(fields[0], fields[1:]...)
	}
	devnull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer devnull.Close()
	cmd.Stdin, cmd.Stdout, cmd.Stderr = devnull, devnull, devnull
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// procName turns a launch command ("code --new-window") into the process
// name to look for ("code").
func procName(app string) string {
	if f := strings.Fields(app); len(f) > 0 {
		return filepath.Base(f[0])
	}
	return app
}

// Matches implements Matcher.
func (l *linux) Matches(running, app string) bool { return SameApp(running, procName(app)) }

func (l *linux) pidsOf(app string) []int {
	procs, _ := userProcs()
	name := procName(app)
	var pids []int
	for _, p := range procs {
		if SameApp(p.comm, app) || SameApp(p.comm, name) {
			pids = append(pids, p.pid)
		}
	}
	return pids
}

func (l *linux) QuitApp(ctx context.Context, app string, grace time.Duration, force bool) error {
	pids := l.pidsOf(app)
	if len(pids) == 0 {
		return nil
	}
	for _, pid := range pids {
		_ = syscall.Kill(pid, syscall.SIGTERM)
	}
	if waitGone(ctx, grace, func() bool { return len(l.pidsOf(app)) > 0 }) {
		return nil
	}
	if force {
		for _, pid := range l.pidsOf(app) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
		return nil
	}
	return fmt.Errorf("%s did not quit within %s", app, grace)
}

func (l *linux) OpenURL(ctx context.Context, url, browser string) error {
	bin := "xdg-open"
	if browser != "" {
		bin = browser
	}
	cmd := exec.Command(bin, url)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// DND supports GNOME (gsettings) and dunst. Other environments can use run hooks.
func (l *linux) DND(ctx context.Context) (bool, error) {
	if have("gsettings") {
		out, err := l.run(ctx, "gsettings", "get", "org.gnome.desktop.notifications", "show-banners")
		if v, ok := parseGSettingsBool(out); err == nil && ok {
			return !v, nil
		}
	}
	if have("dunstctl") {
		out, err := l.run(ctx, "dunstctl", "is-paused")
		if v, ok := parseGSettingsBool(out); err == nil && ok {
			return v, nil
		}
	}
	return false, ErrUnsupported
}

func (l *linux) SetDND(ctx context.Context, on bool) error {
	if have("gsettings") {
		if _, err := l.run(ctx, "gsettings", "get", "org.gnome.desktop.notifications", "show-banners"); err == nil {
			_, err := l.run(ctx, "gsettings", "set", "org.gnome.desktop.notifications", "show-banners", strconv.FormatBool(!on))
			return err
		}
	}
	if have("dunstctl") {
		_, err := l.run(ctx, "dunstctl", "set-paused", strconv.FormatBool(on))
		return err
	}
	return fmt.Errorf("%w: needs GNOME (gsettings) or dunst; use a run hook instead", ErrUnsupported)
}

func (l *linux) Shell(ctx context.Context, command string, env []string) (string, error) {
	return shellExec(ctx, env, userShell(l.opts.Shell), "-c", command)
}

// PlaceWindow uses wmctrl (X11). The app is matched by its WM_CLASS.
func (l *linux) PlaceWindow(ctx context.Context, app string, r Rect) error {
	if !have("wmctrl") {
		return fmt.Errorf("%w: install wmctrl (X11 only)", ErrUnsupported)
	}
	desk, err := l.run(ctx, "wmctrl", "-d")
	if err != nil {
		return err
	}
	ax, ay, aw, ah, err := parseWmctrlWorkArea(desk)
	if err != nil {
		return err
	}
	x, y, w, h := r.Pixels(ax, ay, aw, ah)
	name := procName(app)
	if _, err := l.run(ctx, "wmctrl", "-x", "-r", name, "-b", "remove,maximized_vert,maximized_horz"); err != nil {
		return ErrNoWindow
	}
	_, err = l.run(ctx, "wmctrl", "-x", "-r", name, "-e", fmt.Sprintf("0,%d,%d,%d,%d", x, y, w, h))
	return err
}

func (l *linux) Notify(ctx context.Context, title, body string) error {
	if !have("notify-send") {
		return ErrUnsupported
	}
	_, err := l.run(ctx, "notify-send", "--app-name=modeswitch", title, body)
	return err
}

func (l *linux) Doctor(ctx context.Context) []Check {
	checks := []Check{
		{Name: "list & quit apps", OK: true, Info: "via /proc + signals"},
		check("open URLs", "xdg-open", "via xdg-open"),
	}
	if _, err := l.DND(ctx); err != nil {
		checks = append(checks, Check{Name: "Do Not Disturb", OK: false, Info: "needs GNOME (gsettings) or dunst"})
	} else {
		checks = append(checks, Check{Name: "Do Not Disturb", OK: true, Info: "via gsettings / dunstctl"})
	}
	return checks
}
