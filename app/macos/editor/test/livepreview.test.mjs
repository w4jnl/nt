// The live preview without a screen: what buildDecorations hides, replaces and styles for a
// state, and the helpers the app relies on. Run with npm test.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { EditorState } from "@codemirror/state";
import { noteMarkdown } from "../src/syntax.js";
import {
  alertKind,
  anchorOf,
  assetURL,
  buildDecorations,
  frontmatterField,
  frontmatterSummary,
  frontmatterParts,
  tagSearch,
  headingAt,
  linkDests,
  noteField,
  resolve,
  setBroken,
  setFocus,
  setReading,
  setFind,
  findField,
  marked,
  alignsOf,
  blockDecorations,
  findHits,
  nextHit,
} from "../src/livepreview.js";
import { mathSource, renderMath } from "../src/math.js";
import { isDiagram } from "../src/diagram.js";
import { codeLanguages } from "../src/code.js";
import { LanguageDescription } from "@codemirror/language";

function state(doc, { path = "homelab/2026-10-21-nas-setup.md", cursor = 0, focused = false, broken = [], touch = false, reading = false } = {}) {
  let s = EditorState.create({
    doc,
    selection: { anchor: cursor },
    extensions: [noteField.init(() => ({ path, broken: new Set(), focused: false, touch })), noteMarkdown(), frontmatterField],
  });
  s = s.update({ effects: [setFocus.of(focused), setBroken.of(broken), setReading.of(reading)] }).state;
  return s;
}

function decos(set) {
  const out = [];
  set.between(0, 1e9, (from, to, value) => {
    out.push({
      from,
      to,
      cls: value.spec.class ?? "",
      widget: value.spec.widget?.constructor.name ?? "",
      attrs: value.spec.attributes ?? {},
      w: value.spec.widget,
      block: !!value.spec.block,
    });
  });
  return out;
}

const hidden = (ds, from, to) => ds.some((d) => d.from === from && d.to === to && !d.cls && !d.widget);

test("a heading's marks are hidden off the cursor line and hang on it", () => {
  const doc = "# NAS setup\n\nFour disks.";
  assert.ok(hidden(decos(buildDecorations(state(doc))), 0, 2), "the # is shown without focus");
  const on = decos(buildDecorations(state(doc, { cursor: 5, focused: true })));
  assert.ok(on.some((d) => d.cls === "cm-hang" && d.from === 0 && d.to === 2), "the # does not hang on the cursor line");
  assert.ok(on.some((d) => d.cls === "cm-h1"), "the line is not a heading");
});

test("a link shows its text, and its target only on the cursor line", () => {
  const doc = "Nightly [backups](2026-10-22-backups.md) go out.";
  const off = decos(buildDecorations(state(doc)));
  assert.ok(hidden(off, 8, 9), "[ is shown");
  const link = off.find((d) => d.cls === "cm-link");
  assert.deepEqual([link.from, link.to, link.attrs["data-href"]], [9, 16, "2026-10-22-backups.md"]);
  assert.ok(hidden(off, 16, 40), "](target) is shown");
  const on = decos(buildDecorations(state(doc, { cursor: 2, focused: true })));
  assert.ok(on.some((d) => d.cls === "cm-url"), "the target is hidden on the cursor line");
  assert.ok(!hidden(on, 8, 9), "[ is hidden on the cursor line");
});

test("a note being read shows no line's markdown, wherever the selection is", () => {
  const doc = "# NAS setup\n\nNightly [backups](2026-10-22-backups.md) go out.";
  const ds = decos(buildDecorations(state(doc, { cursor: 5, focused: true, reading: true })));
  assert.ok(hidden(ds, 0, 2), "the # is shown");
  assert.ok(ds.some((d) => d.cls === "cm-h1"), "the line is not a heading");
  const at = doc.indexOf("[");
  const far = decos(buildDecorations(state(doc, { cursor: at + 3, focused: true, reading: true, touch: true })));
  assert.ok(hidden(far, at, at + 1), "[ is shown");
  assert.ok(!far.some((d) => d.widget === "OpenChip"), "an open chip is shown: a tap follows the link");
});

test("a link to nothing is struck through", () => {
  const doc = "From the [old wiki](../wiki/router.md).";
  const ds = decos(buildDecorations(state(doc, { broken: ["../wiki/router.md"] })));
  const link = ds.find((d) => d.cls.includes("cm-link"));
  assert.equal(link.cls, "cm-link cm-link-broken");
  assert.match(link.attrs.title, /wiki\/router\.md is not in the repository/);
});

