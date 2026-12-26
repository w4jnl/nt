// nt's live preview: a note reads as rendered text, and the markdown of a line shows only while
// the cursor is on it. Headings' # marks then hang in the left margin, so the text never moves.
// Everything here is decoration: the document is the note's markdown, byte for byte.
import { Decoration, EditorView, ViewPlugin, WidgetType } from "@codemirror/view";
import { StateEffect, StateField } from "@codemirror/state";
import { ensureSyntaxTree, syntaxTree } from "@codemirror/language";
import { post } from "./bridge.js";
import { paragraphAt } from "./edits.js";
import { codeMarks } from "./code.js";
import { MathWidget, mathSource } from "./math.js";
import { DiagramWidget, isDiagram } from "./diagram.js";

// setBroken names the link destinations, as written, that point at nothing (the app checks).
export const setBroken = StateEffect.define();
// setFocus says whether the editor has the keyboard: without it no line shows its markdown.
export const setFocus = StateEffect.define();
// setReading turns reading on or off: while it is on a click or a tap places no cursor, so no
// line shows its markdown; links, tags and task boxes answer as before.
export const setReading = StateEffect.define();
// setBacklinks gives the notes that link to this one: [{path, title, folder}].
export const setBacklinks = StateEffect.define();
// setFocusMode turns focus mode on or off: the paragraph being written stays, the rest dims.
export const setFocusMode = StateEffect.define();

// setHearing gives the words being dictated that the model may still change, "" when none.
export const setHearing = StateEffect.define();

// hearingField shows them faintly at the cursor, until they are settled and put in the text.
export const hearingField = StateField.define({
  create: () => "",
  update(v, tr) {
    for (const e of tr.effects) if (e.is(setHearing)) v = e.value;
    return v;
  },
  provide: (f) =>
    EditorView.decorations.compute([f, "selection"], (state) => {
      const words = state.field(f);
      if (!words) return Decoration.none;
      return Decoration.set([Decoration.widget({ widget: new TextWidget(" " + words, "cm-hearing"), side: 1 }).range(state.selection.main.head)]);
    }),
});

// setFind gives the words to mark, {words, literal}; words is "" for none. A search's (nt s) are
// a regular expression and stay until the text changes or Escape; the find bar's are literal and
// stay while the bar is open, their places counted again when the text changes. findField keeps
// them with their places, and marks each in cm-hit (on-accent on accent), the one the selection
// is on in cm-hit-now too.
export const setFind = StateEffect.define();
const NO_FIND = { words: "", literal: false, hits: [] };
export const findField = StateField.define({
  create: () => NO_FIND,
  update(v, tr) {
    let { words, literal } = v;
    if (tr.docChanged && !literal) words = "";
    for (const e of tr.effects) if (e.is(setFind)) ({ words, literal = false } = e.value);
    if (!words) return NO_FIND;
    if (words === v.words && literal === v.literal && !tr.docChanged) return v;
    return { words, literal, hits: findHits(tr.newDoc.toString(), words, literal) };
  },
  provide: (f) =>
    EditorView.decorations.compute([f, "selection"], (state) => {
      const { hits } = state.field(f);
      if (!hits.length) return Decoration.none;
      return Decoration.set(hits.map(([a, b]) => (isNow(state, a, b) ? hitNow : hit).range(a, b)));
    }),
});
const hit = Decoration.mark({ class: "cm-hit" });
const hitNow = Decoration.mark({ class: "cm-hit cm-hit-now" });

// isNow says whether the hit from a to b is the one the selection is on.
const isNow = (state, a, b) => state.selection.main.from === a && state.selection.main.to === b;

