package tui

import (
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/w4jnl/nt/internal/search"
)

func screen(b *browser) []string { return strings.Split(ansi.Strip(b.View().Content), "\n") }

// ctrl+f with the note in focus searches it, as it does from the list; it does not page.
func TestCtrlFInTheNoteSearches(t *testing.T) {
	b := testBrowser(t, 200, t.TempDir())
	b.focus = onPreview
	b.Update(tea.KeyPressMsg{Code: 'f', Mod: tea.ModCtrl})
	if b.inputKind == "" {
		t.Error("ctrl+f with the note in focus opens no search")
	}
}

// Enter before a search's rows are there opens the first of them when they come, not nothing,
// and never a row of an earlier query.
func TestEnterBeforeTheRowsCome(t *testing.T) {
	enter := tea.KeyPressMsg{Code: tea.KeyEnter}
	rows := func(b *browser, query string, paths ...string) {
		msg := searchMsg{seq: b.searchSeq, query: query}
		for i, p := range paths {
			msg.matches = append(msg.matches, search.Match{Path: p, Line: i + 1, Text: "zebra"})
		}
		b.searched(msg)
	}
	b := testBrowser(t, 200, t.TempDir())
	press(b, "/zebra")
	b.Update(enter)
	if b.inputKind != "search" {
		t.Fatal("enter before the rows came closes the search")
	}
	rows(b, "zebra", "tech/2026-10-20-a.md")
	if b.inputKind != "" || b.showing != "tech/2026-10-20-a.md" {
		t.Errorf("the first row is not opened when it comes: %q, showing %s", b.inputKind, b.showing)
	}

	b = testBrowser(t, 200, t.TempDir())
	press(b, "/zeb")
	rows(b, "zeb", "tech/2026-10-21-b.md")
	press(b, "ra")
	b.Update(enter)
	rows(b, "zebra", "tech/2026-10-20-a.md")
	if b.showing != "tech/2026-10-20-a.md" {
		t.Errorf("enter opened a row of the earlier query: %s", b.showing)
	}

	b = testBrowser(t, 200, t.TempDir())
	press(b, "/nothing")
	b.Update(enter)
	rows(b, "nothing")
	if b.inputKind != "search" || b.pick == nil {
		t.Error("a search that finds nothing closes without a word")
	}
}

func TestSearchSaysItsCap(t *testing.T) {
	b := testBrowser(t, 200, t.TempDir())
	press(b, "/x")
	for _, tc := range []struct {
		n    int
		want string
	}{{maxHits, "search · 500 lines"}, {maxHits + 1, "search · the first 500 lines"}} {
		b.searched(searchMsg{seq: b.searchSeq, query: "x", matches: make([]search.Match, tc.n)})
		if b.pick.title != tc.want || len(b.pick.items) != maxHits {
			t.Errorf("%d matches: %q with %d rows, want %q", tc.n, b.pick.title, len(b.pick.items), tc.want)
		}
	}
}

// The day after the clock changes is 23 hours long, and yesterday all the same.
func TestDayWordOverTheClockChange(t *testing.T) {
	ams, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		t.Skip(err)
	}
	for _, tc := range []struct{ today, date, want string }{
		{"2027-03-29", "2027-03-28", "yesterday"},
		{"2027-03-29", "2027-03-29", "today"},
		{"2026-10-26", "2026-10-25", "yesterday"},
	} {
		today, _ := time.ParseInLocation("2006-01-02", tc.today, ams)
		if got := dayWord(tc.date, today); got != tc.want {
			t.Errorf("%s on %s is %q, want %q", tc.date, tc.today, got, tc.want)
		}
	}
}

// Without the OS's opener, as on a server, a link is copied and nothing claims it opened.
func TestNoOpener(t *testing.T) {
	was := opener
	opener = func() []string { return []string{"nt-no-such-opener"} }
	defer func() { opener = was }()
	t.Setenv("PATH", t.TempDir()) // no clipboard program either: the test leaves the person's alone
	const want = "nt-no-such-opener is not installed: copied https://example.com"

	b := testBrowser(t, 200, t.TempDir())
	if cmd := b.follow("https://example.com"); cmd == nil || b.msg != want || !b.alert {
		t.Errorf("the browser says %q", b.msg)
	}
	m, _ := testViewer(t)
	if cmd := m.follow("https://example.com"); cmd == nil || m.message != want {
		t.Errorf("the viewer says %q", m.message)
	}
	b.o.Machine.ImageViewer = "nt-no-such-viewer"
	b.openPicture("x.png")
	if !strings.HasPrefix(b.msg, "nt-no-such-viewer is not installed: ") {
		t.Errorf("a missing image viewer: %q", b.msg)
	}
}

