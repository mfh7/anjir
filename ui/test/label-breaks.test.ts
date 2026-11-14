// R3.1 Task 12 fix 8: one label-break rule for every project label drawn as text.
//
// At 1920 px light the strip cell title "man.offboarding.request" was one token wider than its 134 px cell
// head, so `overflow-wrap: anywhere` split it inside "request". A label may break only after a ".", "-", "_"
// or "/", and inside a word piece only when that one piece is wider than its box. The splitter lives once,
// in `../src/label-breaks.ts`, and the five places that draw a project label as text render its pieces
// through `<LabelText>` (`../src/components/label.tsx`), which puts a `<wbr />` between two pieces and adds
// no character to the label.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { labelPieces } from "../src/label-breaks.ts";

const LABEL_SOURCE = readFileSync(new URL("../src/components/label.tsx", import.meta.url), "utf8");
const FLOOR_SOURCE = readFileSync(new URL("../src/components/floor.tsx", import.meta.url), "utf8");
const INBOX_SOURCE = readFileSync(new URL("../src/components/inbox.tsx", import.meta.url), "utf8");
const RUNS_SOURCE = readFileSync(new URL("../src/components/runs.tsx", import.meta.url), "utf8");
const CSS = readFileSync(new URL("../src/app.css", import.meta.url), "utf8")
  .replace(/\/\*[\s\S]*?\*\//g, "");

// comments out, so a comment that names a forbidden API does not read as a use of it
function stripComments(source: string): string {
  return source.replace(/\/\*[\s\S]*?\*\//g, "").replace(/\/\/[^\n]*/g, "");
}

function rule(selector: string): string {
  const m = new RegExp(`${selector}\\s*\\{([^}]*)\\}`).exec(CSS);
  assert.ok(m !== null, `${selector} has its own rule`);
  return m[1];
}

test("a label splits after each dot, hyphen, underscore and slash, and nowhere else (fix 8)", () => {
  assert.deepEqual(labelPieces("man.offboarding.request"), ["man.", "offboarding.", "request"]);
  assert.deepEqual(labelPieces("agent-orchestrator"), ["agent-", "orchestrator"]);
  assert.deepEqual(labelPieces("a/b_c"), ["a/", "b_", "c"]);
  // no break character: the label stays one piece, so only its box can split it
  assert.deepEqual(labelPieces("request"), ["request"]);
  assert.deepEqual(labelPieces(""), []);
  // a space is already a CSS break opportunity; a break character is never a piece of its own unless it
  // is followed by another break character, and a trailing one never yields an empty piece
  assert.deepEqual(labelPieces("brain-poc, ship"), ["brain-", "poc, ship"]);
  assert.deepEqual(labelPieces("trailing."), ["trailing."]);
  assert.deepEqual(labelPieces("a..b"), ["a.", ".", "b"]);
  // every label's pieces join back to the exact label, so copying it yields no inserted character
  for (const label of ["man.offboarding.request", "agent-orchestrator", "a/b_c", "request", "a..b",
    "brain-poc, ship and 3 others"]) {
    assert.equal(labelPieces(label).join(""), label);
    for (const piece of labelPieces(label)) {
      assert.equal(/[.\-_/]/.test(piece.slice(0, -1)), false,
        `${piece} holds a break character that is not its last character`);
    }
  }
});

test("the one renderer draws text nodes with a <wbr> between pieces, and never parses HTML (fix 8)", () => {
  assert.match(LABEL_SOURCE, /labelPieces\(props\.text\)/);
  assert.match(LABEL_SOURCE, /<wbr \/>/);
  assert.equal(/dangerouslySetInnerHTML|innerHTML|DOMParser/.test(stripComments(LABEL_SOURCE)), false);
});

test("all five places that draw a project label use the shared helper (fix 8)", () => {
  // 1. the strip cell title
  assert.match(FLOOR_SOURCE, /<span className="name"><LabelText text=\{props\.name\} \/><\/span>/);
  // 2. the aggregate names line
  assert.match(FLOOR_SOURCE, /<span className="names"><LabelText text=\{props\.names\} \/><\/span>/);
  // 3. the Floor room title
  assert.match(FLOOR_SOURCE, /<span className="rname"><LabelText text=\{r\.label\} \/><\/span>/);
  // 4. Needs you: the asked line and the "Show <project> on the floor" button
  assert.match(INBOX_SOURCE, /<LabelText text=\{first\.project\} \/>/);
  assert.match(INBOX_SOURCE, /\{"Show "\}<LabelText text=\{first\.project\} \/>\{" on the floor"\}/);
  // 5. the runs project line
  assert.match(RUNS_SOURCE, /<span className="sub"><LabelText text=\{r\.project\} \/><\/span>/);
  // no place parses the label as HTML: every piece is a React text node
  for (const source of [FLOOR_SOURCE, INBOX_SOURCE, RUNS_SOURCE]) {
    assert.equal(/dangerouslySetInnerHTML|innerHTML|DOMParser/.test(stripComments(source)), false);
  }
});

test("the label-bearing rules break at the <wbr> and inside a word only when it cannot fit (fix 8)", () => {
  // the strip cell title and the Floor room title share one rule, and `anywhere` is what split "request"
  for (const selector of ["\\.cell \\.name,\\s*\\.rname", "\\.cell \\.names", "\\.needs \\.asked", "\\.needs \\.go"]) {
    const body = rule(selector);
    assert.match(body, /overflow-wrap: break-word/, selector);
    assert.equal(/overflow-wrap: anywhere/.test(body), false, `${selector} does not break every character`);
  }
});
