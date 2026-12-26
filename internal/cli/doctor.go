package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/BurntSushi/toml"

	"github.com/w4jnl/nt/internal/agents"
	"github.com/w4jnl/nt/internal/config"
	"github.com/w4jnl/nt/internal/editor"
	"github.com/w4jnl/nt/internal/gitsync"
	"github.com/w4jnl/nt/internal/nvim"
	"github.com/w4jnl/nt/internal/scan"
	"github.com/w4jnl/nt/internal/termimg"
	"github.com/w4jnl/nt/internal/theme"
	"github.com/w4jnl/nt/internal/vault"
	"github.com/w4jnl/nt/internal/weekly"
	"github.com/w4jnl/nt/skills"
)

// check is one line of nt doctor: ok, warn (works, but something is missing) or fail (nt will
// not work as it should).
type check struct {
	Check  string   `json:"check"`
	State  string   `json:"state"`
	Detail string   `json:"detail"`
	Items  []string `json:"items,omitempty"` // what the detail counts, one per line
}

// nt doctor: check the repository, git, the sync timer, the tools nt uses and images.
func runDoctor(args []string) int {
	args, asJSON := takeBool(args, "--json")
	if _, err := positional("doctor", args); err != nil {
		return fail(err)
	}
	m, merr := config.LoadMachine()
	var checks []check
	add := func(name, state, format string, a ...any) {
		checks = append(checks, check{Check: name, State: state, Detail: fmt.Sprintf(format, a...)})
	}
	if merr != nil {
		add("config", "fail", "%v", merr)
	} else {
		add("config", "ok", "%s · host %s", tilde(config.MachinePath()), m.Host)
	}
	v, _, verr := openVault()
	if verr != nil {
		add("repository", "fail", "%v", verr)
	} else {
		add("repository", "ok", "%s (format %d)", tilde(v.Root), v.Cfg.Format)
		gitChecks(v.Root, add)
		checks = append(checks, linkCheck(v))
		hideCheck(v.Root, m, add)
	}
	syncChecks(m, add)
	mcpCheck(m, add)
	summaryCheck(m, add)
	toolChecks(add)
	switch t, why := termimg.Detect(m.InlineImages); {
	case t != nil:
		if _, err := exec.LookPath(termimg.SVGTool); err != nil {
			add("images", "warn", "drawn in the preview, but not SVGs: brew install librsvg")
		} else {
			add("images", "ok", "drawn in the preview")
		}
	case why != "":
		add("images", "warn", "%s", why)
	case m.InlineImages == "off":
		add("images", "ok", "inline_images is off: images show their alt text")
	case os.Getenv("TMUX") != "" && os.Getenv("SSH_CONNECTION") != "":
		// over ssh nt cannot see past this machine: a tmux on the other side hides the terminal
		add("images", "ok", "this terminal does not draw images: notes show their alt text. Reached from a tmux pane in Ghostty or kitty? export %s=1, and allow-passthrough on in both", termimg.OuterEnv)
	default:
		add("images", "ok", "this terminal does not draw images: notes show their alt text")
	}
	failed := false
	for _, c := range checks {
		failed = failed || c.State == "fail"
	}
	if asJSON {
		root := ""
		if v != nil {
			root = v.Root
		}
		code := printJSON(map[string]any{"version": Version, "repo": root, "checks": checks})
		if code == 0 && failed {
			return 1
		}
		return code
	}
	pal := cliPalette(m)
	st := pal.Styles()
	lipgloss.Println(Lockup(Version))
	lipgloss.Println()
	for _, c := range checks {
		s := map[string]theme.State{"ok": theme.Done, "warn": theme.Blocked, "fail": theme.Failed}[c.State]
		mark := lipgloss.NewStyle().Foreground(pal.Color(s)).Render(fmt.Sprintf("%s %-4s", theme.Glyph(s, 0), c.State))
		lipgloss.Println(mark + "  " + st.Text.Render(fmt.Sprintf("%-12s", c.Check)) + st.Muted.Render(clean(c.Detail)))
		const shown = 10
		for i, item := range c.Items {
			if i == shown {
				lipgloss.Println(strings.Repeat(" ", 20) + st.Faint.Render(fmt.Sprintf("… and %d more: nt doctor --json lists them all", len(c.Items)-shown)))
				break
			}
			lipgloss.Println(strings.Repeat(" ", 20) + st.Faint.Render(clean(item)))
		}
	}
	if failed {
		return 1
	}
	return 0
}

// linkCheck finds the links in the notes that point at nothing: a note deleted or renamed by
// hand, or a link to a note's old place written on a machine that did not have its move yet.
// The journals' links to the days around them and to the agents' digest, and the weekly
// digests' links to the weeks around them, may point at days or weeks without one, so they are
// left out.
func linkCheck(v *vault.Vault) check {
	broken := scan.BrokenLinks(v.Root, v.Dated)
	if len(broken) == 0 {
		return check{Check: "links", State: "ok", Detail: "every link in the notes points at a file"}
	}
	out := check{Check: "links", State: "warn", Detail: plural(len(broken), "link") + " point at nothing"}
	if len(broken) == 1 {
		out.Detail = "1 link points at nothing"
	}
	for _, l := range broken {
		out.Items = append(out.Items, fmt.Sprintf("%s:%d → %s", l.From, l.Line, l.Dest))
	}
	return out
}

