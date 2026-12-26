// The editor page the Mac app shows a note in. The app calls window.nt with the note's text and
// path, and saves what the person writes: it takes a snapshot with beginSave, has nt write it, and
// says how that went (saved, failed, or conflict with the note as another writer left it). The
// page tells the app what it needs through post: an edit was made, links to check, a link to
// follow, a task to tick, an image to save, the word count. Nothing here touches the network or
// the disk.
import { Annotation, ChangeSet, Compartment, EditorState, Transaction } from "@codemirror/state";
import { EditorView, keymap } from "@codemirror/view";
import { defaultKeymap, history, historyKeymap, indentWithTab, redo, undo, undoDepth, redoDepth } from "@codemirror/commands";
import { noteMarkdown } from "./syntax.js";
import { post } from "./bridge.js";
import { dictated, headingLine, isDoubleTap, lineBreak, normalize, ownLine, rebase, startTask, taskLine, toggleTask } from "./edits.js";
import { findField, frontmatterRange, headingAt, hearingField, linkDests, livePreview, nextHit, noteField, setBacklinks, setBroken, setFind, setFocus, setFocusMode, setHearing, setReading } from "./livepreview.js";

// fromDisk marks a change another writer made, laid over the text: it is not the person's to save.
const fromDisk = Annotation.define();

// The note as nt last read or wrote it, the changes made since (base → the text), and a save
// under way: {seq, text, changes} with changes base → text.
let base = "";
let eol = "\n"; // the line break it is written with; the editor's own is "\n"
let pending = ChangeSet.empty(0);
let inflight = null;
let seq = 0;
let focusMode = false;
// reading: the note is for reading. Nothing in it takes the keyboard, so a click or a tap places
// no cursor and brings no keyboard up; the app's button turns it off, and on a touch screen a
// double tap, which starts editing where it lands.
let reading = false;
// writable holds whether the note can be changed: not a digest, nor a note that is gone (locked).
const writable = new Compartment();
let idle = 0;
let undoable = "";

// touch: an iPhone or iPad. The keyboard there corrects and capitalises as everywhere on the
// device, and a link on the line being edited shows an "open" chip.
const touch = typeof matchMedia === "function" && matchMedia("(pointer: coarse)").matches;

function extensions(path, readOnly) {
  return [
    noteField.init(() => ({ path, broken: new Set(), focused: false, focusMode, reading, touch })),
    history(),
    // Mod-[ goes to the app's Back before defaultKeymap takes it to outdent (Shift-Tab still does).
    keymap.of([{ key: "Escape", run: clearFind }, { key: "Mod-[", run: () => (post({ type: "back" }), true) }, ...defaultKeymap, ...historyKeymap, indentWithTab]),
    noteMarkdown(),
    EditorView.lineWrapping,
    writable.of(EditorState.readOnly.of(readOnly)),
    // a digest, which nt writes, takes no cursor either
    EditorView.editable.compute([noteField, EditorState.readOnly], (s) => !s.readOnly && !s.field(noteField).reading),
    EditorView.contentAttributes.of(
      touch ? { spellcheck: "true", autocorrect: "on", autocapitalize: "sentences" } : { spellcheck: "false", autocorrect: "off", autocapitalize: "off" },
    ),
    livePreview,
    hearingField,
    findField,
    EditorView.updateListener.of(changed),
    EditorView.updateListener.of((u) => {
      if (u.focusChanged) post({ type: "focus", on: u.view.hasFocus });
    }),
    EditorView.domEventHandlers({ paste: pasted, dragover: dragging, drop: dropped, touchstart: tapStart, touchend: tapEnd }),
  ];
}

const view = new EditorView({
  parent: document.getElementById("editor"),
  state: EditorState.create({ doc: "", extensions: extensions("", true) }),
});

function changed(u) {
  if (!u.docChanged) return;
  reportHistory();
  let mine = false;
  for (const tr of u.transactions) {
    if (!tr.docChanged || tr.annotation(fromDisk)) continue;
    pending = pending.compose(tr.changes);
    mine = true;
  }
  if (mine) post({ type: "edit" });
  if (view.state.field(findField).literal) reportFind();
  clearTimeout(idle);
  idle = setTimeout(report, 400);
}

// reportHistory tells the app whether there is something to undo or redo, for the keyboard bar.
function reportHistory() {
  const now = `${undoDepth(view.state) > 0} ${redoDepth(view.state) > 0}`;
  if (now === undoable) return;
  undoable = now;
  post({ type: "history", undo: undoDepth(view.state) > 0, redo: redoDepth(view.state) > 0 });
}

