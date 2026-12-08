package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/ozkurtomer/modeswitch/internal/config"
)

// Community profiles live in the profiles/ folder of the main repository.
// Both URLs are variables so tests can point them at a local server.
var (
	profilesRawURL = "https://raw.githubusercontent.com/ozkurtomer/modeswitch/main/profiles/"
	profilesAPIURL = "https://api.github.com/repos/ozkurtomer/modeswitch/contents/profiles"
	httpClient     = &http.Client{Timeout: 15 * time.Second}
)

func (a *app) profileCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "profile",
		Aliases: []string{"profiles"},
		Short:   "Browse and install community profiles",
		Long: `Community profiles are ready-made modes shared in the modeswitch repository
(profiles/*.toml). Install one with ` + "`modeswitch profile add <name>`" + `; it is appended
to your profiles.toml so you can tweak it afterwards.`,
		Example: `  modeswitch profile list
  modeswitch profile add pomodoro
  modeswitch profile add streaming --as live
  modeswitch profile add ./my-mode.toml`,
	}
	cmd.AddCommand(a.profileListCmd(), a.profileAddCmd())
	return cmd
}

func (a *app) profileListCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List community profiles",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			names, err := listCommunity(cmd.Context())
			if err != nil {
				return fmt.Errorf("could not reach the profile catalog: %w", err)
			}
			a.out.Header("Community profiles  %s", a.out.Dim("modeswitch profile add <name>"))
			for _, n := range names {
				icon, desc := "·", ""
				if data, err := fetch(cmd.Context(), profilesRawURL+n+".toml"); err == nil {
					if c, err := config.Parse(data); err == nil {
						if p, ok := c.Profiles[n]; ok {
							if p.Icon != "" {
								icon = p.Icon
							}
							desc = p.Description
						}
					}
				}
				a.out.Printf("  %s %s  %s\n", icon, a.out.Bold(fmt.Sprintf("%-12s", n)), a.out.Dim(desc))
			}
			return nil
		},
	}
}

func (a *app) profileAddCmd() *cobra.Command {
	var as string
	var force bool
	cmd := &cobra.Command{
		Use:     "add <name|url|file>",
		Aliases: []string{"install"},
		Short:   "Install a community profile into your profiles.toml",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			src := args[0]
			data, name, err := loadProfileSource(cmd.Context(), src)
			if err != nil {
				return err
			}
			if as != "" && as != name {
				data = renameProfile(data, name, as)
				name = as
			}
			return a.installProfile(data, name, force)
		},
	}
	cmd.Flags().StringVar(&as, "as", "", "install under a different mode name")
	cmd.Flags().BoolVarP(&force, "yes", "y", false, "do not ask before writing")
	return cmd
}

// installProfile validates a single-profile TOML snippet and appends it to
// the user's config.
func (a *app) installProfile(data []byte, name string, yes bool) error {
	snippet, err := config.Parse(data)
	if err != nil {
		return fmt.Errorf("profile %q is invalid: %w", name, err)
	}
	p, ok := snippet.Profiles[name]
	if !ok || len(snippet.Profiles) != 1 {
		return fmt.Errorf("profile file must define exactly one [profiles.%s] table", name)
	}

	path := a.cfgPath()
	existing, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if len(existing) > 0 {
		cur, err := config.Parse(existing)
		if err != nil {
			return fmt.Errorf("%s: %w (fix it before adding profiles)", path, err)
		}
		if _, dup := cur.Lookup(name); dup {
			return fmt.Errorf("mode %q already exists in %s — pick another name with --as", name, path)
		}
	}
	merged := append([]byte{}, existing...)
	if len(merged) > 0 && !strings.HasSuffix(string(merged), "\n") {
		merged = append(merged, '\n')
	}
	merged = append(merged, []byte(fmt.Sprintf("\n# ── installed with `modeswitch profile add %s` (%s)\n", name, time.Now().Format("2006-01-02")))...)
	merged = append(merged, stripSettings(data)...)
	if _, err := config.Parse(merged); err != nil {
		return fmt.Errorf("adding %q would break your config: %w", name, err)
	}

	a.out.Header("Installing %s", a.modeLabel(p.Icon, name))
	if p.Description != "" {
		a.out.KV("about", p.Description)
	}
	kv := func(k string, l []string) {
		if len(l) > 0 {
			a.out.KV(k, strings.Join(l, ", "))
		}
	}
	kv("launch", p.Launch)
	kv("quit", p.Quit)
	kv("urls", p.URLs)
	if p.Spotify != "" {
		a.out.KV("spotify", p.Spotify)
	}
	if p.Slack != nil {
		a.out.KV("slack", strings.TrimSpace(p.Slack.Emoji+" "+p.Slack.Text))
	}
	if len(p.Layout) > 0 {
		a.out.KV("layout", plural(len(p.Layout), "window"))
	}
	if len(p.Run) > 0 {
		a.out.KV("runs", a.out.Yellow(strings.Join(p.Run, " ; ")))
	}
	if !yes && !a.confirm(fmt.Sprintf("Add it to %s?", path), true) {
		return &ExitError{Code: 1}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, merged, 0o644); err != nil {
		return err
	}
	a.out.Success("Added. Try %s", a.out.Bold("modeswitch "+name))
	return nil
}

