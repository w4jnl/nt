// Package todo reads and writes the todos in a notes repository (docs/format.md §12): GFM task
// list lines in any note, with due:, started: and done: dates. nt adds new ones to todo.md. The files are
// the truth: todos are read from them each time, and a change rewrites one line under the
// repository lock.
package todo

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/w4jnl/nt/internal/mdparse"
	"github.com/w4jnl/nt/internal/vault"
)

// File is the todo list's name: nt adds new todos to the end of the Inbox section of the one at
// the root, or of the one in a folder the person names.
const File = "todo.md"

// Item is one todo: a task list line in a note.
type Item struct {
	Path    string `json:"rel"`  // repository path of the note
	Line    int    `json:"line"` // 1-based
	Done    bool   `json:"done"`
	Text    string `json:"text"` // without the checkbox, due:, started: and done:
	Due     string `json:"due,omitempty"`
	Started string `json:"started,omitempty"` // the day work on it began: in progress while it is open
	DoneOn  string `json:"done_on,omitempty"`
	Section string `json:"section,omitempty"` // the heading above it
	Para    int    `json:"para,omitempty"`    // which paragraph of its section it is in, from 0: a blank line starts the next
	Raw     string `json:"-"`                 // the line as it is in the file
}

// Hash names the todo's line as it was read: the start of the SHA-256 of the line in the file.
// With path:line it names the todo also when lines above it came or went (docs/format.md §12).
func (it Item) Hash() string {
	sum := sha256.Sum256([]byte(it.Raw))
	return hex.EncodeToString(sum[:3])
}

// Name is the todo as a client names it to nt: path:line@hash.
func (it Item) Name() string { return fmt.Sprintf("%s:%d@%s", it.Path, it.Line, it.Hash()) }

var (
	// a list item whose text starts with a checkbox: "- [ ] text", "* [x] text", "1. [ ] text"
	taskRe    = regexp.MustCompile(`^(\s*(?:[-*+]|\d{1,9}[.)])[ \t]+)\[([ xX])\]([ \t].*)?$`)
	headingRe = regexp.MustCompile(`^#{1,6}[ \t]+(.+)$`)
	isoRe     = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	inlineDue = regexp.MustCompile(`(?:^|\s)due:(\S+)`)
	stamps    = map[string]*regexp.Regexp{}
)

func init() {
	for _, k := range []string{"due", "started", "done"} {
		stamps[k] = regexp.MustCompile(`(?:^|\s)` + k + `:(\d{4}-\d{2}-\d{2})\b`)
	}
}

// stamp is the date of key: in text, or "".
func stamp(text, key string) string {
	if m := stamps[key].FindStringSubmatch(text); m != nil {
		return m[1]
	}
	return ""
}

// unstamp takes every key:date out of text.
func unstamp(text, key string) string {
	return stamps[key].ReplaceAllString(text, "")
}

// IsTask reports a line that is a task, open or done: what a todo search finds, and a note
// search leaves out.
func IsTask(line string) bool { return taskRe.MatchString(line) }

// Parse reads the todos in the note at rel: a todo.md's task lines, or those of a note whose
// frontmatter says `todos: true`; any other note's are a checklist, not todos (docs/format.md
// §12). Lines in frontmatter and fenced code blocks are not todos, nor is a checkbox with no
// text.
func Parse(rel string, data []byte) []Item {
	var items []Item
	lines := strings.Split(string(data), "\n")
	on, start := enabled(rel, lines)
	if !on {
		return nil
	}
	var fence mdparse.Fence
	section := ""
	para, any, blank := 0, false, false // the paragraph in the section, whether it has a todo yet, a blank line since
	for i := start; i < len(lines); i++ {
		l := strings.TrimRight(lines[i], "\r")
		if fence.Code(l) {
			continue
		}
		if strings.TrimSpace(l) == "" {
			blank = true
			continue
		}
		if m := headingRe.FindStringSubmatch(l); m != nil {
			section = headingText(m[1])
			para, any, blank = 0, false, false
			continue
		}
		m := taskRe.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		if any && blank {
			para++
		}
		any, blank = true, false
		it := Item{Path: rel, Line: i + 1, Done: m[2] != " ", Raw: lines[i], Section: section, Para: para,
			Due: stamp(m[3], "due"), Started: stamp(m[3], "started"), DoneOn: stamp(m[3], "done")}
		it.Text = strings.TrimSpace(unstamp(unstamp(unstamp(m[3], "due"), "started"), "done"))
		if it.Text != "" {
			items = append(items, it)
		}
	}
	return items
}