// lines changes each line the selection touches with f, for the keyboard bar.
function lines(f) {
  if (view.state.readOnly) return;
  const { from, to } = view.state.selection.main;
  const doc = view.state.doc;
  const changes = [];
  for (let n = doc.lineAt(from).number; n <= doc.lineAt(to).number; n++) {
    const l = doc.line(n);
    const text = f(l.text);
    if (text !== l.text) changes.push({ from: l.from, to: l.to, insert: text });
  }
  if (changes.length) view.dispatch({ changes, userEvent: "input" });
  view.focus();
}

// report tells the app the word count and the links to check, once the typing pauses.
function report() {
  post({ type: "check", dests: linkDests(view.state) });
  post({ type: "stats", words: words(view.state) });
}

function words(state) {
  const fm = frontmatterRange(state.doc);
  const text = state.doc.sliceString(fm ? fm.to : 0);
  return text.split(/\s+/).filter((w) => /[\p{L}\p{N}]/u.test(w)).length;
}

// written is text with the line breaks the note is written with.
const written = (text) => (eol === "\n" ? text : text.replaceAll("\n", eol));

// reportFind tells the app which hit the cursor is on, or was last past, of how many.
function reportFind() {
  const { hits } = view.state.field(findField);
  const from = view.state.selection.main.from;
  const past = hits.filter(([a]) => a <= from).length;
  post({ type: "find", at: hits.length ? Math.max(past, 1) : 0, of: hits.length });
}

// goHit selects hit i, scrolled to the middle, and tells the app which it is of how many.
function goHit(i) {
  const hit = view.state.field(findField).hits[i];
  if (hit) view.dispatch({ selection: { anchor: hit[0], head: hit[1] }, effects: EditorView.scrollIntoView(hit[0], { y: "center" }) });
  reportFind();
}

// findIn marks the find bar's words, taken as written, and goes to the first hit at or after the
// cursor.
function findIn(words) {
  view.dispatch({ effects: setFind.of({ words, literal: true }) });
  const from = view.state.selection.main.from;
  goHit(Math.max(view.state.field(findField).hits.findIndex(([a]) => a >= from), 0));
}

// findStep goes to the next hit (dir > 0) or the one before, round the ends.
function findStep(dir) {
  goHit(nextHit(view.state.field(findField).hits, view.state.selection.main.from, dir));
}

// clearFind takes the marks off the note, and closes the find bar when they were its; false when
// there are none, so Escape goes on.
function clearFind(v) {
  const { words, literal } = v.state.field(findField);
  if (!words) return false;
  v.dispatch({ effects: setFind.of({ words: "" }) });
  if (literal) post({ type: "endfind" });
  return true;
}

// goLine puts the cursor at the start of line n, from a search, so typing starts at what was
// found, and scrolls it to the middle.
function goLine(n) {
  if (n < 1 || n > view.state.doc.lines) return;
  const at = view.state.doc.line(n).from;
  view.dispatch({ selection: { anchor: at }, effects: EditorView.scrollIntoView(at, { y: "center" }) });
}

// retask puts text, a task line ticked or started, in place of line n.
function retask(n, text) {
  const doc = view.state.doc;
  if (view.state.readOnly || n < 1 || n > doc.lines || text === null) return;
  const l = doc.line(n);
  const box = () => view.domAtPos(l.from).node.parentElement?.closest(".cm-line")?.querySelector(".cm-check") ?? view.domAtPos(l.from).node.querySelector?.(".cm-check");
  const had = document.activeElement?.classList.contains("cm-check");
  view.dispatch({ changes: { from: l.from, to: l.to, insert: text }, userEvent: "input.toggle" });
  if (had) box()?.focus(); // ticked with the keyboard: the box, drawn again, keeps it
}

function scrollToAnchor(anchor) {
  const at = headingAt(view.state, anchor);
  if (at >= 0) view.dispatch({ effects: EditorView.scrollIntoView(at, { y: "start", yMargin: 24 }) });
}

// Images pasted or dropped go to the app, which saves them with nt paste and answers with the
// line that shows them (window.nt.insertImage).
function images(list) {
  return [...(list ?? [])].filter((f) => f.type.startsWith("image/"));
}

function sendImages(files, pos) {
  for (const f of files) {
    const r = new FileReader();
    r.onload = () => post({ type: "image", name: f.name || "image", mime: f.type, data: String(r.result).replace(/^data:[^,]*,/, ""), pos });
    r.readAsDataURL(f);
  }
}

function pasted(e, v) {
  const files = images(e.clipboardData?.files);
  if (!files.length || v.state.readOnly) return false;
  e.preventDefault();
  sendImages(files, v.state.selection.main.head);
  return true;
}

