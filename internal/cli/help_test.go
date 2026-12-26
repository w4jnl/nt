package cli

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestHelp: nt help and nt <command> -h go to stdout and exit 0, so they can be paged and
// searched; -h further on is an argument.
func TestHelp(t *testing.T) {
	for _, tc := range []struct{ args, want string }{
		{"help", "nt — plain markdown notes"},
		{"--help", "nt — plain markdown notes"},
		{"todo -h", "--section"},
		{"todo add --help", "todo on|off <note>"},
		{"a -h", "add a timestamped line"},
		{"today -h", "nt t, nt today: "},
		{"uninstall -h", "--hooks"},
		{"config set -h", "nt config: "},
	} {
		out, code := runMain(t, strings.Fields(tc.args), "") // stderr only when it failed
		if code != 0 || !strings.Contains(out, tc.want) {
			t.Errorf("nt %s: %d %q, want %q", tc.args, code, out, tc.want)
		}
	}
	for _, args := range []string{"a fix the -h flag", "mv -h x -h"} {
		words := strings.Fields(args)
		if got := helpAsked(words); (got != nil) != (args == "mv -h x -h") {
			t.Errorf("helpAsked(%q) = %v", args, got)
		}
	}
	if out, code := runMain(t, []string{"no-such-command"}, ""); code != 2 || !strings.Contains(out, "is not a command") {
		t.Errorf("an unknown command: %d %q", code, out)
	}
}

// TestCommandsAreExplained: what Main and nt todo dispatch is in the completion and in nt help.
func TestCommandsAreExplained(t *testing.T) {
	cases := func(file, from, to string) []string {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		_, body, ok := strings.Cut(string(b), from)
		body, _, ok2 := strings.Cut(body, to)
		if !ok || !ok2 {
			t.Fatalf("%s: no %q … %q", file, from, to)
		}
		var names []string
		for _, l := range regexp.MustCompile(`(?m)^\t+case (".*"):$`).FindAllStringSubmatch(body, -1) {
			for _, w := range strings.Split(l[1], ", ") {
				names = append(names, strings.Trim(w, `"`))
			}
		}
		return names
	}
	names := cases("root.go", "func Main(", "// Not a command")
	if len(names) < 30 {
		t.Fatalf("only %d commands found in Main: %q", len(names), names)
	}
	for _, n := range names {
		if strings.HasPrefix(n, "-") || strings.HasPrefix(n, "_") {
			continue
		}
		c := commandNamed(n)
		if c == nil {
			t.Errorf("nt %s is not in the completion's commands", n)
		} else if !slices.Contains([]string{"help", "uninstall"}, n) && len(usageLines(c.names[0])) == 0 {
			t.Errorf("nt help leaves out %s", n)
		}
	}
	verbs, _ := wordList(commandNamed("todo").args[0])
	help := strings.Join(usageLines("todo"), "\n")
	for _, n := range cases("todo.go", "func runTodo(", "return runTodoList") {
		if !slices.Contains(strings.Fields(verbs), n) {
			t.Errorf("the completion leaves out nt todo %s", n)
		}
		if !regexp.MustCompile(`\b` + n + `\b`).MatchString(help) {
			t.Errorf("nt help leaves out nt todo %s", n)
		}
	}
}
