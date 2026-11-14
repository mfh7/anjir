// Projects and Floor view model (spec R10, R11, R12, R13, R15; AC11, AC12, AC13). Pure: no DOM, no React,
// no network and no clock of its own, so every browser-checkable rule the plan's Task 8 row names is
// pinned by a node test (plan finding 6). Spec m10 puts it in a `.ts` file for exactly that reason.
//
// The one rule everything here shares: a project has exactly one label, and that label comes from the
// status read's `projects` map. When the map is missing (status failed or not read yet) or has no entry
// for an id, the page falls back to the same display key the server uses (`project_key`: twelve
// characters for a lowercase 40-hex SHA, the whole explicit id otherwise). No name map, no raw path.
//
// What the two regions derive:
//  - the strip: one cell per project the page can name, from the map plus the ids a successful visible
//    inbox/runs read names. Null-project verdicts and runs are deliberately not cells (they are the Floor's
//    "No project" room); live/seated/blocks/pending are four independent figures, and an unread source is
//    "not read", never 0;
//  - the latest run per project: the first row of the independent newest-200 read (refused before running
//    before verdict/exit), and "no run in the latest 200" for a project that read does not cover;
//  - the Floor: one room per project that has returned sessions, per-project hidden-session evidence,
//    or a pending verdict that waits on a person, never for a bare map entry. The null project is one
//    "No project" room; the auto-hidden count is its own figure and is never allocated to a room.

// see: `runResult` (`run-result.ts`) is the one result rule the strip and the Runs panel share.
import { runResult } from "./run-result.ts";

// ---- the shared display rule (R10) ----

const SHA40 = /^[0-9a-f]{40}$/;

// R10: the display key for a project id: twelve characters only for a lowercase 40-hex SHA, the whole
// explicit id otherwise. Null and empty have no key (the caller says "No project" in words).
export function projectKey(projectId: string | null | undefined): string {
  if (projectId === null || projectId === undefined || projectId === "") return "";
  return SHA40.test(projectId) ? projectId.slice(0, 12) : projectId;
}

// The parts of a status/inbox/runs read this model reads. Declared structurally so a test can hand a
// small object, and so a later panel reuses the model without importing the generated types.
export type StatusData = {
  now: number;
  projects: { project_id: string; label: string }[];
  sessions: SessionLike[];
  hidden_dead_auto: number;
  hidden_dead_old: { project_id: string | null; count: number }[];
};

export type SessionLike = {
  name: string;
  seat: string | null;
  actor: string | null;
  actor_id: string | null;
  harness?: string;
  alive: string;
  model: string | null;
  project_id: string | null;
  last_seen: number | null;
};

export type InboxData = {
  // Task 9 review 2 n3 (Task 10): `not_migrated` is the read's own fact, so the strip's pending figure
  // follows it and an unread verdict queue is never counted as a pending row.
  open_verdicts: { items: { project_id: string | null; kind: "block" | "pending" }[]; not_migrated?: boolean };
};

export type RunRow = {
  id: string;
  phase: string;
  project_id: string | null;
  kind: string | null;
  started_at?: number | null;
  ended_at: number | null;
  exit_code: number | null;
  verdict: string | null;
  verdict_line: string | null;
  override_reason: string | null;
};

export type RunsData = { runs: RunRow[] };

export type ActorLike = { id: string; name: string };

// The label map the status read returns, as a lookup. A null status has no map at all.
export function projectLabels(status: StatusData | null): Map<string, string> {
  const map = new Map<string, string>();
  if (status === null) return map;
  for (const p of status.projects) {
    if (p.project_id !== null && p.project_id !== "" && p.label !== "") map.set(p.project_id, p.label);
  }
  return map;
}

// R10: the one label for a project id. The null project is "No project"; an id the map does not hold
// (or a map the page never read) falls back to the same display key the server's `project_key` uses.
export function projectLabel(projectId: string | null, status: StatusData | null): string {
  if (projectId === null || projectId === "") return "No project";
  const label = projectLabels(status).get(projectId);
  return label === undefined ? projectKey(projectId) : label;
}

