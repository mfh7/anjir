// Task 6 (spec R8, R15; AC9, AC15 filter/URL parts). Pure view/URL parsing, exact request
// bodies and the filter/slice race: an obsolete answer never overwrites a newer selection.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { finishRequest, panelRequest, emptyPanels, TIMEOUT_MS, type PanelDeps, type PanelError } from "../src/api.ts";
import { Scheduler, PANELS, type Panel } from "../src/scheduler.ts";
import {
  DEFAULT_VIEW, Generations, cleanUrl, rawSlice, readView, sliceNote, touchedSources, validSlice, writeView,
} from "../src/view-state.ts";

const APP_SOURCE = readFileSync(new URL("../src/App.tsx", import.meta.url), "utf8");

test("only scheme, dead, old and slice exist; absent or other values are the defaults", () => {
  assert.deepEqual(readView(""), { scheme: "system", dead: false, old: false, slice: "" });
  assert.deepEqual(readView("?dead=0&old=yes&unknown=1&study=x&profile=y"),
    { scheme: "system", dead: false, old: false, slice: "" });
  assert.deepEqual(readView("?scheme=Dark"), DEFAULT_VIEW); // invalid scheme value falls through
});

test("dead=1 and old=1 mean show all; each filter is independent", () => {
  assert.deepEqual(readView("?dead=1"), { scheme: "system", dead: true, old: false, slice: "" });
  assert.deepEqual(readView("?old=1"), { scheme: "system", dead: false, old: true, slice: "" });
  assert.deepEqual(readView("?dead=1&old=1"), { scheme: "system", dead: true, old: true, slice: "" });
  // a near miss is not show-all
  for (const v of ["true", "2", "01", "", "1.0"]) {
    assert.equal(readView(`?dead=${v}`).dead, false, v);
  }
});

test("scheme: a valid URL value wins, then the saved choice, then System", () => {
  assert.equal(readView("?scheme=dark").scheme, "dark");
  assert.equal(readView("?scheme=light").scheme, "light");
  assert.equal(readView("?scheme=system").scheme, "system");
  assert.equal(readView("", "dark").scheme, "dark"); // no URL value: the saved choice
  assert.equal(readView("?scheme=purple", "light").scheme, "light"); // invalid URL value: saved choice
  assert.equal(readView("", "purple").scheme, "system"); // invalid saved choice: System
  assert.equal(readView("?scheme=dark", "light").scheme, "dark"); // URL overrides the saved choice
});

test("slice is trimmed, decoded, ignored when empty, and dropped when the server would refuse it", () => {
  assert.equal(readView("?slice=%20r3-1%20").slice, "r3-1");
  assert.equal(readView("?slice=").slice, "");
  assert.equal(readView("?slice=%20%20").slice, "");
  // review 1 finding 4: the same rule as the input, so a link carrying a value the server's SLICE_RE
  // would refuse opens the no-slice read rather than a failed Runs panel
  assert.equal(readView("?slice=R3.1").slice, "");
  assert.equal(readView("?slice=r3.1").slice, "");
  assert.equal(readView("?slice=a%2Fb%20c").slice, "");
  assert.equal(readView("?slice=r3-1-fix-2").slice, "r3-1-fix-2");
});

// Review 1 finding 4: the server's own slice rule (`anjirlib/core/seat_runs.py:SLICE_RE`) decides
// whether a typed value is a slice. The page sends an empty or matching value only; anything else draws
// the inline note and is never sent, so no read is spent on a value the server would answer with HTTP 400.
test("the Slice input accepts an empty or server-valid value only, and says why in the note", () => {
  // valid: lowercase letters, digits and dashes, starting with a letter or digit
  for (const value of ["r3", "r3-1", "r3-1-fix-2", "0abc"]) assert.equal(validSlice(value), true, value);
  // invalid: uppercase, a dot, a leading dash, an underscore, an inner space
  for (const value of ["R3.1", "r3.1", "-r3", "r3_1", "r3 1", "r3/1"]) assert.equal(validSlice(value), false, value);
  // the empty value is "no slice", not an invalid one: no note, and the request omits the key
  assert.equal(sliceNote(""), null);
  assert.equal(sliceNote("   "), null);
  assert.equal(sliceNote("r3-1"), null);
  assert.equal(sliceNote(" R3.1 "), 'invalid slice "R3.1": use lowercase letters, digits and dashes; nothing was sent.');
  assert.equal(sliceNote("r3.1"), 'invalid slice "r3.1": use lowercase letters, digits and dashes; nothing was sent.');
});

test("writeView omits defaults and round-trips through readView in key order", () => {
  assert.equal(writeView(DEFAULT_VIEW), "");
  assert.equal(writeView({ ...DEFAULT_VIEW, dead: true }), "?dead=1");
  assert.equal(writeView({ ...DEFAULT_VIEW, old: true }), "?old=1");
  assert.equal(writeView({ scheme: "dark", dead: true, old: true, slice: "r3-1" }),
    "?scheme=dark&dead=1&old=1&slice=r3-1");
  const v = readView("?slice=r3-1-fix-2&old=1&scheme=light&dead=1");
  assert.deepEqual(writeView(v), "?scheme=light&dead=1&old=1&slice=r3-1-fix-2");
  assert.deepEqual(readView(writeView(v)), v);
});

test("fragment cleanup keeps the search and never keeps a token", () => {
  assert.equal(cleanUrl(""), "/ui");
  assert.equal(cleanUrl("?dead=1&slice=r3-1"), "/ui?dead=1&slice=r3-1");
});

test("status and inbox are POST with the 7-day default; show-all sends an empty body", () => {
  assert.deepEqual(panelRequest("status", DEFAULT_VIEW), {
    path: "/v1/status",
    init: { method: "POST", headers: { "Content-Type": "application/json" }, body: '{"dead_older_than_days":7}' },
  });
  assert.deepEqual(panelRequest("status", { ...DEFAULT_VIEW, dead: true }), {
    path: "/v1/status",
    init: { method: "POST", headers: { "Content-Type": "application/json" }, body: "{}" },
  });
  assert.deepEqual(panelRequest("inbox", DEFAULT_VIEW), {
    path: "/v1/inbox",
    init: { method: "POST", headers: { "Content-Type": "application/json" }, body: '{"older_than_days":7}' },
  });
  assert.deepEqual(panelRequest("inbox", { ...DEFAULT_VIEW, old: true }), {
    path: "/v1/inbox",
    init: { method: "POST", headers: { "Content-Type": "application/json" }, body: "{}" },
  });
  // the page never asks for all_sessions, and one filter never rides on the other's body
  for (const [panel, v] of [["status", DEFAULT_VIEW], ["status", { ...DEFAULT_VIEW, dead: true }],
    ["inbox", DEFAULT_VIEW], ["inbox", { ...DEFAULT_VIEW, old: true }]] as const) {
    const body = JSON.parse(panelRequest(panel, v).init?.body ?? "{}") as Record<string, unknown>;
    assert.deepEqual(Object.keys(body).sort(),
      panel === "status" ? (v.dead ? [] : ["dead_older_than_days"]) : (v.old ? [] : ["older_than_days"]));
    assert.equal("all_sessions" in body, false);
  }
});

test("runs is limit 50 with an exact slice; projectRuns is limit 200 and never a slice", () => {
  assert.deepEqual(panelRequest("runs", DEFAULT_VIEW), {
    path: "/v1/runs",
    init: { method: "POST", headers: { "Content-Type": "application/json" }, body: '{"limit":50}' },
  });
  assert.deepEqual(panelRequest("runs", { ...DEFAULT_VIEW, slice: "r3-1" }), {
    path: "/v1/runs",
    init: { method: "POST", headers: { "Content-Type": "application/json" }, body: '{"limit":50,"slice":"r3-1"}' },
  });
  for (const view of [DEFAULT_VIEW, { ...DEFAULT_VIEW, slice: "r3-1" }, { ...DEFAULT_VIEW, dead: true, old: true }]) {
    assert.deepEqual(panelRequest("projectRuns", view), {
      path: "/v1/runs",
      init: { method: "POST", headers: { "Content-Type": "application/json" }, body: '{"limit":200}' },
    });
  }
  // review 1 finding 4: even a hand-built view cannot leak a slice the server's own rule refuses
  for (const slice of ["R3.1", "r3.1", "r3_1", "-r3"]) {
    assert.deepEqual(panelRequest("runs", { ...DEFAULT_VIEW, slice }), {
      path: "/v1/runs",
      init: { method: "POST", headers: { "Content-Type": "application/json" }, body: '{"limit":50}' },
    }, slice);
  }
  assert.deepEqual(panelRequest("competence", { ...DEFAULT_VIEW, slice: "r3-1", dead: true }), { path: "/v1/competence" });
});

