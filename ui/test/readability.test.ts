// R3.1 Task 8 (spec R10, R11, R12, R13, R15; AC11, AC12, AC13): the Projects strip and the Floor
// rooms, derived from one project-label map by pure `.ts` helpers (spec m10).
//
// Plan finding 6: the browser rows of Task 8 belong to the pm and the behavior verifier, so every
// browser-checkable property a node test can reach is pinned here as data: the label map and its
// fallback, the strip ids/figures/latest-run precedence, the room existence rule, the hidden counters,
// the desk actor states, the ages taken from the payload's own `now`, and the room-open/focus target.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { register } from "node:module";
import { renderToStaticMarkup } from "react-dom/server";
import {
  FLOOR_AGGREGATE_ID, buildFloor, buildProjects, floorAggregateLabel, floorJump, floorMeta, floorRooms,
  latestRun, latestRunAt, projectKey, projectLabel, projectLabels, roomTarget, seenText, type InboxData,
  type RunsData, type SessionLike, type StatusData,
} from "../src/readability.ts";
import { runResult } from "../src/runs-view.ts";
import { focusRoomOrFloor, openRoomAndFocus, roomFocusPlan, type RegionKind } from "../src/region-state.ts";

// R3.1 Task 12 fix 10 (n1, n2): node refuses a `.tsx` import, so the pending-note rule is checked on the
// component's real rendered markup through the test loader, not on its source text.
register("./tsx-loader.mjs", import.meta.url);
const { FloorRooms } = await import("../src/components/floor.tsx");

const NOW = 1_700_000_000;
const SHA = "0123456789abcdef0123456789abcdef01234567"; // lowercase 40-hex

function session(p: Partial<SessionLike> & { name: string }): SessionLike {
  return {
    seat: null, actor: null, actor_id: null, model: "claude-opus-5-5", alive: "dead", last_seen: null,
    project_id: null, ...p,
  };
}

function statusData(p: Partial<StatusData> = {}): StatusData {
  return { now: NOW, projects: [], sessions: [], hidden_dead_auto: 0, hidden_dead_old: [], ...p };
}

function inboxData(items: InboxData["open_verdicts"]["items"] = [], notMigrated = false): InboxData {
  return { open_verdicts: { items, not_migrated: notMigrated } };
}

function runsData(runs: RunsData["runs"] = []): RunsData {
  return { runs };
}

function run(p: Partial<RunsData["runs"][number]> & { id: string; project_id: string | null }): RunsData["runs"][number] {
  return {
    phase: "code", slice: "r3-1", seat: "code-writer", model: "m", kind: null, stack: null, tier: null,
    actor: null, started_at: NOW - 100, ended_at: NOW, exit_code: 0, verdict: "ok", verdict_line: null,
    override_reason: null, containment: null, ...p,
  };
}

// ---- R10: one display rule for an id the label map cannot name ----

test("projectKey shortens only a lowercase 40-hex id and keeps an explicit id whole", () => {
  assert.equal(projectKey(SHA), SHA.slice(0, 12));
  // 12 characters only for the exact shape: an upper-case hex id is an explicit id, whole
  assert.equal(projectKey(SHA.toUpperCase()), SHA.toUpperCase());
  assert.equal(projectKey(SHA.slice(0, 39)), SHA.slice(0, 39));
  assert.equal(projectKey(SHA + "0"), SHA + "0");
  assert.equal(projectKey("agent-orchestrator"), "agent-orchestrator");
  assert.equal(projectKey("0123456789a"), "0123456789a"); // 11 chars, not a sha
  assert.equal(projectKey(null), "");
  assert.equal(projectKey(""), "");
});

test("projectLabel reuses the shared map, falls back to the key, and names the null project", () => {
  const status = statusData({
    projects: [
      { project_id: SHA, label: "anjir" },
      { project_id: "a", label: "anjir (a)" }, // the server already suffixed a colliding label
      { project_id: "b", label: "anjir (b)" },
    ],
  });
  // the label the server chose is used as it is, collision suffix and all
  assert.equal(projectLabel(SHA, status), "anjir");
  assert.equal(projectLabel("a", status), "anjir (a)");
  // a map the read gave but which holds no entry falls back to the display key, never to the id
  assert.equal(projectLabel("agent-orchestrator", status), "agent-orchestrator");
  // 39 hex characters is not a SHA, so it is an explicit id and stays whole
  assert.equal(projectLabel(SHA.slice(1), status), SHA.slice(1));
  // a failed or unread status has no map at all: the same display rule, and the region says "not read"
  assert.equal(projectLabel(SHA, null), SHA.slice(0, 12));
  assert.equal(projectLabel("agent-orchestrator", null), "agent-orchestrator");
  // the null project is its own group, never a map key
  assert.equal(projectLabel(null, status), "No project");
  assert.deepEqual([...projectLabels(status).keys()].sort(), [SHA, "a", "b"]);
  assert.equal(projectLabels(null).size, 0);
});

// ---- R10, AC11: the strip ----

