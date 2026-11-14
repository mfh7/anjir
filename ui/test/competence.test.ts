// R3.1 Task 11 (spec R4, R12, R13, R14; AC13, AC14): the Competence panel, which shows the ledger's
// status and no score. R3.1 Task 12 fix 4 (D8) reshapes it as the approved mockup's table.
//
// Plan finding 6: the browser rows of Task 11 belong to the pm and the behavior verifier, so every
// property a node test can reach is pinned here as data: the stack columns and their first-appearance
// order, every status word and tone (stale is a neutral "stale evidence", an absent row is "no evidence"),
// the matrix cell (the highest proven complexity, the ledger's own status otherwise, "no evidence" when the
// ledger holds no row), the null stack and the null tier, the actor order (configuration order then appended
// unconfigured actors, never sorted), the configured with/without-evidence counts, the notes with their real
// counts, the closed ledger-row disclosure, and the fact that no score, baseline, weighting, group or
// ranking is derived anywhere.
//
// Spec m10 puts the derivation in a `.ts` file so node can run it. Node refuses a `.tsx` import
// (`ERR_UNKNOWN_FILE_EXTENSION`, measured in Task 8), so the component markup is pinned as source text,
// including every render branch and the text it prints.
import { test } from "node:test";
import assert from "node:assert/strict";
import { existsSync, readFileSync } from "node:fs";
import { register } from "node:module";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import type { CompetenceOutput } from "../src/api-types.ts";
import {
  buildCompetence, competenceNotes, evidencedActors, headMeta, ledgerCaptionText, ledgerSummary, matrixCell,
  skillOptions, statusCell, syncSentence, tierLabel, TIERS, TIER_LABELS,
} from "../src/competence-view.ts";

register("./tsx-loader.mjs", import.meta.url);
const { LedgerTable } = await import("../src/components/competence.tsx");

const NOW = 1_700_000_000;
// The read's own `now` and the sync `synced_at` are seconds on the same server clock.
const HUB = "vps-dev:.anjir-hub";
const SYNCED_1D = { hub: HUB, synced_at: NOW - 86400, skew: 0 };
const NO_HUB = { hub: null, synced_at: null, skew: null };
const NEVER_SYNCED = { hub: HUB, synced_at: null, skew: null };

type Row = CompetenceOutput["rows"][number];
type Configured = CompetenceOutput["actors"][number];

const WRITER: Configured = {
  id: "code-writer-budget", name: "Code Writer Budget", model: "kenari/deepseek-v4-1-flash",
};
const REVIEWER: Configured = { id: "spec-reviewer", name: "Spec Reviewer", model: "kenari/kimi-k3" };

function row(p: Partial<Row> = {}): Row {
  return {
    actor: "code-writer-budget", stack: "python", tier: "low", model: "kenari/deepseek-v4-1-flash",
    status: "proven", events: 3, neutral: 1, age_days: 1.5, declared: "mid", ceiling: "high", score: 0.25, ...p,
  };
}

function data(rows: Row[], actors: Configured[] = [WRITER], now: number = NOW): CompetenceOutput {
  return { now, rows, actors, sync: SYNCED_1D };
}

const ABSENT = { text: "no evidence", tone: "absent" };

// ---- R14/D8: the stack columns and their options ----

test("the columns are the stacks in first row appearance order, with no stack labelled, and none for an empty read", () => {
  const d = data([
    row({ actor: "a", stack: "typescript" }),
    row({ actor: "b", stack: "docs" }),
    row({ actor: "c", stack: "typescript" }), // a repeat adds no second column
    row({ actor: "d", stack: null }),
    row({ actor: "e", stack: "python" }),
  ]);
  const columns = skillOptions(d);
  // first appearance, not sorting: "docs" stays between two stacks a sort would separate it from
  assert.deepEqual(columns.map((c) => c.label), ["typescript", "docs", "no stack", "python"]);
  assert.deepEqual(columns.map((c) => c.skill), ["typescript", "docs", null, "python"]);
  // the column keys are distinct, so React can never address two columns at once
  assert.equal(new Set(columns.map((c) => c.key)).size, columns.length);
  // no rows: no column, never an invented one
  assert.deepEqual(skillOptions(data([])), []);
  assert.equal(skillOptions(null).length, 0);
  assert.deepEqual(buildCompetence(data([])).columns, []);
  assert.deepEqual(buildCompetence(null).columns, []);
});

// ---- R14: the status words and the three tones ----

test("the five ledger statuses read their own words, stale reads `stale evidence`, and an absent row is `no evidence`", () => {
  // proven is the one green chip; the other three named statuses are neutral words in ink
  assert.deepEqual(statusCell("proven"), { text: "proven", tone: "proven" });
  for (const s of ["unproven", "probation", "retired"]) {
    assert.deepEqual(statusCell(s), { text: s, tone: "neutral" });
  }
  // stale is never printed bare, so it can never read like the amber message chip
  assert.deepEqual(statusCell("stale"), { text: "stale evidence", tone: "neutral" });
  // no row at all is a fourth look: the absence is not a status the ledger gave
  assert.deepEqual(statusCell(null), ABSENT);
  assert.deepEqual(statusCell(undefined), ABSENT);
  // a word the page does not know still shows the ledger's own status, and takes no colour of its own
  assert.deepEqual(statusCell("unknown-word"), { text: "unknown-word", tone: "neutral" });
  // the tier words are the ledger's own keys, and an unknown key keeps its own word
  assert.deepEqual(TIERS, ["low", "mid", "high"]);
  assert.deepEqual(TIERS.map((t) => TIER_LABELS[t]), ["Low", "Medium", "High"]);
  assert.equal(tierLabel("low"), "Low");
  assert.equal(tierLabel("mid"), "Medium");
  assert.equal(tierLabel("high"), "High");
  assert.equal(tierLabel("extreme"), "extreme");
});