// findHits is where words occur in text, [from, to] each, as rg finds them: a regular
// expression, case ignored unless it has a capital; one that is no regular expression is taken
// as written. #tag words keep a search to notes, so they are left out. literal takes all of
// words as written, for the find bar.
export function findHits(text, words, literal = false) {
  const w = literal
    ? words
    : words
        .split(/\s+/)
        .filter((x) => x && !/^#\p{L}/u.test(x))
        .join(" ");
  if (!w) return [];
  const escaped = w.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const flags = /\p{Lu}/u.test(w) ? "gu" : "giu";
  let re;
  try {
    re = new RegExp(literal ? escaped : w, flags);
  } catch {
    re = new RegExp(escaped, flags);
  }
  const out = [];
  for (const m of text.matchAll(re)) if (m[0]) out.push([m.index, m.index + m[0].length]);
  return out;
}

// nextHit is the hit to go to from pos among hits: forward (dir > 0) the first that starts
// after pos, back the last that starts before it, round the ends; -1 with none.
export function nextHit(hits, pos, dir) {
  if (!hits.length) return -1;
  if (dir > 0) {
    const i = hits.findIndex(([a]) => a > pos);
    return i < 0 ? 0 : i;
  }
  for (let i = hits.length - 1; i >= 0; i--) if (hits[i][0] < pos) return i;
  return hits.length - 1;
}

// noteField is what the preview knows besides the text: the note's repository path, its broken
// links, the focus and focus mode, whether the note is being read (setReading), and whether the
// screen is touched rather than clicked.
export const noteField = StateField.define({
  create: () => ({ path: "", broken: new Set(), focused: false, focusMode: false, reading: false, touch: false }),
  update(v, tr) {
    for (const e of tr.effects) {
      if (e.is(setBroken)) v = { ...v, broken: new Set(e.value) };
      else if (e.is(setFocus)) v = { ...v, focused: e.value };
      else if (e.is(setFocusMode)) v = { ...v, focusMode: e.value };
      else if (e.is(setReading)) v = { ...v, reading: e.value };
    }
    return v;
  },
});

// activeLines are the line numbers the selection touches while the editor has focus; none while
// the note is being read.
export function activeLines(state) {
  const lines = new Set();
  const { focused, reading } = state.field(noteField);
  if (!focused || reading) return lines;
  for (const r of state.selection.ranges) {
    const a = state.doc.lineAt(r.from).number;
    const b = state.doc.lineAt(r.to).number;
    for (let n = a; n <= b; n++) lines.add(n);
  }
  return lines;
}

function touches(state, active, from, to) {
  const a = state.doc.lineAt(from).number;
  const b = state.doc.lineAt(to).number;
  for (let n = a; n <= b; n++) if (active.has(n)) return true;
  return false;
}

// external says whether a link destination leaves the repository: a URL or an absolute path.
export function external(dest) {
  return /^[a-z][a-z0-9+.-]*:/i.test(dest) || dest.startsWith("/");
}

// resolve is the repository path a relative link in the note at notePath points to, without its
// #anchor, or "" for an external link or one that only names an anchor.
export function resolve(notePath, dest) {
  dest = cleanDest(dest);
  if (external(dest)) return "";
  let p = dest.split("#")[0];
  if (!p) return "";
  try {
    p = decodeURIComponent(p);
  } catch {
    // a stray % stays as written
  }
  const parts = notePath.split("/").slice(0, -1);
  for (const seg of p.split("/")) {
    if (seg === "" || seg === ".") continue;
    if (seg === "..") {
      if (!parts.length) return "";
      parts.pop();
    } else parts.push(seg);
  }
  return parts.join("/");
}

// cleanDest takes the angle brackets off <path with spaces.md>.
export function cleanDest(dest) {
  return dest.startsWith("<") && dest.endsWith(">") ? dest.slice(1, -1) : dest;
}

// assetURL is the URL the app serves a repository file at, for images.
export function assetURL(repoPath) {
  return "nt-asset://repo/" + repoPath.split("/").map(encodeURIComponent).join("/");
}

// frontmatterRange is the frontmatter's span, from the opening --- to the end of the closing one.
export function frontmatterRange(doc) {
  if (doc.lines < 2 || doc.line(1).text !== "---") return null;
  for (let n = 2; n <= doc.lines; n++) {
    const t = doc.line(n).text;
    if (t === "---" || t === "...") return { from: 0, to: doc.line(n).to, lines: n };
  }
  return null;
}

const MONTHS = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];
const DAYS = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];

// frontmatterParts are what the folded frontmatter shows: the long date and the tags. A journal
// shows nothing: its heading is the date.
export function frontmatterParts(text) {
  const keys = {};
  let list = null;
  for (const line of text.split("\n").slice(1, -1)) {
    const item = /^\s+-\s+(.*)$/.exec(line);
    if (item && list) {
      keys[list].push(unquote(item[1]));
      continue;
    }
    const kv = /^([A-Za-z0-9_-]+):\s*(.*)$/.exec(line);
    if (!kv) continue;
    list = null;
    let v = kv[2].trim();
    if (v === "") {
      keys[kv[1]] = [];
      list = kv[1];
    } else if (v.startsWith("[") && v.endsWith("]")) {
      keys[kv[1]] = v.slice(1, -1).split(",").map((s) => unquote(s.trim())).filter(Boolean);
    } else keys[kv[1]] = unquote(v);
  }
  if (keys.type === "daily") return { daily: true, date: "", tags: [] };
  let date = "";
  const d = /^(\d{4})-(\d{2})-(\d{2})$/.exec(keys.date ?? "");
  if (d) {
    const day = new Date(Date.UTC(+d[1], +d[2] - 1, +d[3]));
    date = `${DAYS[day.getUTCDay()]} ${+d[3]} ${MONTHS[+d[2] - 1]} ${d[1]}`;
  }
  const tags = Array.isArray(keys.tags) ? keys.tags : keys.tags ? [keys.tags] : [];
  return { daily: false, date, tags };
}

// frontmatterSummary is that line as text.
export function frontmatterSummary(text) {
  return frontmatterSummaryOf(frontmatterParts(text));
}

function frontmatterSummaryOf({ daily, date, tags }) {
  if (daily) return "";
  const parts = [];
  if (date) parts.push(date);
  if (tags.length) parts.push(tags.join(", "));
  if (!parts.length) return "properties";
  return parts.join(" · ");
}

