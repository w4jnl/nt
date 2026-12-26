package cli

import (
	"fmt"
	"slices"
	"strings"
)

// helpAsked is the command whose help args ask for with -h or --help right after it, or after its
// subcommand (nt todo add -h); nil for any other line. A later -h is an argument like the rest,
// so nt a never takes a word of a journal line for it.
func helpAsked(args []string) *command {
	c := commandNamed(args[0])
	if c == nil || len(args) < 2 {
		return nil
	}
	at := args[1]
	if len(args) > 2 && len(c.args) > 0 {
		if words, ok := wordList(c.args[0]); ok && slices.Contains(strings.Fields(words), at) {
			at = args[2]
		}
	}
	if at == "-h" || at == "--help" {
		return c
	}
	return nil
}

func commandNamed(name string) *command {
	for i, c := range commands {
		if slices.Contains(c.names, name) {
			return &commands[i]
		}
	}
	return nil
}

// commandHelp is what nt <command> -h prints: what the command does, its lines of nt help, and
// its flags.
func commandHelp(c command) string {
	var b strings.Builder
	fmt.Fprintf(&b, "nt %s: %s\n", strings.Join(c.names, ", nt "), c.help)
	if lines := usageLines(c.names[0]); len(lines) > 0 {
		fmt.Fprintf(&b, "\n%s\n", strings.Join(lines, "\n"))
	}
	if len(c.flags) > 0 {
		b.WriteString("\nflags\n")
		w := 0
		for _, f := range c.flags {
			w = max(w, len(f.name))
		}
		for _, f := range c.flags {
			line := fmt.Sprintf("  %-*s  %s", w, f.name, f.help)
			if words, ok := wordList(f.value); ok {
				line += ": " + strings.Join(strings.Fields(words), ", ")
			}
			b.WriteString(line + "\n")
		}
	}
	return b.String()
}

// usageLines are the lines of nt help about the command name: each that starts with it, and
// those indented under one.
func usageLines(name string) []string {
	var out []string
	in := false
	for _, l := range strings.Split(usageText, "\n") {
		if !strings.HasPrefix(l, "   ") { // a new entry, or a heading
			in = strings.HasPrefix(l, "  "+name+" ")
		}
		if in {
			out = append(out, l)
		}
	}
	return out
}