// ---- R3.1 Task 12 fix 4 (D8): one cell per actor and stack ----

test("a cell shows the highest proven complexity, the ledger's own status otherwise, and no evidence for no row", () => {
  // no row at all: an absence, never a zero or an empty cell
  assert.deepEqual(matrixCell([]), ABSENT);
  // proven rows: the highest proven tier wins over the row order, and the cell says so in words
  assert.deepEqual(matrixCell([
    row({ tier: "low", status: "proven" }),
    row({ tier: "high", status: "proven" }),
    row({ tier: "mid", status: "proven" }),
  ]), { text: "proven high", tone: "proven" });
  // a proven row with no tier still reads proven, never a made-up complexity
  assert.deepEqual(matrixCell([row({ tier: null, status: "proven" })]), { text: "proven", tone: "proven" });
  // no proven row: the ledger's own status of its highest-tier row, never a number
  assert.deepEqual(matrixCell([
    row({ tier: "low", status: "unproven" }),
    row({ tier: "high", status: "probation" }),
  ]), { text: "probation", tone: "neutral" });
  // the null tier sorts below every known tier, and a stale row keeps its neutral word
  assert.deepEqual(matrixCell([
    row({ tier: null, status: "unproven" }),
    row({ tier: "mid", status: "stale" }),
  ]), { text: "stale evidence", tone: "neutral" });
  // a proven row in another stack does not leak into this cell: each cell is its own rows
  const v = buildCompetence(data([
    row({ stack: "python", tier: "low", status: "proven" }),
    row({ stack: "docs", tier: "high", status: "unproven" }),
  ]));
  const writer = v.actors[0];
  assert.deepEqual(writer.cells, [
    { text: "proven low", tone: "proven" },
    { text: "unproven", tone: "neutral" },
  ]);
});

test("a proven cell prints the tier's column word, never the raw key (m6)", () => {
  // the same tier has one spelling on the panel: `mid` is "Medium" in the disclosure and "medium" here
  assert.deepEqual(matrixCell([row({ tier: "mid", status: "proven" })]), { text: "proven medium", tone: "proven" });
  assert.deepEqual(matrixCell([row({ tier: "low", status: "proven" })]), { text: "proven low", tone: "proven" });
  assert.deepEqual(matrixCell([row({ tier: "high", status: "proven" })]), { text: "proven high", tone: "proven" });
  // a key the page does not know keeps its own word, never the raw key of a known tier
  assert.deepEqual(matrixCell([row({ tier: "extreme", status: "proven" })]), { text: "proven extreme", tone: "proven" });
});

test("one column per stack and one cell per actor and stack, in the columns' own order", () => {
  const d = data([
    row({ stack: "python", tier: "high", status: "proven" }),
    row({ stack: "docs", tier: "low", status: "unproven" }),
    row({ stack: null, tier: "mid", status: "probation" }),
  ]);
  const v = buildCompetence(d);
  assert.deepEqual(v.columns.map((c) => c.label), ["python", "docs", "no stack"]);
  assert.equal(v.actors[0].cells.length, v.columns.length);
  assert.deepEqual(v.actors[0].cells.map((c) => c.text), ["proven high", "unproven", "probation"]);
});

// ---- R14: the actor rows ----

test("actor rows are configuration order first, then unconfigured evidenced actors in first row appearance order, never sorted", () => {
  const actors: Configured[] = [
    { id: "zeta", name: "Zeta", model: "m-z" },
    { id: "alpha", name: "Alpha", model: "m-a" },
  ];
  const v = buildCompetence(data([
    row({ actor: "unb", tier: "low" }),
    row({ actor: "zeta", tier: "low" }),
    row({ actor: "una", tier: "low" }),
    row({ actor: "alpha", tier: "high" }),
    row({ actor: "unb", tier: "mid" }), // a second row of an appended actor does not move it
  ], actors));
  // `zeta` is configured first although `alpha` sorts before it: this is configuration order, not a sort
  assert.deepEqual(v.actors.map((a) => a.id), ["zeta", "alpha", "unb", "una"]);
  assert.deepEqual(v.actors.map((a) => a.configured), [true, true, false, false]);
  // both configured actors have a row, so both are listed with their own cells
  assert.deepEqual(v.actors[1].cells, [{ text: "proven high", tone: "proven" }]);
});

// ---- R3.1 Task 12 fix 5: only the actors the ledger evidences get a row ----

test("only actors with at least one ledger row get a row, and the head and the note agree with them", () => {
  const actors: Configured[] = [
    WRITER,
    { id: "no-evidence", name: "No Evidence", model: "kenari/none" },
    REVIEWER,
  ];
  const d = data([row({ actor: WRITER.id }), row({ actor: REVIEWER.id, stack: "docs" })], actors);
  // the pure selection keeps configuration order and drops the configured actor with no row
  assert.deepEqual(evidencedActors(d).map((a) => a.id), [WRITER.id, REVIEWER.id]);
  assert.deepEqual(evidencedActors(null), []);
  const v = buildCompetence(d);
  assert.deepEqual(v.actors.map((a) => a.id), [WRITER.id, REVIEWER.id]);
  // the head counts the drawn rows out of every configured actor, as the mockup does (4 of 10)
  assert.equal(headMeta(d), "2 of 3 actors");
  // and the sentence under the table carries the real count of the others
  assert.equal(v.notes[1], "The other 1 actor this install ships has no evidence in the ledger yet.");
  // the disclosure names the actors the table shows, not the configured total
  assert.equal(v.ledger.summary, "Ledger rows for these 2 actors (2)");
  // an unconfigured actor with a row is still appended after the configured ones
  const withStranger = buildCompetence(data([row({ actor: WRITER.id }), row({ actor: "stranger" })], actors));
  assert.deepEqual(withStranger.actors.map((a) => a.id), [WRITER.id, "stranger"]);
  assert.equal(headMeta(data([row({ actor: WRITER.id })], actors)), "1 of 3 actors");
});

