package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/ozkurtomer/modeswitch/internal/config"
	"github.com/ozkurtomer/modeswitch/internal/state"
)

func (a *app) barCmd() *cobra.Command {
	var format string
	cmd := &cobra.Command{
		Use:   "bar",
		Short: "Print the menu for a menu-bar / status-bar plugin (SwiftBar, xbar, Waybar)",
		Long: `Prints the current mode and a clickable list of modes in the format your
status bar expects:

  xbar / SwiftBar (macOS):  ln -s "$(which modeswitch)" ~/SwiftBar/modeswitch.10s.sh
                            (or a 2-line script calling ` + "`modeswitch bar`" + `)
  Waybar (Linux):           "custom/modeswitch": { "exec": "modeswitch bar --format waybar",
                            "return-type": "json", "interval": 10 }`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := a.loadConfig()
			if err != nil {
				return err
			}
			st, _ := state.Load(a.stPath())
			exe, _ := os.Executable()
			if exe == "" {
				exe = "modeswitch"
			}
			switch format {
			case "xbar", "swiftbar":
				return writeXbar(a, cfg, st, exe, time.Now())
			case "waybar", "json":
				return writeWaybar(a, cfg, st, time.Now())
			default:
				return fmt.Errorf("unknown --format %q (use xbar, swiftbar or waybar)", format)
			}
		},
	}
	cmd.Flags().StringVarP(&format, "format", "f", "xbar", "output format: xbar, swiftbar, waybar")
	return cmd
}

func currentInfo(cfg *config.Config, st *state.State, now time.Time) (icon, mode, left string) {
	if st == nil || st.Current == nil {
		return "", "", ""
	}
	mode = st.Current.Mode
	if p, ok := cfg.Lookup(mode); ok {
		icon = p.Icon
	}
	if u := st.Current.Until; u != nil && u.After(now) {
		left = shortDuration(u.Sub(now))
	}
	return icon, mode, left
}

func shortDuration(d time.Duration) string {
	d = d.Round(time.Minute)
	if d < time.Minute {
		return "<1m"
	}
	h, m := int(d.Hours()), int(d.Minutes())%60
	if h > 0 {
		return fmt.Sprintf("%dh%02dm", h, m)
	}
	return fmt.Sprintf("%dm", m)
}

func writeXbar(a *app, cfg *config.Config, st *state.State, exe string, now time.Time) error {
	w := a.out.Out
	icon, mode, left := currentInfo(cfg, st, now)
	title := "◐"
	if mode != "" {
		title = strings.TrimSpace(icon + " " + mode)
		if left != "" {
			title += " · " + left
		}
	}
	fmt.Fprintln(w, title)
	fmt.Fprintln(w, "---")
	for _, n := range cfg.Names() {
		p := cfg.Profiles[n]
		label := strings.TrimSpace(p.Icon + " " + n)
		if strings.EqualFold(n, mode) {
			label += " ✓"
		}
		fmt.Fprintf(w, "%s | shell=%q param1=%s terminal=false refresh=true\n", label, exe, n)
		if p.Description != "" {
			fmt.Fprintf(w, "--%s | disabled=true\n", strings.ReplaceAll(p.Description, "|", "/"))
		}
	}
	fmt.Fprintln(w, "---")
	if mode != "" {
		fmt.Fprintf(w, "↩ Back | shell=%q param1=back terminal=false refresh=true\n", exe)
	}
	fmt.Fprintf(w, "Edit profiles… | shell=%q param1=edit terminal=true\n", exe)
	return nil
}

func writeWaybar(a *app, cfg *config.Config, st *state.State, now time.Time) error {
	icon, mode, left := currentInfo(cfg, st, now)
	out := map[string]string{"text": "", "tooltip": "No active mode", "class": "idle", "alt": "idle"}
	if mode != "" {
		text := strings.TrimSpace(icon + " " + mode)
		if left != "" {
			text += " " + left
		}
		tip := "Mode: " + mode
		if p, ok := cfg.Lookup(mode); ok && p.Description != "" {
			tip += "\n" + p.Description
		}
		if left != "" {
			tip += "\nEnds in " + left
		}
		out = map[string]string{"text": text, "tooltip": tip, "class": mode, "alt": mode}
	}
	return json.NewEncoder(a.out.Out).Encode(out)
}