test("five panels start empty: no data, no error, not loading, no completed read", () => {
  const p = emptyPanels();
  assert.deepEqual(Object.keys(p).sort(), ["competence", "inbox", "projectRuns", "runs", "status"]);
  assert.deepEqual(PANELS, ["status", "inbox", "runs", "projectRuns", "competence"]);
  for (const panel of PANELS) {
    assert.deepEqual(p[panel], { data: null, error: null, loading: false, completedAt: null }, panel);
  }
});

test("a generation bump makes an answer captured before it obsolete", () => {
  const g = new Generations();
  assert.equal(g.of("status"), 0);
  assert.equal(g.obsolete("status", 0), false);
  g.bump("status");
  assert.equal(g.of("status"), 1);
  assert.equal(g.obsolete("status", 0), true);
  assert.equal(g.obsolete("status", 1), false);
  // one source's change never dates another source's answer
  assert.equal(g.of("inbox"), 0);
  assert.equal(g.obsolete("inbox", 0), false);
});

// ---- the race, with the real Scheduler, Generations and result path ----

function race() {
  const clock = { t: 100000 };
  const started: Panel[] = [];
  const s = new Scheduler({ now: () => clock.t, start: (p) => started.push(p) });
  const gens = new Generations();
  const patches: Array<{ panel: Panel; patch: Partial<{ error: PanelError | null; loading: boolean; completedAt: number | null }> }> = [];
  const deferred: Array<{ fn: () => void; ms: number }> = [];
  const globals: string[] = [];
  let halted = 0;
  const deps: PanelDeps = {
    isHalted: () => false,
    halt: () => { halted += 1; },
    setPanel: (panel, patch) => patches.push({ panel, patch: patch as never }),
    done: (p, ok) => s.done(p, ok),
    release: (p) => s.release(p),
    attempts: (p) => s.attempts(p),
    setGlobal: (g) => globals.push(g.kind),
    defer: (fn, ms) => deferred.push({ fn, ms }),
    schedule: () => undefined,
    now: () => clock.t,
  };
  return { clock, s, gens, patches, deferred, globals, deps, started, get halted() { return halted; } };
}

test("an obsolete timeout advances no backoff, keeps the old data and lets the latest read start", () => {
  const h = race();
  h.s.markDirty("status");
  assert.deepEqual(h.s.tick(), ["status"]);
  const captured = h.gens.of("status");
  h.clock.t += 500;
  // the operator shows all rows while the default read is in flight
  h.gens.bump("status");
  h.s.markDirty("status");
  h.clock.t += 1500; // 2 s since the start: the per-source spacing is satisfied
  const startedBefore = h.started.length;
  finishRequest(h.deps, h.gens, "status", captured, { kind: "timeout" }, 100000);
  // no error, no deferred timeout wait, no attempt change: the slot is simply released
  assert.deepEqual(h.patches, []);
  assert.deepEqual(h.deferred, []);
  assert.equal(h.s.inFlight("status"), false);
  assert.equal(h.s.attempts("status"), 0);
  // the dirty mark from the toggle starts the latest read at once
  assert.deepEqual(h.s.tick(), ["status"]);
  assert.equal(h.started.length, startedBefore + 1);
  // and the latest answer is current: it lands
  finishRequest(h.deps, h.gens, "status", h.gens.of("status"), { kind: "ok", data: { sessions: [] } }, h.clock.t);
  const readAt = h.clock.t;
  assert.deepEqual(h.patches, [{ panel: "status", patch: { data: { sessions: [] }, error: null, loading: false, completedAt: readAt } }]);
  assert.equal(h.s.attempts("status"), 0);
});

test("an obsolete HTTP error changes no data, no error and no completed-read time", () => {
  const h = race();
  h.s.markDirty("inbox");
  h.s.tick();
  const captured = h.gens.of("inbox");
  h.gens.bump("inbox"); // the unanswered filter changed
  finishRequest(h.deps, h.gens, "inbox", captured, { kind: "error", error: "boom" }, 100000);
  assert.deepEqual(h.patches, []);
  assert.deepEqual(h.deferred, []);
  assert.equal(h.s.inFlight("inbox"), false);
  assert.equal(h.s.attempts("inbox"), 0);
  assert.deepEqual(h.globals, []);
});

test("an obsolete answer never resets an attempt count or a backoff it did not earn", () => {
  const h = race();
  h.s.markDirty("status");
  h.s.tick();
  h.clock.t += 2000;
  h.s.done("status", false); // attempt 1: a real failure, backoff 1 s
  h.clock.t += 2000;
  h.s.tick();
  h.s.done("status", false); // attempt 2: backoff 2 s
  assert.equal(h.s.attempts("status"), 2);
  // the operator toggles while the retry is waiting
  h.gens.bump("status");
  h.clock.t += 2000;
  h.s.tick();
  const captured = h.gens.of("status");
  h.gens.bump("status"); // a second toggle dates that request too
  finishRequest(h.deps, h.gens, "status", captured, { kind: "ok", data: { fine: true } }, h.clock.t);
  // the discard is neither success nor failure: the earned attempt count stays
  assert.equal(h.s.attempts("status"), 2);
  assert.deepEqual(h.patches, []);
});

test("a rapid double toggle discards the first answer and lands the second", () => {
  const h = race();
  // default read in flight
  h.s.markDirty("status");
  h.s.tick();
  const first = h.gens.of("status");
  // toggle 1: show all, dated and marked
  for (const p of touchedSources(DEFAULT_VIEW, { ...DEFAULT_VIEW, dead: true })) h.gens.bump(p);
  h.s.markDirty("status");
  // toggle 2: back to the default, before anything new started
  for (const p of touchedSources({ ...DEFAULT_VIEW, dead: true }, DEFAULT_VIEW)) h.gens.bump(p);
  h.s.markDirty("status");
  h.clock.t += 2000;
  // both older answers arrive out of order and are both obsolete
  finishRequest(h.deps, h.gens, "status", first, { kind: "ok", data: { dead7: true } }, 100000);
  finishRequest(h.deps, h.gens, "status", first + 1, { kind: "ok", data: { dead7: true } }, 100001);
  assert.deepEqual(h.patches, []);
  assert.equal(h.s.inFlight("status"), false);
  // exactly one latest read is eligible, and only its answer is shown
  assert.deepEqual(h.s.tick(), ["status"]);
  assert.equal(h.s.inFlight("status"), true);
  finishRequest(h.deps, h.gens, "status", h.gens.of("status"), { kind: "ok", data: { dead7: true } }, 102000);
  assert.deepEqual(h.patches.map((p) => p.patch.data), [{ dead7: true }]);
  assert.equal(h.s.attempts("status"), 0);
});

test("an obsolete success does not replace the newer selection's data", () => {
  const h = race();
  h.s.markDirty("inbox");
  h.s.tick();
  const captured = h.gens.of("inbox");
  h.gens.bump("inbox");
  h.s.markDirty("inbox");
  finishRequest(h.deps, h.gens, "inbox", captured, { kind: "ok", data: { stale: true } }, 100000);
  assert.deepEqual(h.patches, []);
  assert.equal(h.s.inFlight("inbox"), false);
});

