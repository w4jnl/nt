package gitsync

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/w4jnl/nt/internal/vault"
)

// many writes n notes in dir and syncs them.
func many(t *testing.T, v *vault.Vault, dir string, n int) {
	t.Helper()
	for i := range n {
		write(t, v, fmt.Sprintf("%s/n%03d.md", dir, i), fmt.Sprintf("# %s %d\n", dir, i))
	}
	if st := sync(t, v); st.State != "synced" {
		t.Fatalf("%+v", st)
	}
}

func TestMassDeletionIsNotPushed(t *testing.T) {
	remove := func(n int) func(t *testing.T, w *world, v *vault.Vault) {
		return func(t *testing.T, _ *world, v *vault.Vault) {
			for i := range n {
				if err := os.Remove(v.Abs(fmt.Sprintf("work/n%03d.md", i))); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	for _, c := range []struct {
		name string
		do   func(t *testing.T, w *world, v *vault.Vault)
		want string
	}{
		{"most of the notes are gone", remove(50), "error"},
		{"a clone cut off before its index was written", func(t *testing.T, w *world, v *vault.Vault) {
			remove(30)(t, w, v)
			if err := os.Remove(filepath.Join(v.Root, ".git", "index")); err != nil {
				t.Fatal(err)
			}
		}, "error"},
		{"twenty notes are deleted", remove(20), "synced"},
		{"a folder moves", func(t *testing.T, _ *world, v *vault.Vault) {
			if err := os.Rename(v.Abs("work"), v.Abs("projects")); err != nil {
				t.Fatal(err)
			}
		}, "synced"},
		{"the person commits the deletion", func(t *testing.T, w *world, v *vault.Vault) {
			remove(50)(t, w, v)
			w.git(v.Root, "add", "-A")
			w.git(v.Root, "commit", "--quiet", "-m", "delete notes")
		}, "synced"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			a := w.seeded("alpha")[0]
			many(t, a, "work", 60)
			before := w.git(w.remote, "rev-parse", "main")
			c.do(t, w, a)
			st := sync(t, a)
			if st.State != c.want {
				t.Fatalf("%+v", st)
			}
			moved := w.git(w.remote, "rev-parse", "main") != before
			if moved != (c.want == "synced") {
				t.Errorf("the remote moved: %v", moved)
			}
			if c.want == "error" && (!strings.Contains(st.Message, "are missing here") || !strings.Contains(st.Message, "git checkout HEAD")) {
				t.Errorf("message: %s", st.Message)
			}
		})
	}
}

func TestADeletionMadeElsewhereComesIn(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	a := w.seeded("alpha")[0]
	many(t, a, "work", 60)
	b := w.clone("beta")
	_ = os.RemoveAll(a.Abs("work"))
	w.git(a.Root, "add", "-A")
	w.git(a.Root, "commit", "--quiet", "-m", "delete notes")
	if st := sync(t, a); st.State != "synced" {
		t.Fatalf("alpha: %+v", st)
	}
	write(t, b, "tech/new.md", "x\n")
	if st := sync(t, b); st.State != "synced" || !st.Merged {
		t.Fatalf("beta: %+v", st)
	}
	if _, err := os.Stat(b.Abs("work/n000.md")); err == nil {
		t.Error("the deletion did not come in")
	}
}

func TestWaitingForTheEditorIsNotSynced(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	vs := w.seeded("alpha", "beta")
	a, b := vs[0], vs[1]
	write(t, a, "tech/nas.md", "# NAS\n\nalpha\n")
	sync(t, a)
	release, err := b.LockEdit()
	if err != nil {
		t.Fatal(err)
	}
	st := sync(t, b)
	release()
	if st.State != "waiting" || !st.LastSynced.IsZero() || !strings.Contains(st.Message, "editor") {
		t.Fatalf("%+v", st)
	}
	if st := sync(t, b); st.State != "synced" || st.LastSynced.IsZero() {
		t.Fatalf("after the editor closed: %+v", st)
	}
}

func TestAFailedCountIsNotUpToDate(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	a := w.seeded("alpha")[0]
	if n, err := newGit(a.Root).Count("HEAD..origin/nowhere"); err == nil {
		t.Errorf("counted %d", n)
	}
}

func TestACompiledFileThatFailsDoesNotStopTheBackup(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	a := w.seeded("alpha")[0]
	write(t, a, "agents/2026/2026-10-26/0900-alpha-x.md", "---\ntype: agent-report\nstatus: done\n---\n# X\n\n## Done\n\n- it\n")
	if err := os.MkdirAll(a.Abs("agents/2026/2026-10-26/README.md/in-the-way"), 0o755); err != nil {
		t.Fatal(err)
	}
	old := w.now.Add(-48 * time.Hour) // older than its reports: due to be written
	if err := os.Chtimes(a.Abs("agents/2026/2026-10-26/README.md"), old, old); err != nil {
		t.Fatal(err)
	}
	write(t, a, "tech/mine.md", "mine\n")
	st := Run(a, Options{Wait: true, Retry: time.Millisecond, Digest: true})
	if st.State != "synced" || st.Committed == 0 || !strings.Contains(st.Message, "digest is not written") {
		t.Fatalf("%+v", st)
	}
	if got := w.git(w.remote, "ls-tree", "-r", "--name-only", "main"); !strings.Contains(got, "tech/mine.md") {
		t.Errorf("the note is not on the remote:\n%s", got)
	}
}

func TestCommitsAreNotSigned(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	vs := w.seeded("alpha", "beta")
	a, b := vs[0], vs[1]
	for _, v := range vs {
		w.git(v.Root, "config", "commit.gpgsign", "true")
		w.git(v.Root, "config", "gpg.program", "/usr/bin/false")
	}
	write(t, a, "tech/a.md", "a\n")
	write(t, b, "tech/b.md", "b\n")
	for _, v := range vs { // beta's sync makes a merge commit as well
		if st := sync(t, v); st.State != "synced" {
			t.Fatalf("%s: %+v", v.Host, st)
		}
	}
}

// fakeSSH makes git talk through a script in place of ssh.
func fakeSSH(t *testing.T, w *world, v *vault.Vault, script string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "ssh")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_SSH_COMMAND", p)
	w.git(v.Root, "remote", "set-url", "origin", "ssh://git@nt-test.invalid/notes.git")
}

func TestARefusedKeyIsNotOffline(t *testing.T) {
	w := newWorld(t)
	a := w.seeded("alpha")[0]
	fakeSSH(t, w, a, `echo "git@nt-test.invalid: Permission denied (publickey)." >&2; exit 255`)
	write(t, a, "tech/x.md", "x\n")
	st := sync(t, a)
	if st.State != "auth" || st.Committed != 1 || st.Ahead != 1 || !strings.Contains(st.Message, "permission denied (publickey)") {
		t.Fatalf("%+v", st)
	}
}

func TestAStalledRemoteEnds(t *testing.T) {
	w := newWorld(t)
	a := w.seeded("alpha")[0]
	limit := remoteLimit
	remoteLimit = 300 * time.Millisecond
	t.Cleanup(func() { remoteLimit = limit })
	fakeSSH(t, w, a, "exec sleep 60")
	start := time.Now()
	st := sync(t, a)
	if st.State != "offline" || st.Message != "offline: no answer from the remote in 300ms" {
		t.Fatalf("%+v", st)
	}
	if d := time.Since(start); d > 20*time.Second {
		t.Errorf("it took %s", d)
	}
}

func TestClassify(t *testing.T) {
	for _, c := range []struct {
		stderr string
		want   error
	}{
		{"git@github.com: Permission denied (publickey).\nfatal: Could not read from remote repository.", ErrAuth},
		{"Host key verification failed.\nfatal: Could not read from remote repository.", ErrAuth},
		{"ERROR: The key you are authenticating with has been marked as read only.\nfatal: Could not read from remote repository.", ErrAuth},
		{"ERROR: Permission to me/notes.git denied to deploy key", ErrAuth},
		{"ssh: Could not resolve hostname github.com\nfatal: Could not read from remote repository.", ErrOffline},
		{"Timeout, server github.com not responding.\nfatal: the remote end hung up unexpectedly", ErrOffline},
		{"! [rejected] main -> main (fetch first)", ErrRejected},
		{"error: unable to create file: Permission denied", nil},
	} {
		err := classify(&gitError{args: []string{"fetch"}, stderr: c.stderr, err: errors.New("exit status 128")})
		for _, kind := range []error{ErrAuth, ErrOffline, ErrRejected} {
			if errors.Is(err, kind) != (kind == c.want) {
				t.Errorf("%q: %v", c.stderr, err)
			}
		}
	}
}

func TestStale(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name string
		st   Status
		want bool
	}{
		{"never", Status{State: "offline"}, false},
		{"an hour", Status{State: "offline", LastSynced: now.Add(-time.Hour)}, false},
		{"three days", Status{State: "waiting", LastSynced: now.Add(-72 * time.Hour)}, true},
		{"no remote now", Status{State: "local", LastSynced: now.Add(-72 * time.Hour)}, false},
	} {
		if _, got := c.st.Stale(now); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestAFailedRunRemembersTheLastSync(t *testing.T) {
	w := newWorld(t)
	a := w.seeded("alpha")[0]
	dir := t.TempDir()
	o := Options{Wait: true, Retry: time.Millisecond, StateDir: dir}
	if err := WriteStatus(dir, Run(a, o)); err != nil {
		t.Fatal(err)
	}
	was := w.now
	w.now = was.Add(72 * time.Hour)
	fakeSSH(t, w, a, `echo "Permission denied (publickey)." >&2; exit 255`)
	st := Run(a, o)
	if st.State != "auth" || !st.LastSynced.Equal(was) {
		t.Fatalf("%+v", st)
	}
	if age, stale := st.Stale(w.now); !stale || age != 72*time.Hour {
		t.Errorf("%s, stale %v", age, stale)
	}
}
