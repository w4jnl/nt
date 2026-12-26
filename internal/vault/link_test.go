package vault

import (
	"os"
	"path/filepath"
	"testing"
)

// A repository opened through a link is walked at its real place, and a path through the link is
// still inside it.
func TestLinkedRoot(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	real, link := filepath.Join(dir, "real"), filepath.Join(dir, "link")
	for _, d := range []string{".git", ".nt", "tech"} {
		if err := os.MkdirAll(filepath.Join(real, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(real, ".nt", "config.toml"), []byte("format = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	v, err := Open(link, "mbp")
	if err != nil {
		t.Fatal(err)
	}
	if v.Root != real {
		t.Errorf("root %s, want %s", v.Root, real)
	}
	for abs, want := range map[string]string{
		filepath.Join(real, "tech", "nas.md"): "tech/nas.md",
		filepath.Join(link, "tech", "nas.md"): "tech/nas.md",
		filepath.Join(link, "a.md"):           "a.md",
		filepath.Join(dir, "else.md"):         "../else.md",
	} {
		if got := v.RelPath(abs); got != want {
			t.Errorf("RelPath(%s) = %s, want %s", abs, got, want)
		}
	}
}