test("a 401 halts even when the answer is obsolete", () => {
  const h = race();
  h.s.markDirty("competence");
  h.s.tick();
  const captured = h.gens.of("competence");
  h.gens.bump("competence");
  finishRequest(h.deps, h.gens, "competence", captured, { kind: "unauthorized" }, 100000);
  assert.equal(h.halted, 1);
  assert.deepEqual(h.patches, []);
});

test("each control dates only its own source; projectRuns is never dated by a filter or slice", () => {
  const all: Array<[Partial<typeof DEFAULT_VIEW>, string[]]> = [
    [{ dead: true }, ["status"]],
    [{ old: true }, ["inbox"]],
    [{ slice: "r3-1" }, ["runs"]],
    [{ scheme: "dark" }, []],
    [{ dead: true, old: true, slice: "r3-1" }, ["status", "inbox", "runs"]],
  ];
  for (const [patch, want] of all) {
    assert.deepEqual(touchedSources(DEFAULT_VIEW, { ...DEFAULT_VIEW, ...patch }), want, JSON.stringify(patch));
  }
});

test("a slice change dates only the runs answer, not projectRuns", () => {
  const h = race();
  h.gens.bump("runs"); // what setRunsSlice does
  assert.equal(h.gens.obsolete("runs", 0), true);
  assert.equal(h.gens.obsolete("projectRuns", 0), false);
});

// ---- the production path end to end (review 1 finding B1) ----
//
// These cases run the shipped module, not a hand-built copy of it: `api-harness.ts` stubs the
// browser globals and the clock, then imports `api.ts` and drives `initWithView`/`start`/
// `setAgeFilters`/`setRunsSlice`, whose `applyView` bump, `fetchPanel` capture and own-source
// dirtying are exactly what a race has to survive. A query string gives each case a fresh module.
import { boot, feedStream, flush, panelOf, requests, resetClock, tick } from "./api-harness.ts";

test("a slow default-filter answer cannot overwrite the show-all selection or its counts", async () => {
  try {
    const h = await boot("age-race", { search: "?slice=r3-1" });
    assert.deepEqual(h.stubs.urls, ["/ui?slice=r3-1"]);
    // the first load starts all five sources once
    for (const p of ["status", "inbox", "runs", "projectRuns", "competence"] as const) {
      assert.equal(requests(h.calls, p).length, 1, `first load starts ${p} once`);
      assert.equal(requests(h.calls, p)[0].auth, "Bearer tok", p);
    }
    const statusOld = requests(h.calls, "status")[0];
    const inboxOld = requests(h.calls, "inbox")[0];
    assert.deepEqual(JSON.parse(statusOld.body ?? ""), { dead_older_than_days: 7 });
    assert.deepEqual(JSON.parse(inboxOld.body ?? ""), { older_than_days: 7 });
    // settle the three sources this case does not race, so their slots are free for the toggle
    for (const p of ["runs", "projectRuns", "competence"] as const) requests(h.calls, p)[0].answer(200, { settled: p });
    await flush();
    // the operator shows all dead rows and shows all unanswered messages while both are in flight
    const v = h.api.setAgeFilters({ dead: true, old: true });
    assert.deepEqual(v, { scheme: "system", dead: true, old: true, slice: "r3-1" });
    assert.equal(h.stubs.urls[h.stubs.urls.length - 1], "/ui?dead=1&old=1&slice=r3-1");
    await tick(500);
    // the slow answers to the old selection arrive: discarded, so no data, no counts, no read time
    statusOld.answer(200, { sessions: ["stale"], counts: { all: 9 } });
    inboxOld.answer(200, { messages: ["stale"], counts: { all: 9 } });
    await flush();
    assert.deepEqual(h.state().status, { data: null, error: null, loading: true, completedAt: null });
    assert.deepEqual(h.state().inbox, { data: null, error: null, loading: true, completedAt: null });
    // R8: the per-source 2 s spacing still holds after a discard, so the latest read cannot start
    // inside the window even though both slots are free again
    await tick(0);
    assert.equal(requests(h.calls, "status").length, 1, "the 2 s spacing holds after a discard");
    assert.equal(requests(h.calls, "inbox").length, 1, "the 2 s spacing holds after a discard");
    // each discarded answer freed its slot: exactly one new request per touched source, no other
    await tick(1500); // 2 s after the first starts: the per-source spacing
    assert.equal(requests(h.calls, "status").length, 2);
    assert.equal(requests(h.calls, "inbox").length, 2);
    // R8: a toggle marks only its own source dirty, so the other three are never re-read
    for (const p of ["runs", "projectRuns", "competence"] as const) {
      assert.equal(requests(h.calls, p).length, 1, `an age toggle starts no ${p} request`);
    }
    const statusNew = requests(h.calls, "status")[1];
    const inboxNew = requests(h.calls, "inbox")[1];
    assert.deepEqual(JSON.parse(statusNew.body ?? ""), {}); // show-all: no key
    assert.deepEqual(JSON.parse(inboxNew.body ?? ""), {});
    // and only the current answers land
    statusNew.answer(200, { sessions: ["fresh"] });
    inboxNew.answer(200, { messages: ["fresh"] });
    await flush();
    assert.deepEqual(h.state().status, { data: { sessions: ["fresh"] }, error: null, loading: false, completedAt: 1_002_000 });
    assert.deepEqual(h.state().inbox, { data: { messages: ["fresh"] }, error: null, loading: false, completedAt: 1_002_000 });
    assert.equal(requests(h.calls, "status").length, 2, "a discarded answer starts no request of its own");
    for (const p of ["runs", "projectRuns", "competence"] as const) {
      assert.equal(requests(h.calls, p).length, 1, `an age toggle never re-reads ${p}`);
      assert.deepEqual(h.state()[p], { data: { settled: p }, error: null, loading: false, completedAt: 1_000_000 }, p);
    }
  } finally {
    resetClock();
  }
});

test("a slow old-slice answer cannot overwrite the new slice's runs; projectRuns is never re-read", async () => {
  try {
    // review 1 m2: the fragment is dropped and the search is kept, at the real call site
    const h = await boot("slice-race", { search: "?dead=1&slice=r3-1" });
    assert.deepEqual(h.stubs.urls, ["/ui?dead=1&slice=r3-1"]);
    const runsOld = requests(h.calls, "runs")[0];
    assert.deepEqual(JSON.parse(runsOld.body ?? ""), { limit: 50, slice: "r3-1" });
    // R8: projectRuns is limit 200 and never takes the slice, even when the view carries one
    assert.deepEqual(JSON.parse(requests(h.calls, "projectRuns")[0].body ?? ""), { limit: 200 });
    for (const p of ["status", "inbox", "competence"] as const) requests(h.calls, p)[0].answer(200, { settled: p });
    await flush();
    h.api.setRunsSlice("r3-2");
    assert.equal(h.stubs.urls[h.stubs.urls.length - 1], "/ui?dead=1&slice=r3-2");
    await tick(500);
    runsOld.answer(200, { runs: ["stale"], counts: { all: 9 } });
    await flush();
    assert.deepEqual(h.state().runs, { data: null, error: null, loading: true, completedAt: null });
    assert.deepEqual(h.state().projectRuns, { data: null, error: null, loading: true, completedAt: null });
    await tick(1500);
    assert.equal(requests(h.calls, "runs").length, 2);
    assert.equal(requests(h.calls, "projectRuns").length, 1, "a slice change never re-reads projectRuns");
    // R8: the slice change dates and dirties `runs` only
    for (const p of ["status", "inbox", "competence"] as const) {
      assert.equal(requests(h.calls, p).length, 1, `a slice change starts no ${p} request`);
    }
    const runsNew = requests(h.calls, "runs")[1];
    assert.deepEqual(JSON.parse(runsNew.body ?? ""), { limit: 50, slice: "r3-2" });
    runsNew.answer(200, { runs: ["fresh"] });
    await flush();
    assert.deepEqual(h.state().runs, { data: { runs: ["fresh"] }, error: null, loading: false, completedAt: 1_002_000 });
    assert.equal(requests(h.calls, "runs").length, 2);
    // m3-2 (R15 "server exact slice semantics, empty omits it"): the control path trims the slice
    // the way readView does, so a whitespace-only slice is "no slice" and a padded one is sent trimmed
    h.api.setRunsSlice("  ");
    assert.equal(h.stubs.urls[h.stubs.urls.length - 1], "/ui?dead=1", "an empty slice is left out of the URL");
    await tick(2_000);
    const runsBlank = requests(h.calls, "runs")[2];
    assert.deepEqual(JSON.parse(runsBlank.body ?? ""), { limit: 50 }, "a whitespace-only slice omits the key");
    runsBlank.answer(200, { runs: ["blank"] });
    await flush();
    h.api.setRunsSlice(" r3-2 ");
    assert.equal(h.stubs.urls[h.stubs.urls.length - 1], "/ui?dead=1&slice=r3-2", "a padded slice is trimmed");
    await tick(2_000);
    const runsPadded = requests(h.calls, "runs")[3];
    assert.deepEqual(JSON.parse(runsPadded.body ?? ""), { limit: 50, slice: "r3-2" });
    runsPadded.answer(200, { runs: ["padded"] });
    await flush();
    assert.deepEqual(h.state().runs, { data: { runs: ["padded"] }, error: null, loading: false, completedAt: 1_006_000 });
  } finally {
    resetClock();
  }
});

