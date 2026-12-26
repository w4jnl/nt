package ops

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/w4jnl/nt/internal/vault"
)

// TestList: one order for a folder in every client.
func TestList(t *testing.T) {
	root := t.TempDir()
	report := func(created string) string { return "---\ncreated: " + created + "\n---\n# R\n" }
	for p, body := range map[string]string{
		".git/HEAD":                             "",
		".hidden/a.md":                          "",
		"assets/x.png":                          "",
		"top.md":                                "",
		"work/2026-10-20-a.md":                  "",
		"work/2026-10-22-b.md":                  "",
		"work/plain.md":                         "",
		"work/x.txt":                            "",
		"work/.nt-tmp-1.md":                     "",
		"work/assets/x.png":                     "",
		"work/b/x.md":                           "",
		"work/2026-10-01/x.md":                  "",
		"work/2026-10-09/x.md":                  "",
		"agents/2026-10-28/README.md":           "",
		"agents/2026-10-28/zed--claude--a.md":   report("2026-10-28T09:00:00+01:00"),
		"agents/2026-10-28/abel--claude--b.md":  report("2026-10-28T11:00:00+01:00"),
		"agents/2026-10-28/mbp--claude--zzz.md": report("2026-10-28T10:00:00+01:00"),
	} {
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
	for _, tc := range []struct{ dir, folders, notes string }{
		{"", "agents work", "top.md"},
		{"work", "work/b work/2026-10-09 work/2026-10-01", "work/plain.md work/2026-10-22-b.md work/2026-10-20-a.md"},
		{"agents/2026-10-28", "", "agents/2026-10-28/README.md agents/2026-10-28/abel--claude--b.md agents/2026-10-28/mbp--claude--zzz.md agents/2026-10-28/zed--claude--a.md"},
	} {
		folders, notes, err := List(v, tc.dir)
		if err != nil || strings.Join(folders, " ") != tc.folders || strings.Join(notes, " ") != tc.notes {
			t.Errorf("List(%q) = %v\n%q\n%q", tc.dir, err, folders, notes)
		}
	}
	if _, _, err := List(v, "gone"); err == nil {
		t.Error("a folder that is not there is no error")
	}
}