test("tasks become checkboxes, done ones muted, dates in mono", () => {
  const doc = "- [ ] Replace the fan\n- [x] Update the firmware done:2026-10-22";
  const ds = decos(buildDecorations(state(doc)));
  const checks = ds.filter((d) => d.widget === "CheckWidget");
  assert.deepEqual(
    checks.map((d) => d.w.checked),
    [false, true],
  );
  assert.ok(ds.some((d) => d.cls === "cm-done"), "the done task is not muted");
  assert.ok(ds.some((d) => d.cls === "cm-meta" && doc.slice(d.from, d.to) === "done:2026-10-22"));
});

test("a journal line's time is set apart", () => {
  const doc = "## Log\n\n- 08:58 Stand-up\n- 10:14 Fan is loud";
  const ds = decos(buildDecorations(state(doc, { path: "daily/2026/2026-10-27.md" })));
  assert.deepEqual(
    ds.filter((d) => d.cls === "cm-time").map((d) => doc.slice(d.from, d.to)),
    ["08:58", "10:14"],
  );
  assert.equal(ds.filter((d) => d.widget === "TextWidget" && d.w.cls === "cm-bullet").length, 2);
});

test("an image alone on its line is drawn from the repository; a remote one shows its alt", () => {
  const doc = "![The NAS](assets/2026-10-21-nas.png)\n\n![tracker](https://example.com/p.png)\n\nText ![inline](assets/x.png) here.";
  const ds = decos(buildDecorations(state(doc)));
  const imgs = ds.filter((d) => d.widget === "ImageWidget");
  assert.equal(imgs.length, 1);
  assert.equal(imgs[0].w.src, "nt-asset://repo/homelab/assets/2026-10-21-nas.png");
  assert.equal(imgs[0].w.alt, "The NAS");
  const alts = ds.filter((d) => d.widget === "TextWidget" && d.w.cls === "cm-imgalt").map((d) => d.w.text);
  assert.deepEqual(alts, ["tracker", "inline"]);
});

test("the frontmatter folds to one line, and its YAML is not read as markdown", () => {
  const doc = "---\ntitle: NAS setup\ndate: 2026-10-21\ntags: [homelab, storage]\n---\n\n# NAS setup\n";
  const s = state(doc);
  const fm = decos(s.field(frontmatterField));
  assert.equal(fm.length, 1);
  assert.ok(fm[0].block && fm[0].from === 0);
  assert.equal(fm[0].w.summary, "Wednesday 21 October 2026 · homelab, storage");
  const ds = decos(buildDecorations(s));
  assert.ok(!ds.some((d) => d.from < fm[0].to), "decorations inside the frontmatter");
  const open = decos(state(doc, { cursor: 6, focused: true }).field(frontmatterField));
  assert.ok(open.every((d) => d.cls === "cm-fm"), "the frontmatter stays folded with the cursor in it");
});

test("frontmatter summaries", () => {
  assert.equal(frontmatterSummary("---\ntitle: Monday\ndate: 2026-10-26\ntype: daily\n---"), "");
  assert.equal(frontmatterSummary("---\ntags:\n  - work\n  - 'q4'\n---"), "work, q4");
  assert.equal(frontmatterSummary("---\nagent: claude-code\n---"), "properties");
  assert.deepEqual(frontmatterParts("---\ndate: 2026-10-21\ntags: [homelab, Work/Q3]\n---"), { daily: false, date: "Wednesday 21 October 2026", tags: ["homelab", "Work/Q3"] });
});

test("a tag in the frontmatter searches as nt compares tags", () => {
  assert.equal(tagSearch("homelab"), "#homelab");
  assert.equal(tagSearch("Work/Q3/"), "#work/q3");
  assert.equal(tagSearch("#nas"), "#nas");
});

