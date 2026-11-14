import { test } from "node:test";
import assert from "node:assert/strict";
import { createElement } from "react";
import { readFileSync } from "node:fs";
import { register } from "node:module";
import { renderToStaticMarkup } from "react-dom/server";
import {
  finishRequest, statusRefreshAt, timeoutWaitMs, timerWakeAt, MIN_TIMEOUT_RETRY_MS, STATUS_REFRESH_MS, TIMEOUT_MS,
  emptyPanels, type Call, type Global, type PanelDeps, type Panels,
} from "../src/api.ts";
import { Scheduler, type Panel } from "../src/scheduler.ts";
import { dropLanded, type SourceMark } from "../src/source-marks.ts";
import { Generations } from "../src/view-state.ts";
import {
  NO_TOKEN_COPY, REGIONS, REGION_COUNT, announcement, bannerText, cachedCopy, emptyBlocker, emptyCopy,
  errorDetail, failedRegionCount, failedRegions, failureCopy, filtersEnabled, floorAutoCopy, floorHiddenCopy,
  focusDestinationId,
  focusElement, focusMain, focusRegion, focusRoomOrFloor, focusTargetId, haltCauseFor, hiddenCount,
  filterNote, loadingCopy, MAIN_ID, noTokenCopy, railFits, readAge, regionAnnotations, regionErrorTitle,
  regionHeadId, regionName, regionOwner, regionState, regionsRead, retryRegion, retrySource, roomFocusPlan,
  topLine, type NoTokenCause,
} from "../src/region-state.ts";
import { messageRows, unansweredFigures, waitingFigure, waitingReading } from "../src/inbox-view.ts";
import { buildFloor, buildProjects, floorJump, floorRooms } from "../src/readability.ts";
import { needsChip } from "../src/inbox-view.ts";

// R3.1 Task 12 fix 10 (n1, n2): node refuses a `.tsx` import, so the footer and pending-note rules are
// checked on the component's real rendered markup through the test loader, not on its source text.
register("./tsx-loader.mjs", import.meta.url);
const { FloorRooms } = await import("../src/components/floor.tsx");
// R3.1 Task 13 fix 1 (n3, n4): the empty claim's rendered markup is what the operator sees, so the
// "no empty claim" rule is read from the Region wrapper's own output, not from the state alone.
const { Region } = await import("../src/components/region.tsx");

const CSS_SOURCE = readFileSync(new URL("../src/app.css", import.meta.url), "utf8");

function make() {
  const clock = { t: 100000 };
  const started: Panel[] = [];
  const s = new Scheduler({ now: () => clock.t, start: (p) => started.push(p) });
  const gens = new Generations();
  const deferred: Array<{ fn: () => void; ms: number }> = [];
  const globals: Global[] = [];
  const patches: Array<{ panel: Panel; patch: Record<string, unknown> }> = [];
  let halted = 0;
  let haltedFlag = false;
  const deps: PanelDeps = {
    isHalted: () => haltedFlag,
    halt: () => { halted += 1; haltedFlag = true; },
    setPanel: (panel, patch) => patches.push({ panel, patch: patch as never }),
    done: (p, ok) => s.done(p, ok),
    release: (p) => s.release(p),
    attempts: (p) => s.attempts(p),
    setGlobal: (g) => globals.push(g),
    defer: (fn, ms) => deferred.push({ fn, ms }),
    schedule: () => undefined,
    now: () => clock.t,
  };
  // Apply an answer for the generation the panel is at now, measuring elapsed time from `startedAt`.
  const apply = (panel: Panel, r: Call<unknown>, startedAt = clock.t) =>
    finishRequest(deps, gens, panel, gens.of(panel), r, startedAt);
  return {
    clock, s, gens, started, deferred, globals, patches, apply,
    get errors() { return patches.map((p) => p.patch.error); },
    get halted() { return halted; },
  };
}

test("a timeout keeps the panel in flight and retries no sooner than 20 s after the start", () => {
  const m = make();
  m.s.markDirty("inbox");
  m.s.tick();
  const startedAt = m.clock.t;
  m.apply("inbox", { kind: "timeout" });
  assert.deepEqual(m.errors, [{ kind: "timeout", operation: "inbox", elapsedMs: 0, timeoutMs: TIMEOUT_MS }]);
  assert.equal(m.s.inFlight("inbox"), true); // not reported done at once
  assert.equal(m.deferred.length, 1);
  assert.equal(m.deferred[0].ms, timeoutWaitMs(0));
  assert.equal(m.deferred[0].ms, 19000);
  m.clock.t += m.deferred[0].ms;
  m.deferred[0].fn();
  assert.equal(m.s.inFlight("inbox"), false);
  m.clock.t += 999; // 1 s backoff step not yet passed
  assert.deepEqual(m.s.tick(), []);
  m.clock.t += 1;
  assert.deepEqual(m.s.tick(), ["inbox"]);
  assert.ok(m.clock.t - startedAt >= MIN_TIMEOUT_RETRY_MS);
});

test("a panel 401 halts and records nothing", () => {
  const m = make();
  m.s.markDirty("status");
  m.s.tick();
  m.apply("status", { kind: "unauthorized" });
  assert.equal(m.halted, 1);
  assert.deepEqual(m.errors, []);
  assert.deepEqual(m.globals, []);
});

test("an error answer shows in the panel only and the panel is retried normally", () => {
  const m = make();
  m.s.markDirty("runs");
  m.s.tick();
  m.clock.t += 1500;
  m.apply("runs", { kind: "error", error: "boom" }, 100000);
  assert.deepEqual(m.patches, [{
    panel: "runs",
    patch: { error: { kind: "http", operation: "runs", message: "boom", elapsedMs: 1500, timeoutMs: TIMEOUT_MS }, loading: false },
  }]);
  assert.equal(m.s.inFlight("runs"), false);
  assert.deepEqual(m.globals, []);
});

test("a network failure reports done(false) at once and shows the disconnected line", () => {
  const m = make();
  m.s.markDirty("status");
  m.s.tick();
  m.apply("status", { kind: "disconnected" });
  assert.equal(m.s.inFlight("status"), false);
  assert.equal(m.s.attempts("status"), 1);
  assert.deepEqual(m.globals, [{ kind: "disconnected", retryInS: 1 }]);
  assert.equal(m.deferred.length, 0);
});

test("an HTTP error never becomes the disconnected banner", () => {
  const m = make();
  for (const panel of ["status", "inbox", "runs", "projectRuns", "competence"] as const) {
    m.s.markDirty(panel);
    m.s.tick();
    m.apply(panel, { kind: "error", error: "bad request" });
  }
  assert.deepEqual(m.globals, []);
  assert.equal(m.s.inFlight("projectRuns"), false);
});

test("a success records data, clears the error, ends loading and stamps the completed read", () => {
  const m = make();
  m.s.markDirty("projectRuns");
  m.s.tick();
  m.clock.t += 250;
  m.apply("projectRuns", { kind: "ok", data: { runs: [] } });
  assert.deepEqual(m.patches, [{
    panel: "projectRuns",
    patch: { data: { runs: [] }, error: null, loading: false, completedAt: m.clock.t },
  }]);
  assert.deepEqual(m.globals, [{ kind: "ok" }]);
  assert.equal(m.s.attempts("projectRuns"), 0);
});

test("a failure keeps the last good data and the completed-read time", () => {
  const m = make();
  m.s.markDirty("status");
  m.s.tick();
  m.apply("status", { kind: "ok", data: { sessions: [1] } });
  m.clock.t += 2000;
  m.s.markDirty("status");
  m.s.tick();
  m.apply("status", { kind: "error", error: "boom" });
  // the failure patch names only the error and the loading flag: data and completedAt are untouched
  assert.deepEqual(m.patches[1], {
    panel: "status",
    patch: { error: { kind: "http", operation: "status", message: "boom", elapsedMs: 0, timeoutMs: TIMEOUT_MS }, loading: false },
  });
});

// ---- timer policy (R8: per-source spacing, 30 s status refresh, timeout floor) ----

test("the page timer wakes at the earlier of the scheduler wake and the status refresh", () => {
  assert.equal(timerWakeAt(1000, 5000), 1000);
  assert.equal(timerWakeAt(9000, 5000), 5000);
  assert.equal(timerWakeAt(null, 5000), 5000); // nothing is dirty and nothing is in flight
});

test("status is marked dirty only at or after its 30 s refresh, which then moves 30 s on", () => {
  assert.equal(STATUS_REFRESH_MS, 30000);
  assert.deepEqual(statusRefreshAt(29999, 30000), { refresh: false, statusAt: 30000 });
  assert.deepEqual(statusRefreshAt(30000, 30000), { refresh: true, statusAt: 60000 });
  assert.deepEqual(statusRefreshAt(31000, 30000), { refresh: true, statusAt: 61000 });
});

test("a halt stops all five sources: a 401 on one leaves every other answer unrecorded", () => {
  for (const first of ["status", "inbox", "runs", "projectRuns", "competence"] as const) {
    const m = make();
    m.s.markAllDirty();
    m.s.tick();
    m.apply(first, { kind: "unauthorized" });
    assert.equal(m.halted, 1, first);
    const patchesAfterHalt = m.patches.length;
    for (const panel of ["status", "inbox", "runs", "projectRuns", "competence"] as const) {
      m.apply(panel, { kind: "ok", data: { after: panel } });
    }
    assert.deepEqual(m.patches.length, patchesAfterHalt, `another source answered after the ${first} halt`);
    assert.deepEqual(m.globals, [], first);
  }
});

test("a deferred timeout closure that fires after a halt records nothing", () => {
  const m = make();
  m.s.markDirty("inbox");
  m.s.tick();
  m.apply("inbox", { kind: "timeout" });
  assert.equal(m.deferred.length, 1);
  // another source's answer halts the page while the timeout's retry floor is still waiting
  m.apply("status", { kind: "unauthorized" });
  assert.equal(m.halted, 1);
  const patches = m.patches.length;
  m.clock.t += m.deferred[0].ms;
  // the deferred closure has its own halt guard: the real halt() also clears these timers, but the
  // closure must record nothing even when it does fire (its own isHalted check is the guard)
  m.deferred[0].fn();
  assert.equal(m.patches.length, patches, "a halted page records nothing");
  assert.equal(m.s.attempts("inbox"), 0, "and spends no attempt");
  assert.equal(m.s.inFlight("inbox"), true, "and does not report the panel done");
});

test("the timeout floor never retries sooner than 20 s after the start", () => {
  assert.equal(MIN_TIMEOUT_RETRY_MS, 20000);
  assert.equal(TIMEOUT_MS, 20000);
  // start + wait + the next backoff step is the floor; the wait shrinks as the backoff step grows
  assert.equal(timeoutWaitMs(0), 19000); // + 1 s step
  assert.equal(timeoutWaitMs(4), 4000); // + 16 s step
  assert.equal(timeoutWaitMs(5), 0); // + 30 s step already exceeds the floor
  assert.equal(timeoutWaitMs(9), 0);
});

// ---- Task 7 (spec R9, R12, R15; AC10, AC15): the six-region honest state model ----
//
// Plan finding 6: the browser rows of Task 7 belong to the pm and the behavior verifier, so every
// browser-checkable property a node test can reach is pinned here as pure data: the six-region
// dependency/failure matrix, the exact copy, the cached/loading/empty/no-token states, Retry source
// and focus target selection, the top line and the one polite announcement.

// The halted announcement for a cause; the copy itself is what the one live region reads on a halt.
function announcementWithCause(cause: NoTokenCause): string {
  return announcement({ global: { kind: "no-token" }, panels: full(), halted: cause, eventsMaxId: null });
}

