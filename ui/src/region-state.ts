// The six-region state model (spec R9, R10, R12, R15; AC10, AC15). Pure: no DOM, no React, no
// network, no clock of its own, so every rule the browser rows of the plan check is pinned by a node
// test (plan finding 6). The spec m10 rule puts it in a `.ts` file for exactly that reason.
//
// What it settles, and why each rule is here rather than in a component:
//  - six regions, each owned by exactly one source (R8's table); a failed source is counted once, in
//    its owning region, and every other region it feeds only annotates its figure as not read;
//  - the failure copy counts *regions*, not sources (spec m1): an inbox failure is Needs you and
//    Unanswered, so it reads "2 of 6 panels failed to read", and all five sources failing read
//    "6 of 6 panels failed to read";
//  - full, loading, successful-empty, error, cached-error and no-token are distinct states, initial
//    loading is not a failure, and an unavailable count is "…", never zero;
//  - Retry routes to the owning source and focuses that region's head (Projects focuses its own nav);
//  - the top line and the one polite announcement never invent a read age or an event cursor.
import type { PanelError, Panels } from "./api.ts";
import type { Panel } from "./scheduler.ts";
import { buildFloor, buildProjects } from "./readability.ts";

export const REGIONS = ["needs", "unanswered", "projects", "floor", "runs", "competence"] as const;
export type Region = (typeof REGIONS)[number];
export const REGION_COUNT = REGIONS.length;

// R9: every region explains a missing or rejected token the same way, with no Retry anywhere. The two
// causes get their own words (review 1 m7): DESIGN.md "Token missing or rejected: every region says why
// nothing loaded", so the page says which of the two happened, and the same one next step either way.
export type NoTokenCause = "missing" | "rejected";

export const NO_TOKEN_COPY = "No token: open the console with anjir ui.";
const NO_TOKEN_COPY_REJECTED = "Token rejected: reopen the console with anjir ui.";

export function noTokenCopy(cause: NoTokenCause): string {
  return cause === "rejected" ? NO_TOKEN_COPY_REJECTED : NO_TOKEN_COPY;
}

// Which of the two the page saw, from the one fact it holds: a token the module still has was rejected
// by the ledger, and a token it never got (an empty or unparseable fragment) is missing. Pure, so the
// choice is pinned by a test rather than inferred inline in the page.
export function haltCauseFor(token: string | null): NoTokenCause {
  return token === null ? "missing" : "rejected";
}

const OWNER: Record<Region, Panel> = {
  needs: "inbox",
  unanswered: "inbox",
  projects: "projectRuns",
  floor: "status",
  runs: "runs",
  competence: "competence",
};

// Every region head is `<region>-head`. Projects' head is visually hidden, so the region's focus
// target is the nav itself: a hidden head cannot show a ring (R9, DESIGN.md States).
const HEAD_ID: Record<Region, string> = {
  needs: "needs-head",
  unanswered: "unanswered-head",
  projects: "projects-head",
  floor: "floor-head",
  runs: "runs-head",
  competence: "competence-head",
};

const FOCUS_ID: Record<Region, string> = {
  needs: "needs-head",
  unanswered: "unanswered-head",
  projects: "projects-nav",
  floor: "floor-head",
  runs: "runs-head",
  competence: "competence-head",
};

const TITLE: Record<Region, string> = {
  needs: "Needs you",
  unanswered: "Unanswered",
  projects: "Projects",
  floor: "Floor",
  runs: "Recent seat runs",
  competence: "Competence",
};

const NOUN: Record<Region, string> = {
  needs: "Needs you",
  unanswered: "Unanswered",
  projects: "the project strip",
  floor: "the floor",
  runs: "Recent seat runs",
  competence: "Competence",
};

const ERR_TITLE: Record<Region, string> = {
  needs: "Could not read Needs you.",
  unanswered: "Could not read Unanswered.",
  projects: "Could not read the project strip.",
  floor: "Could not read the floor.",
  runs: "Could not read Recent seat runs.",
  competence: "Could not read Competence.",
};

