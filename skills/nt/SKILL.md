---
name: nt
description: The person's notes and todos, kept by the nt command in a git-synced folder of markdown. Use it to look something up in their notes, add a line to today's journal, make a note, add or check off a todo, or — at the end of a piece of work, or when blocked — write this session's report with Done, Decisions and Open.
---

# nt: the person's notes

`nt` keeps plain markdown notes in a git repository (usually `~/notes`) and syncs it in the
background. Every command that prints data takes `--json`. Never run git in the notes
repository: `nt sync` is its only git writer.

## Find and read

- `nt s "<words>" --json`: search every note (rg); each match has `path`, `line` and `text`.
- `nt ls [folder] --json`: the folders and notes in a folder, newest first.
- `nt history <note> --json`: when the note changed and from which machine, newest first, from
  git's history; a change not yet synced is not in it.
- `weekly/GGGG/GGGG-Www.md` (ISO week) is the week's digest: its notes, todos, agent sessions
  and journal lines. Read it to see what a week held; never edit it, nt compiles it.
- Read a note with your file tools at the path `nt` prints (`nt _editor repo` prints the
  repository's folder). Links between notes are relative markdown links.

## Write

- `nt a "text"`: add a timestamped line to today's journal. Use it for a short fact the person
  should find in their day, not for long text.
- `nt n "Title" [folder] --json`: a new dated note, linked from today's journal; it prints the
  path. Then write the body into that file. Default folder: `inbox`.
- `nt paste <note> --name "what it shows"`: save the image on the clipboard beside the note and
  print the `![…](assets/…)` line to put in it.
- `nt mv <note|folder> <to> [--dry-run]`, `nt rename <note> "New title"`, `nt mkdir <folder>`:
  move, rename and make folders. nt fixes every link to and in what moves; never move notes
  with `mv` or `git mv`.
- Notes are GitHub markdown: `[Title](relative/path.md)` links, `![alt](assets/x.png)` images,
  flat YAML frontmatter (`title`, `date`, `tags`). No wikilinks, embeds or callouts. A note
  or warning box is a GitHub alert: a quote whose first line is `[!NOTE]`, `[!TIP]`,
  `[!IMPORTANT]`, `[!WARNING]` or `[!CAUTION]`, in capitals, the text on the lines after it.

## How to write

Write notes, journal lines and reports in Simplified Technical English (ASD-STE100) unless the
person asks for another style. Code, commands, paths, quoted text and the person's own words
stay as they are.

- One topic per sentence, one instruction per sentence. At most 20 words in an instruction,
  25 in a description; at most six sentences in a paragraph.
- Active voice, present tense. Instructions in the imperative: "Run the tests", not "The tests
  should be run".
- Use "must" for a requirement, "can" for a possibility; not "should", "may" or "might".
- One word for one meaning, the same word every time: "start", not "initiate", "launch" or
  "kick off" in turn. Plain words over long ones: "use", "show", "do", "get".
- No noun strings of more than three words: "the config of the sync timer", not "sync timer
  config value".
- Write the articles: "the file", "a note". No gerund as a verb: "when you save", not "when
  saving".
- A warning or a caution comes before the step it belongs to, as its own sentence.
- Steps in a numbered list, in the order they are done; facts that line up in a table.
- Keep the person's names for things (projects, hosts, tools) exactly as they write them.

## Drawings

A recommendation, as the writing style is. A technical note is easier to follow with a picture
of the thing it explains, so draw one without being asked when it helps, and only then.

- Draw when the text explains how parts connect, how data or control moves, how something
  changes in stages or over time, or how a deployment is laid out. A long technical note has
  one near its top, "in one picture".
- Do not draw for a short answer, a list of facts, plain steps or a journal line: a table or a
  numbered list is the better form there. One drawing for one idea, under the heading it
  explains, with a sentence before it that says what it shows.
- Make a designed SVG, not a flowchart: no mermaid and no ASCII art unless the person asks for
  one. `drawing.svg` beside this file is the pattern: copy its `<style>` and `<defs>` as they
  are (nt's colours, light and dark) and build the drawing from its parts.
  - A canvas 1000 wide and as high as it needs, on the `bg` card. The title at the top left
    (`t`), one line at the top right that says how to read it (`s e`).
  - A part is a `card` with its name (`h`) and one or two short lines (`s`). `key` is the part
    the note is about, one in a drawing. `out` is a part outside the person's control.
  - Arrows (`a`) end short of the cards. A label by each (`l`), an endpoint, port or command
    under it in mono (`c`). The warning colour (`w`, `bad`) is for a fault or a risk only.
  - A `<title>` and a `<desc>`. Text of at least 11 px, nothing that overlaps, room around
    every card. No other colours, no gradients, no shadows.
- Write the file, then `nt paste <note> --from <file.svg> --name "what it shows"` saves it
  beside the note and prints the line that shows it. The alt text says what the picture shows.

## The person's own style

`nt style [folder]` prints the person's own rules for writing and drawing: `style.md` in the
root of the notes holds everywhere, one in a folder for the notes under it. Run it before you
write a note, with the folder the note goes to. What it prints comes before everything in How
to write and Drawings above, and a folder's `style.md` before the root's; where it says
nothing, the recommendations above hold. It prints nothing when the person has none.

When the person tells you how they want their notes written or drawn from now on, offer to
put it in `style.md` (the root's, or the folder's), so that every agent follows it.

## Todos

A todo is a task line, `- [ ] text due:YYYY-MM-DD`, in progress `- [ ] text started:YYYY-MM-DD`, and once done `- [x] text done:YYYY-MM-DD`,
in a `todo.md` or in a note whose frontmatter says `todos: true`; any other note's task lines
are a checklist, not todos (`nt todo on <note>` makes them todos, `off` a checklist). New ones
go to `todo.md`, the root's or a folder's.

- `nt todo [folder] --json`: the open todos, overdue first, in every note or under folder
  (`--done`: the done ones, `--all`: both); each has `rel`, `line`, `text`, `due`, `started`,
  `in_progress`, `hash`. The ones in progress come first.
- `nt todo add "text" --due fri`: add one when the person asks you to remember something for
  them; `--in work` puts it in `work/todo.md`, `--section "Next week"` under that heading there (made
  when missing; Inbox otherwise). `--due` takes YYYY-MM-DD, today, tomorrow,
  mon…sun, +3d, +2w.
- `nt todo done <todo>`, `nt todo start <todo>` (mark it in progress: do this when you begin
  working on it), `nt todo stop <todo>`, `nt todo due <todo> <when>` (`none` clears the date),
  `nt todo undo <todo>`, `nt todo rm <todo>`: `<todo>` is `path:line@hash` from the list
  (`rel`, `line` and `hash`: when the todo changed since, nothing is written; list again), or
  words from its text. A change gives the todo a new hash, which `--json` prints.

## This session's report

flok logs this session into nt (start, turns, blocks, end) in
`agents/YYYY/YYYY-MM-DD/<host>--<agent>--<project>--<session>.md`. Add your own account when
a piece of work is finished, when you are blocked, or when the person asks:

```sh
nt agent write --status done --summary "One line: the outcome" <<'EOF'
## Done
- what changed, with paths or commit hashes
## Decisions
- what you chose and why, briefly
## Open
- what is left, and who it waits on
EOF
```

- `--status` is `done`, `blocked` or `failed` (or `in-progress` while the session runs).
- The command finds the report by this session's working folder; `--session <id>` picks one.
  When it says that two sessions are at work here, run it again with the id of yours.
  Each write replaces Done, Decisions and Open, so write the whole account each time.
- Keep it short and factual, in Simplified Technical English as above. No secrets, tokens,
  passwords or transcripts: the notes are pushed to GitHub.
- The day's `README.md` in the same folder is generated from the reports. Do not edit it.