const STATUS = { now: 1_000_000, sessions: [], projects: [], hidden_dead_auto: 0, hidden_dead_old: [] };
const INBOX = {
  now: 1_000_000,
  open_verdicts: { items: [], not_migrated: false },
  unanswered: { items: [], more: 0, hidden_old: 0 },
};
const RUNS = { runs: [] };
const COMPETENCE = { now: 1_000_000, actors: [], rows: [] };

function full(): Panels {
  const p = emptyPanels();
  p.status = { data: STATUS as never, error: null, loading: false, completedAt: 900_000 };
  p.inbox = { data: INBOX as never, error: null, loading: false, completedAt: 900_000 };
  p.runs = { data: RUNS as never, error: null, loading: false, completedAt: 900_000 };
  p.projectRuns = { data: RUNS as never, error: null, loading: false, completedAt: 900_000 };
  p.competence = { data: COMPETENCE as never, error: null, loading: false, completedAt: 900_000 };
  return p;
}

const HTTP_ERROR = (operation: Panel): PanelError => ({
  kind: "http", operation, elapsedMs: 2_500, timeoutMs: TIMEOUT_MS, message: "boom",
});

function failing(panel: Panel): Panels {
  const p = full();
  p[panel] = { ...p[panel], error: HTTP_ERROR(panel) };
  return p;
}

const ALL_SOURCES = ["status", "inbox", "runs", "projectRuns", "competence"] as const;

test("the six regions are in source order and each one is owned by one source", () => {
  assert.deepEqual(REGIONS, ["needs", "unanswered", "projects", "floor", "runs", "competence"]);
  assert.equal(REGION_COUNT, 6);
  assert.deepEqual(REGIONS.map(regionOwner),
    ["inbox", "inbox", "projectRuns", "status", "runs", "competence"]);
  // a consumer source is annotated, never owned: the owner is the region's own read
  for (const region of REGIONS) {
    assert.equal(regionAnnotations(region).includes(regionOwner(region)), false, region);
  }
  assert.deepEqual(regionAnnotations("projects").sort(), ["inbox", "status"]);
  assert.deepEqual(regionAnnotations("runs"), ["competence"]);
  // fix 1 m2: the Floor draws configured actor names from the competence read, so it is a consumer too
  // R3.1 Task 12 fix 10 (B3): the Floor also builds its rooms and pending counts from the inbox read
  assert.deepEqual(regionAnnotations("floor"), ["competence", "inbox"]);
  for (const region of ["competence"] as const) {
    assert.deepEqual(regionAnnotations(region), [], region);
  }
  // Task 9 review 1 m3: both inbox regions also name a project through the status label map
  assert.deepEqual(regionAnnotations("needs"), ["status"]);
  assert.deepEqual(regionAnnotations("unanswered"), ["status"]);
});

test("one failed source marks exactly its owning regions failed; a consumer is only annotated", () => {
  const matrix: Array<[Panel, Array<typeof REGIONS[number]>]> = [
    ["status", ["floor"]],
    ["inbox", ["needs", "unanswered"]],
    ["runs", ["runs"]],
    ["projectRuns", ["projects"]],
    ["competence", ["competence"]],
  ];
  // review 1 m1: every failed source leaves its owning regions failed (an error or a cached error), and
  // never a successful empty read
  for (const [panel, want] of matrix) {
    const p = failing(panel);
    assert.deepEqual(failedRegions(p), want, panel);
    assert.equal(failedRegionCount(p), want.length, panel);
    for (const region of REGIONS) {
      const s = regionState(region, p, false);
      assert.equal(s.failed, want.includes(region), `${panel} at ${region}`);
      if (want.includes(region)) assert.ok(s.kind === "error" || s.kind === "cached", `${panel} at ${region}`);
    }
  }
  // and a failed status read keeps the strip from claiming there are no projects, even when the strip's
  // own read came back empty: the labels it would name were never read (review 1 m1)
  const statusFailedStrip = regionState("projects", failing("status"), false);
  assert.equal(statusFailedStrip.kind, "full");
  assert.equal(statusFailedStrip.failed, false);
  assert.ok(statusFailedStrip.annotations.some((a) => a.text === "labels: not read"));
  // the consumer figure says "not read" instead of zero and does not join the failure count
  const inboxFailed = failing("inbox");
  assert.deepEqual(failedRegions(inboxFailed), ["needs", "unanswered"]);
  const projects = regionState("projects", inboxFailed, false);
  assert.equal(projects.failed, false);
  assert.ok(projects.annotations.some((a) => a.panel === "inbox" && /blocks and pending: not read/.test(a.text)));
  const statusFailed = failing("status");
  assert.deepEqual(failedRegions(statusFailed), ["floor"]);
  const strip = regionState("projects", statusFailed, false);
  assert.equal(strip.failed, false);
  assert.ok(strip.annotations.some((a) => a.panel === "status" && /labels: not read/.test(a.text)));
  assert.ok(strip.annotations.some((a) => a.panel === "status" && /live and seated: not read/.test(a.text)));
  const competenceFailed = failing("competence");
  assert.deepEqual(failedRegions(competenceFailed), ["competence"]);
  const runs = regionState("runs", competenceFailed, false);
  assert.equal(runs.failed, false);
  assert.ok(runs.annotations.some((a) => a.panel === "competence" && /actor names: not read/.test(a.text)));
  // fix 1 m2: the Floor annotates the same unread source, so a configured actor rendered as a bare id
  // is never mistaken for an unconfigured one; the region is not failed and does not count twice.
  // Review 2 n2: the annotation qualifies a desk's actor line, so it needs a Floor that draws desks.
  const withDesk = failing("competence");
  withDesk.status = {
    ...withDesk.status,
    data: { ...STATUS, sessions: [{ name: "claude-1", project_id: null, seat: null, alive: "alive" }] } as never,
  };
  const floor = regionState("floor", withDesk, false);
  assert.equal(floor.kind, "full");
  assert.equal(floor.failed, false);
  assert.ok(floor.annotations.some((a) => a.panel === "competence" && a.text === "actor names: not read"));
  // with no desk drawn the Floor has no actor line to qualify, so it carries no annotation at all, and
  // it never joins the failure count either
  const emptyFloor = regionState("floor", competenceFailed, false);
  assert.equal(emptyFloor.kind, "empty");
  assert.equal(emptyFloor.failed, false);
  assert.deepEqual(emptyFloor.annotations, []);
});

test("a loading shared read annotates nothing except the Floor's own consumers", () => {
  // Task 8 review 2 n1: with inbox and competence still on their way (data null, no error), the strip's
  // inbox figure and the runs table's actor names are not "not read" yet, they are simply not answered,
  // and the region is loading. Only the Floor annotates a read that has not *succeeded* (fix 1 m2), and
  // since fix 10 B3 it does so for the inbox read it builds its rooms from as well.
  const p = emptyPanels();
  p.status = { data: { ...STATUS, sessions: [{ name: "claude-1", project_id: null }] } as never, error: null, loading: false, completedAt: 900_000 };
  p.runs = { data: RUNS as never, error: null, loading: false, completedAt: 900_000 };
  p.projectRuns = { data: RUNS as never, error: null, loading: false, completedAt: 900_000 };
  // both shared reads are still on their way: no data and no error, so nothing has failed
  assert.equal(p.inbox.data, null);
  assert.equal(p.inbox.error, null);
  assert.equal(p.competence.data, null);
  assert.equal(p.competence.error, null);
  const projects = regionState("projects", p, false);
  assert.deepEqual(projects.annotations, []);
  assert.equal(projects.failed, false);
  // the runs region keeps the competence actor names unannotated while that read is still loading
  assert.deepEqual(regionState("runs", p, false).annotations, []);
  // and the Floor is the one consumer that says so while the read has not succeeded: it draws configured
  // actor names from competence and its rooms and pending counts from the inbox (fix 10 B3)
  assert.deepEqual(regionState("floor", p, false).annotations, [
    { panel: "competence", text: "actor names: not read" },
    { panel: "inbox", text: "pending verdicts: not read" },
  ]);
  // the two inbox regions own that source, so they are loading, never annotated
  for (const region of ["needs", "unanswered"] as const) {
    const s = regionState(region, p, false);
    assert.equal(s.kind, "loading", region);
    assert.deepEqual(s.annotations, [], region);
  }
});

test("failure copy counts regions: inbox alone is 2 of 6, all five sources 6 of 6", () => {
  assert.equal(failureCopy(0), "");
  assert.equal(failureCopy(1), "1 of 6 panels failed to read");
  assert.equal(failureCopy(2), "2 of 6 panels failed to read");
  assert.equal(failureCopy(6), "6 of 6 panels failed to read");
  assert.equal(failedRegionCount(failing("inbox")), 2);
  const all = full();
  for (const panel of ALL_SOURCES) all[panel] = { ...all[panel], error: HTTP_ERROR(panel) };
  assert.deepEqual(failedRegions(all), [...REGIONS]);
  assert.equal(failedRegionCount(all), 6);
  assert.equal(failureCopy(failedRegionCount(all)), "6 of 6 panels failed to read");
  // combinations: status and inbox fail, so Floor and both inbox regions count
  const combo = failing("status");
  combo.inbox = { ...combo.inbox, error: HTTP_ERROR("inbox") };
  assert.deepEqual(failedRegions(combo), ["needs", "unanswered", "floor"]);
  assert.equal(failureCopy(failedRegionCount(combo)), "3 of 6 panels failed to read");
});

test("Projects is loading, not empty, until a status read succeeds (review 1 m1)", () => {
  // projectRuns has answered empty, status has not read yet: the strip cannot claim there are no
  // projects, because the labels live in the status read
  const p = emptyPanels();
  p.projectRuns = { data: RUNS as never, error: null, loading: false, completedAt: 900_000 };
  assert.equal(regionState("projects", p, false).kind, "loading");
  assert.equal(regionState("projects", p, false).failed, false);
  // status failed: the strip is a successful read of its own source with the annotation, and no empty
  // claim, because the labels it would name were never read
  p.status = { ...p.status, error: HTTP_ERROR("status") };
  const failed = regionState("projects", p, false);
  assert.equal(failed.kind, "full");
  assert.equal(failed.failed, false);
  assert.ok(failed.annotations.some((a) => a.panel === "status" && /labels: not read/.test(a.text)));
  assert.equal(failed.annotations.some((a) => a.text === emptyCopy("projects")), false);
  // a successful empty status read is what makes Projects empty — together with the inbox read the
  // strip's cells also come from (Task 13 fix 1 n4: an unread inbox holds the claim back as loading)
  p.status = { ...p.status, error: null, data: STATUS as never, loading: false, completedAt: 1_000_000 };
  p.inbox = { data: INBOX as never, error: null, loading: false, completedAt: 1_000_000 };
  assert.equal(regionState("projects", p, false).kind, "empty");
  // the status read is stale-but-shown (a cached error) and the strip still makes no empty claim
  p.status = { ...p.status, error: HTTP_ERROR("status") };
  assert.equal(regionState("projects", p, false).kind, "full");
  // and an in-flight status read (no data yet) is loading, never empty
  p.status = { data: null, error: null, loading: true, completedAt: null };
  assert.equal(regionState("projects", p, false).kind, "loading");
});

test("a loading region is never a failure; a cached error still is", () => {
  const empty = emptyPanels();
  assert.deepEqual(failedRegions(empty), []);
  for (const region of REGIONS) {
    assert.equal(regionState(region, empty, false).kind, "loading", region);
    assert.equal(regionState(region, empty, false).failed, false, region);
  }
  // a period with no answer at all: no data, no error, but the source is in flight
  const p = full();
  p.status = { ...p.status, loading: true, data: { ...STATUS, sessions: [{ name: "claude-1" }] } as never };
  assert.equal(regionState("floor", p, false).kind, "full"); // the last good read is still shown
  // a failure with data keeps the data and shows it as a cached read
  const cached = failing("status");
  const s = regionState("floor", cached, false);
  assert.equal(s.kind, "cached");
  assert.equal(s.failed, true);
  assert.equal(s.completedAt, 900_000);
  assert.equal(cachedCopy(1_000_000, 900_000), "Last read 1 m ago.");
  assert.equal(cachedCopy(1_000_000, 988_000), "Last read 12 s ago.");
});