const EMPTY: Record<Region, string> = {
  needs: "Nothing waits on your verdict.",
  unanswered: "No unanswered messages. A message stays here until its recipient replies.",
  projects: "No projects. A session or a run places one here.",
  floor: "No rooms. A desk appears when a session reports a project.",
  runs: "No seat runs yet.",
  competence: "No competence evidence yet.",
};

// Consumers of a shared source, and the figure they can no longer show (R9 "identify the failed
// source in consumers"). The owning region never annotates itself, and a consumer never joins the
// failure count.
const ANNOTATION_TEXTS: Partial<Record<Region, Partial<Record<Panel, string[]>>>> = {
  projects: {
    status: ["labels: not read", "live and seated: not read"],
    inbox: ["blocks and pending: not read"],
  },
  // Task 9 fix 1 m3: both inbox regions name a project through the one label map the status read
  // delivers, so a failed status read leaves them showing the fallback key where a label belongs, the same
  // fact Projects already annotates (R10 "label the map as not read when failed", R8's table names "project
  // labels" as a status consumer). The annotation names the labels, not the strip's other status figures,
  // which neither region draws. Like Projects, and unlike the Floor's desk-bound annotation (review 2 n2),
  // it is not gated by the kind: these regions carry the label rule itself, not a line of a desk.
  needs: { status: ["project labels: not read"] },
  unanswered: { status: ["project labels: not read"] },
  runs: { competence: ["actor names: not read"] },
  // Task 8 fix 1 m2: the Floor renders a configured actor's name from the competence read, so while that
  // read is loading or failed a bare actor id would read as an unconfigured one. It says so instead, and
  // never falls back to the status payload's own `actor` field (one source, one rule: R13/DESIGN.md Names).
  // R3.1 Task 12 fix 10 (B3): the Floor also builds its rooms and their pending counts from the inbox read
  // (fix 4, fix 9 B2), so an inbox that did not deliver leaves the room set and those counts unread. It
  // says so rather than printing a zero or an empty claim the read never made.
  floor: {
    competence: ["actor names: not read"],
    inbox: ["pending verdicts: not read"],
  },
};

export type Annotation = { panel: Panel; text: string };

// R12: source order is visual order, so the array is the order the page renders and tabs.
export function regionOwner(region: Region): Panel {
  return OWNER[region];
}

export function regionErrorTitle(region: Region): string {
  return ERR_TITLE[region];
}

export function regionName(region: Region): string {
  return TITLE[region];
}

export function emptyCopy(region: Region): string {
  return EMPTY[region];
}

export function loadingCopy(region: Region): string {
  return `Loading ${NOUN[region]} from the ledger.`;
}

// The shared sources a region reads besides its own (R8's table: Projects reads status and inbox
// figures, Recent seat runs reads the competence actor names).
export function regionAnnotations(region: Region): Panel[] {
  return Object.keys(ANNOTATION_TEXTS[region] ?? {}).sort() as Panel[];
}

// R9: a consumer annotates its figure when the shared read did not deliver. For every consumer but the
// Floor that is the read's failure; the Floor (Task 8 fix 1 m2) draws configured actor names from
// Competence, so a read that has not succeeded — still loading, or failed — is the same missing fact and
// is annotated the same way. It is never counted as a failure (the owning region carries that).
// R3.1 Task 12 fix 10 (B3): the Floor's inbox consumer is the same rule. A read with no data has not
// delivered the pending verdicts the rooms and their counts depend on, and a `not_migrated` read did not
// deliver its verdict half either, so both are unread.
// R3.1 Task 13 fix 15: Projects builds its cells from that same inbox read, so a `not_migrated` verdict
// read leaves it saying "blocks and pending: not read" too. A read that has merely not landed yet stays
// unannotated there: the strip is loading and shows no blocks or pending figure to qualify.
function notRead(region: Region, panel: Panel, panels: Panels): boolean {
  if (panels[panel].error !== null) return true;
  if (region === "projects" && panel === "inbox") {
    return panels[panel].data?.open_verdicts.not_migrated === true;
  }
  if (region !== "floor") return false;
  if (panel === "competence") return panels[panel].data === null;
  if (panel === "inbox") {
    const data = panels[panel].data;
    return data === null || data.open_verdicts.not_migrated === true;
  }
  return false;
}

