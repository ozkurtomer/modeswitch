package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/ozkurtomer/modeswitch/internal/config"
	"github.com/ozkurtomer/modeswitch/internal/state"
)

// errPickCancelled is returned when the user leaves the picker.
var errPickCancelled = errors.New("cancelled")

type pickItem struct {
	name, icon, desc string
	active           bool
}

func (a *app) pickCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "pick",
		Short: "Choose a mode interactively (arrow keys / j k, Enter)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runPick(cmd)
		},
	}
	a.switchFlags(cmd)
	return cmd
}

func (a *app) pickItems(cfg *config.Config) ([]pickItem, int) {
	st, _ := state.Load(a.stPath())
	var items []pickItem
	sel := 0
	for i, n := range cfg.Names() {
		p := cfg.Profiles[n]
		active := st != nil && st.Current != nil && strings.EqualFold(st.Current.Mode, n)
		if active {
			sel = i
		}
		items = append(items, pickItem{name: n, icon: p.Icon, desc: p.Description, active: active})
	}
	return items, sel
}

func (a *app) runPick(cmd *cobra.Command) error {
	cfg, err := a.loadConfig()
	if err != nil {
		return err
	}
	items, sel := a.pickItems(cfg)
	var idx int
	fd := int(os.Stdin.Fd())
	if term.IsTerminal(fd) {
		old, err := term.MakeRaw(fd)
		if err != nil {
			return err
		}
		fmt.Fprint(a.out.Out, "\033[?25l") // hide cursor
		idx, err = a.pickLoop(os.Stdin, a.out.Out, items, sel)
		fmt.Fprint(a.out.Out, "\033[?25h")
		_ = term.Restore(fd, old)
		if err != nil {
			if errors.Is(err, errPickCancelled) {
				return nil
			}
			return err
		}
	} else {
		idx, err = a.pickNumbered(os.Stdin, items)
		if err != nil {
			return err
		}
	}
	return a.runSwitch(cmd.Context(), items[idx].name)
}

// pickLoop renders the menu and handles keys until Enter or cancel.
func (a *app) pickLoop(in io.Reader, out io.Writer, items []pickItem, sel int) (int, error) {
	render := func(first bool) {
		if !first {
			fmt.Fprintf(out, "\033[%dA", len(items)+2)
		}
		fmt.Fprintf(out, "\r\033[K%s %s\r\n", a.out.Cyan("?"), a.out.Bold("Switch to which mode?")+a.out.Dim("  ↑/↓ move · enter select · q quit"))
		for i, it := range items {
			cursor, name := "  ", fmt.Sprintf("%-10s", it.name)
			if i == sel {
				cursor, name = a.out.Cyan("❯ "), a.out.Bold(a.out.Cyan(name))
			}
			icon := it.icon
			if icon == "" {
				icon = "·"
			}
			mark := ""
			if it.active {
				mark = a.out.Green(" ● active")
			}
			fmt.Fprintf(out, "\r\033[K%s%s %s %s%s\r\n", cursor, icon, name, a.out.Dim(it.desc), mark)
		}
		fmt.Fprint(out, "\r\033[K")
	}
	render(true)
	buf := make([]byte, 64)
	for {
		n, err := in.Read(buf)
		if err != nil {
			return 0, errPickCancelled
		}
		for _, k := range splitKeys(buf[:n]) {
			switch {
			case k == "\r" || k == "\n":
				fmt.Fprint(out, "\r\n")
				return sel, nil
			case k == "q" || k == "\x1b" || k == "\x03":
				fmt.Fprint(out, "\r\n")
				return 0, errPickCancelled
			case k == "\x1b[A" || k == "k":
				sel = (sel - 1 + len(items)) % len(items)
			case k == "\x1b[B" || k == "j" || k == "\t":
				sel = (sel + 1) % len(items)
			case len(k) == 1 && k[0] >= '1' && k[0] <= '9':
				if i := int(k[0] - '1'); i < len(items) {
					sel = i
					render(false)
					fmt.Fprint(out, "\r\n")
					return sel, nil
				}
			}
		}
		render(false)
	}
}

// splitKeys splits a read from a raw terminal into single key presses;
// arrow keys arrive as 3-byte escape sequences (ESC [ A).
func splitKeys(b []byte) []string {
	var keys []string
	for i := 0; i < len(b); {
		if b[i] == 0x1b && i+2 < len(b) && (b[i+1] == '[' || b[i+1] == 'O') {
			keys = append(keys, "\x1b["+string(b[i+2]))
			i += 3
			continue
		}
		keys = append(keys, string(b[i]))
		i++
	}
	return keys
}

// pickNumbered is the fallback for non-interactive stdin.
func (a *app) pickNumbered(in io.Reader, items []pickItem) (int, error) {
	for i, it := range items {
		a.out.Printf("  %d) %s %s  %s\n", i+1, it.icon, a.out.Bold(it.name), a.out.Dim(it.desc))
	}
	a.out.Printf("%s Mode number: ", a.out.Cyan("?"))
	line, _ := bufio.NewReader(in).ReadString('\n')
	n, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || n < 1 || n > len(items) {
		return 0, fmt.Errorf("please enter a number between 1 and %d", len(items))
	}
	return n - 1, nil
}