test("the strip is the label map plus every id a successful visible read names, and never null", () => {
  const status = statusData({
    projects: [{ project_id: SHA, label: "anjir" }, { project_id: "map-only", label: "map only" }],
    sessions: [session({ name: "claude-1", project_id: "from-session", alive: "alive" })],
  });
  const inbox = inboxData([
    { project_id: "from-verdict", kind: "block" },
    { project_id: null, kind: "pending" }, // the null project is not a strip cell
  ]);
  const runs = runsData([
    run({ id: "run-a", project_id: "from-run" }),
    run({ id: "run-b", project_id: null }),
  ]);
  const cells = buildProjects(status, inbox, runs);
  // project-id order: lexical over the real ids, with the null project never a cell
  assert.deepEqual(cells.map((c) => c.projectId),
    [SHA, "from-run", "from-session", "from-verdict", "map-only"]);
  assert.equal(cells.some((c) => c.projectId === null as never), false);
  assert.deepEqual(cells.map((c) => c.label), ["anjir", "from-run", "from-session", "from-verdict", "map only"]);
  // the map-only id is a cell: the map itself is a read the page has
  assert.equal(cells.find((c) => c.projectId === "map-only")?.key, "map-only");
  // a project only a run or only a verdict names is still a cell (conversation/run-only fallback)
  assert.equal(cells.find((c) => c.projectId === "from-run")?.label, "from-run");
});

test("each strip figure comes from its own source, and an unread source is not a zero", () => {
  const status = statusData({
    projects: [{ project_id: "p", label: "p" }],
    sessions: [
      session({ name: "claude-1", project_id: "p", alive: "alive", seat: "code-writer" }),
      session({ name: "claude-2", project_id: "p", alive: "dead", seat: "spec-reviewer" }), // a non-live seat
      session({ name: "claude-3", project_id: "p", alive: "?", seat: null }),
      session({ name: "claude-4", project_id: "q", alive: "alive", seat: null }),
    ],
  });
  const inbox = inboxData([
    { project_id: "p", kind: "block" },
    { project_id: "p", kind: "pending" },
    { project_id: "p", kind: "pending" },
    { project_id: "q", kind: "block" },
  ]);
  const cells = buildProjects(status, inbox, runsData());
  const p = cells.find((c) => c.projectId === "p");
  assert.deepEqual(
    { live: p?.live, seated: p?.seated, seatedNotLive: p?.seatedNotLive, blocks: p?.blocks, pending: p?.pending },
    { live: 1, seated: 2, seatedNotLive: 1, blocks: 1, pending: 2 },
  );
  // "unknown" liveness is not live and not seated
  const q = cells.find((c) => c.projectId === "q");
  assert.deepEqual({ live: q?.live, seated: q?.seated, blocks: q?.blocks, pending: q?.pending },
    { live: 1, seated: 0, blocks: 1, pending: 0 });
  // a failed status read leaves live and seated unavailable, never 0; a failed inbox likewise
  const unread = buildProjects(null, null, null);
  assert.deepEqual(unread, []);
  const partial = buildProjects(status, null, null);
  assert.deepEqual(partial.map((c) => [c.projectId, c.live, c.seated, c.blocks, c.pending, c.latest.kind]), [
    ["p", 1, 2, null, null, "not-read"],
    ["q", 1, 0, null, null, "not-read"],
  ]);
});

test("the latest run is the first newest-200 row, refused before running before verdict or exit", () => {
  const status = statusData({ projects: [{ project_id: "p", label: "p" }] });
  // newest first, as the read returns them; the first row for a project decides
  const runs = runsData([
    run({ id: "run-new", project_id: "p", kind: "refusal", ended_at: NOW - 1, verdict: "blocked", exit_code: 2,
      verdict_line: "no capacity for this seat" }),
    run({ id: "run-older", project_id: "p", verdict: "ok" }),
  ]);
  assert.deepEqual(buildProjects(status, inboxData(), runs)[0].latest, {
    kind: "refused", runId: "run-new", phase: "code", reason: "no capacity for this seat",
  });
  // a refusal keeps its real id and takes its reason only from verdict_line or override_reason
  const override = buildProjects(status, inboxData(), runsData([
    run({ id: "run-ref", project_id: "p", kind: "refusal", ended_at: NOW, verdict: null, override_reason: "guard" }),
  ]))[0].latest;
  assert.deepEqual(override, { kind: "refused", runId: "run-ref", phase: "code", reason: "guard" });
  // R10 "refused takes precedence": a refusal whose row is not finished yet is still refused, never
  // running (fix 1 m1; the review's X1 mutation survived without this case)
  assert.deepEqual(buildProjects(status, inboxData(), runsData([
    run({ id: "run-ref-open", project_id: "p", kind: "refusal", ended_at: null, verdict_line: "no capacity" }),
  ]))[0].latest, { kind: "refused", runId: "run-ref-open", phase: "code", reason: "no capacity" });
  // an unfinished row reads running, whatever verdict a stale column holds
  assert.deepEqual(buildProjects(status, inboxData(), runsData([
    run({ id: "run-open", project_id: "p", ended_at: null, verdict: "ok" }),
  ]))[0].latest, { kind: "running", runId: "run-open", phase: "code" });
  // otherwise the existing verdict, else the exit code, else no recorded result
  assert.deepEqual(buildProjects(status, inboxData(), runsData([
    run({ id: "run-verdict", project_id: "p", verdict: "blocking" }),
  ]))[0].latest, { kind: "result", runId: "run-verdict", phase: "code", text: "blocking" });
  assert.deepEqual(buildProjects(status, inboxData(), runsData([
    run({ id: "run-exit", project_id: "p", verdict: null, exit_code: 0 }),
  ]))[0].latest, { kind: "result", runId: "run-exit", phase: "code", text: "exit 0" });
  assert.deepEqual(buildProjects(status, inboxData(), runsData([
    run({ id: "run-none", project_id: "p", verdict: null, exit_code: null }),
  ]))[0].latest, { kind: "result", runId: "run-none", phase: "code", text: "no result recorded" });
  // review 1 finding 2: the ledger's `none` verdict is no verdict, so the strip prints the exit code the
  // Runs panel prints, never the word `none` (the two places disagreed on this one row)
  assert.deepEqual(buildProjects(status, inboxData(), runsData([
    run({ id: "run-none-exit", project_id: "p", verdict: "none", exit_code: 0 }),
  ]))[0].latest, { kind: "result", runId: "run-none-exit", phase: "code", text: "exit 0" });
  // and with no exit recorded either, the row says no result was recorded rather than printing `none`
  assert.deepEqual(buildProjects(status, inboxData(), runsData([
    run({ id: "run-none-noexit", project_id: "p", verdict: "none", exit_code: null }),
  ]))[0].latest, { kind: "result", runId: "run-none-noexit", phase: "code", text: "no result recorded" });
  // a successful read with no row for the project is the limited window, never "no runs ever"
  const onlyOther = buildProjects(status, inboxData(), runsData([run({ id: "run-other", project_id: "other" })]));
  assert.deepEqual(onlyOther.find((c) => c.projectId === "p")?.latest, { kind: "absent" });
  assert.deepEqual(onlyOther.find((c) => c.projectId === "other")?.latest,
    { kind: "result", runId: "run-other", phase: "code", text: "ok" });
});

