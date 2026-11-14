// Competence: the ledger's status per actor and stack, and no score (spec R4, R12, R13, R14; AC13, AC14).
// Pure: no DOM, no React, no network and no clock of its own, so every browser-checkable rule the plan's
// Task 11 row names is pinned by a node test (plan finding 6). Spec m10 puts the derivation in a `.ts` file
// for exactly that reason, and `components/competence.tsx` only renders what this module returns.
//
// R3.1 Task 12 fix 4 (D8) shapes it as the approved mockup's table (docs/design/r3-1-final.html lines
// 581-620): one row per actor (model), one column per stack, one status per actor and stack, the notes under
// the table, and the closed ledger-row disclosure. The rules it settles:
//  - the columns are the stacks present in the returned rows in first-appearance order, a null stack listed
//    as "no stack", and no column at all when the read holds no row;
//  - actor rows are the configured actors in configuration order, then the unconfigured actors the ledger
//    evidences in first row-appearance order: no sorting, no ranking, no winners and no groups;
//  - a cell is the ledger's own status for that actor and stack. A proven row reads "proven <tier>" with the
//    highest proven complexity, and a cell with no row reads "no evidence"; nothing is scored, weighted or
//    turned into a number. `proven` is the one green chip, every other status a neutral word, and an absent
//    row its own muted look;
//  - the notes under the table carry the real counts: what a cell means, and how many configured actors have
//    no evidence in the ledger yet;
//  - the closed disclosure holds every row of the actors the table shows, with the actor id, stack, task
//    tier and declared tier, and the status in its caption; `ceiling` is not repeated per row;
//  - the ledger's `score` is the weighted fail fraction and is never derived here, not as a number and not
//    as a bar, and no baseline, weighting, stack category or person's name is invented (Global Constraints).
import type { CompetenceOutput } from "./api-types.ts";
import { readAge } from "./region-state.ts";

type Row = CompetenceOutput["rows"][number];
type Configured = CompetenceOutput["actors"][number];

// A stack value: the ledger's own name, or null for a row the ledger recorded no stack for.
export type Skill = string | null;

// One column of the table. `key` is what React addresses (a stack name and the null stack can never share
// one), `skill` is the stack the cells filter by, and `label` is what the column head prints.
export type CompetenceColumn = { key: string; skill: Skill; label: string };

const NO_STACK = "no stack";

function optionKey(skill: Skill): string {
  return skill === null ? NO_STACK : `stack:${skill}`;
}

// R14: the ledger's own tier key order (`competence.py` `TIERS`), and the matrix's words for them.
// Medium is the `mid` key, never a second spelling of it.
export const TIERS = ["low", "mid", "high"] as const;
export type Tier = (typeof TIERS)[number];
export const TIER_LABELS: Record<Tier, string> = { low: "Low", mid: "Medium", high: "High" };

// R14/DESIGN.md Names: the matrix's cell prints the column's own word, never the raw key (`mid` reads
// `proven medium`). The disclosure does not use this: it prints the ledger's own value as the mockup's rows
// do. A key the ledger sends that the page does not know keeps its own word rather than being dropped or
// renamed (the same rule `statusCell` follows).
export function tierLabel(value: string): string {
  return TIER_LABELS[value as Tier] ?? value;
}

// The three looks a cell can take (DESIGN.md Colour use): `proven` is the green chip, every other status is
// a neutral word in ink, and an absent row is its own look so "no evidence" never reads as a status.
export type CellTone = "proven" | "neutral" | "absent";
export type StatusCell = { text: string; tone: CellTone };

const NO_EVIDENCE: StatusCell = { text: "no evidence", tone: "absent" };

// R14/DESIGN.md "Competence: ledger status, no score": the status in the ledger's own word. `stale` is the
// one status whose word is not the ledger's ("stale evidence"), and no row at all is an absence rather than
// a status the ledger never gave.
export function statusCell(status: string | null | undefined): StatusCell {
  if (status === null || status === undefined || status === "") return NO_EVIDENCE;
  if (status === "proven") return { text: "proven", tone: "proven" };
  if (status === "stale") return { text: "stale evidence", tone: "neutral" };
  return { text: status, tone: "neutral" };
}