test("a typed slice the server would refuse is never sent, and the Runs region keeps its last answer", async () => {
  try {
    const h = await boot("slice-rule", { search: "?slice=r3-1" });
    for (const p of ["status", "inbox", "projectRuns", "competence"] as const) {
      requests(h.calls, p)[0].answer(200, { settled: p });
    }
    const first = requests(h.calls, "runs")[0];
    assert.deepEqual(JSON.parse(first.body ?? ""), { limit: 50, slice: "r3-1" });
    first.answer(200, { runs: ["first"] });
    await flush();
    const landed = { data: { runs: ["first"] }, error: null, loading: false, completedAt: 1_000_000 };
    assert.deepEqual(h.state().runs, landed);
    const urlsBefore = h.stubs.urls.length;
    // an uppercase value and a dotted value: neither is a slice, so neither changes the view
    assert.deepEqual(h.api.setRunsSlice("R3.1"),
      { scheme: "system", dead: false, old: false, slice: "r3-1" }, "an invalid slice changes no view");
    assert.equal(h.api.setRunsSlice("r3.1").slice, "r3-1");
    await tick(5_000);
    assert.equal(h.stubs.urls.length, urlsBefore, "an invalid slice writes no URL");
    assert.equal(requests(h.calls, "runs").length, 1, "an invalid slice sends no runs request");
    assert.equal(requests(h.calls, "projectRuns").length, 1, "an invalid slice sends no projectRuns request");
    // no request means no error: the Runs region keeps its last answer and no panel is counted as failed
    assert.deepEqual(h.state().runs, landed, "the Runs region keeps its last answer");
    // a valid slice is sent exactly, with its own URL
    assert.equal(h.api.setRunsSlice("r3-2").slice, "r3-2");
    assert.equal(h.stubs.urls[h.stubs.urls.length - 1], "/ui?slice=r3-2");
    await tick(2_000);
    const second = requests(h.calls, "runs")[1];
    assert.deepEqual(JSON.parse(second.body ?? ""), { limit: 50, slice: "r3-2" });
    second.answer(200, { runs: ["second"] });
    await flush();
    // the empty value is "no slice": the key is omitted from both the URL and the body
    assert.equal(h.api.setRunsSlice("").slice, "");
    assert.equal(h.stubs.urls[h.stubs.urls.length - 1], "/ui");
    await tick(2_000);
    const third = requests(h.calls, "runs")[2];
    assert.deepEqual(JSON.parse(third.body ?? ""), { limit: 50 });
  } finally {
    resetClock();
  }
});

test("a slice taken from the URL follows the same rule: an invalid one is never sent", async () => {
  try {
    const h = await boot("slice-url", { search: "?slice=R3.1" });
    assert.deepEqual(JSON.parse(requests(h.calls, "runs")[0].body ?? ""), { limit: 50 },
      "an invalid URL slice opens the no-slice read instead of a failed Runs panel");
  } finally {
    resetClock();
  }
});

test("an invalid slice from the URL shows in the Slice input with its note, and the view keeps the empty slice", () => {
  // Task 13 fix 4 m1: the input starts from the raw (trimmed) URL value, not from the applied view, so
  // the operator sees the value the link carried and why it was not sent.
  assert.equal(rawSlice("?slice=R3.1"), "R3.1");
  assert.equal(rawSlice("?slice=%20R3.1%20"), "R3.1");
  assert.equal(rawSlice(""), "");
  assert.equal(sliceNote(rawSlice("?slice=R3.1")),
    'invalid slice "R3.1": use lowercase letters, digits and dashes; nothing was sent.');
  assert.equal(readView("?slice=R3.1").slice, "");
  assert.match(APP_SOURCE, /useState<string>\(\(\) => rawSlice\(location\.search\)\)/);
});

test("a toggled source whose timeout is waiting starts its latest read at once, attempts unchanged", async () => {
  try {
    const h = await boot("timeout-toggle", { search: "?slice=r3-1" });
    // settle the four sources this case does not race, so only status is in flight
    for (const p of ["inbox", "runs", "projectRuns", "competence"] as const) {
      requests(h.calls, p)[0].answer(200, { fine: true });
    }
    await flush();
    const status = requests(h.calls, "status")[0];
    await tick(20_000); // the 20 s request timeout fires
    status.fail();
    await flush();
    assert.equal(h.state().status.error?.kind, "timeout");
    assert.equal(h.state().status.loading, true); // a timeout stays in flight for the retry floor
    // the operator shows all dead rows while the deferred retry waits (19 s)
    h.api.setAgeFilters({ dead: true, old: false });
    await tick(0);
    assert.equal(requests(h.calls, "status").length, 1, "the slot is still held: nothing new starts yet");
    await tick(19_000); // the deferred closure fires now
    // a done(false) would free the slot at 39 s but hold the 1 s retry step until 40 s and advance the
    // attempt count; the latest read starts at once instead
    assert.equal(requests(h.calls, "status").length, 2, "the latest read starts without the timeout wait");
    const latest = requests(h.calls, "status")[1];
    assert.deepEqual(JSON.parse(latest.body ?? ""), {}); // the current show-all selection
    // the discarded timeout advanced no attempt: a network failure now reports the attempt-0 backoff
    latest.fail();
    await flush();
    assert.deepEqual(h.globals[h.globals.length - 1], { kind: "disconnected", retryInS: 1 });
    // the retried read lands and clears the old selection's timeout error
    await tick(2000); // the 1 s retry step and the 2 s per-source spacing
    const retried = requests(h.calls, "status")[2];
    assert.ok(retried, "the retry starts after the failure's own backoff");
    retried.answer(200, { sessions: ["fresh"] });
    await flush();
    assert.deepEqual(h.state().status, { data: { sessions: ["fresh"] }, error: null, loading: false, completedAt: 1_041_000 });
  } finally {
    resetClock();
  }
});

