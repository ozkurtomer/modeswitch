package platform

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

// These parsers are OS-agnostic so they can be unit tested on any machine.

// parseAppleList parses AppleScript list output: "Finder, Safari, Slack".
func parseAppleList(out string) []string {
	out = strings.TrimSpace(out)
	if out == "" {
		return nil
	}
	var apps []string
	for _, p := range strings.Split(out, ", ") {
		if p = strings.TrimSpace(p); p != "" {
			apps = append(apps, p)
		}
	}
	return dedupeSorted(apps)
}

// parseTasklistCSV parses `tasklist /FO CSV /NH` output (first column is the
// image name, e.g. "Slack.exe").
func parseTasklistCSV(out string) []string {
	r := csv.NewReader(strings.NewReader(out))
	r.FieldsPerRecord = -1
	var apps []string
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil || len(rec) == 0 {
			continue
		}
		name := strings.TrimSpace(rec[0])
		if name == "" || strings.HasPrefix(name, "INFO:") {
			continue
		}
		apps = append(apps, strings.TrimSuffix(name, ".exe"))
	}
	return dedupeSorted(apps)
}

// parseGSettingsBool parses "true" / "false" printed by gsettings.
func parseGSettingsBool(out string) (bool, bool) {
	switch strings.TrimSpace(out) {
	case "true":
		return true, true
	case "false":
		return false, true
	}
	return false, false
}

// macDNDFromAssertions inspects ~/Library/DoNotDisturb/DB/Assertions.json.
// A Focus mode is active when at least one assertion record is stored.
func macDNDFromAssertions(data []byte) (bool, error) {
	var doc struct {
		Data []struct {
			StoreAssertionRecords []json.RawMessage `json:"storeAssertionRecords"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return false, err
	}
	for _, d := range doc.Data {
		if len(d.StoreAssertionRecords) > 0 {
			return true, nil
		}
	}
	return false, nil
}

// parseInts reads n comma/space separated integers ("0, 0, 1728, 1117").
func parseInts(s string, n int) ([]int, error) {
	fields := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' })
	if len(fields) < n {
		return nil, fmt.Errorf("unexpected output %q", s)
	}
	out := make([]int, n)
	for i := 0; i < n; i++ {
		v, err := strconv.Atoi(strings.TrimSpace(fields[i]))
		if err != nil {
			return nil, fmt.Errorf("unexpected output %q", s)
		}
		out[i] = v
	}
	return out, nil
}

// parseWmctrlWorkArea reads the work area of the current desktop from
// `wmctrl -d` ("0  * DG: 3840x2160  VP: 0,0  WA: 0,27 3840x2133  Desktop 1").
func parseWmctrlWorkArea(out string) (x, y, w, h int, err error) {
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || f[1] != "*" {
			continue
		}
		for i := 0; i+2 < len(f); i++ {
			if f[i] == "WA:" {
				xy := strings.Split(f[i+1], ",")
				wh := strings.Split(f[i+2], "x")
				if len(xy) == 2 && len(wh) == 2 {
					x, _ = strconv.Atoi(xy[0])
					y, _ = strconv.Atoi(xy[1])
					w, _ = strconv.Atoi(wh[0])
					h, err = strconv.Atoi(wh[1])
					return
				}
			}
		}
	}
	return 0, 0, 0, 0, fmt.Errorf("could not read the work area from wmctrl -d")
}

// noiseProcesses are hidden from `init` / `RunningApps` on Linux because
// they are not things users want to launch or quit.
var noiseProcesses = map[string]bool{
	"bash": true, "zsh": true, "fish": true, "sh": true, "sshd": true, "ssh-agent": true,
	"systemd": true, "dbus-daemon": true, "dbus-broker": true, "pipewire": true,
	"pipewire-pulse": true, "wireplumber": true, "pulseaudio": true, "gvfsd": true,
	"at-spi-bus-laun": true, "at-spi2-registr": true, "xdg-desktop-por": true,
	"xdg-document-po": true, "xdg-permission-": true, "gnome-keyring-d": true,
	"modeswitch": true, "tmux: server": true, "(sd-pam)": true,
	"kworker": true, "ps": true, "cat": true, "less": true,
}

func dedupeSorted(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		k := strings.ToLower(s)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out
}