// Collect reads the todos in every note of the repository. Hidden files and folders, the
// agents folder and conflict copies are left out.
func Collect(v *vault.Vault) []Item {
	agents := strings.Trim(v.Cfg.Folders.Agents, "/")
	var items []Item
	_ = filepath.WalkDir(v.Root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == v.Root {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if strings.HasPrefix(name, ".") || v.RelPath(p) == agents {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(name, ".") || !strings.HasSuffix(name, ".md") || strings.Contains(name, ".conflict-") {
			return nil
		}
		if b, err := os.ReadFile(p); err == nil {
			items = append(items, Parse(v.RelPath(p), b)...)
		}
		return nil
	})
	return items
}

// Sort puts open todos first: the ones in progress, then the rest by due date with the overdue
// ones first and the undated ones after; among undated ones the todo lists come first in file
// order (the root's, then the folders' by path), then other notes newest first. Done todos
// follow, the latest done first.
func Sort(items []Item) {
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		switch {
		case a.Done != b.Done:
			return !a.Done
		case a.Done && a.DoneOn != b.DoneOn:
			return a.DoneOn > b.DoneOn
		case !a.Done && a.InProgress() != b.InProgress():
			return a.InProgress()
		case !a.Done && (a.Due == "") != (b.Due == ""):
			return a.Due != ""
		case !a.Done && a.Due != b.Due:
			return a.Due < b.Due
		case a.Path != b.Path:
			if a.Path == File || b.Path == File {
				return a.Path == File
			}
			if la, lb := path.Base(a.Path) == File, path.Base(b.Path) == File; la || lb {
				if la && lb {
					return a.Path < b.Path
				}
				return la
			}
			return a.Path > b.Path
		}
		return a.Line < b.Line
	})
}

var weekdays = map[string]time.Weekday{
	"sun": time.Sunday, "sunday": time.Sunday, "mon": time.Monday, "monday": time.Monday,
	"tue": time.Tuesday, "tuesday": time.Tuesday, "wed": time.Wednesday, "wednesday": time.Wednesday,
	"thu": time.Thursday, "thursday": time.Thursday, "fri": time.Friday, "friday": time.Friday,
	"sat": time.Saturday, "saturday": time.Saturday,
}

var relRe = regexp.MustCompile(`^\+(\d{1,3})([dwm])$`)

// ParseWhen turns what a person types for a due date into YYYY-MM-DD, counting from today (a
// day as vault.Day gives it): a date, today, tomorrow, a weekday (the next one after today),
// +3d, +2w or +1m. "", none and - clear the date, which is "".
func ParseWhen(s string, today time.Time) (string, error) {
	w := strings.ToLower(strings.TrimSpace(s))
	day := func(t time.Time) (string, error) { return t.Format("2006-01-02"), nil }
	switch w {
	case "", "none", "-":
		return "", nil
	case "today":
		return day(today)
	case "tomorrow":
		return day(today.AddDate(0, 0, 1))
	}
	if wd, ok := weekdays[w]; ok {
		n := (int(wd) - int(today.Weekday()) + 7) % 7
		if n == 0 {
			n = 7
		}
		return day(today.AddDate(0, 0, n))
	}
	if m := relRe.FindStringSubmatch(w); m != nil {
		n, _ := strconv.Atoi(m[1])
		switch m[2] {
		case "d":
			return day(today.AddDate(0, 0, n))
		case "w":
			return day(today.AddDate(0, 0, 7*n))
		}
		return day(today.AddDate(0, n, 0))
	}
	if isoRe.MatchString(w) {
		if t, err := time.ParseInLocation("2006-01-02", w, today.Location()); err == nil {
			return day(t)
		}
	}
	return "", fmt.Errorf("%q is not a date: use YYYY-MM-DD, today, tomorrow, mon…sun, +3d, +2w, +1m or none", s)
}