// Review 1 finding 2: the strip's last-run line and the Runs panel's Result chip read one function
// (`runResult`, `run-result.ts`), so the same finished row can never print two different results.
test("the strip's last run is the Runs panel's own result, so a ledger `none` verdict shows the exit code", () => {
  // verdict `none` with exit 0: the panel's chip reads "exit 0", so the strip's line does too
  assert.deepEqual(latestRun(runsData([run({ id: "run-a", project_id: "p", verdict: "none", exit_code: 0 })]), "p"),
    { kind: "result", runId: "run-a", phase: "code", text: "exit 0" });
  // verdict `none` with no exit: the ledger recorded no result, in words, never the word `none`
  assert.deepEqual(latestRun(runsData([run({ id: "run-b", project_id: "p", verdict: "none", exit_code: null })]), "p"),
    { kind: "result", runId: "run-b", phase: "code", text: "no result recorded" });
  // the shared rule is what both print: the same row through the panel and through the strip
  const row = run({ id: "run-c", project_id: "p", verdict: "none", exit_code: 3 });
  assert.equal(runResult(row).text, "exit 3");
  assert.deepEqual(latestRun(runsData([row]), "p"),
    { kind: "result", runId: "run-c", phase: "code", text: runResult(row).text });
});

test("a project only one source names keeps its label from the map and its other figures", () => {
  // status failed: no map, no sessions; the strip is built from the successful inbox and runs reads, with
  // unavailable figures and the display-key fallback (R10 "failed status uses the same pure rule")
  const cells = buildProjects(null, inboxData([{ project_id: SHA, kind: "pending" }]),
    runsData([run({ id: "run-1", project_id: SHA })]));
  assert.deepEqual(cells.map((c) => [c.projectId, c.key, c.label, c.live, c.pending, c.latest.kind]), [
    [SHA, SHA.slice(0, 12), SHA.slice(0, 12), null, 1, "result"],
  ]);
});

// ---- R10, AC11: the Floor rooms ----

test("a room exists only for returned sessions or per-project hidden evidence, never for a map entry", () => {
  const status = statusData({
    projects: [{ project_id: "map-only", label: "map only" }, { project_id: "with-desk", label: "with desk" }],
    sessions: [session({ name: "claude-1", project_id: "with-desk", alive: "alive" })],
    hidden_dead_old: [{ project_id: "hidden-only", count: 2 }],
  });
  const floor = buildFloor(status, null);
  assert.deepEqual(floor.rooms.map((r) => [r.projectId, r.label, r.desks.length, r.hidden]), [
    ["hidden-only", "hidden-only", 0, 2], // an all-hidden room keeps its label and its count
    ["with-desk", "with desk", 1, 0],
  ]);
  assert.equal(floor.rooms.some((r) => r.projectId === "map-only"), false);
  // the room ids are stable, derived from the room order, and nothing else
  assert.deepEqual(floor.rooms.map((r) => r.roomId), ["floor-room-0", "floor-room-1"]);
  assert.equal(floor.totalHidden, 2);
});