function annotationsFor(region: Region, panels: Panels): Annotation[] {
  const out: Annotation[] = [];
  for (const panel of regionAnnotations(region)) {
    if (!notRead(region, panel, panels)) continue;
    for (const text of ANNOTATION_TEXTS[region]?.[panel] ?? []) out.push({ panel, text });
  }
  return out;
}

// Task 8 review 2 n2: the Floor's "actor names: not read" qualifies the actor line of a desk, so it
// belongs only to a Floor that draws desks — a `full` read, or a `cached` read kept under an error. A
// loading Floor, a failure with no data and an empty Floor draw no desk, so there is no actor line for
// the annotation to qualify and it would be a claim about a body that is not on the page. Every other
// region's annotation qualifies a figure or a name its body always carries, so those keep their Task 7
// rule. R3.1 Task 12 fix 10 (B3): the inbox annotation qualifies the room set and the pending counts,
// which a successful empty Floor also claims, so it is drawn for every kind that has a read (full,
// cached and empty) and withheld only where the body has no read to qualify.
function annotationsForKind(region: Region, panels: Panels, kind: RegionKind): Annotation[] {
  const all = annotationsFor(region, panels);
  if (region !== "floor") return all;
  const hasRead = kind === "full" || kind === "cached" || kind === "empty";
  return all.filter((a) => (a.panel === "competence" ? kind === "full" || kind === "cached" : hasRead));
}

export type RegionKind = "full" | "loading" | "empty" | "error" | "cached" | "no-token";

export type RegionState = {
  region: Region;
  kind: RegionKind;
  failed: boolean;
  error: PanelError | null;
  completedAt: number | null;
  annotations: Annotation[];
  // The token copy for a halted page, and null everywhere else (review 1 m7).
  noToken: string | null;
  // True while a view change has dated this region's source and its answer has not landed: the shown
  // rows and counts are still the previous selection's (review 1 m5, review 2 N2), so the region stays
  // `full` and its hidden count reads "…".
  stale: boolean;
};

// A halted page carries the copy for the cause it saw; `true` (a caller that only knows "halted")
// reads as the missing token, which is the page's own first-load outcome when the fragment is empty.
function noTokenCause(halted: boolean | NoTokenCause): NoTokenCause {
  return halted === "rejected" ? "rejected" : "missing";
}
// The non-owner reads a region's empty claim depends on (review 1 m1): Projects' labels and its live
// and seated figures come from the status read, so an unread status can make the strip neither an
// empty success nor a loading one that already has its own answer. R3.1 Task 12 fix 10 (B3): the Floor's
// room set and pending counts come from the inbox read, so the same rule applies there — while that read
// has no data and no error the region is loading, and when it failed the region is full with the
// annotation instead of the empty claim. R3.1 Task 13 fix 1: Projects builds its cells from the inbox and
// projectRuns reads as well (`buildProjects`), so its empty claim waits on all three the same way (review
// 3 n4), and a `not_migrated` verdict read is unread for Projects and for the Floor too, exactly as it is
// for Needs you (review 3 n3, Task 13 fix 15). Exported so the pure rule, including the branches
// `regionState` cannot reach behind its own-source error check, is pinned by a test.
export function emptyBlocker(region: Region, panels: Panels): "loading" | "failed" | null {
  if (region === "projects") {
    if (panels.status.error !== null || panels.inbox.error !== null || panels.projectRuns.error !== null) {
      return "failed";
    }
    if (panels.status.data === null || panels.inbox.data === null || panels.projectRuns.data === null) {
      return "loading";
    }
    if (panels.inbox.data?.open_verdicts.not_migrated === true) return "failed";
    return null;
  }
  if (region === "floor") {
    if (panels.inbox.error !== null) return "failed";
    if (panels.inbox.data === null) return "loading";
    if (panels.inbox.data?.open_verdicts.not_migrated === true) return "failed";
    return null;
  }
  return null;
}

