# nt — design document

The architecture and the build plan. [format.md](format.md) is the repository contract,
[design-system/README.md](design-system/README.md) the brand and terminal UI rules, and
[research.md](research.md) the survey this design came from. This document is the source of
truth for how nt works; change it before changing the code when the two would disagree.

Decisions taken with the user (2026-10-26):

- The name is `nt`. Notes live in a private repository (`<you>/notes`); this repository is the tool.
- Links are standard markdown links; legacy `[[wikilinks]]` are read, never written.
- One journal per day, plus dated topic notes linked from that day's journal.
- Sync is automatic on a configurable timer, and manual with `s` or `nt sync`.
- Images are drawn in the preview where the terminal can (Ghostty and kitty, also inside tmux), and
  open full size outside it: Quick Look, `xdg-open`, or `chafa` in a tmux popup. Inline drawing
  moved from "later" to the TUI phase after the phase 0 image spike.
- The design language is the w4jnl family's, from the first commit.


## 1. Repo contract (`docs/format.md`, which the Mac and iOS apps must follow)
```
~/notes/      (default; after archiving ~/Notes → ~/Notes.obsidian, see Cutover)
  AGENTS.md                         layout + frontmatter rules for any agent in the repo
  .nt/config.toml                   committed: pins (1-9), default_folder, day_starts, templates
  .nt/templates/{daily,note}.md   Go text/template: .Title .Date .Time .Weekday .Yesterday .Tomorrow
  .gitattributes                    daily/** merge=union
  .gitignore                        .nt-tmp-*  *~  4913  .*.sw?  .DS_Store  .obsidian/
  daily/2026/2026-10-26.md          journal (deterministic template → identical creations merge cleanly)
  <topic>/2026-10-26-project-report.md    dated topic note: slug filename, real title in frontmatter/H1
  <topic>/assets/2026-10-26-x.png   attachments next to notes → ![](assets/x.png)
  agents/2026/2026-10-26/README.md  daily digest (generated; GitHub renders it when you open the folder)
  agents/2026/2026-10-26/<host>--<agent>--<project>--<sid8>.md   one report per agent session
```
**Format rules:**
- Only GitHub-flavoured markdown is written. No wikilinks, embeds or callouts; a note box is a GitHub alert, `> [!NOTE]` and the other four kinds (docs/format.md).
- Filenames are slugs with no spaces, so links work in the shell, on GitHub and on iOS. Any legacy name with spaces is linked with `%20`.
- Frontmatter is flat YAML: `title, date, tags`.
- Reports also carry: `type: agent-report, schema, date, created, updated, ended, agent, host, session, project, cwd, git_branch, git_head, status, summary, tags`.
- Creating a topic note appends `- [Title](../../topic/x.md)` under `## Notes` in that day's journal.
- `day_starts = "04:00"` makes late-night entries count toward the previous day.

## 2. Sync: the only git writer, merge only, never blocks

**One lock.** `.git/nt.lock`, taken with `syscall.Flock` (LOCK_EX):
- Every `nt` write takes it for milliseconds. Writes go to a temp file `.nt-tmp-*` and are then renamed into place, as flok's `writeJSON` does.
- Sync takes it around add+commit and around merge+resolve. It is not held during fetch or push.

**`nt sync` is one-shot.** One code path, triggered by:
- a launchd agent with `StartInterval` set from `sync.interval` (default `2m`), installed by `nt install --sync`; on Linux, a systemd user timer;
- the TUI starting;
- nvim exiting after a note was written (the nvim plugin, below);
- the `s` key.

**Each cycle:**
1. Recover first. If `MERGE_HEAD` exists or there are unmerged files, resolve them before anything else. If a rebase is in progress, HEAD is detached, or the branch is wrong, stop and record the error in `status.json`.
2. Put the `## Log` of the week's past journals back in time order where merges left them out of it (docs/format.md §5); today's is left alone. Then `git add -A`.
   - Files over 20 MB are skipped, with a warning.
   - Commit message: `nt: <host> · 3 files (daily, agents)`. Commits are never signed: a background sync has nobody to unlock the key.
   - When over 20 files and a third of the notes are gone from the folder, sync stops with an error and pushes nothing: a clone cut off halfway or a half-restored backup looks like that. Moved files don't count. Someone who meant it commits the deletion with git, and the next sync pushes it.
   - A digest, a weekly digest or a past journal that can't be written doesn't stop the sync; the message says so.
3. `git fetch`, then `git merge --no-edit origin/main`. This is explicit, so the global `pull.rebase` doesn't apply, and it fast-forwards when possible.
   - If `origin/main` doesn't exist yet, push with `-u`.
4. Resolve conflicts per file from the index stages:

   | Case | What happens |
   |---|---|
   | Both sides edited | The remote version (`:3`) stays in place. The local version (`:2`) is saved as `<stem>.conflict-<host>-<ts><ext>`. Images work the same way. |
   | One side deleted, the other edited | The edit wins. |
   | Generated digest | Rebuilt. |
   | Journals | Merged with union, so they don't conflict. |

   There are never conflict markers in the tree.
5. Push. A non-fast-forward rejection is retried up to 5 times with jitter. A network failure sets `offline` and waits for the next cycle. A refused key, or a host key that is not the known one, sets `auth`: waiting does not help. A fetch or push ends after 5 minutes, as `offline`, so a dead connection does not hold the sync lock.

**Environment.** nt runs git with `GIT_TERMINAL_PROMPT=0` and, unless the person set their own (`GIT_SSH_COMMAND`, `GIT_SSH` or `core.sshCommand`), `GIT_SSH_COMMAND="ssh -oBatchMode=yes -oConnectTimeout=10 -oServerAliveInterval=15 -oServerAliveCountMax=3"`. The launchd/systemd unit sets an explicit PATH, and `GIT_TERMINAL_PROMPT=0` too.

**Status** is written to `$XDG_STATE_HOME/nt/status.json`: synced, ↑N ahead, waiting (for the editor to close before merging), conflicts, offline, auth, error. `last_synced` is when the notes last matched the remote; once that is over a day ago, every client says so. The TUI and flok read it. A new conflict also sends an OS notification (`osascript`, or `notify-send` on Linux).

**Editing safety.** While `nt` has nvim open, it holds `.git/nt-edit`. Sync still commits but skips the merge until nvim exits. This avoids nvim's W12 prompt silently reverting the incoming change. In an nvim started any other way, the nvim plugin holds it only while a note has unsaved changes, the one time a merge underneath can conflict; a long-lived nvim does not block merges for days, and the notes a merge changed reload.

**Manual mode.** `sync.auto = false` installs no timer; the `s` key and `nt sync` still work.

## 3. Agents (the contract for flok)

**`nt agent import [--probe]`** (`internal/agents/import.go`, 2026-10-29). flok's record of one session, JSON on stdin, the whole session on every call (flok's `docs/notes.md`, "The record"); nt writes the session's report from it, so a missed call is mended by the next.
- It prints nothing and exits 0; on a failure it says why on one line and exits 1, or 2 for a record newer than it reads. `--probe` prints the newest record version it reads (1). Fields it does not know are left alone. A session in a temporary folder (`/tmp`, `/var/tmp`, `$TMPDIR`) is skipped: a throwaway, such as a script's `claude -p` in a scratch folder or nt's weekly summary. `NT_REPORT_TEMP=1` imports it all the same; the end-to-end suites set it, since they run in a temp directory.
- The first record makes the report in the folder of `created`'s day (the record's own offset, with `day_starts`), named for `host`: nt's own for `""`, else flok's alias for the remote host the agent runs on.
- One report a day (2026-10-30): a record with a turn that began on a later day than the report's `date`, or after the report ended while the record no longer is (flok runs the session again), starts a new report in that day's folder, from that turn on: `continues` links the earlier report, which is ended at its `updated` when it never ended and gets a last Log line that links on. With no such turn yet, a record still running and last updated on a later day does the same, at its `updated` (a resume's start). The new report begins when flok's record began, when that came after the earlier report's last update (flok first saw the session at its resume). The sessions map names the new report and the number of the session's turns before it, so every later record fills it, and its Log holds only its own turns.
- Every record rewrites the frontmatter and `## Log`: `model`, `cwd`, `git_branch`, `git_head`, `ended` (once, and not an end from before the report began), `updated` (never back), and the optional `turns`, `tools`, `blocked_minutes`, `waited_minutes`. `created` is set once, when the report is made. Done, Decisions, Open, the summary and a status the agent wrote stay.
- The status, unless the agent wrote one: `blocked` while flok's state is blocked, else `in-progress`; at the end `failed` on an error, `abandoned` when no turn ended (closed in its first), else `done`.
- The Log: the start; a line per turn at the time its reply came, with the first line of the reply (`turn ended` without one), its tools (`Bash ×12, Read ×3`) and its events (blocked, asked, waited, error, compacted) on indented lines under it; a turn still running shows once something happened in it; the end. flok sends the latest 200 turns at most: the lines of the report's turns it no longer sends stay, as many of the oldest as there are such turns.
- A `sid → path` map in the state folder names the report, so `nt agent write` finds it. The end starts a sync. `nt doctor` says when flok last imported a report (a stamp in the state folder), and warns when nothing was ever imported though flok's `[notes]` is on here (it reads `command` under `[notes]` in flok's config). With `[notes]` off, or no flok, it says so and does not warn: a machine another flok drives imports nothing itself (changed 2026-11-25).

**nt's old hooks.** nt 0.7 and before installed hooks of its own in Claude Code's `settings.json` and `~/.copilot/hooks/nt.json`, which ran `nt agent start|turn|end`; flok replaced them (below). `nt agent start|turn|end` now reads the payload and does nothing, so a machine that still has them sees no error. `nt doctor` warns while they are there, and `nt uninstall --hooks` takes them out of every event, other hooks kept and the settings backed up first. A later nt drops both.

**`nt agent write [--status s] [--summary text] [--session ID]`.** The agent's own rich report (Done / Decisions / Open), read from stdin. Without `--session` it fills the report of this machine's session that started in the working folder, or the nearest one above it: one that still runs before one that ended, then the latest. When two that run today started in the same folder, it writes nothing and names them, since nothing says which one is writing. With no report, it starts one, so an agent flok does not follow can report too.

**`nt digest [date]`.**
- Builds the day's `README.md` from the reports' frontmatter, grouped by project: status, summary, link.
- Output is deterministic and the file is written only when the bytes differ, so it causes no commit churn.
- Sync runs it before each commit for every day whose folder or reports are newer than its digest. Only the machine with `digest = true` does this, so it has one writer. When both sides changed a digest, sync takes the remote one without a conflict copy and the next run rebuilds it.
- `nt digest [date] [--json]` writes it by hand and lists the day's reports.

**`skills/nt/SKILL.md`.**
- Carried in the binary; `nt install --skill` writes it to `~/.local/share/nt/skills/nt` and symlinks that from `~/.claude/skills/nt` and `~/.agents/skills/nt`, so it works in Claude Code and Copilot CLI alike and always matches the installed `nt`.
- Covers search, read, `nt a`, `nt agent write`, and how to write: Simplified Technical English
  (ASD-STE100, decided 2026-11-06) unless the person asks for another style.
- **Drawings** (added 2026-11-25), a recommendation as the writing style is: a designed SVG where
  a technical note explains how parts connect, how data moves, stages or a deployment; none
  for a short answer, facts or plain steps; no mermaid or ASCII art unless asked. The pattern is
  `skills/nt/drawing.svg`, installed beside `SKILL.md`: one `<style>` in nt's colours
  (tokens.json), light by default and dark under `prefers-color-scheme`, with the parts a
  drawing is built from (`bg`, `card`, `key`, `out`, `bad`, arrows, labels). A viewer that does
  not follow the colour scheme (rsvg-convert, GitHub's light page) shows the light one.
  `TestDrawingUsesTheTokens` keeps its colours equal to tokens.json.
- **The person's own style** (added 2026-11-25): `style.md` in the root of the notes or in a
  folder (docs/format.md §15) comes before these recommendations. The skill has the agent run
  `nt style <folder>` before it writes; the MCP server puts the root's in its instructions.
- Every command that prints data takes `--json`.
- The notes repo also gets an `AGENTS.md`, written by `nt init` when missing.

**flok** (decided 2026-10-29). flok is the one hook receiver and journals each session; nt stays the one writer of the notes and owns the report's format, the digests and `nt agent write`. The order, so no day lost its reports: nt 0.7.0 (`nt agent import`, its hooks leaving flok's sessions to it), then flok 0.13.0, then `nt uninstall --hooks` on each machine, then an nt without `nt install --hooks`, the hooks' payload parsing, `agent.log` and `NT_NO_REPORT`, which keeps `nt agent start|turn|end` as a no-op and `nt uninstall --hooks` for one more release, so machines upgrade in any order.

## 4. CLI and TUI (simplicity first)

**CLI.** Every command that prints data takes `--json`. The commands the apps run answer it through `ops.Runner`, the phone's runner, so every client reads one answer; nt's exit codes stay its own: 2 for what fails or is refused, 1 for a search that finds nothing.