test("the null project is one No project room, counted once and never folded into another room", () => {
  const status = statusData({
    projects: [{ project_id: "p", label: "p" }],
    sessions: [
      session({ name: "claude-1", project_id: null }),
      session({ name: "claude-2", project_id: "p" }),
    ],
    hidden_dead_old: [{ project_id: null, count: 3 }, { project_id: "p", count: 1 }],
  });
  const floor = buildFloor(status, null);
  const none = floor.rooms.filter((r) => r.projectId === null);
  assert.equal(none.length, 1);
  assert.equal(none[0].label, "No project");
  assert.equal(none[0].desks.length, 1);
  assert.equal(none[0].hidden, 3);
  // R11: the toolbar total is the sum of the room counts plus the null group, with no double count
  const roomSum = floor.rooms.reduce((n, r) => n + r.hidden, 0);
  assert.equal(roomSum, floor.totalHidden);
  assert.equal(roomSum, 3 + 1);
  // the null group sorts last, after every named project
  assert.equal(floor.rooms.at(-1)?.projectId, null);
});

test("the null room and an explicit id (none) are two rooms with distinct keys (fix 1 m5)", () => {
  const status = statusData({
    sessions: [
      session({ name: "claude-1", project_id: null }),
      session({ name: "claude-2", project_id: "(none)" }), // an explicit id may be anything, including this
    ],
  });
  const floor = buildFloor(status, null);
  assert.deepEqual(floor.rooms.map((r) => [r.projectId, r.label]), [["(none)", "(none)"], [null, "No project"]]);
  // the React key namespace cannot collide: the null room is "null:", the explicit id is "id:(none)"
  const roomKey = (r: { projectId: string | null }): string =>
    r.projectId === null ? "null:" : "id:" + r.projectId;
  assert.deepEqual(floor.rooms.map(roomKey), ["id:(none)", "null:"]);
});

test("the auto-hidden count stays its own figure, never allocated to a room", () => {
  const status = statusData({
    projects: [{ project_id: "p", label: "p" }],
    sessions: [session({ name: "claude-1", project_id: "p" })],
    hidden_dead_auto: 6,
    hidden_dead_old: [{ project_id: "p", count: 1 }],
  });
  const floor = buildFloor(status, null);
  assert.equal(floor.hiddenAuto, 6);
  assert.equal(floor.totalHidden, 1);
  assert.deepEqual(floor.rooms.map((r) => r.hidden), [1]); // no room grows by the auto count
  // an unread status has no auto count to print
  assert.equal(buildFloor(null, null).hiddenAuto, null);
  assert.deepEqual(buildFloor(null, null).rooms, []);
});

test("a desk carries Seat, Session, Model and Seen, and an actor line only when one is recorded", () => {
  const actors = [{ id: "code-writer-budget", name: "code-writer-budget" }, { id: "pm", name: "project-manager" }];
  const status = statusData({
    sessions: [
      session({ name: "claude-1", project_id: "p", alive: "alive", seat: "code-writer", actor: "code-writer-budget",
        actor_id: "code-writer-budget", model: "kenari/deepseek-v4-1-flash", last_seen: NOW - 600 }),
      // actor "none" with a null id: no actor recorded, said in words
      session({ name: "claude-2", project_id: "p", actor: "none", actor_id: null, last_seen: null }),
      // a non-null id the configuration does not hold: the bare id, no name
      session({ name: "claude-3", project_id: "p", actor: "someone", actor_id: "unknown-actor" }),
      // no occupancy: the line is omitted
      session({ name: "claude-4", project_id: "p", actor: null, actor_id: null }),
    ],
  });
  const desks = buildFloor(status, actors).rooms[0].desks;
  assert.deepEqual(desks.map((d) => d.actor), [
    { kind: "named", id: "code-writer-budget", name: "code-writer-budget" },
    { kind: "none-recorded" },
    { kind: "id", id: "unknown-actor" },
    { kind: "absent" },
  ]);
  assert.deepEqual(
    { session: desks[0].session, seat: desks[0].seat, model: desks[0].model, seenAt: desks[0].seenAt },
    { session: "claude-1", seat: "code-writer", model: "kenari/deepseek-v4-1-flash", seenAt: NOW - 600 },
  );
  assert.equal(desks[1].seat, null); // "none" is rendered from a null seat, never invented
  // a failed competence read has no configured names: the id alone
  assert.deepEqual(buildFloor(status, null).rooms[0].desks[0].actor,
    { kind: "id", id: "code-writer-budget" });
  // a configured actor whose name fell back to its id is shown once, as the name
  assert.deepEqual(buildFloor(status, [{ id: "unknown-actor", name: "unknown-actor" }]).rooms[0].desks[2].actor,
    { kind: "named", id: "unknown-actor", name: "unknown-actor" });
});

// ---- R3.1 Task 12 fix 4 (D3): the room selection and the aggregate room ----