// Work off the screen's thread reads its own copy of the config.
func TestFrozenConfig(t *testing.T) {
	b := testBrowser(t, 200, t.TempDir())
	v := b.frozen()
	b.v.Cfg.Folders.Daily = "journal"
	if v == b.v || v.Cfg.Folders.Daily == "journal" {
		t.Error("a change in the settings reaches work already running")
	}
}

// The help shows every key at any size: whole, or scrolled; and never cut at the pane's edge.
func TestHelpScrolls(t *testing.T) {
	for _, size := range [][2]int{{200, 60}, {120, 30}, {80, 24}, {60, 20}} {
		b := testBrowser(t, 200, t.TempDir())
		b.Update(tea.WindowSizeMsg{Width: 400, Height: 200})
		all := map[string]bool{}
		words := func() {
			for _, l := range screen(b) {
				for _, w := range strings.Fields(l) {
					all[w] = true
				}
			}
		}
		press(b, "?")
		words()
		want := all
		all = map[string]bool{}
		b.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		for range 200 {
			words()
			at := b.helpTop
			press(b, "j")
			b.View()
			if !b.help {
				t.Fatal("j closes the help")
			}
			if b.helpTop == at {
				break
			}
		}
		if got := len(screen(b)); got != size[1] {
			t.Errorf("%v: %d rows with the help", size, got)
		}
		help := strings.Fields(ansi.Strip(b.helpText(400, 200)))
		for _, w := range help {
			if want[w] && !all[w] {
				t.Errorf("%v: the help never shows %q", size, w)
			}
		}
		run(b, tea.KeyPressMsg{Code: tea.KeyEscape})
		if b.help {
			t.Error("esc does not close the help")
		}
	}
	b := testBrowser(t, 80, t.TempDir())
	press(b, "?")
	press(b, "/") // any other key closes it and does what it does
	if b.help || b.inputKind != "search" {
		t.Errorf("/ over the help: help %v, input %q", b.help, b.inputKind)
	}
}

// On a narrow screen what has the keys is what is shown, also when the screen shrinks.
func TestNarrowShowsWhatHasTheKeys(t *testing.T) {
	b := testBrowser(t, 200, t.TempDir())
	b.focus = onPreview
	b.Update(tea.WindowSizeMsg{Width: 60, Height: 20})
	if !b.full {
		t.Error("the note has the keys and the list is on screen")
	}
	b.Update(tea.WindowSizeMsg{Width: 200, Height: 30})
	if b.full {
		t.Error("the list stays away on a wide screen")
	}
	b.focus = onList
	b.Update(tea.WindowSizeMsg{Width: 60, Height: 20})
	if b.full {
		t.Error("the list has the keys and the note is on screen")
	}

	b = testBrowser(t, 60, t.TempDir()) // a todo opened from the todos shows its note
	if err := os.WriteFile(b.v.Abs("todo.md"), []byte("# Todo\n\n- [ ] Call the plumber\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(b, tea.KeyPressMsg{Code: 'x', Text: "x"})
	if b.tv == nil || b.tv.selected() == nil {
		t.Fatal("x opens no todos")
	}
	run(b, tea.KeyPressMsg{Code: tea.KeyEnter})
	if b.showing != "todo.md" || b.focus != onPreview || !b.full {
		t.Errorf("enter on a todo: showing %s, focus %v, full %v", b.showing, b.focus, b.full)
	}
}

func TestNarrowFooterAtTheBottom(t *testing.T) {
	b := testBrowser(t, 60, t.TempDir())
	b.Update(tea.WindowSizeMsg{Width: 60, Height: 20})
	rows := screen(b)
	if len(rows) != 20 || !strings.Contains(rows[19], "a add") {
		t.Errorf("%d rows, the last %q", len(rows), rows[len(rows)-1])
	}
}

// What a note or a file's name holds cannot name the window or drive the terminal.
func TestWindowTitleIsClean(t *testing.T) {
	m, _ := testViewer(t)
	m.p.title = "x\x1b]0;PWNED\ay"
	if v := m.View(); v.WindowTitle != "nt · xy" {
		t.Errorf("the window title is %q", v.WindowTitle)
	}
	m.p.raw = []byte("a\x1b]52;c;eA==\ab\n")
	if got := m.p.plain(); strings.TrimSpace(ansi.Strip(got)) != "ab" || strings.Contains(got, "\x1b]") {
		t.Errorf("text as written goes out as %q", got)
	}
}