test("the first load sends exactly the five R8 requests, with methods, bodies and the bearer token", async () => {
  try {
    const h = await boot("wire", { search: "?slice=r3-1" });
    // the fragment carried the token and is gone; the search (the view keys) survives
    assert.deepEqual(h.stubs.urls, ["/ui?slice=r3-1"]);
    assert.deepEqual(h.calls.map((c) => ({ path: c.path, method: c.method, body: c.body, auth: c.auth })), [
      { path: "/v1/health", method: "GET", body: null, auth: "Bearer tok" },
      { path: "/v1/status", method: "POST", body: '{"dead_older_than_days":7}', auth: "Bearer tok" },
      { path: "/v1/inbox", method: "POST", body: '{"older_than_days":7}', auth: "Bearer tok" },
      { path: "/v1/runs", method: "POST", body: '{"limit":50,"slice":"r3-1"}', auth: "Bearer tok" },
      { path: "/v1/runs", method: "POST", body: '{"limit":200}', auth: "Bearer tok" },
      { path: "/v1/competence", method: "GET", body: null, auth: "Bearer tok" },
    ]);
    // the page never sends all_sessions, whatever the view
    for (const c of h.calls) assert.equal(c.body?.includes("all_sessions") ?? false, false, c.path);
    // R8 one source, one in-flight request: a mark during the first read starts nothing, and the
    // 2 s spacing is measured from the start, not from the answer
    h.api.markDirty("status");
    await tick(5_000);
    assert.equal(requests(h.calls, "status").length, 1, "a mark during the first read starts no second read");
    for (const p of ["status", "inbox", "runs", "projectRuns", "competence"] as const) {
      requests(h.calls, p)[0].answer(200, { fine: p });
    }
    await flush();
    await tick(0); // the answer's own schedule() runs on a zero-delay timer
    assert.equal(requests(h.calls, "status").length, 2, "the mark made during flight starts once the slot frees");
    requests(h.calls, "status")[1].answer(200, { fine: "status" });
    await flush();
    h.api.setAgeFilters({ dead: true, old: true });
    await tick(2000);
    // show-all omits the key from its own body and only its own body
    assert.deepEqual(JSON.parse(requests(h.calls, "status")[2].body ?? "x"), {});
    assert.deepEqual(JSON.parse(requests(h.calls, "inbox")[1].body ?? "x"), {});
    assert.deepEqual(JSON.parse(requests(h.calls, "runs")[0].body ?? "x"), { limit: 50, slice: "r3-1" });
    assert.deepEqual(JSON.parse(requests(h.calls, "projectRuns")[0].body ?? "x"), { limit: 200 });
    assert.equal(requests(h.calls, "competence").length, 1);
  } finally {
    resetClock();
  }
});

test("the 2 s per-source spacing holds on the page's own timer", async () => {
  try {
    const h = await boot("spacing", { search: "?slice=r3-1" });
    for (const p of ["status", "inbox", "runs", "projectRuns", "competence"] as const) {
      requests(h.calls, p)[0].answer(200, { fine: p });
    }
    await flush();
    // the first load started every source once at T0; a mark made now must wait the 2 s window
    h.api.markDirty("status");
    await tick(1_999);
    assert.equal(requests(h.calls, "status").length, 1, "no start inside the 2 s window");
    await tick(1);
    assert.equal(requests(h.calls, "status").length, 2, "one start at 2 s after the last one");
    for (const p of ["inbox", "runs", "projectRuns", "competence"] as const) {
      assert.equal(requests(h.calls, p).length, 1, `a status mark starts no ${p} request`);
    }
  } finally {
    resetClock();
  }
});

test("status alone is re-read at its 30 s refresh, not before", async () => {
  try {
    const h = await boot("refresh", { search: "?slice=r3-1" });
    for (const p of ["status", "inbox", "runs", "projectRuns", "competence"] as const) {
      requests(h.calls, p)[0].answer(200, { fine: p });
    }
    await flush();
    await tick(29_999);
    assert.equal(requests(h.calls, "status").length, 1, "no status read before 30 s");
    for (const p of ["inbox", "runs", "projectRuns", "competence"] as const) {
      assert.equal(requests(h.calls, p).length, 1, `no ${p} read before 30 s`);
    }
    await tick(1); // the D6 refresh: status alone is dated and starts
    assert.equal(requests(h.calls, "status").length, 2, "status is re-read at 30 s");
    assert.deepEqual(JSON.parse(requests(h.calls, "status")[1].body ?? ""), { dead_older_than_days: 7 });
    for (const p of ["inbox", "runs", "projectRuns", "competence"] as const) {
      assert.equal(requests(h.calls, p).length, 1, `the refresh re-reads only status, not ${p}`);
    }
    requests(h.calls, "status")[1].answer(200, { fresh: true });
    await flush();
    await tick(29_999);
    assert.equal(requests(h.calls, "status").length, 2, "the next refresh waits another 30 s");
    await tick(1);
    assert.equal(requests(h.calls, "status").length, 3, "and the refresh moves 30 s on");
  } finally {
    resetClock();
  }
});

test("a current timeout holds the slot and retries no sooner than 20 s after the start", async () => {
  try {
    const h = await boot("timeout-floor", { search: "?slice=r3-1" });
    for (const p of ["inbox", "runs", "projectRuns", "competence"] as const) {
      requests(h.calls, p)[0].answer(200, { fine: p });
    }
    await flush();
    const started = requests(h.calls, "status")[0];
    await tick(19_999);
    assert.equal(h.state().status.error, null, "no timeout before the 20 s request timeout");
    assert.equal(h.state().status.loading, true);
    await tick(1); // the request timeout fires: the panel stays in flight at the 20 s floor
    assert.equal(started.aborted, true, "the 20 s request timeout aborts the request's signal");
    started.fail();
    await flush();
    assert.deepEqual(h.state().status.error, {
      kind: "timeout", operation: "status", elapsedMs: 20_000, timeoutMs: TIMEOUT_MS,
    });
    assert.equal(h.state().status.loading, true);
    assert.equal(requests(h.calls, "status").length, 1, "a timeout does not start a retry at once");
    // The floor is 19 s of deferred wait plus the 1 s retry step. Step the clock one second at a
    // time: a wait of 0 would let the failed outcome run on the first advance and retry at 22 s, so
    // every one of these 18 seconds has to stay empty.
    for (let s = 21; s <= 38; s++) {
      await tick(1_000);
      assert.equal(requests(h.calls, "status").length, 1, `the retry floor still holds the slot at ${s} s`);
    }
    await tick(1_000); // 39 s: the deferred outcome fires and starts the 1 s retry step
    assert.equal(requests(h.calls, "status").length, 1, "the failure's own 1 s step is not over");
    await tick(1_000); // 40 s: 20 s timeout + 19 s floor + 1 s step
    assert.equal(requests(h.calls, "status").length, 2, "the retry starts 40 s after the start");
    assert.equal(requests(h.calls, "status")[1].at - started.at, 40_000);
  } finally {
    resetClock();
  }
});

test("an obsolete timeout closure keeps an earned attempt: the next failure reports 2 s, not 1", async () => {
  try {
    const h = await boot("timeout-attempts", { search: "?slice=r3-1" });
    for (const p of ["inbox", "runs", "projectRuns", "competence"] as const) {
      requests(h.calls, p)[0].answer(200, { fine: p });
    }
    await flush();
    // a real network failure earns attempt 1 before the timing-out request starts
    requests(h.calls, "status")[0].fail();
    await flush();
    assert.deepEqual(h.globals[h.globals.length - 1], { kind: "disconnected", retryInS: 1 });
    await tick(2000); // the 1 s step and the 2 s spacing: the attempt-1 read starts
    assert.equal(requests(h.calls, "status").length, 2);
    const timedOut = requests(h.calls, "status")[1];
    await tick(20_000); // its own request timeout
    timedOut.fail();
    await flush();
    assert.equal(h.state().status.error?.kind, "timeout");
    assert.equal(h.state().status.loading, true);
    // the operator shows all dead rows while the deferred retry waits (18 s at attempt 1)
    h.api.setAgeFilters({ dead: true, old: false });
    await tick(0);
    assert.equal(requests(h.calls, "status").length, 2, "the slot is still held: nothing new starts yet");
    await tick(17_999);
    assert.equal(requests(h.calls, "status").length, 2, "the 18 s floor still holds");
    await tick(1); // the obsolete closure: release + schedule, not done(true)
    assert.equal(requests(h.calls, "status").length, 3, "the latest read starts at once");
    const latest = requests(h.calls, "status")[2];
    assert.deepEqual(JSON.parse(latest.body ?? ""), {}); // the current show-all selection
    latest.fail();
    await flush();
    // release() kept the earned attempt 1: this failure reports the 2 s step, not the reset 1 s
    assert.deepEqual(h.globals.filter((g) => g.kind === "disconnected"), [
      { kind: "disconnected", retryInS: 1 },
      { kind: "disconnected", retryInS: 2 },
    ]);
    // and that reported 2 s step is the one the scheduler waits: no retry before it
    await tick(1_999);
    assert.equal(requests(h.calls, "status").length, 3, "the 2 s backoff step holds the retry");
    await tick(1);
    assert.equal(requests(h.calls, "status").length, 4, "the retry starts at the reported 2 s step");
  } finally {
    resetClock();
  }
});

