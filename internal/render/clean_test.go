package render

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestClean(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"plain 日本語\ttab\r\nline", "plain 日本語\ttab\r\nline"},
		{"a \x1b[31mred\x1b[0m b", "a red b"},
		{"a \x1b]52;c;cHduZWQ=\x07 b", "a  b"},
		{"a \x1b]0;title\x1b\\ b", "a  b"},
		{"open \x1b]0;never ends\nnext", "open ]0;never ends\nnext"}, // the text after it stays
		{"c1 \u009b31m \u009d0;x\u009c", "c1 31m 0;x"},
		{"bell\x07 back\x08 del\x7f", "bell back del"},
	} {
		if got := Clean(tc.in); got != tc.want {
			t.Errorf("Clean(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// TestRenderCannotDriveTheTerminal: nothing a note holds reaches the terminal as a sequence,
// written raw or as a character reference, in text, code, a table or an alert.
func TestRenderCannotDriveTheTerminal(t *testing.T) {
	r, err := New(60, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, osc := range []string{"\x1b]52;c;cHduZWQ=\x07", "&#27;]52;c;cHduZWQ=&#7;", "&#x1B;]52;c;cHduZWQ=&#x07;", "\u009d52;c;cHduZWQ=\u009c"} {
		note := "# T " + osc + "\n\ntext " + osc + " end\n\n```go\nx " + osc + "\n```\n\n| a |\n|---|\n| " + osc + " |\n\n> [!NOTE]\n> " + osc + "\n\n- [l " + osc + "](x.md)\n"
		out, err := r.Render([]byte(note))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out, "\x1b]52") || strings.ContainsAny(ansi.Strip(out), "\x1b\a\u009b\u009d") {
			t.Errorf("%q reaches the terminal", osc)
		}
		if !strings.Contains(ansi.Strip(out), "end") {
			t.Errorf("%q took text with it", osc)
		}
	}
}