test("each region's success-empty state is its own truthful copy", () => {
  assert.equal(emptyCopy("needs"), "Nothing waits on your verdict.");
  assert.equal(emptyCopy("unanswered"),
    "No unanswered messages. A message stays here until its recipient replies.");
  assert.equal(emptyCopy("projects"), "No projects. A session or a run places one here.");
  assert.equal(emptyCopy("floor"), "No rooms. A desk appears when a session reports a project.");
  assert.equal(emptyCopy("runs"), "No seat runs yet.");
  assert.equal(emptyCopy("competence"), "No competence evidence yet.");
  const p = full();
  for (const region of REGIONS) assert.equal(regionState(region, p, false).kind, "empty", region);
});

test("a no-token halt turns every region into the same reopen instruction with no Retry", () => {
  assert.equal(NO_TOKEN_COPY, "No token: open the console with anjir ui.");
  assert.equal(NO_TOKEN_COPY, noTokenCopy("missing"));
  assert.match(NO_TOKEN_COPY, /anjir ui/);
  assert.equal(/retry/i.test(NO_TOKEN_COPY), false);
  const p = full();
  for (const region of REGIONS) {
    const s = regionState(region, p, true);
    assert.equal(s.kind, "no-token", region);
    assert.equal(s.failed, false, region);
    assert.equal(s.error, null, region);
  }
});

test("a missing token and a rejected token get their own copy, chosen by cause (review 1 m7)", () => {
  // DESIGN.md: "Token missing or rejected: every region says why nothing loaded" - so the copy says
  // which of the two happened. Both keep the one next step and no Retry.
  assert.notEqual(noTokenCopy("missing"), noTokenCopy("rejected"));
  assert.equal(noTokenCopy("missing"), "No token: open the console with anjir ui.");
  assert.equal(noTokenCopy("rejected"), "Token rejected: reopen the console with anjir ui.");
  for (const cause of ["missing", "rejected"] as const) {
    assert.match(noTokenCopy(cause), /anjir ui/);
    assert.equal(/retry/i.test(noTokenCopy(cause)), false, cause);
  }
  // the region and the one live region both carry the copy for the cause the page saw
  const p = full();
  for (const cause of ["missing", "rejected"] as const) {
    assert.equal(regionState("floor", p, cause).kind, "no-token");
    assert.equal(regionState("floor", p, cause).noToken, noTokenCopy(cause));
    assert.deepEqual(announcementWithCause(cause), noTokenCopy(cause));
  }
  // the cause comes from the one fact the page holds: a token the module still has was rejected, and a
  // token it never got is missing
  assert.equal(haltCauseFor(null), "missing");
  assert.equal(haltCauseFor("tok"), "rejected");
  // the bare `true` a caller could pass still reads as a missing token
  assert.equal(regionState("floor", p, true).noToken, noTokenCopy("missing"));
});

test("the error copy names the operation, the real elapsed or timeout, and the next step", () => {
  assert.equal(regionName("floor"), "Floor");
  assert.equal(regionName("projects"), "Projects");
  assert.equal(regionErrorTitle("floor"), "Could not read the floor.");
  assert.equal(regionErrorTitle("projects"), "Could not read the project strip.");
  assert.equal(regionErrorTitle("needs"), "Could not read Needs you.");
  const httpError: PanelError = { kind: "http", operation: "status", elapsedMs: 2_500, timeoutMs: TIMEOUT_MS, message: "boom" };
  const http = errorDetail(httpError);
  assert.match(http, /POST \/v1\/status/);
  assert.match(http, /after 3 s/);
  assert.match(http, /boom/);
  assert.match(http, /Retry/);
  const timeout: PanelError = { kind: "timeout", operation: "projectRuns", elapsedMs: TIMEOUT_MS, timeoutMs: TIMEOUT_MS };
  const timed = errorDetail(timeout);
  // the copy derives from TIMEOUT_MS, never the mockup's 10 s or 5 s literal
  assert.match(timed, new RegExp(`within the ${TIMEOUT_MS / 1000} s timeout`));
  assert.equal(timed.includes("10 s"), false);
  assert.equal(timed.includes("5 s"), false);
  assert.match(timed, /limit 200/);
  assert.match(timed, /Retry/);
  // an HTTP error is local: its copy never claims the connection was lost
  assert.equal(/disconnect|lost/i.test(http), false);
  assert.equal(loadingCopy("floor"), "Loading the floor from the ledger.");
});

test("an unavailable count is not zero, and a filter never hides an error", () => {
  assert.equal(hiddenCount("loading", 4), "…");
  assert.equal(hiddenCount("error", 4), "…");
  assert.equal(hiddenCount("cached", 4), "…"); // the last read's count is not current
  assert.equal(hiddenCount("no-token", 4), "…");
  assert.equal(hiddenCount("empty", 0), "0");
  assert.equal(hiddenCount("full", 4), "4");
  assert.equal(filtersEnabled("full"), true);
  assert.equal(filtersEnabled("empty"), true); // hidden-only emptiness leaves the toggle usable
  assert.equal(filtersEnabled("loading"), false);
  assert.equal(filtersEnabled("error"), false);
  assert.equal(filtersEnabled("cached"), false);
  assert.equal(filtersEnabled("no-token"), false);
});

test("Retry routes to the owning source and focuses the right focus target", () => {
  assert.deepEqual(REGIONS.map(retrySource),
    ["inbox", "inbox", "projectRuns", "status", "runs", "competence"]);
  assert.deepEqual(REGIONS.map(focusTargetId), [
    "needs-head", "unanswered-head", "projects-nav", "floor-head", "runs-head", "competence-head",
  ]);
  // the hidden head of Projects is not its focus target: the nav takes focus and draws the ring
  assert.deepEqual(REGIONS.map(regionHeadId), [
    "needs-head", "unanswered-head", "projects-head", "floor-head", "runs-head", "competence-head",
  ]);
  assert.notEqual(focusTargetId("projects"), regionHeadId("projects"));
  // one inbox Retry refreshes its shared consumer as well: both regions own the same source
  assert.equal(retrySource("needs"), retrySource("unanswered"));
  // the Retry click itself: exactly one read of the owning source, never a consumer's
  for (const region of REGIONS) {
    const asked: Panel[] = [];
    assert.equal(retryRegion(region, (p) => asked.push(p)), retrySource(region), region);
    assert.deepEqual(asked, [retrySource(region)], region);
  }
});

test("a room control opens the room only when the Floor is full, else moves focus to the Floor head", () => {
  assert.equal(roomFocusPlan("full", true), "room");
  assert.equal(roomFocusPlan("cached", true), "floor");
  assert.equal(roomFocusPlan("loading", true), "floor");
  assert.equal(roomFocusPlan("empty", true), "floor");
  assert.equal(roomFocusPlan("error", true), "floor");
  assert.equal(roomFocusPlan("no-token", true), "floor");
  assert.equal(roomFocusPlan("full", false), "floor"); // no matching room
});

test("the rail sticks only when it is measured to fit the viewport", () => {
  assert.equal(railFits(700, 800), true);
  assert.equal(railFits(799, 800), true);
  assert.equal(railFits(800, 800), false);
  assert.equal(railFits(1000, 800), false);
});

test("the top line never invents a read age or an event cursor and always names failures", () => {
  assert.equal(topLine({ connected: true, eventsMaxId: 7821, readAt: 988_000, now: 1_000_000, failed: 1 }),
    "Live at event 7821, read 12 s ago; 1 of 6 panels failed to read");
  assert.equal(topLine({ connected: false, eventsMaxId: 7821, readAt: 988_000, now: 1_000_000, failed: 1 }),
    "Last snapshot at event 7821, read 12 s ago; 1 of 6 panels failed to read");
  assert.equal(topLine({ connected: true, eventsMaxId: 7821, readAt: 988_000, now: 1_000_000, failed: 0 }),
    "Live at event 7821, read 12 s ago");
  // all six failed: there is no completed read to date, so no "read N s ago"
  assert.equal(topLine({ connected: true, eventsMaxId: 7821, readAt: null, now: 1_000_000, failed: 6 }),
    "Live at event 7821; 6 of 6 panels failed to read");
  // review 1 B2: the all-six-failed rule lives here, so every consumer (the visible line and the one
  // polite announcement) drops the age, even when a caller passes a completed read
  assert.equal(topLine({ connected: true, eventsMaxId: 7821, readAt: 988_000, now: 1_000_000, failed: 6 }),
    "Live at event 7821; 6 of 6 panels failed to read");
  assert.equal(topLine({ connected: false, eventsMaxId: null, readAt: 988_000, now: 1_000_000, failed: 6 }),
    "Last snapshot; 6 of 6 panels failed to read");
  // no event cursor from health: the line names none
  assert.equal(topLine({ connected: true, eventsMaxId: null, readAt: null, now: 1_000_000, failed: 2 }),
    "Live; 2 of 6 panels failed to read");
  // a failure clause never stacks with the loading clause: the failure says what is wrong, and the
  // region that failed carries its own Retry
  assert.equal(topLine({ connected: true, eventsMaxId: 7821, readAt: 988_000, now: 1_000_000, failed: 1, read: 5 }),
    "Live at event 7821, read 12 s ago; 1 of 6 panels failed to read");
  // a partially read page says how many regions have answered (DESIGN.md States, the timeout copy)
  assert.equal(topLine({ connected: true, eventsMaxId: 7821, readAt: 988_000, now: 1_000_000, failed: 0, read: 1 }),
    "Live at event 7821, read 12 s ago; 1 of 6 panels read; the rest wait for the ledger");
  // nothing has answered yet: the line names no connection, no event and no read age
  assert.equal(topLine({ connected: true, eventsMaxId: 7821, readAt: null, now: 1_000_000, failed: 0, read: 0 }),
    "Waiting for the ledger.");
  assert.equal(regionsRead(full()), 6);
  assert.equal(regionsRead(emptyPanels()), 0);
  assert.equal(readAge(1_000_000, 988_000), "12 s");
  assert.equal(readAge(1_000_000, 900_000), "1 m");
  assert.equal(readAge(1_000_000, 1_000_000 - 7_200_000), "2 h");
});

test("the banner uses the live retry countdown, the held event and the real timeout constant", () => {
  const banner = bannerText({ kind: "disconnected", retryInS: 4 }, 7821);
  assert.match(banner, /4 s/);
  assert.equal(banner.includes("5 s"), false);
  assert.match(banner, /stream was lost/);
  assert.match(banner, /event 7821/);
  assert.equal(/read \d+ s ago/.test(banner), false); // the banner states no read age of its own
  // an unknown cursor names no event instead of inventing one
  const noCursor = bannerText({ kind: "disconnected", retryInS: 1 });
  assert.equal(/event/.test(noCursor), false);
  assert.match(noCursor, /1 s/);
  assert.equal(bannerText({ kind: "ok" }), "");
  // no token is said by every region and by the one live region, not twice in a banner
  assert.equal(bannerText({ kind: "no-token" }), "");
});

