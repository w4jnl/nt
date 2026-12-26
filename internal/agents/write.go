package agents

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/w4jnl/nt/internal/mdparse"
	"github.com/w4jnl/nt/internal/vault"
)

// Statuses are the values of status, in the order a session moves through them.
var Statuses = []string{"in-progress", "blocked", "done", "failed", "abandoned"}

// sessionFile is where the state folder keeps a session's report path: the report flok's
// imports fill, until the session goes on in a new one (Import).
func sessionFile(stateDir, agent, session string) string {
	clean := strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == 0 {
			return '_'
		}
		return r
	}, agent+"--"+session)
	return filepath.Join(stateDir, "sessions", clean)
}

// entry is a session's line in the state folder's map: its report's path, then what nt knows of
// the report, a line each. Lines it does not know, such as the "flok" of nt 0.7, are left out
// when it is written again.
type entry struct {
	rel         string
	agentStatus bool // the agent wrote its status with nt agent write: an import keeps it
	from        int  // the session's turns before the report's first: an earlier report's
}

func readEntry(file string) entry {
	b, err := os.ReadFile(file)
	if err != nil {
		return entry{}
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	e := entry{rel: strings.TrimSpace(lines[0])}
	for _, l := range lines[1:] {
		l = strings.TrimSpace(l)
		if l == "agent-status" {
			e.agentStatus = true
		} else if n, ok := strings.CutPrefix(l, "from "); ok {
			e.from, _ = strconv.Atoi(n)
		}
	}
	return e
}

func (e entry) writeTo(file string) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	s := e.rel + "\n"
	if e.agentStatus {
		s += "agent-status\n"
	}
	if e.from > 0 {
		s += "from " + strconv.Itoa(e.from) + "\n"
	}
	return vault.WriteFile(file, []byte(s))
}

func readSession(stateDir, agent, session string) entry {
	return readEntry(sessionFile(stateDir, agent, session))
}

func (e entry) write(stateDir, agent, session string) error {
	return e.writeTo(sessionFile(stateDir, agent, session))
}

// reportPath is a new report's repository path: in the agents folder of day, named
// <host>--<agent>--<project>--<session>.md with the session's first 8 characters.
func reportPath(v *vault.Vault, day time.Time, host, agent, project, session string) string {
	sid := strings.ToLower(session)
	if len(sid) > 8 {
		sid = sid[:8]
	}
	name := strings.Join([]string{orWord(vault.Slug(host), "host"), orWord(vault.Slug(agent), "agent"),
		orWord(vault.Slug(project), "project"), orWord(vault.Slug(sid), "session")}, "--") + ".md"
	return v.Unique(path.Join(v.AgentsRel(day), name))
}

// start makes the report of a session nt has none for, in the agents folder of now's day, and
// remembers it in the sessions map, so flok's imports of the session fill the same file.
func start(v *vault.Vault, stateDir, agent, session, cwd string, now time.Time) (string, error) {
	unlock, err := v.Lock()
	if err != nil {
		return "", err
	}
	defer unlock()
	project := projectName(cwd)
	rel := reportPath(v, v.Day(now), v.Host, agent, project, session)
	r := newReport()
	branch, head := gitState(cwd)
	for _, f := range [][2]string{{"type", "agent-report"}, {"schema", "1"}, {"date", v.Day(now).Format("2006-01-02")},
		{"created", stamp(now)}, {"updated", stamp(now)}, {"agent", agent}, {"host", v.Host}, {"session", session},
		{"project", project}, {"cwd", cwd}, {"git_branch", branch}, {"git_head", head}, {"status", "in-progress"}} {
		r.Set(f[0], f[1])
	}
	where := cwd
	if branch != "" {
		where += " (" + branch + ")"
	}
	r.SetSection("Log", line(now.Format("15:04")+" started in "+where))
	if err := vault.WriteFile(v.Abs(rel), r.Bytes()); err != nil {
		return "", err
	}
	return rel, entry{rel: rel}.write(stateDir, agent, session)
}