test("successive failures report the growing 1, 2, 4 s backoff and a success resets it", async () => {
  try {
    const h = await boot("backoff-growth", { search: "?slice=r3-1" });
    for (const p of ["inbox", "runs", "projectRuns", "competence"] as const) {
      requests(h.calls, p)[0].answer(200, { fine: p });
    }
    await flush();
    const first = requests(h.calls, "status")[0];
    assert.equal(first.at, 1_000_000);
    let now = 1_000_000;
    const advanceTo = async (t: number): Promise<void> => { await tick(t - now); now = t; };
    // The page's own timer retries: the later of the backoff step and the 2 s per-source spacing.
    // 1 s step vs 2 s spacing → 2 s; 2 s step vs 2 s spacing → 2 s; 4 s step → 4 s.
    const due = [1_002_000, 1_004_000, 1_008_000, 1_016_000];
    const steps = [1, 2, 4, 8];
    for (const i of [0, 1, 2, 3]) {
      requests(h.calls, "status")[i].fail();
      await flush();
      assert.deepEqual(h.globals[h.globals.length - 1], { kind: "disconnected", retryInS: steps[i] }, `step ${i}`);
      // a network failure keeps the last good data and the completed-read time; nothing was read yet
      assert.deepEqual(h.state().status, { data: null, error: null, loading: false, completedAt: null });
      assert.equal(requests(h.calls, "status").length, i + 1);
      await advanceTo(due[i] - 1);
      assert.equal(requests(h.calls, "status").length, i + 1, `no retry before the ${steps[i]} s step`);
      await advanceTo(due[i]);
      assert.equal(requests(h.calls, "status").length, i + 2, `the retry starts at the ${steps[i]} s step`);
      assert.equal(requests(h.calls, "status")[i + 1].at, due[i]);
    }
    requests(h.calls, "status")[4].answer(200, { sessions: ["fresh"] });
    await flush();
    assert.deepEqual(h.globals[h.globals.length - 1], { kind: "ok" }, "a success clears the banner");
    assert.deepEqual(h.state().status, { data: { sessions: ["fresh"] }, error: null, loading: false, completedAt: 1_016_000 });
    // the success reset the attempt count: the next failure is back at the 1 s step
    h.api.markDirty("status");
    await tick(2_000);
    requests(h.calls, "status")[5].fail();
    await flush();
    assert.deepEqual(h.globals[h.globals.length - 1], { kind: "disconnected", retryInS: 1 });
  } finally {
    resetClock();
  }
});

test("a network failure keeps the last good data and the completed-read time (R9)", async () => {
  try {
    const h = await boot("network-keeps-data", { search: "?slice=r3-1" });
    for (const p of ["status", "inbox", "runs", "projectRuns", "competence"] as const) {
      requests(h.calls, p)[0].answer(200, { rows: [p] });
    }
    await flush();
    assert.equal(h.state().status.completedAt, 1_000_000);
    h.api.markDirty("status");
    await tick(2_000);
    const failed = requests(h.calls, "status")[1];
    assert.equal(failed.at, 1_002_000);
    failed.fail();
    await flush();
    // the last read and its completed time survive; the source is not loading; the banner is up
    assert.deepEqual(h.state().status, {
      data: { rows: ["status"] }, error: null, loading: false, completedAt: 1_000_000,
    });
    assert.deepEqual(h.globals[h.globals.length - 1], { kind: "disconnected", retryInS: 1 });
    // and the retry that follows does not clear it until it answers: still the old read
    await tick(2_000);
    assert.deepEqual(h.state().status, {
      data: { rows: ["status"] }, error: null, loading: true, completedAt: 1_000_000,
    });
    requests(h.calls, "status")[2].answer(200, { rows: ["fresh"] });
    await flush();
    assert.deepEqual(h.state().status, {
      data: { rows: ["fresh"] }, error: null, loading: false, completedAt: 1_004_000,
    });
    assert.deepEqual(h.globals[h.globals.length - 1], { kind: "ok" });
  } finally {
    resetClock();
  }
});

test("a local HTTP error stays in its region and never becomes the disconnected banner", async () => {
  try {
    const h = await boot("http-local", { search: "?slice=r3-1" });
    for (const p of ["status", "inbox", "runs", "projectRuns", "competence"] as const) {
      requests(h.calls, p)[0].answer(200, { fine: p });
    }
    await flush();
    assert.equal(h.globals.filter((g) => g.kind === "ok").length, 5, "each settled answer clears the banner");
    for (const p of ["status", "inbox", "runs", "projectRuns", "competence"] as const) h.api.markDirty(p);
    await tick(2000);
    for (const p of ["status", "inbox", "runs", "projectRuns", "competence"] as const) {
      requests(h.calls, p)[1].answer(500, { error: "boom" });
    }
    await flush();
    assert.equal(h.globals.some((g) => g.kind === "disconnected"), false, "an HTTP error is not the banner");
    for (const p of ["status", "inbox", "runs", "projectRuns", "competence"] as const) {
      // R9 cached error: the last good read and its completed time survive, the error is local
      assert.deepEqual(h.state()[p], {
        data: { fine: p },
        error: { kind: "http", operation: p, message: "boom", elapsedMs: 0, timeoutMs: TIMEOUT_MS },
        loading: false,
        completedAt: 1_000_000,
      }, p);
    }
  } finally {
    resetClock();
  }
});

// ---- the production halt path (review 2 finding B2, m-new-1) ----

test("a 401 on an obsolete status answer halts all five: the others abort, no-token stays, nothing restarts", async () => {
  try {
    const h = await boot("halt-obsolete", { search: "?slice=r3-1" });
    for (const p of ["status", "inbox", "runs", "projectRuns", "competence"] as const) {
      assert.equal(requests(h.calls, p).length, 1, `the first load leaves ${p} in flight`);
    }
    const statusOld = requests(h.calls, "status")[0];
    // the operator shows all dead rows while the default status read is in flight: it is obsolete now
    h.api.setAgeFilters({ dead: true, old: false });
    const callsAt401 = h.calls.length;
    const publishedAt401 = h.published.length;
    const panels = h.state();
    statusOld.answer(401, { error: "unauthorized" });
    await flush();
    // the module's own halt(): the no-token line, and every other in-flight request aborted
    assert.equal(h.api.isHalted(), true);
    assert.deepEqual(h.globals[h.globals.length - 1], { kind: "no-token" });
    for (const p of ["inbox", "runs", "projectRuns", "competence"] as const) {
      const c = requests(h.calls, p)[0];
      assert.equal(c.aborted, true, `the 401 aborts the ${p} request (init.signal.aborted)`);
      assert.equal(c.signal?.aborted, true, `the 401 aborts the ${p} signal`);
    }
    assert.equal(statusOld.aborted, false, "the answered request is not aborted");
    // nothing is republished and no panel's data, error or completed read changes
    assert.equal(h.published.length, publishedAt401, "the halt publishes no panel state");
    assert.deepEqual(h.state(), panels);
    // and nothing restarts, not even after two status refreshes and many backoff steps
    await tick(120_000);
    assert.equal(h.calls.length, callsAt401, "a halted page starts no request");
    assert.deepEqual(h.globals[h.globals.length - 1], { kind: "no-token" }, "and stays no-token");
    assert.equal(h.published.length, publishedAt401, "and publishes no panel state later");
    assert.deepEqual(h.state(), panels);
    // m-new-1: the halted guard in call() refuses a fresh call without touching fetch
    const health = h.api.call<{ events_max_id: number }>("/v1/health");
    await flush();
    assert.equal(h.calls.length, callsAt401, "a halted module records no fetch for call()");
    assert.deepEqual(await health, { kind: "unauthorized" });
  } finally {
    resetClock();
  }
});