// R14: the columns, in the order the stacks first appear in the returned rows. No sorting and no grouping:
// the technical/non-technical stack categories belong to FIT. A null stack is its own column so its rows
// are reachable, never dropped.
export function skillOptions(data: CompetenceOutput | null): CompetenceColumn[] {
  if (data === null) return [];
  const seen = new Set<string>();
  const out: CompetenceColumn[] = [];
  for (const row of data.rows) {
    const skill = row.stack === null ? null : row.stack;
    const key = optionKey(skill);
    if (seen.has(key)) continue;
    seen.add(key);
    out.push({ key, skill, label: skill === null ? NO_STACK : skill });
  }
  return out;
}

// R3.1 Task 12 fix 4 (D8): the tier's place on the ledger's own ladder, so "the highest proven complexity"
// is the ledger's order (high over mid over low) and never the row order.
const TIER_RANK: Record<string, number> = { low: 0, mid: 1, high: 2 };

function rank(tier: string | null): number {
  return tier === null ? -1 : TIER_RANK[tier] ?? -1;
}

function highest(rows: Row[]): Row {
  return rows.reduce((a, b) => (rank(b.tier) > rank(a.tier) ? b : a));
}

// R3.1 Task 12 fix 4 (D8): one cell, from the rows the ledger holds for that actor and stack. A proven row
// reads "proven <tier>" for the highest proven complexity; with no proven row the cell reads the ledger's own
// status of its highest-tier row; with no row at all it reads "no evidence". No number is ever made up.
// Fix 9 m6: the cell prints the tier's column word (`mid` reads "proven medium"), while the disclosure
// prints the ledger's own value (`mid`), never the matrix word.
export function matrixCell(rows: Row[]): StatusCell {
  if (rows.length === 0) return NO_EVIDENCE;
  const proven = rows.filter((r) => r.status === "proven");
  if (proven.length > 0) {
    const best = highest(proven);
    return { text: best.tier === null ? "proven" : `proven ${tierLabel(best.tier).toLowerCase()}`, tone: "proven" };
  }
  return statusCell(highest(rows).status);
}

// One row of the table: who the actor is, how it is labelled, and one cell per column in the same order.
export type MatrixActor = {
  id: string;
  // R14: the configured name, or null for an actor the configuration does not hold (the panel then prints
  // the id alone, as the runs panel does, and never a name the page invented).
  name: string | null;
  // The configured model, else the model the ledger recorded for one of the actor's rows.
  model: string | null;
  configured: boolean;
  cells: StatusCell[];
};

// One row of the closed ledger disclosure (R14): the actor by id, the stack, the task tier and the tier
// the ledger declared for the row.
export type LedgerRow = {
  actorId: string;
  skill: string;
  tier: string | null;
  declared: string | null;
};

// R14/B1: the caption's status counts, in the order the matrix draws its actor rows (first appearance).
export type LedgerStatusCount = { status: StatusCell; count: number };
export type LedgerCaption = { all: boolean; rows: number; counts: LedgerStatusCount[] };

export type CompetenceCounts = {
  configured: number;
  withEvidence: number;
  withoutEvidence: number;
  unconfigured: number;
};

export type CompetenceView = {
  columns: CompetenceColumn[];
  actors: MatrixActor[];
  ledger: { summary: string; rows: LedgerRow[]; caption: LedgerCaption; sync: string | null };
  notes: string[];
  counts: CompetenceCounts;
};

// R3.1 Task 13 fix 4 (B1): the caption's status rule. When every shown row has one status it reads
// "all <rows> rows <status>"; otherwise each status carries its row count, in the order the matrix draws
// its actor rows. The caption is plain text here; the component adds the status chip.
export function ledgerCaption(rows: Row[]): LedgerCaption {
  const counts: LedgerStatusCount[] = [];
  for (const row of rows) {
    const status = statusCell(row.status);
    const found = counts.find((c) => c.status.text === status.text && c.status.tone === status.tone);
    if (found === undefined) counts.push({ status, count: 1 });
    else found.count += 1;
  }
  return { all: counts.length === 1, rows: rows.length, counts };
}