// ---- the strip (R10, AC11) ----

export type LatestRun =
  | { kind: "refused"; runId: string; phase: string; reason: string }
  | { kind: "running"; runId: string; phase: string }
  | { kind: "result"; runId: string; phase: string; text: string }
  | { kind: "absent" }
  | { kind: "not-read" };

export type ProjectCell = {
  projectId: string;
  key: string;
  label: string;
  live: number | null;
  seated: number | null;
  // R10: a seat held by a session that is not live is still a seat, and the page says so.
  seatedNotLive: number | null;
  blocks: number | null;
  pending: number | null;
  latest: LatestRun;
  // R3.1 Task 12 fix 3 (D2): the newest run's own time, so the strip can order by "newest run" (the
  // runs read arrives newest first, so the first matching row is the newest). Null when the project has
  // no run in that read, or the read is missing.
  latestAt: number | null;
};

// R10: the latest run for one project from the independent newest-200 result. The rows arrive newest
// first, so the first match wins. The result itself is the Runs panel's own rule (`runResult`,
// `run-result.ts`), so the two page parts cannot disagree about one ledger row: a refusal keeps its own
// reason (from `verdict_line` or `override_reason`), an unfinished row reads "running", and a ledger
// verdict `none` is absent, so the strip prints the exit code where the Runs chip does (review 1
// finding 2).
export function latestRun(runs: RunsData | null, projectId: string): LatestRun {
  if (runs === null) return { kind: "not-read" };
  const row = runs.runs.find((r) => r.project_id === projectId);
  if (row === undefined) return { kind: "absent" };
  const result = runResult(row);
  switch (result.kind) {
    case "refused":
      return { kind: "refused", runId: row.id, phase: row.phase, reason: result.reason ?? "" };
    case "running":
      return { kind: "running", runId: row.id, phase: row.phase };
    case "result":
      return { kind: "result", runId: row.id, phase: row.phase, text: result.text };
  }
}

// R3.1 Task 12 fix 3 (D2): the newest run's time for one project, from the independent newest-200 read.
// The rows arrive newest first, so the first match is the newest; a row that has not ended yet is dated
// by its start, so a running run is the newest rather than the oldest.
export function latestRunAt(runs: RunsData | null, projectId: string): number | null {
  if (runs === null) return null;
  const row = runs.runs.find((r) => r.project_id === projectId);
  if (row === undefined) return null;
  return row.ended_at ?? row.started_at ?? null;
}

function countBy<T>(items: T[], key: (t: T) => string | null, want?: (t: T) => boolean): Map<string, number> {
  const out = new Map<string, number>();
  for (const it of items) {
    const k = key(it);
    if (k === null) continue;
    if (want !== undefined && !want(it)) continue;
    out.set(k, (out.get(k) ?? 0) + 1);
  }
  return out;
}

function sortedIds(ids: Iterable<string>): string[] {
  return [...ids].sort((a, b) => (a < b ? -1 : a > b ? 1 : 0));
}

