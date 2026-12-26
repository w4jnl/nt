package todo

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/w4jnl/nt/internal/vault"
)

func newVault(t *testing.T) *vault.Vault {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	v, err := vault.Open(root, "mbp")
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func write(t *testing.T, v *vault.Vault, rel, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(v.Abs(rel)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(v.Abs(rel), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, v *vault.Vault, rel string) string {
	t.Helper()
	b, err := os.ReadFile(v.Abs(rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func day(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02", s, time.Local)
	if err != nil {
		panic(err)
	}
	return t
}

func TestParse(t *testing.T) {
	doc := strings.Join([]string{
		"---",
		"title: - [ ] not a todo",
		"---",
		"# Todo",
		"- [ ] Renew passport due:2026-11-03",
		"  * [x] nested, done done:2026-10-27",
		"+ [X] capital x",
		"1. [ ] numbered",
		"## Work",
		"- [ ] due:2026-10-30 date first",
		"- [ ]",
		"- [ ]no space is not a task",
		"-[ ] no space after the bullet",
		"- [ ] due:soon stays in the text",
		"```",
		"- [ ] in a code block",
		"```",
		"~~~md",
		"- [ ] in another",
		"~~~",
		"- [x]  [link](x.md) after two spaces\r",
	}, "\n")
	got := Parse("todo.md", []byte(doc))
	want := []Item{
		{Line: 5, Text: "Renew passport", Due: "2026-11-03", Section: "Todo"},
		{Line: 6, Text: "nested, done", Done: true, DoneOn: "2026-10-27", Section: "Todo"},
		{Line: 7, Text: "capital x", Done: true, Section: "Todo"},
		{Line: 8, Text: "numbered", Section: "Todo"},
		{Line: 10, Text: "date first", Due: "2026-10-30", Section: "Work"},
		{Line: 14, Text: "due:soon stays in the text", Section: "Work"},
		{Line: 21, Text: "[link](x.md) after two spaces", Done: true, Section: "Work"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d todos, want %d: %+v", len(got), len(want), got)
	}
	lines := strings.Split(doc, "\n")
	for i, w := range want {
		w.Path, w.Raw = "todo.md", lines[w.Line-1]
		if !reflect.DeepEqual(got[i], w) {
			t.Errorf("todo %d:\n got %+v\nwant %+v", i, got[i], w)
		}
	}
}

func TestParseWhen(t *testing.T) {
	today := day("2026-10-27") // a Tuesday
	for _, tc := range []struct{ in, want string }{
		{"2026-11-03", "2026-11-03"},
		{"today", "2026-10-27"},
		{"Tomorrow", "2026-10-28"},
		{"fri", "2026-10-30"},
		{"friday", "2026-10-30"},
		{"tue", "2026-11-03"}, // today is Tuesday: the next one
		{"mon", "2026-11-02"},
		{"+3d", "2026-10-30"},
		{"+2w", "2026-11-10"},
		{"+1m", "2026-11-27"},
		{"none", ""},
		{"", ""},
	} {
		got, err := ParseWhen(tc.in, today)
		if err != nil || got != tc.want {
			t.Errorf("ParseWhen(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
	for _, bad := range []string{"soon", "2026-13-01", "+3y", "3d", "next friday"} {
		if _, err := ParseWhen(bad, today); err == nil {
			t.Errorf("ParseWhen(%q) gave no error", bad)
		}
	}
}

func TestWhen(t *testing.T) {
	today := day("2026-10-27")
	for _, tc := range []struct {
		due, want string
		late      bool
	}{
		{"2026-10-25", "2d late", true},
		{"2026-10-27", "today", false},
		{"2026-10-28", "tomorrow", false},
		{"2026-10-30", "fri", false},
		{"2026-11-03", "3 nov", false},
		{"2027-01-05", "5 jan 2027", false},
	} {
		if got, late := When(tc.due, today); got != tc.want || late != tc.late {
			t.Errorf("When(%s) = %q %v, want %q %v", tc.due, got, late, tc.want, tc.late)
		}
	}
	if got := Ago("2026-10-26", today); got != "yesterday" {
		t.Errorf("Ago: %q", got)
	}
}

func TestAdd(t *testing.T) {
	v := newVault(t)
	now := day("2026-10-27").Add(10 * time.Hour)
	it, err := Add(v, Place{Folder: ""}, "Renew  passport", "fri", now)
	if err != nil {
		t.Fatal(err)
	}
	if it.Line != 9 || it.Due != "2026-10-30" { // after the frontmatter, the title and Inbox
		t.Errorf("added %+v", it)
	}
	if _, err := Add(v, Place{Folder: ""}, "Call the plumber due:tomorrow", "", now); err != nil {
		t.Fatal(err)
	}
	want := NewList + "\n## Inbox\n\n- [ ] Renew passport due:2026-10-30\n- [ ] Call the plumber due:2026-10-28\n"
	if got := read(t, v, File); got != want {
		t.Errorf("todo.md:\n%s\nwant:\n%s", got, want)
	}

	// other sections are the person's; new todos still go to the end of Inbox
	write(t, v, File, "# Todo\n\n## Inbox\n\n- [ ] one\n\n## Work\n\n- [ ] two\n")
	if it, err = Add(v, Place{Folder: "/"}, "three", "", now); err != nil || it.Line != 6 {
		t.Fatalf("add: %+v %v", it, err)
	}
	want = "# Todo\n\n## Inbox\n\n- [ ] one\n- [ ] three\n\n## Work\n\n- [ ] two\n"
	if got := read(t, v, File); got != want {
		t.Errorf("todo.md:\n%s\nwant:\n%s", got, want)
	}

	// a folder's own list
	if it, err = Add(v, Place{Folder: "work/../work/"}, "four", "", now); err != nil || it.Path != "work/todo.md" || it.Line != 9 {
		t.Fatalf("add in a folder: %+v %v", it, err)
	}
	if got := read(t, v, "work/todo.md"); got != NewList+"\n## Inbox\n\n- [ ] four\n" {
		t.Errorf("work/todo.md:\n%s", got)
	}
	for _, folder := range []string{"agents", "agents/2026", ".nt", "work/.hidden"} {
		if _, err := Add(v, Place{Folder: folder}, "x", "", now); err == nil {
			t.Errorf("Add in %s gave no error", folder)
		}
	}
	for _, bad := range []struct{ text, due string }{{"", ""}, {"due:fri", ""}, {"x", "soon"}, {"x due:soon", ""}} {
		if _, err := Add(v, Place{Folder: ""}, bad.text, bad.due, now); err == nil {
			t.Errorf("Add(%q, %q) gave no error", bad.text, bad.due)
		}
	}
}

func TestChange(t *testing.T) {
	v := newVault(t)
	const fm = "---\ntodos: true\n---\n\n" // a plain note's task lines are todos only when it says so
	write(t, v, "work/a.md", fm+"# A\n\n  * [ ] Review the report due:2026-10-30\n- [ ] other\n")
	items := Parse("work/a.md", []byte(read(t, v, "work/a.md")))
	it := items[0]

	done, err := Check(v, it, day("2026-10-27"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "  * [x] Review the report due:2026-10-30 done:2026-10-27"; done.Raw != want || !done.Done || done.DoneOn != "2026-10-27" {
		t.Errorf("checked: %+v", done)
	}
	open, err := Uncheck(v, done)
	if err != nil {
		t.Fatal(err)
	}
	if want := "  * [ ] Review the report due:2026-10-30"; open.Raw != want {
		t.Errorf("unchecked: %q", open.Raw)
	}
	moved, err := SetDue(v, open, "2026-11-02")
	if err != nil || moved.Raw != "  * [ ] Review the report due:2026-11-02" {
		t.Errorf("due: %q %v", moved.Raw, err)
	}

	// a done todo keeps done: last when its due date changes
	d, _ := Check(v, moved, day("2026-10-28"))
	d, err = SetDue(v, d, "")
	if err != nil || d.Raw != "  * [x] Review the report done:2026-10-28" {
		t.Errorf("due cleared on a done todo: %q %v", d.Raw, err)
	}

	// started: in progress while open, kept when it is done, before done:
	s, err := Start(v, d, day("2026-10-29"))
	if err != nil || s.Raw != "  * [ ] Review the report started:2026-10-29" || !s.InProgress() || s.Started != "2026-10-29" {
		t.Errorf("started a done todo: %+v %v", s, err)
	}
	s, _ = SetDue(v, s, "2026-11-05")
	if s.Raw != "  * [ ] Review the report due:2026-11-05 started:2026-10-29" {
		t.Errorf("due on a started todo: %q", s.Raw)
	}
	s, _ = Check(v, s, day("2026-10-30"))
	if s.Raw != "  * [x] Review the report due:2026-11-05 started:2026-10-29 done:2026-10-30" || s.InProgress() {
		t.Errorf("checked a started todo: %q", s.Raw)
	}
	s, _ = Uncheck(v, s)
	if !s.InProgress() {
		t.Errorf("unchecked: in progress again, got %q", s.Raw)
	}
	s, _ = Stop(v, s)
	if s.Raw != "  * [ ] Review the report due:2026-11-05" || s.InProgress() {
		t.Errorf("stopped: %q", s.Raw)
	}
	if s, _ = Start(v, s, day("2026-10-31")); s.Text != "Review the report" {
		t.Errorf("text with started: %q", s.Text)
	}
	d, _ = Check(v, s, day("2026-10-28"))
	d, err = SetDue(v, d, "")
	if err != nil || d.Raw != "  * [x] Review the report started:2026-10-31 done:2026-10-28" {
		t.Errorf("due cleared on a started, done todo: %q %v", d.Raw, err)
	}
	d, _ = Stop(v, d)
	if d.Raw != "  * [x] Review the report done:2026-10-28" {
		t.Errorf("stopped a done todo: %q", d.Raw)
	}

	// a line added above: the todo is found by its text
	write(t, v, "work/a.md", fm+"# A\n\nnew line\n"+strings.TrimPrefix(read(t, v, "work/a.md"), fm+"# A\n\n"))
	if _, err := Uncheck(v, d); err != nil {
		t.Errorf("after a line was added above: %v", err)
	}
	// the line changed: nothing is written
	before := read(t, v, "work/a.md")
	if _, err := Check(v, d, day("2026-10-29")); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Errorf("a changed line: %v", err)
	}
	if read(t, v, "work/a.md") != before {
		t.Error("the file changed although the todo was not found")
	}

	items = Parse("work/a.md", []byte(before))
	if err := Remove(v, items[1]); err != nil {
		t.Fatal(err)
	}
	if got, want := read(t, v, "work/a.md"), fm+"# A\n\nnew line\n  * [ ] Review the report\n"; got != want {
		t.Errorf("after remove:\n%q\nwant\n%q", got, want)
	}
}

func TestCollectAndSort(t *testing.T) {
	v := newVault(t)
	write(t, v, File, "# Todo\n\n## Inbox\n\n- [ ] undated a\n- [ ] late due:2026-10-20\n- [x] done early done:2026-10-01\n- [ ] undated b\n")
	write(t, v, "work/2026-10-01-x.md", "---\ntodos: true\n---\n- [ ] old undated\n- [ ] soon due:2026-10-28\n")
	write(t, v, "work/todo.md", "- [ ] work list\n")
	write(t, v, "home/todo.md", "- [ ] home list\n")
	write(t, v, "work/2026-10-20-y.md", "---\ntodos: true\n---\n- [ ] newer undated\n- [x] done late done:2026-10-26\n- [x] done, no date\n")
	write(t, v, "work/2026-10-21-sop.md", "- [ ] a step of a procedure, not a todo\n")
	write(t, v, "agents/2026/2026-10-27/r.md", "- [ ] an agent's open item\n")
	write(t, v, "work/2026-10-20-y.conflict-mbp-20261027.md", "- [ ] a conflict copy\n")
	write(t, v, ".nt/templates/note.md", "- [ ] a template\n")
	items := Collect(v)
	Sort(items)
	var got []string
	for _, it := range items {
		got = append(got, it.Text)
	}
	want := []string{"late", "soon", "undated a", "undated b", "home list", "work list", "newer undated", "old undated", "done late", "done early", "done, no date"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("order:\n got %q\nwant %q", got, want)
	}
}

func TestTodosOptIn(t *testing.T) {
	body := "# SOP\n\n- [ ] step one\n- [x] step two\n"
	for _, c := range []struct {
		rel, fm string
		want    int
	}{
		{"sop.md", "", 0},                               // a plain note's task lines are a checklist
		{"sop.md", "---\ntodos: true\n---\n", 2},        // unless it says so
		{"sop.md", "---\ntitle: todos: true\n---\n", 0}, // a value is not the key
		{"work/todo.md", "", 2},                         // a todo.md holds todos by name
		{"work/todo.md", "---\ntodos: false\n---\n", 0}, // and can say otherwise
		{"work/todo.md", NewList[:len(NewList)-len("# Todo\n")], 2},
	} {
		if got := Parse(c.rel, []byte(c.fm+body)); len(got) != c.want {
			t.Errorf("%s with %q: %d todos, want %d", c.rel, c.fm, len(got), c.want)
		}
	}
}

func TestSetEnabled(t *testing.T) {
	v := newVault(t)
	for _, c := range []struct {
		name, rel, before string
		on                bool
		want              string
	}{
		{"a plain note gets frontmatter", "a.md", "# A\n\n- [ ] x\n", true, "---\ntodos: true\n---\n\n# A\n\n- [ ] x\n"},
		{"the key joins the keys there", "b.md", "---\ntitle: B\ntags: [x]\n---\n# B\n", true, "---\ntitle: B\ntags: [x]\ntodos: true\n---\n# B\n"},
		{"off takes the key out of a note", "c.md", "---\ntitle: C\ntodos: true\n---\n# C\n", false, "---\ntitle: C\n---\n# C\n"},
		{"off takes an emptied frontmatter out too", "e.md", "---\ntodos: true\n---\n\n# E\n", false, "# E\n"},
		{"off on a plain note without the key changes nothing", "d.md", "# D\n", false, "# D\n"},
		{"off on a todo.md says so", "todo.md", NewList, false, "---\ntodos: false\n---\n\n# Todo\n"},
		{"on replaces false in place", "work/todo.md", "---\ntodos: false\ntitle: W\n---\n", true, "---\ntodos: true\ntitle: W\n---\n"},
	} {
		write(t, v, c.rel, c.before)
		if err := SetEnabled(v, c.rel, c.on); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := read(t, v, c.rel); got != c.want {
			t.Errorf("%s:\n%q\nwant\n%q", c.name, got, c.want)
		}
		if Enabled(c.rel, []byte(read(t, v, c.rel))) != c.on {
			t.Errorf("%s: Enabled does not read back %v", c.name, c.on)
		}
	}
	if err := SetEnabled(v, "missing.md", true); err == nil {
		t.Error("a missing note gave no error")
	}
}

func TestAddToASectionAndAfterATodo(t *testing.T) {
	v := newVault(t)
	now := day("2026-10-27").Add(10 * time.Hour)
	write(t, v, "work/todo.md", "# Todo\n\n## Inbox\n\n- [ ] one\n\n### NA reimport ##\n\n- [ ] AMS\n- [ ] CAI\n\n- [ ] HOU\n  with a note\n- [x] PEJ\n\n## Later\n")

	// under a heading of any level, in any case, at the end of the section
	it, err := Add(v, Place{Folder: "work", Section: "na  Reimport"}, "SPL", "", now)
	if err != nil || it.Line != 15 || it.Section != "NA reimport" || it.Para != 1 {
		t.Fatalf("add to a section: %+v %v", it, err)
	}
	// a section that is missing is made, at the end
	if it, err = Add(v, Place{Folder: "work", Section: "## Decomm"}, "sv0251", "fri", now); err != nil || it.Section != "Decomm" || it.Para != 0 {
		t.Fatalf("add to a new section: %+v %v", it, err)
	}
	// after a todo: at the end of its paragraph, in its note
	items := Parse("work/todo.md", []byte(read(t, v, "work/todo.md")))
	var ams Item
	for _, i := range items {
		if i.Text == "AMS" {
			ams = i
		}
	}
	if it, err = Add(v, Place{After: &ams}, "CAL", "", now); err != nil || it.Line != 11 || it.Section != "NA reimport" || it.Para != 0 {
		t.Fatalf("add after a todo: %+v %v", it, err)
	}
	want := "# Todo\n\n## Inbox\n\n- [ ] one\n\n### NA reimport ##\n\n- [ ] AMS\n- [ ] CAI\n- [ ] CAL\n\n- [ ] HOU\n  with a note\n- [x] PEJ\n- [ ] SPL\n\n## Later\n\n## Decomm\n\n- [ ] sv0251 due:2026-10-30\n"
	if got := read(t, v, "work/todo.md"); got != want {
		t.Errorf("todo.md:\n%s\nwant:\n%s", got, want)
	}
	// the todo it goes after has to be as it was read
	if _, err = Add(v, Place{After: &Item{Path: "work/todo.md", Line: 9, Raw: "- [ ] gone", Text: "gone"}}, "x", "", now); err == nil {
		t.Error("added after a todo that is not there")
	}
}

func TestParagraphsAndGroups(t *testing.T) {
	items := Parse("work/shell/todo.md", []byte("# Todo\n\n## A\n- [ ] one\n- [ ] two\n\ntext\n\n- [ ] three due:2026-11-01\n\n```\n\n- [ ] no\n```\n- [ ] four started:2026-11-01\n## B\n\n- [ ] five\n"))
	var got []string
	for _, it := range items {
		got = append(got, fmt.Sprintf("%s %s %d %v", it.Text, it.Section, it.Para, it.Pinned()))
	}
	want := []string{"one A 0 false", "two A 0 false", "three A 1 true", "four A 2 true", "five B 0 false"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("parsed %q, want %q", got, want)
	}
	if g, f := items[0].Group(""), items[0].From(""); g != "work/shell · A" || f != "shell › A" {
		t.Errorf("group %q, from %q", g, f)
	}
	root, note := Item{Path: File, Section: "Inbox"}, Item{Path: "trips/2026-rome.md"}
	if g, f := root.Group(""), note.From("Rome"); g != "todo.md · Inbox" || f != "Rome" {
		t.Errorf("group %q, from %q", g, f)
	}
}

func TestNestedFences(t *testing.T) {
	doc := "````md\n```sh\nx\n```\n- [ ] in code\n````\n\n```sh\n```sh is no end\n- [ ] in code too\n```\n\n## Inbox\n\n- [ ] real\n"
	items := Parse(File, []byte(doc))
	if len(items) != 1 || items[0].Text != "real" {
		t.Errorf("todos = %+v", items)
	}
	in := "````\n```\n## Inbox\n```\n````\n\n## Inbox\n\n- [ ] a\n"
	if out, _ := addTo(File, []byte(in), Inbox, "- [ ] b"); string(out) != in+"- [ ] b\n" {
		t.Errorf("added:\n%s", out)
	}
}