func gitChecks(root string, add func(name, state, format string, a ...any)) {
	g := func(args ...string) (string, error) {
		out, err := exec.Command("git", append([]string{"-C", root}, args...)...).Output()
		return strings.TrimSpace(string(out)), err
	}
	branch, err := g("symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil {
		add("branch", "fail", "HEAD is detached: git -C %s switch main", tilde(root))
	} else {
		add("branch", "ok", "%s", branch)
	}
	switch url, err := g("remote", "get-url", "origin"); {
	case err != nil:
		add("remote", "warn", "no remote: git -C %s remote add origin git@github.com:<you>/notes.git", tilde(root))
	case strings.HasPrefix(url, "https://") || strings.HasPrefix(url, "http://"):
		add("remote", "warn", "%s: use the SSH form (git@github.com:…) so background sync never asks for a password", url)
	default:
		add("remote", "ok", "%s", url)
	}
	name, _ := g("config", "user.name")
	email, _ := g("config", "user.email")
	if name == "" || email == "" {
		add("identity", "fail", "git has no user.name or user.email, so sync cannot commit: git config --global user.name …")
	} else {
		add("identity", "ok", "%s <%s>", name, email)
	}
	attrs, _ := os.ReadFile(filepath.Join(root, ".gitattributes"))
	ignore, _ := os.ReadFile(filepath.Join(root, ".gitignore"))
	_, agentsErr := os.Stat(filepath.Join(root, "AGENTS.md"))
	missing := agentsErr != nil || !strings.Contains(string(ignore), ".nt-tmp-*")
	for _, l := range attributeLines {
		missing = missing || !strings.Contains("\n"+string(attrs)+"\n", "\n"+l+"\n")
	}
	if missing {
		add("files", "warn", "AGENTS.md, .gitattributes or .gitignore is missing nt's part: nt init %s adds it", tilde(root))
	} else {
		add("files", "ok", "AGENTS.md, .gitattributes and .gitignore")
	}
}

func syncChecks(m config.Machine, add func(name, state, format string, a ...any)) {
	if !m.Sync.Auto {
		add("timer", "ok", "sync.auto is off: nt sync runs when you ask")
	} else if t, err := timer(m); err != nil {
		add("timer", "fail", "%v", err)
	} else if !t.Loaded() {
		add("timer", "warn", "not running: nt install --sync")
	} else if bin := t.InstalledBin(); !runs(bin) {
		add("timer", "fail", "it runs %s, which is not there, so nothing syncs: nt install --sync", tilde(bin))
	} else {
		add("timer", "ok", "%s every %s", gitsync.Label, short(t.Interval))
	}
	st, ok := gitsync.ReadStatus(config.StateDir())
	if !ok {
		add("last sync", "warn", "never: nt sync")
		return
	}
	age := time.Since(st.At).Round(time.Second)
	state := st.State
	if state == "auth" {
		state = "key refused"
	}
	detail := fmt.Sprintf("%s %s ago", state, age)
	if st.Message != "" {
		detail += ": " + st.Message
	}
	since, stale := st.Stale(time.Now())
	if stale && st.State != "synced" {
		detail += " (last synced " + plural(int(since.Hours()/24), "day") + " ago)"
	}
	switch {
	case stale || st.State == "synced" && st.Message != "":
		if st.State == "error" || st.State == "auth" {
			add("last sync", "fail", "%s", detail)
		} else {
			add("last sync", "warn", "%s", detail)
		}
	case slices.Contains([]string{"synced", "local", "unpushed", "waiting", "busy"}, st.State):
		add("last sync", "ok", "%s", detail)
	case st.State == "offline" || st.State == "conflict":
		add("last sync", "warn", "%s", detail)
	default:
		add("last sync", "fail", "%s", detail)
	}
}

// summaryCheck reports the tool that writes this machine's weekly summaries, when one is set.
func summaryCheck(m config.Machine, add func(name, state, format string, a ...any)) {
	t := m.Summary.Tool
	switch {
	case t == "":
		return
	case !slices.Contains(weekly.Tools, t):
		add("summary", "fail", "[summary] tool = %q: use claude or copilot", t)
	default:
		if p, err := weekly.LookTool(t); err != nil {
			add("summary", "warn", "%v: install it, or set [summary] tool = \"\"", err)
		} else {
			add("summary", "ok", "%s writes this machine's weekly summaries (%s)", t, tilde(p))
		}
	}
}