// dragging takes a drag that carries files, so that it is dropped here and not opened.
function dragging(e, v) {
  if (v.state.readOnly || reading || !e.dataTransfer?.types?.includes("Files")) return false;
  e.preventDefault();
  e.dataTransfer.dropEffect = "copy";
  return true;
}

function dropped(e, v) {
  const files = images(e.dataTransfer?.files);
  if (!files.length || v.state.readOnly || reading) return false;
  e.preventDefault();
  sendImages(files, v.posAtCoords({ x: e.clientX, y: e.clientY }, false));
  return true;
}

// A double tap on a note being read starts editing where it lands: the cursor goes there, the
// keyboard comes up, and the app hears that reading is off. A tap on a link, a tag, a task box
// or a button is that thing's own.
let down = null;
let lastTap = null;

function tapStart(e) {
  const t = e.touches.length === 1 ? e.touches[0] : null;
  down = t && { x: t.clientX, y: t.clientY };
  return false;
}

function tapEnd(e, v) {
  const t = e.changedTouches[0];
  const from = down;
  down = null;
  if (!reading || v.state.readOnly || !from || !t || e.touches.length) return false;
  if (e.target.closest?.("[data-href], [data-open], .cm-check, .cm-open, .cm-fm-tag, button")) return false;
  const tap = { x: t.clientX, y: t.clientY, at: e.timeStamp };
  if (Math.hypot(tap.x - from.x, tap.y - from.y) > 10) return false; // a scroll, not a tap
  const twice = isDoubleTap(lastTap, tap);
  lastTap = twice ? null : tap;
  if (!twice) return false;
  e.preventDefault();
  setReadingMode(false);
  const pos = v.posAtCoords({ x: tap.x, y: tap.y }, false);
  v.dispatch({ selection: { anchor: pos }, scrollIntoView: true });
  v.focus();
  post({ type: "reading", on: false });
  return true;
}

function setReadingMode(on) {
  reading = on;
  view.dispatch({ effects: setReading.of(on) });
  if (on) view.contentDOM.blur();
}