test("a configured actor shows the configured name and model, an unconfigured one its id and the row's model", () => {
  const v = buildCompetence(data([row(), row({ actor: "unknown-actor", model: "kenari/some-model" })]));
  const [configured, unknown] = v.actors;
  assert.deepEqual(
    { id: configured.id, name: configured.name, model: configured.model, configured: configured.configured },
    { id: "code-writer-budget", name: "Code Writer Budget", model: "kenari/deepseek-v4-1-flash", configured: true },
  );
  // no configuration entry: the id stands alone (the panel prints no name it does not have)
  assert.deepEqual(
    { id: unknown.id, name: unknown.name, model: unknown.model, configured: unknown.configured },
    { id: "unknown-actor", name: null, model: "kenari/some-model", configured: false },
  );
  // a configuration that holds no model falls back to the model the ledger recorded for the actor
  const noModel = buildCompetence(data([row()], [{ id: "code-writer-budget", name: "Code Writer Budget", model: null }]));
  assert.equal(noModel.actors[0].model, "kenari/deepseek-v4-1-flash");
  // and no model anywhere leaves the actor without one, which the panel says in words
  assert.equal(buildCompetence(data([row({ model: null })],
    [{ id: "code-writer-budget", name: "Code Writer Budget", model: null }])).actors[0].model, null);
});

test("the counts separate configured actors with and without evidence from the unconfigured actors", () => {
  const actors: Configured[] = [WRITER, REVIEWER, { id: "idle", name: "Idle", model: "m" }];
  const d = data([
    row({ actor: "code-writer-budget", stack: "python" }),
    row({ actor: "spec-reviewer", stack: "python" }),
    row({ actor: "idle", stack: "docs" }), // evidence in another stack still counts
    row({ actor: "stranger", stack: "python" }),
    row({ actor: "another", stack: "python" }),
    row({ actor: "stranger", stack: "docs" }), // a second stack row never doubles the actor's count
  ], actors);
  const v = buildCompetence(d);
  assert.deepEqual(v.counts, { configured: 3, withEvidence: 3, withoutEvidence: 0, unconfigured: 2 });
  // fix 9 m5: the unconfigured count is a note under the table, not a dead helper
  assert.equal(v.notes.includes("2 more actors the ledger evidences are not configured."), true);
  // no unconfigured actor: the separate figure is not invented and the copy does not mention one
  const only = buildCompetence(data([row()], [WRITER]));
  assert.equal(only.counts.unconfigured, 0);
  assert.equal(only.notes.some((n) => /not configured/.test(n)), false);
  // no data at all is not a figure claim: the panel is not drawn, and there is no note
  assert.deepEqual(buildCompetence(null).notes, []);
});

// ---- R3.1 Task 12 fix 4 (D8): the notes under the table ----

test("the notes under the table say what a cell means and name the actors with no evidence, with real counts", () => {
  const actors: Configured[] = [WRITER, REVIEWER, { id: "idle", name: "Idle", model: "m" }];
  const v = buildCompetence(data([row({ actor: WRITER.id })], actors));
  assert.deepEqual(v.notes, [
    "A cell shows the ledger's status for that actor and stack: the highest proven complexity, the ledger's own status when nothing is proven, or no evidence when the ledger holds no row.",
    "The other 2 actors this install ships have no evidence in the ledger yet.",
  ]);
  // every configured actor has evidence: no second note is invented
  const all = buildCompetence(data([row({ actor: WRITER.id })], [WRITER]));
  assert.equal(all.notes.length, 1);
  // one actor without evidence reads "has", not "have"
  const one = competenceNotes(data([row({ actor: WRITER.id })], [WRITER, REVIEWER]), {
    configured: 2, withEvidence: 1, withoutEvidence: 1, unconfigured: 0,
  });
  assert.match(one[1], /The other 1 actor this install ships has no evidence in the ledger yet\./);
});

// ---- R14: the closed ledger-row disclosure ----