// R10: the strip cells, in project-id order. The ids are the label map's keys plus every id a successful
// visible read names (status sessions, inbox verdicts, the newest-200 runs); null is excluded on purpose.
// A source that has not read leaves its own figure null ("not read"), and the label map being absent only
// changes the labels, never the ids the other reads name.
//
// Task 9 review 2 n3: a verdict queue the ledger could not read (`not_migrated`, an unmigrated ledger on a
// read-only reader) returned no pending row because none could be read, so a pending figure of 0 would be
// a claim the page never read. Every cell's `pending` is then unavailable, which the strip already draws
// as "…"; the blocks figure keeps the answer the rows that did come back give it.
//
export function buildProjects(
  status: StatusData | null, inbox: InboxData | null, projectRuns: RunsData | null,
): ProjectCell[] {
  const ids = new Set<string>();
  if (status !== null) {
    for (const p of status.projects) if (p.project_id !== null && p.project_id !== "") ids.add(p.project_id);
    for (const s of status.sessions) if (s.project_id !== null) ids.add(s.project_id);
  }
  if (inbox !== null) for (const i of inbox.open_verdicts.items) if (i.project_id !== null) ids.add(i.project_id);
  if (projectRuns !== null) for (const r of projectRuns.runs) if (r.project_id !== null) ids.add(r.project_id);
  const live = status === null ? null
    : countBy(status.sessions, (s) => s.project_id, (s) => s.alive === "alive");
  const seated = status === null ? null
    : countBy(status.sessions, (s) => s.project_id, (s) => s.seat !== null);
  const seatedNotLive = status === null ? null
    : countBy(status.sessions, (s) => s.project_id, (s) => s.seat !== null && s.alive !== "alive");
  const blocks = inbox === null ? null
    : countBy(inbox.open_verdicts.items, (i) => i.project_id, (i) => i.kind === "block");
  const pending = inbox === null || inbox.open_verdicts.not_migrated === true ? null
    : countBy(inbox.open_verdicts.items, (i) => i.project_id, (i) => i.kind === "pending");
  return sortedIds(ids).map((projectId) => ({
    projectId,
    key: projectKey(projectId),
    label: projectLabel(projectId, status),
    live: live === null ? null : live.get(projectId) ?? 0,
    seated: seated === null ? null : seated.get(projectId) ?? 0,
    seatedNotLive: seatedNotLive === null ? null : seatedNotLive.get(projectId) ?? 0,
    blocks: blocks === null ? null : blocks.get(projectId) ?? 0,
    pending: pending === null ? null : pending.get(projectId) ?? 0,
    latest: latestRun(projectRuns, projectId),
    latestAt: latestRunAt(projectRuns, projectId),
  }));
}

// ---- the Floor (R10, R11, R13, AC11, AC13) ----

// The actor line of a desk (R13): a configured actor's name with its small id, the bare id when the
// configuration does not hold it (or the competence read failed), "no actor recorded" when the status
// read returned `actor: "none"` with a null id, and no line at all when the session has no occupancy.
export type DeskActor =
  | { kind: "named"; id: string; name: string }
  | { kind: "id"; id: string }
  | { kind: "none-recorded" }
  | { kind: "absent" };

function deskActor(actor: string | null, actorId: string | null, actors: ActorLike[] | null): DeskActor {
  if (actorId !== null && actorId !== "") {
    const configured = actors === null ? undefined : actors.find((a) => a.id === actorId);
    if (configured !== undefined) return { kind: "named", id: actorId, name: configured.name };
    return { kind: "id", id: actorId };
  }
  if (actor === "none") return { kind: "none-recorded" };
  return { kind: "absent" };
}

export type Desk = {
  session: string;
  seat: string | null; // null reads "none" (DESIGN.md Names: a desk with no seat says "none")
  model: string | null;
  seenAt: number | null;
  actor: DeskActor;
  live: boolean;
};

export type Room = {
  // A stable, non-derived id: the page never builds a DOM id out of a project id or a path (R10).
  roomId: string;
  projectId: string | null;
  label: string;
  key: string;
  desks: Desk[];
  live: number;
  seatedNotLive: number;
  hidden: number;
  // R3.1 Task 12 fix 4 (D3): the pending verdicts this project holds, so the Floor can draw a room for a
  // project that waits on a person even when nobody sits at its desk. 0 when the queue was not read.
  pending: number;
};

export type Floor = {
  now: number | null;
  rooms: Room[];
  // R11: the sum of the per-room age-hidden counts (the null room included) is the toolbar total.
  totalHidden: number;
  // R11: the auto-hidden dead-session count is a separate global figure, never allocated to a room.
  hiddenAuto: number | null;
};

const DAY = 86400;

