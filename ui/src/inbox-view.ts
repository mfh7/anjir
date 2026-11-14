// Needs you and Unanswered, derived from the one inbox read (spec R9, R10, R11, R13, R15; AC10, AC11,
// AC12, AC13). Pure: no DOM, no React, no network and no clock of its own, so every browser-checkable
// rule the plan's Task 9 row names is pinned by a node test (plan finding 6). Spec m10 puts the inbox
// derivation — party kinds, waiting age, verdict/block split, hidden counts — in a `.ts` file for
// exactly that reason, and the components below only render what this module returns.
//
// The rules it settles:
//  - the party kind comes from the server (`sender_kind`/`recipient_kind`) and nowhere else: a name the
//    server could not classify shows its name with no kind word, never a guessed one, and a block shows
//    its sender only (R3 adds no requester kind, so the page invents none);
//  - every returned pending verdict and every returned block is listed, separately, so the large wait
//    reading never hides the others (R11);
//  - the wait is the oldest *available* pending `updated_at` against the inbox payload's own `now`, with
//    no pending reading a neutral "0 waiting" and a missing timestamp reading "unknown" (R11), and a
//    verdict queue the ledger could not read (an unmigrated ledger) reading the unknown figure rather
//    than a zero (Task 9 review 1 B1);
//  - the age-hidden count sits beside the newer-overflow count and the two are never added: a show-all
//    read still stops at the inbox cap, so it names "more not shown, the read stops at 20" and never
//    claims a total older population (R11);
//  - an unavailable figure is "…", never a zero, and a superseded selection's figures are unavailable
//    until its answer lands (R9).
import type { InboxOutput } from "./api-types.ts";
import { projectLabel, type StatusData } from "./readability.ts";
import type { RegionKind } from "./region-state.ts";
import { DEFAULT_OLD_DAYS } from "./view-state.ts";

export type PartyKind = "seat" | "session";
const KIND_WORD: Record<PartyKind, "Seat" | "Session"> = { seat: "Seat", session: "Session" };

// One displayed party: its name, the server's kind (or null when the server could not classify it) and
// the kind word, which is null exactly when the kind is. A missing name reads "-", never a party.
export type Party = { name: string; kind: PartyKind | null; word: "Seat" | "Session" | null };

export function party(name: string | null | undefined, kind: string | null | undefined): Party {
  const shown = name === null || name === undefined || name === "" ? "-" : name;
  const k: PartyKind | null = kind === "seat" || kind === "session" ? kind : null;
  return { name: shown, kind: k, word: k === null ? null : KIND_WORD[k] };
}

type VerdictItem = InboxOutput["open_verdicts"]["items"][number];
type MessageItem = InboxOutput["unanswered"]["items"][number];

// R11 "show all returned pending verdicts and blocks separately": the split keeps the returned order of
// each kind, so the ledger's own ordering is the page's ordering.
export function splitVerdicts(items: VerdictItem[]): { pending: VerdictItem[]; blocks: VerdictItem[] } {
  return {
    pending: items.filter((i) => i.kind === "pending"),
    blocks: items.filter((i) => i.kind === "block"),
  };
}

function plural(n: number, word: string): string {
  return n === 1 ? word : `${word}s`;
}

// R11: one age phrase from the supplying payload's `now`, never the browser clock. A missing timestamp
// is "age unknown" rather than an invented age, and a future one is not a negative age.
export function ageText(now: number, at: number | null | undefined): string {
  if (at === null || at === undefined) return "age unknown";
  const s = Math.max(0, Math.round(now - at));
  if (s < 60) return `${s} ${plural(s, "second")} ago`;
  if (s < 3600) return `${Math.floor(s / 60)} ${plural(Math.floor(s / 60), "minute")} ago`;
  if (s < 86400) return `${Math.floor(s / 3600)} ${plural(Math.floor(s / 3600), "hour")} ago`;
  return `${Math.floor(s / 86400)} ${plural(Math.floor(s / 86400), "day")} ago`;
}

// The large reading at the head of the rail (DESIGN.md Signature): a value, its unit, and whether
// anything waits. `waiting` is what decides the amber colour, so a read the page could not make is never
// amber (R9, DESIGN.md "Colour use").
export type WaitingFigure = { value: string; unit: string; waiting: boolean; known: boolean };

const NO_WAIT: WaitingFigure = { value: "0", unit: "waiting", waiting: false, known: true };
const UNKNOWN_WAIT: WaitingFigure = { value: "…", unit: "waiting", waiting: false, known: false };

function waitParts(seconds: number): { value: string; unit: string } {
  if (seconds < 60) return { value: String(seconds), unit: plural(seconds, "second") };
  if (seconds < 3600) {
    const m = Math.floor(seconds / 60);
    return { value: String(m), unit: plural(m, "minute") };
  }
  if (seconds < 86400) {
    const h = Math.floor(seconds / 3600);
    return { value: String(h), unit: plural(h, "hour") };
  }
  const d = Math.floor(seconds / 86400);
  return { value: String(d), unit: plural(d, "day") };
}