test("the disclosure lists every shown actor's ledger rows with actor id, stack, task tier and declared tier", () => {
  const d = data([
    row({ actor: "code-writer-budget", stack: "python", tier: "low", declared: "mid", status: "proven", events: 3, neutral: 1, age_days: 12.34 }),
    row({ actor: "code-writer-budget", stack: "python", tier: null, declared: null, status: "stale", events: 0, neutral: 2, age_days: null }),
    row({ actor: "spec-reviewer", stack: "python", tier: "high", declared: "high", status: "probation", events: 2, neutral: 0, age_days: 0.5 }),
    row({ actor: "spec-reviewer", stack: "docs", tier: "high", declared: "low", status: "proven", events: 9, neutral: 0, age_days: 1 }),
  ], [WRITER, REVIEWER]);
  const v = buildCompetence(d);
  // actor order first (configuration), then the actor's own row order: no row is dropped and none is added
  assert.deepEqual(v.ledger.rows, [
    { actorId: "code-writer-budget", skill: "python", tier: "low", declared: "mid" },
    { actorId: "code-writer-budget", skill: "python", tier: null, declared: null },
    { actorId: "spec-reviewer", skill: "python", tier: "high", declared: "high" },
    { actorId: "spec-reviewer", skill: "docs", tier: "high", declared: "low" },
  ]);
  // the summary names the actors the table shows and how many rows the disclosure holds
  assert.equal(v.ledger.summary, "Ledger rows for these 2 actors (4)");
  assert.equal(ledgerSummary(1, 1), "Ledger rows for these 1 actor (1)");
  // the null stack says so in words rather than printing an empty skill
  assert.equal(buildCompetence(data([row({ stack: null })])).ledger.rows[0].skill, "no stack");
  // no read: no row and no actor word the page never had
  assert.deepEqual(buildCompetence(null).ledger, {
    summary: "Ledger rows for these 0 actors (0)",
    rows: [],
    caption: { all: false, rows: 0, counts: [] },
    sync: null,
  });
});

// ---- Global Constraints: no score, and no ranking/group/baseline ----

test("no score, baseline, weighting, group or ranking is derived from the ledger rows", () => {
  const v = buildCompetence(data([row({ score: 0.875, tier: "high" })]));
  // the view is exactly the panel's own data: no score field, no ranked order, no stack category
  assert.deepEqual(Object.keys(v).sort(), ["actors", "columns", "counts", "ledger", "notes"]);
  assert.deepEqual(Object.keys(v.actors[0]).sort(), ["cells", "configured", "id", "model", "name"]);
  // the ledger's fail fraction never reaches the view, not even inside a printed string
  assert.equal(JSON.stringify(v).includes("0.875"), false);
  assert.equal(JSON.stringify(v).toLowerCase().includes("score"), false);
  assert.equal(JSON.stringify(v).toLowerCase().includes("baseline"), false);
  assert.equal(JSON.stringify(v).toLowerCase().includes("weighting"), false);
  assert.equal(JSON.stringify(v).toLowerCase().includes("group"), false);
});

// ---- the component markup, as far as a node test can read it ----
//
// Node refuses a `.tsx` import, so the markup is pinned as source text. The rendered popover, the
// container-query reflow and the focus ring in a real browser are the Task 12 rows, which the pm and
// the behavior verifier run.
const SOURCE = readFileSync(new URL("../src/components/competence.tsx", import.meta.url), "utf8");
const APP_SOURCE = readFileSync(new URL("../src/App.tsx", import.meta.url), "utf8");