// R3.1 Task 13 fix 6: the whole caption as plain text, the status part and then `. ` and the sync
// sentence, so a test can pin the line the mockup draws (the component adds the status chip). `now` is the
// competence read's own `now`, the same server clock as `synced_at`.
export function ledgerCaptionText(caption: LedgerCaption, sync: LedgerSync, now: number): string {
  return `${ledgerStatusText(caption)}. ${syncSentence(sync, now)}`;
}

function ledgerStatusText(caption: LedgerCaption): string {
  if (caption.rows === 0) return "Status: no rows";
  if (caption.all) {
    const rows = caption.rows === 1 ? "row" : "rows";
    return `Status: all ${caption.rows} ${rows} ${caption.counts[0].status.text}`;
  }
  return `Status: ${caption.counts.map((c) => `${c.count} ${c.status.text}`).join(", ")}`;
}

// R3.1 Task 13 fix 6: the ledger's sync state, exactly as the `competence` read returns it.
export type LedgerSync = CompetenceOutput["sync"];

// The CLI's `sync.SKEW_WARN`: a skew of a minute or less is not worth a note (`sync.age_line`).
const SKEW_WARN = 60;

// Python's `f"{skew:+.0f}"` rounds half to even, unlike `Math.round`, so the page prints the hub's skew
// exactly as `anjir fit` and `anjir show` do (a value that rounds to zero keeps its sign, but such a value
// never passes the threshold anyway).
function roundHalfEven(value: number): number {
  const floor = Math.floor(value);
  const rest = value - floor;
  if (rest > 0.5) return floor + 1;
  if (rest < 0.5) return floor;
  return floor % 2 === 0 ? floor : floor + 1;
}

function signedSkew(skew: number): string {
  return `${skew < 0 ? "-" : "+"}${roundHalfEven(Math.abs(skew))}`;
}

// R3.1 Task 13 fix 6 (mockup line 612): the sync sentence the caption adds after the status, with the
// CLI's three cases (`sync.age_line`): no hub, a hub never synced with, and a sync with its age. `synced_at`
// and `now` are both seconds on the read's server clock (R11's payload-`now` rule), so the age goes through
// the page's one `readAge` with both scaled to milliseconds; a hub clock skew is named only when it is over
// a minute, signed and rounded as the CLI prints it.
export function syncSentence(sync: LedgerSync, now: number): string {
  if (sync.hub === null) return "Ledger events are local only (no hub).";
  if (sync.synced_at === null) return `Ledger events never synced with ${sync.hub}.`;
  let line = `Ledger events synced ${readAge(now * 1000, sync.synced_at * 1000)} ago with ${sync.hub}`;
  if (sync.skew !== null && Math.abs(sync.skew) > SKEW_WARN) {
    line += ` (hub clock skew ${signedSkew(sync.skew)} s)`;
  }
  return `${line}.`;
}

// R3.1 Task 12 fix 4 (D8): the closed disclosure's own name, as the mockup draws it: "Ledger rows for these
// N actors (n)", where N is the actors the table shows and n the rows the disclosure holds.
export function ledgerSummary(actorCount: number, rowCount: number): string {
  return `Ledger rows for these ${actorCount} ${actorCount === 1 ? "actor" : "actors"} (${rowCount})`;
}

// R3.1 Task 12 fix 5: the configured actors with at least one ledger row. The mockup's table lists only
// the actors the ledger evidences (docs/design/r3-1-final.html lines 579-620); the others are named in the
// sentence under the table, never drawn as an all-"no evidence" row. Configuration order is kept.
export function evidencedActors(data: CompetenceOutput | null): Configured[] {
  if (data === null) return [];
  return data.actors.filter((a) => data.rows.some((r) => r.actor === a.id));
}

// R3.1 Task 12 fix 4 (D4): the head row's real summary, the mockup's "4 of 10 actors"
// (docs/design/r3-1-final.html line 583). It counts the configured actors that have evidence in any stack,
// which is exactly the rows the table draws (R3.1 Task 12 fix 5), out of every configured actor.
export function headMeta(data: CompetenceOutput | null): string {
  if (data === null) return "… of … actors";
  return `${evidencedActors(data).length} of ${data.actors.length} actors`;
}

