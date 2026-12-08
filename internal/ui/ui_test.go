package ui

import (
	"bytes"
	"strings"
	"testing"
)

func TestStepPlain(t *testing.T) {
	var buf bytes.Buffer
	p := &Printer{Out: &buf, Err: &buf}
	p.Step(OK, "launch", "Slack", "")
	p.Step(Skip, "quit", "Steam", "not running")
	p.Step(Fail, "run", "make", "exit status 2")
	got := buf.String()
	for _, want := range []string{"✔ launch   Slack", "• quit     Steam  not running", "✖ run      make  exit status 2"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "\033[") {
		t.Error("colour codes written while colour is off")
	}
}

func TestColor(t *testing.T) {
	p := &Printer{Color: true}
	if p.Green("x") != "\033[32mx\033[0m" {
		t.Fatalf("got %q", p.Green("x"))
	}
	if p.Green("") != "" {
		t.Fatal("empty strings must stay empty")
	}
}
