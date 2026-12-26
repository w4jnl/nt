package ops

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/w4jnl/nt/internal/todo"
	"github.com/w4jnl/nt/internal/vault"
)

func TestMatchTodo(t *testing.T) {
	items := []todo.Item{
		{Path: "todo.md", Line: 5, Text: "Renew passport"},
		{Path: "todo.md", Line: 6, Text: "Pay", Done: true},
		{Path: "work/a.md", Line: 3, Text: "Pay the invoice"},
		{Path: "work/a.md", Line: 4, Text: "Pay the plumber"},
		{Path: "work/a.md", Line: 7, Text: "Pay"},
	}
	open := func(it todo.Item) bool { return !it.Done }
	done := func(it todo.Item) bool { return it.Done }
	for _, tc := range []struct {
		match string
		want  func(todo.Item) bool
		at    string // path:line, or the start of the error
	}{
		{"passport", open, "todo.md:5"},
		{"PAY THE INVOICE", open, "work/a.md:3"},
		{"todo.md:6", open, "todo.md:6"}, // path:line names any todo
		{"pay", open, "work/a.md:7"},     // three hold it, one is it
		{"pay", done, "todo.md:6"},
		{"pay the", open, "2 todos match"},
		{"rent", open, "no todo matches"},
		{"", open, "name the todo"},
		{"x.md:9", open, "no todo at x.md:9"},
	} {
		it, err := MatchTodo(items, tc.match, tc.want)
		got := it.Path + ":" + strconv.Itoa(it.Line)
		if err != nil {
			got = err.Error()
		}
		if !strings.HasPrefix(got, tc.at) {
			t.Errorf("MatchTodo(%q) = %q, want %q", tc.match, got, tc.at)
		}
	}
}