// Task 9 review 1 B1: a verdict read the ledger could not make (an unmigrated ledger, see
// `anjirlib/core/views.py:190-207`) returned no pending row because none could be read, so the region has
// no empty claim to make. It is neither empty nor loading nor failed: it is a full read of a queue whose
// verdict half is missing, and the panel prints the notice that says so in place of the empty copy.
function verdictsUnread(panels: Panels): boolean {
  return panels.inbox.data?.open_verdicts.not_migrated === true;
}

function isEmpty(region: Region, panels: Panels): boolean {
  switch (region) {
    case "needs":
      if (verdictsUnread(panels)) return false;
      return (panels.inbox.data?.open_verdicts.items.length ?? 0) === 0;
    case "unanswered": {
      const u = panels.inbox.data?.unanswered;
      return u === undefined ? true : u.items.length === 0 && u.more === 0;
    }
    case "projects":
      // R10/Task 8: a project is a strip cell when the label map, a returned session, a visible verdict
      // or the newest-200 run names it, so the empty claim is the derivation's own answer rather than a
      // second rule that can disagree with it (spec m10: the derivation is node-tested).
      return buildProjects(panels.status.data, panels.inbox.data, panels.projectRuns.data).length === 0;
    case "floor":
      // Task 8: a room exists for a returned session, for per-project hidden-session evidence or for a
      // project holding a pending verdict (fix 9 B2), never for a bare map entry, so an all-hidden Floor
      // is full (it keeps its labelled rooms and counts) and the region state agrees with the body.
      return buildFloor(panels.status.data, panels.competence.data?.actors ?? null, panels.inbox.data).rooms.length === 0;
    case "runs":
      return (panels.runs.data?.runs.length ?? 0) === 0;
    case "competence":
      return (panels.competence.data?.rows.length ?? 0) === 0;
  }
}

// The one state query every region and the top line read. `halted` is the module's no-token halt: it
// overrides every per-source state, because a halted page can never answer again. `retrying` holds the
// sources the operator just asked to read again: the region shows its loading state from the click, and
// its previous error is not counted while that read is on its way (R9 "Retry … shows its loading
// state"; a loading region is not a failure). `dated` holds the sources a view change superseded and
// whose answer has not landed: the last read stays shown, and `stale` says its figures belong to the
// previous selection (review 1 m5).
export function regionState(
  region: Region, panels: Panels, halted: boolean | NoTokenCause, retrying?: ReadonlySet<Panel>,
  dated?: ReadonlySet<Panel>,
): RegionState {
  const own = panels[regionOwner(region)];
  const base = {
    region, completedAt: own.completedAt, annotations: [] as Annotation[], noToken: null, stale: false,
  };
  if (halted !== false) {
    return { ...base, kind: "no-token", failed: false, error: null, completedAt: null, noToken: noTokenCopy(noTokenCause(halted)) };
  }
  if (retrying !== undefined && retrying.has(regionOwner(region))) {
    return { ...base, kind: "loading", failed: false, error: null, completedAt: own.completedAt };
  }
  const annotations = annotationsFor(region, panels);
  // The Floor's own annotation is gated by its kind (Task 8 review 2 n2); every other region's is not.
  const drawn = (kind: RegionKind): Annotation[] => annotationsForKind(region, panels, kind);
  // A view change dated this source and its answer has not landed (the mark ends on the landing, in
  // `dropLanded`): what the region shows is the previous selection's read, so its counts are not
  // current figures. The mark's presence, not the source's `loading`, is the test: the refetch starts
  // in a later `setTimeout`, so between the toggle and the read the source is not loading yet while its
  // count is already the old selection's (review 2 N2).
  const stale = dated?.has(regionOwner(region)) === true;
  if (own.error !== null) {
    // A cached failure keeps the last good read: it is shown as a last read plus the error, never as
    // a current success (R9).
    const kind: RegionKind = own.data === null ? "error" : "cached";
    return {
      ...base, annotations: drawn(kind), stale,
      kind,
      failed: true,
      error: own.error,
    };
  }
  if (own.data === null) {
    return { ...base, annotations: drawn("loading"), kind: "loading", failed: false, error: null };
  }
  if (isEmpty(region, panels)) {
    // An empty claim needs its own read and the non-owner reads behind it (review 1 m1). Projects
    // waits for the status labels and the Floor for the inbox's pending verdicts: while that read is
    // pending the region is loading, and when it has failed the region shows its own figure with its
    // annotations and no empty claim.
    const blocker = emptyBlocker(region, panels);
    if (blocker === "loading") {
      return { ...base, annotations: drawn("loading"), kind: "loading", failed: false, error: null };
    }
    const kind: RegionKind = blocker === "failed" ? "full" : "empty";
    return {
      ...base, annotations: drawn(kind), stale,
      kind,
      failed: false,
      error: null,
    };
  }
  return { ...base, annotations: drawn("full"), stale, kind: "full", failed: false, error: null };
}