test("links resolve against the note's folder", () => {
  assert.equal(resolve("daily/2026/2026-10-27.md", "../../homelab/a%20b.md#setup"), "homelab/a b.md");
  assert.equal(resolve("homelab/n.md", "<my notes.md>"), "homelab/my notes.md");
  assert.equal(resolve("n.md", "../outside.md"), "");
  assert.equal(resolve("/Users/me/docs/x.md", "img/a.png"), "/Users/me/docs/img/a.png", "a file outside the repository keeps its full path");
  assert.equal(resolve("n.md", "https://example.com"), "");
  assert.equal(resolve("n.md", "#setup"), "");
  assert.equal(assetURL("homelab/assets/a b.png"), "nt-asset://repo/homelab/assets/a%20b.png");
  const s = state("[a](b.md) [c](https://x.y) ![d](assets/e.png) [f](#g)");
  assert.deepEqual(linkDests(s).sort(), ["assets/e.png", "b.md"]);
});

test("anchors follow GitHub", () => {
  assert.equal(anchorOf("Mounting the pool"), "mounting-the-pool");
  assert.equal(anchorOf("Q4: goals & risks"), "q4-goals--risks");
  const s = state("# NAS\n\n## Mounting the pool\n\ntext");
  assert.equal(headingAt(s, "#mounting-the-pool"), 7);
  assert.equal(headingAt(s, "nothing"), -1);
});

test("editor.css carries the design system's colours", () => {
  const tokens = JSON.parse(readFileSync(new URL("../../../../docs/design-system/tokens.json", import.meta.url)));
  const css = readFileSync(new URL("../src/editor.css", import.meta.url), "utf8");
  const [light, dark] = css.split("@media (prefers-color-scheme: dark)");
  const value = (block, name) => new RegExp(`--${name}:\\s*(#[0-9A-Fa-f]{6});`).exec(block)?.[1];
  const names = ["ground", "surface", "surface-sunk", "line", "line-strong", "ink", "ink-muted", "ink-faint", "accent", "on-accent", "accent-soft", "ok", "ok-soft", "warn", "warn-soft", "alert", "alert-soft"];
  for (const name of names) {
    const t = tokens.color.tokens.find((t) => t.name === name);
    assert.equal(value(light, name), t.value.light, `${name} light`);
    assert.equal(value(dark, name), t.value.dark, `${name} dark`);
  }
});

test("a link on the line being edited gets an open chip on a touch screen, and only there", () => {
  const doc = "See [the network](../work/net.md) and https://example.com today.\n\nNext line [x](a.md)";
  const chips = (opts) => decos(buildDecorations(state(doc, opts))).filter((d) => d.widget === "OpenChip").map((d) => d.from);
  assert.deepEqual(chips({ cursor: 2, focused: true, touch: true }), [33, 57]);
  assert.deepEqual(chips({ cursor: 2, focused: true, touch: false }), []);
  assert.deepEqual(chips({ cursor: 2, focused: false, touch: true }), []);
});

test("a table's mouse is the browser's while reading, so its text selects; touches stay the editor's", () => {
  const doc = "| Disk | Size |\n|---|---|\n| sda | 8 TB |\n\nAfter.";
  const table = (opts) => decos(blockDecorations(state(doc, opts)))[0].w;
  const read = table({ reading: true });
  const write = table();
  for (const type of ["mousedown", "mousemove", "mouseup", "click", "selectionchange", "copy", "pointerdown"]) {
    assert.equal(read.ignoreEvent({ type }), true, type);
    assert.equal(write.ignoreEvent({ type }), false, type + " while writing");
  }
  for (const type of ["touchstart", "touchend", "keydown"]) assert.equal(read.ignoreEvent({ type }), false, type);
  assert.equal(read.eq(write), false, "the table is drawn again when the mode changes");
  assert.equal(read.eq(table({ reading: true })), true);
});

test("a table is drawn as one off the cursor, and is its source on it", () => {
  const doc = "Disks:\n\n| Disk | Size | Role |\n|---|---:|:-:|\n| `sda` | 8 TB | [data](../x.md) |\n| sdb | 8 TB | **parity** |\n\nAfter.";
  const ds = decos(blockDecorations(state(doc)));
  assert.equal(ds.length, 1, "one block replaces the table");
  assert.ok(ds[0].block && ds[0].widget === "TableWidget");
  assert.equal(doc.slice(ds[0].from, ds[0].to), "| Disk | Size | Role |\n|---|---:|:-:|\n| `sda` | 8 TB | [data](../x.md) |\n| sdb | 8 TB | **parity** |");
  const w = ds[0].w;
  const at = (t) => doc.indexOf(t) - ds[0].from;
  assert.deepEqual(w.head.map((c) => c.map((p) => p.text.trim()).join("")), ["Disk", "Size", "Role"]);
  assert.deepEqual(w.aligns, [null, "right", "center"]);
  assert.deepEqual(w.rows[0][0].filter((p) => p.t !== "text"), [{ t: "code", text: "sda", at: at("sda") }]);
  assert.deepEqual(w.rows[0][2].filter((p) => p.t !== "text"), [{ t: "link", text: "data", at: at("data"), href: "../x.md", broken: false }]);
  assert.deepEqual(w.rows[1][2].filter((p) => p.t !== "text"), [{ t: "strong", text: "parity", at: at("parity") }]);
  const on = decos(blockDecorations(state(doc, { cursor: doc.indexOf("sdb"), focused: true })));
  assert.equal(on.length, 0, "the source shows while the cursor is in the table");
  assert.ok(decos(buildDecorations(state(doc, { cursor: doc.indexOf("sdb"), focused: true }))).some((d) => d.cls.includes("cm-table")), "the source is mono");
});