test("the Floor shows a room for every live project and a pending-verdict room, and one aggregate for the rest", () => {
  const status = statusData({
    projects: [
      { project_id: "dead", label: "dead" }, { project_id: "hidden", label: "hidden" },
      { project_id: "live", label: "live" }, { project_id: "pending", label: "pending" },
    ],
    sessions: [
      session({ name: "a1", project_id: "live", alive: "alive" }),
      session({ name: "d1", project_id: "dead" }),
      session({ name: "p1", project_id: "pending" }),
    ],
    hidden_dead_old: [{ project_id: "hidden", count: 2 }],
  });
  const inbox = inboxData([
    { project_id: "pending", kind: "pending" },
    { project_id: "live", kind: "pending" }, // a live project's verdict does not add a second room
    { project_id: "dead", kind: "block" }, // an open block is not a pending verdict
  ]);
  const floor = buildFloor(status, null, inbox);
  const selection = floorRooms(floor);
  // live first (the Floor's own order), then the pending-verdict room that has no live session
  assert.deepEqual(selection.shown.map((r) => r.projectId), ["live", "pending"]);
  assert.equal(selection.shown[1].pending, 1);
  assert.equal(selection.shown[1].live, 0);
  // the other projects' rooms are held in the one aggregate room, with its real live sum
  assert.deepEqual(selection.other.map((r) => r.projectId), ["dead", "hidden"]);
  assert.deepEqual(selection.aggregate, { count: 2, live: 0, rooms: selection.other });
  assert.equal(floorAggregateLabel(2), "2 more projects");
  assert.equal(floorAggregateLabel(1), "1 more project");
  assert.equal(FLOOR_AGGREGATE_ID, "floor-aggregate");
  // no other rooms: no aggregate room at all
  const onlyLive = buildFloor(statusData({ sessions: [session({ name: "a1", project_id: "p", alive: "alive" })] }), null);
  assert.deepEqual(floorRooms(onlyLive).aggregate, null);
  // a queue the read could not answer adds no pending room, and neither does an unread inbox
  const unread = buildFloor(status, null, inboxData([{ project_id: "pending", kind: "pending" }], true));
  assert.deepEqual(floorRooms(unread).shown.map((r) => r.projectId), ["live"]);
  assert.deepEqual(floorRooms(buildFloor(status, null)).shown.map((r) => r.projectId), ["live"]);
});

test("opening a room inside the collapsed aggregate room opens the aggregate first", () => {
  const order: string[] = [];
  const aggregate = { open: false, tagName: "DETAILS", parentElement: null as null };
  const room = { open: false, tagName: "DETAILS", parentElement: aggregate };
  const summary = {
    scrollIntoView: () => order.push("scroll"),
    focus: () => order.push("focus"),
  };
  openRoomAndFocus(room, summary);
  assert.equal(aggregate.open, true, "the aggregate room is opened before the room inside it");
  assert.equal(room.open, true);
  assert.deepEqual(order, ["scroll", "focus"]);
});

test("the live and non-live seated figures are distinct per room", () => {
  const status = statusData({
    sessions: [
      session({ name: "claude-1", project_id: "p", alive: "alive", seat: "project-manager" }),
      session({ name: "claude-2", project_id: "p", alive: "dead", seat: "code-writer" }),
      session({ name: "claude-3", project_id: "p", alive: "?", seat: null }),
    ],
  });
  const room = buildFloor(status, null).rooms[0];
  assert.equal(room.live, 1);
  assert.equal(room.seatedNotLive, 1);
  assert.equal(room.desks.length, 3);
});

test("ages use the supplying payload's now, and a future or missing timestamp is never invented", () => {
  // DESIGN.md Layout: only the unit stays with its number, so the two are joined by a no-break space
  // (fix 1 m3): the age never wraps as "Seen 10" / "s ago".
  assert.equal(seenText(NOW, NOW - 10), "Seen 10\u00a0s ago");
  assert.equal(seenText(NOW, NOW - 7 * 86400), "Seen 7\u00a0d ago");
  assert.equal(seenText(NOW, NOW), "Seen 0\u00a0s ago");
  // a timestamp after the payload's now is not a negative age
  assert.equal(seenText(NOW, NOW + 500), "Seen 0\u00a0s ago");
  assert.equal(seenText(NOW, null), "Seen unknown");
  // the ages come from status.now, not the browser clock
  const status = statusData({ now: NOW, sessions: [session({ name: "claude-1", project_id: "p", last_seen: NOW - 3600 })] });
  assert.equal(buildFloor(status, null).now, NOW);
  assert.equal(seenText(buildFloor(status, null).now as number, NOW - 3600), "Seen 1\u00a0h ago");
});

// ---- R15, Task 7 review 1 m2: which room a strip cell opens, and in what order ----

test("a cell opens its room only when the Floor is full and holds it, else the Floor head", () => {
  const status = statusData({
    projects: [{ project_id: "p", label: "p" }],
    sessions: [session({ name: "claude-1", project_id: "p" })],
    hidden_dead_old: [{ project_id: "hidden", count: 1 }],
  });
  const rooms = buildFloor(status, null).rooms;
  // rooms are in project-id order with the null project last: "hidden" then "p"
  assert.deepEqual(rooms.map((r) => [r.projectId, r.roomId]), [["hidden", "floor-room-0"], ["p", "floor-room-1"]]);
  const kinds: RegionKind[] = ["full", "cached", "loading", "empty", "error", "no-token"];
  for (const kind of kinds) {
    assert.deepEqual(roomTarget(kind, rooms, "p"),
      kind === "full" ? { plan: "room", roomId: "floor-room-1" } : { plan: "floor", roomId: null });
  }
  // a room only the hidden evidence names is still a room (it keeps its label)
  assert.deepEqual(roomTarget("full", rooms, "hidden"), { plan: "room", roomId: "floor-room-0" });
  // a project with no room on the floor falls back instead of landing nowhere
  assert.deepEqual(roomTarget("full", rooms, "not-on-the-floor"), { plan: "floor", roomId: null });
  assert.deepEqual(roomTarget("full", rooms, null), { plan: "floor", roomId: null });
});