// The regions in error, in source order. A shared source therefore appears as many times as it owns
// regions (spec m1), and a consumer annotation never appears at all.
export function failedRegions(panels: Panels, retrying?: ReadonlySet<Panel>): Region[] {
  return REGIONS.filter((r) => regionState(r, panels, false, retrying).failed);
}

export function failedRegionCount(panels: Panels, retrying?: ReadonlySet<Panel>): number {
  return failedRegions(panels, retrying).length;
}

export function failureCopy(failed: number): string {
  return failed <= 0 ? "" : `${failed} of ${REGION_COUNT} panels failed to read`;
}

export function focusTargetId(region: Region): string {
  return FOCUS_ID[region];
}

export function regionHeadId(region: Region): string {
  return HEAD_ID[region];
}

export function retrySource(region: Region): Panel {
  return OWNER[region];
}

// The two filters are disabled while their region has no current full read, and enabled on a
// successful empty read: a hidden-only region must not trap the operator with every row hidden (R9).
export function filtersEnabled(kind: RegionKind): boolean {
  return kind === "full" || kind === "empty";
}

// An unavailable count is "…", never zero; only a successful read may print a number (R9). A figure
// from a view change whose refetch is still in flight is the previous selection's, so it is "…" too
// (review 1 m5).
export function hiddenCount(kind: RegionKind, count: number, stale = false): string {
  if (stale) return "…";
  return kind === "full" || kind === "empty" ? String(count) : "…";
}

// R3.1 Task 12 fix 3 (D1): the top panel's second line, the mockup's "Hidden by the 7-day cutoff: 14 dead
// sessions, 31 unanswered messages." (docs/design/r3-1-final.html line 404). The two figures are the ones
// the toggles carry (`hiddenCount`), so the line and the toggles can never disagree; a pressed toggle has
// already asked for the rows, so its side counts 0 hidden; a figure the page could not read says so in
// words rather than printing "…" as if it were a count. Fix 9 m4: a failed, cached, no-token or stale
// read is not one that is still on its way, so the copy says only "count unavailable".
export function filterNote(dead: string, deadShown: boolean, old: string, oldShown: boolean): string {
  const part = (figure: string, word: string, shown: boolean): string => {
    if (figure === "…") return `${word}: count unavailable`;
    const n = shown ? 0 : Number(figure);
    return `${Number.isFinite(n) ? n : figure} ${word}`;
  };
  return `Hidden by the 7-day cutoff: ${part(dead, "dead sessions", deadShown)}, ${part(old, "unanswered messages", oldShown)}.`;
}