// R3.1 Task 12 fix 4 (D8): the notes under the table, with the page's real counts. The first says what a cell
// means (fix 9 m8: it also names the ledger's own status when nothing is proven); the second names the
// configured actors the ledger holds no row for, when there are any; the third names the unconfigured actors
// the ledger evidences (fix 9 m5), so their count is not lost when the table draws their rows.
export function competenceNotes(data: CompetenceOutput | null, counts: CompetenceCounts): string[] {
  if (data === null) return [];
  const notes = [
    "A cell shows the ledger's status for that actor and stack: the highest proven complexity, the ledger's own status when nothing is proven, or no evidence when the ledger holds no row.",
  ];
  if (counts.withoutEvidence > 0) {
    const n = counts.withoutEvidence;
    notes.push(`The other ${n} ${n === 1 ? "actor" : "actors"} this install ships ${n === 1 ? "has" : "have"} no evidence in the ledger yet.`);
  }
  if (counts.unconfigured > 0) {
    const n = counts.unconfigured;
    notes.push(`${n} more ${n === 1 ? "actor" : "actors"} the ledger evidences ${n === 1 ? "is" : "are"} not configured.`);
  }
  return notes;
}

function matrixActor(
  base: { id: string; name: string | null; model: string | null; configured: boolean },
  rows: Row[],
  columns: CompetenceColumn[],
): MatrixActor {
  const cells = columns.map((column) =>
    matrixCell(rows.filter((r) => (r.stack === null ? null : r.stack) === column.skill)));
  const rowModel = rows.find((r) => r.model !== null)?.model ?? null;
  return { ...base, model: base.model ?? rowModel, cells };
}

// The whole panel, from one competence answer: the columns, the actor rows with one cell per column, the
// notes, and the closed disclosure of every row the shown actors own. The sync age is measured against the
// read's own `now`, never the page clock (R11's payload-`now` rule).
export function buildCompetence(data: CompetenceOutput | null): CompetenceView {
  const columns = skillOptions(data);
  const rows = data === null ? [] : data.rows;

  // R14/R3.1 Task 12 fix 5: the configured actors in configuration order, but only those the ledger
  // evidences; then the unconfigured actors in the order their rows first appear. A configured actor with
  // no row is named in the note under the table, never drawn as an all-"no evidence" row. No sort, no rank
  // and no reordering by status or count.
  const configured: Configured[] = data === null ? [] : data.actors;
  const actors: MatrixActor[] = [];
  const evidenced = new Set<string>();
  for (const actor of evidencedActors(data)) {
    const own = rows.filter((r) => r.actor === actor.id);
    evidenced.add(actor.id);
    actors.push(matrixActor(
      { id: actor.id, name: actor.name, model: actor.model, configured: true }, own, columns,
    ));
  }
  const appended: string[] = [];
  for (const row of rows) {
    if (configured.some((a) => a.id === row.actor)) continue;
    if (appended.includes(row.actor)) continue;
    appended.push(row.actor);
  }
  for (const id of appended) {
    const own = rows.filter((r) => r.actor === id);
    actors.push(matrixActor({ id, name: null, model: null, configured: false }, own, columns));
  }

  // R14: the closed disclosure, in actor row order and then the ledger's own row order inside each actor.
  const ledgerRows: LedgerRow[] = [];
  const shownRows: Row[] = [];
  for (const actor of actors) {
    for (const row of rows.filter((r) => r.actor === actor.id)) {
      shownRows.push(row);
      ledgerRows.push({
        actorId: actor.id,
        skill: row.stack === null ? NO_STACK : row.stack,
        tier: row.tier,
        declared: row.declared,
      });
    }
  }

  const entries = configured.map((a) => a.id);
  const withEvidence = entries.filter((id) => evidenced.has(id)).length;
  const counts: CompetenceCounts = {
    configured: entries.length,
    withEvidence,
    withoutEvidence: entries.length - withEvidence,
    unconfigured: appended.length,
  };

  return {
    columns,
    actors,
    ledger: {
      summary: ledgerSummary(actors.length, ledgerRows.length),
      rows: ledgerRows,
      caption: ledgerCaption(shownRows),
      sync: data === null ? null : syncSentence(data.sync, data.now),
    },
    notes: competenceNotes(data, counts),
    counts,
  };
}