test("a 401 on a current projectRuns answer halts all five the same way", async () => {
  try {
    const h = await boot("halt-current", { search: "?slice=r3-1" });
    const current = requests(h.calls, "projectRuns")[0];
    assert.deepEqual(JSON.parse(current.body ?? ""), { limit: 200 });
    const callsAt401 = h.calls.length;
    const publishedAt401 = h.published.length;
    const panels = h.state();
    current.answer(401, { error: "unauthorized" });
    await flush();
    assert.equal(h.api.isHalted(), true);
    assert.deepEqual(h.globals[h.globals.length - 1], { kind: "no-token" });
    for (const p of ["status", "inbox", "runs", "competence"] as const) {
      assert.equal(requests(h.calls, p)[0].aborted, true, `the 401 aborts the ${p} request`);
    }
    await tick(120_000);
    assert.equal(h.calls.length, callsAt401, "a halted page starts no request");
    assert.deepEqual(h.globals[h.globals.length - 1], { kind: "no-token" });
    assert.equal(h.published.length, publishedAt401, "the halt publishes no panel state");
    assert.deepEqual(h.state(), panels);
    const health = h.api.call<{ events_max_id: number }>("/v1/health");
    await flush();
    assert.equal(h.calls.length, callsAt401, "a halted module records no fetch for call()");
    assert.deepEqual(await health, { kind: "unauthorized" });
  } finally {
    resetClock();
  }
});

test("an obsolete answer on the shipped page keeps the attempt count it did not spend", async () => {
  try {
    const h = await boot("obsolete-attempts", { search: "?slice=r3-1" });
    for (const p of ["inbox", "runs", "projectRuns", "competence"] as const) {
      requests(h.calls, p)[0].answer(200, { fine: p });
    }
    await flush();
    // attempt 1 is earned by a real network failure
    requests(h.calls, "status")[0].fail();
    await flush();
    assert.deepEqual(h.globals[h.globals.length - 1], { kind: "disconnected", retryInS: 1 });
    await tick(2000); // the 1 s step and the 2 s spacing: the attempt-1 read starts
    assert.equal(requests(h.calls, "status").length, 2);
    const obsolete = requests(h.calls, "status")[1];
    // the operator shows all dead rows while that read is in flight: it is obsolete when it answers
    h.api.setAgeFilters({ dead: true, old: false });
    obsolete.answer(200, { sessions: ["stale"] });
    await flush();
    // the discard lands nothing but frees the slot for the current read
    assert.deepEqual(h.state().status, { data: null, error: null, loading: true, completedAt: null });
    await tick(2000);
    assert.equal(requests(h.calls, "status").length, 3, "the discarded answer freed the slot");
    const current = requests(h.calls, "status")[2];
    assert.deepEqual(JSON.parse(current.body ?? ""), {});
    current.fail();
    await flush();
    // release() spent no attempt, so the earned 1 is still there: this failure reports the 2 s step
    assert.deepEqual(h.globals.filter((g) => g.kind === "disconnected"), [
      { kind: "disconnected", retryInS: 1 },
      { kind: "disconnected", retryInS: 2 },
    ]);
  } finally {
    resetClock();
  }
});

test("no token in the fragment: the page halts on the first load and never reads a source", async () => {
  try {
    const h = await boot("no-token", { search: "?dead=1", hash: "" });
    // start() finds no token and halts before health and before any source
    assert.equal(h.api.isHalted(), true);
    assert.deepEqual(h.calls, [], "no token: no request at all");
    assert.deepEqual(h.globals, [{ kind: "no-token" }]);
    assert.equal(h.published.length, 0, "no panel state is published");
    await tick(120_000);
    assert.deepEqual(h.calls, []);
    assert.deepEqual(h.globals, [{ kind: "no-token" }]);
  } finally {
    resetClock();
  }
});

test("the token rides only in memory and on the request header, never in the URL or storage", async () => {
  try {
    const h = await boot("token-memory", { search: "?slice=r3-1", hash: "#token=tok" });
    assert.equal(h.api.getToken(), "tok");
    // every URL the page wrote drops the fragment
    for (const u of h.stubs.urls) assert.equal(u.includes("token"), false, u);
    assert.deepEqual(h.stubs.urls, ["/ui?slice=r3-1"]);
    h.api.setAgeFilters({ dead: true, old: true });
    h.api.setRunsSlice("r3-2");
    for (const u of h.stubs.urls) assert.equal(u.includes("token"), false, u);
    assert.equal(h.stubs.urls[h.stubs.urls.length - 1], "/ui?dead=1&old=1&slice=r3-2");
    // no storage API is touched at all
    for (const key of ["localStorage", "sessionStorage", "indexedDB"] as const) {
      assert.equal(key in globalThis, false, `${key} is not present in the harness`);
    }
  } finally {
    resetClock();
  }
});

test("live.ts's production wiring: health, connect, event, reconnect and a stream 401 dirties and halts the page", async () => {
  try {
    // the plain module: this is the instance live.ts's production dependencies reach
    const h = await boot(null, { search: "?dead=1", hash: "#token=tok" });
    assert.deepEqual(h.stubs.urls, ["/ui?dead=1"]); // the fragment is gone at the live call site too
    for (const p of ["status", "inbox", "runs", "projectRuns", "competence"] as const) {
      assert.equal(requests(h.calls, p).length, 1, p);
      requests(h.calls, p)[0].answer(200, { first: p });
    }
    await flush();
    const live = await import("../src/live.ts");
    live.startLive(h.api.getEventsMaxId());
    await flush();
    const opened = requests(h.calls, "events");
    assert.equal(opened.length, 1);
    assert.equal(opened[0].path, "/v1/events?after=5");
    assert.equal(opened[0].auth, "Bearer tok"); // the token still rides only on the request
    const s1 = feedStream(opened[0]);
    await flush(); // let the connection's own path run: setGlobal(ok), then markAllDirty
    // the first connection's markAllDirty starts all five again at the 2 s spacing; nothing else does
    await tick(2_000);
    for (const p of ["status", "inbox", "runs", "projectRuns", "competence"] as const) {
      assert.equal(requests(h.calls, p).length, 2, `the first connection re-reads ${p}`);
    }
    for (const p of ["status", "inbox", "runs", "projectRuns", "competence"] as const) {
      requests(h.calls, p)[1].answer(200, { second: p });
    }
    await flush();
    // one event arrives: it is a refresh signal only, and its own markAllDirty starts all five. Its
    // data carries a marker no panel may ever show (the row-44 assertion below checks for it).
    s1.push('id: 6\nevent: hook\ndata: {"leak":"event"}\n\n');
    await flush();
    await tick(2_000);
    for (const p of ["status", "inbox", "runs", "projectRuns", "competence"] as const) {
      assert.equal(requests(h.calls, p).length, 3, `the event re-reads ${p}`);
    }
    assert.deepEqual(new Set(h.calls.map(panelOf)),
      new Set(["health", "status", "inbox", "runs", "projectRuns", "competence", "events"]));
    for (const p of ["status", "inbox", "runs", "projectRuns", "competence"] as const) {
      requests(h.calls, p)[2].answer(200, { third: p });
    }
    await flush();
    // the event carried no rendered content: every panel's data is its own answer, never the
    // event's payload (R8 "events as refresh signal only"), and no published snapshot holds it
    for (const p of ["status", "inbox", "runs", "projectRuns", "competence"] as const) {
      assert.deepEqual(h.state()[p].data, { third: p }, `the event rendered nothing into ${p}`);
    }
    assert.deepEqual(Object.keys(h.state()).sort(), ["competence", "inbox", "projectRuns", "runs", "status"]);
    for (const snapshot of h.published) {
      assert.equal(JSON.stringify(snapshot).includes("leak"), false,
        `no published panel snapshot carries the event's data: ${JSON.stringify(snapshot)}`);
    }
    // the stream dies on the network: the banner shows the live backoff, then the loop reconnects
    s1.drop();
    await flush();
    await flush();
    assert.deepEqual(h.globals[h.globals.length - 1], { kind: "disconnected", retryInS: 1 });
    await tick(1_000);
    const reopened = requests(h.calls, "events");
    assert.equal(reopened.length, 2, "the loop reconnects");
    assert.equal(reopened[1].path, "/v1/events?after=6"); // the cursor followed the event's id
    // the dropped connection is closed, not left open: live.ts's close() aborts its own fetch
    assert.equal(opened[0].aborted, true, "a closed stream aborts its own connection");
    const s2 = feedStream(reopened[1]);
    const healthBefore = requests(h.calls, "health").length;
    await flush();
    await flush();
    await flush();
    assert.equal(requests(h.calls, "health").length, healthBefore + 1, "a reconnect reads health first");
    requests(h.calls, "health")[healthBefore].answer(200, { events_max_id: 6 });
    await flush();
    await tick(2_000);
    // the reconnect's markAllDirty starts all five a fourth time, and no sixth source appears
    for (const p of ["status", "inbox", "runs", "projectRuns", "competence"] as const) {
      assert.equal(requests(h.calls, p).length, 4, `the reconnect re-reads ${p}`);
    }
    // a 401 on the stream runs the module's halt: no-token, and every open request aborted
    const callsAt401 = h.calls.length;
    s2.drop();
    await flush();
    await tick(2_000); // the 2 s backoff, then the reopen answers 401
    const last = requests(h.calls, "events");
    assert.equal(last.length, 3);
    last[2].answer(401, { error: "unauthorized" });
    await flush();
    await flush();
    assert.equal(h.api.isHalted(), true);
    assert.deepEqual(h.globals[h.globals.length - 1], { kind: "no-token" });
    for (const p of ["status", "inbox", "runs", "projectRuns", "competence"] as const) {
      assert.equal(requests(h.calls, p)[3].aborted, true, `the stream 401 aborts the ${p} request`);
    }
    await tick(120_000);
    assert.equal(h.calls.length, callsAt401 + 1, "a halted page starts no further request");
    assert.deepEqual(h.globals[h.globals.length - 1], { kind: "no-token" });
    live.stopLive();
  } finally {
    resetClock();
  }
});