// R11: the auto-hidden dead-session count is always its own visible figure, never added to the age
// total, and never a zero the page did not read (review 1 m4).
// R3.1 Task 12 fix 4 (D3): the Floor's two footer lines, as the mockup draws them (docs/design/r3-1-final.html
// lines 542-545) with the page's real figures. The first names the age-hidden dead sessions the 7-day
// cutoff keeps out of the desks; the second names the old auto sessions the ledger read leaves out and the
// 7-day filter does not bring back. An unread or stale figure is "…", never a zero (R9, R11).
export function floorHiddenCopy(kind: RegionKind, totalHidden: number): string {
  return `Also hidden: ${hiddenCount(kind, totalHidden)} dead sessions the 7-day cutoff keeps out of the desks.`;
}

export function floorAutoCopy(kind: RegionKind, hiddenAuto: number | null): string {
  const figure = hiddenAuto === null ? "…" : hiddenCount(kind, hiddenAuto);
  return `The ledger read also leaves out ${figure} old auto sessions; the 7-day filter does not bring them back.`;
}

const OPERATION_LABEL: Record<Panel, string> = {
  status: "POST /v1/status",
  inbox: "POST /v1/inbox",
  runs: "POST /v1/runs",
  projectRuns: "POST /v1/runs (limit 200)",
  competence: "GET /v1/competence",
};

function seconds(ms: number): number {
  return Math.max(0, Math.round(ms / 1000));
}

// R9: name the operation, the actual elapsed time or the real timeout constant, and the next step.
// The timeout copy derives from the error's own `timeoutMs` (TIMEOUT_MS), never the mockup's 10 s.
export function errorDetail(error: PanelError): string {
  const op = OPERATION_LABEL[error.operation];
  if (error.kind === "timeout") {
    return `${op} did not answer within the ${seconds(error.timeoutMs)} s timeout. Retry reads this region again.`;
  }
  const why = error.message === undefined || error.message === "" ? "the request was refused" : error.message;
  return `${op} answered after ${seconds(error.elapsedMs)} s: ${why}. Retry reads this region again.`;
}

export function readAge(now: number, at: number): string {
  const s = Math.max(0, Math.round((now - at) / 1000));
  if (s < 60) return `${s} s`;
  if (s < 3600) return `${Math.floor(s / 60)} m`;
  if (s < 86400) return `${Math.floor(s / 3600)} h`;
  return `${Math.floor(s / 86400)} d`;
}

export function cachedCopy(now: number, completedAt: number): string {
  return `Last read ${readAge(now, completedAt)} ago.`;
}

export type TopLineInput = {
  connected: boolean;
  eventsMaxId: number | null;
  readAt: number | null;
  now: number;
  failed: number;
  // How many of the six regions have a completed read; the rest are still waiting for the ledger.
  read?: number;
};

// The regions that have ever had a completed read, counted as regions (so Needs you and Unanswered
// count separately, as the failure copy does) rather than as the four distinct sources behind them.
export function regionsRead(panels: Panels): number {
  return REGIONS.filter((r) => panels[regionOwner(r)].completedAt !== null).length;
}

// The top line (R9, DESIGN.md States): the connection and the completed read, then how many regions
// failed, then how many are still waiting. No invented read age, no invented event number, and all
// six failed means there is no read to date. That last rule lives here rather than in a caller, so
// every consumer of the top line shares it (review 1 B2).
export function topLine(t: TopLineInput): string {
  // Nothing has answered yet: there is no connection or snapshot to name, only the wait (initial
  // loading is not a failure, R9).
  if ((t.read ?? REGION_COUNT) === 0 && t.failed === 0) return "Waiting for the ledger.";
  let line = t.connected ? "Live" : "Last snapshot";
  if (t.eventsMaxId !== null) line += ` at event ${t.eventsMaxId}`;
  // With every region failed the page holds no current read, so the age of whatever read it once had
  // is not a fact about the page any more (DESIGN.md States: "read 12 s ago" goes).
  const allFailed = t.failed >= REGION_COUNT;
  if (t.readAt !== null && !allFailed) line += `, read ${readAge(t.now, t.readAt)} ago`;
  const failed = failureCopy(t.failed);
  if (failed !== "") line += `; ${failed}`;
  // The "still waiting" clause is the loading page's own sentence (DESIGN.md States, the timeout copy);
  // once a region has failed the failure clause already says what is wrong, so the two never stack.
  const read = t.read ?? REGION_COUNT;
  if (t.failed === 0 && read < REGION_COUNT) {
    line += `; ${read} of ${REGION_COUNT} panels read; the rest wait for the ledger`;
  }
  return line;
}

