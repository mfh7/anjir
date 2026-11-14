// Projects strip fit and aggregate (R3.1 Task 12 fix 3, diff row D2). Pure: no DOM, no React and no
// clock of its own, so a node test pins the two rules that decide the strip's one row.
//
// The mockup (docs/design/r3-1-final.html, lines 456-486) draws the strip as one row of seam-cut cells
// and closes the row with one aggregate cell naming the projects the row has no space for. This module
// settles:
//  - the order: a project waiting on a person (a pending verdict or an open block) first, then the most
//    live sessions, then the newest run, then the label (the brief's D2 Target);
//  - the fit: how many cells the strip's own width holds, and the aggregate cell for the rest, whose
//    figures are the sums of the hidden projects and whose names line names the first two of them.
import type { LatestRun, ProjectCell } from "./readability.ts";

// The strip's cells take `flex: 1 1 9rem` (app.css), and the mockup's cell content (the two-column
// `live/seated/blocks/pending` grid with its label words whole) needs 10rem before a word would break:
// at a 957px strip that is five cells of about 191px, as the mockup draws (R3.1 Task 12 fix 5). The
// constant is shared with the CSS rule's `min-width` and pinned by a test.
export const STRIP_CELL_REM = 10;

export type StripAggregate = {
  kind: "aggregate";
  count: number;
  // "5 more projects"
  label: string;
  // "brain-poc, ship and 3 others"
  names: string;
  live: number | null;
  seated: number | null;
  blocks: number | null;
  pending: number | null;
  // the newest run among the hidden projects, and its time (the cell's own latest line)
  latest: LatestRun;
  latestAt: number | null;
  projectIds: string[];
};

export type StripLayout = { visible: ProjectCell[]; aggregate: StripAggregate | null };

function cmp(a: string, b: string): number {
  return a < b ? -1 : a > b ? 1 : 0;
}

function desc(a: number, b: number): number {
  return a === b ? 0 : a > b ? -1 : 1;
}

// "pending verdict or open block first, then live sessions descending, then newest run, then label"
// (the brief's D2 Target). A figure the page did not read is null: it never claims a wait, and it sorts
// after a known number, never as a zero.
export function stripOrder(cells: ProjectCell[]): ProjectCell[] {
  const waiting = (c: ProjectCell): number => ((c.pending ?? 0) > 0 || (c.blocks ?? 0) > 0 ? 0 : 1);
  const live = (c: ProjectCell): number => c.live ?? -1;
  const at = (c: ProjectCell): number => c.latestAt ?? Number.NEGATIVE_INFINITY;
  return [...cells].sort((a, b) =>
    waiting(a) - waiting(b)
    || desc(live(a), live(b))
    || desc(at(a), at(b))
    || cmp(a.label, b.label)
    || cmp(a.projectId, b.projectId));
}

// How many cells fit the strip's own width in one row. `remPx` is the root font size, so a text-size
// change moves the count with the CSS (the cells are sized in rem). A width that cannot be measured
// yields 0, which `fitStrip` reads as "not measured yet".
export function stripCapacity(stripWidth: number, remPx: number): number {
  const cell = STRIP_CELL_REM * remPx;
  if (!(stripWidth > 0) || !(cell > 0)) return 0;
  return Math.floor(stripWidth / cell + 1e-6);
}

function sum(hidden: ProjectCell[], pick: (c: ProjectCell) => number | null): number | null {
  let total = 0;
  for (const c of hidden) {
    const v = pick(c);
    // a sum with one unread part is not a figure the page read: it is "…", never a partial total
    if (v === null) return null;
    total += v;
  }
  return total;
}

// "brain-poc, ship and 3 others": the first two hidden labels, then how many are left out. Two hidden
// projects read "a and b", one reads "a".
export function aggregateNames(labels: string[]): string {
  if (labels.length === 0) return "";
  if (labels.length === 1) return labels[0];
  if (labels.length === 2) return `${labels[0]} and ${labels[1]}`;
  const others = labels.length - 2;
  return `${labels[0]}, ${labels[1]} and ${others} ${others === 1 ? "other" : "others"}`;
}

// R3.1 Task 12 fix 7: the names line's line-break opportunities. At 1920 px light the aggregate cell's
// names line broke inside "request" of "man.offboarding.request", because `overflow-wrap: anywhere` offers a
// break between every two characters. Fix 8 moved the splitter to the one shared `labelPieces`
// (`./label-breaks.ts`), which the aggregate names line, the strip cell title, the Floor room title, Needs
// you and the runs project line all render through `<LabelText>`; this module keeps the strip's own rules.

function newest(hidden: ProjectCell[]): ProjectCell {
  let best = hidden[0];
  for (const c of hidden) {
    if ((c.latestAt ?? Number.NEGATIVE_INFINITY) > (best.latestAt ?? Number.NEGATIVE_INFINITY)) best = c;
  }
  return best;
}

// The aggregate cell's figures: the sums of the hidden projects (each figure is "…" when any part of it
// was not read), the names line, and the newest run among them.
export function aggregateOf(hidden: ProjectCell[]): StripAggregate {
  const n = hidden.length;
  const top = newest(hidden);
  return {
    kind: "aggregate",
    count: n,
    label: `${n} more ${n === 1 ? "project" : "projects"}`,
    names: aggregateNames(hidden.map((c) => c.label)),
    live: sum(hidden, (c) => c.live),
    seated: sum(hidden, (c) => c.seated),
    blocks: sum(hidden, (c) => c.blocks),
    pending: sum(hidden, (c) => c.pending),
    latest: top.latest,
    latestAt: top.latestAt,
    projectIds: hidden.map((c) => c.projectId),
  };
}

// The one row: the ordered cells that fit, then the aggregate for the rest. `capacity` is the count
// `stripCapacity` measured; 0 means "not measured yet", which draws no cell at all. An unmeasured strip
// must never show every cell in one row (R3.1 Task 12 fix 4), and it must not invent an aggregate for a
// fit it has not measured either.
export function fitStrip(cells: ProjectCell[], capacity: number): StripLayout {
  const ordered = stripOrder(cells);
  if (!(capacity > 0)) return { visible: [], aggregate: null };
  if (ordered.length <= capacity) return { visible: ordered, aggregate: null };
  const keep = Math.max(0, Math.floor(capacity) - 1);
  const visible = ordered.slice(0, keep);
  return { visible, aggregate: aggregateOf(ordered.slice(keep)) };
}
