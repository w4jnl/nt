package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/w4jnl/nt/internal/theme"
)

// testNotes is a repository with files, which nt's commands use for the test.
func testNotes(t *testing.T, files map[string]string) string {
	t.Helper()
	base := t.TempDir()
	root := filepath.Join(base, "notes")
	files[".git/HEAD"] = ""
	for p, body := range files {
		p = filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	conf := filepath.Join(base, "config.toml")
	if err := os.WriteFile(conf, []byte("host = \"mbp\"\n[sync]\nauto = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NT_CONFIG", conf)
	t.Setenv("NT_STATE", filepath.Join(base, "state"))
	t.Setenv("NT_REPO", root)
	return root
}

// Text wider than its column in cells, not letters, is cut to the column: Chinese and Japanese
// letters take two cells each.
func TestWideTextIsCutToItsColumn(t *testing.T) {
	testNotes(t, map[string]string{
		"todo.md":            "# Todo\n\n- [ ] " + strings.Repeat("買", 36) + "\n- [ ] short\n",
		"work/日本.md":         "# Wide\n",
		"work/plain-name.md": "# Plain\n",
	})
	out, code := runMain(t, []string{"todo"}, "")
	if code != 0 || !strings.Contains(out, "買…") {
		t.Fatalf("nt todo: %d\n%s", code, out)
	}
	at := func(out string, words ...string) (cols []int) {
		for _, l := range strings.Split(ansi.Strip(out), "\n") {
			for _, w := range words {
				if before, _, ok := strings.Cut(l, w); ok {
					cols = append(cols, lipgloss.Width(before))
				}
			}
		}
		return cols
	}
	if c := at(out, "todo.md:"); len(c) != 2 || c[0] != c[1] {
		t.Errorf("the paths start at %v:\n%s", c, out)
	}
	out, _ = runMain(t, []string{"ls", "work"}, "")
	if c := at(out, "Wide", "Plain"); len(c) != 2 || c[0] != c[1] {
		t.Errorf("the titles start at %v:\n%s", c, out)
	}
}

// What a note holds never reaches the terminal as an escape sequence; --json keeps it, escaped.
func TestOutputCannotDriveTheTerminal(t *testing.T) {
	const osc = "\x1b]52;c;cHduZWQ=\a"
	was := lipgloss.Writer.Profile
	lipgloss.Writer.Profile = 5 // colorprofile.TrueColor, a terminal's; a pipe's strips every sequence
	defer func() { lipgloss.Writer.Profile = was }()
	testNotes(t, map[string]string{
		"todo.md":   "# Todo\n\n## In" + osc + "box\n\n- [ ] pay" + osc + " rent\n",
		"work/x.md": "---\ntitle: Pwn" + osc + "\n---\n\nfind" + osc + " me\n",
	})
	for _, args := range []string{"ls work", "s find", "s me", "todo", "todo done pay", "a -- x" + osc, "s rent", "rm --dry-run work/x.md", "rename --dry-run work/x.md new"} {
		out, code := runMain(t, strings.Fields(args), "")
		if code != 0 || out == "" {
			t.Errorf("nt %q: %d %q", args, code, out)
		}
		if strings.Contains(out, "\x1b]") || strings.Contains(out, "\a") {
			t.Errorf("nt %q drives the terminal: %q", args, out)
		}
	}
	out, _ := runMain(t, []string{"s", "--json", "find"}, "")
	var got []struct{ Text string }
	if err := json.Unmarshal([]byte(out), &got); err != nil || len(got) != 1 || got[0].Text != "find"+osc+" me" {
		t.Errorf("--json changes the line: %v %q", err, out)
	}
}

// With --json the apps' runner answers; what fails still exits 2, as nt's commands do, with the
// message on stderr. A search that finds nothing exits 1.
func TestJSONExitCodes(t *testing.T) {
	testNotes(t, map[string]string{"work/x.md": "# X\n"})
	for _, tc := range []struct {
		args string
		code int
		want string
	}{
		{"todo done nothing --json", 2, "nt: todo done: no todo matches"},
		{"n --json a b c", 2, "nt: n: use nt n"},
		{"mv --json work/x.md", 2, "nt: mv: use nt mv"},
		{"mv --json gone.md work/", 2, "nt: mv: "},
		{"rm --json", 2, "nt: rm: use nt rm"},
		{"mkdir --json work", 2, "nt: mkdir: "},
		{"config --json x", 2, "nt: config: "},
		{"s --json nothing-like-it", 1, "[]"},
		{"todo --json", 0, `"todos"`},
	} {
		out, code := runMain(t, strings.Fields(tc.args), "")
		if code != tc.code || !strings.Contains(out, tc.want) {
			t.Errorf("nt %s: %d %q, want %d %q", tc.args, code, out, tc.code, tc.want)
		}
	}
	if out, code := runMain(t, []string{"a", "--json"}, "from a pipe\n"); code != 0 || !strings.Contains(out, "from a pipe") {
		t.Errorf("nt a --json from a pipe: %d %q", code, out)
	}
	if out, code := runMain(t, []string{"todo", "add", "--json"}, "piped todo\n"); code != 0 || !strings.Contains(out, "piped todo") {
		t.Errorf("nt todo add --json from a pipe: %d %q", code, out)
	}
}

// Text that starts with - is a mistyped flag until -- says it is not; the error says so.
func TestTextThatStartsWithADash(t *testing.T) {
	root := testNotes(t, map[string]string{})
	if out, code := runMain(t, []string{"a", "- buy milk"}, ""); code != 2 || !strings.Contains(out, "put -- before") {
		t.Errorf("nt a '- buy milk': %d %q", code, out)
	}
	for _, args := range [][]string{{"a", "--", "--json", "is a flag"}, {"a", "--json", "--", "--json", "is a flag"}} {
		if out, code := runMain(t, args, ""); code != 0 || !strings.Contains(out, "--json is a flag") {
			t.Errorf("nt %q: %d %q", args, code, out)
		}
	}
	if out, code := runMain(t, []string{"todo", "add", "--", "drop", "--due", "from the docs"}, ""); code != 0 {
		t.Errorf("nt todo add -- with a flag in the text: %d %q", code, out)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "todo.md")); !strings.Contains(string(b), "drop --due from the docs") {
		t.Errorf("todo.md: %q", b)
	}
}

func TestBusyIsNoFailure(t *testing.T) {
	if got := syncState("busy"); got != theme.Syncing {
		t.Errorf("another nt sync running shows as %s", got)
	}
}