// The disconnected banner (R9, DESIGN.md States): the stream was lost, which event the snapshot holds
// when the ledger gave one, and the live retry countdown the feed reported, never a fixed literal. It
// states no read age of its own and no loss time the ledger did not give.
export function bannerText(
  global: { kind: "ok" } | { kind: "no-token" } | { kind: "disconnected"; retryInS: number },
  eventsMaxId: number | null = null,
): string {
  // No token is not a connection banner: every region already carries the reopen instruction, and the
  // one live region announces it once, so a second copy in the banner would say it twice (R9).
  if (global.kind === "no-token" || global.kind === "ok") return "";
  const held = eventsMaxId === null ? "The stream was lost" : `The stream was lost, the snapshot holds event ${eventsMaxId}`;
  return `${held}; the page reconnects in ${global.retryInS} s.`;
}

// The newest completed read across the five sources, or null when nothing has ever answered.
export function latestReadAt(panels: Panels): number | null {
  let newest: number | null = null;
  for (const panel of Object.keys(panels) as Panel[]) {
    const at = panels[panel].completedAt;
    if (at !== null && (newest === null || at > newest)) newest = at;
  }
  return newest;
}

export type Announcement = {
  global: { kind: "ok" } | { kind: "no-token" } | { kind: "disconnected"; retryInS: number };
  panels: Panels;
  halted: boolean | NoTokenCause;
  eventsMaxId: number | null;
  // No clock: the announcement is state only (review 1 B2), so no read age can make it re-announce every
  // second. The caller holds the clock for the visible top line and does not hand it over (review 2 N3).
  retrying?: ReadonlySet<Panel>;
};

// One polite live region (R9): the top line and the banner, said once, as state only. It carries the
// connection or the held event, the failure count, the waiting count and the banner, and never a read
// age: an age that changes every second would make a screen reader announce the whole page every
// second with nothing having changed (review 1 B2). Region boxes and the banner are not live regions
// themselves, so a failure is announced exactly once.
export function announcement(a: Announcement): string {
  if (a.halted !== false) return noTokenCopy(noTokenCause(a.halted));
  const line = topLine({
    connected: a.global.kind !== "disconnected",
    eventsMaxId: a.eventsMaxId,
    readAt: null, // no read age: the one live region announces state, not a ticking figure
    now: 0,
    failed: failedRegionCount(a.panels, a.retrying),
    read: regionsRead(a.panels),
  });
  const banner = bannerText(a.global, a.eventsMaxId);
  return banner === "" ? line : `${line}. ${banner}`;
}

// R12: the rail sticks only when the page measured it to fit the viewport, so no part is out of
// reach. The strict comparison keeps a rail exactly as tall as the window scrolling instead of
// sticking with nothing to reveal.
export function railFits(railHeight: number, viewportHeight: number): boolean {
  return railHeight < viewportHeight;
}

// R15/DESIGN.md: a strip cell or "show on the floor" control opens its room only when the Floor is
// full; otherwise it moves focus to the Floor head so a control never lands on a hidden room.
export function roomFocusPlan(floorKind: RegionKind, roomExists: boolean): "room" | "floor" {
  return floorKind === "full" && roomExists ? "room" : "floor";
}

