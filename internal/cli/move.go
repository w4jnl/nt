package cli

import (
	"errors"
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/w4jnl/nt/internal/config"
	"github.com/w4jnl/nt/internal/move"
	"github.com/w4jnl/nt/internal/ops"
)

// nt mv <note|folder> <to> [--dry-run] [--json]: move a note or a folder; the links to it and in
// it keep working (docs/format.md §13).
func runMv(args []string) int {
	rest, asJSON := takeBool(args, "--json")
	if asJSON {
		return answer("mv", args, nil)
	}
	rest, dry := takeBool(rest, "--dry-run")
	pos, err := positional("mv", rest)
	if err != nil {
		return fail(err)
	}
	if len(pos) != 2 {
		return fail(errors.New("mv: use nt mv <note|folder> <to>; a to ending in / is a folder to move it into"))
	}
	v, m, err := openVault()
	if err != nil {
		return fail(err)
	}
	p, err := move.Move(v, ops.Source(v, pos[0]), pos[1], dry)
	if err != nil {
		return fail(fmt.Errorf("mv: %w", err))
	}
	return printPlan(m, p)
}

// nt rename <note|folder> <title|name> [--dry-run] [--json]: a note's new title, with the file
// name that goes with it; a folder's new name.
func runRename(args []string) int {
	rest, asJSON := takeBool(args, "--json")
	if asJSON {
		return answer("rename", args, nil)
	}
	rest, dry := takeBool(rest, "--dry-run")
	pos, err := positional("rename", rest)
	if err != nil {
		return fail(err)
	}
	if len(pos) < 2 {
		return fail(errors.New(`rename: use nt rename <note> "new title", or nt rename <folder> <new name>`))
	}
	v, m, err := openVault()
	if err != nil {
		return fail(err)
	}
	p, err := move.Rename(v, ops.Source(v, pos[0]), strings.Join(pos[1:], " "), dry)
	if err != nil {
		return fail(fmt.Errorf("rename: %w", err))
	}
	return printPlan(m, p)
}

// nt mkdir <folder> [--json]: a new folder, which git keeps while it is empty.
func runMkdir(args []string) int {
	rest, asJSON := takeBool(args, "--json")
	if asJSON {
		return answer("mkdir", args, nil)
	}
	pos, err := positional("mkdir", rest)
	if err != nil {
		return fail(err)
	}
	if len(pos) != 1 {
		return fail(errors.New("mkdir: use nt mkdir <folder>, a path from the root of the notes"))
	}
	v, _, err := openVault()
	if err != nil {
		return fail(err)
	}
	rel, err := move.Mkdir(v, pos[0])
	if err != nil {
		return fail(fmt.Errorf("mkdir: %w", err))
	}
	fmt.Println(clean(rel) + "/")
	return 0
}

// nt rm <note|folder> [--dry-run] [--json]: delete a note, with the images no other note uses
// and its line in the journal of its day, or an empty folder, as the browser's D does; sync
// commits it and git keeps the files.
func runRm(args []string) int {
	rest, asJSON := takeBool(args, "--json")
	if asJSON {
		return answer("rm", args, nil)
	}
	rest, dry := takeBool(rest, "--dry-run")
	pos, err := positional("rm", rest)
	if err != nil {
		return fail(err)
	}
	if len(pos) != 1 {
		return fail(errors.New("rm: use nt rm <note|folder>; a folder must be empty"))
	}
	v, _, err := openVault()
	if err != nil {
		return fail(err)
	}
	r, err := ops.Remove(v, ops.Source(v, pos[0]), dry)
	if err != nil {
		return fail(fmt.Errorf("rm: %w", err))
	}
	what := r.Rel
	if r.Folder {
		what += "/"
	}
	if n := len(r.Images); n > 0 {
		what += " and " + plural(n, "image")
	}
	verb := "deleted "
	if r.DryRun {
		verb = "would delete "
	}
	line := verb + what
	if r.Links > 0 {
		line += "; " + plural(r.Links, "note") + " link to it"
	}
	fmt.Println(clean(line))
	return 0
}

// printPlan says what a move or a rename did, or would do: the files that moved and the notes
// whose links changed.
func printPlan(m config.Machine, p *move.Plan) int {
	st := cliStyles(m)
	from, to := clean(p.From), clean(p.To)
	if p.Folder {
		from, to = from+"/", to+"/"
	}
	verb := "moved"
	if p.Title != "" {
		verb = "renamed"
	}
	if p.DryRun {
		verb = "would " + strings.TrimSuffix(verb, "d")
	}
	line := st.Muted.Render(verb+" ") + st.Text.Render(from)
	if to != from {
		line += st.Muted.Render(" → ") + st.Text.Render(to)
	}
	if p.Title != "" {
		line += st.Muted.Render(", title ") + st.Text.Render(fmt.Sprintf("%q", p.Title))
	}
	if p.Folder {
		line += st.Muted.Render(", " + plural(len(p.Files), "file"))
	}
	lipgloss.Println(line)
	if !p.Folder {
		for _, s := range p.Files[min(1, len(p.Files)):] {
			lipgloss.Println(st.Muted.Render("  with ") + st.Text.Render(clean(s.From)) + st.Muted.Render(" → ") + st.Text.Render(clean(s.To)))
		}
	}
	if len(p.Links) > 0 {
		var notes []string
		for _, e := range p.Links {
			notes = append(notes, clean(e.Path))
		}
		lipgloss.Println(st.Muted.Render("  links fixed in ") + st.Faint.Render(strings.Join(notes, ", ")))
	}
	if p.Config {
		lipgloss.Println(st.Muted.Render("  .nt/config.toml: pins and default_folder follow it"))
	}
	if p.DryRun {
		lipgloss.Println(st.Muted.Render("dry run: nothing written"))
	}
	return 0
}
