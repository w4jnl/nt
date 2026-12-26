package mcp

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/w4jnl/nt/internal/config"
	"github.com/w4jnl/nt/internal/move"
	"github.com/w4jnl/nt/internal/vault"
)

// Sizes a tool takes: a note's text, and one image.
const (
	maxNote  = 1 << 20
	maxImage = 5 << 20
)

// scope is the repository and what of it the server may touch, read anew for each call so a
// change of the settings holds from the next one.
type scope struct {
	v    *vault.Vault
	hide []string // mcp.hide: folders kept from the server, as repository paths
}

// Hidden are the folders of mcp.hide as repository paths.
func Hidden(m config.Machine) []string {
	var out []string
	for _, h := range m.MCP.Hide {
		if h = strings.Trim(path.Clean("/"+filepath.ToSlash(strings.TrimSpace(h))), "/"); h != "" {
			out = append(out, h)
		}
	}
	return out
}

// hidden says whether rel is one of the hidden folders or in one, in any letter case: macOS
// opens private/health as Private/Health too.
func (sc scope) hidden(rel string) bool {
	for _, h := range sc.hide {
		if vault.Under(rel, h) {
			return true
		}
	}
	return false
}

// kept says whether what is at rel, which a list found, is hidden: there, or where a link leads.
func (sc scope) kept(rel string) bool {
	real, err := sc.real(rel)
	return err != nil || sc.hidden(rel) || sc.hidden(real)
}

// holds is the hidden folder inside the folder rel, or "".
func (sc scope) holds(rel string) string {
	for _, h := range sc.hide {
		if rel == "" || vault.Under(h, rel) && len(h) > len(rel) {
			return h
		}
	}
	return ""
}

// rel is the repository path p names, "" the root: a path from the root of the notes that stays
// in the repository, also through symlinks, names nothing that starts with a dot, and is not
// hidden. Names that are there come back as they are on disk, whatever letter case p has, so
// every check on the path and every answer sees the one name a file has.
func (sc scope) rel(p string) (string, error) {
	p = filepath.ToSlash(strings.TrimSpace(p))
	if strings.HasPrefix(p, "/") || strings.HasPrefix(p, "~") || filepath.IsAbs(p) {
		return "", fmt.Errorf("%s: give a path from the root of the notes, like work/plan.md", p)
	}
	c := path.Clean(p)
	if c == "." {
		return "", nil
	}
	if c == ".." || strings.HasPrefix(c, "../") {
		return "", fmt.Errorf("%s is outside the notes", p)
	}
	for _, part := range strings.Split(c, "/") {
		if strings.HasPrefix(part, ".") {
			return "", fmt.Errorf("%s: names that start with . are not notes", p)
		}
	}
	c = sc.onDisk(c)
	real, err := sc.real(c)
	if err != nil {
		return "", err
	}
	if sc.hidden(c) || sc.hidden(real) {
		return "", errKept(c)
	}
	return c, nil
}

func errKept(rel string) error {
	return fmt.Errorf("%s is kept from the Claude app on this machine (the setting mcp.hide)", rel)
}

// place is the folder p names for something new: what is there keeps its name, the rest become
// slugs, which can lead to a hidden folder where p did not.
func (sc scope) place(p string) (string, error) {
	rel, err := sc.rel(p)
	if err != nil {
		return "", err
	}
	if rel, err = move.Folder(sc.v, rel); err != nil {
		return "", err
	}
	return sc.rel(rel)
}

// onDisk is rel with the names of what is there as the disk has them; the rest as it is.
func (sc scope) onDisk(rel string) string {
	parts := strings.Split(rel, "/")
	dir := sc.v.Root
	for i, part := range parts {
		name, ok := nameIn(dir, part)
		if !ok {
			break
		}
		parts[i] = name
		dir = filepath.Join(dir, name)
	}
	return strings.Join(parts, "/")
}

// nameIn is the name in dir of the file that opening name there gives.
func nameIn(dir, name string) (string, bool) {
	st, err := os.Lstat(filepath.Join(dir, name))
	if err != nil {
		return "", false
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", false
	}
	for _, e := range entries {
		if e.Name() == name {
			return name, true
		}
	}
	for _, e := range entries {
		if in, err := e.Info(); err == nil && os.SameFile(st, in) {
			return e.Name(), true
		}
	}
	return "", false
}

// real is where rel leads: its repository path with the links on the way followed. A place
// outside the repository is an error.
func (sc scope) real(rel string) (string, error) {
	root, err := filepath.EvalSymlinks(sc.v.Root)
	if err != nil {
		return "", err
	}
	rest := ""
	for at := rel; ; at, rest = path.Dir(at), path.Join(path.Base(at), rest) {
		if at == "." || at == "" {
			return rest, nil
		}
		real, err := filepath.EvalSymlinks(sc.v.Abs(at))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		r, err := filepath.Rel(root, real)
		if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("%s leads outside the notes", rel)
		}
		return path.Join(filepath.ToSlash(r), rest), nil
	}
}

// note is the repository path of the note p names, which is there.
func (sc scope) note(p string) (string, error) {
	rel, err := sc.rel(p)
	if err != nil {
		return "", err
	}
	if !strings.HasSuffix(rel, ".md") {
		return "", fmt.Errorf("%s is not a note: notes end in .md", p)
	}
	if st, err := os.Stat(sc.v.Abs(rel)); err != nil || !st.Mode().IsRegular() {
		return "", fmt.Errorf("%s: no such note; list or search finds the notes there are", rel)
	}
	return rel, nil
}

// compiled says why the server does not write rel, or nil: nt compiles the agents' reports and
// the weekly digests.
func (sc scope) compiled(rel string) error {
	real, err := sc.real(rel)
	if err != nil {
		return err
	}
	for _, r := range []string{rel, real} {
		if f := sc.v.Reserved(r); f != "" && f != sc.v.Cfg.Folders.Daily {
			return fmt.Errorf("%s: nt compiles what is in %s/; read it, and write notes elsewhere", rel, f)
		}
	}
	return nil
}