// ---- focus behaviour (R9, R15; DESIGN.md Controls) ----
//
// One focus path for the whole page: `main` for the skip control, a region's head (or, for Projects,
// its nav) for a Retry or a jump, and a room or the Floor head for a strip cell. These live in a `.ts`
// module (spec m10) so a node test can drive them, and every lookup is guarded: with no document they
// report "not found" instead of throwing, which is what lets the room control fall back.
export const MAIN_ID = "main";

function doc(): Document | null {
  if (typeof document === "undefined" || document.getElementById === undefined) return null;
  return document;
}

export function focusElement(id: string): boolean {
  const d = doc();
  if (d === null) return false;
  const el = d.getElementById(id);
  if (el === null) return false;
  el.scrollIntoView({ block: "start" });
  el.focus();
  return true;
}

export function focusMain(): void {
  focusElement(MAIN_ID);
}

export function focusRegion(region: Region): void {
  focusElement(FOCUS_ID[region]);
}

// A room control's destination container (R15): the room's `details` only when the Floor is full and
// holds it, otherwise the Floor head. The element inside that container which takes focus is the room's
// `summary` (Task 7 review 1 m2, `openRoomAndFocus`), not the details itself.
export function focusDestinationId(plan: "room" | "floor", roomId: string | null): string {
  return plan === "room" && roomId !== null ? roomId : FOCUS_ID.floor;
}

// A room is a native `details` whose summary takes focus, and its body is hidden until it is open:
// focusing the summary of a closed room would land on a control that reveals nothing (Task 7 review 1
// m2). The three steps therefore have one order — open, then scroll, then focus — and
// `openRoomAndFocus` is the only place that order is written.
export type RoomElement = { open: boolean };
export type RoomSummary = { scrollIntoView: (options?: ScrollIntoViewOptions) => void; focus: () => void };

// R3.1 Task 12 fix 4 (D3): a room may sit inside the Floor's collapsed aggregate room, so opening it alone
// would reveal nothing. Every ancestor `details` is opened first, outermost included, before the room's own
// summary is scrolled to and focused. The walk is guarded, so a plain object without a parent still works.
type Openable = { open: boolean; parentElement?: Openable | null; tagName?: string };

function openAncestors(el: Openable): void {
  let node = el.parentElement ?? null;
  while (node !== null) {
    if (node.tagName === "DETAILS") node.open = true;
    node = node.parentElement ?? null;
  }
}

export function openRoomAndFocus(room: RoomElement, summary: RoomSummary): void {
  room.open = true;
  openAncestors(room as Openable);
  summary.scrollIntoView({ block: "start" });
  summary.focus();
}

// A room's own elements, or null when the page has no such room (a control then falls back).
function roomSummary(roomId: string): { room: RoomElement; summary: RoomSummary } | null {
  const d = doc();
  if (d === null) return null;
  const el = d.getElementById(roomId) as (RoomElement & { querySelector?: (sel: string) => unknown }) | null;
  if (el === null || el.querySelector === undefined) return null;
  const summary = el.querySelector("summary") as RoomSummary | null;
  return summary === null ? null : { room: el, summary };
}

// Apply the destination; a room that is not on the page falls back to the Floor head, so a control
// never lands nowhere. With a room it opens the room first (review 1 m2), then scrolls and focuses that
// room's summary.
export function focusRoomOrFloor(plan: "room" | "floor", roomId: string | null): void {
  const destination = focusDestinationId(plan, roomId);
  const found = destination === FOCUS_ID.floor ? null : roomSummary(destination);
  if (found === null) {
    // the Floor head, or a room that is not on the page (it went away between render and click)
    focusRegion("floor");
    return;
  }
  openRoomAndFocus(found.room, found.summary);
}

// Retry: read the region's owning source again (which refreshes its shared consumers too), then move
// focus to the head of the region that asked. The source is injected so a node test can pin the
// routing without a scheduler.
export function retryRegion(region: Region, retry: (panel: Panel) => void): Panel {
  const panel = retrySource(region);
  retry(panel);
  focusRegion(region);
  return panel;
}