test("table alignments follow the delimiter row", () => {
  assert.deepEqual(alignsOf("| :--- | ---: | :---: | --- |"), ["left", "right", "center", null]);
  assert.deepEqual(alignsOf("|---|---|"), [null, null]);
});

test("a fence names its language by name or alias; others stay plain", () => {
  const name = (info) => LanguageDescription.matchLanguageName(codeLanguages, info, true)?.name ?? null;
  assert.equal(name("go"), "Go");
  assert.equal(name("py"), "Python");
  assert.equal(name("sh"), "Shell");
  assert.equal(name("bash"), "Shell");
  assert.equal(name("ts"), "TypeScript");
  assert.equal(name("c"), "C");
  assert.equal(name("cpp"), "C++");
  assert.equal(name("Swift"), "Swift");
  assert.equal(name("ruby"), null);
});

test("code in a known language is coloured as the terminal colours it", () => {
  const doc = "Setup:\n\n```go\nfunc main() {\n\tx := 42 // hi\n\tfmt.Println(\"s\")\n}\n```\n\n```\nplain := 1\n```";
  const ds = decos(buildDecorations(state(doc)));
  const at = (cls, text) => ds.some((d) => d.cls === cls && doc.slice(d.from, d.to) === text);
  assert.ok(at("cm-kw", "func"), "keyword in accent");
  assert.ok(at("cm-num", "42"), "number in warn");
  assert.ok(at("cm-str", '"s"'), "string in ok");
  assert.ok(at("cm-cmt", "// hi"), "comment muted");
  assert.ok(at("cm-fn", "main"), "function bold");
  assert.ok(!ds.some((d) => doc.slice(d.from, d.to) === "plain" && d.cls.startsWith("cm-")), "a fence without a language is plain");
  const css = readFileSync(new URL("../src/editor.css", import.meta.url), "utf8");
  for (const cls of ["cm-kw", "cm-type", "cm-str", "cm-num", "cm-cmt", "cm-fn", "cm-op", "cm-bad"]) assert.ok(css.includes(`.${cls} `), `${cls} styled`);
});

test("math is drawn off the cursor and is its source on it; money is not math", () => {
  const doc = "Energy $E = mc^2$ here.\n\n$$\n\\int_0^1 x\\,dx\n$$\n\nIt costs $5 and $10 later; $5-$10 or so.";
  const inline = decos(buildDecorations(state(doc))).filter((d) => d.widget === "MathWidget");
  assert.deepEqual(inline.map((d) => [doc.slice(d.from, d.to), d.w.src, d.w.display]), [["$E = mc^2$", "E = mc^2", false]]);
  const blocks = decos(blockDecorations(state(doc)));
  assert.equal(blocks.length, 1);
  assert.ok(blocks[0].block && blocks[0].widget === "MathWidget" && blocks[0].w.display);
  assert.equal(blocks[0].w.src, "\\int_0^1 x\\,dx");
  assert.equal(doc.slice(blocks[0].from, blocks[0].to), "$$\n\\int_0^1 x\\,dx\n$$");
  const on = state(doc, { cursor: doc.indexOf("mc"), focused: true });
  const ds = decos(buildDecorations(on));
  assert.ok(!ds.some((d) => d.widget === "MathWidget"), "the source shows on the cursor line");
  assert.ok(ds.some((d) => d.cls === "cm-math-src" && doc.slice(d.from, d.to) === "$E = mc^2$"));
  const onBlock = state(doc, { cursor: doc.indexOf("int"), focused: true });
  assert.equal(decos(blockDecorations(onBlock)).length, 0);
  assert.ok(decos(buildDecorations(onBlock)).some((d) => d.cls.includes("cm-code")), "a block's source is mono");
  assert.equal(mathSource("$$ a+b $$", true), "a+b");
  assert.ok(renderMath("x^2", false).includes("katex"));
  const one = decos(blockDecorations(state("$$ a = b $$\n\ntext")));
  assert.equal(one.length, 1, "a one-line block");
  assert.equal(one[0].w.src, "a = b");
});