test("the one polite announcement carries state only, and never ticks (review 1 B2)", () => {
  const panels = full();
  // the same state says exactly the same thing: a screen reader is not re-announced by a read age that
  // no state change moved, and the announcement has no clock to read one from (review 2 N3)
  const a = announcement({ global: { kind: "ok" }, panels, halted: false, eventsMaxId: 7821 });
  assert.equal(a, announcement({ global: { kind: "ok" }, panels, halted: false, eventsMaxId: 7821 }));
  assert.equal(/read \d+ [smhd] ago/.test(a), false, "the announcement states no read age");
  assert.match(a, /Live at event 7821/);
  // a failure moves it: the state, not a clock, is what the announcement follows
  assert.notEqual(announcement({ global: { kind: "ok" }, panels: failing("status"), halted: false, eventsMaxId: 7821 }), a);
  // the waiting count is state too
  assert.match(announcement({ global: { kind: "ok" }, panels: emptyPanels(), halted: false, eventsMaxId: null }),
    /Waiting for the ledger/);
  // all six failed: the shared rule drops the read age here as well as in the visible top line
  const all = full();
  for (const panel of ALL_SOURCES) all[panel] = { ...all[panel], error: HTTP_ERROR(panel) };
  const allFailed = announcement({ global: { kind: "ok" }, panels: all, halted: false, eventsMaxId: 7821 });
  assert.equal(/read \d+ [smhd] ago/.test(allFailed), false);
  assert.match(allFailed, /6 of 6 panels failed to read/);
  // the banner is state: its live countdown, and the held event
  assert.match(announcement({ global: { kind: "disconnected", retryInS: 4 }, panels, halted: false, eventsMaxId: 7821 }),
    /reconnects in 4 s/);
  // a Retry in flight is state: the region it holds is not counted failed
  const retried = announcement({
    global: { kind: "ok" }, panels: failing("status"), halted: false, eventsMaxId: 7821,
    retrying: new Set<Panel>(["status"]),
  });
  assert.equal(retried.includes("failed to read"), false);
});