// The one age phrase a desk or a room uses (R11: the supplying payload's `now`, never the browser's).
// A missing timestamp is "unknown" rather than an invented age, and a future one is not a negative age.
// DESIGN.md Layout: only the unit stays together, so the number and its unit are joined by a no-break
// space (U+00A0): an age never wraps as "Seen 10" / "s ago".
export function seenText(now: number, at: number | null): string {
  if (at === null) return "Seen unknown";
  const s = Math.max(0, Math.round(now - at));
  if (s < 60) return `Seen ${s}\u00a0s ago`;
  if (s < 3600) return `Seen ${Math.floor(s / 60)}\u00a0m ago`;
  if (s < DAY) return `Seen ${Math.floor(s / 3600)}\u00a0h ago`;
  return `Seen ${Math.floor(s / DAY)}\u00a0d ago`;
}

// R10: the rooms, from the sessions the status read returned and the per-project age-hidden evidence.
// A project with neither has no room, however well the label map names it; an all-hidden room keeps its
// label. The null project is one room, counted once, and sorts after every named project.
//
// R3.1 Task 12 fix 4 (D3): the inbox read supplies each project's pending verdict count, so the Floor can
// keep a room for a project that waits on a person even when nobody sits at its desk. A queue the read
// could not answer (`not_migrated`) or an unread inbox leaves every count 0, never an invented one.
// R3.1 Task 12 fix 9 (B2): a pending verdict for a project with no returned session and no age-hidden
// evidence still gets a room (DESIGN.md Layout, mockup D3/D5), so `ids` includes every non-null pending
// project id. The null project is never added: a null-project verdict has no room of its own.
export function buildFloor(
  status: StatusData | null, actors: ActorLike[] | null, inbox: InboxData | null = null,
): Floor {
  if (status === null) return { now: null, rooms: [], totalHidden: 0, hiddenAuto: null };
  const desks = new Map<string | null, SessionLike[]>();
  for (const s of status.sessions) {
    const list = desks.get(s.project_id);
    if (list === undefined) desks.set(s.project_id, [s]);
    else list.push(s);
  }
  const hidden = new Map<string | null, number>();
  for (const h of status.hidden_dead_old) {
    if (h.count <= 0) continue;
    hidden.set(h.project_id, (hidden.get(h.project_id) ?? 0) + h.count);
  }
  const pending = inbox === null || inbox.open_verdicts.not_migrated === true ? null
    : countBy(inbox.open_verdicts.items, (i) => i.project_id, (i) => i.kind === "pending");
  const ids = new Set<string | null>([...desks.keys(), ...hidden.keys()]);
  if (pending !== null) for (const id of pending.keys()) ids.add(id);
  const order = (a: string | null, b: string | null): number => {
    if (a === b) return 0;
    if (a === null) return 1;
    if (b === null) return -1;
    return a < b ? -1 : 1;
  };
  const rooms = [...ids].sort(order).map((projectId, index) => {
    const list = desks.get(projectId) ?? [];
    return {
      roomId: `floor-room-${index}`,
      projectId,
      label: projectLabel(projectId, status),
      key: projectKey(projectId),
      desks: list.map((s) => ({
        session: s.name,
        seat: s.seat,
        model: s.model,
        seenAt: s.last_seen,
        actor: deskActor(s.actor, s.actor_id, actors),
        live: s.alive === "alive",
      })),
      live: list.filter((s) => s.alive === "alive").length,
      seatedNotLive: list.filter((s) => s.seat !== null && s.alive !== "alive").length,
      hidden: hidden.get(projectId) ?? 0,
      pending: pending === null || projectId === null ? 0 : pending.get(projectId) ?? 0,
    };
  });
  return {
    now: status.now,
    rooms,
    totalHidden: rooms.reduce((n, r) => n + r.hidden, 0),
    hiddenAuto: status.hidden_dead_auto,
  };
}