test("a mermaid fence is a diagram off the cursor, its source on it", () => {
  const doc = "Plan:\n\n```mermaid\ngraph LR\n  A --> B\n```\n\n```go\nx := 1\n```";
  const ds = decos(blockDecorations(state(doc)));
  assert.equal(ds.length, 1, "only the mermaid fence is a block widget");
  assert.ok(ds[0].block && ds[0].widget === "DiagramWidget");
  assert.equal(ds[0].w.text, "graph LR\n  A --> B");
  assert.equal(doc.slice(ds[0].from, ds[0].to), "```mermaid\ngraph LR\n  A --> B\n```");
  assert.equal(decos(blockDecorations(state(doc, { cursor: doc.indexOf("A -->"), focused: true }))).length, 0);
  assert.ok(isDiagram("mermaid") && isDiagram(" Mermaid ") && !isDiagram("go") && !isDiagram("mermaidx"));
});

test("a fenced code block has copy at its top right, with its code", () => {
  const doc = "Before\n\n```go\nfunc main() {}\n// two\n```\n\nText\n\n    indented\n";
  const copies = decos(buildDecorations(state(doc))).filter((d) => d.widget === "CopyWidget");
  assert.equal(copies.length, 1, "one per fenced block, none for an indented one");
  assert.equal(copies[0].from, doc.indexOf("```go"), "on the block's first line");
  assert.equal(copies[0].w.text, "func main() {}\n// two");
  const open = decos(buildDecorations(state(doc, { cursor: doc.indexOf("main"), focused: true }))).filter((d) => d.widget === "CopyWidget");
  assert.equal(open.length, 1, "there with the cursor in the block too");
});

test("a search's words are marked where they occur, case ignored unless they have a capital", () => {
  assert.deepEqual(findHits("NAS setup\nthe nas box", "nas"), [[0, 3], [14, 17]]);
  assert.deepEqual(findHits("NAS setup\nthe nas box", "NAS"), [[0, 3]]);
  assert.deepEqual(findHits("NAS setup\nthe nas box", "#work nas"), [[0, 3], [14, 17]], "the #tag word keeps to notes, not lines");
  assert.deepEqual(findHits("c++ code", "c++"), [[0, 3]], "no regular expression: taken as written");
  assert.deepEqual(findHits("nothing", ""), []);
});

test("the next hit is the first after the cursor, the one before the last before it, round the ends", () => {
  const hits = [[2, 5], [10, 13], [20, 23]];
  assert.equal(nextHit(hits, 0, 1), 0);
  assert.equal(nextHit(hits, 2, 1), 1, "on a hit, forward goes past it");
  assert.equal(nextHit(hits, 20, 1), 0, "round the end");
  assert.equal(nextHit(hits, 10, -1), 0);
  assert.equal(nextHit(hits, 2, -1), 2, "round the start");
  assert.equal(nextHit([], 0, 1), -1);
});

test("an alert is a quote in its kind's tint with the tag as its title", () => {
  assert.equal(alertKind("> [!WARNING]"), "warning");
  assert.equal(alertKind("  > [!note]  "), "note");
  assert.equal(alertKind("> [!WARNING] text"), "");
  assert.equal(alertKind("> plain"), "");
  const doc = "> [!WARNING]\n> Careful.\n\n> plain\n";
  const ds = decos(buildDecorations(state(doc, { cursor: doc.length - 1, focused: true })));
  assert.ok(ds.some((d) => d.from === 0 && d.cls === "cm-alert cm-alert-first"), "the first line is an alert line");
  assert.ok(ds.some((d) => d.from === 13 && d.cls === "cm-alert cm-alert-last"), "the last line too");
  assert.deepEqual(ds.filter((d) => d.cls === "cm-alert-warning").map((d) => d.from), [0, 13]);
  const title = ds.find((d) => d.widget === "TextWidget" && d.w.text === "Warning");
  assert.ok(title && title.from === 2 && title.to === 12, "the tag is drawn as the title");
  assert.ok(ds.some((d) => d.from === 25 && d.cls === "cm-quote cm-quote-first cm-quote-last"), "a plain quote stays one");
  const on = decos(buildDecorations(state(doc, { cursor: 3, focused: true })));
  assert.ok(on.some((d) => d.from === 2 && d.to === 12 && d.cls === "cm-syntax"), "the tag shows as syntax on the cursor line");
  assert.ok(!on.some((d) => d.widget === "TextWidget" && d.w?.text === "Warning"));
});

