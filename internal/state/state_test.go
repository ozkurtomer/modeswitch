package state

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPushPopRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "state.json")
	s, err := Load(path)
	if err != nil || s.Current != nil {
		t.Fatalf("empty load: %v %+v", err, s)
	}
	s.Push(Snapshot{Mode: "work", ActivatedAt: time.Now(), Launched: []string{"Slack"}})
	s.Push(Snapshot{Mode: "chill", Quit: []string{"Slack"}})
	if s.Previous() != "work" {
		t.Fatalf("previous = %q", s.Previous())
	}
	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}
	s2, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if s2.Current.Mode != "chill" || len(s2.History) != 1 {
		t.Fatalf("reloaded: %+v", s2)
	}
	removed, ok := s2.Pop()
	if !ok || removed.Mode != "chill" || s2.Current.Mode != "work" {
		t.Fatalf("pop: %+v %+v", removed, s2.Current)
	}
	s2.Pop()
	if s2.Current != nil {
		t.Fatal("expected empty")
	}
	if _, ok := s2.Pop(); ok {
		t.Fatal("pop on empty should fail")
	}
}

func TestHistoryCap(t *testing.T) {
	s := &State{}
	for i := 0; i < MaxHistory+10; i++ {
		s.Push(Snapshot{Mode: "m"})
	}
	if len(s.History) != MaxHistory {
		t.Fatalf("history = %d", len(s.History))
	}
}

func TestCorruptFileIsIgnored(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	os.WriteFile(path, []byte("{not json"), 0o644)
	s, err := Load(path)
	if err != nil || s.Current != nil {
		t.Fatalf("corrupt: %v %+v", err, s)
	}
}

func TestLock(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	unlock, err := Lock(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Lock(statePath); !errors.Is(err, ErrLocked) {
		t.Fatalf("second lock should fail, got %v", err)
	}
	unlock()
	unlock2, err := Lock(statePath)
	if err != nil {
		t.Fatalf("relock after unlock: %v", err)
	}
	unlock2()

	// A stale lock is taken over.
	lockPath := filepath.Join(filepath.Dir(statePath), "modeswitch.lock")
	os.WriteFile(lockPath, []byte("1"), 0o644)
	old := time.Now().Add(-time.Hour)
	os.Chtimes(lockPath, old, old)
	unlock3, err := Lock(statePath)
	if err != nil {
		t.Fatalf("stale lock not taken over: %v", err)
	}
	unlock3()
}
