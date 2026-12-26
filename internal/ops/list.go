package ops

import (
	"io"
	"os"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/w4jnl/nt/internal/render"
	"github.com/w4jnl/nt/internal/vault"
)

// List is what the folder at dir holds, "" being the root: its folders and its notes, as
// repository paths, in nt's order (docs/design.md §4, Order): folders A to Z, then dated ones
// newest first; notes newest first by name. In the agent reports a day's digest comes first, then
// its reports, the latest session first. Hidden names, assets folders and other files are left out.
func List(v *vault.Vault, dir string) (folders, notes []string, err error) {
	entries, err := os.ReadDir(v.Abs(dir))
	if err != nil {
		return nil, nil, err
	}
	for _, e := range entries {
		name := e.Name()
		switch {
		case strings.HasPrefix(name, "."):
		case e.IsDir() && name != "assets":
			folders = append(folders, path.Join(dir, name))
		case !e.IsDir() && strings.HasSuffix(name, ".md"):
			notes = append(notes, path.Join(dir, name))
		}
	}
	sort.Slice(folders, func(i, j int) bool { return vault.FolderBefore(path.Base(folders[i]), path.Base(folders[j])) })
	agents := v.Cfg.Folders.Agents
	inAgents := dir == agents || strings.HasPrefix(dir, agents+"/")
	began := map[string]time.Time{}
	if inAgents {
		for _, n := range notes {
			if strings.Contains(path.Base(n), "--") { // a session's report, not a digest or a note
				began[n], _ = time.Parse(time.RFC3339, render.Field(Head(v.Abs(n)), "created"))
			}
		}
	}
	sort.Slice(notes, func(i, j int) bool {
		a, b := notes[i], notes[j]
		switch digest := path.Base(a) == "README.md"; {
		case inAgents && digest != (path.Base(b) == "README.md"):
			return digest
		case !began[a].Equal(began[b]):
			return began[a].After(began[b])
		}
		return a > b
	})
	return folders, notes, nil
}

// Head is the first 4 KB of the note at the file p: enough for its frontmatter and its title.
func Head(p string) []byte {
	f, err := os.Open(p)
	if err != nil {
		return nil
	}
	defer f.Close()
	head := make([]byte, 4096)
	n, _ := io.ReadFull(f, head)
	return head[:n]
}

// TitleOf is the title of the note at the file p.
func TitleOf(p string) string { return render.Title(Head(p), p) }