// TestChangeTodoByNameAndHash: a todo named as a list gave it is that todo or none, whatever
// happened to the lines above it since (docs/format.md §12).
func TestChangeTodoByNameAndHash(t *testing.T) {
	const list = "- [ ] old A\n- [ ] old B\n- [ ] KEEP rent\n- [ ] KEEP passport\n"
	for _, tc := range []struct {
		name    string
		now     string // the file when the changes come
		kind    string
		lines   []int // the todos, by their line in list
		bare    bool  // named as a person types them, without the hash
		want    string
		refused bool
	}{
		{"two removed from one list", list, "rm", []int{1, 2}, false, "- [ ] KEEP rent\n- [ ] KEEP passport\n", false},
		{"a line came in above", "- [ ] new\n" + list, "done", []int{1}, false, "- [ ] new\n- [x] old A done:2026-10-28\n", false},
		{"it changed", strings.Replace(list, "old A", "old A due:2026-11-01", 1), "rm", []int{1}, false, "old A due:2026-11-01\n- [ ] old B", true},
		{"it is there twice elsewhere", "- [ ] x\n- [ ] y\n- [ ] old A\n- [ ] old A\n", "rm", []int{1}, false, "- [ ] x\n- [ ] y\n- [ ] old A\n- [ ] old A\n", true},
		{"typed", list, "rm", []int{2}, true, "- [ ] old A\n- [ ] KEEP rent\n", false},
	} {
		root := t.TempDir()
		if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		v, err := vault.Open(root, "mbp")
		if err != nil {
			t.Fatal(err)
		}
		v.Now = func() time.Time { return time.Date(2026, 10, 28, 12, 0, 0, 0, time.Local) }
		read := todo.Parse(todo.File, []byte(list))
		if err := os.WriteFile(v.Abs(todo.File), []byte(tc.now), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, n := range tc.lines {
			got := TodoOf(v, read[n-1])
			name := got.Rel + ":" + strconv.Itoa(got.Line)
			if !tc.bare {
				name += "@" + got.Hash
			}
			if _, err := ChangeTodo(v, tc.kind, name, ""); (err != nil) != tc.refused {
				t.Errorf("%s: %v", tc.name, err)
			}
		}
		if b, _ := os.ReadFile(v.Abs(todo.File)); !strings.Contains(string(b), tc.want) {
			t.Errorf("%s:\n%s\nwant\n%s", tc.name, b, tc.want)
		}
	}
}

func TestAddTodoTakesOnlyFoldersNtMakes(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{".git", "Old Name", "daily"} {
		if err := os.Mkdir(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	v, err := vault.Open(root, "mbp")
	if err != nil {
		t.Fatal(err)
	}
	for folder, want := range map[string]string{"": "todo.md", "My New Folder": "my-new-folder/todo.md", "Old Name": "Old Name/todo.md",
		"daily": "", "weekly/2026": "", "agents": "", "../x": ""} {
		it, err := AddTodo(v, folder, "", "", "x", "")
		if it.Path != want || (err != nil) != (want == "") {
			t.Errorf("in %q: %q, %v; want %q", folder, it.Path, err, want)
		}
	}
}

func TestTodoJSONSaysWhen(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	v, err := vault.Open(root, "mbp")
	if err != nil {
		t.Fatal(err)
	}
	v.Now = func() time.Time { return time.Date(2026, 10, 28, 12, 0, 0, 0, time.Local) } // a Wednesday
	for _, tc := range []struct {
		it   todo.Item
		when string
		late bool
	}{
		{todo.Item{Text: "UPS battery", Due: "2026-10-26"}, "2d late", true},
		{todo.Item{Text: "Domain", Due: "2026-10-30"}, "fri", false},
		{todo.Item{Text: "Cables"}, "", false},
		{todo.Item{Text: "Router", Done: true, DoneOn: "2026-10-27"}, "yesterday", false},
	} {
		got := TodoOf(v, tc.it)
		if got.When != tc.when || got.Late != tc.late {
			t.Errorf("%s: when %q late %v, want %q %v", tc.it.Text, got.When, got.Late, tc.when, tc.late)
		}
	}
}

// TestRemoveTakesWhatOnlyTheNoteUses: a note goes with the images no other note names and its
// line in the journal of its day, the links from other notes are counted, and a folder goes only
// when it is empty.
// An image's conflict copy can be deleted, which ends the conflict; the image itself cannot.
func TestRemoveAnImagesConflictCopy(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{".git", "lab/assets"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	image, copied := "lab/assets/rack.png", "lab/assets/rack.conflict-b-20261226T094100.png"
	for _, p := range []string{image, copied} {
		if err := os.WriteFile(filepath.Join(root, p), []byte("png"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	v, err := vault.Open(root, "mbp")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Remove(v, image, false); err == nil {
		t.Error("an image was deleted as a note")
	}
	if _, err := Remove(v, copied, true); err != nil || !isFile(filepath.Join(root, copied)) {
		t.Errorf("dry run: %v", err)
	}
	if _, err := Remove(v, copied, false); err != nil || isFile(filepath.Join(root, copied)) || !isFile(filepath.Join(root, image)) {
		t.Errorf("remove: %v", err)
	}
}

func TestRemoveTakesWhatOnlyTheNoteUses(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"homelab/2026-10-21-nas.md":            "# NAS\n\n![rack](assets/2026-10-21-rack.png)\n![shared](assets/2026-10-21-shared.png)\n",
		"homelab/assets/2026-10-21-rack.png":   "png",
		"homelab/assets/2026-10-21-shared.png": "png",
		"homelab/2026-10-22-backups.md":        "# Backups\n\nSee [the NAS](2026-10-21-nas.md).\n![shared](assets/2026-10-21-shared.png)\n",
		"daily/2026/2026-10-21.md":             "# Day\n\n## Notes\n\n- [NAS](../../homelab/2026-10-21-nas.md)\n",
		"empty/.gitkeep":                       "",
	}
	for p, body := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, p), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	v, err := vault.Open(root, "mbp")
	if err != nil {
		t.Fatal(err)
	}
	dry, err := Remove(v, "homelab/2026-10-21-nas.md", true)
	if err != nil {
		t.Fatal(err)
	}
	if dry.Title != "NAS" || dry.Links != 1 || strings.Join(dry.Images, ",") != "homelab/assets/2026-10-21-rack.png" {
		t.Errorf("dry run: %+v", dry)
	}
	if _, err := os.Stat(filepath.Join(root, "homelab/2026-10-21-nas.md")); err != nil {
		t.Fatal("a dry run deleted the note")
	}
	if _, err := Remove(v, "homelab/2026-10-21-nas.md", false); err != nil {
		t.Fatal(err)
	}
	for p, gone := range map[string]bool{"homelab/2026-10-21-nas.md": true, "homelab/assets/2026-10-21-rack.png": true, "homelab/assets/2026-10-21-shared.png": false} {
		if _, err := os.Stat(filepath.Join(root, p)); (err != nil) != gone {
			t.Errorf("%s: gone %v, want %v", p, err != nil, gone)
		}
	}
	if j, _ := os.ReadFile(filepath.Join(root, "daily/2026/2026-10-21.md")); strings.Contains(string(j), "nas.md") {
		t.Errorf("the journal keeps the note's line:\n%s", j)
	}
	if _, err := Remove(v, "homelab", false); err == nil || !strings.Contains(err.Error(), "is not empty") {
		t.Errorf("a folder with notes: %v", err)
	}
	if r, err := Remove(v, "empty", false); err != nil || !r.Folder {
		t.Errorf("an empty folder: %+v %v", r, err)
	}
	if _, err := Remove(v, "nothing/here.md", false); err == nil {
		t.Error("a path that is not there")
	}
}

func TestSaveFileOutsideTheRepository(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	v, err := vault.Open(root, "mbp")
	if err != nil {
		t.Fatal(err)
	}
	v.Now = func() time.Time { return time.Date(2026, 11, 6, 21, 30, 0, 0, time.UTC) }
	out := t.TempDir()
	file := filepath.Join(out, "README.md")
	read := func() string { b, _ := os.ReadFile(file); return string(b) }

	r, err := EditorSave(v, file, []byte("# Hi\n"), "", false, false)
	if err == nil || !strings.Contains(err.Error(), "not in the notes repository") {
		t.Fatalf("without --outside: %+v %v", r, err)
	}
	if r, err = EditorSave(v, file, []byte("# Hi\n"), "", false, true); err != nil || !r.Saved || read() != "# Hi\n" {
		t.Fatalf("a new file: %+v %v %q", r, err, read())
	}
	base := r.Sha
	if r, err = EditorSave(v, file, []byte("# Hi\n\nMore.\n"), base, false, true); err != nil || !r.Saved || read() != "# Hi\n\nMore.\n" {
		t.Fatalf("a change on the base: %+v %v", r, err)
	}
	if err := os.WriteFile(file, []byte("# Hi\n\nTheirs.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err = EditorSave(v, file, []byte("# Hi\n\nMine.\n"), base, false, true)
	if err != nil || r.Saved || r.Text == nil || *r.Text != "# Hi\n\nTheirs.\n" || read() != "# Hi\n\nTheirs.\n" {
		t.Fatalf("another writer: %+v %v", r, err)
	}
	r, err = EditorSave(v, file, []byte("# Hi\n\nMine.\n"), base, true, true)
	if err != nil || !r.Saved || read() != "# Hi\n\nMine.\n" || r.Copy != filepath.Join(out, "README.conflict-mbp-20261106T213000.md") {
		t.Fatalf("kept: %+v %v", r, err)
	}
	if b, _ := os.ReadFile(r.Copy); string(b) != "# Hi\n\nTheirs.\n" {
		t.Errorf("the copy: %q", b)
	}
	if _, err := SaveFile(v, filepath.Join(out, "a.txt"), nil, "", false); err == nil {
		t.Error("a .txt is not a markdown file")
	}
	if _, err := EditorSave(v, filepath.Join(root, "x.md"), nil, "", false, true); err != nil || !isFile(filepath.Join(root, "x.md")) {
		t.Errorf("a repository note with --outside is still a note: %v", err)
	}
}
