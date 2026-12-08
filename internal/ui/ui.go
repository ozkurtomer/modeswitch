// Package ui renders colourful, readable terminal output with zero
// dependencies. Colour is disabled automatically for pipes, NO_COLOR and
// TERM=dumb.
package ui

import (
	"fmt"
	"io"
	"os"
	"strings"
)

// ANSI codes.
const (
	reset   = "\033[0m"
	bold    = "\033[1m"
	dim     = "\033[2m"
	red     = "\033[31m"
	green   = "\033[32m"
	yellow  = "\033[33m"
	blue    = "\033[34m"
	magenta = "\033[35m"
	cyan    = "\033[36m"
)

// Printer writes styled output.
type Printer struct {
	Out   io.Writer
	Err   io.Writer
	Color bool
}

// New returns a printer for stdout/stderr with colour auto-detection.
func New(noColor bool) *Printer {
	return &Printer{Out: os.Stdout, Err: os.Stderr, Color: !noColor && colorSupported(os.Stdout)}
}

func colorSupported(f *os.File) bool {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	if os.Getenv("FORCE_COLOR") != "" {
		return true
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0 && enableVT(f)
}

func (p *Printer) paint(code, s string) string {
	if !p.Color || s == "" {
		return s
	}
	return code + s + reset
}

// Bold / Dim / colour helpers.
func (p *Printer) Bold(s string) string    { return p.paint(bold, s) }
func (p *Printer) Dim(s string) string     { return p.paint(dim, s) }
func (p *Printer) Green(s string) string   { return p.paint(green, s) }
func (p *Printer) Red(s string) string     { return p.paint(red, s) }
func (p *Printer) Yellow(s string) string  { return p.paint(yellow, s) }
func (p *Printer) Cyan(s string) string    { return p.paint(cyan, s) }
func (p *Printer) Magenta(s string) string { return p.paint(magenta, s) }
func (p *Printer) Blue(s string) string    { return p.paint(blue, s) }

// Println writes a line to stdout.
func (p *Printer) Println(a ...any) { fmt.Fprintln(p.Out, a...) }

// Printf writes formatted text to stdout.
func (p *Printer) Printf(format string, a ...any) { fmt.Fprintf(p.Out, format, a...) }

// Header prints a bold title line, e.g. "→ Switching to 💼 work".
func (p *Printer) Header(format string, a ...any) {
	fmt.Fprintln(p.Out, p.Bold(p.Cyan("▸ "))+p.Bold(fmt.Sprintf(format, a...)))
}

// Status symbols for step lines.
const (
	OK      = "ok"
	Fail    = "fail"
	Skip    = "skip"
	Warn    = "warn"
	Planned = "plan"
)

// Step prints an aligned line: "  ✔ launch   Slack   already running".
func (p *Printer) Step(status, verb, target, note string) {
	var sym string
	switch status {
	case OK:
		sym = p.Green("✔")
	case Fail:
		sym = p.Red("✖")
	case Skip:
		sym = p.Dim("•")
	case Warn:
		sym = p.Yellow("!")
	default:
		sym = p.Blue("○")
	}
	line := fmt.Sprintf("  %s %s %s", sym, p.Dim(pad(verb, 8)), target)
	if note != "" {
		n := note
		switch status {
		case Fail:
			n = p.Red(note)
		case Warn:
			n = p.Yellow(note)
		default:
			n = p.Dim(note)
		}
		line += "  " + n
	}
	fmt.Fprintln(p.Out, line)
}

// Success prints a green summary line.
func (p *Printer) Success(format string, a ...any) {
	fmt.Fprintln(p.Out, p.Green("✨ ")+p.Bold(fmt.Sprintf(format, a...)))
}

// Warnf prints a yellow warning to stderr.
func (p *Printer) Warnf(format string, a ...any) {
	fmt.Fprintln(p.Err, p.Yellow("warning: ")+fmt.Sprintf(format, a...))
}

// Errorf prints a red error to stderr.
func (p *Printer) Errorf(format string, a ...any) {
	fmt.Fprintln(p.Err, p.Red(p.Bold("error: "))+fmt.Sprintf(format, a...))
}

// KV prints an aligned key/value row.
func (p *Printer) KV(key, value string) {
	fmt.Fprintf(p.Out, "  %s %s\n", p.Dim(pad(key, 12)), value)
}

func pad(s string, n int) string {
	if l := len([]rune(s)); l < n {
		return s + strings.Repeat(" ", n-l)
	}
	return s
}