// projectName is the name of the git repository around cwd, else of cwd itself.
func projectName(cwd string) string {
	if out, err := exec.Command("git", "-C", cwd, "rev-parse", "--show-toplevel").Output(); err == nil {
		if top := strings.TrimSpace(string(out)); top != "" {
			return filepath.Base(top)
		}
	}
	if cwd == "" {
		return "project"
	}
	return filepath.Base(cwd)
}

// gitState is the branch and short commit of the repository at cwd; "" outside one.
func gitState(cwd string) (branch, head string) {
	out, err := exec.Command("git", "-C", cwd, "rev-parse", "--abbrev-ref", "HEAD").Output()
	if err != nil {
		return "", ""
	}
	if branch = strings.TrimSpace(string(out)); branch == "HEAD" {
		branch = ""
	}
	if out, err := exec.Command("git", "-C", cwd, "rev-parse", "--short", "HEAD").Output(); err == nil {
		head = strings.TrimSpace(string(out))
	}
	return branch, head
}

func stamp(t time.Time) string { return t.Format(time.RFC3339) }

// later is the later of the time in s and t, as a stamp: updated never moves backwards.
func later(s string, t time.Time) string {
	if old, err := time.Parse(time.RFC3339, s); err == nil && old.After(t) {
		return s
	}
	return stamp(t)
}

func orWord(s, word string) string {
	if s == "" {
		return word
	}
	return s
}

// Selector picks the report nt agent write fills: by session id, else the one of the session at
// work in Cwd, else of one that was. A session in a folder above Cwd counts, the nearest first.
type Selector struct {
	Agent, Session, Cwd string
}

// ErrNoReport says no report fits the selector.
var ErrNoReport = errors.New("no report for this session")

// Find is the repository path of the report sel picks.
func Find(v *vault.Vault, stateDir string, sel Selector) (string, error) {
	rel, _, err := find(v, stateDir, sel, v.Now())
	return rel, err
}

// find is Find, with the map file that names the report. Without a session id, two sessions of
// this machine at work in one folder today are an error that names them: nothing says which one
// is writing.
func find(v *vault.Vault, stateDir string, sel Selector, now time.Time) (rel, file string, err error) {
	files, _ := filepath.Glob(filepath.Join(stateDir, "sessions", "*"))
	type report struct {
		rel, file, session, cwd string
		running                 bool
		at                      time.Time
	}
	var found []report
	for _, f := range files {
		agent, session, ok := strings.Cut(filepath.Base(f), "--")
		if !ok || sel.Session != "" && session != sel.Session || sel.Agent != "" && sel.Session != "" && agent != sel.Agent {
			continue
		}
		rel := readEntry(f).rel
		if rel == "" {
			continue
		}
		rb, err := os.ReadFile(v.Abs(rel))
		if err != nil {
			continue
		}
		r := ParseReport(rb)
		cwd := strings.TrimSuffix(r.Get("cwd"), "/")
		if sel.Session == "" && (r.Get("cwd") == "" || orWord(r.Get("host"), v.Host) != v.Host || cwd != sel.Cwd && !strings.HasPrefix(sel.Cwd, cwd+"/")) {
			continue
		}
		found = append(found, report{rel, f, r.Get("session"), cwd, r.Get("ended") == "", parseTime(r.Get("updated"), time.Time{})})
	}
	if len(found) == 0 {
		return "", "", ErrNoReport
	}
	sort.SliceStable(found, func(i, j int) bool {
		a, b := found[i], found[j]
		switch {
		case a.running != b.running:
			return a.running
		case sel.Session == "" && len(a.cwd) != len(b.cwd):
			return len(a.cwd) > len(b.cwd)
		}
		return a.at.After(b.at)
	})
	best := found[0]
	if sel.Session == "" && best.running {
		var ids []string
		for _, r := range found {
			// one not heard of today has most likely died without its end
			if r.running && r.cwd == best.cwd && !v.Day(r.at.In(now.Location())).Before(v.Day(now)) {
				ids = append(ids, r.session)
			}
		}
		if len(ids) > 1 {
			return "", "", fmt.Errorf("%d sessions are at work in %s: name yours with --session, one of %s", len(ids), best.cwd, strings.Join(ids, ", "))
		}
	}
	return best.rel, best.file, nil
}

