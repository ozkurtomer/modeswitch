package platform

import (
	"encoding/csv"
	"encoding/json"
	"io"
	"sort"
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

// noiseProcesses are hidden from `init` / `RunningApps` on Linux because
// they are not things users want to launch or quit.
var noiseProcesses = map[string]bool{
	"bash": true, "zsh": true, "fish": true, "sh": true, "sshd": true, "ssh-agent": true,
	"systemd": true, "dbus-daemon": true, "dbus-broker": true, "pipewire": true,
	"pipewire-pulse": true, "wireplumber": true, "pulseaudio": true, "gvfsd": true,
	"at-spi-bus-laun": true, "at-spi2-registr": true, "xdg-desktop-por": true,
	"xdg-document-po": true, "xdg-permission-": true, "gnome-keyring-d": true,
	"modeswitch": true, "tmux: server": true, "(sd-pam)": true, "sleep": true,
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
