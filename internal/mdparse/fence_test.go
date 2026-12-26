package mdparse

import (
	"strings"
	"testing"
)

// fences: each line of a note, with c before those in a code block.
var fences = []struct{ name, note string }{
	{"a block", " a|c```sh|cb|c```| d"},
	{"a shorter fence in a longer one is code", "c````md|c```sh|cx|c```|c````| after"},
	{"a fence that names a language does not close", "c```|c```sh|cx|c```| after"},
	{"the other character does not close", "c~~~|c```|c~~~| after"},
	{"a longer fence closes", "c```|cx|c`````| after"},
	{"inline code is no fence", " ```x``` and text| after"},
	{"two are no fence", " ``| after"},
	{"an indented block in a list", " - a|c  ```|c  x|c  ```| - b"},
}

func TestFence(t *testing.T) {
	for _, tc := range fences {
		var f Fence
		for i, l := range strings.Split(tc.note, "|") {
			if got := f.Code(l[1:]); got != (l[0] == 'c') {
				t.Errorf("%s: line %d %q: code %v", tc.name, i+1, l[1:], got)
			}
		}
		if f.Close() != "" {
			t.Errorf("%s: still open", tc.name)
		}
	}
	var f Fence
	f.Code("~~~~ x")
	if f.Close() != "~~~~" {
		t.Errorf("Close = %q", f.Close())
	}
	if got := Code([]string{"```", "x", "```", "```", "## A"}); !got[2] || got[3] || got[4] {
		t.Errorf("a fence that never closes: %v", got)
	}
}

func TestRewriteAfterANestedFence(t *testing.T) {
	note := "````md\n```\n[in code](x.md)\n```\n````\n\n[real](x.md)\n"
	out, n := Rewrite([]byte(note), func(l *Link) bool { l.Dest = "y.md"; return true })
	if want := strings.Replace(note, "[real](x.md)", "[real](y.md)", 1); string(out) != want || n != 1 {
		t.Errorf("%d links:\n%s", n, out)
	}
}