// reportChecks says when flok last imported a session's report (nt agent import), and warns
// while nt's own hooks from before flok are still installed: they do nothing now.
func reportChecks(add func(name, state, format string, a ...any)) {
	var left []string
	if agents.ClaudeHooked(agents.ClaudeSettingsPath()) {
		left = append(left, tilde(agents.ClaudeSettingsPath()))
	}
	if agents.CopilotHooked(agents.CopilotHooksPath()) {
		left = append(left, tilde(agents.CopilotHooksPath()))
	}
	if len(left) > 0 {
		add("hooks", "warn", "nt's old hooks are still in %s; flok writes the reports now: nt uninstall --hooks", strings.Join(left, " and "))
	}
	if last, ok := agents.LastImport(config.StateDir()); ok {
		add("reports", "ok", "imported by flok, last at %s", last.Local().Format("Mon 2 Jan 15:04"))
	} else if flokNotes() {
		add("reports", "warn", "agent sessions get no reports: none imported yet, though flok's [notes] is on: flok doctor says why")
	} else {
		// a machine another flok drives imports nothing itself: that flok's nt writes its reports
		add("reports", "ok", "none imported here: flok's [notes] is off on this machine (%s). The machine whose flok drives this one writes its sessions' reports", tilde(flokConfig()))
	}
}

// flokConfig is flok's config file: $FLOK_CONFIG, else $XDG_CONFIG_HOME/flok/config.toml, else
// ~/.config/flok/config.toml.
func flokConfig() string {
	if v := os.Getenv("FLOK_CONFIG"); v != "" {
		return v
	}
	if v := os.Getenv("XDG_CONFIG_HOME"); v != "" {
		return filepath.Join(v, "flok", "config.toml")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "flok", "config.toml")
}

// flokNotes says whether flok on this machine hands its sessions to nt: command under [notes]
// in its config is set and not "off". Without flok, or without the setting, it does not.
func flokNotes() bool {
	var c struct {
		Notes struct {
			Command string `toml:"command"`
		} `toml:"notes"`
	}
	if _, err := toml.DecodeFile(flokConfig(), &c); err != nil {
		return false
	}
	cmd := strings.TrimSpace(c.Notes.Command)
	return cmd != "" && cmd != "off"
}

// runs says whether bin, the nt the sync job runs, is there to run: an executable
// file, or a name on PATH. An empty bin has nothing to check.
func runs(bin string) bool {
	if bin == "" {
		return true
	}
	if rest, ok := strings.CutPrefix(bin, "~/"); ok {
		home, _ := os.UserHomeDir()
		bin = filepath.Join(home, rest)
	}
	if !filepath.IsAbs(bin) {
		_, err := exec.LookPath(bin)
		return err == nil
	}
	st, err := os.Stat(bin)
	return err == nil && st.Mode().IsRegular() && st.Mode().Perm()&0o111 != 0
}

func toolChecks(add func(name, state, format string, a ...any)) {
	if p, err := exec.LookPath("git"); err != nil {
		add("git", "fail", "git is not installed")
	} else {
		out, _ := exec.Command(p, "--version").Output()
		add("git", "ok", "%s", strings.TrimSpace(strings.TrimPrefix(string(out), "git version ")))
	}
	ed := editor.Argv("x", 0)[0]
	if _, err := exec.LookPath(ed); err != nil {
		add("editor", "fail", "%s is not on PATH: set $EDITOR", ed)
	} else {
		add("editor", "ok", "%s", ed)
	}
	reportChecks(add)
	if s := skills.State(skills.Dir(), skills.Links()); s == "" {
		add("skill", "ok", "%s", tilde(skills.Dir()))
	} else {
		add("skill", "warn", "%s: nt install --skill", s)
	}
	if _, err := exec.LookPath("nvim"); err == nil {
		switch present, current := nvim.Installed(nvim.Dir()); {
		case !present:
			add("nvim plugin", "warn", "not installed: nt install --nvim (paste images, no merge under unsaved notes)")
		case !current:
			add("nvim plugin", "warn", "older than this nt: nt install --nvim")
		default:
			add("nvim plugin", "ok", "%s", tilde(nvim.Dir()))
		}
	}
	for _, t := range []struct{ bin, why, pkg string }{
		{"rg", "nt s and nt f need it", "ripgrep"},
		{"fzf", "nt f needs it", "fzf"},
	} {
		if p, err := exec.LookPath(t.bin); err != nil {
			add(t.bin, "warn", "not installed (%s): brew install %s", t.why, t.pkg)
		} else {
			add(t.bin, "ok", "%s", tilde(p))
		}
	}
	if runtime.GOOS == "linux" {
		if _, err := exec.LookPath("chafa"); err != nil {
			add("chafa", "warn", "not installed: images cannot open over ssh (apt install chafa)")
		}
		if _, werr := exec.LookPath("wl-paste"); werr != nil {
			if _, xerr := exec.LookPath("xclip"); xerr != nil {
				add("clipboard", "warn", "neither wl-paste nor xclip: nt paste cannot read images (apt install wl-clipboard or xclip)")
			}
		}
	}
}