// days is how many days date is after today: negative when it is before.
func days(date string, today time.Time) (int, bool) {
	t, err := time.ParseInLocation("2006-01-02", date, today.Location())
	if err != nil {
		return 0, false
	}
	return int(math.Round(t.Sub(today).Hours() / 24)), true
}

// When says when a due date is, in words: "2d late", today, tomorrow, a weekday within the
// week, else the date. late reports a date before today.
func When(due string, today time.Time) (word string, late bool) {
	n, ok := days(due, today)
	switch {
	case !ok:
		return due, false
	case n < 0:
		return strconv.Itoa(-n) + "d late", true
	case n == 0:
		return "today", false
	case n == 1:
		return "tomorrow", false
	case n < 7:
		t, _ := time.ParseInLocation("2006-01-02", due, today.Location())
		return strings.ToLower(t.Format("Mon")), false
	}
	return shortDate(due, today), false
}

// InProgress reports an open todo that work has begun on: started: with no done.
func (it Item) InProgress() bool { return !it.Done && it.Started != "" }

// Word says when the todo is due, or for a done one when it was done, in words; late reports
// an open todo whose due date has passed. A todo in progress with no due date says since when.
func (it Item) Word(today time.Time) (word string, late bool) {
	switch {
	case it.Done && it.DoneOn != "":
		return Ago(it.DoneOn, today), false
	case !it.Done && it.Due != "":
		return When(it.Due, today)
	case it.InProgress():
		return "since " + Ago(it.Started, today), false
	}
	return "", false
}

// Ago says when a todo was done, in words: today, yesterday, else the date.
func Ago(date string, today time.Time) string {
	n, ok := days(date, today)
	switch {
	case !ok:
		return date
	case n == 0:
		return "today"
	case n == -1:
		return "yesterday"
	}
	return shortDate(date, today)
}

func shortDate(date string, today time.Time) string {
	t, err := time.ParseInLocation("2006-01-02", date, today.Location())
	if err != nil {
		return date
	}
	if t.Year() == today.Year() {
		return strings.ToLower(t.Format("2 Jan"))
	}
	return strings.ToLower(t.Format("2 Jan 2006"))
}

// ListIn is the repository path of folder's todo list, folder/todo.md; "" is the root's. A
// hidden folder or the agents folder has none.
func ListIn(v *vault.Vault, folder string) (string, error) {
	folder = strings.Trim(path.Clean("/"+filepath.ToSlash(folder)), "/")
	if folder == "" {
		return File, nil
	}
	agents := strings.Trim(v.Cfg.Folders.Agents, "/")
	if folder == agents || strings.HasPrefix(folder, agents+"/") {
		return "", fmt.Errorf("%s: the agents folder holds reports, not todos", folder)
	}
	for _, part := range strings.Split(folder, "/") {
		if strings.HasPrefix(part, ".") {
			return "", fmt.Errorf("%s: a hidden folder holds no todos", folder)
		}
	}
	return folder + "/" + File, nil
}

// enabled says whether the note's task lines are todos, and where its body starts: a todo.md's
// are by its name, any note's when its frontmatter says `todos: true`, a todo.md's not when it
// says `todos: false`.
func enabled(rel string, lines []string) (on bool, start int) {
	on = path.Base(rel) == File
	if len(lines) > 0 && strings.TrimRight(lines[0], "\r") == "---" {
		for i := 1; i < len(lines); i++ {
			l := strings.TrimRight(lines[i], "\r")
			if l == "---" || l == "..." {
				start = i + 1
				break
			}
			if k, val, ok := strings.Cut(l, ":"); ok && strings.TrimSpace(k) == "todos" {
				on = strings.TrimSpace(val) == "true"
			}
		}
	}
	return on, start
}

// Enabled reports whether the note's task lines are todos (docs/format.md §12).
func Enabled(rel string, data []byte) bool {
	on, _ := enabled(rel, strings.Split(string(data), "\n"))
	return on
}