// loadProfileSource reads a profile from a catalog name, URL or local file
// and returns its TOML plus the profile name it defines.
func loadProfileSource(ctx context.Context, src string) ([]byte, string, error) {
	var data []byte
	var err error
	switch {
	case strings.HasPrefix(src, "https://") || strings.HasPrefix(src, "http://"):
		data, err = fetch(ctx, src)
	case strings.HasSuffix(src, ".toml") || strings.ContainsAny(src, `/\`):
		data, err = os.ReadFile(config.ExpandHome(src))
	default:
		if !validName(src) {
			return nil, "", fmt.Errorf("%q is not a valid profile name", src)
		}
		data, err = fetch(ctx, profilesRawURL+src+".toml")
		if errors.Is(err, errNotFound) {
			return nil, "", fmt.Errorf("no community profile named %q — see `modeswitch profile list`", src)
		}
	}
	if err != nil {
		return nil, "", err
	}
	c, err := config.Parse(data)
	if err != nil {
		return nil, "", fmt.Errorf("%s: %w", src, err)
	}
	if len(c.Profiles) != 1 {
		return nil, "", fmt.Errorf("%s defines %d profiles; expected exactly one", src, len(c.Profiles))
	}
	for n := range c.Profiles {
		return data, n, nil
	}
	return nil, "", nil
}

var errNotFound = errors.New("not found")

func fetch(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "modeswitch/"+Version)
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, errNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
}

func listCommunity(ctx context.Context) ([]string, error) {
	data, err := fetch(ctx, profilesAPIURL)
	if err != nil {
		return nil, err
	}
	var entries []struct {
		Name string `json:"name"`
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.Type == "file" && strings.HasSuffix(e.Name, ".toml") {
			names = append(names, strings.TrimSuffix(e.Name, ".toml"))
		}
	}
	sort.Strings(names)
	return names, nil
}

var nameOK = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*$`)

func validName(s string) bool { return nameOK.MatchString(s) }

// renameProfile rewrites [profiles.old...] / [[profiles.old...]] headers.
func renameProfile(data []byte, from, to string) []byte {
	re := regexp.MustCompile(`(?m)^(\s*\[\[?\s*profiles\.)` + regexp.QuoteMeta(from) + `(\s*[\].])`)
	return re.ReplaceAll(data, []byte("${1}"+to+"${2}"))
}

// stripSettings drops a [settings] table from a shared profile so it can't
// change the user's global settings.
func stripSettings(data []byte) []byte {
	var out []string
	skip := false
	for _, line := range strings.Split(string(data), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "[") {
			skip = t == "[settings]"
		}
		if !skip {
			out = append(out, line)
		}
	}
	return []byte(strings.TrimRight(strings.Join(out, "\n"), "\n") + "\n")
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}