window.nt = {
  // load shows a note: {doc, path, readOnly, reading (for reading: no cursor until the app or a
  // double tap says so), backlinks: [{path, title, folder}], anchor, line, end (put the cursor at
  // the end and take the keyboard), find (a search's words, marked), top (how far it was
  // scrolled, in pixels, for Back)}.
  load({ doc, path, readOnly = false, reading: read = false, backlinks = [], anchor = "", line = 0, end = false, find = "", top = 0 }) {
    reading = read;
    lastTap = null;
    eol = lineBreak(doc);
    view.setState(EditorState.create({ doc: normalize(doc), extensions: extensions(path, readOnly) }));
    base = view.state.doc.toString();
    pending = ChangeSet.empty(base.length);
    inflight = null;
    // The new state starts unfocused; when the editor already has the keyboard (another note was
    // being edited) no focus event will come, so say so now, or no line would show its markdown.
    view.dispatch({ effects: [setBacklinks.of(backlinks), setFocus.of(view.hasFocus), setFind.of({ words: find })] });
    view.scrollDOM.scrollTop = 0;
    if (end) {
      view.dispatch({ selection: { anchor: view.state.doc.length }, scrollIntoView: true });
      view.focus();
    } else if (anchor) requestAnimationFrame(() => scrollToAnchor(anchor));
    else if (line > 0) requestAnimationFrame(() => goLine(line));
    else if (top > 0) requestAnimationFrame(() => { view.scrollDOM.scrollTop = top; });
    report();
    reportHistory();
  },
  line: goLine,
  // find marks words in the note and goes to the first hit from the cursor, "" takes the marks
  // off; findStep goes to the next hit or the one before. Both answer {type: "find", at, of}.
  find: findIn,
  findStep,
  backlinks(list) {
    view.dispatch({ effects: setBacklinks.of(list) });
  },
  // broken names the link destinations that point at nothing.
  broken(dests) {
    view.dispatch({ effects: setBroken.of(dests) });
  },
  anchor: scrollToAnchor,
  // zoom sizes the note on iPhone and iPad through the viewport, so its lines break to the
  // screen; WebKit's own page zoom there leaves the page as wide as it was and cuts it off.
  zoom(z) {
    const meta = document.querySelector("meta[name=viewport]");
    meta.content = `initial-scale=${z}, minimum-scale=${z}, maximum-scale=${z}`;
    requestAnimationFrame(() => (meta.content = `initial-scale=${z}, minimum-scale=${z}`)); // a pinch may still enlarge it
  },
  // top is how far the note is scrolled, in pixels, so Back can show it scrolled as it was.
  top() {
    return view.scrollDOM.scrollTop;
  },

  // beginSave is the text to save, {seq, text}, or null when there is nothing to save. Changes
  // made while it is saved are kept apart until the app says how the save went.
  beginSave() {
    if (inflight) return null;
    const text = view.state.doc.toString();
    if (text === base) {
      pending = ChangeSet.empty(text.length);
      return null;
    }
    inflight = { seq: ++seq, text, changes: pending };
    pending = ChangeSet.empty(text.length);
    return { seq: inflight.seq, text: written(text) };
  },
  // saved: nt wrote the snapshot. It returns whether there is more to save.
  saved(n) {
    if (!inflight || inflight.seq !== n) return !pending.empty;
    base = inflight.text;
    inflight = null;
    return !pending.empty;
  },
  // failed: nothing was written; the snapshot's changes are unsaved again.
  failed(n) {
    if (!inflight || inflight.seq !== n) return;
    pending = inflight.changes.compose(pending);
    inflight = null;
  },
  // conflict: another writer changed the note since it was read, and nt wrote nothing. Their
  // version is laid under the person's changes ("merged", saved next), or, when both changed the
  // same line, the person's version is saved over it and theirs kept as a conflict copy ("keep").
  conflict(n, theirs) {
    if (inflight && inflight.seq === n) window.nt.failed(n);
    return lay(theirs) ? "merged" : "keep";
  },
  // external: the file changed on disk while nothing was being saved. It returns whether the
  // editor took the change; when the person changed the same lines, the next save sorts it out.
  external(theirs) {
    if (inflight) return false;
    return lay(theirs);
  },

  // toggle checks or opens again the todo on line n with the day nt counts (done:).
  toggle(n, day) {
    retask(n, toggleTask(view.state.doc.line(n).text, day));
  },
  // start marks line n's task in progress (started:day), or open again when it is.
  start(n, day) {
    retask(n, startTask(view.state.doc.line(n).text, day));
  },
  // insertImage puts the markdown line nt paste printed on a line of its own at pos.
  insertImage(pos, line) {
    if (view.state.readOnly) return;
    view.dispatch({ ...ownLine(view.state.doc, pos, line), scrollIntoView: true, userEvent: "input.paste" });
    view.focus();
  },
  // reading turns reading on or off for the note shown.
  reading: setReadingMode,
  // text is the note as it is written to disk.
  text() {
    return written(view.state.doc.toString());
  },
  // locked keeps the note as it is while it is moved, or once its file is gone.
  locked(on) {
    view.dispatch({ effects: writable.reconfigure(EditorState.readOnly.of(on)) });
    if (on) view.contentDOM.blur();
  },
  focusMode(on) {
    focusMode = on;
    view.dispatch({ effects: setFocusMode.of(on) });
  },
  undo: () => undo(view),
  redo: () => redo(view),
  canUndo: () => undoDepth(view.state) > 0,
  canRedo: () => redoDepth(view.state) > 0,
  focus: () => view.focus(),

  // The keyboard bar on iPhone and iPad: a task box, a heading, a link around the selection,
  // the cursor for a photo, and done, which lets the keyboard go.
  task: () => lines(taskLine),
  heading: () => lines(headingLine),
  link() {
    if (view.state.readOnly) return;
    const { from, to } = view.state.selection.main;
    const text = view.state.sliceDoc(from, to);
    view.dispatch({ changes: { from, to, insert: `[${text}]()` }, selection: { anchor: text ? from + text.length + 3 : from + 1 }, userEvent: "input" });
    view.focus();
  },
  cursor: () => view.state.selection.main.head,
  blur: () => view.contentDOM.blur(),

  // The keyboard bar's mic: hearing shows the words the model may still change, faintly at the
  // cursor ("" when none); dictate puts settled words in at the cursor.
  hearing: (words) => view.dispatch({ effects: setHearing.of(words) }),
  dictate(words) {
    if (view.state.readOnly) return;
    const spec = dictated(view.state.doc, view.state.selection.main.head, words);
    if (spec) view.dispatch({ ...spec, scrollIntoView: true, userEvent: "input.dictate" });
  },
};

// lay puts theirs under the changes not yet saved; false when both changed the same line.
function lay(text) {
  const theirs = normalize(text);
  if (theirs === base) {
    eol = lineBreak(text);
    return true;
  }
  const r = rebase(base, theirs, pending);
  if (!r) return false;
  view.dispatch({ changes: r.apply, annotations: [fromDisk.of(true), Transaction.addToHistory.of(false)] });
  base = theirs;
  eol = lineBreak(text);
  pending = r.pending;
  return true;
}

post({ type: "ready" });