// SetEnabled makes the note's task lines todos (on), or a checklist, by its frontmatter: on
// writes `todos: true`; off writes `todos: false` in a todo.md and takes the key out of any
// other note, whose task lines are a checklist by default. The other keys stay as they are;
// a note with no frontmatter gets one when a key is needed.
func SetEnabled(v *vault.Vault, rel string, on bool) error {
	return v.Update(rel, func(old []byte) ([]byte, error) {
		if old == nil {
			return nil, fmt.Errorf("%s: no such note", rel)
		}
		lines := strings.Split(string(old), "\n")
		want := ""
		if on {
			want = "todos: true"
		} else if path.Base(rel) == File {
			want = "todos: false"
		}
		end := -1 // the closing line of the frontmatter
		if len(lines) > 0 && strings.TrimRight(lines[0], "\r") == "---" {
			for i := 1; i < len(lines); i++ {
				if l := strings.TrimRight(lines[i], "\r"); l == "---" || l == "..." {
					end = i
					break
				}
			}
		}
		if end < 0 {
			if want == "" {
				return old, nil
			}
			return []byte("---\n" + want + "\n---\n\n" + string(old)), nil
		}
		var out []string
		placed := false
		for i, l := range lines {
			if i > 0 && i < end {
				if k, _, ok := strings.Cut(l, ":"); ok && strings.TrimSpace(k) == "todos" {
					if want != "" && !placed {
						out = append(out, want)
						placed = true
					}
					continue
				}
			}
			if i == end && want != "" && !placed {
				out = append(out, want)
				placed = true
			}
			out = append(out, l)
		}
		if closing := end - (len(lines) - len(out)); closing == 1 { // nothing left between the fences
			out = out[closing+1:]
			if len(out) > 0 && strings.TrimSpace(out[0]) == "" {
				out = out[1:]
			}
		}
		return []byte(strings.Join(out, "\n")), nil
	})
}

// NewList is a todo.md as nt starts one: its frontmatter says the file holds todos, then the
// title; Inbox follows with the first todo.
const NewList = "---\ntodos: true\n---\n\n# Todo\n"

// Place is where a new todo goes: the end of a section of a folder's todo.md, or the end of the
// paragraph another todo is in.
type Place struct {
	Folder  string // whose todo.md: "" is the root's
	Section string // the heading it goes under, made when missing: "" is Inbox
	After   *Item  // a todo: the new one ends its paragraph, in its note; Folder and Section are not read
}

// Inbox is the section a new todo goes to when none is named.
const Inbox = "Inbox"

// Add puts "- [ ] text", with " due:YYYY-MM-DD" when due is set, at the place: the end of the
// section of the folder's todo.md, making the file or the section when it is missing, or the
// end of the paragraph a todo is in. A due:<word> in the text counts as due when due is empty.
// It returns the todo as written.
func Add(v *vault.Vault, at Place, text, due string, now time.Time) (Item, error) {
	text = strings.Join(strings.Fields(text), " ")
	if m := inlineDue.FindStringSubmatch(text); m != nil && due == "" {
		due = m[1]
	}
	text = strings.TrimSpace(inlineDue.ReplaceAllString(text, ""))
	if text == "" {
		return Item{}, errors.New("nothing to add: give the todo's text")
	}
	date, err := ParseWhen(due, v.Day(now))
	if err != nil {
		return Item{}, err
	}
	line := "- [ ] " + text
	if date != "" {
		line += " due:" + date
	}
	var list string
	n := 0
	if at.After != nil {
		list = at.After.Path
		_, err = rewrite(v, *at.After, func(lines []string, i int) []string {
			line = at.After.Raw[:len(at.After.Raw)-len(strings.TrimLeft(at.After.Raw, " \t"))] + line
			end := i
			for end+1 < len(lines) && strings.TrimSpace(lines[end+1]) != "" && !headingRe.MatchString(lines[end+1]) {
				end++
			}
			n = end + 2
			return append(lines[:end+1], append([]string{line}, lines[end+1:]...)...)
		})
	} else {
		section := strings.TrimSpace(strings.TrimLeft(strings.Join(strings.Fields(at.Section), " "), "# "))
		if section == "" {
			section = Inbox
		}
		if list, err = ListIn(v, at.Folder); err != nil {
			return Item{}, err
		}
		err = v.Update(list, func(old []byte) ([]byte, error) {
			if old == nil {
				old = []byte(NewList)
			}
			var doc []byte
			doc, n = addTo(list, old, section, line)
			return doc, nil
		})
	}
	if err != nil {
		return Item{}, err
	}
	if b, err := os.ReadFile(v.Abs(list)); err == nil {
		for _, it := range Parse(list, b) {
			if it.Line == n {
				return it, nil
			}
		}
	}
	return Item{Path: list, Line: n, Text: text, Due: date, Raw: line}, nil
}