// Write puts the agent's own account into a report: the Done, Decisions and Open sections of
// text (markdown under those headings; text without them is Done), and status and summary when
// given. With no report for the selector it makes one, so an agent flok does not follow can
// report too.
func Write(v *vault.Vault, stateDir string, sel Selector, text, status, summary string, now time.Time) (string, error) {
	if status != "" && !valid(status) {
		return "", fmt.Errorf("status is one of %s, not %q", strings.Join(Statuses, ", "), status)
	}
	rel, file, err := find(v, stateDir, sel, now)
	if errors.Is(err, ErrNoReport) {
		agent, session := orWord(sel.Agent, "agent"), sel.Session
		if session == "" {
			session = fmt.Sprintf("w%x", now.UnixNano())[:9]
		}
		if rel, err = start(v, stateDir, agent, session, sel.Cwd, now); err != nil {
			return "", err
		}
		file = sessionFile(stateDir, agent, session)
	} else if err != nil {
		return "", err
	}
	unlock, err := v.Lock()
	if err != nil {
		return "", err
	}
	defer unlock()
	b, err := os.ReadFile(v.Abs(rel))
	if err != nil {
		return "", err
	}
	r := ParseReport(b)
	if status == "in-progress" && r.Get("ended") != "" {
		return "", errors.New("the session has ended: its status cannot go back to in-progress")
	}
	for name, t := range splitSections(text) {
		r.SetSection(name, t)
	}
	if status != "" {
		r.Set("status", status)
		// the agent's own status: flok's imports keep it
		if e := readEntry(file); !e.agentStatus {
			e.agentStatus = true
			if err := e.writeTo(file); err != nil {
				return "", err
			}
		}
	}
	if s := strings.TrimSpace(strings.SplitN(summary, "\n", 2)[0]); s != "" {
		r.Set("summary", s)
	}
	r.Set("updated", later(r.Get("updated"), now))
	return rel, vault.WriteFile(v.Abs(rel), r.Bytes())
}

func valid(status string) bool {
	for _, s := range Statuses {
		if s == status {
			return true
		}
	}
	return false
}

// splitSections reads the agent's sections from markdown: the text under ## Done, ## Decisions
// and ## Open (any heading level, any case); text before the first of them is Done. Other # and
// ## headings become ###, since a ## heading starts a section of the report, and a code block
// left open is closed, so it does not take the sections after it. Headings in code are code.
func splitSections(text string) map[string]string {
	out := map[string]string{}
	name := "" // before the first heading
	var cur []string
	flush := func() {
		var fence mdparse.Fence
		for _, l := range cur {
			fence.Code(l)
		}
		if end := fence.Close(); end != "" {
			cur = append(cur, end)
		}
		if t := strings.Join(cur, "\n"); name != "" || strings.Trim(t, "\n") != "" {
			to := orWord(name, "Done")
			out[to] = joinText(out[to], t)
		}
		cur = nil
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	code := mdparse.Code(lines)
	for i, l := range lines {
		if h := strings.TrimLeft(l, "#"); h != l && strings.HasPrefix(h, " ") && !code[i] {
			switch w := strings.ToLower(strings.TrimSpace(h)); w {
			case "done", "decisions", "open":
				flush()
				name = strings.ToUpper(w[:1]) + w[1:]
				continue
			}
			if len(l)-len(h) < 3 {
				l = "###" + h
			}
		}
		cur = append(cur, l)
	}
	flush()
	return out
}