// ---- Task 7 (spec R15; AC15 scheme/storage parts) ----
//
// The scheme is the only persisted choice, and it is stored separately from the token and the view.
// These cases pin the storage key, the invalid-value fallthrough and the OS following, which the
// browser rows of Task 7 (plan finding 6) can only observe end to end.
import {
  SCHEME_STORAGE_KEY, followsSystem, readSavedScheme, resolveTheme, writeSavedScheme,
} from "../src/view-state.ts";

function fakeStorage(initial: Record<string, string> = {}) {
  const items = new Map(Object.entries(initial));
  return {
    items,
    getItem: (k: string) => (items.has(k) ? (items.get(k) as string) : null),
    setItem: (k: string, v: string) => { items.set(k, v); },
    removeItem: (k: string) => { items.delete(k); },
  };
}

test("the saved scheme uses one named key and nothing else is persisted", () => {
  assert.equal(SCHEME_STORAGE_KEY, "anjir.scheme");
  const st = fakeStorage();
  assert.equal(readSavedScheme(st), null);
  writeSavedScheme(st, "dark");
  assert.deepEqual([...st.items.entries()], [[SCHEME_STORAGE_KEY, "dark"]]);
  assert.equal(readSavedScheme(st), "dark");
  writeSavedScheme(st, "light");
  assert.deepEqual([...st.items.entries()], [[SCHEME_STORAGE_KEY, "light"]]);
  // System is the default, so it removes the stored choice instead of storing a third value
  writeSavedScheme(st, "system");
  assert.deepEqual([...st.items.entries()], []);
  assert.equal(readSavedScheme(st), null);
  // and no view key, slice or token ever reaches storage
  writeSavedScheme(st, "dark");
  const stored = JSON.stringify([...st.items.entries()]);
  for (const word of ["token", "dead", "old", "slice", "study", "profile"]) {
    assert.equal(stored.includes(word), false, word);
  }
});

test("an invalid stored scheme is ignored, so the URL value or System still wins", () => {
  for (const bad of ["purple", "", "DARK", "1"]) {
    const st = fakeStorage({ [SCHEME_STORAGE_KEY]: bad });
    assert.equal(readSavedScheme(st), null, bad);
    assert.deepEqual(readView("", readSavedScheme(st)), DEFAULT_VIEW, bad);
    assert.equal(readView("?scheme=light", readSavedScheme(st)).scheme, "light", bad);
  }
  const dark = fakeStorage({ [SCHEME_STORAGE_KEY]: "dark" });
  assert.equal(readView("", readSavedScheme(dark)).scheme, "dark");
  assert.equal(readView("?scheme=light", readSavedScheme(dark)).scheme, "light"); // URL wins
  assert.equal(readView("?scheme=bogus", readSavedScheme(dark)).scheme, "dark"); // saved wins over System
});

test("a storage that refuses to read or write leaves the page on System and never throws", () => {
  const hostile = {
    getItem: () => { throw new Error("denied"); },
    setItem: () => { throw new Error("denied"); },
    removeItem: () => { throw new Error("denied"); },
  };
  assert.equal(readSavedScheme(hostile), null);
  writeSavedScheme(hostile, "dark"); // no throw
  assert.equal(readSavedScheme(null), null);
  writeSavedScheme(null, "dark"); // no throw
});

test("System follows the OS setting; an explicit choice does not", () => {
  assert.equal(followsSystem("system"), true);
  assert.equal(followsSystem("light"), false);
  assert.equal(followsSystem("dark"), false);
  assert.equal(resolveTheme("system", true), "dark");
  assert.equal(resolveTheme("system", false), "light");
  assert.equal(resolveTheme("light", true), "light");
  assert.equal(resolveTheme("dark", false), "dark");
  // the OS flipping only changes the resolved theme while the choice is System
  assert.equal(resolveTheme("system", false), "light");
  assert.equal(resolveTheme("system", true), "dark");
  assert.equal(resolveTheme("dark", false), "dark");
  assert.equal(resolveTheme("light", true), "light");
});

test("clearing the slice re-reads runs unfiltered and leaves projectRuns' independent read alone (Task 10)", async () => {
  try {
    // The Clear control calls `setRunsSlice("")` (the shell's one slice writer), so this is the exact
    // production path: the URL loses the key, the runs read asks for the unfiltered 50, and the strip's
    // independent newest-200 read is neither re-sent nor given a slice (AC11, R15).
    const h = await boot("t10-clear", { search: "?slice=r3-1" });
    assert.deepEqual(h.stubs.urls, ["/ui?slice=r3-1"]);
    assert.deepEqual(JSON.parse(requests(h.calls, "runs")[0].body ?? ""), { limit: 50, slice: "r3-1" });
    assert.deepEqual(JSON.parse(requests(h.calls, "projectRuns")[0].body ?? ""), { limit: 200 });
    for (const p of ["status", "inbox", "runs", "projectRuns", "competence"] as const) {
      requests(h.calls, p)[0].answer(200, { settled: p });
    }
    await flush();
    h.api.setRunsSlice("");
    assert.equal(h.stubs.urls[h.stubs.urls.length - 1], "/ui", "the cleared slice leaves the URL");
    await tick(2_000);
    const cleared = requests(h.calls, "runs")[1];
    assert.deepEqual(JSON.parse(cleared.body ?? ""), { limit: 50 }, "the cleared read asks for every slice");
    assert.equal(requests(h.calls, "projectRuns").length, 1, "the strip's read is never re-sent by a clear");
    // and no other source is re-read: the slice reaches the runs source alone
    for (const p of ["status", "inbox", "competence"] as const) {
      assert.equal(requests(h.calls, p).length, 1, `a slice clear starts no ${p} request`);
    }
    cleared.answer(200, { runs: [] });
    await flush();
    assert.deepEqual(h.state().runs.data, { runs: [] });
  } finally {
    resetClock();
  }
});