// headingText is a heading's text as a section is named: without closing #s.
func headingText(s string) string {
	return strings.TrimSpace(strings.TrimRight(strings.TrimSpace(s), "#"))
}

// addTo puts line at the end of the section named in the note at rel: under the first heading
// with that name, of any level and in any case, after its last line that is not blank and
// before the next heading. A missing section is added at the end as "## name". It returns the
// note and the line's 1-based number.
func addTo(rel string, doc []byte, section, line string) ([]byte, int) {
	lines := strings.Split(string(doc), "\n")
	_, start := enabled(rel, lines)
	head, end := -1, len(lines)
	var fence mdparse.Fence
	for i := start; i < len(lines); i++ {
		if fence.Code(lines[i]) {
			continue
		}
		m := headingRe.FindStringSubmatch(strings.TrimRight(lines[i], "\r"))
		if m == nil {
			continue
		}
		if head >= 0 {
			end = i
			break
		}
		if strings.EqualFold(headingText(m[1]), section) {
			head = i
		}
	}
	if head < 0 {
		s := strings.TrimRight(string(doc), "\n")
		if s != "" {
			s += "\n\n"
		}
		s += "## " + section + "\n\n"
		return []byte(s + line + "\n"), strings.Count(s, "\n") + 1
	}
	last := head
	for i := head + 1; i < end; i++ {
		if strings.TrimSpace(lines[i]) != "" {
			last = i
		}
	}
	out := append([]string{}, lines[:last+1]...)
	if last == head {
		out = append(out, "")
	}
	at := len(out) + 1
	out = append(out, line, "")
	if end < len(lines) {
		out = append(out, lines[end:]...)
	}
	return []byte(strings.Join(out, "\n")), at
}

// Pinned says a todo is listed above the lists: open, and due some day or in progress. The
// other open ones are listed under their list and section, as they are in the file.
func (it Item) Pinned() bool { return !it.Done && (it.Due != "" || it.Started != "") }

// IsList says the todo is in a todo.md, where nt adds new ones.
func (it Item) IsList() bool { return path.Base(it.Path) == File }

// Group names the list and section a todo is under: "work/shell · NA reimport" for one in
// work/shell/todo.md, "todo.md · Inbox" for the root's; note is what to call a note that is no
// todo.md ("" its path).
func (it Item) Group(note string) string {
	name := it.Path
	switch {
	case it.Path == File:
	case it.IsList():
		name = path.Dir(it.Path)
	case note != "":
		name = note
	}
	if it.Section == "" || it.Section == name { // a note's todos under its title
		return name
	}
	return name + " · " + it.Section
}

// From names where a pinned todo is, short: "storscan › NA reimport" for one in
// work/shell/storscan/todo.md; note as in Group.
func (it Item) From(note string) string {
	name := it.Path
	switch {
	case it.Path == File:
	case it.IsList():
		name = path.Base(path.Dir(it.Path))
	case note != "":
		name = note
	}
	if it.Section == "" || it.Section == name { // a note's todos under its title
		return name
	}
	return name + " › " + it.Section
}

// SameGroup says two todos are in one note and under one heading.
func (it Item) SameGroup(o Item) bool { return it.Path == o.Path && it.Section == o.Section }

// Check marks the todo done on day, adding done:YYYY-MM-DD. A started: date stays, so the line
// says when the work began and when it ended.
func Check(v *vault.Vault, it Item, day time.Time) (Item, error) {
	return change(v, it, func(l string) string {
		return restamp(box(l, "x"), "done", day.Format("2006-01-02"))
	})
}