function stripComments(source: string): string {
  return source.replace(/\/\*[\s\S]*?\*\//g, "").replace(/\/\/[^\n]*/g, "").replace(/\s+/g, " ");
}

test("the table is the mockup's shape: actor (model) rows, one column per stack, one cell per actor and stack", () => {
  const markup = stripComments(SOURCE);
  // no Skill select and no weighting segment: the table answers for every stack at once (D8)
  assert.equal(/@radix-ui\/react-select/.test(markup), false, "the Skill select is gone");
  assert.equal(/Select\./.test(markup), false, "no Radix Select part is left");
  assert.equal(/weighting|Balanced|Urgent|Thrifty/i.test(markup), false, "no weighting segment");
  assert.match(markup, /<th scope="col">Actor \(model\)<\/th>/);
  assert.match(markup, /\{view\.columns\.map\(\(column\) => \(/);
  assert.match(markup, /<th key=\{column\.key\} scope="col" className="r">\{column\.label\}<\/th>/);
  // one cell per actor and stack, in the columns' own order, each carrying its column label for the restack
  assert.match(markup, /\{a\.cells\.map\(\(cell, i\) => \(/);
  assert.match(markup,
    /<td key=\{view\.columns\[i\]\.key\} data-label=\{view\.columns\[i\]\.label\} className="r">/);
  assert.match(markup, /<Cell cell=\{cell\} \/>/);
  // the notes sit under the table, from the derivation's own real counts
  assert.match(markup, /<div className="comp-notes">/);
  assert.match(markup, /\{view\.notes\.map\(\(note\) => <p key=\{note\}>\{note\}<\/p>\)\}/);
  // a read with no column draws nothing
  assert.match(markup, /if \(view\.columns\.length === 0\) return null;/);
});

test("the actor row head draws the configured name, the id-only unknown actor and the labelled model", () => {
  const markup = stripComments(SOURCE);
  // an actor the configuration does not hold: its id alone in the id's own look
  assert.match(markup, /\{a\.name === null \? <span className="nm mono">\{a\.id\}<\/span> : <span className="nm">\{a\.name\}<\/span>\}/);
  assert.match(markup, /<span className="mono">\(\{a\.model === null \? "no model" : a\.model\}\)<\/span>/);
  // review 1 B1: the id is the one shared `.actor-id mono` look a desk and a run use, never a second one
  assert.match(markup, /<span className="actor-id mono">\{`actor id \$\{a\.id\}`\}<\/span>/);
  // review 1 m1: the id prints once. A configured actor says `actor id …` beside its name; an actor the
  // configuration does not hold has already printed its id in the name position, so no second line follows.
  assert.match(markup,
    /\{a\.name === null \? null : <span className="actor-id mono">\{`actor id \$\{a\.id\}`\}<\/span>\}/);
  // D8: the mockup's row head is the name (model) and the actor id under it; no declared/ceiling line
  const actorHead = markup.slice(markup.indexOf("function ActorHead"), markup.indexOf("export function LedgerTable"));
  assert.equal(/Declared|Ceiling|nullTierCount/.test(actorHead), false, "the mockup's row head has no claim lines");
});

test("each cell tone has its own branch, and each branch prints its own text", () => {
  const markup = stripComments(SOURCE);
  // proven is the one green chip (DESIGN.md Colour use); it is a chip, not a coloured word
  assert.match(markup,
    /if \(props\.cell\.tone === "proven"\) return <span className="chip chip--ok">\{props\.cell\.text\}<\/span>;/);
  // an absent cell is its own look, so "no evidence" never reads as a status
  assert.match(markup,
    /if \(props\.cell\.tone === "absent"\) return <span className="cell-absent">\{props\.cell\.text\}<\/span>;/);
  // every other status is a neutral word in ink, never amber
  assert.match(markup, /return <span className="cell-neutral">\{props\.cell\.text\}<\/span>;/);
});

test("the ledger rows are the installed Radix Collapsible, closed, and the page holds no second disclosure", () => {
  const markup = stripComments(SOURCE);
  assert.match(markup, /import \* as Collapsible from "@radix-ui\/react-collapsible";/);
  assert.match(markup, /<Collapsible\.Root className="ledger">/);
  assert.match(markup, /<Collapsible\.Trigger className="ledger-trigger">/);
  assert.match(markup, /<Collapsible\.Content className="ledger-body">/);
  assert.match(markup, /<span className="caret" aria-hidden="true" \/>/);
  assert.match(markup, /\{view\.ledger\.summary\}/);
  // closed: no `open`/`defaultOpen` prop, and the disclosure is the one Radix Collapsible, not a details
  assert.equal(/defaultOpen|open=\{/.test(markup), false, "the disclosure starts closed");
  assert.equal(/<details|<summary/.test(markup), false, "the disclosure is not a native details");
  assert.equal(/ExpandableText/.test(markup), false, "the one-line text disclosure stays Task 9's");
  // spec m4: the one listed Radix package this panel still needs
  assert.deepEqual([...markup.matchAll(/@radix-ui\/[a-z-]+/g)].map((m) => m[0]).sort(),
    ["@radix-ui/react-collapsible"]);
});

test("the panel draws only a read answer, and every name, word and figure is a text node", () => {
  const markup = stripComments(SOURCE);
  // R9: the Region wrapper owns loading, empty, error and no-token; the panel draws a full/cached read
  assert.match(markup, /kind === "full" \|\| kind === "cached"/);
  // React escapes text nodes: nothing here parses HTML
  assert.equal(/dangerouslySetInnerHTML|innerHTML|DOMParser/.test(markup), false);
  // no score, baseline, weighting, profile, simulated figure or technical/non-technical group
  assert.equal(/score|baseline|weighting|profile|simulat|categor/i.test(markup), false);
});

test("an id, name or skill that looks like markup stays the literal characters the ledger holds", () => {
  // R13/DESIGN.md: free text is escaped text. The derivation hands every value through as one string, and
  // the panel renders it as a React text node, so nothing here is ever parsed as HTML.
  const hostile = `<img src=x onerror="alert(1)">`;
  const v = buildCompetence(data([
    row({ actor: hostile, stack: hostile, tier: "low", status: "proven" }),
  ], [{ id: hostile, name: hostile, model: hostile }]));
  assert.equal(v.columns[0].label, hostile);
  assert.equal(v.actors[0].id, hostile);
  assert.equal(v.actors[0].name, hostile);
  assert.equal(v.actors[0].model, hostile);
  assert.deepEqual(v.ledger.rows.map((r) => [r.actorId, r.skill]), [[hostile, hostile]]);
  // and the panel has no HTML sink of any kind to reach
  const markup = stripComments(SOURCE);
  assert.equal(/dangerouslySetInnerHTML|innerHTML|outerHTML|insertAdjacentHTML|DOMParser/.test(markup), false);
});

test("the ledger disclosure holds the actor id, stack, task tier and declared tier", () => {
  const markup = stripComments(SOURCE);
  for (const head of ["Actor id", "Stack", "Task tier", "Declared tier"]) {
    assert.match(markup, new RegExp(`<th scope="col">${head}</th>`), head);
  }
  // exactly the mockup's four columns: no evidence or age column, and no old `Skill` head
  assert.equal(/<th scope="col">(Skill|Status|Evidence|Age)<\/th>/.test(markup), false);
  // the id and stack cells are drawn from their own fields (the tier cells are a render assertion below)
  // Task 13 fix 11 (G5): the actor id is the mockup's `.nm` cell (docs/design/r3-1-final.html:615-624),
  // Sans 500 in ink, not the mono span the build drew before
  assert.match(markup, /<td data-label="Actor id" className="nm">\{row\.actorId\}<\/td>/);
  assert.equal(/<td data-label="Actor id"><span className="mono">/.test(markup), false,
    "the ledger's actor id is not a mono span");
  assert.match(markup, /<td data-label="Stack">\{row\.skill\}<\/td>/);
  // the row key is its position, so an opaque ledger id never becomes a DOM id (R10's rule for the rooms)
  assert.match(markup, /ledger\.rows\.map\(\(row, i\) => \(/);
  assert.match(markup, /<tr key=\{i\}>/);
  // review 3 B1': the panel's own body draws the tested LedgerTable, and its one literal table is the
  // matrix, so an inline ledger table inside the panel would add a second `<table` and fail here
  const panel = markup.slice(markup.indexOf("export function CompetencePanel"));
  assert.match(panel, /<LedgerTable ledger=\{view\.ledger\} \/>/);
  assert.equal((panel.match(/<table/g) ?? []).length, 1, "the panel draws no ledger table of its own");
  assert.match(panel, /<table className="competence-table comp-tbl">/);
});

test("the disclosure prints the ledger's own tier value, and `no tier` for null", () => {
  const v = buildCompetence(data([
    row({ tier: "mid", declared: "high" }),
    row({ tier: null, declared: null }),
  ]));
  assert.deepEqual(v.ledger.rows.map((r) => [r.tier, r.declared]), [["mid", "high"], [null, null]]);
  // Radix unmounts a closed disclosure's content, so the panel's static markup never holds these rows:
  // render the table the panel draws inside it.
  const markup = renderToStaticMarkup(createElement(LedgerTable, { ledger: v.ledger }));
  // the ledger's own words, as the mockup's rows draw them
  assert.match(markup, /<td data-label="Task tier">mid<\/td><td data-label="Declared tier">high<\/td>/);
  // a null tier and a null declared print `no tier`
  assert.match(markup, /<td data-label="Task tier">no tier<\/td><td data-label="Declared tier">no tier<\/td>/);
  // never the matrix's tier words
  assert.equal(/Medium|High|Low/.test(markup), false);
  // the matrix keeps its own word for the same `mid` row
  assert.equal(tierLabel("mid"), "Medium");
});

test("the ledger caption names one status when every row shares it, and counts each status otherwise", () => {
  const one = buildCompetence(data([
    row({ status: "unproven" }),
    row({ status: "unproven" }),
  ]));
  assert.deepEqual(one.ledger.caption, {
    all: true,
    rows: 2,
    counts: [{ status: { text: "unproven", tone: "neutral" }, count: 2 }],
  });
  assert.equal(ledgerCaptionText(one.ledger.caption, SYNCED_1D, NOW),
    "Status: all 2 rows unproven. Ledger events synced 1 d ago with vps-dev:.anjir-hub.");
  // mixed: each status with its row count, in the order the matrix draws its actor rows
  const mixed = buildCompetence(data([
    row({ status: "proven" }),
    row({ status: "unproven" }),
    row({ status: "proven" }),
    row({ status: "stale" }),
  ]));
  assert.deepEqual(mixed.ledger.caption.counts.map((c) => [c.status.text, c.count]),
    [["proven", 2], ["unproven", 1], ["stale evidence", 1]]);
  assert.equal(ledgerCaptionText(mixed.ledger.caption, SYNCED_1D, NOW),
    "Status: 2 proven, 1 unproven, 1 stale evidence. Ledger events synced 1 d ago with vps-dev:.anjir-hub.");
  // the panel draws the chip in the caption, and no status column in the table
  const markup = stripComments(SOURCE);
  assert.match(markup, /<caption>/);
  assert.match(markup, /<StatusChip status=\{ledger\.caption\.counts\[0\]\.status\} \/>/);
  assert.match(markup, /<StatusChip status=\{c\.status\} \/>/);
});

// ---- R3.1 Task 13 fix 6: the caption's sync sentence (mockup line 612) ----

test("the sync sentence has the CLI's three cases: no hub, never synced, and a synced age", () => {
  assert.equal(syncSentence(NO_HUB, NOW), "Ledger events are local only (no hub).");
  assert.equal(syncSentence(NEVER_SYNCED, NOW), "Ledger events never synced with vps-dev:.anjir-hub.");
  // `synced_at` is seconds: one day back reads 1 d, not an age counted from a millisecond value
  assert.equal(syncSentence(SYNCED_1D, NOW), "Ledger events synced 1 d ago with vps-dev:.anjir-hub.");
  // the other age bands are the page's one readAge, so the age reads as the top line reads it
  assert.equal(syncSentence({ hub: HUB, synced_at: NOW - 90, skew: 0 }, NOW),
    "Ledger events synced 1 m ago with vps-dev:.anjir-hub.");
  assert.equal(syncSentence({ hub: HUB, synced_at: NOW - 7200, skew: 0 }, NOW),
    "Ledger events synced 2 h ago with vps-dev:.anjir-hub.");
});

test("a hub clock skew is named only when it is over 60 s, signed and rounded as the CLI prints it", () => {
  // exactly a minute is not over the CLI's SKEW_WARN, on either side
  for (const skew of [60, -60]) {
    assert.equal(syncSentence({ hub: HUB, synced_at: NOW - 86400, skew }, NOW),
      "Ledger events synced 1 d ago with vps-dev:.anjir-hub.");
  }
  assert.equal(syncSentence({ hub: HUB, synced_at: NOW - 86400, skew: 61 }, NOW),
    "Ledger events synced 1 d ago with vps-dev:.anjir-hub (hub clock skew +61 s).");
  assert.equal(syncSentence({ hub: HUB, synced_at: NOW - 86400, skew: -125 }, NOW),
    "Ledger events synced 1 d ago with vps-dev:.anjir-hub (hub clock skew -125 s).");
  // Python's `:+.0f` rounds half to even: 120.5 -> 120, 121.5 -> 122
  assert.match(syncSentence({ hub: HUB, synced_at: NOW - 86400, skew: 120.5 }, NOW), /skew \+120 s\)\.$/);
  assert.match(syncSentence({ hub: HUB, synced_at: NOW - 86400, skew: 121.5 }, NOW), /skew \+122 s\)\.$/);
});

test("the caption joins the status and the sync sentence with `. `, for one status, mixed statuses and no rows", () => {
  const one = buildCompetence(data([
    row({ status: "unproven" }),
    row({ status: "unproven" }),
  ]));
  assert.equal(one.ledger.sync, "Ledger events synced 1 d ago with vps-dev:.anjir-hub.");
  assert.equal(ledgerCaptionText(one.ledger.caption, SYNCED_1D, NOW),
    "Status: all 2 rows unproven. Ledger events synced 1 d ago with vps-dev:.anjir-hub.");
  // one row says "row", and the zero-row caption still carries the sync sentence
  const single = buildCompetence(data([row({ status: "proven" })]));
  assert.equal(ledgerCaptionText(single.ledger.caption, SYNCED_1D, NOW),
    "Status: all 1 row proven. Ledger events synced 1 d ago with vps-dev:.anjir-hub.");
  const none = buildCompetence(data([]));
  assert.equal(ledgerCaptionText(none.ledger.caption, SYNCED_1D, NOW),
    "Status: no rows. Ledger events synced 1 d ago with vps-dev:.anjir-hub.");
  // the sentence follows the status even when there is no hub
  assert.equal(ledgerCaptionText(none.ledger.caption, NO_HUB, NOW),
    "Status: no rows. Ledger events are local only (no hub).");
  // mixed statuses keep their counts and the same join
  const mixed = buildCompetence(data([
    row({ status: "proven" }), row({ status: "unproven" }), row({ status: "proven" }),
  ]));
  assert.equal(ledgerCaptionText(mixed.ledger.caption, SYNCED_1D, NOW),
    "Status: 2 proven, 1 unproven. Ledger events synced 1 d ago with vps-dev:.anjir-hub.");
});

test("the caption draws the sync sentence after the status chip", () => {
  const markup = stripComments(SOURCE);
  const caption = markup.slice(markup.indexOf("<caption>"), markup.indexOf("</caption>"));
  const chip = caption.indexOf("<StatusChip");
  const sync = caption.indexOf("ledger.sync");
  assert.ok(chip >= 0, "the caption draws the status chip");
  assert.ok(sync > chip, "the sync sentence follows the chip");
  assert.match(caption, /\{ledger\.sync === null \? null : `\. \$\{ledger\.sync\}`\}/);
  // the sentence is the derivation's, never a literal the component invented
  assert.equal(/Ledger events (are local|never synced|synced)/.test(markup), false);
});

test("the sync age is measured against the read's own now, and the view never reads a clock of its own", () => {
  const source = readFileSync(new URL("../src/competence-view.ts", import.meta.url), "utf8");
  assert.equal(/Date\.now|new Date\(/.test(source), false);
  // the same sync state reads a different age from a later payload `now`, never from the page clock
  const later = buildCompetence(data([row()], [WRITER], NOW + 86400));
  assert.equal(later.ledger.sync, "Ledger events synced 2 d ago with vps-dev:.anjir-hub.");
});

test("the page renders the Competence panel from its own component, last in the main column", () => {
  // App imports the new component (not a body left behind in `panels.tsx`) and hands it the read and the
  // region kind; the region state model already owns the empty claim (`rows.length === 0`).
  assert.match(APP_SOURCE, /import \{ CompetencePanel \} from "\.\/components\/competence\.tsx";/);
  assert.match(APP_SOURCE, /<CompetencePanel state=\{panels\.competence\} kind=\{kind\} \/>/);
  // Task 12 fix 10: the interim panel module is deleted, so no body can be reintroduced there
  assert.equal(existsSync(new URL("../src/panels.tsx", import.meta.url)), false, "the interim panels module is gone");
});

// ---- R3.1 Task 12 fix 3 (D4): the head row's real summary ----

test("the competence head summary counts the configured actors that have evidence in any stack", () => {
  const d = data([
    row({ actor: WRITER.id, stack: "python", tier: "low", status: "proven" }),
    row({ actor: "unconfigured", stack: "docs", tier: "low", status: "unproven" }),
  ], [WRITER, { id: "no-evidence", name: "No Evidence", model: null }]);
  // one of the two configured actors has evidence; the unconfigured actor is not in the head figure
  assert.equal(headMeta(d), "1 of 2 actors");
  // an unread read prints "…" for both figures, never a zero (R9)
  assert.equal(headMeta(null), "… of … actors");
});

// ---- R3.1 Task 12 fix 9: the review 1 findings ----

test("the unconfigured actors' count is a note under the table, and the panel renders it (m5)", () => {
  const v = buildCompetence(data([row({ actor: WRITER.id }), row({ actor: "stranger" })], [WRITER]));
  assert.equal(v.counts.unconfigured, 1);
  assert.deepEqual(v.notes, [
    "A cell shows the ledger's status for that actor and stack: the highest proven complexity, the ledger's own status when nothing is proven, or no evidence when the ledger holds no row.",
    "1 more actor the ledger evidences is not configured.",
  ]);
  // the panel draws every note the derivation returns, so the unconfigured figure reaches the page
  const markup = stripComments(SOURCE);
  assert.match(markup, /\{view\.notes\.map\(\(note\) => <p key=\{note\}>\{note\}<\/p>\)\}/);
  // the dead helper is gone from the shipped module and its tests
  const source = readFileSync(new URL("../src/competence-view.ts", import.meta.url), "utf8");
  assert.equal(/metaText/.test(source), false, "the dead metaText helper is deleted");
});

// ---- R3.1 Task 13 fix 11: the ledger disclosure's look against the approved mockup ----
//
// The pm compared the built disclosure with docs/design/r3-1-final.html by computed style; where the two
// differ the mockup is the contract (docs/decisions.md, last row). These pin the stylesheet rules a node
// test can reach: the table fills its panel with no cap, the caption and the cells take the mockup's
// spacing and type, and the caret is the drawn chevron that turns on open.
const CSS = (() => {
  const raw = readFileSync(new URL("../src/app.css", import.meta.url), "utf8")
    .replace(/\/\*[\s\S]*?\*\//g, "");
  // comments and every at-rule block out: these pins are the look at the panel's full width, and the
  // narrow restack (which changes the same cells) is pinned by `styles.test.ts`.
  let out = "";
  let i = 0;
  while (i < raw.length) {
    const at = raw.indexOf("@", i);
    if (at < 0) { out += raw.slice(i); break; }
    out += raw.slice(i, at);
    const open = raw.indexOf("{", at);
    if (open < 0) break;
    let depth = 0;
    let j = open;
    for (; j < raw.length; j++) {
      if (raw[j] === "{") depth += 1;
      else if (raw[j] === "}") {
        depth -= 1;
        if (depth === 0) break;
      }
    }
    i = j + 1;
  }
  return out;
})();

// Every declaration of the rules whose selector list holds `selector`, in source order, as one map: a later
// rule of the same selector wins, as it does in the cascade.
function cssRule(selector: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const m of CSS.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
    const names = m[1].split(",").map((s) => s.trim());
    if (!names.includes(selector)) continue;
    for (const d of m[2].split(";")) {
      const at = d.indexOf(":");
      if (at >= 0) out[d.slice(0, at).trim()] = d.slice(at + 1).trim();
    }
  }
  return out;
}

// The body of every rule that selects the disclosure's table, however it is spelled.
function ledgerTableBodies(): string[] {
  return [...CSS.matchAll(/([^{}]+)\{([^{}]*)\}/g)]
    .filter((m) => m[1].split(",").map((s) => s.trim())
      .some((s) => s === ".ledger-table" || s === ".ledger-body table"))
    .map((m) => m[2]);
}

test("the ledger table fills its panel with no width cap, as the mockup's table does", () => {
  const bodies = ledgerTableBodies();
  assert.equal(bodies.some((b) => /(?:^|;)\s*max-width\s*:/.test(b)), false,
    "no rule caps the ledger table (the build's old 42rem cap is gone)");
  assert.equal(cssRule(".ledger-table")["width"], "100%");
});

test("the ledger caption sits left at the xs size, as the mockup's caption does", () => {
  const caption = cssRule(".ledger-table caption");
  assert.equal(caption["text-align"], "left");
  assert.equal(caption["font-size"], "var(--text-xs)");
  assert.equal(caption["padding"], "var(--space-2) var(--space-4) 0");
  assert.equal(caption["color"], "var(--muted-foreground)");
});

test("the ledger cells take the mockup's space-2/space-4 padding and a rule under every row but the last", () => {
  const td = cssRule(".ledger-table td");
  assert.equal(td["padding"], "var(--space-2) var(--space-4)");
  assert.equal(td["border-bottom"], "1px solid var(--border)");
  assert.equal(td["vertical-align"], "top");
  assert.equal(td["overflow-wrap"], "anywhere");
  const th = cssRule(".ledger-table th");
  assert.equal(th["padding"], "var(--space-2) var(--space-4)");
  assert.equal(th["font-size"], "var(--text-sm)");
  assert.equal(th["white-space"], "nowrap");
  assert.match(CSS, /\.ledger-table tbody tr:last-child > \*\s*\{[^}]*border-bottom:\s*0/);
});

test("the ledger caret is the mockup's drawn chevron, closed at -45deg and open at 45deg", () => {
  const caret = cssRule(".ledger-trigger .caret");
  assert.equal(caret["width"], "8px");
  assert.equal(caret["height"], "8px");
  assert.equal(caret["border-right"], "2px solid var(--muted-foreground)");
  assert.equal(caret["border-bottom"], "2px solid var(--muted-foreground)");
  assert.equal(caret["transform"], "rotate(-45deg)");
  const open = cssRule('.ledger-trigger[data-state="open"] .caret');
  assert.equal(open["transform"], "rotate(45deg)");
  const trigger = cssRule(".ledger-trigger");
  assert.equal(trigger["padding"], "0 var(--space-4)");
  assert.equal(trigger["min-height"], "44px");
});

test("the ledger trigger keeps the mockup's hover and press looks, and its actor id the Sans 500 name weight", () => {
  // R3.1 Task 13 fix 11: the mockup's disclosure summary is secondary on hover with an `--input` underline
  // and an inset `--input` rule pressed in (docs/design/r3-1-final.html:322-323), and the id cell is the
  // row's name, Sans 500 (line 149). These were unpinned (code review 5 minor 3), so a mutant deleting
  // either rule passed the suite.
  const hover = cssRule(".ledger-trigger:hover:not(:disabled)");
  assert.equal(hover["background"], "var(--secondary)");
  assert.equal(hover["text-decoration"], "underline");
  assert.equal(hover["text-decoration-color"], "var(--input)");
  const active = cssRule(".ledger-trigger:active:not(:disabled)");
  assert.equal(active["box-shadow"], "inset 0 3px 0 var(--input)");
  assert.equal(active["transform"], "none");
  const nm = cssRule(".ledger-table .nm");
  assert.equal(nm["font-weight"], "500");
});