// R11: the oldest *available* pending `updated_at` against `inbox.now`. A pending request whose
// timestamp the ledger does not hold still counts as waiting (the request is real), but it cannot age,
// so it never replaces a timestamp the read did hold.
//
// Task 9 review 1 B1: `open_verdicts.not_migrated` means the verdict query raised on a read-only reader of
// an unmigrated ledger, so no pending row was read at all (`anjirlib/core/views.py:190-207`). The reading
// is then unknown — "…", never amber — because "0 waiting" would be a claim about a queue the page never
// read (R9, R11, DESIGN.md Signature).
export function waitingReading(data: InboxOutput | null): WaitingFigure {
  if (data === null) return NO_WAIT;
  if (data.open_verdicts.not_migrated === true) return UNKNOWN_WAIT;
  const pending = data.open_verdicts.items.filter((i) => i.kind === "pending");
  if (pending.length === 0) return NO_WAIT;
  const known = pending.map((i) => i.updated_at).filter((t): t is number => t !== null && t !== undefined);
  if (known.length === 0) return { value: "unknown", unit: "", waiting: true, known: true };
  const oldest = Math.min(...known);
  const parts = waitParts(Math.max(0, Math.round(data.now - oldest)));
  return { value: parts.value, unit: parts.unit, waiting: true, known: true };
}

// Only a current full or successful-empty read may print a figure (R9). A loading, failed, cached or
// halted region, and a selection a view change dated whose answer has not landed, is "…" and never amber
// (Task 9 review 1 m4: the amber is `waiting` alone, and no non-current state sets it).
export function waitingFigure(kind: RegionKind, stale: boolean, data: InboxOutput | null): WaitingFigure {
  if (stale || (kind !== "full" && kind !== "empty")) return UNKNOWN_WAIT;
  return waitingReading(data);
}

// ---- the rows ----

export type VerdictRow = {
  msgId: string;
  // R3.1 Task 12 fix 3 (D5): the project id, so the "Show <project> on the floor" control can look up
  // the room; `project` is the label the page prints.
  projectId: string | null;
  project: string;
  sender: Party;
  // A block shows its sender only: the page renders no requester party, because R3 adds no requester
  // kind and an untyped "requester" would read as a seat.
  recipient: Party | null;
  // R3.1 Task 12 fix 9 (m7): the request's own `updated_at`, so the asked line can be the same oldest
  // request the reading dates. Null when the ledger holds no timestamp.
  updatedAt: number | null;
  age: string;
  body: string | null;
};

export type MessageRow = {
  msgId: string;
  projectId: string | null;
  project: string;
  sender: Party;
  recipient: Party;
  state: string;
  // R3.1 Task 12 fix 3 (D6): the mockup draws a `stale` chip on the rows it applies to, so the row says
  // whether the ledger's own reply state is stale rather than leaving the reader to read one word of the
  // meta line.
  stale: boolean;
  age: string;
  body: string | null;
  // R3.1 Task 13 fix 4 (B2): the same 7-day age rule the server applies, against the payload's own `now`.
  // A row with no readable timestamp is recent, never older.
  older: boolean;
};

// R10/R11: every returned verdict and block, with the one shared project label and the payload's ages.
export function verdictRows(
  data: InboxOutput | null, status: StatusData | null,
): { pending: VerdictRow[]; blocks: VerdictRow[] } {
  if (data === null) return { pending: [], blocks: [] };
  const split = splitVerdicts(data.open_verdicts.items);
  return {
    pending: split.pending.map((i) => ({
      msgId: i.msg_id,
      projectId: i.project_id,
      project: projectLabel(i.project_id, status),
      sender: party(i.sender, i.sender_kind),
      recipient: party(i.recipient, i.recipient_kind),
      updatedAt: i.updated_at ?? null,
      age: ageText(data.now, i.updated_at),
      body: i.body ?? null,
    })),
    blocks: split.blocks.map((i) => ({
      msgId: i.msg_id,
      projectId: i.project_id,
      project: projectLabel(i.project_id, status),
      sender: party(i.sender, i.sender_kind),
      recipient: null,
      // a block carries the time it was opened, not an `updated_at`
      updatedAt: null,
      age: ageText(data.now, i.created_at),
      body: i.body ?? null,
    })),
  };
}

