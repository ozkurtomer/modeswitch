//go:build !darwin && !linux && !windows

package platform

import (
	"context"
	"os/exec"
	"time"
)

// generic is a best-effort backend for other Unix systems (BSDs etc.).
type generic struct {
	opts Options
	run  runner
}

// New returns the backend for the current OS.
func New(opts Options) Platform { return &generic{opts: opts.withDefaults(), run: execRun} }

func (g *generic) Name() string { return "generic Unix" }

func (g *generic) RunningApps(ctx context.Context) ([]string, error) { return nil, ErrUnsupported }

func (g *generic) LaunchApp(ctx context.Context, app string) error {
	return exec.Command(userShell(g.opts.Shell), "-c", app+" >/dev/null 2>&1 &").Run()
}

func (g *generic) QuitApp(ctx context.Context, app string, grace time.Duration, force bool) error {
	_, err := g.run(ctx, "pkill", "-x", app)
	return err
}

func (g *generic) OpenURL(ctx context.Context, url, browser string) error {
	if browser == "" {
		browser = "xdg-open"
	}
	return exec.Command(browser, url).Start()
}

func (g *generic) DND(ctx context.Context) (bool, error)     { return false, ErrUnsupported }
func (g *generic) SetDND(ctx context.Context, on bool) error { return ErrUnsupported }
func (g *generic) Doctor(ctx context.Context) []Check        { return nil }
func (g *generic) Shell(ctx context.Context, c string, env []string) (string, error) {
	return shellExec(ctx, env, userShell(g.opts.Shell), "-c", c)
}

func (g *generic) PlaceWindow(ctx context.Context, app string, r Rect) error {
	return ErrUnsupported
}

func (g *generic) Notify(ctx context.Context, title, body string) error { return ErrUnsupported }