`nt help` prints every command on stdout. `nt <command> -h` (or `--help`), right after the command or its subcommand, prints that command's lines and flags; further on it is an argument, so `nt a` never takes a word of the text for it. `--` ends the flags: `nt a -- "- buy milk"`.

Text from a note, a file's name included, goes to the terminal without escape sequences and control characters (`render.Clean`, also for `&#27;` in markdown): what another machine or an agent wrote cannot set the clipboard or the window's title. `--json` keeps it as it is.

| Command | What it does |
|---|---|
| `nt t` | Open today in `$EDITOR` |
| `nt a "text"` / `pbpaste \| nt a` | Append a timestamped line to today |
| `nt n "title" [folder]` | New dated note in the folder, or in `default_folder` |
| `nt f` | `rg --files \| fzf --preview 'nt _preview {}'` (nt's own style), then open the pick in `$EDITOR` |
| `nt s <query>` | Search with `rg` (or nt's own search without it); `'#tag'` words keep to the notes with those tags. The newest notes first (Order, below) |
| `nt ls <folder>` | List the folders and notes in a folder, in the browser's order (Order, below), without `assets/` |
| `nt mv <note\|folder> <to> [--dry-run]` | Move a note or a folder; every link to it and in it is fixed, and the images only it uses go along (Folders, below) |
| `nt rename <note\|folder> <new>` | A note's new title and the file name that goes with it, its date kept; a folder's new name |
| `nt mkdir <folder>` | A new folder, with a `.gitkeep` so git keeps it while it is empty |
| `nt rm <note\|folder> [--dry-run]` | Delete a note, with the images no other note uses and its line in the journal of its day, or an empty folder, as the browser's `D` does, or an image's conflict copy; `--json` says what goes and how many notes link to it |
| `nt todo [folder] [--done\|--all]` | The open todos in every note, or under folder, overdue first; or the done ones, or all (Todos, below) |
| `nt todo add "text" [--due when] [--in folder] [--section name] [--after <todo>]` | A new todo at the end of `## Inbox` in `todo.md`, the root's or the folder's; or of the section named, made when missing; or of the paragraph `<todo>` is in |
| `nt todo done\|undo\|start\|stop\|rm <todo>`, `nt todo due <todo> <when>` | Check, uncheck, mark in progress (`started:`) or open again, delete a todo, or set its due date (`none` clears it); `<todo>` is `path:line`, `path:line@hash` with the `hash` the JSON gives (docs/format.md §12), or words from its text |
| `nt todo on\|off <note>` | The note's task lines are todos, or a checklist: `todos:` in its frontmatter (docs/format.md §12) |
| `nt paste <note> [--name words] [--from file]` | Save the clipboard's image, or the image file `--from` names, as `assets/YYYY-MM-DD-<name>.png` beside the note and print its `![name](assets/…)` line; nvim maps a key to it, the Mac app pastes and drops through it |
| `nt style [folder]` | The person's own rules for writing and drawing that hold for a folder or a note: `style.md` in the root, then in each folder on the way down, the nearest last (docs/format.md §15). For agents, before they write. Nothing when there is none (`--json`: `rel`, `text`) |
| `nt history <note>` | When the note changed and from which machine, newest first, by git's history: each commit that touched it, the host from sync's `nt: <host> · …` subject (`--json`: `at`, `by`). A change not yet synced is not in it |
| `nt config [get\|set\|edit]` | Every setting with its value, its file and what it does; `set <key> <value>` changes one line of the right file, checked; `edit [--repo]` opens the whole file (Settings, below) |
| `nt sync`, `nt doctor` | Sync now; check the setup, and list the links in the notes that point at nothing (`--json` lists every one) |
| `nt init [--clone url]` | Set up a repo, or clone one on a second machine |
| `nt install --sync`, `nt uninstall --sync` | Start or stop the background sync job (launchd `nl.w4j.nt.sync`, systemd `nt-sync.timer`) |
| `nt install --nvim`, `nt uninstall --nvim` | Write or remove nt's nvim plugin (below) |
| `nt install --skill`, `nt uninstall --skill` | The agent skill (§3); `nt uninstall --hooks` takes out nt's old hooks |
| `nt mcp [--read-only]` | nt as a Model Context Protocol server on stdin and stdout, which the Claude app starts (The Claude app, below) |
| `nt install --mcp[=<clients>] [--read-only]`, `nt uninstall --mcp[=<clients>]` | Name this nt as the `nt` server of the Claude app (`claude`, the one taken when none is named), or of a comma list of `claude`, `copilot`, `claude-code`, `codex`, `gemini` and `cursor`, or of `all`, those on this machine; or take it out (The Claude app, below) |
| `nt agent import`, `nt agent write` | Agent session reports: flok's records, the agent's own account (§3) |
| `nt digest [date]` | Write and list a day's agent digest (§3) |
| `nt week [date\|last]` | Compile a week's digest now (Weekly digest, below); the machine with `weekly = true` does it on every sync |
| `nt completion bash\|zsh` | Print a completion script: commands, flags and their values, and the repository's folders and notes (from the hidden `nt _complete folders\|notes`), as flok's |
| `nt import obsidian <vault> [--dry-run]` | One-shot import of an Obsidian vault (phase 1) |
| `nt` / `nt <folder>` | Start the TUI, optionally in that folder |
| `nt view <file>`, `nt <file>` | One file on the whole screen (The viewer, below) |

**Names.** The first word of `nt …` is a command when it names one; else a file there or in the repository, which the viewer shows; else a folder of the repository, which the browser opens. No command has a `.` or a `/` in its name, so a path is never taken for a command; a file named exactly like one is reached as `./sync` or with `nt view`.

**TUI: one screen, two panes.**
```
┌ home at the root, then a folder browser ──────┐┌ preview: glamour v2, frontmatter stripped ┐
│ Today  t · Todos 2 · 1 late  x · Calendar  c  ││ … rendered note …                          │
│ Weekly  w · Agents  A  ─  pins  1–9  ─        ││                                            │
│ daily/ agents/ tech/ …  ▸ notes, newest first ││                                            │
│ (an agent report: its host, faint, then title)││ Linked from: [3 notes]  Images: [2]        │
└───────────────────────────────────────────────┘└────────────────────────────────────────────┘
 ✓ synced · ↑2 · ⚠ 1 conflict        t today  [ ] day  a append  n new  / search  ? help
```

**Home.** The root's list starts with the views, a row each with its key at the right: Today (`t`), Todos (`x`, with the open count and the late ones in `warn` with the word), Calendar (`c`), Weekly (`w`), Agents (`A`); then the pinned folders that exist, with their number; then the root's folders and notes. A rule in `line` follows each group and is never selected: `j` `k` and the wheel step over it, a click on it does nothing. Selecting a view shows what it stands for in the note's place, without writing anything: today's journal; the open todos, overdue first, each with its note (a todo list by its path, any other by its title) and its date in words, as many as fit; this month as the calendar draws it, with today's journal, todos and sessions; the newest weekly digest; today's agent digest. Where there is nothing (no journal yet, no digest) it says so, and what enter does. Enter does what the key does; `nt` starts on Today. `h` from a top-level folder comes back to it. Inside a folder the list is the folder's alone, so a long one is not pushed down; the keys work from anywhere. The todo count comes from `todo.Collect`, read in the background with the backlinks.

**Order.** In every folder, the folders first, A to Z, then those named by a date (a year, a month, a day) newest first; then the notes, newest first by name, so dated ones by their date. In the agent reports a day's digest comes first, then its reports by when their session began (`created`), the latest first. `nt ls` and the MCP server's `list` give the same list (`ops.List`).

Anything dated lists the newest first, in every client: a search's notes too, by the last date in their path, then the undated A to Z, the lines of a note in its order. The one exception is inside a digest, which reads as the day did: a project's reports by `created`, the earliest first (docs/format.md §7).

| Key | Action |
|---|---|
| `t` | Today |
| `~` | The root, from any folder, on the top-level folder it was in; at the root, Today |
| `[` `]` | Previous / next day |
| `A` | Agents day folder, which opens on its digest |
| `x` | The todos, in the note's pane (Todos, below) |
| `c` | The calendar (Todos, below) |
| `w` | The newest weekly digest |
| `,` | The settings (Settings, below) |
| `1`–`9` | Pinned folders, so preselected subfolders are one key away |
| `a` | One-line append (text input) |
| `n` | Title prompt, then a note in the current folder, opened in nvim |
| `/` | Live `rg --json` search over the notes' lines, task lines left out (they are the todos'); `#tag` keeps to the notes with that tag. In the todos, or on the home list's Todos row, `/` searches the todos instead |
| `ctrl-p` | Fuzzy title search |
| `ctrl-f` | Find in the note on screen: the words typed are marked as a search's are and the note scrolls to the first hit from the top of the screen; the prompt says `2 of 7` or `no match`; Enter, `↓` the next hit, `↑` the one before, round the ends; Escape closes the prompt and keeps the marks, a second Escape takes them off. It starts from the last search's words (ctrl-u clears them) |
| `e` | Open in nvim at the current line via `tea.ExecProcess`; reload on return. fsnotify also reloads live. |
| `l` | Link picker; then follow the link |
| `f` | Label the links on screen with letters; typing a label follows its link (a click on a link follows it too) |
| `b` | Back to the note a link was followed from, scrolled as it was |
| `o` | Outline picker |
| `i` | Image picker |
| `v` | Open in `glow` |
| `y` | Copy the text selected in the note, else the note's path: `pbcopy`, `wl-copy` or `xclip`, else OSC 52 |
| `D` | Delete the note (with the images no other note uses, and its line in the journal of its day) or an empty folder, after a y/n question on the footer line |
| `m` | Move the selected note or folder: a picker of the folders it can go to, filtered as you type; a name that is no folder yet makes one |
| `R` | Rename it: the prompt starts from the note's title or the folder's name |
| `T` | The note's task lines become todos, or a checklist again: `todos:` in its frontmatter (docs/format.md §12); the footer says which |
| `N` | A new folder in the current one; a name starting with `/` goes from the root |
| `s` | Sync now |
| `<` `>` | Narrower / wider list; dragging the divider with the mouse does the same |
| `?` | Every key, in the note's place (the whole screen on a narrow one). When they do not fit, `j` `k`, space, `g` `G` and the wheel scroll them and the last line says how many more there are; `?`, `q` or esc closes, any other key closes and does what it does |

- `l`, `o` and `i` come from `internal/mdparse`, a line scan that skips code and keeps source line numbers. Glamour has no way to map rendered lines back to the source.
- Backlinks ("Linked from") come from an in-memory scan (`internal/scan`), with no persisted index. Titles for `ctrl-p` come from the same scan, matched by nt's own subsequence scorer.
- At the footer's right, where the version goes otherwise (a message still comes first), as the Mac app's bottom right: `changed 2h ago · macbook`, when git's history last saw the note change and the host whose sync committed it (`gitsync.Changes` over `git log --name-only`, read only; `changed` and `by` in `nt _editor index`). Under a minute it is "just now", up to two days minutes or hours ago, then the date as todos say theirs; a commit nt did not make names no host; a note never synced shows nothing. The time is the sync's, not the save's: a note written since the last sync keeps its earlier line until sync commits it. No frontmatter stamp: one `updated` line changed on two devices would make every edit a conflict copy, and the journals' lines carry their own times.
- The browser polls once a second instead of using fsnotify: the note on screen, the folder and `status.json`. It catches edits, merges from sync and agents' writes alike, without a dependency.
- A search lists at most 500 lines, and its title says so when there are more. Enter before the lines are there searches at once and opens the first when it comes.
- Below 69 columns one pane shows: the list, or whatever has the keys. A screen that shrinks keeps the one with the keys.
- A link or a file goes to the OS's opener (`open`, `xdg-open`). Where that does not start, as on a server, the footer says so and the link is copied.
- While a picker is open the preview follows its highlighted row; Escape gives it back to the list.
- A search's words stay marked in the note, in `on-accent` on `accent`, in every note shown after
  it, as vim keeps its last search; Escape in the note takes the marks off. To search one note,
  `/` with its words and `j` `k` down the lines that are its.
- `i` opens an image with `image_viewer`, else Quick Look, else `xdg-open` on a Linux desktop, else `nt _image` (chafa, full screen) in the terminal.
- The mouse: dragging over the note selects its text, in `ink` on `accent` at a third over
  `ground` (the apps' selection; `theme.SelectionHex` blends it, a terminal cannot), within the note pane (the terminal's or tmux's own selection runs across both panes); `y` copies it without the margin, Escape clears it. Dragging the `│` divider resizes the list, the wheel scrolls the pane under the pointer, a click selects a row and a second click opens it, a click on the note gives it the focus. The width is kept in `browser.json` in the state folder, not in the notes repository. With the mouse captured, Shift-drag still gives the terminal's own selection.
- Deleting is plain: the files go, sync commits it, git keeps them. Other notes' links to a deleted note stay (the question says how many there are).
- Relative links in the preview are shown as repository paths (`tech/2026-10-26-nas.md`), the form `nt view` and `nt ls` take.

**The viewer** (`nt view <file>`, `nt <file>`). One file on the whole screen: the brand line with its title and path, the file, a footer with the keys and the scroll position. It needs no repository; links are shown from the repository when the file is in it, else from the working folder. A markdown file is rendered as in the browser's preview; any other text file is shown as written, line by line, wrapped only at the edge, with escape sequences and control characters left out; a file with a NUL byte in its first 8 KB is refused, as git and grep tell binary files. It takes the browser's reading keys: `f` and a label or a click follow a link (a note or a `.txt` file opens in the viewer, an image in `image_viewer` as `i` does, anything else, a folder or a URL with the OS), `b` goes back (at most 50), `o` and `i` list the outline and the images in the file's place, `ctrl-f` finds in the file as the browser's does, the mouse selects text and `y` copies it (else the path), `e` edits, `r` reloads, `q` or esc quits. It polls the file once a second and shows it again when it changes and nothing is selected.

- `nt paste` reads the clipboard with the OS: AppKit through `osascript` on macOS (a file copied in Finder, else PNG, else TIFF made PNG), `wl-paste` or `xclip` on Linux. A copied image file keeps its type and name; image data becomes PNG named `image` unless `--name` says otherwise. It writes under the repository lock and prints only the markdown line, so an editor can insert it.

**Todos** (`internal/todo`, docs/format.md §12). A todo is a task line, `- [ ] text due:YYYY-MM-DD`, in progress with `started:YYYY-MM-DD` (the box stays open, so every other viewer still shows an open task; listed first, drawn with the in-progress glyph `◐` in `accent`), in a `todo.md` or in a note whose frontmatter says `todos: true` (any other note's task lines are a checklist, docs/format.md §12); `nt todo add` and the browser add new ones to `## Inbox` in a `todo.md`: the root's, or a folder's (`--in work`, or the folder the browser is in). Like the backlinks they are read from the files each time, with no index: `todo.Collect` walks the notes (leaving out agent reports, conflict copies and hidden folders) and a change rewrites one line under the repository lock, only when the line is still as it was read.
- **Order:** open todos by due date, the overdue first, then the undated ones (the todo lists in file order, the root's first, then other notes newest first); done ones by their `done:` date, latest first.
- **Lists and sections** (added 2026-11-18, docs/format.md §12): every client shows which list and section a todo is in. The open todos that are due some day or in progress stay on top in the order above, each with where it is, short, at its side (`storscan › NA reimport`: the list's last folder, or a note's title, and the heading). The other open ones follow under a heading per list and section (`work/shell/storscan · NA reimport`, `todo.md · Inbox`; in `ink-muted`, never selected), in the file's order, with an empty line where the file has a blank line between two todos. Done ones keep the short form. `nt todo` prints the same, each row keeping its `path:line`; `--json` gives each todo's `section` and `para`. A new todo goes to Inbox unless a place is given: `--section`, or `--after` for the end of another todo's paragraph. In the views, adding with the selection on a todo under a heading puts the new one at the end of that todo's paragraph; anywhere else it goes to Inbox as before, and the place is always named before it is added. A picker has every list and section, and makes a new section from a name none has.
- **Dates in words:** `2d late` (in `warn`, so it reads without colour too), `today`, `tomorrow`, a weekday within the week, else `3 nov`. Input takes `YYYY-MM-DD`, `today`, `tomorrow`, `mon`…`sun` (the next one), `+3d`, `+2w`, `+1m`, and `none` to clear.
- **The browser's todos** (`x`, or the home list's Todos) are in the note's pane, the folder list staying as it was, as the Mac app's Todos view shows them: a line with how many are open and late, the open todos, then `▾ Done` and the done ones; each row `○` open, `◐` in progress or `✓` done in `done`, its text, the note it is in (a todo list by its path, any other by its title) in `ink-faint`, and the date at the right edge (for one in progress with no date, since when). Selecting the home list's Todos shows them there; enter, or `x` from anywhere, gives them the keys: `j` `k` move, `x`/space check or uncheck (the row stays in its list with its glyph turned until the ticks settle, 0.7 s after the last, so another `x` takes it back; then the list is read again and the selection is on the row that took its place, as in the Mac app), `i` in progress, or open again (a done one opens again in progress), `d` the due date (a prompt on the footer line; empty takes it away), `a` add one: with the selection on a todo under a heading, at the end of its paragraph; else to Inbox in the `todo.md` of the folder the browser is in (the root's from the journals and agent reports), or of the folder kept to. The prompt names the place (`todo in work/shell/storscan · NA reimport (tab: elsewhere):`), and `tab` there opens the places in the list pane (Inbox of the root's list and of the folder's, then every section of a `todo.md` that holds a todo, each with its open todos): the prompt says `todo in (a new name makes a section):`; typing narrows them, a name no section of the list has adds the row `new section "<name>" in <list>`, enter takes one and esc goes back, both to the todo's text, `f` keep to one folder's todos, at any depth (a picker of every note and the folders with open todos, each counting everything under it: a top-level folder with any, a deeper one when its own notes have some; the summary says `from <folder>/`), `e` edit the note at the todo, enter open the note at it, `X` fold or unfold Done, `D` delete the line after asking, `r` read again, `/` keep to the todos with the words typed, in their text or their note's name (the prompt says `todos:`, the summary `matching "…"`; enter keeps them and gives the keys back, esc in the prompt clears them), esc back to the list. A click selects a todo, a click on its glyph checks it, a second click opens its note. On a narrow screen they take the whole screen. A day's todos in the calendar (`x` there) stay a picker in the list pane.
- **nvim:** `<leader>tx` checks or unchecks the todo on the cursor line in the buffer, with the day from `nt _editor day`; `<leader>ti` marks it in progress (`started:`), or open again.
- **The calendar** (`c`) shows a month in the list pane, Monday first, 7 days of 4 columns (`list-min`). A day with a journal is in `ink`, one without in `ink-faint`, today in `accent`; `•` after a day with open todos due, in `warn` when that day has passed. Under the month, the selected day: its date, whether it has a journal, its todos (due or done that day) and its agent sessions. The preview shows the day's journal, or says it has none. Keys: `h` `l` day, `j` `k` week, `[` `]` month, `t` today, enter goes to the journal in the list, `e` edits it (starting it when missing), `x` the todo list of that day (a todo added there is due that day), `tab` to the journal, esc back; a click selects a day, a second click opens it. Journals and agent sessions are read with a few stat calls on every move and poll, the todos with `todo.Collect` in the background. It writes nothing but a journal `e` starts.

**Folders** (`internal/move`, docs/format.md §13). A move or a rename is one pass under the repository lock: it works out every file that moves (the note and the images only it uses, or all a folder holds) and every note whose links change, then moves the files and writes those notes. Links are read with `mdparse`, so code is left alone, and rewritten with `vault.RelLink`; legacy wikilinks to what moved become markdown links. `--dry-run` prints the same plan without writing. nt refuses while a note has unsaved changes in an editor (`.git/nt-edit`), since saving it afterwards would bring back the old path. The one link a move cannot fix, to an old path written on another device before the move reached it, `nt doctor` finds: `scan.BrokenLinks` checks every relative link and image, leaving out code, URLs, conflict copies and the journals' links to days without a journal or digest.

**Weekly digest** (`internal/weekly`, docs/format.md §7). `weekly/GGGG/GGGG-Www.md`, compiled before each sync commits by the one machine with `weekly = true`, like the agent digests on the one with `digest = true`: the week's new and changed notes, its todos, its agent sessions per project, and each day's Log lines. The changed notes come from `git log --since --until` over the week (read only: sync stays the only git writer); the rest from the files. It is written only when its bytes change, so a sync with nothing new makes no commit; a change a merge brings in reaches it on the next run. In a conflict the remote digest is taken and compiled again, as the agent digests are.

**Weekly summaries** (`internal/weekly/summary.go`, docs/format.md §7). A machine whose config names a tool (`[summary] tool = "claude"` at home, `"copilot"` at the office) writes, once a week is over, `weekly/GGGG/GGGG-Www-<host>.md`: what was written on that machine, in three short lists (Done, Decided, Open) that nt keeps to bold labels and plain bullets. That is read from git, the commits sync made there (`nt: <host> ·`), and from the reports with that host, so it needs no folders configured and a week written at work never reaches the tool at home. Sync runs it before the weekly digest, which shows every machine's summary; `nt week --summarize` writes one by hand. The tool is called as a one-shot command in a temp folder: `claude -p --tools "" --settings '{"disableAllHooks":true}' --no-session-persistence` with the week on stdin, or `copilot -p "<prompt and week>" --silent`, in a temp folder, so the call gets no session report. A failed call (offline, logged out) is logged and tried again an hour later; `nt doctor` checks the tool is there. nt itself still talks only to git and ssh: the tool is the person's, and opt-in.

**Settings** (`internal/config/settings.go`). `config.Settings` lists every key of the two config files: this machine's (`~/.config/nt/config.toml`) and the repository's (`.nt/config.toml`, shared through sync), each with its kind (true or false, a word from a list, text, a list, `HH:MM`, a duration) and what it does. A change edits that one line, a commented-out line that names the key, or a new line at the end of its table, keeping the comments and the rest of the file; the result must load, else nothing is written. The repository's file is written under the repository lock. `nt config set` and the browser's `,` share this. `,` shows the settings in the note's pane (the whole screen on a narrow one), the folder list staying as it was: a heading per file, then each setting's key, its value in `accent` and what it does. `j` `k` move, enter flips a true/false setting or asks for a value on the footer line, `e` opens the setting's file in `$EDITOR`, a click selects and a second click changes, esc goes back to the note; the selected setting's meaning is on the footer line. The browser takes a change at once where it can (theme, pins, the image viewer, its own sync); a change to the sync timer needs `nt install --sync`.

**nvim** (`internal/nvim`). A small Lua plugin for nvim 0.10 or later, carried inside the binary, so it always matches the `nt` that runs it. `nt install --nvim` writes it to `$XDG_DATA_HOME/nt/nvim` (`~/.local/share/nt/nvim`); a lazy.nvim config loads it with `{ dir = "~/.local/share/nt/nvim", name = "nt", lazy = false }`, and `require("nt").setup(opts)` changes `cmd`, `keys.paste` or `reload`. `nt doctor` warns when it is missing or older than `nt`. In a markdown note inside the repository it:
- maps `<leader>ip` to `nt paste` with a name prompt, the line going below the cursor;
- maps `<leader>tx` to checking or unchecking the todo on the cursor line, in the buffer (`nt _editor day` gives the date), and `<leader>ti` to marking it in progress, or open again;
- holds `.git/nt-edit` while a note has unsaved changes (`nt _editor hold`, until its input ends);
- reloads notes that changed on disk and have no unsaved changes, every 3 s in normal mode;
- starts a background sync when nvim exits after a note was written (`nt _editor kick`).

It finds the repository with `nt _editor repo`, never a fixed path, and does nothing outside it. Every action is the `nt` command line, so another editor's plugin needs only the same `_editor` calls and `nt paste`.

**Following links in the note** (`internal/tui/follow.go`). Glamour writes every link as an OSC 8 hyperlink carrying its target as written, so after each render nt reads which cells of which line belong to which link. A link to a file that is not there is drawn in `ink-faint` and struck through, so it reads as broken before a click says so. A click on a link follows it (a drag still selects text); `f` puts a label of one or two letters, on `accent`, over the first cells of each link on screen, one per target, and typing it follows; the notes under "Linked from" are hyperlinks too. A note opens at the heading its anchor names, a folder in the list, an image as `i` opens it, any other file or a URL with the OS. `b` goes back through the notes links were followed from (at most 50).

**The Claude app** (`internal/mcp`, added 2026-11-12). `nt mcp` is nt as a Model Context Protocol server on stdin and stdout, so the Claude desktop app reads, writes and reorganizes the notes in a chat. Claude Code and Copilot CLI keep using the skill (§3); the server is for the app, which runs no commands.

- **One binary, nt's own operations.** The server is a subcommand, not a second program: each tool calls what the command line calls (`internal/ops`, `internal/move`), so it writes under the repository lock, through temp files, with nt's names, and it is always the version of the nt that is installed. The protocol is written on the standard library: `initialize`, `ping`, `tools/list` and `tools/call`, one JSON object a line. Only protocol messages go to stdout; what goes wrong goes to stderr, which the app keeps in its log.
- **No git.** The server never runs git. A few seconds after the last write it starts `nt sync --background`, as closing an editor does, so a run of writes is one commit; the `sync` tool syncs now.
- **The tools**, fifteen, each with a description the model picks it by:

  | Tool | What it does |
  |---|---|
  | `list` | The folders and notes in a folder, newest first, with titles; `recursive` for a whole structure |
  | `search` | `nt s`: the lines that match, with path and line |
  | `note_read` | A note's markdown, its title and its `sha` |
  | `todo_list` | `nt todo`: open, done or all, each named `path:line@hash` |
  | `journal_add` | `nt a`: a timestamped line in today's journal |
  | `note_new` | `nt n` with the body, tags and images in one call: nt names the file and writes the frontmatter and title; a folder that is missing is made |
  | `note_append` | Markdown at the end of a note, or at the end of the section under a heading; images too |
  | `note_write` | The note's whole new text, written only when the note is still the one read (`sha`), as an editor's save (§8) |
  | `todo_add`, `todo_change` | `nt todo add`, in a folder's list and under a section when named; done, undo, start, stop, due (`none` clears) and remove; the answer has the todo's new name |
  | `folder_new` | `nt mkdir`, with the folders above it |
  | `move`, `rename` | `nt mv` and `nt rename`: links fixed, images along; `dry_run` says what would change |
  | `remove` | `nt rm`: a note with its unshared images and journal line, or an empty folder; `dry_run` |
  | `sync` | `nt sync` now |

  With `--read-only` the server has only `list`, `search`, `note_read` and `todo_list`.
- **How to write.** The server's instructions, which a client reads when it connects, end with the skill's writing style in short (§3: Simplified Technical English, lists for steps, tables for facts, GitHub alerts), worded as a recommendation: the person's own request, or the style a note already has, comes first (added 2026-11-25). After it come when and how to draw, with the skill's `drawing.svg` as the pattern, then the person's own style: the root's `style.md` in full, and the paths of the folders' ones, to read with `note_read` before writing there. They are read when the client connects, so a change to `style.md` holds from the next connection. A style note in a folder of `mcp.hide` is left out.
- **Images.** `note_new` and `note_append` take image files (svg, png, jpg, gif, webp; an SVG as text, the others as base64; at most 5 MB each). The text names each by its file name, `![alt](chart.svg)`; nt saves it as `assets/YYYY-MM-DD-chart.svg` beside the note (docs/format.md §3) and points the link there. An image the text does not name is added at the end.
- **What it refuses.** A path is a path from the root of the notes: an absolute path, one that leaves the repository (`..`, or a symlink that leads out) and a name that starts with a dot are refused, and nothing is written. A note is at most 1 MB. The agents' reports and the weekly digests are read, never written, and nothing moves into their folders. What a tool refuses comes back as the tool's error, in words the model can act on.
- **Hidden folders.** The machine setting `mcp.hide` lists folders the server is kept from, with all they hold: they are not listed, searched or read, their todos are not shown, and nothing is written, moved or renamed into, out of or around them. It is read on every call, so a change holds from the next one, and the server has no tool that changes a setting. A folder is hidden in any letter case and through a link inside the notes, and so is a name that nt would turn into its own. A plan of a move and the result of a sync count hidden notes and do not name them. `nt doctor` warns when a name in `mcp.hide` is no folder. The value is a list with commas, so a folder's name can have a space. A link to a hidden note in another note still shows as written.
- **Installing.** `nt install --mcp` writes the entry `nt` under `mcpServers` in the app's `claude_desktop_config.json` (`~/Library/Application Support/Claude/` on macOS), with this nt's full path, `mcp` as its argument and a `PATH` that finds git and rg, since the app starts it without the shell's; the rest of the file stays, and a file that is not JSON is left alone. The repository is the one nt's own config names. `nt doctor` says which nt the app runs and what it is kept from, and fails when that nt is gone.
- **Other clients** (added 2026-11-14). `nt install --mcp=<names>` writes the same server for the clients a comma list names, and `nt uninstall` takes the same names; `--read-only` holds for each named. `--mcp=all` writes for those on this machine and names the ones it left; a machine without the Claude app, a server, takes `--mcp=copilot` or `--mcp=all`. `internal/mcp` keeps them as a table:

  | Name | Client | Where | The entry |
  |------|--------|-------|-----------|
  | `claude` | the Claude app | `claude_desktop_config.json`, `mcpServers` | with a `PATH` |
  | `copilot` | Copilot CLI, and VS Code's Copilot, which reads the same file | `$COPILOT_HOME/mcp-config.json` (`~/.copilot/`), `mcpServers` | `"type": "local"`, `"tools": ["*"]` |
  | `claude-code` | Claude Code | its own `~/.claude.json`, which nt only reads: nt runs `claude mcp add-json --scope user` and `claude mcp remove` | `"type": "stdio"` |
  | `codex` | Codex CLI | `$CODEX_HOME/config.toml` (`~/.codex/`), the table `[mcp_servers.nt]` | `command`, `args` |
  | `gemini` | Gemini CLI | `~/.gemini/settings.json`, `mcpServers` | |
  | `cursor` | Cursor | `~/.cursor/mcp.json`, `mcpServers` | `"type": "stdio"`, with a `PATH` |

  A client that runs in a shell hands its own `PATH` on; the two apps get one in the entry. A client is on this machine when its folder is there (for Claude Code, `claude` on `PATH`). In Codex's `config.toml` nt changes only the lines of its own table, so comments and the rest stay, and a file that names the server in another form, or is not TOML, is left alone, as a JSON file with comments is. `nt doctor` has an `mcp` line for each client that runs nt, naming it. Claude Code and Copilot CLI also have the skill (`nt install --skill`), which runs nt's commands; the server is for a setup that wants nt's tools instead, and the two do not conflict. Not taken: ChatGPT's app, which starts no local server.

**Deferred:** multiple views.

## 5. Images and platforms
**Image opener.** Configurable as `image_viewer`. The default depends on the OS:

| Environment | Default |
|---|---|
| macOS | `qlmanage -p` (Quick Look), falling back to `open` |
| Linux with a desktop (`$DISPLAY` or `$WAYLAND_DISPLAY` set) | `xdg-open` |
| Linux, headless, or over ssh | `tmux display-popup -E 'chafa … ; read'`. chafa draws with text symbols in any terminal, or uses kitty/sixel where it can. Without tmux, the TUI is suspended and chafa runs full screen. |

**Inline images** (`internal/termimg`, proven in the phase 0 spike). An image alone on a line of a
top-level paragraph is drawn in the preview, and so is an HTML block holding only one `<img src>`
(wrapper tags allowed, as in GitHub READMEs); markdown is the form nt writes. An image inside a
sentence, a list or a table keeps its alt text, and a remote image stays a link because nt fetches
nothing.

- **How.** The kitty graphics protocol with Unicode placeholders. The image is sent once under an
  id; the preview carries rows of placeholder characters (U+10EEEE with row, column and id marks)
  whose 256-colour foreground carries the id. tmux stores the placeholders as ordinary text, so
  scrolling, splits and redraws work, and only the one-time transfer needs passthrough.
- **Where.** `inline_images = "auto"` (`nt view --images auto|on|off`) draws them in Ghostty and
  kitty: `TERM`/`TERM_PROGRAM`/`KITTY_WINDOW_ID` outside tmux, and tmux's
  `#{client_termname}`/`#{client_termtype}` inside it. Inside tmux it also needs
  `set -g allow-passthrough on`; when that is the only thing missing, the footer says so.
  Elsewhere (Terminal.app, a Linux console, tmux in an unknown tmux) images keep their alt text
  and `i`.
- **Behind a tmux nt cannot ask** (added 2026-11-25). On a host reached over ssh from a pane of
  tmux (flok's outer one shows a remote host that way), the host's tmux says its terminal is
  tmux, and nt cannot reach the server on the other side to learn more. `NT_OUTER_TMUX=<n>` in
  the environment there, 1 to 3, says how many such servers stand between and that the
  terminal behind them draws images: nt wraps each image once more for each. The host's own
  tmux is still checked for `allow-passthrough`; the far ones need it too. It belongs to how
  the host is reached, not to the machine, so it is an environment variable and no setting:
  `export NT_OUTER_TMUX=1` in the host's shell profile when it is always reached that way.
  `nt doctor` names it when it runs in tmux over ssh and finds no terminal that draws.
- **SVG.** Go draws PNG, JPEG and GIF itself. An SVG is drawn as a PNG by `rsvg-convert` (librsvg)
  at twice its size, read on stdin so it loads no other file. The PNG is kept in nt's state
  (`svg/<sha256 of the SVG>@2.png`), never in the notes, so each picture is drawn once on a
  machine. Without `rsvg-convert` an SVG keeps its alt text and `i`, and `nt doctor` says so.
- **Inside flok.** nt's tmux is a client in a pane of flok's outer tmux. flok publishes the outer
  socket as `FLOK_OUTER_SOCKET` in the inner server's global environment; when nt's tmux reports
  another tmux as its terminal, nt reads it (`tmux show-environment -g`), asks the outer server
  about its terminal and passthrough, and wraps image data once per server so each unpacks one
  layer. Without the variable (a flok release before it) images keep their alt text.
- **Size.** Its own size in cells, at most the preview width and one row less than the pane, shape
  kept. Cell pixels come from tmux or `TIOCGWINSZ`, else 10×20. PNG is sent as is; JPEG, GIF and
  anything over 1600 px is scaled and re-encoded as PNG. Files over 20 MB stay links.
- **Lifetime.** Data goes out one frame after the alternate screen is entered (the terminal keeps
  each screen's images apart), is sent again after the editor had the screen, gets a new
  placement (not new data) on resize, and is deleted when nt exits.
- **tmux drops output.** When its terminal falls behind (a burst of full frames is enough in a
  small window), tmux discards pending output, image data included, and later redraws only the
  text. 250 ms after sending, nt compares each server's `#{client_discarded}` with the value
  before; if it grew, the images go again, up to three times. Each process picks its own id
  high byte, so nt in another pane keeps its images.

**Builds** are cgo-free for darwin and linux, amd64 and arm64, the same matrix as flok.

**Background sync and notifications:**

| | macOS | Linux |
|---|---|---|
| Sync timer | launchd | systemd user timer |
| Notifications | `osascript` | `notify-send` |

## 6. Design language: the w4jnl family, set up from day one
Sources: `vink/docs/design-system/{README.md,tokens.json,fonts/}`, `vink/assets/brand/{README.md,gen.py}`,
`flok/assets/brand/README.md` (incl. `hero.html`, `render-hero.sh`), and flok's `internal/ui/{theme,brand}.go`,
`internal/cli/brand.go` and `internal/termtheme`. The rule from vink: *keep the bracket geometry
identical across tools; change only the glyph.*

**Mark.** Reuse the bracket path exactly as it is in gen.py: 24 grid, frame 1.6, cursor 4.8 × 2.2 at y 16.2.
- The glyph is two heavy text lines (stroke 2.9, a long one over a short one): a note being written at the cursor.
- The ASCII forms are `[≡▁]` and `⌈≡⌉`.
- `nt-mark-alert.svg` is the solid-tile state variant (conflict or sync error), to be used later by the menu bar.
- The final glyph is reviewed in Phase 0. A quill (the family's bird feather) is the alternative.

**Name and voice.**
- `nt` is always lowercase, and `[nt]` is the wordmark.
- Tagline: "plain markdown notes, synced by git".
- Voice follows vink's rules: short, technical sentences; no emoji, no exclamation marks.
- States are lowercase words. Keys and buttons are verbs. Errors say what is wrong and how to fix it. Times are shown relative first.

**Tokens.** `docs/design-system/tokens.json` uses vink's schema and family values (dark first, light complete):

| Tokens | Dark | Light |
|---|---|---|
| `ground` | `#14181A` | `#F6F8F8` |
| `surface`, `surface-sunk`, `line`, `line-strong` | vink's values | vink's values |
| `ink` / `ink-muted` / `ink-faint` | vink's values | vink's values |
| `accent` | `#3FD0D4` | `#0B7A7E` |
| `brand` | `#12999D` | `#12999D` |
| `mark` | as in vink | as in vink |

**nt's own state tokens.** Each state has its own glyph shape, so colour is never the only signal:

| Kind | State | Glyph | Colour |
|---|---|---|---|
| Sync | synced | `●` | `ok` `#5FC47A` |
| Sync | syncing | `◐◓◑◒` | `accent` |
| Sync | ↑N unpushed | — | `ink-muted` |
| Sync | offline | `◌` | `warn` `#E8963C` |
| Sync | conflict / error | `◆` | `alert` `#F0645A` |
| Agent report | in-progress | spinner | cyan |
| Agent report | done | `✓` | green |
| Agent report | blocked | `●` | orange |
| Agent report | failed | `◆` | red |
| Agent report | abandoned | `○` | muted |

The agent report glyphs are the same as flok's, so a report looks the same in flok's sidebar, in `nt` and in the digest. On GitHub the digest shows glyph + word.

**Theme in code.**
- `internal/theme` maps the tokens to Lip Gloss v2 colours.
- Dark or light is detected with OSC 11 (port of flok's `termtheme`; tmux handling included). A `[theme] mode = auto|dark|light` setting overrides it.
- `internal/render` builds a **Glamour style from the same tokens**: accent headings, links and code on `surface-sunk`, quotes in `ink-muted` with a `line` rule. Two blocks it draws itself, in Glamour's look, through a marker Glamour carries: fenced code (a line breaks at the block's edge, never at a word), tables (a column is at least its longest word wide, the room left shared by how much each column has to wrap; when the words do not fit, one longer than ten cells breaks at the edge so the prose columns keep room) and alerts (`> [!NOTE]`: a rule down the left in the kind's colour, the kind's word bold in it as the title, the body rendered as the note is, in ink; note and important in `accent`, tip in `ok`, warning in `warn`, caution in `alert`). Glamour's own table takes cells from the widest column with no notion of a word, so "High" lost its last letter to the next line.
- `nt theme --glamour` writes `~/.config/nt/glamour-{dark,light}.json`, so `glow -s` and the `v` key render notes in the same style.

**TUI rules** (the simplicity budget):
- **Screen:** one brand line `[nt]` at the top left, two panes, one status/footer line.
- **Selection:** a `▎` accent bar plus a `surface` background. This is the terminal version of the family's 6px accent bar.
- **Interaction:** no modals. Prompts are a single line at the bottom, and only one picker is open at a time.
- **Footer hints:** the key in `accent`, the verb in `ink-muted`. The right end shows the last message, else when the note on screen last changed and from which machine (`changed 2h ago · macbook`), else nt's version (`nt 0.1.0`), in `ink-faint` when the hints leave room.
- **Colour:** off when `NO_COLOR` is set or output is not a TTY.

**CLI.**
- `nt version` and the `nt doctor` header print the ASCII lockup. Example:
  ```
  [≡▁] nt 0.1.0 · plain markdown notes, synced by git
  ```
  The status line looks like `[≡▁] nt · 214 notes · ● synced · ✓ 3 agents today`.
- Tables in the CLI show state words with their glyph.

**Repo files.**
- `docs/design-system/README.md`: voice, mark, family, colour, type, TUI rules, CLI and assets, in vink's structure.
- `docs/design-system/tokens.json`.
- `docs/design-system/fonts/`: JetBrains Mono 400/700/800 and OFL, copied from vink.
- `assets/brand/`:
  - `README.md` and `gen.py`, adapted from vink's: one geometry, text outlined from JetBrains Mono.
  - Marks in four inks (`currentColor`, teal, cyan, alert) and lockups, with and without the tagline.
  - `[nt]` wordmark, favicon, avatar (460) and app icon (512, for the later Mac/iOS apps).
  - Hero 1280×320 and social card 1280×640, rendered by `hero.html` and `render-hero.sh` (flok's).
- README hero banner and `CLAUDE.md` (conventions, voice, and pointers to the design system).

## 7. Code layout
Go 1.27. Charm v2: `charm.land/bubbletea/v2`, `lipgloss/v2`, `bubbles/v2`, `glamour/v2`.
TOML parsing via BurntSushi. Markdown via goldmark v1 with GFM and `go.abhg.dev/goldmark/{frontmatter,wikilink}`. Fuzzy matching via `sahilm/fuzzy`.
```
cmd/nt/main.go
internal/cli        dispatch like flok/internal/cli/root.go; --json
internal/config     repo .nt/config.toml + machine ~/.config/nt/config.toml (repo path, sync.interval, image_viewer)
internal/vault      paths, slugs, day_starts, templates, atomic write under the repo lock, journal append/link
internal/mdparse    title, links, images, headings (goldmark); wikilink read support
internal/scan       in-memory backlinks/titles (no persisted index)
internal/search     rg --json wrapper, fuzzy titles
internal/gitsync    cycle above, conflict resolver, status.json, launchd/systemd unit install, notify
internal/agents     flok's records into reports, nt agent write, sid map, digest, old hooks' remover
internal/todo       todos: parse task lines, collect, sort, dates in words, add/check/due/remove one line
internal/move       mv, rename, mkdir: move files and rewrite the links to and in them, under the lock
internal/weekly     the weekly digest: compile a week from its journals, notes, todos and agent reports
skills/             skills/nt/SKILL.md, embedded; nt install --skill
internal/theme      tokens → lipgloss v2 styles, state glyphs; termtheme (OSC 11) ported from flok
internal/render     glamour: style from tokens, strip frontmatter, rewrite [[x]] → links, width
internal/termimg    kitty graphics: detect, size, send, placeholder rows (inline images)
internal/tui        two panes, keys, pickers, ExecProcess
internal/importer   hidden one-shot: Obsidian → nt
internal/editor     $VISUAL / $EDITOR hand-off with +line, shared by the CLI and the TUI
internal/clip       the clipboard's image for nt paste: AppKit via osascript, wl-paste, xclip
internal/nvim       the nvim plugin (Lua, embedded) and nt install --nvim
internal/mcp        nt mcp: the MCP server for the Claude app, its tools over internal/ops, nt install --mcp
assets/brand/ · docs/design-system/ · docs/{research,format}.md · skills/nt/SKILL.md
scripts/e2e/ · CLAUDE.md · README.md (hero) · Makefile · .github/workflows/ci.yml
assets/demo/ (scene.sh, *.tape, record.sh, ghostty.sh) → assets/readme/*.gif   the README recordings
CONTRIBUTING.md · SECURITY.md · .github/ISSUE_TEMPLATE/ · .github/dependabot.yml
scripts/release.sh · CHANGELOG.md · .github/workflows/release.yml   tag, tarballs, Homebrew tap bump
scripts/install.sh                                                  a release's binary into ~/.local/bin, checked (Linux, macOS)
app/macos/          the Mac app (§8): project.yml (XcodeGen), Nt/ (SwiftUI), NtTests/, and editor/,
                    CodeMirror with nt's live preview, built into Nt/Resources/editor
```

## 8. Mac app (phase 6)
A second client of the same repository, never another store: the files stay the truth, git stays
the sync, and `nt sync` stays the one git writer on the Mac. The app never runs git.

**Reading and writing.**
- It bundles the `nt` it was built with, universal, in `Contents/Helpers/nt`, so the app and the
  format cannot drift. `NT_BIN` points it at another one.
- It reads files itself. `nt _editor index` gives it the folders, every note's title, the notes
  that link to each, when each last changed and from which machine (`changed`, `by`: git's
  history, §4), the day as nt counts it, the pins and where `status.json` is. FSEvents on the
  repository and on the state folder tell it when to read again.
- Everything that writes goes through nt, with `--json`: `t`, `a`, `n`, `todo`, `paste`, `mv`,
  `config set`, `sync`, and `_editor save` for the note's text.
- **Saving** keeps the rules of docs/format.md §10 as the nvim plugin does.
  - While the note has unsaved changes the app runs `nt _editor hold`, so `.git/nt-edit` is held
    and sync commits but does not merge under them.
  - A second after the typing stops, before another note opens, when the app goes to the
    background and before it quits, the text goes to `nt _editor save <note> --base <sha256>` on
    its input. nt writes it under the repository lock through a temp file, but only when the file
    is still the one the editor read (the SHA-256 of its bytes).
  - When another writer changed it since (`nt a`, a todo, a sync's merge, another editor), nt
    writes nothing and hands the file back. The page lays that version under the person's
    changes, line by line, and saves the result. When both changed the same line, the person's
    text is saved with `--keep` and the other version kept beside it as a conflict copy (§3,
    format), and a message says so.
  - When the file is not there any more, renamed or deleted by another writer, `_editor save` with
    a base and without `--keep` writes nothing and answers `gone`. The note then takes no writing,
    and a bar above it keeps it as a new note, under the name it had, or closes it. While the app
    itself renames, moves or deletes, the note is held as it is.
  - A note keeps the line breaks it came with (`\r\n`).
  - Once everything is saved the hold goes; 30 s later, or when the person leaves the app,
    `nt _editor kick` starts a sync. A note that changed on disk while unchanged in the app is laid
    in place the same way, keeping the cursor.
  - The editor's page lives as long as the app, so closing the window loses nothing. A save that
    fails is retried, and says so until it works; Quit waits for it, at most 10 s, and when the
    note is not saved asks each time: Cancel, or Quit Anyway.
  - Digests, the day's (`type: digest`) and the week's (`type: weekly`), are read-only: nt writes
    them again whenever their notes change. The bottom line says so.
- Not sandboxed and not on the Mac App Store: it reaches the repository where it is, runs nt and
  takes flocks. It ships Developer ID signed and notarized, as a DMG and a Homebrew cask.
- **Shipping** (`scripts/mac-release.sh <version>`, which `scripts/release.sh` runs before it
  tags). It ships on its own, apart from the command line: `brew install --cask
  w4jnl/tap/nt-app`, or the DMG on the GitHub release; its version is the nt it bundles.
  - nt is built for both architectures stamped `v<version>`, the app in Release for both, with
    `MARKETING_VERSION` the version and the build number rising with it (0.5.1 → 501).
  - The bundled nt, then the app, are signed with the team's Developer ID Application
    certificate, with the hardened runtime and a secure timestamp. The app needs no exceptions
    to the runtime and no entitlements.
  - The app is notarized on its own and stapled, so the copy dragged to Applications carries its
    ticket; then the DMG (the app and a link to Applications) is signed, notarized and stapled.
    `notarytool` signs in with a team App Store Connect API key with the Developer role (in
    `Local.xcconfig`, never committed); on anything but Accepted the script prints Apple's log.
  - It checks both as Gatekeeper does (`spctl`: "Notarized Developer ID"; `stapler validate`)
    before release.sh tags. After the tag, release.sh adds the DMG to the GitHub release and
    writes `Casks/nt-app.rb` beside the formula in the tap: macOS 26 or later, `zap` for the
    app's own files, a caveat that it works on a repository nt set up. `NT_NO_APP=1` releases
    the command line alone.
  - The app does not update itself: `brew upgrade --cask nt-app`, or a new DMG.
- Nothing leaves the Mac. The editor page's content policy allows only the app's own files and
  `nt-asset:`, the repository's files (and the folder of a file opened from outside it), so a
  remote image in a note shows its alt text.

**The window.** Two columns, quiet, in the manner of Typora.
- The sidebar: Open (⌘P), Today, the views (Todos with its open count, Calendar, Weekly,
  Agents), then the folders: the pinned ones in their order, a rule, the rest, then the notes at
  the root. An agent report shows its machine where a note shows its day. In the order nt lists
  them (§4, Order): folders A to Z, then dated ones newest first; notes newest first with their
  day in mono; an agents day's digest first, then its sessions by when they began (`created`, in
  `nt _editor index`), the latest first; journals by year; `assets/` hidden. Folders start
  closed, and only the ones the person opened stay open, kept on the Mac (UserDefaults), never
  in the repository; opening a note does not open its folders. The sync state is at its foot as glyph and word, both in the
  state's colour when it needs looking at (offline, a conflict, a refused key, an error), with one
  line under it saying why, and "last synced 3d ago" once that is more than a day; a click syncs
  now. In a conflict, with a refused key or after an error the click opens a menu instead
  (`SyncMenu`, on iPhone and iPad too): each note or image changed on two devices, to open it,
  open its copy or delete the copy (asked first; then it syncs), or the whole message, to copy;
  and Sync Now. The badge stays out of the toolbar, which would draw it as a glass button. View › Hide Sidebar (⌃⌘S) or the
  toolbar's button hides the sidebar.
- The note: the view's whole width, 40 px inside its edges, as the terminal and vim give it.
  The toolbar says where the note is (folders › title) and
  searches. At the bottom right, when the note last changed and from which machine, as the
  terminal says it under the note (§4), then the word count, on the ground so the note's last
  lines pass under it, not through it. Above it, over the note and over the views in its place, are the messages: what was
  done shows for four seconds; what went wrong (`◆`) stays until it is dismissed or works again.
  VoiceOver reads both.
- Open (⌘P) is one field: fuzzy titles first, scored as the terminal picker scores them, then the
  lines that match (`nt s`), then "New note" with what was typed as its title, when no title is
  exactly that. Return opens the note, the cursor at the line for a text match, and the words
  searched for marked in `on-accent` on `accent`, as the terminal marks them; typing or Escape
  takes the marks off. Return pressed while the lines are still searched for waits for them, unless
  a title matches or the arrows chose a row. Search (⇧⌘F) is the same field for text only. Both leave task lines out: Todos finds those, and while Todos is
  shown ⇧⌘F and the toolbar's glass go to its own field. Today is ⌘T, Sync Now ⌥⌘S. Today
  is the new day's journal at midnight, or, when nt's day begins later (`day_starts`), when the app
  next comes to the front; yesterday's on screen is then a note as any other.
- A markdown file opened from Finder, the Dock or `open -a nt` opens as its note when it is in
  the repository, and the window comes forward. One from elsewhere opens alone, the sidebar
  hidden until a note from the repository opens again: the toolbar says its folder by its full
  path (`~/Desktop › Title`, the title its H1 or its name), links and images beside it work
  (the asset handler serves that folder too, nothing above it), and it is saved as a note is,
  `nt _editor save --outside <path>`, compared with what the editor read and without the
  repository's lock, which guards only the repository; a conflict copy goes beside it. It has
  no backlinks, no changed line, no todos, no pasted images, and it is not in Recent. The app
  lists itself for markdown (`net.daringfireball.markdown`, Editor, rank Alternate), so Finder's
  Open With offers it and Get Info › Open with › Change All makes it the default; it does not
  claim every `.md` on the Mac by itself (added 2026-11-06).
- The File menu: New Note… (⌘N), New Todo… (⇧⌘N), Add to Today…, then Today, Open…, Search…,
  Rename…, Move…, Delete… (the folder selected, else the note on screen) and Sync Now. View has
  Text Size. One that shows something in the window opens the window first. New Todo… asks for the text and adds it under Inbox in the `todo.md` of
  the folder ⌘N would use, or the root's when that is the journals', the agents' or the weekly
  folder (added 2026-10-30).
- New note (⌘N) is the same field for a title: `nt n` makes the note in the folder selected in
  the sidebar, else in the folder of the one on screen (nt's default folder from a journal, an
  agent report, a digest or the root), links it from today's journal and opens it with the
  cursor at its end.
- **Notes and folders** (added 2026-10-28). A folder in the sidebar selects, as the place for
  ⌘N; the note on screen stays. A right-click on a folder has New Note…, New Folder…, New
  Todo… (into its `todo.md`; not in the journals', agents' or weekly folder), Rename…, Move… and
  Delete…; on a note Rename…, Move…, Todos in this note (a tick: its task lines are todos,
  `todos:` in its frontmatter, through `nt todo on|off`) and Delete…; on the Folders heading New Note…, New
  Folder… and New Todo… at the root. They ask first, in an alert or a sheet of folders (a name that is no
  folder yet makes one), and go through `nt n`, `nt mkdir`, `nt rename`, `nt mv` and `nt rm`:
  a delete says what goes with it and how many notes link to it. The journals, the agents'
  reports and the digests are not renamed or moved.
- Reading mode (⌘E, View; the book or pencil in the toolbar, a book while reading; added
  2026-11-21) shows the note for reading: a click places no cursor, so no line turns back into
  its markdown, and nothing is typed, pasted or dropped. Links and tags answer a plain click,
  a task's box still ticks, and text selects and copies, in a table too (2026-12-03): a table
  is one drawn block, so while reading its mouse is the browser's, and a part of it copies as
  its text, a tab between cells. The switch stays as set on this Mac
  (UserDefaults, off at first) for the notes opened after; a note just made opens for writing.
  A digest is always for reading. The page does it (`window.nt.reading`): its content is not
  editable while it is on.
- The sidebar shows where the note on screen is (changed 2026-11-25): opening a note, from
  Open, a search, a link or Back, opens its folders in the sidebar, selects its row and
  scrolls the list to it. Folders the person closed stay closed until a note in them opens.
- Focus mode (⇧⌘L, View) hides the sidebar and dims every paragraph but the one being written;
  turned off, the sidebar comes back as it was.
- Back (⌘[, View; the chevron before the folders in the toolbar) returns to the note a link or
  a "Linked from" line was followed from, scrolled as it was, as the terminal's `b` does (at
  most 50; `Workspace.history`). It is dimmed when there is none. While the note has the
  keyboard the page hands ⌘[ to the app, which CodeMirror binds to outdent (Shift-Tab still
  does). A note renamed or moved keeps
  its place in the history, a deleted one leaves it, and a note gone since is skipped. Opening a
  note from the sidebar, Todos, the calendar or Open is a choice from a list, not a jump, so it
  is not remembered.

- A link to a file that is no note opens it in its app when it is a picture, a PDF, sound, film or
  plain text; anything else can be a program, and is shown in Finder.
- With Reduce Motion the sync spinner, the menu bar's alert mark, the list's scrolling and the
  fades in the note stand still.

**The views**, in the note's place; the note on screen is saved first.
- **Todos** is the terminal browser's todo list: every open todo, the ones in progress first
  (`◐` in `accent`, counted in the summary), then overdue first, with its date in words (`3d
  late` in `warn`, `fri`) and where it is (`storscan › NA reimport`); the open ones with no
  date that are not in progress under a heading per list and section, with a gap between a
  section's paragraphs (§4, Todos: Lists and sections); then the done ones under Done. Search
  todos, in the toolbar, keeps to the todos with the words typed, in their text or their note's
  name, as `/` does in the browser's todos. A field adds one (`due:fri` in the text sets its date): to Inbox in the root's `todo.md`, or
  the kept folder's; with a todo under a heading selected, to the end of its paragraph. The
  field's right end names the place and is a menu (added 2026-11-18): every todo list there is
  with its sections, New Section…, which asks for a name in an alert and makes the section in
  the list in use when the todo is added, and, once a place is chosen, By the Selection, which
  takes the choice back. A click on `○`
  checks it: the glyph turns at once with a small pop and the text fades, and the row stays in
  its place until the ticks settle, 0.7 s after the last, so a slip can be taken back;
  then it moves to Done, or back up to the open ones (no movement with Reduce Motion). The
  selection goes on to the next open todo; arrows move, space checks, `i` starts or stops it, `d` sets the due date in place, Return or a double click
  opens the note at the todo. The row's menu (a right click, a long press on iPhone and iPad)
  has Done, Start or Stop, Set, Change or Remove Due Date, and Open Note. In the note, a click
  on a task's box ticks it and an Option-click starts or stops it. Everything goes through `nt todo … --json`, which gives each
  todo's `when` and `late`, so the app words dates as the browser does.
- **Calendar** is the month, Monday first, beside the day chosen in it. A day with a journal is
  `ink`, today `accent`, `•` under a day with open todos due (`warn` once it has passed). The
  day: its journal and the lines of its Log, its agent sessions, its todos due or done, or the
  next one due. Arrows move the day, ‹ › the month; a second click or Return opens the journal.
- **Weekly** opens the newest weekly digest, read-only; without one it says which setting makes
  them.
- **Agents** is the sessions of the last 14 days, newest first, and in a day the latest session
  first, from every machine: the state's
  glyph, the project and summary, the machine and the state in words. A click opens the report;
  a day's `digest` opens its digest. Reports are read from their frontmatter, never written.

**The menu bar and capture.** The window can close; nt stays in the menu bar.
- The item is nt's mark as a template image. While sync needs you (a conflict, a refused key,
  an error; offline is not one) it is the solid alert mark, alternating with the plain one every 1150 ms
  until the app comes to the front.
- Its menu: the sync state as glyph and word; Add to Today… with the capture shortcut beside it;
  New Todo…; the three notes opened last (kept on the Mac, UserDefaults), each with its folder;
  Sync Now; Open nt; Settings… (⌘,); Quit nt.
- The capture shortcut, ⌥⌘Space unless changed, opens a field over whatever is in front, from a
  global hot key (Carbon's `RegisterEventHotKey`, no accessibility permission). Return adds the
  line to today's journal (`nt a`), Shift-Return makes it a todo (`nt todo add`; `due:fri` in the
  text sets its date); New todo… opens it the other way round. Tab opens the folders a todo
  can go to under the field (added 2026-10-31): the root's `todo.md` first, then every folder
  that takes todos (not the journals', agents' or weekly folder, assets or a hidden one), each
  with its open todos, and after each list the sections its `todo.md` has besides Inbox (`work ·
  NA reimport`; added 2026-11-18); typing narrows them as Open does, and adds a last row, New
  section “<name>” in the list chosen so far, unless that list has one; ↑↓ chooses, Return or Tab takes one
  and makes the line a todo there (`nt todo add --in --section`), esc goes back to the text and keeps the
  folder. Each time the panel opens it starts at the root. Under the field: the file and
  section it goes to and the keys. Once added it says where, "Added to Tuesday 28 October at
  11:42 · Log", and goes after a moment; esc or a click elsewhere closes it. When nt cannot, it
  says why and keeps the text.
- macOS keeps ⌥⌘Space for the Finder search window and ⌘Space for Spotlight unless they are
  turned off; Settings says so for the shortcut chosen, from `com.apple.symbolichotkeys`, and
  links to Keyboard Shortcuts.

**Settings** (⌘,). Two tabs.
- **nt**: `nt config --json`, a section for this Mac's file and one for the repository's, each
  setting's key in mono, a control by its kind (a switch, a menu of its words, a field checked on
  Return or on leaving it) and what it does. A change goes through `nt config set`; what nt will
  not take it says under the setting, and the value stays. A change of `repo` starts the app over
  on the new repository; of the folders, pins, `day_starts` or `default_folder`, it reads the
  repository again.
- **App**, kept on the Mac: the capture shortcut, recorded from the next key pressed with ⌘, ⌥
  or ⌃ (esc keeps the old one, Reset goes back to ⌥⌘Space), and the note's text size (the
  editor page's zoom).

**The editor.** CodeMirror 6 in a WKWebView, as MarkEdit does it, with nt's live preview
(`app/macos/editor/src/livepreview.js`). The note is its markdown, byte for byte, and reads as
rendered text.
- A line's markdown shows only while the cursor is on it, faint. A heading's `#` marks then hang
  in the left margin, so the text never moves.
- The frontmatter folds to one mono line: the long date and the tags. A click opens it. A
  journal's folds to nothing; its heading is the date.
- Links are accent and underlined, and a click follows them (Command-click on the line being
  edited). A link to nothing is struck through in `ink-faint`, its target in the tooltip.
- An image alone on its line is drawn from the repository, its alt text as the caption;
  elsewhere it shows its alt text, as in the terminal (§5).
- Tasks are `○` and `✓`; a done one is muted; `due:` and `done:` in mono. A click checks one,
  adding `done:` with the day from `nt _editor day`, or opens it again, as §12 of the format and
  the nvim plugin do. A journal line's `HH:MM` is mono too.
- Editing is CodeMirror's: its own undo history (Edit › Undo goes to it), Return continuing a
  list or a task, Tab indenting.
- Find in Note (Edit menu, ⌘F): a bar above the note, a field like the sidebar's Open field,
  `2 of 7` or `no match` in mono beside it, `‹` `›` and `×`. The words typed are marked in the
  note as a search's are and the cursor goes to the first hit from where it was; Return the next,
  ⇧Return the one before, round the ends; Escape or `×` closes the bar and takes the marks off.
  Find Next (⌘G) and Find Previous (⇧⌘G) do the same from the note. The words are taken as
  written, not as a pattern, in tables too; the hit the find is on has a ring in `ink`. A change
  to the note keeps them and counts again. Another note closes it. In Todos ⌘F goes to Search
  todos; in Calendar and Agents it is dimmed.
- A task's box is named after its text for VoiceOver; while reading, Tab goes from box to box and
  Space ticks one.
- An image pasted or dropped on the note goes to `nt paste <note> --from <file>`: it is saved as
  `assets/YYYY-MM-DD-<name>.<ext>` beside the note, named after its file, and its line goes on a
  line of its own at the cursor or where it was dropped.
- Code blocks are mono on `surface-sunk`, the language at the top right and, beside it, the copy
  glyph (two squares): a click puts the block's code on the pasteboard and shows a check in
  `ok` for a moment. A line longer than the block breaks at its edge, every line at the same
  column, as in the terminal and in vim, so a table of output keeps its columns; never at a
  word. A table's column is at least its longest word wide, as in the terminal; a table wider
  than the note scrolls sideways instead of squeezing a column to a letter a line. An alert
  (`> [!NOTE]`) is its quote on the kind's `-soft` fill with the kind's colour down the left and
  the tag drawn as a title in that colour, the body in `ink`; on the cursor's line the tag shows
  as written. Text selected in
  the note is the system's selection, `accent` at a third over the text, drawn over every
  background, a code block's too. Code in a language the
  page knows (shell, go, python, javascript and typescript, json, yaml, swift, sql, css, html,
  rust, c and c++) is coloured as the terminal colours it (§5, Chroma): keywords and types in
  `accent`, strings in `ok`, numbers in `warn`, comments and operators muted, functions bold;
  another language, or none, stays plain. A table is drawn as one while the cursor is outside
  it, its header set apart and its cells' code, emphasis and links kept; with the cursor on it,
  its source in mono.
- Math as pandoc writes it: `$x$` inline (a `$` with a character right after it opens, one with
  a character before it and no digit after closes, so "$5 and $10" stays money) and `$$ … $$` on
  lines of its own as a block, drawn by KaTeX in `ink`; with the cursor on it, its source in
  mono. A mermaid fence is drawn as a diagram in nt's colours, light and dark, while the cursor
  is outside it; on it, its source. The terminal shows both as their source.
- "Linked from" follows the note, as in the terminal browser.
- esbuild builds the page into `Nt/Resources/editor`: `editor.js` (CodeMirror, its language
  parsers and KaTeX), `mermaid.js` (loaded only when a note has a diagram), `katex.css` with its
  fonts, and `LICENSES.txt` (MIT, every package bundled), all committed, so building the app
  needs no Node. They are the app's third-party code: pinned, and reviewed on update.

**Steps**, each usable and each ending at a review gate:
0. **Design.** An HTML mockup of the views in both themes, iterated with the person. Done.
1. **The reader.** The project, the bundled nt, the sidebar, Today, the editor read-only in live
   preview, links, Linked from, Open and Search, the sync state. Done.
2. **Writing.** Editing with autosave under the rules above, a new note (⌘N), tasks checked in
   the text, images pasted and dropped (`nt paste --from <file>`), focus mode (⇧⌘L). Done.
3. **The views.** Todos, Calendar, Weekly, Agents. Done.
4. **Menu bar and capture.** The menu bar item (the template mark, its alert variant while sync
   needs you), a global hotkey (⌥⌘Space) that adds one line to today or a todo, and Settings:
   nt's through `nt config`, the app's own in UserDefaults. Done.
5. **Shipping.** Developer ID signing, notarization, the DMG on the GitHub release,
   `brew install --cask w4jnl/tap/nt-app`. Done: 0.5.1, 2026-10-28.

**Later**, kept for after the app has been used a while (nothing here is planned yet):
- **First run without the command line.** Make or clone the notes repository from the app
  (`nt init`, `nt init --clone`) with its bundled nt, so it stands on its own.
- **The background sync from Settings,** with the bundled nt or the one on PATH
  (`nt install --sync`); today it comes from the command line.
- **⌘K, the command palette**, every verb of the command line; in the first plan, not built.
- **Typewriter scrolling and focus mode's defaults** in Settings; in the first plan, not built.
- **The capture shortcut's default.** macOS keeps ⌥⌘Space for the Finder search window unless
  it is turned off; Settings says so. Another default may serve better once it has been used.
- **The calendar's day:** tick its todos there too, as in Todos.
- **The DMG:** a background and the icons laid out.
- **Tests:** the Swift tests run inside the app and write its UserDefaults (the notes opened
  last, the open folders); give them their own suite. `-NTOpen` can lose to today's journal
  opening after it; open it after today.

## 9. iOS app (phase 7)
nt on iPhone and iPad, one app: the Mac app without the menu bar. It is a third client of the
repository and keeps its rules: the files are the truth, git is the sync, and the only network is
git over ssh to the person's remote. The design: https://claude.ai/artifact/SWFxEaHFJY9yLA96KZwWVd
(private).

**Decided (2026-10-28).**
- **Real git on the phone.**
  - The phone keeps a full clone and syncs it with libgit2 over ssh.
  - The key is made on the phone (ECDSA P-256, CryptoKit; the private half stays in the
    Keychain) and is added to the notes repository on GitHub as a deploy key with write access.
  - GitHub's host keys are pinned.
  - go-git cannot merge (it fast-forwards only), so it does not replace `git merge`.
- **nt's own Go code inside the app**, compiled with gomobile, so the phone writes exactly as
  the command line does: the iOS form of the Mac app bundling its `nt`.
- **The first version:** reading, capture, todos and editing.
- **Devices:** iPhone and iPad.

**The screens.**
- **Layout.** On iPad, the sidebar beside the note (`NavigationSplitView`); on iPhone, one stack
  from the home list.
- **The home list,** as the Mac sidebar:
  - Today, Todos with the open and late counts, Calendar, Weekly, Agents;
  - the pinned folders, then the folders;
  - search: titles, then the lines that match, task lines left out (Todos finds those); a line
    opens its note with the words marked, as on the Mac; Find in Note… in the note's menu is the
    Mac's find bar (§8) above the note, Return the next hit;
  - the sync state at the foot, as glyph and word; a tap syncs.
- **The note** is the Mac app's editor page in a `WKWebView`.
  - It has a narrower column and margins under 600 pt.
  - Under its title: on iPad its folders, then `changed 2h ago · macbook` as the terminal and
    the Mac say it (§4); on iPhone the changed line alone.
  - A bar above the keyboard: a task, a heading, a link, a photo, undo, redo, done.
  - Reading mode, as on the Mac (§8): a book or a pencil in the note's bar, beside its ⋯ (⌘E
    on a keyboard). Here it is on at first, so a tap while reading brings no keyboard up. A
    double tap on the text starts writing where it lands, and when the keyboard goes (done)
    the note is for reading again; the pencil keeps notes open for writing, as before.
  - A tap follows a link. On the line being edited the link shows an "open" chip in place of
    the Mac's Command-click.
  - On an iPad a link opens in place and Back, a chevron at the left of the note's bar (⌘[ on a
    keyboard), returns as on the Mac. On an iPhone the stack's Back does.
- **Views:** Todos, Calendar, Weekly and Agents, shared with the Mac app. Todos has Search todos
  under its title, as the home list has its search.
- **Capture:**
  - a + button opens a sheet: Return adds the line to today, and a switch makes it a todo
    (`due:fri` sets its date); for a todo, the row In under the switch is a menu of the todo
    lists and their sections, with New Section… (added 2026-11-18), as the Todos view's field has;
  - App Intents "Add to today" and "New todo" for Shortcuts, Siri, Spotlight and the Action
    button.
- **The first run:**
  1. The repository address and the device's name (the host in commits and reports).
  2. The phone's key, with Copy and where to paste it on GitHub.
  3. Clone.
- **Settings:** the device's name, the repository and its key, the shared settings of
  `.nt/config.toml`, and the text size.
- **Voice**, on the phone and offline.
  - **Free with the keyboard:** its microphone works in the capture sheet and in the note.
  - **The keyboard bar's mic** dictates at the cursor: each piece goes in once the model has
    settled it, with a space where one is needed; the words it may still change show faintly
    at the cursor. A second tap, or letting the keyboard go, stops it; held, it chooses the
    language, whose code (EN, NL, SK) shows under it.
  - **The capture sheet's mic** talks a note instead of typing ("Talk a note"), after adding
    what was typed. It listens until stopped, and each pause (1.5 s with every word settled)
    adds what was said as a line to today's Log, through `nt a`. Done adds the last words,
    Cancel drops them; the lines added stay. A line that could not be added stays on the sheet;
    Done tries it again, and the sheet stays open until every line is in.
  - A call, another app or a lost microphone ends the listening: the words heard are kept, and nt
    says why it stopped. The phone does not lock itself while it listens.
  - **Language:** English, Nederlands and Slovenčina, chosen beside the capture sheet's mic, on
    Talk a note, or in the bar mic's menu, since speech is not told its language by itself. The
    last one is remembered on the device.
  - **The model:** Apple's `SpeechAnalyzer` with `SpeechTranscriber` where the device has the
    language exactly (`supportedLocales`; English), else `DictationTranscriber`, the keyboard's
    model (Dutch and Slovak). iOS downloads a language's model the first time it is used; then
    it all happens on the device.
  - **Only the words are kept,** never the sound: audio would only grow the repository.
  - **Tests:** the simulator has no speech models, so `make ios-voice` runs the same `Listener`
    on the Mac, on a sentence in each language spoken by `say`.

**Sync.**
- **When:** on opening, 30 s after the last save, when the app goes to the background (with a
  background task to finish), at once after a Shortcut with the app off screen, and in
  background app refresh when iOS allows.
- **No sync on push:** that needs a server that turns GitHub's webhooks into pushes, and nt runs
  none.
- **Conflicts** follow §2: the remote version stays, the local one becomes a conflict copy.
- **No digests:** the phone never compiles them (`digest` and `weekly` are off).

**How it is built.**
- **`internal/ops`.** The operations the apps call, returning the structs the CLI prints with
  `--json`: today, append, new, todos, index, save, day, search, config, paste. The CLI's
  commands keep only their parsing and printing, so the JSON is one by construction.
- **gitsync behind a `Git` interface.**
  - About 15 plumbing calls, with typed errors:
    - branch, remote, ref;
    - status, stage, staged names;
    - commit with an optional merge parent;
    - fetch, push;
    - merge with conflicts;
    - conflict stages, read blob, checkout stage;
    - count, tracked files, the history (each commit but the merges: when, its subject, the
      paths it changed; what `changed` and `by` in the index and `nt history` read).
  - The CLI's `exec` wrapper is one implementation, libgit2 on iOS the other.
  - The policy stays in Go: the commit message, conflict copies, the digest rule, the journals'
    log sort.
  - Journals merge with `merge=union` from `.gitattributes`, which libgit2 honours.
- **Search without `rg`:** a pure-Go search with the same matches, used where `rg` is missing.
- **`mobile`, the gomobile package.**
  - `Run` takes the same command lines the Mac app runs and answers with the same stdout, stderr
    and status, so the Swift `NT` keeps its shape: a `Process` on the Mac, the in-process core on
    iOS.
  - The edit hold is a pair of calls.
  - `Git` is a Go interface the app implements in Swift.
- **libgit2, libssh2 and mbedTLS** are built from pinned, checksummed sources by
  `scripts/ios-libgit2.sh` into an xcframework, not committed.
- **The phone's git, `LibGit`,** is `mobile.Git` on libgit2.
  - It merges through `.gitattributes`, so the journals' `merge=union` holds; it fast-forwards
    when it can, and commits a clean merge itself, as `git merge` does.
  - Commits are made by `<host> <<host>@nt.invalid>`, unless the clone's git config names
    someone.
  - The key reaches libssh2 in OpenSSH's own format: its mbedTLS reader of PEM cannot take a
    key from memory.
  - GitHub's host keys are pinned; another host is trusted the first time and refused if its key
    changes: the key sheet in Settings then shows both fingerprints and, asked again, trusts the
    new one. A refused key is tried once and is `auth`, as for the command line. libgit2 waits
    10 s to connect and 30 s for an answer.
  - iOS can end the app at any moment. A clone is made in `notes.partial` and renamed when it is
    whole. Before nt starts, `LibGit.recover` removes the lock files a killed call left, and puts
    a merge cut off while it was checked out back to HEAD, for the next sync to merge again.
  - Sync has a queue of its own, so a save does not wait for the network.
  - `make ios-ssh-test` checks it in the simulator against a throwaway sshd.
- **The reader (step 2).** `app/shared` holds Brand, the model, the editor's web view and the
  Todos, Calendar and Agents views; `NT` is a process on the Mac and the core on iOS.
  - On the iPhone a note the person asks for (a link, a todo's note, a day's journal) is a new
    screen on the stack (`Workspace.go`), so Back returns; the one web view moves to the screen on
    top, and each screen is scrolled as it was when Back returns to it. On the Mac and the iPad it
    opens in place.
  - Text follows the system's text size, the note through its viewport's scale (at most twice, times
    the size chosen in Settings); at the accessibility sizes what is side by side goes under each
    other. What a finger presses is 44 points or more. Brand.text and Brand.mono give the sizes.
  - The page has a viewport and, under 600 px, a phone's margins and 17 px text.
  - Notes are read-only until writing (step 3); todos tick and add already, through nt.
- **Writing (step 3).**
  - The note saves through the core as on the Mac (compare-and-swap, the edit hold, conflict
    copies); after a save, or a todo or a line written through nt, the phone syncs half a minute
    later, and when the person leaves the app (a background task) and comes back to it;
    `BGAppRefreshTask` syncs in between when iOS allows.
  - The keyboard bar is the input accessory of WebKit's content view, in place of WebKit's own
    (Previous, Next, Done). On a touch screen the page corrects and capitalises as the keyboard
    does, and a link on the line being edited shows an "open" chip.
  - A photo goes in as a JPEG through `nt paste --from`, which takes no HEIC.
  - Settings shows the repository's settings (`.nt/config.toml`); the phone's own machine
    settings are its name and its key, which a new key replaces at once.
  - Notes and folders, as on the Mac: + on the home list (New Note at nt's default folder, New
    Folder and New Todo at the root) and in a folder screen; a long press on a row has Rename, Move and
    Delete, and a note's ⋯ the same, with Todos in this note as on the Mac. A row swipes as in Mail: to the right Move and Rename, to
    the left Delete, a full swipe the first of them (a delete still asks). On the iPhone a new note opens on a
    screen of its own (a tap into it brings the keyboard: a web view takes no focus it was not
    tapped for), and a screen follows what it shows when it moves, or closes when it is deleted.
- **Shortcuts and Siri (step 5).**
  - App Intents "Add to today" and "New todo" take the text (Siri asks for it; `due:fri` sets a
    todo's date). They run in the app's process without opening it: nt starts on the clone if
    the app has not (`AppDependencyManager` hands them the app's `Phone`), the text goes in as
    the capture sheet's does, and the answer is the sheet's line ("Added to todo.md · Inbox, due
    tomorrow").
  - Off screen the phone syncs at once, in a background task; on screen half a minute later, as
    after a save. Opening the app syncs too, also when a Shortcut started nt.
  - App Shortcuts offer both to Siri ("New todo in nt"), Spotlight and the Action button, with
    nothing to set up; `INAlternativeAppNames` tells Siri the name is said "en tee".
- **Shared Swift.** `app/shared/` takes the Mac app's portable model and views. Small seams
  (`#if os`) cover:
  - Brand on UIKit;
  - the web view's wrapper;
  - opening URLs;
  - the watcher: on iOS the app reindexes after each write and sync, since nothing else writes
    the clone.
- **The clone lives in the app's Application Support,** not iCloud or a shared container.

**Steps**, each ending at a review gate:
0. **Design:** the mockups above, and this section.
1. **The core and git on the phone:**
   - `internal/ops`, the `Git` interface (the CLI and every e2e suite unchanged), the Go search;
   - `mobile` and `make ios-core`;
   - `make ios-libgit2` and its Swift `Git`;
   - a bare app that makes the key, clones the real notes and syncs both ways with the Mac, on a
     real iPhone.
2. **The reader:**
   - `app/shared/` with the Mac app still passing;
   - the home list, notes in live preview, search, the views, the iPad split view, the sync state.
3. **Writing:**
   - editing through the core (compare-and-swap, the hold, conflict copies) and the keyboard bar;
   - photos (`paste --from`), ticking todos, the capture sheet;
   - sync on open, after saving, on leaving and in background refresh;
   - Settings and the first run.
4. **Voice:**
   - the mic in the capture sheet and the keyboard bar;
   - "Talk a note";
   - the language switch (English, Dutch, Slovak);
   - `SpeechTranscriber` with `DictationTranscriber` as the fallback, checked on a device for all
     three languages.

   The Mac app can take the same later, on macOS 26.
5. **Shortcuts and Siri:** the App Intents.
6. **Shipping:** TestFlight with `make ios-testflight`, as flok's app; the App Store later, if
   wanted.

---

## Phases (each ends in something usable)

**0. Distill, design language and spike.**
- Write `docs/research.md` and `docs/format.md`.
- Set up the design system from §6: tokens, the design-system README, fonts, `gen.py` with the brand SVGs and PNGs, the hero, `CLAUDE.md` and the README.
- Scaffold `go.mod`, the Makefile, CI and `.gitignore`.
- Build a one-day Charm v2 spike: viewport + glamour with the token-built style + `tea.ExecProcess` into nvim, run inside tmux in Ghostty, plus `internal/theme`. This proves key handling, background detection and editor hand-off on v2. flok is still on v1, so we have no proven v2 code yet.

**1. Core and sync, then cut over.**
- Commands: `init`, `t`, `a`, `n`, `f`, `s`, `ls`, `sync` (with launchd), `doctor`.
- Write the conflict e2e test.
- Then `nt import obsidian`:
  - converts wikilinks and `![[…]]` to md links;
  - moves `img/` into a root `assets/` folder;
  - turns `notes/` into topic notes with slug filenames, keeping the original title in frontmatter;
  - skips `.trash/`, `go.mod`, `.base`/`.canvas` and empty `Untitled*` files;
  - keeps `Untitled 1.md`, which has content;
  - prints anything it could not map.
- Cut over (checklist below).

**2. Local agents.**
- `nt agent …`, digest, skill, `AGENTS.md`, `install --hooks`.
- This puts real concurrent load on sync early.
- Reports are readable in nvim, glow and GitHub before the TUI exists.

**3. TUI** as described in §4, with inline images (§5) in the preview from the start.

**Todos and calendar (after 3).**
- Step 1: todos as above: the format (docs/format.md §12), `nt todo`, the browser's `x` list, `<leader>tx` in nvim, the skill.
- Step 2: the calendar (`c`), as above.

**Folders (after todos step 1).** `nt mv`, `nt rename` and `nt mkdir`, and `m`, `R` and `N` in the browser, with every link kept (docs/format.md §13).

**4. Remote hosts: parked (2026-10-27), superseded (2026-10-29).** Remote hosts' sessions come through flok: the host's flok journals them, `flok serve` streams them, and the nt of the one Mac that imports that host writes them, with the host's alias as `host` (§3, `nt agent import`). The plan below goes with nt's hooks:
- **On a server:** the `nt` binary and `nt install --hooks --skill`; no notes repository, no timer, no GitHub access, nothing running. With no repository, `nt agent` writes reports to `~/.local/share/nt/reports/agents/YYYY/YYYY-MM-DD/`, in the repository's layout. The server is their only writer; it prunes ended reports after 14 days, on a hook call or an export, never mid-session.
- **One collecting machine** lists the servers in its machine config. Two machines collecting from one server would commit different versions of the same report and make conflict copies, so, as with `digest = true`, there is one:
  ```toml
  [[hosts]]
  name = "build1"        # an ssh name: user, port, keys and jump hosts come from ~/.ssh/config
  nt = "/opt/nt/bin/nt"  # optional, when nt is not in ~/.local/bin or Homebrew's Linux prefix
  ```
- **Each sync run** collects: `ssh -oBatchMode=yes <host> nt agent export --since <cursor>` streams a tar of the reports changed since the cursor (one per host, in the state folder), which `nt` unpacks under the repository lock; the sync commits and pushes them. A report rewritten during a session is sent again. An unreachable host is skipped and shown in the status. This follows the `flok serve --stdio` style.
- **Commands:** `nt host add <name>` (checks ssh and the server's `nt` version, then adds it), `nt host rm`, `nt host ls [--json]`; `nt doctor` checks each host.
- **Not done:** nt does not install itself on servers (no network calls but git and ssh): one `curl … | tar xz -C ~/.local/bin` line or the server's provisioning. Not `rsync --remove-source-files` either: it loses updates to reports rewritten during a session, and macOS ships openrsync.

**5. Next:**
- A weekly digest: `weekly/GGGG/GGGG-Www.md` (ISO week-year), compiled by the one machine with `weekly = true` from the week's journals, the notes made or changed that week, its todos and its agent sessions, and kept up to date through the week.
- Weekly summaries, one per machine (`[summary] tool`): Claude Code at home, Copilot CLI at the office, each about what was written on its own machine; the digest shows them all. They take the place of a daily `nt digest --summarize`.
- Home and the viewer (0.5.0, 2026-10-28): the browser's root starts with the views and pins, as the Mac app's sidebar does (Home, §4); `nt <file>` and the viewer's reading keys make nt a viewer for any markdown or text file (The viewer, §4).
- Dropped (2026-10-27): `nt mcp`. A local, stdio MCP server would add only Claude Desktop: Claude Code and Copilot CLI already use nt through the skill, and VS Code Copilot Chat can run `nt` in its terminal. claude.ai and the phone apps reach only remote servers, which would need a hosted copy of the notes, HTTPS and OAuth 2.1, against nt's rule of nothing running and no network but git and ssh. Reconsider if Claude Desktop is used with the notes. Built 2026-11-12, for Claude Desktop with the notes (The Claude app, §4): local and stdio only, so the rule holds.

**6. Mac app** (§8). Done: steps 0 to 5, released with 0.5.1 (2026-10-28) as its own cask,
`brew install --cask w4jnl/tap/nt-app`, or the notarized DMG. Since then: notes and folders made,
renamed, moved and deleted (0.6.0), tags in the frontmatter line and todos by folder (0.7.0),
New Todo… in the folder menus and File (0.8.0), and the capture panel's Tab for the folder a
todo goes to (after 0.8.1). What could follow is under §8, Later.

**7. iOS app** (moved after the Mac app, 2026-10-27; planned 2026-10-28, §9): libgit2 on the
phone and nt's Go code inside the app; reading, capture, todos and editing, on iPhone and iPad.
Done: steps 0 to 5, and step 6 as far as TestFlight (`make ios-testflight`); the App Store
later, if wanted.

**8. Tags and todos by folder** (planned 2026-10-29, after the iOS app; designed and built the
same day, released with 0.7.0). Two small additions to every client, with no new view and no format
change.
- **Tags as a search filter.** The tags are the ones docs/format.md §4 already defines: the
  frontmatter's `tags` (a flow list, a block list or one value) and inline `#tag` words outside
  code (`mdparse.Tags`).
  - `search.Search`, which `nt s`, the browser's `/`, the Mac app's ⌘P and ⇧⌘F and the iOS
    search all go through, takes the `#tag` words out of a query and keeps to the notes with
    every one of those tags, or one under it: `#work` also finds `work/q3`.
  - A tag alone gives one line per note, the line that tags it, newest first by the date in
    its path; with words, their lines in those notes. The JSON stays `[{path, line, text}]`, so
    the clients show it as any search. In a shell the tag is quoted: `nt s '#docker'`.
  - A tag in the apps' folded frontmatter line is in `accent`; a click or tap searches for it:
    the palette on the Mac, the home list's search on iPhone (its screens closed down to it)
    and iPad (the sidebar shown). The rest of the line still opens the frontmatter.
  - Not built: a tags list in the sidebar or the home list, a tag tree, renaming or merging
    tags, tag colours, completion, styled or tappable `#tags` in the text.
- **Todos by folder.** The Todos view keeps to every note or one folder, at any depth, as
  `nt todo <folder>` does; the order stays by due date. The root's `todo.md` is under every
  note only. Todos are opt-in per note: a `todo.md` holds them by name, any other note only
  with `todos: true` in its frontmatter, so a procedure's checklist never shows as work to do
  (docs/format.md §12; added 2026-11-03).
  - The browser: `f` opens a picker of every note and the folders with open todos, each
    counting everything under it (a top-level folder with any, a deeper one when its own notes
    have some), with how many; the summary says `from <folder>/`.
  - The Mac and iOS apps: "from every note" in the summary is a menu of the same.
  - A todo for a folder at any depth: New Todo… in the folder's menu (its + on the iPhone, a
    right-click or a long press elsewhere) asks for the text and adds it under Inbox in that
    folder's `todo.md`, as the browser's `a` does in the folder it is in (added 2026-10-30).
  - A todo added while a folder is kept to goes to that folder's `todo.md` (`nt todo add
    --in`), and the add field says so. The choice is not remembered: the view starts at every
    note, and nothing about it is written to the notes.
  - Todos get no category of their own: the folder of the `todo.md` or note a todo is in is its
    place.

## Cutover checklist (end of phase 1)
1. Turn off obsidian-git, or quit Obsidian. Do a last push of `<you>/obsidian`.
2. `mv ~/Notes ~/Notes.obsidian`, because of case-insensitive APFS.
3. `make install`, so the background job runs a stable `~/.local/bin/nt`.
4. `nt init ~/notes`, create the remote with `gh repo create <you>/notes --private`, and set the SSH remote.
5. `nt import obsidian ~/Notes.obsidian --dry-run`, review the plan, then run it without `--dry-run` and `nt sync`.
6. In nvim, remove `obsidian.lua` and `telekasten.lua`, and enable the Marksman LSP.
7. `nt install --sync` and `nt install --nvim`, then `nt doctor`.

## Verification
- **Unit tests:**
  - slugs and `day_starts`;
  - templates;
  - link and image extraction, and wikilink rewriting;
  - flok's records into reports;
  - deterministic digest;
  - importer, against a fixture copied from `~/Notes`.
- **e2e: sync** (`scripts/e2e`, in flok's style). A bare repo stands in for GitHub, with two clones.
  - 5 sessions × parallel `agent import` of flok's records, with both clones looping `nt sync`.
  - Assert: every report is on both sides, the frontmatter is valid, and nothing is lost.
- **e2e: conflict.**
  - The same topic note edited in both clones produces exactly one `.conflict-` copy and no markers.
  - The same journal edited in both clones is merged by union.
  - Delete vs edit: the edit survives.
  - A crash between merge and commit is recovered on the next run.
- **e2e: TUI.** Run in an isolated tmux server and check `capture-pane` with `expect_soon`, covering `t`, `a`, `/`, and the status badge.
- **Design checks:**
  - A unit test asserts that every text/background token pair used in the TUI meets 4.5:1, in both themes.
  - `NO_COLOR` and non-TTY output contain no escape codes.
  - Running `gen.py` again leaves `assets/brand` unchanged (no git diff).
  - The glamour style JSON loads in `glow -s`.
- **Mac app.**
  - `make mac-test`: Swift Testing on the index, the sidebar's tree, the sync badge, Open's
    matching, links, and `Brand` against `tokens.json`. WritingTests drive the real editor page
    offscreen with the bundled nt on a scratch repository: a change is saved while
    `.git/nt-edit` is held and the hold goes after; a line added on disk is merged with the
    typing; the same line changed on disk becomes a conflict copy; opening another note, Undo
    and Quit save first; a pasted image lands in `assets/`; a digest stays read-only.
    AgendaTests: todos as nt prints them, reports' frontmatter, a journal's Log, a month Monday
    first; and the Todos view's check, add and due date through the bundled nt. CaptureTests:
    the capture shortcut and the keys macOS keeps, the menu bar's mark, the notes opened last,
    nt config as the app reads it; and, through the bundled nt, the capture panel adding a line
    and a todo, and Settings changing a setting or saying why it cannot.
  - `make mac-editor`: `node --test` on the live preview without a screen (what is hidden,
    replaced and styled for a state), on writing (the line diff, laying a version from disk
    under unsaved changes, ticking a task), and `editor.css` against `tokens.json`.
  - `go test` on `nt _editor save` (the compared write, the conflict copy) and
    `nt paste --from`.
  - Screenshots of each view in both themes on `assets/demo/scene.sh`'s notes; the app takes
    `-NTAppearance dark|light`, `-NTOpen <path>`, `-NTView todos|calendar|weekly|agents`,
    `-NTPalette open|text|new`, `-NTCapture today|todo` (the capture panel), `-NTQuery <text>`
    (typed into either), `-NTPlaces 1` (the panel's folder list open) and `-NTShot <dir>` (the
    panel kept off screen, drawing itself to `<dir>/capture.png`). `assets/demo/mac.sh` takes
    the README's pictures that way, from a copy of the app with its own bundle id, and
    `assets/demo/phone.sh` the phone's in the simulator (`-NTOpen`, `-NTView`).
- **Manual.** In Ghostty + tmux, go through `nt` → `t a n e / i`, once with a dark terminal background and once with a light one. Then check on github.com that links, images, the README hero and the agents `README.md` digest render.