// Uncheck opens the todo again, taking its done: date away; one that was started is in
// progress again.
func Uncheck(v *vault.Vault, it Item) (Item, error) {
	return change(v, it, func(l string) string { return restamp(box(l, " "), "done", "") })
}

// Start marks the todo in progress from day, adding started:YYYY-MM-DD; a done one opens again.
func Start(v *vault.Vault, it Item, day time.Time) (Item, error) {
	return change(v, it, func(l string) string {
		return keepLast(restamp(box(l, " "), "done", ""), func(l string) string {
			return restamp(l, "started", day.Format("2006-01-02"))
		})
	})
}

// Stop takes the todo's started: date away: it is open, not in progress.
func Stop(v *vault.Vault, it Item) (Item, error) {
	return change(v, it, func(l string) string { return restamp(l, "started", "") })
}

// SetDue sets the todo's due date, YYYY-MM-DD, or with "" takes it away. started: and done:
// stay after it.
func SetDue(v *vault.Vault, it Item, date string) (Item, error) {
	return change(v, it, func(l string) string {
		return keepLast(l, func(l string) string { return restamp(l, "due", date) })
	})
}

// keepLast applies f to the line with its started: and done: stamps taken off, then puts them
// back at its end in that order, so the stamps read due, started, done.
func keepLast(l string, f func(string) string) string {
	started, done := stamp(l, "started"), stamp(l, "done")
	l = f(restamp(restamp(l, "started", ""), "done", ""))
	if started != "" {
		l = restamp(l, "started", started)
	}
	if done != "" {
		l = restamp(l, "done", done)
	}
	return l
}

// Remove deletes the todo's line.
func Remove(v *vault.Vault, it Item) error {
	_, err := rewrite(v, it, func(lines []string, i int) []string {
		return append(lines[:i:i], lines[i+1:]...)
	})
	return err
}

// box puts mark (" " or "x") in the line's checkbox.
func box(line, mark string) string {
	m := taskRe.FindStringSubmatchIndex(strings.TrimRight(line, "\r"))
	if m == nil {
		return line
	}
	return line[:m[4]] + mark + line[m[5]:]
}

// restamp takes key:date out of the line and, when date is set, puts key:date at its end.
func restamp(line, key, date string) string {
	cr := strings.HasSuffix(line, "\r")
	l := strings.TrimRight(unstamp(strings.TrimSuffix(line, "\r"), key), " \t")
	if date != "" {
		l += " " + key + ":" + date
	}
	if cr {
		l += "\r"
	}
	return l
}

func change(v *vault.Vault, it Item, edit func(string) string) (Item, error) {
	var out Item
	at, err := rewrite(v, it, func(lines []string, i int) []string {
		lines[i] = edit(lines[i])
		return lines
	})
	if err != nil {
		return Item{}, err
	}
	if b, err := os.ReadFile(v.Abs(it.Path)); err == nil {
		for _, n := range Parse(it.Path, b) {
			if n.Line == at {
				out = n
			}
		}
	}
	return out, nil
}

// rewrite finds the todo's line in its file under the lock, where it was or, when the file
// changed around it, the one line equal to it, and replaces the file's lines with fn's. It
// returns the line's 1-based number.
func rewrite(v *vault.Vault, it Item, fn func(lines []string, i int) []string) (int, error) {
	at := 0
	err := v.Update(it.Path, func(old []byte) ([]byte, error) {
		lines := strings.Split(string(old), "\n")
		i := it.Line - 1
		if i < 0 || i >= len(lines) || lines[i] != it.Raw {
			i = -1
			for j, l := range lines {
				if l == it.Raw {
					if i >= 0 {
						i = -1
						break
					}
					i = j
				}
			}
		}
		if old == nil || i < 0 {
			return nil, fmt.Errorf("%s: the todo %q changed since it was read; read the todos again", it.Path, it.Text)
		}
		at = i + 1
		return []byte(strings.Join(fn(lines, i), "\n")), nil
	})
	return at, err
}
