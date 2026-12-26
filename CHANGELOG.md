# Changelog

User-facing changes per release, newest first. `scripts/release.sh` refuses to tag a version
that has no section here and uses the section as the GitHub release notes, so every release
updates this file first. Dates are the tag dates.

## 0.9.12 (2026-12-26)

- **A menu for sync conflicts**, in the Mac app and on iPhone and iPad. When a note or an image
  changed on two devices, a click on the sync state lists it: open the note, open the copy, or
  delete the copy once you have what you need from it. Deleting asks first, then syncs; when the
  last copy is gone the conflict is over. With a refused key or after an error the menu has the
  whole message, to copy. In every other state a click syncs, as before.
- A conflict copy says which device it is from: "Copy from mbp: NAS setup".
- `nt rm` deletes an image's conflict copy too.

## 0.9.11 (2026-12-26)

The fixes of a full review: notes that could be lost no longer are, and nt says more clearly
what is wrong. The nvim plugin works on nvim 0.13.

**Update nt before nvim 0.13:** the plugin of 0.9.10 does not load there. After the update,
`nt install --nvim` writes the new one.

**Sync**
- When over 20 files and a third of the notes are gone from the folder, nothing is committed or
  pushed, and the error says how to go on. Moved notes do not count.
- Two new states: `waiting`, a merge that waits for your editor to close, and `key refused`,
  which used to say `offline`. Every client says when the last sync is over a day ago.
- A dead connection ends after a while and no longer holds sync. A digest that cannot be written
  no longer stops the backup. Sync's commits are never signed.
- A notes folder that is itself a link lists its notes in the apps.

**Terminal**
- Wide letters (CJK, emoji) no longer crash `nt todo`, and columns line up. A note cannot send
  escape sequences to the terminal.
- Search lists the newest notes first and says when it stops at 500 lines. Enter before the
  results are in opens the first one when it comes.
- `nt <command> -h` works, help goes to stdout, and `--` ends the flags. In the browser help
  scrolls, and `q` closes it without leaving nt.
- `nt ls` leaves out `assets/`.

**Todos, reports, agents and settings**
- The apps and agents name a todo by its text as well as its line, so a line that moved is
  still the right one, and a todo that changed meanwhile is not touched.
- `mcp.hide` holds in any letter case and through links. Moves and syncs count hidden notes and
  do not name them.
- A report that is written again keeps your own headings, frontmatter and comments. `nt agent
  write` without `--session` asks when two sessions run in one folder.
- Settings that are lists split at commas, so a folder name can have a space:
  `nt config set mcp.hide "a b"` is one folder. An empty or duplicate `daily`, `agents` or
  `weekly` folder is an error.

**Mac app**
- Quit asks when a note is not saved. A note renamed or deleted elsewhere is kept as a new note
  or closed, not written back under its old name. Today turns with the day.
- What went wrong stays on screen until you dismiss it or it is put right.
- The menus have Find Next and Previous, Rename, Move, Delete and Text Size.
- Text in a table selects in reading mode. Find marks its words in tables and rings the one it
  is on. A price before a formula no longer hides the formula.

**iPhone and iPad**
- A clone or a merge that iOS cuts off is made whole the next time; it could read as deleted
  notes. A save no longer waits for the network.
- Text follows the system's size, the note's too. Back shows a screen scrolled as it was.
- A talk stays open until every line is in the journal, and says so when a call ends it.
- A host key that changed can be trusted in Settings, after a confirmation.

## 0.9.10 (2026-11-25)

- **Images on a host reached through tmux over ssh.** On a host you reach from a pane of tmux
  (flok shows a remote host that way) nt drew no images: the host's tmux says its terminal is
  tmux, and nt cannot ask the server on the other side. `export NT_OUTER_TMUX=1` on that host
  says there is one tmux on the far side, in a Ghostty or kitty terminal, and nt wraps its
  images for it. Both tmux servers need `set -g allow-passthrough on`. `nt doctor` names the
  variable when it runs in tmux over ssh and finds no terminal that draws.

## 0.9.9 (2026-11-25)

- **`nt doctor`** no longer warns about agent reports on a machine that imports none: a host
  that another machine's flok drives has its sessions' reports written there. The `reports`
  line reads flok's `[notes]` setting and warns only when it is on here and nothing was
  imported yet.