// R3.1 Task 12 fix 4 (D3): the Floor's room selection, as the mockup draws it (docs/design/r3-1-final.html
// lines 487-548): a room for every project with a live session, a room for a project holding a pending
// verdict that has no live session ("Nobody at a desk. Its verdict request is the one in Needs you."), and
// one collapsed aggregate room "N more projects" that holds the other projects' rooms. The aggregate's
// live count is the real sum of the rooms it holds (0 for rooms the selection leaves there, never invented).
export type FloorAggregate = { count: number; live: number; rooms: Room[] };
export type FloorSelection = { shown: Room[]; other: Room[]; aggregate: FloorAggregate | null };

// The aggregate room's stable id, so a strip aggregate cell can open and focus it without deriving an id.
export const FLOOR_AGGREGATE_ID = "floor-aggregate";

function roomShown(room: Room): boolean {
  return room.live > 0 || room.pending > 0;
}

export function floorRooms(floor: Floor): FloorSelection {
  const shown = floor.rooms.filter(roomShown);
  const other = floor.rooms.filter((r) => !roomShown(r));
  const aggregate = other.length === 0 ? null : {
    count: other.length,
    live: other.reduce((n, r) => n + r.live, 0),
    rooms: other,
  };
  return { shown, other, aggregate };
}

// "5 more projects" / "1 more project", the aggregate room's own name.
export function floorAggregateLabel(count: number): string {
  return `${count} more ${count === 1 ? "project" : "projects"}`;
}

// R3.1 Task 12 fix 3 (D4): the Floor head's real summary, the mockup's "11 live, 1 seated"
// (docs/design/r3-1-final.html line 490). `current` is whether the Floor is showing its data (a full or
// successful empty read, and not a selection a view change dated); an unread or superseded Floor prints
// "…" for both figures, never a zero (R9, fix 9 m3).
export function floorMeta(floor: Floor, current: boolean): string {
  if (!current) return "… live, … seated";
  const live = floor.rooms.reduce((n, r) => n + r.live, 0);
  const seated = floor.rooms.reduce((n, r) => n + r.desks.filter((d) => d.seat !== null).length, 0);
  return `${live} live, ${seated} seated`;
}

// R3.1 Task 12 fix 3 (D5): the "Show <project> on the floor" control. It opens the project's room only
// when the Floor is showing its data and holds that room; otherwise it is disabled with its reason, so a
// control never lands on a room the page cannot show. The reason is said in words, never colour alone.
export type FloorJump = {
  enabled: boolean;
  plan: "room" | "floor";
  roomId: string | null;
  reason: string | null;
};

export function floorJump(current: boolean, rooms: Room[], projectId: string | null): FloorJump {
  if (projectId === null || projectId === "") {
    return { enabled: false, plan: "floor", roomId: null, reason: "This request names no project, so it has no room on the floor." };
  }
  const room = rooms.find((r) => r.projectId === projectId);
  if (room === undefined) {
    return { enabled: false, plan: "floor", roomId: null, reason: "No room on the floor for this project." };
  }
  if (!current) {
    return { enabled: false, plan: "floor", roomId: null, reason: "The floor is not showing rooms right now." };
  }
  return { enabled: true, plan: "room", roomId: room.roomId, reason: null };
}

// R15/DESIGN.md: a strip cell opens its room only when the Floor is full and holds that room; with the
// Floor loading, empty or failed it moves focus to the Floor head, so a control never lands on a hidden
// room. A project the Floor has no room for falls back the same way.
export function roomTarget(
  floorKind: "full" | "loading" | "empty" | "error" | "cached" | "no-token",
  rooms: Room[],
  projectId: string | null,
): { plan: "room" | "floor"; roomId: string | null } {
  const room = projectId === null ? undefined : rooms.find((r) => r.projectId === projectId);
  if (floorKind !== "full" || room === undefined) return { plan: "floor", roomId: null };
  return { plan: "room", roomId: room.roomId };
}