// tagSearch is the search a tag in that line runs: #tag, lowercase, as nt compares tags.
export function tagSearch(tag) {
  return "#" + tag.trim().replace(/^#/, "").replace(/\/+$/, "").toLowerCase();
}

function unquote(s) {
  return s.replace(/^(["'])(.*)\1$/, "$2");
}

class ImageWidget extends WidgetType {
  constructor(src, alt) {
    super();
    this.src = src;
    this.alt = alt;
  }
  eq(o) {
    return o.src === this.src && o.alt === this.alt;
  }
  toDOM() {
    const wrap = document.createElement("span");
    wrap.className = "cm-image";
    const img = document.createElement("img");
    img.src = this.src;
    img.alt = this.alt;
    img.addEventListener("error", () => wrap.classList.add("cm-image-missing"));
    wrap.append(img);
    if (this.alt) {
      const cap = document.createElement("span");
      cap.className = "cm-caption";
      cap.textContent = this.alt;
      wrap.append(cap);
    }
    return wrap;
  }
  get estimatedHeight() {
    return 240;
  }
}

class TextWidget extends WidgetType {
  constructor(text, cls) {
    super();
    this.text = text;
    this.cls = cls;
  }
  eq(o) {
    return o.text === this.text && o.cls === this.cls;
  }
  toDOM() {
    const s = document.createElement("span");
    s.className = this.cls;
    s.textContent = this.text;
    return s;
  }
}

// CopyWidget is the copy glyph (two squares) at a code block's top right: a click puts the code
// on the clipboard, by the app when the page is in one (the pasteboard), else by the browser,
// and shows a check for a moment. The block's text is its identity, so it is drawn again only
// when the code changes.
const copySVG =
  '<svg viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linejoin="round" aria-hidden="true">' +
  '<rect x="5.5" y="5.5" width="8" height="8" rx="1.5"/><path d="M10.5 5.5V3.5a1 1 0 0 0-1-1h-6a1 1 0 0 0-1 1v6a1 1 0 0 0 1 1h2"/></svg>';
const checkSVG =
  '<svg viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
  '<path d="M3 8.5l3.2 3L13 4.5"/></svg>';

class CopyWidget extends WidgetType {
  constructor(text) {
    super();
    this.text = text;
  }
  eq(o) {
    return o.text === this.text;
  }
  toDOM() {
    const b = document.createElement("button");
    b.className = "cm-copy";
    b.type = "button";
    b.innerHTML = copySVG;
    b.title = "Copy the code";
    b.setAttribute("aria-label", "Copy the code");
    b.addEventListener("mousedown", (e) => e.preventDefault()); // the cursor stays where it is
    b.addEventListener("click", (e) => {
      e.preventDefault();
      if (globalThis.webkit?.messageHandlers?.nt) post({ type: "copy", text: this.text });
      else navigator.clipboard?.writeText(this.text);
      b.innerHTML = checkSVG;
      b.classList.add("cm-copied");
      clearTimeout(b.back);
      b.back = setTimeout(() => {
        b.innerHTML = copySVG;
        b.classList.remove("cm-copied");
      }, 1200);
    });
    return b;
  }
  ignoreEvent() {
    return true;
  }
}

// CheckWidget is a task's checkbox: ○ open, ◐ in progress (started:), ✓ done, named after the
// task's text. A click asks the app to tick it, an Option-click to start or stop it (the app
// knows the day). While the note is for reading, Tab goes from box to box and Space ticks one;
// while it is written, Tab indents and the box is text on the cursor's line.
class CheckWidget extends WidgetType {
  constructor(checked, started = false, label = "", reading = false) {
    super();
    this.checked = checked;
    this.started = started;
    this.label = label;
    this.reading = reading;
  }
  eq(o) {
    return o.checked === this.checked && o.started === this.started && o.label === this.label && o.reading === this.reading;
  }
  toDOM(view) {
    const s = document.createElement("span");
    s.className = "cm-check" + (this.checked ? " cm-check-done" : this.started ? " cm-check-doing" : "");
    s.textContent = this.checked ? "✓" : this.started ? "◐" : "○";
    s.setAttribute("role", "checkbox");
    s.setAttribute("aria-checked", String(this.checked));
    s.setAttribute("aria-label", this.started && !this.checked ? `${this.label}, in progress` : this.label);
    if (this.reading) s.tabIndex = 0;
    const act = (e) => {
      e.preventDefault();
      if (view.state.readOnly) return;
      post({ type: e.altKey ? "start" : "toggle", line: view.state.doc.lineAt(view.posAtDOM(s)).number });
    };
    s.addEventListener("mousedown", act);
    s.addEventListener("keydown", (e) => {
      if (e.key === " ") act(e);
    });
    return s;
  }
}

// OpenChip follows a link from the line being edited on a touch screen, where a tap on the link
// places the cursor and there is no Command-click.
class OpenChip extends WidgetType {
  constructor(href) {
    super();
    this.href = href;
  }
  eq(o) {
    return o.href === this.href;
  }
  toDOM() {
    const s = document.createElement("span");
    s.className = "cm-open";
    s.textContent = "open ↗";
    s.setAttribute("role", "button");
    s.setAttribute("aria-label", "Open the link");
    // the widget keeps its events from the editor, so it answers the tap itself
    s.addEventListener("mousedown", (e) => {
      e.preventDefault();
      post({ type: "open", href: this.href });
    });
    return s;
  }
  ignoreEvent() {
    return true;
  }
}

const chip = (href) => Decoration.widget({ widget: new OpenChip(href), side: 1 });

// FrontmatterWidget is the folded frontmatter's line; each tag in it is its own span, which a
// click turns into a search for the tag.
class FrontmatterWidget extends WidgetType {
  constructor(parts) {
    super();
    this.parts = parts;
    this.summary = frontmatterSummaryOf(parts);
  }
  eq(o) {
    return o.summary === this.summary;
  }
  toDOM() {
    const d = document.createElement("div");
    d.className = this.summary ? "cm-fm-summary" : "cm-fm-none";
    d.title = "Click to show the frontmatter";
    const { date, tags } = this.parts;
    if (!tags.length) {
      d.textContent = this.summary;
      return d;
    }
    if (date) d.append(date + " · ");
    tags.forEach((t, i) => {
      if (i > 0) d.append(", ");
      const s = document.createElement("span");
      s.className = "cm-fm-tag";
      s.dataset.tag = t;
      s.textContent = t;
      s.title = "Search for " + tagSearch(t);
      d.append(s);
    });
    return d;
  }
  ignoreEvent() {
    return false;
  }
}

// TableWidget is a table drawn as one while the cursor is outside it; the cells keep their
// code, emphasis and links, which click as elsewhere. A click on it puts the cursor in the
// table, whose source then shows. While the note is for reading no click does that, so the
// table would be one block that selects whole or not at all: there the mouse is the browser's
// (ignoreEvent), which selects and copies the cells' text, and the widget follows its own links.
// hits are the find's words in it, [from, to, now] from the table's start, marked in the cells.
class TableWidget extends WidgetType {
  constructor(head, aligns, rows, reading = false, hits = []) {
    super();
    this.head = head;
    this.aligns = aligns;
    this.rows = rows;
    this.reading = reading;
    this.hits = hits;
    this.key = JSON.stringify([head, aligns, rows, reading, hits]);
  }
  eq(o) {
    return o.key === this.key;
  }
  toDOM() {
    const t = document.createElement("table");
    t.className = "cm-tbl";
    const row = (cells, tag) => {
      const tr = document.createElement("tr");
      cells.forEach((parts, i) => {
        const c = document.createElement(tag);
        if (this.aligns[i]) c.style.textAlign = this.aligns[i];
        for (const p of parts) {
          const text = marked(p, this.hits).map(([t, cls]) => {
            if (!cls) return t;
            const m = document.createElement("span");
            m.className = cls;
            m.textContent = t;
            return m;
          });
          if (p.t === "text") {
            c.append(...text);
            continue;
          }
          const s = document.createElement(p.t === "link" ? "span" : p.t === "code" ? "code" : p.t);
          s.append(...text);
          if (p.t === "code") s.className = "cm-icode";
          if (p.t === "link") {
            s.className = p.broken ? "cm-link cm-link-broken" : "cm-link";
            s.dataset.href = p.href;
            s.title = p.href;
          }
          c.append(s);
        }
        tr.append(c);
      });
      return tr;
    };
    const thead = document.createElement("thead");
    thead.append(row(this.head, "th"));
    const tbody = document.createElement("tbody");
    for (const r of this.rows) tbody.append(row(r, "td"));
    t.append(thead, tbody);
    if (this.reading) {
      t.classList.add("cm-tbl-reading");
      t.addEventListener("click", (e) => {
        const el = e.target.closest?.("[data-href]");
        if (!el || !getSelection().isCollapsed) return; // a drag that ended on a link selected it
        e.preventDefault();
        post({ type: "open", href: el.dataset.href });
      });
    }
    return t;
  }
  // Touches stay CodeMirror's, so two taps on a table start writing as they do elsewhere.
  ignoreEvent(e) {
    return this.reading && /^(mouse|pointer|drag|click|dblclick|selectionchange|selectstart|copy)/.test(e?.type ?? "");
  }
  get estimatedHeight() {
    return 32 * (this.rows.length + 1);
  }
}

// marked splits a run of a cell, {text, at}, into [text, class] pieces, the hits in it in cm-hit.
export function marked({ text, at }, hits) {
  const out = [];
  let pos = 0;
  for (const [a, b, now] of hits) {
    const from = Math.max(a - at, pos);
    const to = Math.min(b - at, text.length);
    if (from >= to) continue;
    if (from > pos) out.push([text.slice(pos, from), ""]);
    out.push([text.slice(from, to), now ? "cm-hit cm-hit-now" : "cm-hit"]);
    pos = to;
  }
  if (pos < text.length) out.push([text.slice(pos), ""]);
  return out;
}

// cellParts is a table cell's content as the widget draws it: text, with code, em, strong,
// del and link runs, each with where its text starts from the table's start (at).
function cellParts(doc, cell, broken, start) {
  const parts = [];
  let pos = cell.from;
  const text = (a, b) => {
    if (b > a) parts.push({ t: "text", text: doc.sliceString(a, b), at: a - start });
  };
  const inner = (n, markName) => {
    const m = n.getChildren(markName);
    const from = m[0]?.to ?? n.from;
    return { text: doc.sliceString(from, m[1]?.from ?? n.to), at: from - start };
  };
  for (let c = cell.firstChild; c; c = c.nextSibling) {
    text(pos, c.from);
    switch (c.name) {
      case "InlineCode":
        parts.push({ t: "code", ...inner(c, "CodeMark") });
        break;
      case "Emphasis":
        parts.push({ t: "em", ...inner(c, "EmphasisMark") });
        break;
      case "StrongEmphasis":
        parts.push({ t: "strong", ...inner(c, "EmphasisMark") });
        break;
      case "Strikethrough":
        parts.push({ t: "del", ...inner(c, "StrikethroughMark") });
        break;
      case "Link": {
        const marks = c.getChildren("LinkMark");
        const url = c.getChild("URL");
        if (marks.length < 2 || !url) {
          text(c.from, c.to);
          break;
        }
        const href = cleanDest(doc.sliceString(url.from, url.to));
        parts.push({ t: "link", text: doc.sliceString(marks[0].to, marks[1].from), at: marks[0].to - start, href, broken: broken.has(href) });
        break;
      }
      default:
        text(c.from, c.to);
    }
    pos = c.to;
  }
  text(pos, cell.to);
  return parts;
}

// alignsOf reads a table's delimiter row: `:---` left, `---:` right, `:---:` center, else none.
export function alignsOf(delim) {
  return delim
    .replace(/^\s*\|/, "")
    .replace(/\|\s*$/, "")
    .split("|")
    .map((c) => {
      const s = c.trim();
      if (s.startsWith(":") && s.endsWith(":")) return "center";
      if (s.endsWith(":")) return "right";
      if (s.startsWith(":")) return "left";
      return null;
    });
}

class BacklinksWidget extends WidgetType {
  constructor(items) {
    super();
    this.items = items;
  }
  eq(o) {
    return JSON.stringify(o.items) === JSON.stringify(this.items);
  }
  toDOM() {
    const d = document.createElement("div");
    d.className = "cm-backlinks";
    // the widget keeps its events from the editor, so its links answer clicks themselves
    d.addEventListener("mousedown", (e) => {
      const a = e.target.closest("[data-open]");
      e.preventDefault();
      if (a) post({ type: "open", path: a.dataset.open });
    });
    const h = document.createElement("div");
    h.className = "cm-backlinks-head";
    h.textContent = "Linked from";
    d.append(h);
    for (const it of this.items) {
      const a = document.createElement("a");
      a.className = "cm-backlink";
      a.dataset.open = it.path;
      a.href = "#";
      const t = document.createElement("span");
      t.textContent = it.title || it.path;
      const f = document.createElement("span");
      f.className = "cm-backlink-folder";
      f.textContent = it.folder;
      a.append(t, f);
      d.append(a);
    }
    return d;
  }
  ignoreEvent() {
    return true;
  }
}

const hide = Decoration.replace({});
const mark = (cls, attributes) => Decoration.mark(attributes ? { class: cls, attributes } : { class: cls });
const line = (cls) => Decoration.line({ class: cls });

const NAV = /^\s*(\[[^\]]*\]\([^)]*\)\s*(·\s*)?)+$/;

// ALERTS are GitHub's note boxes (docs/format.md): a quote whose first line is `[!NOTE]`,
// `[!TIP]`, `[!IMPORTANT]`, `[!WARNING]` or `[!CAUTION]`, drawn with the kind's word as a title.
const ALERTS = { note: "Note", tip: "Tip", important: "Important", warning: "Warning", caution: "Caution" };
const ALERT_TAG = /^\s{0,3}>\s*\[!(note|tip|important|warning|caution)\]\s*$/i;

// alertKind is the kind an alert's first line names, in lowercase, or "" for a plain quote.
export function alertKind(firstLine) {
  const m = ALERT_TAG.exec(firstLine);
  return m ? m[1].toLowerCase() : "";
}
const TIME = /^\d{1,2}:\d{2}(?=\s|$)/;
const META = /\b(?:due|started|done):\d{4}-\d{2}-\d{2}\b/g;

// buildDecorations is the preview of the whole note for its state: what is hidden, replaced or
// styled. It reads only the state, so the tests run it without a screen.
export function buildDecorations(state) {
  const { path, broken, touch, reading } = state.field(noteField);
  const active = activeLines(state);
  const doc = state.doc;
  const fm = frontmatterRange(doc);
  const out = [];
  const add = (deco, from, to = from) => out.push(deco.range(from, to));
  const isActive = (from, to = from) => touches(state, active, from, to);
  const lines = (from, to, cls) => {
    const a = doc.lineAt(from).number;
    const b = doc.lineAt(to).number;
    for (let n = a; n <= b; n++) {
      let c = cls;
      if (n === a) c += " " + cls + "-first";
      if (n === b) c += " " + cls + "-last";
      add(line(c), doc.line(n).from);
    }
  };
  const tree = ensureSyntaxTree(state, doc.length, 500) ?? syntaxTree(state);

  tree.iterate({
    enter(node) {
      const { name, from, to } = node;
      if (fm && name !== "Document" && from <= fm.to) return to <= fm.to ? false : undefined;
      const h = /^ATXHeading(\d)$/.exec(name) ?? /^SetextHeading(\d)$/.exec(name);
      if (h) {
        add(line("cm-h" + h[1]), doc.lineAt(from).from);
        return;
      }
      switch (name) {
        case "HeaderMark": {
          const parent = node.node.parent;
          if (parent?.name.startsWith("Setext")) {
            if (!isActive(from)) add(hide, from, to);
            return;
          }
          const space = doc.sliceString(to, to + 1) === " " ? 1 : 0;
          if (from === parent?.from) {
            if (isActive(from)) add(mark("cm-hang"), from, to + space);
            else add(hide, from, to + space);
          } else if (!isActive(from)) add(hide, from, to);
          return;
        }
        case "Emphasis":
          add(mark("cm-em"), from, to);
          return;
        case "StrongEmphasis":
          add(mark("cm-strong"), from, to);
          return;
        case "Strikethrough":
          add(mark("cm-strike"), from, to);
          return;
        case "InlineCode":
          add(mark("cm-icode"), from, to);
          return;
        case "EmphasisMark":
        case "StrikethroughMark":
          if (!isActive(from)) add(hide, from, to);
          return;
        case "CodeMark":
          if (node.node.parent?.name === "InlineCode" && !isActive(from)) add(hide, from, to);
          return;
        case "Link":
          return link(node.node);
        case "Image":
          image(node.node);
          return false;
        case "URL": {
          const parent = node.node.parent?.name;
          if (parent === "Link" || parent === "Image" || parent === "LinkReference") return;
          const href = doc.sliceString(from, to);
          add(mark("cm-link", { "data-href": href, title: href }), from, to);
          if (touch && isActive(from)) add(chip(href), to);
          return;
        }
        case "Autolink": {
          if (isActive(from)) return;
          for (const m of node.node.getChildren("LinkMark")) add(hide, m.from, m.to);
          return;
        }
        case "ListMark":
          listMark(node.node);
          return;
        case "Task": {
          const text = doc.sliceString(from, to);
          for (const m of text.matchAll(META)) add(mark("cm-meta"), from + m.index, from + m.index + m[0].length);
          return;
        }
        case "Blockquote": {
          const kind = alertKind(doc.sliceString(from, doc.lineAt(from).to));
          if (!kind) {
            lines(from, to, "cm-quote");
            return;
          }
          // an alert (GitHub's note box): the lines in the kind's tint, the tag its title
          lines(from, to, "cm-alert");
          for (let n = doc.lineAt(from).number; n <= doc.lineAt(to).number; n++) add(line("cm-alert-" + kind), doc.line(n).from);
          const tag = doc.lineAt(from).text.indexOf("[!");
          const a = doc.lineAt(from).from + tag;
          const b = a + doc.lineAt(from).text.slice(tag).trimEnd().length;
          if (isActive(from)) add(mark("cm-syntax"), a, b);
          else add(Decoration.replace({ widget: new TextWidget(ALERTS[kind], "cm-alert-title") }), a, b);
          return;
        }
        case "QuoteMark": {
          if (isActive(from)) add(mark("cm-syntax"), from, to);
          else add(hide, from, doc.sliceString(to, to + 1) === " " ? to + 1 : to);
          return;
        }
        case "HorizontalRule":
          if (!isActive(from)) add(Decoration.replace({ widget: new TextWidget("", "cm-hr") }), from, to);
          return;
        case "FencedCode": {
          lines(from, to, "cm-code");
          const open = isActive(from, to);
          for (const m of node.node.getChildren("CodeMark")) {
            if (open) add(mark("cm-syntax"), m.from, m.to);
            else add(hide, m.from, m.to);
          }
          const info = node.node.getChild("CodeInfo");
          if (info) add(mark("cm-codeinfo"), info.from, info.to);
          const code = node.node.getChildren("CodeText");
          for (const c of code) codeMarks(tree, c.from, c.to, (a, b, cls) => add(mark(cls), a, b));
          add(Decoration.widget({ widget: new CopyWidget(code.map((c) => doc.sliceString(c.from, c.to)).join("")), side: -1 }), doc.lineAt(from).from);
          if (!open) {
            // the fences, hidden, become the block's top and bottom edge
            const first = doc.lineAt(from);
            const last = doc.lineAt(to);
            add(line("cm-fence"), first.from);
            if (last.number > first.number && /^\s*(`{3,}|~{3,})\s*$/.test(last.text)) add(line("cm-fence"), last.from);
          }
          return false;
        }
        case "CodeBlock":
          lines(from, to, "cm-code");
          return false;
        case "Table":
          lines(from, to, "cm-table");
          return false;
        case "BlockMath": {
          // drawn by blocksField off the cursor; its source in mono on it
          if (!isActive(from, to)) return false;
          lines(from, to, "cm-code");
          const text = doc.sliceString(from, to);
          add(mark("cm-syntax"), from, from + 2);
          if (/\$\$\s*$/.test(text) && text.length > 4) add(mark("cm-syntax"), from + text.trimEnd().length - 2, from + text.trimEnd().length);
          return false;
        }
        case "InlineMath": {
          if (isActive(from, to)) {
            add(mark("cm-math-src"), from, to);
            for (const m of node.node.getChildren("MathMark")) add(mark("cm-syntax"), m.from, m.to);
          } else add(Decoration.replace({ widget: new MathWidget(mathSource(doc.sliceString(from, to), false), false) }), from, to);
          return false;
        }
        case "Paragraph": {
          const l = doc.lineAt(from);
          if (l.to >= to && NAV.test(l.text)) add(line("cm-nav"), l.from);
          return;
        }
      }
    },
  });

  function link(n) {
    const marks = n.getChildren("LinkMark");
    const url = n.getChild("URL");
    if (marks.length < 2 || !url) return;
    const textFrom = marks[0].to;
    const textTo = marks[1].from;
    const dest = cleanDest(doc.sliceString(url.from, url.to));
    const bad = broken.has(dest);
    const cls = bad ? "cm-link cm-link-broken" : "cm-link";
    const attrs = { "data-href": dest, title: bad ? resolve(path, dest) + " is not in the repository" : dest };
    if (isActive(n.from, n.to)) {
      add(mark(cls, attrs), textFrom, textTo);
      add(mark("cm-url"), url.from, url.to);
      if (touch) add(chip(dest), n.to);
      return false;
    }
    add(hide, n.from, textFrom);
    if (textTo > textFrom) add(mark(cls, attrs), textFrom, textTo);
    add(hide, textTo, n.to);
  }

  function image(n) {
    const marks = n.getChildren("LinkMark");
    const url = n.getChild("URL");
    if (marks.length < 2 || !url) return;
    const alt = doc.sliceString(marks[0].to, marks[1].from);
    const dest = cleanDest(doc.sliceString(url.from, url.to));
    const l = doc.lineAt(n.from);
    let inBlock = false;
    for (let p = n.parent; p; p = p.parent) if (p.name === "ListItem" || p.name === "Table" || p.name === "Blockquote") inBlock = true;
    const alone = !inBlock && doc.sliceString(l.from, n.from).trim() === "" && doc.sliceString(n.to, l.to).trim() === "";
    const repoPath = resolve(path, dest);
    const on = isActive(n.from, n.to);
    if (alone && repoPath) {
      const w = new ImageWidget(assetURL(repoPath), alt);
      if (on) add(Decoration.widget({ widget: w, side: 1 }), n.to);
      else add(Decoration.replace({ widget: w }), n.from, n.to);
      return;
    }
    if (!on) add(Decoration.replace({ widget: new TextWidget(alt || dest, "cm-imgalt") }), n.from, n.to);
  }

  function listMark(n) {
    const item = n.parent;
    const text = doc.sliceString(n.from, n.to);
    const on = isActive(n.from);
    const task = n.nextSibling?.name === "Task" ? n.nextSibling : null;
    const marker = task?.getChild("TaskMarker");
    if (marker) {
      const checked = /\[[xX]\]/.test(doc.sliceString(marker.from, marker.to));
      const started = !checked && /\bstarted:\d{4}-\d{2}-\d{2}\b/.test(doc.sliceString(marker.to, task.to));
      if (on) add(mark("cm-syntax"), n.from, marker.to);
      else add(Decoration.replace({ widget: new CheckWidget(checked, started, doc.sliceString(marker.to, task.to).replace(META, "").trim(), !!reading) }), n.from, marker.to);
      if (checked) add(mark("cm-done"), marker.to, task.to);
      return;
    }
    if (/^[-*+]$/.test(text)) {
      if (on) add(mark("cm-syntax"), n.from, n.to);
      else add(Decoration.replace({ widget: new TextWidget("•", "cm-bullet") }), n.from, n.to);
    } else add(mark("cm-syntax"), n.from, n.to);
    const after = n.to + 1;
    if (item && after < item.to) {
      const t = TIME.exec(doc.sliceString(after, Math.min(item.to, after + 6)));
      if (t) add(mark("cm-time"), after, after + t[0].length);
    }
  }

  return Decoration.set(out, true);
}

// linkDests are the destinations of the note's relative links and images, for the app to check.
export function linkDests(state) {
  const dests = new Set();
  const tree = ensureSyntaxTree(state, state.doc.length, 500) ?? syntaxTree(state);
  tree.iterate({
    enter(node) {
      if (node.name !== "URL") return;
      const parent = node.node.parent?.name;
      if (parent !== "Link" && parent !== "Image") return;
      const dest = cleanDest(state.doc.sliceString(node.from, node.to));
      if (resolve(state.field(noteField).path, dest)) dests.add(dest);
    },
  });
  return [...dests];
}

// anchorOf is GitHub's anchor for a heading: lowercase, punctuation dropped, spaces as hyphens.
export function anchorOf(text) {
  return text
    .trim()
    .toLowerCase()
    .replace(/[^\p{L}\p{N}\s_-]/gu, "")
    .replace(/\s/g, "-");
}

// headingAt is the start of the heading whose anchor is anchor, or -1.
export function headingAt(state, anchor) {
  const want = anchor.replace(/^#/, "").toLowerCase();
  let found = -1;
  const tree = ensureSyntaxTree(state, state.doc.length, 500) ?? syntaxTree(state);
  tree.iterate({
    enter(node) {
      if (found >= 0 || !/^(ATX|Setext)Heading/.test(node.name)) return;
      const text = state.doc.sliceString(node.from, node.to).split("\n")[0].replace(/^#+\s*/, "").replace(/\s#+\s*$/, "");
      if (anchorOf(text) === want) found = node.from;
      return false;
    },
  });
  return found;
}

const previewPlugin = ViewPlugin.fromClass(
  class {
    constructor(view) {
      this.decorations = buildDecorations(view.state);
    }
    update(u) {
      const effects = u.transactions.some((tr) => tr.effects.some((e) => e.is(setBroken) || e.is(setFocus) || e.is(setReading)));
      // not on a scroll: it is built from the state alone, for the whole note
      if (u.docChanged || u.selectionSet || effects || syntaxTree(u.startState) !== syntaxTree(u.state)) {
        this.decorations = buildDecorations(u.state);
      }
    }
  },
  { decorations: (p) => p.decorations },
);

// The frontmatter folds to one line; it is a block, so its decoration comes from a state field.
function frontmatterDecorations(state) {
  const r = frontmatterRange(state.doc);
  if (!r) return Decoration.none;
  if (touches(state, activeLines(state), r.from, r.to)) {
    const out = [];
    for (let n = 1; n <= r.lines; n++) out.push(line("cm-fm").range(state.doc.line(n).from));
    return Decoration.set(out);
  }
  const parts = frontmatterParts(state.doc.sliceString(r.from, r.to));
  return Decoration.set([Decoration.replace({ widget: new FrontmatterWidget(parts), block: true }).range(r.from, r.to)]);
}

export const frontmatterField = StateField.define({
  create: frontmatterDecorations,
  update(deco, tr) {
    if (tr.docChanged || tr.selection || tr.effects.some((e) => e.is(setFocus) || e.is(setReading))) return frontmatterDecorations(tr.state);
    return deco;
  },
  provide: (f) => EditorView.decorations.from(f),
});

// A table, a block of math and a diagram (a mermaid fence) are drawn as one while the cursor is
// outside them, and are their source in mono when the cursor is on them (the plugin's cm-table
// and cm-code lines); they are blocks, so their decorations come from a state field.
export function blockDecorations(state) {
  const { broken, reading } = state.field(noteField);
  const finds = state.field(findField, false)?.hits ?? [];
  const active = activeLines(state);
  const doc = state.doc;
  const fm = frontmatterRange(doc);
  const tree = ensureSyntaxTree(state, doc.length, 500) ?? syntaxTree(state);
  const out = [];
  const replace = (w, from, to) => out.push(Decoration.replace({ widget: w, block: true }).range(doc.lineAt(from).from, doc.lineAt(to).to));
  tree.iterate({
    enter(node) {
      const { name, from, to } = node;
      if (name !== "Table" && name !== "BlockMath" && name !== "FencedCode") return;
      if ((fm && from < fm.to) || touches(state, active, from, to)) return false;
      const n = node.node;
      if (name === "Table") {
        const start = doc.lineAt(from).from;
        const cells = (r) => r.getChildren("TableCell").map((c) => cellParts(doc, c, broken, start));
        const hits = finds.filter(([a, b]) => b > start && a < to).map(([a, b]) => [a - start, b - start, isNow(state, a, b)]);
        const head = n.getChild("TableHeader");
        const delim = n.getChild("TableDelimiter");
        replace(new TableWidget(head ? cells(head) : [], delim ? alignsOf(doc.sliceString(delim.from, delim.to)) : [], n.getChildren("TableRow").map(cells), reading || state.readOnly, hits), from, to);
      } else if (name === "BlockMath") {
        replace(new MathWidget(mathSource(doc.sliceString(from, to), true), true), from, to);
      } else {
        const info = n.getChild("CodeInfo");
        if (!info || !isDiagram(doc.sliceString(info.from, info.to))) return false;
        const code = n.getChild("CodeText");
        replace(new DiagramWidget(code ? doc.sliceString(code.from, code.to) : ""), from, to);
      }
      return false;
    },
  });
  return Decoration.set(out);
}

export const blocksField = StateField.define({
  create: blockDecorations,
  update(deco, tr) {
    if (tr.docChanged || tr.selection || tr.effects.some((e) => e.is(setFocus) || e.is(setReading) || e.is(setBroken) || e.is(setFind)) || syntaxTree(tr.startState) !== syntaxTree(tr.state)) {
      return blockDecorations(tr.state);
    }
    return deco;
  },
  provide: (f) => EditorView.decorations.from(f),
});

// "Linked from" comes after the note, as in the terminal browser.
export const backlinksField = StateField.define({
  create: () => Decoration.none,
  update(deco, tr) {
    for (const e of tr.effects) {
      if (e.is(setBacklinks)) {
        if (!e.value.length) return Decoration.none;
        const w = Decoration.widget({ widget: new BacklinksWidget(e.value), block: true, side: 1 });
        return Decoration.set([w.range(tr.state.doc.length)]);
      }
    }
    return tr.docChanged ? deco.map(tr.changes) : deco;
  },
  provide: (f) => EditorView.decorations.from(f),
});

// A click on a rendered link follows it; on the line being edited it places the cursor, and
// Command-click follows. A click on a tag in the folded frontmatter searches for it; elsewhere
// on that line it opens the frontmatter.
const clicks = EditorView.domEventHandlers({
  mousedown(e, view) {
    const tag = e.target.closest?.(".cm-fm-tag");
    if (tag) {
      e.preventDefault();
      post({ type: "tag", query: tagSearch(tag.dataset.tag) });
      return true;
    }
    const fmw = e.target.closest?.(".cm-fm-summary");
    if (fmw) {
      e.preventDefault();
      if (view.state.field(noteField).reading || view.state.readOnly) return true; // it opens to be edited
      view.focus();
      view.dispatch({ selection: { anchor: 4 }, effects: setFocus.of(true) });
      return true;
    }
    const el = e.target.closest?.("[data-href]");
    if (!el) return false;
    const pos = view.posAtDOM(el);
    const editing = activeLines(view.state).has(view.state.doc.lineAt(pos).number);
    if (editing && !e.metaKey) return false;
    e.preventDefault();
    post({ type: "open", href: el.dataset.href });
    return true;
  },
});

// Focus mode dims every line but the paragraph the cursor is in; with the cursor in the folded
// frontmatter, nothing is being written yet and nothing dims.
const dim = Decoration.line({ class: "cm-dim" });

function dimmed(view) {
  const { state } = view;
  if (!state.field(noteField).focusMode) return Decoration.none;
  const head = state.selection.main.head;
  const fm = frontmatterRange(state.doc);
  if (fm && head <= fm.to) return Decoration.none;
  const [a, b] = paragraphAt(state.doc, head);
  const out = [];
  for (const { from, to } of view.visibleRanges) {
    for (let pos = from; pos <= to; ) {
      const l = state.doc.lineAt(pos);
      if (l.number < a || l.number > b) out.push(dim.range(l.from));
      pos = l.to + 1;
    }
  }
  return Decoration.set(out, true);
}

const focusPlugin = ViewPlugin.fromClass(
  class {
    constructor(view) {
      this.decorations = dimmed(view);
    }
    update(u) {
      const turned = u.transactions.some((tr) => tr.effects.some((e) => e.is(setFocusMode)));
      if (turned || u.docChanged || u.selectionSet || u.viewportChanged) this.decorations = dimmed(u.view);
    }
  },
  { decorations: (p) => p.decorations },
);

export const livePreview = [
  previewPlugin,
  focusPlugin,
  EditorView.editorAttributes.compute([noteField], (s) => (s.field(noteField).focusMode ? { class: "cm-focusmode" } : {})),
  frontmatterField,
  blocksField,
  backlinksField,
  clicks,
  EditorView.focusChangeEffect.of((_state, focusing) => setFocus.of(focusing)),
];