## 0.9.8 (2026-11-25)

Reading mode in the apps, drawings and your own style for agents, and a sidebar that shows
where the note is.

- **Reading mode** in the Mac app and the iPhone and iPad app: a book or a pencil in the
  note's bar (⌘E; View › Reading Mode on the Mac). While reading, a click or a tap places no
  cursor and brings no keyboard up, so no line turns back into its markdown; links, tags and
  task boxes answer as before, and text selects and copies. On the iPhone and iPad it is on at
  first: a double tap starts writing where it lands, and the note is for reading again when
  the keyboard goes. The switch is kept per device; a note just made opens for writing. A
  digest takes no cursor either.
- **Agents are told how to write through the MCP server too**, as the skill tells them:
  Simplified Technical English, lists for steps, tables for facts. It is a recommendation;
  what you ask for comes first.
- **Drawings:** the skill and the MCP server recommend a designed SVG where a technical note
  explains how parts connect, how data moves, stages or a deployment, and none for a short
  answer or plain steps; no flowcharts unless you ask. `drawing.svg`, installed with the
  skill, is the pattern, in nt's colours, light and dark.
- **Your own style:** a note named `style.md` in the root of the notes holds your rules for
  writing and drawing everywhere, one in a folder for the notes under it; they come before
  nt's recommendations. `nt style [folder]` prints the ones that hold, and the MCP server
  hands the root's to a client when it connects. Run `nt install --skill` again after the
  upgrade, and restart the Claude app.
- **Mac app:** a note opened from Open, a search, a link or Back opens its folders in the
  sidebar and scrolls to its row, so the sidebar shows where you are.

## 0.9.7 (2026-11-18)

Todos by list and section, a new todo in the section you choose, and nt on Linux in one line.

- **Todos show where they belong:** in the terminal browser, `nt todo`, the Mac app and the
  iPhone and iPad app. The open todos that are due or in progress stay on top, each with its
  list and section beside it (`storscan › NA reimport`). The others sit under a heading per
  list and section (`work/shell/storscan · NA reimport`), in the file's order, with a gap
  where the file has a blank line between two todos.
- **A todo for a section:** `nt todo add "text" --in work --section "Next week"` puts it under
  that heading, of any level, and makes the section when it is missing; `--after <todo>` puts
  it at the end of the paragraph that todo is in. Without either it goes to Inbox, as before.
  `--json` gives each todo's `para`, and the MCP server's `todo_add` takes a `section`.
- **In the browser:** `a` with the selection on a todo under a heading adds at the end of its
  paragraph; anywhere else it goes to Inbox. The prompt names the place, and `tab` there opens
  every list and section: typing narrows them, and a name none has offers
  `new section "<name>"` in the list in use.
- **In the apps:** the right end of the Todos view's add field names the place and is a menu
  of the lists and their sections, with New Section…. The Mac's capture panel lists each
  list's sections after Tab, and a new section for a name typed. On the iPhone a todo in the
  capture sheet has a row, In, with the same menu.
- **Linux:** `scripts/install.sh` installs the release's static binary to `~/.local/bin` after
  checking its sha256, for amd64 and arm64; the README has the steps by platform.

## 0.9.6 (2026-11-14)

The notes for the Claude app and other AI tools, todos in progress, Back after a link, and SVGs
in the terminal.

- **`nt mcp`, the notes for the Claude app:** `nt install --mcp` gives the Claude desktop app
  your notes through a local MCP server; quit and open the app after. In a chat it lists,
  searches and reads notes, adds to today, makes a note with its images (nt names the file,
  keeps the images under `assets/` and fixes the links), adds to or rewrites a note it has
  read, changes todos, and makes folders, moves, renames and removes with every link kept and
  a dry run first. It writes as nt does and runs no git: a sync follows a few seconds after the
  last write. Agent reports and weekly digests stay read-only. `--read-only` gives it only the
  tools that read.
- **Folders kept from it:** `nt config set mcp.hide "private/health, private/finance"` keeps
  folders from the server, with all they hold: not listed, searched, read or written. It is a
  setting of the machine, read at every call, shown in the Mac app's Settings and by
  `nt doctor`.