test("money before a formula stays money, and the formula is drawn", () => {
  const drawn = (doc) => decos(buildDecorations(state(doc))).filter((d) => d.widget === "MathWidget").map((d) => d.w.src);
  assert.deepEqual(drawn("Costs $5 and $10, and $x^2$ is math."), ["x^2"]);
  assert.deepEqual(drawn("A $5 note and $y$."), ["y"]);
  assert.deepEqual(drawn("Price $p = 5\\$ + 1$ here."), ["p = 5\\$ + 1"], "an escaped dollar is part of it");
});

test("the find bar's words are taken as written; a search's are a pattern", () => {
  assert.deepEqual(findHits("It costs $5.", "$5", true), [[9, 11]]);
  assert.deepEqual(findHits("a b [ ] c", "[ ]", true), [[4, 7]]);
  assert.deepEqual(findHits("a.b axb", "a.b", true), [[0, 3]]);
  assert.deepEqual(findHits("a.b axb", "a.b"), [[0, 3], [4, 7]]);
  assert.deepEqual(findHits("in #work now", "#work", true), [[3, 8]], "a tag typed in the bar is found too");
});

test("the find bar's words outlive a change to the text and are counted again; a search's go", () => {
  let s = EditorState.create({ doc: "one disk\n", extensions: [findField] });
  s = s.update({ effects: setFind.of({ words: "disk", literal: true }) }).state;
  assert.deepEqual(s.field(findField).hits, [[4, 8]]);
  s = s.update({ changes: { from: 0, insert: "disk and " } }).state;
  assert.deepEqual(s.field(findField).hits, [[0, 4], [13, 17]]);
  s = s.update({ effects: setFind.of({ words: "disk" }) }).state;
  s = s.update({ changes: { from: 0, insert: "x" } }).state;
  assert.deepEqual(s.field(findField).hits, []);
});

test("a find's words are marked in a table's cells, the hit it is on apart", () => {
  const doc = "Disk\n\n| Disk | Note |\n|---|---|\n| one | a **disk** and a disk |\n";
  let s = EditorState.create({
    doc,
    extensions: [noteField.init(() => ({ path: "a.md", broken: new Set(), focused: false })), noteMarkdown(), findField],
  });
  s = s.update({ effects: setFind.of({ words: "disk", literal: true }) }).state;
  const hits = s.field(findField).hits;
  assert.equal(hits.length, 4);
  s = s.update({ selection: { anchor: hits[2][0], head: hits[2][1] } }).state;
  const w = decos(blockDecorations(s))[0].w;
  const pieces = [...w.head, ...w.rows.flat()].flat().flatMap((p) => marked(p, w.hits));
  assert.deepEqual(pieces.filter(([, cls]) => cls), [
    ["Disk", "cm-hit"],
    ["disk", "cm-hit cm-hit-now"],
    ["disk", "cm-hit"],
  ]);
  assert.equal(pieces.map(([t]) => t).join("").replace(/\s+/g, " ").trim(), "DiskNoteonea disk and a disk");
});

test("a task's box is named after its text, and is reached with Tab while reading", () => {
  const box = (reading) => decos(buildDecorations(state("- [ ] Buy milk due:2026-12-30\n", { reading }))).find((d) => d.widget === "CheckWidget").w;
  assert.equal(box(false).label, "Buy milk");
  assert.equal(box(false).reading, false);
  assert.equal(box(true).reading, true);
});

test("the page lets nothing out: no form, no base, no remote source", () => {
  const html = readFileSync(new URL("../src/index.html", import.meta.url), "utf8");
  for (const rule of ["default-src 'none'", "form-action 'none'", "base-uri 'none'"]) assert.ok(html.includes(rule), rule);
});
