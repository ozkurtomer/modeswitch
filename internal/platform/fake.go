package platform

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// Fake is an in-memory Platform used in tests. It records every call.
type Fake struct {
	mu       sync.Mutex
	Running  []string
	DNDOn    bool
	DNDErr   error
	FailOn   map[string]error // key: "launch:App", "quit:App", "url:..", "shell:.."
	Calls    []string
	Outputs  map[string]string
	URLsSeen []string
	// LastEnv is the env passed to the most recent Shell call.
	LastEnv []string
	// Notifications records Notify calls as "title: body".
	Notifications []string
}

// NewFake returns a fake with the given running apps.
func NewFake(running ...string) *Fake {
	return &Fake{Running: running, FailOn: map[string]error{}, Outputs: map[string]string{}}
}

func (f *Fake) record(s string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Calls = append(f.Calls, s)
	return f.FailOn[s]
}

func (f *Fake) Name() string { return "fake" }

func (f *Fake) RunningApps(ctx context.Context) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.Running...), nil
}

func (f *Fake) LaunchApp(ctx context.Context, app string) error {
	if err := f.record("launch:" + app); err != nil {
		return err
	}
	f.mu.Lock()
	f.Running = append(f.Running, app)
	f.mu.Unlock()
	return nil
}

func (f *Fake) QuitApp(ctx context.Context, app string, grace time.Duration, force bool) error {
	if err := f.record("quit:" + app); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	kept := f.Running[:0]
	for _, r := range f.Running {
		if !SameApp(r, app) {
			kept = append(kept, r)
		}
	}
	f.Running = kept
	return nil
}

func (f *Fake) OpenURL(ctx context.Context, url, browser string) error {
	return f.record("url:" + url)
}

func (f *Fake) DND(ctx context.Context) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.DNDOn, f.DNDErr
}

func (f *Fake) SetDND(ctx context.Context, on bool) error {
	if err := f.record(fmt.Sprintf("dnd:%v", on)); err != nil {
		return err
	}
	f.mu.Lock()
	f.DNDOn = on
	f.mu.Unlock()
	return nil
}

func (f *Fake) Shell(ctx context.Context, command string, env []string) (string, error) {
	err := f.record("shell:" + command)
	f.mu.Lock()
	f.LastEnv = append([]string(nil), env...)
	f.mu.Unlock()
	return f.Outputs[command], err
}

func (f *Fake) PlaceWindow(ctx context.Context, app string, r Rect) error {
	return f.record(fmt.Sprintf("place:%s:%.2f,%.2f,%.2f,%.2f", app, r.X, r.Y, r.W, r.H))
}

func (f *Fake) Notify(ctx context.Context, title, body string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Notifications = append(f.Notifications, title+": "+body)
	return nil
}

func (f *Fake) Doctor(ctx context.Context) []Check {
	return []Check{{Name: "fake", OK: true}}
}