- **Other tools:** `nt install --mcp=<names>` writes the same server for a comma list of
  `claude`, `copilot` (Copilot CLI), `claude-code`, `codex`, `gemini` and `cursor`;
  `--mcp=all` takes those on this machine and names the ones it left, so a server without the
  Claude app has what it does have. `nt uninstall` takes the same names. Each tool's own
  config keeps the rest of what it holds, and `nt doctor` has an `mcp` line for each tool that
  runs nt.
- **Todos in progress:** a todo can be under way: `- [ ] text started:2026-11-11`, a stamp
  like `due:` and `done:`, so the box stays open in any other viewer. nt lists the ones in
  progress first, draws them ◐ and counts them. `nt todo start` and `stop` on the command
  line, `i` in the terminal's todos, `i` and the row's menu on the Mac, iPhone and iPad
  (Option-click on a task's box in the note), `<leader>ti` in nvim. Checking keeps the date, so
  the line says when the work began and ended. The row's menu also sets, changes or removes a
  due date.
- **Back:** after following a link or a "Linked from" line in nt for Mac and iPad, Back (⌘[,
  and a chevron in the toolbar) returns to the note it was followed from, scrolled as it was.
- **SVGs in the terminal:** the browser's preview draws an SVG beside PNG, JPEG and GIF, when
  `rsvg-convert` is installed (`brew install librsvg`). It is drawn once on a machine and kept
  in nt's state, not in the notes. Without it an SVG keeps its alt text, and `nt doctor` says
  what to install.

## 0.9.5 (2026-11-06)

Alerts, table columns that keep their words, and nt for Mac as an app for markdown files.

- **Alerts:** a note box in every client, as GitHub draws `> [!NOTE]`, `> [!TIP]`,
  `> [!IMPORTANT]`, `> [!WARNING]` and `> [!CAUTION]`: a rule down the left in the kind's
  colour, the kind's word as a title, the body rendered as the rest of the note. Any other
  viewer shows a quote with the tag, so nothing is lost. The skill and `AGENTS.md` tell agents
  it is the one note box to write.
- **Table columns keep their words:** a column is at least its longest word wide, and the room
  left goes to the columns with the most to wrap, in the terminal and on the editor page. A
  narrow column no longer loses a letter to the next line while the prose columns keep slack.
- **Open with nt:** Finder's Open With lists nt for markdown files, and Get Info › Open with ›
  Change All makes it the default. A file from Finder, the Dock or `open -a nt` opens as its
  note when it is in your notes. One from elsewhere opens alone, the sidebar hidden until a note
  from the repository opens again: the toolbar says its folder by its full path, links and
  images beside it work, and it is saved as a note is, compared with what the editor read, a
  conflict copy beside it. It has no backlinks, no todos and no pasted images.
- **The terminal footer says when the note changed:** `changed 2h ago · macbook` at the right of
  the browser's footer, as the Mac app says it at the bottom right, when it fits beside the
  message; the line under the note is now "Linked from" alone.
- **Fixed:** the Mac app's window started the workspace twice at launch, reading the index
  twice.

## 0.9.4 (2026-11-06)

Find in the note on screen, a search's words marked where they are, the note on the whole width,
and a writing style for agents.

- **Find in this note:** `ctrl-f` in the terminal browser and viewer, ⌘F (Edit › Find in Note…)
  on the Mac, Find in Note… in the note's menu on the phone. A field above the note takes the
  words; Return goes to the next hit, ⇧Return to the one before, Escape closes it. The field
  says `2 of 9`, or `no match`.
- **Hits you can see:** a search's words are marked in the note it opens, in every client, on
  the accent fill with dark ink, as the H1 band is drawn, so a hit shows at a glance. The marks
  stay in every note shown after, as vim keeps its last search; Escape in the note takes them
  off. A hit in a link or in inline code keeps the same two colours.
- **The whole width:** the note fills its pane in the terminal and the window on the Mac, with
  40 px inside the edges, instead of a column capped in the middle.
- **Folders start closed:** the Mac app's sidebar no longer opens today's folder and the open
  note's ancestors on start; a folder opens when you open it.
- **Code blocks keep their columns:** a long line in a fenced code block breaks at the block's
  edge, not at a word, so a table of output stays a table. nt draws code blocks itself, with
  the language at the top right, in the terminal and the apps alike.
- **Agents write Simplified Technical English:** the skill (`nt install --skill`) and the
  `AGENTS.md` that `nt init` writes tell an agent to write notes, journal lines and reports in
  ASD-STE100 unless asked for another style: short sentences, one topic each, active voice,
  present tense, one word for one meaning. Code, paths and the person's own words stay as they
  are.

## 0.9.3 (2026-11-03)

Every client says when a note last changed and from which machine, read from git's history.

- **Changed, and by whom:** under the note in the terminal browser, before "Linked from";
  at the bottom right on the Mac, before the word count; under the title on the phone (after
  the folders on iPad): `changed 2h ago · macbook`. "Just now" under a minute, minutes or hours
  up to two days, then the date as todos say theirs. The machine is the one whose sync committed
  the change; a commit made by hand names none. A note never synced shows nothing, and an edit
  keeps its old line until the next sync: the time is the sync's, not the save's.
- **`nt history <note>`:** every synced change of a note, newest first, with the machine;
  `--json` gives `at` and `by`. `nt _editor index` carries `changed` and `by` on each note, for
  the apps and for scripts.
- **Why not frontmatter:** an `updated` line changed on two devices would turn every edit of
  the same note into a conflict copy, and the journals' lines already carry their times.
- **nt for Mac:** the line at the bottom right sits on the ground, so a note's last lines pass
  under it, not through it.

## 0.9.2 (2026-11-03)

Todos are opt-in per note, a switch sets it in every client, and the folder scope reaches any
depth.

- **Which notes hold todos:** a `todo.md` holds them by its name; any other note's task lines
  are a checklist (a procedure, a recipe), ticked in the note and never listed as work to do,
  unless its frontmatter says `todos: true`. A `todo.md` can say `todos: false`. nt writes the
  key into every `todo.md` it makes; lists without it still count. **A plain note that held real
  todos needs `todos: true` now,** or they leave Todos; the switch below adds it.
- **Todos in this note:** a tick in a note's menu on the Mac and the phone, `T` in the terminal
  browser, `nt todo on|off <note>` on the command line. On writes `todos: true`; off takes the
  key out again (`todos: false` in a `todo.md`), so a note comes back as it was.
- **The folder scope at any depth:** `f` in the browser's todos and "from every note" in the
  apps offer every folder with open todos, each counting everything under it (a top-level
  folder with any, a deeper one when its own notes have some). Keeping to `work` shows all of
  it, keeping to `work/shell/rars` only that list; a todo added there goes to its `todo.md`.

## 0.9.1 (2026-11-03)

nt for Mac no longer crashes in the background; the todos have a search of their own in every
client; selected text can be seen, and a code block has a copy glyph.

- **nt for Mac crashed in the background** three minutes after launch, a stack overflow in the
  menu bar's updates. The cause was a SwiftUI timeline inside the menu bar item, whatever its
  schedule (0.9.0 had only made it rarer). The menu bar keeps time with a clock of its own now;
  what it shows is unchanged.
- **Search the todos:** in the terminal browser's todos, or on the home list's Todos row, `/`
  asks `todos:` and keeps to the todos with the words typed, in their text or their note's name;
  the summary says `matching "…"`, enter keeps them and gives the keys back, esc clears. On the
  Mac and the phone the Todos view has a Search todos field (the Mac's in the toolbar; ⇧⌘F
  goes to it while Todos is shown, and the File menu item is Search…). The note searches of all
  three leave task lines out, since Todos finds them; `nt s` is unchanged.
- **Selected text can be seen** in the apps' editor and in the terminal browser's note pane, in
  a code block too: ink on accent at a third over the ground, the same colour in every client.
  Before, the apps' selection hid under a code block's background and the terminal's tint was
  near the ground.
- **A code block has a copy glyph** at its top right beside the language: a click puts the code
  on the pasteboard and shows a check for a moment.

## 0.9.0 (2026-11-01)

Code coloured, math and diagrams drawn, and tables as tables in nt for Mac and on the phone;
Tab in the capture panel picks a todo's folder.

- **Code, math and diagrams in the apps:** a fenced block in shell, go, python, javascript or
  typescript, json, yaml, swift, sql, css, html, rust, c or c++ is coloured as the terminal
  colours it (keywords and types in accent, strings in ok, numbers in warn, comments muted);
  another language, or none, stays plain. Math as pandoc writes it, `$x$` inline and `$$ … $$`
  on its own lines, is drawn by KaTeX ("$5 and $10" stays money). A `mermaid` fence is drawn
  as a diagram in nt's colours, light and dark. With the cursor on any of them, the source
  shows. The terminal coloured code already; it shows math and diagrams as their source.
- **Tables are drawn as tables** in the apps' live preview, the header set apart and the cells'
  code, emphasis and links kept; the source shows with the cursor on them.
- **A note opened while the editor had the keyboard** showed no line's markdown, so a click on
  a table left it drawn with the cursor at its edge. Fixed.
- **Tab in the capture panel** (⌥⌘Space) opens the folder list for a todo: the root's `todo.md`
  first, then every folder that takes todos with its open count. Typing narrows the list, ↑↓
  choose, Return or Tab take the folder, esc goes back; the field keeps the keyboard
  throughout. The panel also makes itself key again shortly after it shows, so its field takes
  the keys.
- **nt for Mac no longer quits unexpectedly** when a sync finishes while the menu bar mark's
  menu is open (an update loop in the menu's clock). The sidebar's sync state sits under the
  list instead of over its last rows.
- **README and docs:** pictures of the Mac app and the phone, retaken by `assets/demo/mac.sh`
  and `assets/demo/phone.sh`; the setup covers both apps.

## 0.8.1 (2026-10-30)

A session resumed on a later day is reported in that day's folder again.

- **One report per session and day:** `nt agent import` wrote a session resumed on a later day
  into the report of the day it began, so that day's digest left it out; nt's hooks had kept a
  report per day, and the import now does too. A session that goes on on a later day, or runs
  again after it ended, goes on in a new report in that day's folder: `continues` links the
  earlier report, which is ended at its last update and links on from its Log. A session past
  midnight, before `day_starts`, stays in one report. A report's `created` is no longer
  overwritten by flok's.

## 0.8.0 (2026-10-30)

New Todo in nt for Mac's menus, and flok writes every agent session's report.

- **New Todo… in nt for Mac:** a right-click on a folder, at any depth, has New Todo…, which
  asks for the text and adds it under Inbox in that folder's `todo.md`. File › New Todo… (⇧⌘N)
  does the same in the folder ⌘N would use, and the Folders heading's menu in the root's
  `todo.md`. The journals', agents' and weekly folders take no todos.
- **File › Add to Today…** shows; it was missing from the menu since 0.5.1.
- **nt's own agent hooks are gone:** [flok](https://github.com/w4jnl/flok) 0.13 or later, with
  its `[notes]` on, writes the session reports through `nt agent import`. `nt install --hooks`
  says so and installs nothing. On a machine that still has nt's hooks,
  `nt agent start|turn|end` read their input and do nothing, `nt doctor` warns about them,
  and `nt uninstall --hooks` takes them out and leaves flok's; both go in a later release.
  `nt agent write` still starts a report for a session flok does not follow.

## 0.7.0 (2026-10-29)

Tags as a search filter, todos by folder, and agent reports from flok.

- **`#tag` in a search:** `nt s '#docker'`, the browser's `/`, and ⌘P and ⇧⌘F in nt for Mac find
  the notes tagged docker, by their frontmatter's `tags` or a `#docker` in the text; `#work` also
  finds `work/q3`. A tag alone lists each note once, newest first; with words, their lines in
  those notes. In a shell, quote it.
- **Tags in nt for Mac** are in the note's folded frontmatter line in accent; a click searches
  for the tag.
- **Todos by folder:** the browser's todos take `f`, a picker of every note and the top-level
  folders with open todos; in nt for Mac, "from every note" in the Todos summary is the same as
  a menu. A todo added there goes to that folder's `todo.md`.
- **`nt agent import`:** [flok](https://github.com/w4jnl/flok), with its `[notes]` on, sends
  each agent session's record, and nt writes the report from it: a Log line per turn with the
  tools it ran and where it was blocked, asked or waited, and the counts `turns`, `tools`,
  `blocked_minutes` and `waited_minutes` (optional keys; no format change). nt's own hooks
  leave the sessions flok imports alone, and `nt doctor` says when flok last imported one.
  Once flok reports every session on a machine, `nt uninstall --hooks` there; a later release
  removes the hooks.

## 0.6.0 (2026-10-29)

Notes and folders made, renamed, moved and deleted in nt for Mac, `nt rm`, and search without
rg. Underneath, the groundwork for nt on iPhone and iPad, which is in testing and not released
yet.

- **`nt rm <note|folder>`** deletes a note, with the images no other note uses and its line in
  its day's journal, or an empty folder. `--dry-run` says what would go, `--json` also how many
  notes link to it. The browser's `D` does the same; sync commits it, and git keeps the files.
- **Notes and folders in nt for Mac:** a folder in the sidebar selects, as the place ⌘N makes a
  note in. A right-click on a folder or a note has New Note, New Folder, Rename, Move and
  Delete. A delete says what goes with it and which notes link to it; a move shows the folders.
- **Search without rg:** `nt s` and the browser's search use rg when it is there, else nt's own
  search, which finds the same lines (smart case, markdown only, hidden folders left out).
- **Under the hood:** the operations the apps call live in one place (`internal/ops`), so the
  command line, nt for Mac and the phone print the same JSON; sync reaches git through an
  interface, so the phone can sync with libgit2. Nothing changes on the command line.

## 0.5.1 (2026-10-28)

nt for Mac, the first release: `brew install --cask w4jnl/tap/nt-app`, or the DMG below. It
needs macOS 26 and a notes repository nt set up; it ships on its own, with its own nt inside.

- **The note in live preview,** as Typora shows it: a line's markdown only while the cursor is
  on it, images drawn in place, links that follow, tasks you tick with a click. What you write
  is saved through nt as the nvim plugin saves it, never under a sync's merge.
- **The sidebar:** Today, Todos, Calendar, Weekly and Agents, the pinned folders, every folder,
  and the sync state at its foot. ⌘P opens a note by its title, ⇧⌘F searches the text, ⌘N makes
  one, ⇧⌘L is focus mode.
- **The views:** every todo, open then done, checked with a click; the month with its journals
  and the todos due; the weekly digest; the agent sessions of the last two weeks from every
  machine.
- **The menu bar and capture:** nt's mark in the menu bar, and ⌥⌘Space from anywhere opens a
  field that adds a line to today, or with Shift-Return a todo. macOS keeps ⌥⌘Space for the
  Finder search window until it is turned off; Settings › App says so, or records another key.
- **Settings:** nt's own, this Mac's and every machine's, and the app's: the capture shortcut
  and the text size.
- Signed with a Developer ID and notarized by Apple, so it opens without a warning.

## 0.5.0 (2026-10-28)

A home in the browser, and nt as a viewer for any file.

- **The browser starts at home.** The root of the left pane begins with Today, Todos, Calendar,
  Weekly and Agents, each with its key at the right, then the pinned folders with their numbers,
  then the folders, a rule between the groups. Selecting one shows it on the right: Today is
  selected at the start and shows today's journal; Todos the open todos, overdue first, with
  their notes and dates; Calendar this month; Weekly the newest weekly digest; Agents today's
  digest. Enter does what the key does. Inside a folder the list is as before.
- **`w`** goes to the newest weekly digest.
- **Newest first, folders too.** Folders named by a date (the years in `daily/`, `agents/` and
  `weekly/`, the days in `agents/2026/`) list newest first, as the notes do; other folders stay
  A to Z, before them. `nt ls` lists folders the same way.
- **A day's agent digest comes first** in its folder, then its reports by when the session
  began, the latest first, where they were in the order of their file names.
- **The todos beside the folders.** `x`, or enter on the home list's Todos, shows every todo in
  the note's pane, as the Mac app does: the open ones, then the done ones under Done (`X` folds
  them). `j` `k` move, `x` checks, `d` sets the due date, `a` adds one, `e` edits, enter opens
  the note at the todo, esc goes back; the folder list stays as it was.
- **A tick shows before the todo moves.** `x` turns the row's glyph and keeps it in place until
  the ticks settle, 0.7 s after the last, so another `x` takes a slip back; then it moves under
  Done, or back up, and the next one is selected.
- **`~`** goes to the root from any folder, on the top-level folder you were in; at the root,
  to Today.
- **`nt <file>`** shows a note, or any text file, on the whole screen, from anywhere: `nt
  README.md`, `nt ~/Downloads/spec.md`. Commands come first, and no command has a `.` or a `/`
  in its name, so `nt notes.md` or `nt ./sync` always means the file.
- **The viewer reads like the browser.** `f` and a letter, or a click, follow a link: a note or a
  text file opens in the viewer, an image in the image viewer, anything else with the OS. `b`
  goes back, `o` and `i` list the outline and the images, the mouse selects text and `y` copies
  it. A file changed on disk is shown again.
- **Text as written.** A file that is not markdown is shown line for line, not reflowed into
  paragraphs; a binary file is refused.
- **Agent reports end when the session goes on.** A session resumed or compacted on a later day
  starts a new report that continues the earlier one; the earlier one now ends at its last
  update, with a line that links to the next, instead of reading in progress for good.

## 0.4.2 (2026-10-28)

- **`nt doctor` finds hooks that cannot run.** When the nt that the agent hooks (Claude Code's
  or Copilot CLI's) or the background sync job run is gone, as when `~/.local/bin/nt` is removed
  for Homebrew's, the hooks failed without a word and no session got a report. `nt doctor` now
  says so and how to fix it: `nt install --hooks`, `nt install --sync`. It also reports Copilot
  CLI's hooks, not only Claude Code's.

## 0.4.1 (2026-10-28)

Agent reports from two machines read apart, without noise.

- **Which machine.** The browser shows an agent report's host, faint, before its title, as it
  shows a note's date: `work vuln-remediation`, `jaromac flok`. Reports of one project from two
  machines never share a file, since the host is the first part of the name, and now read apart
  too.
- **No throwaway sessions.** A session in a temporary folder (`/tmp`, `/var/tmp`, `$TMPDIR`), such
  as a script's `claude -p` probe in a scratch folder, gets no report.
- **No repeated lines.** Copilot CLI sends several `agentStop`s for one turn; a log line that
  repeats the last one in the same minute is no longer written again.

## 0.4.0 (2026-10-27)

Weekly summaries, and settings from nt.

- **Weekly summaries.** A machine whose config names a tool (`[summary] tool = "claude"` or
  `"copilot"`) has it write, once a week is over, what was written on that machine in three
  short lists, Done, Decided and Open: its journal lines, todos, notes and agent sessions, read
  from the commits sync made there. Each machine writes its own file,
  `weekly/GGGG/GGGG-Www-<host>.md`, so a week written at work goes only to the work machine's
  tool. The weekly digest shows them all; `nt week --summarize` writes one by hand, and
  `nt doctor` checks the tool.
- **Settings from nt.** `nt config` lists every setting of this machine and of the repository,
  with its value and what it does; `nt config set <key> <value>` changes one, in the right file,
  keeping its comments and refusing a value that would not load; `nt config get` and
  `nt config edit [--repo]` too. In the browser `,` shows them in the note's pane, beside the
  folders: enter flips a setting or asks for its value, `e` opens its file.
- The browser's own sync (`s`) now also compiles the weekly digest and writes the summaries, as
  the timer's does.
- The README's browser recording comes from a real Ghostty window, with a note's image drawn
  inline (`assets/demo/ghostty.sh`).
- goldmark 1.8.6 and `golang.org/x/text` 0.43.0.

## 0.3.0 (2026-10-27)

Follow links in the note, the weekly digest, journals in time order.

- **Links that point at nothing look broken.** In the browser's preview a link to a file that is
  not there is grey and struck through; a click still says what it pointed to.
- **Journals in time order.** When two machines add lines to the same day, the merge puts one
  machine's after the other's. Once the day is over, sync puts its Log back in time order (lines
  after midnight but before `day_starts` last) and drops a line the merge left twice. Today's
  journal is left alone: moving lines another machine is still adding to would duplicate them.
  The weekly digest shows every day's lines in time order, today's too. Like `nt doctor`, the
  preview does not count a journal's links to the days around it, or to a digest not written
  yet, as broken.
- **Follow links in the note.** In the browser a click on a link in the note follows it, and `f`
  puts letters on the links on screen: type them to follow one. `b` goes back to the note before,
  scrolled as it was. A note opens at the heading the link names; folders, images, other files
  and URLs open as they do elsewhere. The "Linked from" lines under a note follow too.
- **Weekly digest.** The machine with `weekly = true` compiles `weekly/GGGG/GGGG-Www.md` (the ISO
  week) on every sync: the notes made and changed that week, the todos done and due, the agent
  sessions per project, and each day's journal lines. It is written only when it changes and
  catches up on weeks it missed; `nt week [date|last]` compiles one by hand. Weekly digests,
  like journals, do not move. Turn it on in one machine's `~/.config/nt/config.toml`.
- `nt doctor` lists the links in the notes that point at nothing: a note deleted or renamed by
  hand, or a link to a note's old place written on a machine that did not have its move yet.
  The journals' links to days without a journal are left out; `--json` lists every link.
- The README shows the browser and the command line in two recordings, and says how nt is
  designed; `CONTRIBUTING.md`, `SECURITY.md` and an issue form say how to report a bug or a
  vulnerability.
- Copilot CLI sessions no longer end as `abandoned`. Its `agentStop` hook carries no message
  text, so its turns left no line in the report's log, and a session with no turns counts as
  abandoned. Every turn now adds a line, `turn ended` when there is no text.

## 0.2.0 (2026-10-27)

Todos, folders and the calendar.

- **Todos.** A todo is a task line in any note, `- [ ] text due:YYYY-MM-DD`; new ones go to
  `todo.md`, the root's or a folder's (docs/format.md §12). `nt todo [folder]` lists the open
  ones, overdue first; `nt todo add [--in folder]`, `done`, `undo`, `due` and `rm` change them,
  by `path:line` or words from their text. In the browser `x` opens the todo list, with the note
  each todo is in beside it: `x` checks one, `d` sets its due date, `a` adds one to the `todo.md`
  of the folder you are in, `X` shows the done ones. In nvim `<leader>tx` checks the todo
  under the cursor. The skill and `AGENTS.md` teach agents the same. `todo.md` merges line by
  line like the journals: run `nt init <repo>` once in an existing repository to add the
  `.gitattributes` line, which `nt doctor` checks.
- **Folders.** `nt mv` moves a note or a folder and `nt rename` gives a note a new title (the
  file name follows, its date kept) or a folder a new name. Every link to what moves and in it
  is fixed in the same pass, the images only that note uses go along, `[[wikilinks]]` to it
  become markdown links, and `pins` and `default_folder` follow a folder (docs/format.md §13).
  `--dry-run` shows what would change. `nt mkdir` makes a folder that git keeps while it is
  empty. In the browser `m` moves the selected note or folder, `R` renames it and `N` makes a
  folder.
- **Calendar.** `c` in the browser shows the month: the days with a journal, `•` on days with
  todos due (in `warn` once the day has passed), and under it the selected day's todos and agent
  sessions, with its journal in the preview. `h` `l` `j` `k` move by day and week, `[` `]` by
  month, `e` edits the day's journal (starting it), `x` lists that day's todos.
- The browser's footer shows nt's version at its right end when there is room and no message.

## 0.1.0 (2026-10-27)

The first release: phases 0 to 3 of [the design](docs/design.md#phases-each-ends-in-something-usable).

- **Notes from the terminal.** `nt t` opens today's journal in your editor, `nt a` adds a
  timestamped line to it, `nt n` makes a dated note and links it from the day's journal, `nt f`
  and `nt s` find notes with fzf and rg, `nt ls` lists a folder. Every command that prints data
  takes `--json`.
- **git is the sync.** `nt sync` commits, merges and pushes; `nt install --sync` runs it every
  2 minutes (launchd, or a systemd user timer). It never rebases and never leaves conflict
  markers: when both sides changed a note, the other version is kept beside it.
- **The browser.** `nt` opens folders and notes on the left and the rendered note on the right,
  images included in kitty-protocol terminals. Resize the list with the mouse or `<` `>`, select
  text with the mouse and copy it with `y`, delete a note with `D`.
- **The editor stays yours.** `nt install --nvim` adds nt's nvim plugin: `<leader>ip` pastes the
  clipboard's image beside the note, and sync waits while a note has unsaved changes.
- **Agents report in.** `nt install --hooks` gives every Claude Code and Copilot CLI session a
  report in `agents/YYYY/YYYY-MM-DD/`; `nt install --skill` teaches the agents nt, so they add
  their own Done, Decisions and Open with `nt agent write`. The machine with `digest = true`
  keeps each day's digest.
- **Coming from Obsidian.** `nt import obsidian <vault>` brings a vault over once: wikilinks and
  embeds become markdown links, names become slugs.
- Shell completions for bash and zsh: `nt completion bash|zsh`.