// R3.1 Task 12 fix 9 (m7): the asked line names the same request the reading dates, so it is the pending
// row with the smallest known `updated_at` (the reading's own rule), falling back to the first returned
// row when the ledger holds no timestamp at all. The other rows stay in their returned order.
export function oldestPending(rows: VerdictRow[]): VerdictRow | null {
  if (rows.length === 0) return null;
  let oldest: VerdictRow | null = null;
  for (const row of rows) {
    if (row.updatedAt === null) continue;
    if (oldest === null || (oldest.updatedAt !== null && row.updatedAt < oldest.updatedAt)) oldest = row;
  }
  return oldest ?? rows[0];
}

export function messageRows(data: InboxOutput | null, status: StatusData | null): MessageRow[] {
  if (data === null) return [];
  return data.unanswered.items.map((i: MessageItem) => ({
    msgId: i.msg_id,
    projectId: i.project_id,
    project: projectLabel(i.project_id, status),
    sender: party(i.sender, i.sender_kind),
    recipient: party(i.recipient, i.recipient_kind),
    state: i.state,
    stale: i.state.trim().toLowerCase() === "stale",
    age: ageText(data.now, i.updated_at),
    body: i.body,
    older: isOlder(data.now, i.updated_at),
  }));
}

// R3.1 Task 13 fix 4 (B2): the show-all list and meta split the returned rows by the same strict 7-day
// cutoff the server uses (`views.unanswered_data`), against the payload's `now`. A null timestamp cannot
// age, so it stays in the recent group.
export function isOlder(now: number, at: number | null | undefined): boolean {
  if (at === null || at === undefined) return false;
  return now - at > DEFAULT_OLD_DAYS * 86400;
}

export function messageGroups(
  data: InboxOutput | null, status: StatusData | null,
): { recent: MessageRow[]; older: MessageRow[] } {
  const rows = messageRows(data, status);
  return { recent: rows.filter((r) => !r.older), older: rows.filter((r) => r.older) };
}

// R11: four separate figures. `recent` and `older` split the returned rows by the 7-day age; `hiddenOld`
// is the age-hidden count the server returned, and `more` is the newer overflow past the inbox cap. The
// page never adds them or infers a total from the capped read.
export type UnansweredFigures = { recent: string; older: string; hiddenOld: string; more: string };

export function unansweredFigures(
  kind: RegionKind, stale: boolean, data: InboxOutput | null,
): UnansweredFigures {
  if (stale || data === null || (kind !== "full" && kind !== "empty")) {
    return { recent: "…", older: "…", hiddenOld: "…", more: "…" };
  }
  const older = data.unanswered.items.filter((i) => isOlder(data.now, i.updated_at)).length;
  return {
    recent: String(data.unanswered.items.length - older),
    older: String(older),
    hiddenOld: String(data.unanswered.hidden_old),
    more: String(data.unanswered.more),
  };
}

// R3.1 Task 12 fix 3 (D5): the chip at the head of Needs you (docs/design/r3-1-final.html line 417,
// "1 pending verdict") and the open-blocks note under the asked line (line 423). Both are counts of the
// rows the read returned, so they never disagree with the list beneath them; an unread or superseded
// region prints "…", never a zero (R9), and an unread verdict queue prints "…" as well, because the
// page never read it (Task 9 review 1 B1).
export function needsChip(kind: RegionKind, stale: boolean, data: InboxOutput | null): string {
  if (stale || data === null || (kind !== "full" && kind !== "empty")) return "… pending verdicts";
  if (data.open_verdicts.not_migrated === true) return "… pending verdicts";
  const n = data.open_verdicts.items.filter((i) => i.kind === "pending").length;
  return `${n} pending ${n === 1 ? "verdict" : "verdicts"}`;
}

export const READ_ONLY_NOTE = "This page is read-only; answer from the agent session.";

export function openBlocksCopy(kind: RegionKind, stale: boolean, data: InboxOutput | null): string {
  if (stale || data === null || (kind !== "full" && kind !== "empty")) {
    return `Open blocks: …. ${READ_ONLY_NOTE}`;
  }
  const n = data.open_verdicts.items.filter((i) => i.kind === "block").length;
  return `Open blocks: ${n}. ${READ_ONLY_NOTE}`;
}

// The meta line: the recent count, the age-hidden count beside it, then the newer overflow when there is
// one. A show-all read has already asked for the older rows, so it splits the returned rows by the same
// 7-day age and names the older ones as the group drawn below (docs/design/r3-1-final.html:431,783).
// The filtered read keeps the mockup's "<n> recent, <m> older hidden" line.
export function unansweredMeta(f: UnansweredFigures, showAll: boolean): string {
  let text = showAll
    ? `${f.recent} recent, ${f.older} older counted below`
    : `${f.recent} recent, ${f.hiddenOld} older hidden`;
  if (f.more !== "…" && f.more !== "0") {
    text += showAll
      ? `, ${f.more} more not shown, the read stops at 20`
      : `, ${f.more} more not shown`;
  }
  return text;
}