test("the announcement carries no clock field at all (review 2 N3)", () => {
  // No caller reads `Announcement.now`, so keeping it would invite a later reader to assume the clock
  // still feeds the announcement. The type is read from the source because `ui/tsconfig.json` covers
  // `src` only, so a test file cannot be type-checked for an excess `now` property.
  const source = readFileSync(new URL("../src/region-state.ts", import.meta.url), "utf8");
  const start = source.indexOf("export type Announcement = {");
  assert.ok(start >= 0, "Announcement is declared");
  const body = source.slice(start, source.indexOf("\n};", start));
  assert.equal(/\bnow\b/.test(body), false, "Announcement declares no now field");
  // and the one live region call site does not hand a clock over either
  assert.equal(/announcement\(\{[^}]*\bnow\b/.test(APP_SOURCE), false, "the page hands the announcement no clock");
});

test("one polite announcement carries the banner and the failure count exactly once", () => {
  const text = announcement({
    global: { kind: "disconnected", retryInS: 4 },
    panels: failing("status"),
    halted: false,
    eventsMaxId: 7821,
  });
  assert.match(text, /retrying in 4 s|reconnects in 4 s/);
  assert.equal(text.match(/failed to read/g)?.length, 1);
  assert.match(text, /1 of 6 panels failed to read/);
  const none = announcement({ global: { kind: "ok" }, panels: full(), halted: false, eventsMaxId: 7821 });
  assert.equal(none.includes("failed to read"), false);
  assert.match(none, /Live at event 7821/);
  const halted = announcement({ global: { kind: "no-token" }, panels: full(), halted: true, eventsMaxId: null });
  assert.equal(halted, NO_TOKEN_COPY);
});

test("the hidden count is unavailable from the view change until its refetch lands (review 1 m5, review 2 N2)", () => {
  // a view change dates its own source: the shown rows stay (R9), but the hidden count belongs to the
  // selection being replaced, so it reads "…" until the answer lands
  const p = full();
  p.status = { ...p.status, data: { ...STATUS, sessions: [{ name: "claude-1" }] } as never, loading: true };
  const dated = new Set<Panel>(["status"]);
  assert.equal(regionState("floor", p, false, undefined, dated).kind, "full");
  assert.equal(regionState("floor", p, false, undefined, dated).stale, true);
  assert.equal(regionState("floor", p, false, undefined, dated).failed, false);
  assert.equal(hiddenCount("full", 3, true), "…");
  // review 2 N2: the mark is taken when the view changes, but the refetch starts in a later
  // setTimeout, so the toggle is already pressed while `loading` is still false and the panel is the
  // very object the mark was taken from. The count is the previous selection's, so it still reads "…".
  const marked = full();
  marked.status = { ...marked.status, data: { ...STATUS, sessions: [{ name: "claude-1" }] } as never };
  let marks = new Map<Panel, SourceMark>([["status", marked.status]]);
  assert.equal(marked.status.loading, false, "the refetch has not started yet");
  assert.equal(dropLanded(marks, marked).size, 1, "an unchanged panel does not end the mark");
  assert.equal(regionState("floor", marked, false, undefined, new Set(marks.keys())).stale, true);
  assert.equal(hiddenCount("full", 3, regionState("floor", marked, false, undefined, new Set(marks.keys())).stale), "…");
  // the answer lands: `dropLanded` removes the mark (a new completedAt), so the count is current again
  const landed: Panels = {
    ...marked,
    status: { data: marked.status.data, error: null, loading: false, completedAt: 1_000_000 },
  };
  marks = new Map(dropLanded(marks, landed));
  assert.equal(marks.size, 0, "a landed answer ends the mark");
  assert.equal(regionState("floor", landed, false, undefined, new Set(marks.keys())).stale, false);
  assert.equal(hiddenCount("full", 3, regionState("floor", landed, false, undefined, new Set(marks.keys())).stale), "3");
  // an ordinary background refresh (nothing dated) keeps printing the count it read
  const refreshing = { ...p, status: { ...p.status, loading: true } };
  assert.equal(regionState("floor", refreshing, false).stale, false);
  assert.equal(hiddenCount("full", 3, regionState("floor", refreshing, false).stale), "3");
  // the same read is current when nothing dated it
  assert.equal(regionState("floor", p, false).stale, false);
  assert.equal(hiddenCount("full", 3, false), "3");
  // a dated source dates only its own regions, never another source's
  assert.equal(regionState("runs", p, false, undefined, dated).stale, false);
  // the default is unchanged for every other caller
  assert.equal(hiddenCount("full", 4), "4");
  assert.equal(hiddenCount("empty", 0), "0");
  assert.equal(hiddenCount("loading", 4), "…");
});

test("the Floor footer shows both hidden figures, even for an empty Floor (m4, D3)", () => {
  const empty = { ...STATUS, hidden_dead_auto: 3 };
  const p = full();
  p.status = { data: empty as never, error: null, loading: false, completedAt: 900_000 };
  assert.equal(regionState("floor", p, false).kind, "empty");
  // R11: the auto-hidden count stays a separate visible figure, and it survives a hidden-only Floor
  assert.equal(floorAutoCopy("empty", 3), "The ledger read also leaves out 3 old auto sessions; the 7-day filter does not bring them back.");
  assert.equal(floorAutoCopy("full", 3), floorAutoCopy("empty", 3));
  // an unreadable source is "…", never a zero
  assert.equal(floorAutoCopy("loading", null), "The ledger read also leaves out … old auto sessions; the 7-day filter does not bring them back.");
  assert.equal(floorAutoCopy("error", null), floorAutoCopy("loading", null));
  assert.equal(floorAutoCopy("no-token", 3), "The ledger read also leaves out … old auto sessions; the 7-day filter does not bring them back.");
  // D3: the age-hidden dead sessions are the footer's first line, with the Floor's own real sum
  assert.equal(floorHiddenCopy("full", 2), "Also hidden: 2 dead sessions the 7-day cutoff keeps out of the desks.");
  assert.equal(floorHiddenCopy("empty", 0), "Also hidden: 0 dead sessions the 7-day cutoff keeps out of the desks.");
  assert.equal(floorHiddenCopy("loading", 2), "Also hidden: … dead sessions the 7-day cutoff keeps out of the desks.");
  // the page draws both lines in the Floor body (FloorRooms), not in a controls row
  const floorBlock = APP_SOURCE.slice(APP_SOURCE.indexOf('region="floor"'), APP_SOURCE.indexOf('region="runs"'));
  assert.equal(/controls=\{/.test(floorBlock), false, "the Floor has no controls row any more");
  assert.equal(/autoHiddenCopy/.test(floorBlock), false, "the old controls-row figure is gone");
  // the rendered footer itself is pinned by the B1 behaviour test below (fix 10 n1), not by source text
});

test("Retry keeps its loading state until an outcome lands, not until the read starts (B1)", () => {
  // The whole lifecycle the review named, driven by the shipped rule: a failed status source, the click,
  // the retried read's own `{...s, loading: true}` publication (which keeps the old error and completed
  // time), a new error, and finally a success.
  const failed = failing("status");
  // 1. before the click: the region is the failure, counted
  assert.equal(regionState("floor", failed, false).kind, "cached");
  assert.equal(failedRegionCount(failed), 1);
  // 2. the click marks the source at its current snapshot
  let marks = new Map<Panel, SourceMark>([["status", failed.status]]);
  const retrying = (): ReadonlySet<Panel> => new Set(marks.keys());
  assert.equal(regionState("floor", failed, false, retrying()).kind, "loading");
  assert.equal(failedRegionCount(failed, retrying()), 0, "the old error is not counted while the read is on its way");
  // 3. the retried read starts: `fetchPanel` publishes only `loading: true`, keeping error + completedAt
  const started: Panels = { ...failed, status: { ...failed.status, loading: true } };
  marks = new Map(dropLanded(marks, started));
  assert.equal(marks.size, 1, "the loading publication does not end the mark");
  assert.equal(regionState("floor", started, false, retrying()).kind, "loading");
  assert.equal(regionState("floor", started, false, retrying()).failed, false);
  assert.equal(failedRegionCount(started, retrying()), 0, "a retried read in flight is still not a failure");
  // 4. a timeout lands: its own error object is an outcome, so the mark goes and the failure counts
  const timedOut: Panels = {
    ...started,
    status: { ...started.status, loading: true, error: { kind: "timeout", operation: "status", elapsedMs: TIMEOUT_MS, timeoutMs: TIMEOUT_MS } },
  };
  marks = new Map(dropLanded(marks, timedOut));
  assert.equal(marks.size, 0, "a new error ends the mark");
  assert.equal(regionState("floor", timedOut, false, retrying()).kind, "cached");
  assert.equal(failedRegionCount(timedOut, retrying()), 1, "and the new error is counted again");
  // 5. the retried read answers: the region is full again, with no failure anywhere
  const read: Panels = {
    ...timedOut,
    status: { data: { ...STATUS, sessions: [{ name: "claude-1" }] } as never, error: null, loading: false, completedAt: 1_000_000 },
  };
  marks = new Map(dropLanded(marks, read));
  assert.equal(regionState("floor", read, false, retrying()).kind, "full");
  assert.equal(failedRegionCount(read, retrying()), 0);
  // and a success also ends a mark taken while the source was already loading
  const inflight = new Map<Panel, SourceMark>([["status", started.status]]);
  assert.equal(dropLanded(inflight, read).size, 0);
});

test("Retry shows the owning region loading at once and stops counting its old error", () => {
  const p = failing("status");
  const retrying = new Set<Panel>(["status"]);
  const s = regionState("floor", p, false, retrying);
  assert.equal(s.kind, "loading");
  assert.equal(s.failed, false);
  assert.deepEqual(failedRegions(p, retrying), []);
  assert.equal(failedRegionCount(p, retrying), 0);
  // the other regions are untouched, and a consumer of the same source keeps its annotation
  assert.deepEqual(failedRegions(failing("inbox"), new Set<Panel>(["status"])), ["needs", "unanswered"]);
  const both = failing("status");
  both.inbox = { ...both.inbox, error: HTTP_ERROR("inbox") };
  assert.deepEqual(failedRegions(both, new Set<Panel>(["status"])), ["needs", "unanswered"]);
  // one inbox Retry covers both of its regions
  assert.equal(regionState("needs", both, false, new Set<Panel>(["inbox"])).kind, "loading");
  assert.equal(regionState("unanswered", both, false, new Set<Panel>(["inbox"])).kind, "loading");
  assert.deepEqual(failedRegions(both, new Set<Panel>(["inbox"])), ["floor"]);
});

// ---- Task 9 (spec R9, R11; AC10, AC11): the Unanswered region's own state ----
//
// Task 7 review 1 m4, Unanswered half: the region's body depends on the unanswered half of the inbox read
// alone, so a read whose Needs you half is empty still shows its rows and its figures; and a hidden-only
// read is `empty` with the hidden count and a toggle that is still operable, so the operator is never
// trapped with every row hidden (R9).

function t9Inbox(p: {
  messages?: unknown[]; more?: number; hidden_old?: number; items?: unknown[]; not_migrated?: boolean;
}): Panels {
  const pn = emptyPanels();
  pn.status = { data: STATUS as never, error: null, loading: false, completedAt: 900_000 };
  pn.inbox = {
    data: {
      now: 1_000_000,
      open_verdicts: { items: p.items ?? [], not_migrated: p.not_migrated ?? false },
      unanswered: { items: p.messages ?? [], more: p.more ?? 0, hidden_old: p.hidden_old ?? 0 },
    } as never,
    error: null, loading: false, completedAt: 900_000,
  };
  return pn;
}

test("Unanswered shows its rows and figures with no verdict, and a hidden-only read stays operable (m4)", () => {
  // no open verdict, two returned messages: the region is full and the rows are there
  const rowsOnly = t9Inbox({
    messages: [
      { msg_id: "m1", conv_id: "c", project_id: "p", sender: "a", sender_kind: null, recipient: "b",
        recipient_kind: null, state: "stale", updated_at: null, body: "hi" },
      { msg_id: "m2", conv_id: "c", project_id: null, sender: "c", sender_kind: null, recipient: "d",
        recipient_kind: null, state: "seen", updated_at: null, body: null },
    ],
    more: 3, hidden_old: 7,
  });
  assert.deepEqual(rowsOnly.inbox.data?.open_verdicts.items, []);
  assert.equal(regionState("unanswered", rowsOnly, false).kind, "full");
  assert.equal(messageRows(rowsOnly.inbox.data, null).length, 2);
  assert.deepEqual(unansweredFigures("full", false, rowsOnly.inbox.data),
    { recent: "2", older: "0", hiddenOld: "7", more: "3" });
  // the Needs you half reads a neutral 0 waiting from the same read, never an age
  assert.deepEqual(waitingReading(rowsOnly.inbox.data), { value: "0", unit: "waiting", waiting: false, known: true });
  // a hidden-only read (every row hidden by the age toggle) is empty, keeps its hidden count, and leaves
  // its toggle enabled so the operator can fetch the actual rows
  const hiddenOnly = t9Inbox({ messages: [], more: 0, hidden_old: 31 });
  const s = regionState("unanswered", hiddenOnly, false);
  assert.equal(s.kind, "empty");
  assert.equal(s.failed, false);
  assert.equal(hiddenCount(s.kind, 31, s.stale), "31");
  assert.equal(filtersEnabled(s.kind), true);
  assert.deepEqual(unansweredFigures(s.kind, s.stale, hiddenOnly.inbox.data),
    { recent: "0", older: "0", hiddenOld: "31", more: "0" });
  // a read that returned only overflow past the cap is not the empty claim either: it has rows to show
  // behind the toggle
  const overflowOnly = t9Inbox({ messages: [], more: 4, hidden_old: 0 });
  assert.equal(regionState("unanswered", overflowOnly, false).kind, "full");
  // a failed read is still a failure whatever the figures would say: a filter never hides the error
  const failed = t9Inbox({ messages: [], hidden_old: 31 });
  failed.inbox = { ...failed.inbox, error: HTTP_ERROR("inbox") };
  assert.equal(regionState("unanswered", failed, false).kind, "cached");
  assert.equal(failedRegionCount(failed), 2);
  assert.deepEqual(unansweredFigures("cached", false, failed.inbox.data),
    { recent: "…", older: "…", hiddenOld: "…", more: "…" });
});

// ---- Task 9 fix 1 (review 1 B1, B3, m3): the not-migrated read, the Floor's gated annotation, and the
// project-label consumer annotation ----

test("a not-migrated Needs you is never the empty claim: the region says the verdicts were not read (B1)", () => {
  // Task 9 review 1 B1: `open_verdicts.not_migrated` means the verdict query raised on a read-only reader
  // of an unmigrated ledger, so no pending verdict was read (`anjirlib/core/views.py:190-207`). The region
  // must not print "Nothing waits on your verdict." for a read that never answered; it keeps its body and
  // `isEmpty("needs")` is false, which is the Region wrapper's own empty claim.
  const p = t9Inbox({ not_migrated: true });
  const needs = regionState("needs", p, false);
  assert.notEqual(needs.kind, "empty");
  assert.equal(needs.kind, "full");
  assert.equal(needs.failed, false);
  // the wait is the unknown figure, so the page never prints "0 waiting" and never turns amber
  assert.deepEqual(waitingFigure(needs.kind, needs.stale, p.inbox.data),
    { value: "…", unit: "waiting", waiting: false, known: false });
  // the same read with the flag false is a genuine empty read
  assert.equal(regionState("needs", t9Inbox({}), false).kind, "empty");
  // the Unanswered half of the same read is unaffected: it read its own rows
  assert.equal(regionState("unanswered", p, false).kind, "empty");
});

test("the Floor annotates actor names only when it draws desks: never loading, failed-without-data or empty (B3)", () => {
  // Task 8 review 2 n2, pinned for every kind it names (Task 9 review 1 B3). `Region` renders
  // `<Annotations>` in every kind, so an ungated annotation would qualify a body that is not on the page.
  const competenceUnread = () => {
    const p = t9Inbox({});
    p.competence = { data: null, error: null, loading: true, completedAt: null };
    return p;
  };
  // loading: the status read has not answered either, so the Floor is loading and draws no desk
  const loading = competenceUnread();
  loading.status = { data: null, error: null, loading: true, completedAt: null };
  assert.equal(regionState("floor", loading, false).kind, "loading");
  assert.deepEqual(regionState("floor", loading, false).annotations, []);
  // failed without data: `error`, no desk drawn
  const failed = competenceUnread();
  failed.status = { data: null, error: HTTP_ERROR("status"), loading: false, completedAt: null };
  assert.equal(regionState("floor", failed, false).kind, "error");
  assert.deepEqual(regionState("floor", failed, false).annotations, []);
  // cached: the last good status read keeps its desks, so the annotation belongs here
  const cached = competenceUnread();
  cached.status = {
    data: { ...STATUS, sessions: [{ name: "claude-1", project_id: null, seat: null, alive: "alive" }] } as never,
    error: HTTP_ERROR("status"), loading: false, completedAt: 900_000,
  };
  assert.equal(regionState("floor", cached, false).kind, "cached");
  assert.deepEqual(regionState("floor", cached, false).annotations,
    [{ panel: "competence", text: "actor names: not read" }]);
  // and a full Floor with a failed competence read keeps it too (the fix 1 m2 case, re-pinned here)
  const fullFloor = competenceUnread();
  fullFloor.status = {
    data: { ...STATUS, sessions: [{ name: "claude-1", project_id: null, seat: null, alive: "alive" }] } as never,
    error: null, loading: false, completedAt: 900_000,
  };
  fullFloor.competence = { data: null, error: HTTP_ERROR("competence"), loading: false, completedAt: null };
  assert.equal(regionState("floor", fullFloor, false).kind, "full");
  assert.deepEqual(regionState("floor", fullFloor, false).annotations,
    [{ panel: "competence", text: "actor names: not read" }]);
});

test("Needs you and Unanswered carry the status annotation when the project labels were not read (m3)", () => {
  // Task 9 review 1 m3: both regions name a project through the one label map from the status read, so a
  // failed status read leaves a fallback key where a label would be. R10 "label the map as not read when
  // failed" and R8's table name "project labels" as a status consumer, so both regions annotate it the way
  // Projects does: an annotation, not a failure (the owning region of status is the Floor alone).
  assert.deepEqual(regionAnnotations("needs"), ["status"]);
  assert.deepEqual(regionAnnotations("unanswered"), ["status"]);
  const withRows = t9Inbox({
    items: [{ msg_id: "v1", conv_id: "c", project_id: "p", kind: "pending", sender: "a", sender_kind: null,
      recipient: "b", recipient_kind: null, updated_at: 999_999_000 }],
    messages: [{ msg_id: "m1", conv_id: "c", project_id: "p", sender: "a", sender_kind: null,
      recipient: "b", recipient_kind: null, state: "stale", updated_at: null, body: "hi" }],
  });
  withRows.status = { data: null, error: HTTP_ERROR("status"), loading: false, completedAt: null };
  for (const region of ["needs", "unanswered"] as const) {
    const s = regionState(region, withRows, false);
    assert.equal(s.kind, "full", region);
    assert.equal(s.failed, false, region);
    assert.deepEqual(s.annotations, [{ panel: "status", text: "project labels: not read" }], region);
  }
  assert.deepEqual(failedRegions(withRows), ["floor"]);
  // the annotation is the Projects rule, not the Floor's desk-bound one (review 2 n2): it qualifies the
  // label map itself, so it is there whatever kind the region is in, an empty read included
  const emptyInbox = t9Inbox({});
  emptyInbox.status = { data: null, error: HTTP_ERROR("status"), loading: false, completedAt: null };
  for (const region of ["needs", "unanswered"] as const) {
    const s = regionState(region, emptyInbox, false);
    assert.equal(s.kind, "empty", region);
    assert.deepEqual(s.annotations, [{ panel: "status", text: "project labels: not read" }], region);
  }
  // Task 8 review 2 n1's rule kept: a status read that is only loading annotates nothing, in either region
  const loadingStatus = t9Inbox({ messages: [{ msg_id: "m1", conv_id: "c", project_id: "p", sender: "a",
    sender_kind: null, recipient: "b", recipient_kind: null, state: "stale", updated_at: null, body: "hi" }] });
  loadingStatus.status = { data: null, error: null, loading: true, completedAt: null };
  for (const region of ["needs", "unanswered"] as const) {
    assert.deepEqual(regionState(region, loadingStatus, false).annotations, [], region);
  }
  // a successful status read annotates nothing at all
  for (const region of ["needs", "unanswered"] as const) {
    assert.deepEqual(regionState(region, t9Inbox({}), false).annotations, [], region);
  }
});

// ---- the page markup's own contract, as far as a node test can read it ----
//
// The browser rows of Task 7 belong to the pm and the behavior verifier (plan finding 6). What a node
// test can still pin is that the shipped page renders the six regions in source order, with the two
// inbox regions first inside the left rail, and that every script focus target exists on it.


const APP_SOURCE = readFileSync(new URL("../src/App.tsx", import.meta.url), "utf8");

test("the page renders the six regions in source order, with Needs you and Unanswered in the left rail", () => {
  const rendered = [...APP_SOURCE.matchAll(/<Region\s+region="([a-z]+)"/g)].map((m) => m[1]);
  assert.deepEqual(rendered, [...REGIONS]);
  const rail = APP_SOURCE.slice(APP_SOURCE.indexOf('className="rail"'), APP_SOURCE.indexOf('className="maincol"'));
  assert.match(rail, /region="needs"/);
  assert.match(rail, /region="unanswered"/);
  for (const region of ["projects", "floor", "runs", "competence"] as const) {
    assert.equal(rail.includes(`region="${region}"`), false, `${region} is not in the rail`);
  }
  // Competence is the last panel of the main column (DESIGN.md layout)
  const maincol = APP_SOURCE.slice(APP_SOURCE.indexOf('className="maincol"'));
  const last = [...maincol.matchAll(/<Region\s+region="([a-z]+)"/g)].at(-1);
  assert.equal(last?.[1], "competence");
  // the skip control exists and lands on main, which takes focus itself
  assert.match(APP_SOURCE, /className="skip"[^>]*onClick=\{focusMain\}/);
  assert.match(APP_SOURCE, /id=\{MAIN_ID\}/);
  assert.match(APP_SOURCE, /tabIndex=\{-1\}/);
  // one polite live region, and no duplicate alert role anywhere
  assert.equal((APP_SOURCE.match(/aria-live=/g) ?? []).length, 1, "one polite live region");
  assert.match(APP_SOURCE, /role="status"/);
  assert.equal(/role="alert"/.test(APP_SOURCE), false);
  assert.equal((APP_SOURCE.match(/aria-live="polite"/g) ?? []).length, 1);
});

test("focus helpers are safe with no document and name the elements the page renders", () => {
  assert.equal(MAIN_ID, "main");
  assert.equal(focusDestinationId("room", "room-x"), "room-x");
  assert.equal(focusDestinationId("room", null), "floor-head");
  assert.equal(focusDestinationId("floor", "room-x"), "floor-head");
  // node has no document: every helper reports honestly instead of throwing, so the fallback runs
  assert.equal(focusElement("floor-head"), false);
  focusMain();
  focusRegion("projects"); // projects' target is its nav, not its hidden head
  focusRoomOrFloor("room", "room-x"); // no room on the page: falls back to the Floor head
  focusRoomOrFloor("floor", null);
  // the ids the model hands out are the ids the page actually renders
  assert.match(APP_SOURCE, /id="projects-nav"/);
  assert.equal(focusTargetId("projects"), "projects-nav");
  assert.equal(MAIN_ID, "main");
  assert.match(APP_SOURCE, /id=\{MAIN_ID\}/);
});

test("every combination of failed sources counts exactly its owning regions, 32 combinations", () => {
  const owned: Record<Panel, number> = { status: 1, inbox: 2, runs: 1, projectRuns: 1, competence: 1 };
  for (let mask = 0; mask < 32; mask++) {
    const p = full();
    const failed: Panel[] = [];
    ALL_SOURCES.forEach((panel, i) => {
      if ((mask & (1 << i)) === 0) return;
      failed.push(panel);
      p[panel] = { ...p[panel], error: HTTP_ERROR(panel) };
    });
    const want = failed.reduce((n, panel) => n + owned[panel], 0);
    assert.equal(failedRegionCount(p), want, `mask ${mask}`);
    assert.equal(failureCopy(failedRegionCount(p)), want === 0 ? "" : `${want} of 6 panels failed to read`, `mask ${mask}`);
    // the regions in error are exactly the owners of the failed sources, in source order
    const wantRegions = REGIONS.filter((r) => failed.includes(regionOwner(r)));
    assert.deepEqual(failedRegions(p), wantRegions, `mask ${mask}`);
    // and a loaded source whose data is still there never becomes an extra failure
    for (const region of REGIONS) {
      if (wantRegions.includes(region)) continue;
      assert.notEqual(regionState(region, p, false).kind, "error", `mask ${mask} at ${region}`);
    }
  }
});

// ---- Task 8 (spec R10, R11; AC11): the two regions' empty claims follow the derivation ----
//
// Projects and Floor no longer decide emptiness from a raw row count: a project can be a strip cell
// because a run or a verdict names it, and a Floor room can exist because only the age-hidden evidence
// names it. `regionState` asks the same node-tested derivation the panels render (spec m10), so the empty
// copy and the body can never disagree.

const T8_SHA = "0123456789abcdef0123456789abcdef01234567";

function t8Panels(status: Record<string, unknown>, projectRuns: Record<string, unknown> = { runs: [] }): Panels {
  const p = emptyPanels();
  p.status = { data: status as never, error: null, loading: false, completedAt: 900_000 };
  p.inbox = { data: INBOX as never, error: null, loading: false, completedAt: 900_000 };
  p.projectRuns = { data: projectRuns as never, error: null, loading: false, completedAt: 900_000 };
  return p;
}

test("Projects is full when only a run names a project, and empty only when the derivation has none", () => {
  // R10: a project present only in a run is a strip cell through the display-key fallback
  const runOnly = t8Panels(
    { now: 1_000_000, projects: [], sessions: [], hidden_dead_auto: 0, hidden_dead_old: [] },
    { runs: [{ id: "run-1", project_id: T8_SHA }] },
  );
  assert.equal(regionState("projects", runOnly, false).kind, "full");
  assert.equal(buildProjects(runOnly.status.data, runOnly.inbox.data, runOnly.projectRuns.data).length, 1);
  // and the interim rule would have missed it: no map entry, no project run "projects" list
  assert.equal(regionState("projects", runOnly, false).failed, false);
  // nothing anywhere: the empty claim
  const none = t8Panels({ now: 1_000_000, projects: [], sessions: [], hidden_dead_auto: 0, hidden_dead_old: [] });
  assert.equal(regionState("projects", none, false).kind, "empty");
  assert.equal(buildProjects(none.status.data, none.inbox.data, none.projectRuns.data).length, 0);
});

test("an all-hidden Floor is full: its rooms keep their labels and counts, not the empty claim", () => {
  // R10/R11: a room exists for per-project hidden evidence, so the Floor is not the "No rooms" state
  const hiddenOnly = t8Panels({
    now: 1_000_000, projects: [], sessions: [], hidden_dead_auto: 2,
    hidden_dead_old: [{ project_id: T8_SHA, count: 3 }],
  });
  const state = regionState("floor", hiddenOnly, false);
  assert.equal(state.kind, "full");
  assert.equal(state.failed, false);
  const floor = buildFloor(hiddenOnly.status.data, null);
  assert.deepEqual(floor.rooms.map((r) => [r.label, r.desks.length, r.hidden]), [[T8_SHA.slice(0, 12), 0, 3]]);
  assert.equal(floor.totalHidden, 3);
  // R11: the toolbar figure is this same total, i.e. the sum of the room counts plus the null group
  const ageHidden = (hiddenOnly.status.data as unknown as { hidden_dead_old: { count: number }[] })
    .hidden_dead_old.reduce((n, e) => n + e.count, 0);
  assert.equal(floor.totalHidden, ageHidden);
  assert.equal(floor.rooms.reduce((n, r) => n + r.hidden, 0), ageHidden);
  // and the auto-hidden count is its own figure, outside that sum
  assert.equal(floor.hiddenAuto, 2);
  // no sessions and no hidden evidence is the empty Floor
  const empty = t8Panels({ now: 1_000_000, projects: [], sessions: [], hidden_dead_auto: 0, hidden_dead_old: [] });
  assert.equal(regionState("floor", empty, false).kind, "empty");
});

test("a Floor whose competence read is not successful says so, and never falls back to the status actor (fix 1 m2)", () => {
  // R13/DESIGN.md Names: a configured actor's name comes from Competence. While that read is loading or
  // failed, the desk shows the bare id, which must not read as "unconfigured", so the Floor annotates the
  // unread source. The status payload's own `actor` field is never used as a name: one source, one rule.
  const status = {
    now: 1_000_000,
    projects: [],
    sessions: [{ name: "claude-1", project_id: null, seat: "code-writer", actor: "code-writer-budget",
      actor_id: "code-writer-budget", alive: "alive", model: "m", last_seen: 1_000_000 }],
    hidden_dead_auto: 0,
    hidden_dead_old: [],
  };
  const p = t8Panels(status);
  // the competence read is still on its way
  const loading = regionState("floor", p, false);
  assert.equal(loading.kind, "full");
  assert.equal(loading.failed, false);
  assert.deepEqual(loading.annotations, [{ panel: "competence", text: "actor names: not read" }]);
  // and a failed one says the same, once
  p.competence = { data: null, error: HTTP_ERROR("competence"), loading: false, completedAt: null };
  const failed = regionState("floor", p, false);
  assert.deepEqual(failed.annotations, [{ panel: "competence", text: "actor names: not read" }]);
  assert.equal(failed.failed, false);
  // a successful competence read (even an empty actor list) drops the annotation
  p.competence = { data: COMPETENCE as never, error: null, loading: false, completedAt: 1_000_000 };
  assert.deepEqual(regionState("floor", p, false).annotations, []);
  // the status `actor` field is not a name source: with competence unread the desk keeps the bare id
  const desks = buildFloor(status as never, null).rooms[0].desks;
  assert.deepEqual(desks[0].actor, { kind: "id", id: "code-writer-budget" });
});

// ---- Task 10 (Task 9 review 2 n3): the strip's pending figure on an unread verdict queue ----

test("a not-migrated verdict read makes the strip's pending figure unknown and never an empty claim", () => {
  // Task 9 review 2 n3: the Projects strip reads its pending count from the inbox read, so a verdict queue
  // the ledger could not read must not show 0 there either. The rule lives in the one node-tested
  // derivation (`buildProjects`), and this matrix pins it through the page's own state query: whatever kind
  // the Projects region is in, every cell's pending figure is unavailable ("…"), never a read that happened.
  const status = {
    now: 1_000_000,
    projects: [{ project_id: "p", label: "p" }, { project_id: "q", label: "q" }],
    sessions: [{ name: "claude-1", project_id: "p", seat: null, alive: "alive", model: "m", last_seen: null }],
    hidden_dead_auto: 0,
    hidden_dead_old: [],
  };
  const read = (notMigrated: boolean, items: { project_id: string | null; kind: "block" | "pending" }[] = []) => {
    const p = emptyPanels();
    p.status = { data: status as never, error: null, loading: false, completedAt: 900_000 };
    p.inbox = {
      data: {
        now: 1_000_000,
        open_verdicts: { items, not_migrated: notMigrated },
        unanswered: { items: [], more: 0, hidden_old: 0 },
      } as never,
      error: null, loading: false, completedAt: 900_000,
    };
    p.projectRuns = { data: RUNS as never, error: null, loading: false, completedAt: 900_000 };
    return p;
  };

  // full: a returned block still counts, and pending is unknown
  const fullRead = read(true, [{ project_id: "p", kind: "block" }]);
  const fullState = regionState("projects", fullRead, false);
  assert.equal(fullState.kind, "full");
  // R3.1 Task 13 fix 16 (review 7 B1): the annotation qualifies the populated strip too, so it must not
  // depend on the region being empty. It sits beside the strip in the wrapper's own markup.
  assert.deepEqual(fullState.annotations, [{ panel: "inbox", text: "blocks and pending: not read" }]);
  const fullCells = buildProjects(fullRead.status.data, fullRead.inbox.data, fullRead.projectRuns.data);
  assert.deepEqual(fullCells.map((c) => [c.projectId, c.blocks, c.pending]), [["p", 1, null], ["q", 0, null]]);
  const fullMarkup = renderToStaticMarkup(Region({
    region: "projects", view: { state: fullState, now: 1_000_000 }, onRetry: () => undefined,
    frame: createElement("ul", { className: "strip" }, "p"), children: () => null,
  }));
  assert.match(fullMarkup, /class="strip"/, "the populated strip is drawn");
  assert.match(fullMarkup, /blocks and pending: not read/, "the annotation stays beside the populated strip");
  assert.equal(/No projects\./.test(fullMarkup), false);

  // cached: the same derivation under a failed strip read (the strip's own source is projectRuns, so a
  // failed inbox read is only an annotation there)
  const cachedRead = read(true, [{ project_id: "p", kind: "block" }]);
  cachedRead.projectRuns = { ...cachedRead.projectRuns, error: HTTP_ERROR("projectRuns") };
  const cachedState = regionState("projects", cachedRead, false);
  assert.equal(cachedState.kind, "cached");
  assert.deepEqual(cachedState.annotations, [{ panel: "inbox", text: "blocks and pending: not read" }]);
  const cachedCells = buildProjects(cachedRead.status.data, cachedRead.inbox.data, cachedRead.projectRuns.data);
  assert.deepEqual(cachedCells.map((c) => [c.projectId, c.blocks, c.pending]), [["p", 1, null], ["q", 0, null]]);
  const cachedMarkup = renderToStaticMarkup(Region({
    region: "projects", view: { state: cachedState, now: 1_000_000 }, onRetry: () => undefined,
    frame: createElement("ul", { className: "strip" }, "p"), children: () => null,
  }));
  assert.match(cachedMarkup, /class="region-error"/, "the cached error is drawn");
  assert.match(cachedMarkup, /blocks and pending: not read/, "the annotation stays beside the cached error");

  // no project evidence anywhere: the derivation has no cell, but an unread (not-migrated) verdict half is
  // not an empty success (Task 13 fix 15). The region is full with the annotation instead of the empty
  // claim, so it never says there are no projects from a source it could not read.
  const emptyRead = read(true);
  emptyRead.status = {
    data: { ...status, projects: [], sessions: [] } as never, error: null, loading: false, completedAt: 900_000,
  };
  assert.deepEqual(buildProjects(emptyRead.status.data, emptyRead.inbox.data, emptyRead.projectRuns.data), []);
  const emptyState = regionState("projects", emptyRead, false);
  assert.equal(emptyState.kind, "full");
  assert.deepEqual(emptyState.annotations, [{ panel: "inbox", text: "blocks and pending: not read" }]);

  // a migrated read is the normal count, so the rule is the flag and not the shape of the answer
  const migrated = read(false, [{ project_id: "p", kind: "block" }, { project_id: "p", kind: "pending" }]);
  const migratedCells = buildProjects(migrated.status.data, migrated.inbox.data, migrated.projectRuns.data);
  assert.deepEqual(migratedCells.map((c) => [c.projectId, c.blocks, c.pending]), [["p", 1, 1], ["q", 0, 0]]);
  // R3.1 Task 13 fix 16 (review 7 B1): a migrated populated read is the control: the strip's cells are
  // drawn and there is no inbox annotation to qualify a source that delivered.
  const migratedState = regionState("projects", migrated, false);
  assert.equal(migratedState.kind, "full");
  assert.deepEqual(migratedState.annotations, []);
  const migratedMarkup = renderToStaticMarkup(Region({
    region: "projects", view: { state: migratedState, now: 1_000_000 }, onRetry: () => undefined,
    frame: createElement("ul", { className: "strip" }, "p"), children: () => null,
  }));
  assert.match(migratedMarkup, /class="strip"/, "the migrated strip is drawn");
  assert.equal(/blocks and pending: not read/.test(migratedMarkup), false, "a migrated read is not annotated");

  // and the region is neither failed nor empty for this read: nothing went wrong with the strip's own source
  const s = regionState("projects", fullRead, false);
  assert.equal(s.failed, false);
  assert.deepEqual(failedRegions(fullRead), []);
});

// ---- R3.1 Task 12 fix 3 (D1, D4): the top panel and the region head rows ----

test("the top panel's second line carries the two hidden counts, and an unread one says so in words", () => {
  // docs/design/r3-1-final.html line 404: "Hidden by the 7-day cutoff: 14 dead sessions, 31 unanswered
  // messages." The figures are the toggles' own, so the line and the toggles can never disagree.
  assert.equal(filterNote("14", false, "31", false),
    "Hidden by the 7-day cutoff: 14 dead sessions, 31 unanswered messages.");
  // a pressed toggle has already asked for the rows, so its side counts 0 hidden
  assert.equal(filterNote("14", true, "31", false),
    "Hidden by the 7-day cutoff: 0 dead sessions, 31 unanswered messages.");
  assert.equal(filterNote("0", false, "0", false),
    "Hidden by the 7-day cutoff: 0 dead sessions, 0 unanswered messages.");
  // an unread figure is said in words rather than printed as "…" like a count (R9). Fix 9 m4: a failed,
  // cached, no-token or stale figure is not one that is still on its way, so the copy does not promise a
  // read that is not coming.
  assert.equal(filterNote("…", false, "31", false),
    "Hidden by the 7-day cutoff: dead sessions: count unavailable, 31 unanswered messages.");
  assert.equal(filterNote("14", false, "…", false),
    "Hidden by the 7-day cutoff: 14 dead sessions, unanswered messages: count unavailable.");
});

test("the top panel holds the title, the live line, the scheme segment and both age toggles, and the regions hold none", () => {
  // D1: h1 "anjir office", the live line on the title line, the controls at the right, and the hidden
  // counts on the second line (docs/design/r3-1-final.html lines 389-405).
  const top = APP_SOURCE.slice(APP_SOURCE.indexOf('<header className="top">'), APP_SOURCE.indexOf("</header>"));
  assert.match(top, /<h1>anjir office<\/h1>/);
  assert.match(top, /className="top-line"/);
  assert.match(top, /<div className="controls">/);
  assert.match(top, /<SchemeControl value=\{view\.scheme\} onChange=\{onScheme\} \/>/);
  assert.match(top, /id="filter-dead"/);
  assert.match(top, /id="filter-old"/);
  assert.match(top, /className="filter-note"/);
  assert.match(top, /filterNote\(/);
  // the toggles left the two regions, and the scheme segment left the footer
  const floor = APP_SOURCE.slice(APP_SOURCE.indexOf('region="floor"'), APP_SOURCE.indexOf('region="runs"'));
  assert.equal(/ShowAllToggle/.test(floor), false, "the dead toggle left the Floor");
  const unanswered = APP_SOURCE.slice(APP_SOURCE.indexOf('region="unanswered"'), APP_SOURCE.indexOf('region="projects"'));
  assert.equal(/ShowAllToggle/.test(unanswered), false, "the message toggle left Unanswered");
  const footer = APP_SOURCE.slice(APP_SOURCE.indexOf('<footer className="footer">'));
  assert.equal(/SchemeControl/.test(footer), false, "the scheme segment left the footer");
  // the auto-hidden figure stays its own visible line, now in the Floor footer (R11, D3)
  assert.equal(/autoHiddenCopy/.test(floor), false, "the controls-row figure left the Floor");
  assert.match(readFileSync(new URL("../src/components/floor.tsx", import.meta.url), "utf8"), /floorAutoCopy\(/);
});

test("every region head carries the mockup's real summary, and the head row draws the rule under it", () => {
  // D4: title left, real summary right, rule under (docs/design/r3-1-final.html lines 424-433).
  const needs = APP_SOURCE.slice(APP_SOURCE.indexOf('region="needs"'), APP_SOURCE.indexOf('region="unanswered"'));
  assert.match(APP_SOURCE, /const needsChipText = needsChip\(states\.needs\.kind, states\.needs\.stale, panels\.inbox\.data\);/);
  // the chip is amber only for a known pending count, so the amber never marks a wait the page did not read
  assert.match(APP_SOURCE, /const waitingChip = \/\^\[1-9\]\/\.test\(needsChipText\);/);
  assert.match(needs, /chip\$\{waitingChip \? " chip--wait" : ""\}/);
  assert.match(needs, /\{needsChipText\}/);
  const unanswered = APP_SOURCE.slice(APP_SOURCE.indexOf('region="unanswered"'), APP_SOURCE.indexOf('region="projects"'));
  assert.match(unanswered, /meta=\{unansweredMeta\(/);
  const floor = APP_SOURCE.slice(APP_SOURCE.indexOf('region="floor"'), APP_SOURCE.indexOf('region="runs"'));
  assert.match(floor, /floorMeta\(floor, \(states\.floor\.kind === "full" \|\| states\.floor\.kind === "empty"\) && !states\.floor\.stale\)/);
  const runs = APP_SOURCE.slice(APP_SOURCE.indexOf('region="runs"'), APP_SOURCE.indexOf('region="competence"'));
  assert.match(runs, /runsMeta\(states\.runs\.kind, panels\.runs\.data\)/);
  const competence = APP_SOURCE.slice(APP_SOURCE.indexOf('region="competence"'));
  assert.match(competence, /headMeta\(panels\.competence\.data\)/);
  // the head row is a 50px row with a rule under it, and the body sits under that rule
  const head = /\.region-head-row \{([^}]*)\}/.exec(CSS_SOURCE);
  assert.ok(head !== null, "the head row has its own rule");
  assert.match(head[1], /min-height: 50px/);
  assert.match(head[1], /padding: 12px 16px/);
  assert.match(head[1], /border-bottom: 1px solid var\(--border\)/);
  const meta = /\.region-meta \{([^}]*)\}/.exec(CSS_SOURCE);
  assert.ok(meta !== null);
  assert.match(meta[1], /font-size: 14px/);
});

test("the rail's own ground is the surface's card, so no filler block sits below its panels", () => {
  // D9 (docs/design/r3-1-final.html lines 412-413): the rail continues as the surface.
  const rail = /\.rail \{([^}]*)\}/.exec(CSS_SOURCE);
  assert.ok(rail !== null, "the rail has its own rule");
  assert.match(rail[1], /background: var\(--card\)/);
  assert.equal(/background: var\(--border\)/.test(rail[1]), false, "the rail is not painted with the seam colour");
  // the panels keep their 1px seams and end on a hairline
  const railIn = /\.rail-in \{([^}]*)\}/.exec(CSS_SOURCE);
  assert.ok(railIn !== null);
  assert.match(railIn[1], /background: var\(--border\)/);
  assert.match(railIn[1], /box-shadow: 0 1px 0 var\(--border\)/);
});

// ---- R3.1 Task 12 fix 9: the review 1 findings ----

test("the Floor footer renders for an empty Floor, outside the rooms gate (B1)", () => {
  // Behaviour, not source text (fix 10 n1): render the real component and read its markup. An empty
  // Floor keeps both footer lines even though it has no room to draw.
  const emptyFloor = buildFloor({
    now: 1_000_000, projects: [], sessions: [], hidden_dead_auto: 3, hidden_dead_old: [],
  } as never, null, null);
  const empty = renderToStaticMarkup(FloorRooms({ floor: emptyFloor, kind: "empty" }));
  assert.match(empty, /<div class="floor-foot">/);
  assert.match(empty, /Also hidden: 0 dead sessions the 7-day cutoff keeps out of the desks\./);
  assert.match(empty, /The ledger read also leaves out 3 old auto sessions; the 7-day filter does not bring them back\./);
  assert.equal(/class="rooms"/.test(empty), false, "an empty Floor draws no rooms grid");
  // fix 10 B3: the inbox blocker holds the empty claim back as loading while the status read is there,
  // and the footer stays drawn with its own read (an unavailable figure is "…", never a zero)
  const loading = renderToStaticMarkup(FloorRooms({ floor: emptyFloor, kind: "loading" }));
  assert.match(loading, /<div class="floor-foot">/);
  assert.match(loading, /Also hidden: … dead sessions the 7-day cutoff keeps out of the desks\./);
  assert.match(loading, /The ledger read also leaves out … old auto sessions; the 7-day filter does not bring them back\./);
  // the same loading Floor that has rooms still draws only the footer: the Region wrapper owns the
  // loading copy and skeleton, so the rooms wait for a full read
  const withRoom = buildFloor({
    now: 1_000_000, projects: [],
    sessions: [{
      name: "claude-1", project_id: "p", seat: null, actor: null, actor_id: null,
      alive: "alive", model: null, last_seen: null,
    }],
    hidden_dead_auto: 3, hidden_dead_old: [],
  } as never, null, null);
  const loadingRooms = renderToStaticMarkup(FloorRooms({ floor: withRoom, kind: "loading" }));
  assert.match(loadingRooms, /<div class="floor-foot">/);
  assert.equal(/class="rooms"/.test(loadingRooms), false, "a loading Floor draws no rooms grid");
  // a loading Floor with no read at all draws nothing: the Region wrapper says what belongs there
  assert.equal(renderToStaticMarkup(FloorRooms({ floor: buildFloor(null, null, null), kind: "loading" })), "");
  // an empty read prints its real figures, never "…"
  assert.equal(floorHiddenCopy("empty", 0), "Also hidden: 0 dead sessions the 7-day cutoff keeps out of the desks.");
  assert.equal(floorAutoCopy("empty", 3),
    "The ledger read also leaves out 3 old auto sessions; the 7-day filter does not bring them back.");
});

test("a pending verdict with no session evidence still gets a Floor room, and the region state agrees (B2)", () => {
  const status = {
    now: 1_000_000,
    projects: [{ project_id: "ao", label: "agent-orchestrator" }],
    sessions: [],
    hidden_dead_auto: 1345,
    hidden_dead_old: [],
  };
  const inbox = {
    now: 1_000_000,
    open_verdicts: {
      items: [{
        msg_id: "v1", project_id: "ao", kind: "pending", sender: "claude-2cf7db84",
        sender_kind: "session", recipient: "project-manager", recipient_kind: "seat",
        updated_at: 999_000,
      }],
      not_migrated: false,
    },
    unanswered: { items: [], more: 0, hidden_old: 0 },
  };
  const p = full();
  p.status = { data: status as never, error: null, loading: false, completedAt: 900_000 };
  p.inbox = { data: inbox as never, error: null, loading: false, completedAt: 900_000 };
  const floor = buildFloor(status as never, null, inbox as never);
  const room = floor.rooms.find((r) => r.projectId === "ao");
  assert.ok(room !== undefined, "the pending project has a room");
  assert.equal(room.label, "agent-orchestrator");
  assert.deepEqual(room.desks, []);
  assert.equal(room.hidden, 0);
  assert.equal(room.live, 0);
  assert.equal(room.pending, 1);
  // it is in `shown`, so the body draws it rather than hiding it in the aggregate
  assert.deepEqual(floorRooms(floor).shown.map((r) => r.projectId), ["ao"]);
  // the jump is enabled and names that room
  const jump = floorJump(true, floor.rooms, "ao");
  assert.equal(jump.enabled, true);
  assert.equal(jump.plan, "room");
  assert.equal(jump.roomId, room.roomId);
  // the region state agrees with the body: a pending room is not an empty Floor
  assert.equal(regionState("floor", p, false).kind, "full");
  // and the room draws the pending note in its rendered markup, not just in the source (fix 10 n2)
  const markup = renderToStaticMarkup(FloorRooms({ floor, kind: "full" }));
  assert.match(markup, /Nobody at a desk\. Its verdict request is the one in Needs you\./);
});

test("the Floor never claims an unread inbox: loading, failed and cached reads annotate it (B3)", () => {
  // Review 2 probes C, D and E. The Floor builds its rooms and pending counts from the inbox read
  // (fix 4, fix 9 B2), so that read decides whether the Floor can make its empty claim or print a
  // pending count as current.
  const status = {
    now: 1_000_000,
    projects: [{ project_id: "ao", label: "agent-orchestrator" }],
    sessions: [],
    hidden_dead_auto: 1345,
    hidden_dead_old: [],
  };
  const inbox = {
    now: 1_000_000,
    open_verdicts: {
      items: [{
        msg_id: "v1", project_id: "ao", kind: "pending", sender: "claude-2cf7db84",
        sender_kind: "session", recipient: "project-manager", recipient_kind: "seat",
        updated_at: 999_000,
      }],
      not_migrated: false,
    },
    unanswered: { items: [], more: 0, hidden_old: 0 },
  };
  const p = full();
  p.status = { data: status as never, error: null, loading: false, completedAt: 900_000 };
  // C: the inbox is still loading. The Floor has no room to show and no error, so it is loading, not
  // the empty claim.
  p.inbox = { data: null, error: null, loading: true, completedAt: null };
  const loading = regionState("floor", p, false);
  assert.equal(loading.kind, "loading");
  assert.notEqual(loading.kind, "empty");
  assert.deepEqual(loading.annotations, []);
  // D: the inbox failed with no data. The Floor is full with the annotation, never the empty claim.
  p.inbox = { data: null, error: HTTP_ERROR("inbox"), loading: false, completedAt: null };
  const failed = regionState("floor", p, false);
  assert.equal(failed.kind, "full");
  assert.equal(failed.failed, false);
  assert.deepEqual(failed.annotations, [{ panel: "inbox", text: "pending verdicts: not read" }]);
  // E: the inbox failed but kept its last read. The pending room is drawn from that read and the
  // annotation says the verdicts are not current.
  p.inbox = { data: inbox as never, error: HTTP_ERROR("inbox"), loading: false, completedAt: 900_000 };
  const cached = regionState("floor", p, false);
  assert.equal(cached.kind, "full");
  assert.equal(cached.failed, false);
  assert.deepEqual(cached.annotations, [{ panel: "inbox", text: "pending verdicts: not read" }]);
  const floor = buildFloor(status as never, null, inbox as never);
  assert.deepEqual(floorRooms(floor).shown.map((r) => [r.projectId, r.pending]), [["ao", 1]]);
  // a not-migrated verdict read is unread too: the Floor is full with the annotation and makes no empty
  // claim (Task 13 fix 1 n3), the same as Needs you
  p.inbox = {
    data: { ...inbox, open_verdicts: { items: [], not_migrated: true } } as never,
    error: null, loading: false, completedAt: 900_000,
  };
  const unmigrated = regionState("floor", p, false);
  assert.equal(unmigrated.kind, "full");
  assert.deepEqual(unmigrated.annotations, [{ panel: "inbox", text: "pending verdicts: not read" }]);
  const unmigratedMarkup = renderToStaticMarkup(Region({
    region: "floor", view: { state: unmigrated, now: 1_000_000 }, onRetry: () => undefined, children: () => null,
  }));
  assert.equal(/No rooms\./.test(unmigratedMarkup), false, "a not-migrated Floor makes no empty claim");
  assert.match(unmigratedMarkup, /pending verdicts: not read/);
  // a successful read drops the annotation
  p.inbox = { data: inbox as never, error: null, loading: false, completedAt: 900_000 };
  assert.deepEqual(regionState("floor", p, false).annotations, []);
});

test("Projects' empty claim also waits on the inbox and projectRuns reads (n4)", () => {
  // Review 3 n4: `buildProjects` names a project from a visible pending verdict, so with no label map
  // entry, no session and no run the strip's only cell comes from the inbox read. A failed inbox read
  // must not let the strip claim "No projects."; it is full with the annotation instead.
  const status = { now: 1_000_000, projects: [], sessions: [], hidden_dead_auto: 0, hidden_dead_old: [] };
  const noRuns = { now: 1_000_000, runs: [] };
  const pending = {
    now: 1_000_000,
    open_verdicts: {
      items: [{
        msg_id: "v1", project_id: "ao", kind: "pending", sender: "claude-2cf7db84",
        sender_kind: "session", recipient: "project-manager", recipient_kind: "seat",
        updated_at: 999_000,
      }],
      not_migrated: false,
    },
    unanswered: { items: [], more: 0, hidden_old: 0 },
  };
  const p = full();
  p.status = { data: status as never, error: null, loading: false, completedAt: 900_000 };
  p.projectRuns = { data: noRuns as never, error: null, loading: false, completedAt: 900_000 };
  // the inbox failed, so the pending verdict that names the only project was not read
  p.inbox = { data: null, error: HTTP_ERROR("inbox"), loading: false, completedAt: null };
  const failed = regionState("projects", p, false);
  assert.equal(failed.kind, "full");
  assert.equal(failed.failed, false);
  assert.deepEqual(failed.annotations, [{ panel: "inbox", text: "blocks and pending: not read" }]);
  const markup = renderToStaticMarkup(Region({
    region: "projects", view: { state: failed, now: 1_000_000 }, onRetry: () => undefined, children: () => null,
  }));
  assert.equal(/No projects\./.test(markup), false, "a failed inbox read holds the empty claim back");
  assert.match(markup, /blocks and pending: not read/);
  // the inbox still loading: the strip is loading, not empty
  p.inbox = { data: null, error: null, loading: true, completedAt: null };
  assert.equal(regionState("projects", p, false).kind, "loading");
  // the strip's own read failed: `emptyBlocker` holds the claim back too. `regionState` answers its own
  // error first (a failed projectRuns read is `cached` or `error`), so the "failed" blocker that it
  // renders as `full` is pinned on the pure rule itself.
  p.inbox = { data: pending as never, error: null, loading: false, completedAt: 900_000 };
  p.projectRuns = { data: noRuns as never, error: HTTP_ERROR("projectRuns"), loading: false, completedAt: 900_000 };
  assert.equal(emptyBlocker("projects", p), "failed");
  // and while that read has no data and no error the strip is loading
  p.projectRuns = { data: null, error: null, loading: true, completedAt: null };
  assert.equal(emptyBlocker("projects", p), "loading");
  // all three read with zero projects: the empty claim stands
  p.projectRuns = { data: noRuns as never, error: null, loading: false, completedAt: 900_000 };
  p.inbox = {
    data: { ...pending, open_verdicts: { items: [], not_migrated: false } } as never,
    error: null, loading: false, completedAt: 900_000,
  };
  assert.equal(regionState("projects", p, false).kind, "empty");
});

test("a not-migrated verdict read holds Projects' empty claim back and annotates the inbox (fix 15)", () => {
  // Task 13 QA 1: Projects builds its cells from the inbox read, so the verdict half that Needs you and the
  // Floor report as unread must not become "No projects." here. The pure rule answers "failed", which
  // `regionState` renders as a full read with the annotation and no empty copy.
  const status = { now: 1_000_000, projects: [], sessions: [], hidden_dead_auto: 0, hidden_dead_old: [] };
  const p = full();
  p.status = { data: status as never, error: null, loading: false, completedAt: 900_000 };
  p.inbox = {
    data: {
      now: 1_000_000,
      open_verdicts: { items: [], not_migrated: true },
      unanswered: { items: [], more: 0, hidden_old: 0 },
    } as never,
    error: null, loading: false, completedAt: 900_000,
  };
  p.projectRuns = { data: RUNS as never, error: null, loading: false, completedAt: 900_000 };
  assert.equal(emptyBlocker("projects", p), "failed");
  const state = regionState("projects", p, false);
  assert.equal(state.kind, "full");
  assert.equal(state.failed, false);
  assert.deepEqual(state.annotations, [{ panel: "inbox", text: "blocks and pending: not read" }]);
  const markup = renderToStaticMarkup(Region({
    region: "projects", view: { state, now: 1_000_000 }, onRetry: () => undefined, children: () => null,
  }));
  assert.equal(/No projects\./.test(markup), false, "a not-migrated verdict read makes no empty claim");
  assert.match(markup, /blocks and pending: not read/);
  // the flag is the rule, not the shape of the answer: a migrated read with no projects is the empty claim
  p.inbox = { data: { ...p.inbox.data as object, open_verdicts: { items: [], not_migrated: false } } as never,
    error: null, loading: false, completedAt: 900_000 };
  assert.equal(emptyBlocker("projects", p), null);
  assert.equal(regionState("projects", p, false).kind, "empty");
});

test("the region meta is wrapped once, not twice (m9)", () => {
  const regionSource = readFileSync(new URL("../src/components/region.tsx", import.meta.url), "utf8");
  // App passes bare text; the Region wrapper owns the one `.region-meta` element
  assert.equal((APP_SOURCE.match(/region-meta/g) ?? []).length, 0, "App passes bare meta text");
  assert.equal((regionSource.match(/className="region-meta"/g) ?? []).length, 1);
  assert.match(regionSource, /<div className="region-meta">\{meta\}<\/div>/);
});