test("a room control opens the details before it scrolls and focuses the summary (review 1 m2)", () => {
  const order: string[] = [];
  const room = {
    get open() {
      return false;
    },
    set open(v: boolean) {
      order.push(`open=${v}`);
    },
  };
  const summary = {
    scrollIntoView: () => order.push("scroll"),
    focus: () => order.push("focus"),
  };
  openRoomAndFocus(room, summary);
  // an open details does not reveal its body until it is open, so the order matters
  assert.deepEqual(order, ["open=true", "scroll", "focus"]);
});

test("the room helper falls back to the Floor head when the room is not on the page", () => {
  // node has no document: the helper must report the fallback path instead of throwing
  focusRoomOrFloor("room", "floor-room-0");
  focusRoomOrFloor("floor", null);
  // and with a document, the details is opened and its own summary takes focus
  const order: string[] = [];
  const summary = { scrollIntoView: () => order.push("scroll"), focus: () => order.push("focus") };
  const details = {
    open: false,
    querySelector: (sel: string) => {
      assert.equal(sel, "summary");
      return summary;
    },
  };
  const touched: string[] = [];
  Object.defineProperty(globalThis, "document", {
    configurable: true,
    value: {
      getElementById: (id: string) => {
        touched.push(id);
        return id === "floor-room-0" ? details : null;
      },
    },
  });
  try {
    focusRoomOrFloor("room", "floor-room-0");
    assert.deepEqual(order, ["scroll", "focus"]);
    assert.equal(details.open, true, "the room is open before its summary is focused");
    // a plan that resolves to the floor, and a room id the page does not render, both move focus to the
    // Floor head instead of landing nowhere
    focusRoomOrFloor("floor", "floor-room-0");
    focusRoomOrFloor("room", "floor-room-9");
    assert.equal(touched.at(-1), "floor-head");
  } finally {
    delete (globalThis as { document?: unknown }).document;
  }
  assert.equal(typeof (globalThis as { document?: unknown }).document, "undefined");
});

// ---- what the page must wire up, as far as a node test can read it ----

const APP_SOURCE = readFileSync(new URL("../src/App.tsx", import.meta.url), "utf8");

test("the page builds the strip from the independent newest-200 read, never from the sliced runs read", () => {
  // R10/AC11: a slice change must leave the strip untouched, so the strip never reads `panels.runs`
  const call = /buildProjects\(([^)]*)\)/.exec(APP_SOURCE);
  assert.ok(call !== null, "the page derives the strip");
  assert.match(call[1], /panels\.status\.data/);
  assert.match(call[1], /panels\.inbox\.data/);
  assert.match(call[1], /panels\.projectRuns\.data/);
  assert.equal(/panels\.runs\.data/.test(call[1]), false);
  assert.equal(APP_SOURCE.includes("SessionsPanel"), false, "the interim sessions panel is gone");
  assert.match(APP_SOURCE, /buildFloor\(/);
  // the strip cells are buttons in the Projects nav, and the nav is the region's focus target
  assert.match(APP_SOURCE, /id="projects-nav"/);
  assert.match(APP_SOURCE, /<ProjectStrip/);
  // R11/fix 1 m7: the Floor's toolbar count is the derivation's own per-room sum, never a second
  // count of its own
  assert.match(APP_SOURCE, /hiddenCount\(states\.floor\.kind, floor\.totalHidden/);
});

// ---- the component markup, as far as a node test can read it ----
//
// Node refuses a `.tsx` import (`ERR_UNKNOWN_FILE_EXTENSION`, measured), so what a node test can pin of
// the two components is their source: the room is a native open `details` whose summary is the focus
// target, the strip cell is a button inside the Projects nav, and every figure that can be unread is
// rendered through the "…" helper rather than a made-up zero. The rendered result (geometry, focus ring,
// container-query span) is the Task 12 browser row's, which the pm and the behavior verifier run.
const FLOOR_SOURCE = readFileSync(new URL("../src/components/floor.tsx", import.meta.url), "utf8");

test("a room is a native details, open by default, and its summary is the focus target", () => {
  assert.match(FLOOR_SOURCE, /<details className=\{`room\$\{[^}]*\}`\} id=\{r\.roomId\} open>/);
  assert.match(FLOOR_SOURCE, /<summary>/);
  // the three steps the room control takes, in the order review 1 m2 requires
  assert.match(FLOOR_SOURCE, /<span className="rname"><LabelText text=\{r\.label\} \/><\/span>/);
  assert.match(FLOOR_SOURCE, /<span className="hash mono">\{r\.key\}<\/span>/);
  // an all-hidden room keeps its label and count and says why it has no desk
  assert.match(FLOOR_SOURCE, /Nobody at a desk/);
  // the auto-hidden count is never drawn in a room: it is the Floor's own footer figure (R11, D3)
  const roomSource = FLOOR_SOURCE.slice(FLOOR_SOURCE.indexOf("function Room("), FLOOR_SOURCE.indexOf("function roomKey("));
  assert.equal(/hiddenAuto/.test(roomSource), false);
  // the desks carry Seat, Session, Model and Seen as their own words
  for (const word of ["Seat", "Session", "Model", "Actor"]) {
    assert.match(FLOOR_SOURCE, new RegExp(`label="${word}"`), word);
  }
  assert.match(FLOOR_SOURCE, /no actor recorded/);
  // a room draws nothing while the region is not a full or cached read
  assert.match(FLOOR_SOURCE, /kind === "full" \|\| kind === "cached"/);
  // fix 1 m5: the null room and an explicit id cannot collide, because the key namespaces the two
  assert.match(FLOOR_SOURCE, /return r\.projectId === null \? "null:" : "id:" \+ r\.projectId;/);
});

test("the strip is a nav of buttons and an unread figure is not a zero", () => {
  assert.match(FLOOR_SOURCE, /<nav id=\{props\.id\} className="projects-nav" tabIndex=\{-1\} aria-label="Projects">/);
  assert.match(FLOOR_SOURCE, /<ul className="strip" ref=\{props\.stripRef\}>/);
  assert.match(FLOOR_SOURCE, /className="cell cell--more"/);
  assert.match(FLOOR_SOURCE, /value === null \? "…" : String\(value\)/);
  // the four independent figures are named, never summed into one
  for (const word of ["live", "seated", "blocks", "pending"]) {
    assert.match(FLOOR_SOURCE, new RegExp(`\\["${word}", props\\.${word}\\]`), word);
  }
  assert.match(FLOOR_SOURCE, /No run in the latest 200/);
  // the phrase R10 forbids is never rendered: it appears only in a comment saying so
  const markup = FLOOR_SOURCE.replace(/\/\/[^\n]*/g, "");
  assert.equal(/no runs ever/i.test(markup), false);
});

// ---- Task 10 (Task 9 review 2 n3): an unread verdict queue is not a pending count of zero ----

test("a not-migrated verdict read makes every strip's pending figure unknown, never 0", () => {
  // Task 9 review 2 n3: `open_verdicts.not_migrated === true` means the verdict query raised on a
  // read-only reader of an unmigrated ledger, so no pending row was read. A pending count of 0 would be
  // a claim about a queue the page never read, so the strip's pending figure is the unknown one and the
  // blocks figure keeps the answer its own rows did give.
  const status = statusData({
    projects: [{ project_id: "p", label: "p" }, { project_id: "q", label: "q" }],
    sessions: [session({ name: "claude-1", project_id: "p" })],
  });
  const migrated = buildProjects(status, inboxData([{ project_id: "p", kind: "block" }]), runsData());
  const unread = buildProjects(status, inboxData([{ project_id: "p", kind: "block" }], true), runsData());
  assert.deepEqual(migrated.map((c) => [c.projectId, c.blocks, c.pending]), [
    ["p", 1, 0], ["q", 0, 0],
  ]);
  // every cell, the ones with a returned block and the ones with no row at all: pending is unknown
  assert.deepEqual(unread.map((c) => [c.projectId, c.blocks, c.pending]), [
    ["p", 1, null], ["q", 0, null],
  ]);
  // the rule is the read's own fact, so a strip built with no inbox answer at all still says "…"
  // through the null figure it already had, and a failed inbox read is a separate annotation
  assert.deepEqual(buildProjects(status, null, runsData()).map((c) => c.pending), [null, null]);
});

// The Task 7 rule is still the one `roomTarget` implements: only a full Floor holding the room opens it.
// Pinned here as well, because Task 8 is what feeds the two arguments from the data.
test("roomTarget agrees with the Task 7 roomFocusPlan rule", () => {
  const rooms = buildFloor(statusData({ sessions: [session({ name: "claude-1", project_id: "p" })] }), null).rooms;
  for (const kind of ["full", "loading", "empty", "error", "cached", "no-token"] as const) {
    assert.equal(roomTarget(kind, rooms, "p").plan, roomFocusPlan(kind, true), kind);
    assert.equal(roomTarget(kind, rooms, "absent").plan, roomFocusPlan(kind, false), kind);
  }
});

// ---- R3.1 Task 12 fix 3 (D2, D4, D5): the newest run's time, the Floor head's summary and its jump ----

test("the newest run's time is the first matching row's end, or its start while it runs", () => {
  const runs = runsData([
    run({ id: "new", project_id: "p", started_at: NOW - 50, ended_at: NOW - 10 }),
    run({ id: "old", project_id: "p", started_at: NOW - 900, ended_at: NOW - 800 }),
    run({ id: "running", project_id: "q", started_at: NOW - 5, ended_at: null }),
  ]);
  // the read answers newest first, so the first match is the newest
  assert.equal(latestRunAt(runs, "p"), NOW - 10);
  // a row that has not ended yet is dated by its start, so a running run is the newest
  assert.equal(latestRunAt(runs, "q"), NOW - 5);
  assert.equal(latestRunAt(runs, "absent"), null);
  assert.equal(latestRunAt(null, "p"), null);
  // and the cell carries it, so the strip can order by "newest run"
  assert.equal(buildProjects(statusData(), null, runs).find((c) => c.projectId === "p")?.latestAt, NOW - 10);
});

test("the Floor head's summary counts the live sessions and the seated desks it draws", () => {
  const status = statusData({
    sessions: [
      session({ name: "claude-1", project_id: "p", alive: "alive", seat: "project-manager" }),
      session({ name: "claude-2", project_id: "p", alive: "alive", seat: null }),
      session({ name: "claude-3", project_id: "q", alive: "dead", seat: "code-writer" }),
    ],
  });
  const floor = buildFloor(status, null);
  assert.equal(floorMeta(floor, true), "2 live, 2 seated");
  // an unread Floor prints "…" for both figures, never a zero (R9)
  assert.equal(floorMeta(floor, false), "… live, … seated");
});

test("the floor jump opens the room only when the Floor shows it, and says why when it cannot", () => {
  const rooms = buildFloor(statusData({
    sessions: [session({ name: "claude-1", project_id: "p", alive: "alive" })],
  }), null).rooms;
  const open = floorJump(true, rooms, "p");
  assert.equal(open.enabled, true);
  assert.equal(open.plan, "room");
  assert.equal(open.roomId, "floor-room-0");
  assert.equal(open.reason, null);
  // a project the Floor has no room for is disabled with its reason in words
  const noRoom = floorJump(true, rooms, "absent");
  assert.equal(noRoom.enabled, false);
  assert.equal(noRoom.plan, "floor");
  assert.match(noRoom.reason ?? "", /No room on the floor for this project\./);
  // the null project is named as such
  const none = floorJump(true, rooms, null);
  assert.equal(none.enabled, false);
  assert.match(none.reason ?? "", /names no project/);
  // a Floor that is not showing its data cannot open a room either
  const unread = floorJump(false, rooms, "p");
  assert.equal(unread.enabled, false);
  assert.equal(unread.plan, "floor");
  assert.match(unread.reason ?? "", /not showing rooms/);
});

// ---- R3.1 Task 12 fix 9: the review 1 findings ----

test("the Floor jump is enabled exactly when a strip cell could open the room (m1)", () => {
  const rooms = buildFloor(statusData({
    sessions: [session({ name: "claude-1", project_id: "p", alive: "alive" })],
  }), null).rooms;
  // one rule for both paths: the jump's enabled state is the cell's room plan
  for (const kind of ["full", "cached", "loading", "empty", "error", "no-token"] as const) {
    const current = kind === "full";
    assert.equal(floorJump(current, rooms, "p").enabled, roomTarget(kind, rooms, "p").plan === "room", kind);
  }
  // a cached Floor is not "full": the jump is disabled with its reason and the cell goes to the Floor head
  assert.equal(floorJump(false, rooms, "p").enabled, false);
  assert.deepEqual(roomTarget("cached", rooms, "p"), { plan: "floor", roomId: null });
  // the App hands the jump the same "full" test the cell path uses
  assert.match(APP_SOURCE, /floorCurrent=\{states\.floor\.kind === "full"\}/);
  assert.equal(/floorCurrent=\{states\.floor\.kind === "full" \|\| states\.floor\.kind === "cached"\}/.test(APP_SOURCE), false);
});

test("the pending note is drawn only for a room with no desk at all (m2)", () => {
  // Behaviour, not source text (fix 10 n1/n2): a pending room whose one returned desk is dead draws
  // that desk and makes no "Nobody at a desk" claim above it; a pending room with no desk draws the note.
  const deadDesk = buildFloor(statusData({
    sessions: [session({ name: "claude-1", project_id: "p", alive: "dead" })],
  }), null, inboxData([{ project_id: "p", kind: "pending" }]));
  const withDesk = renderToStaticMarkup(FloorRooms({ floor: deadDesk, kind: "full" }));
  assert.match(withDesk, /class="desks"/);
  assert.equal(/Nobody at a desk/.test(withDesk), false, "a dead desk is still a desk");
  const noDesk = buildFloor(statusData(), null, inboxData([{ project_id: "p", kind: "pending" }]));
  const noDeskMarkup = renderToStaticMarkup(FloorRooms({ floor: noDesk, kind: "full" }));
  assert.match(noDeskMarkup, /Nobody at a desk\. Its verdict request is the one in Needs you\./);
});

test("the Floor head prints 0 live, 0 seated for a successful empty read, and … for a stale one (m3)", () => {
  const empty = buildFloor(statusData(), null);
  assert.deepEqual(empty.rooms, []);
  // an empty read is read: it prints its real zeroes, not an unread "…"
  assert.equal(floorMeta(empty, true), "0 live, 0 seated");
  // a superseded selection is not current, so both figures are unavailable
  assert.equal(floorMeta(empty, false), "… live, … seated");
  // the App passes the empty read as current and a stale Floor as not
  assert.match(APP_SOURCE,
    /floorMeta\(floor, \(states\.floor\.kind === "full" \|\| states\.floor\.kind === "empty"\) && !states\.floor\.stale\)/);
});
