import { test } from "node:test";
import assert from "node:assert/strict";
import {
  afterConnect, classifyStream, failure, followCursor, runLive, startLive, stopLive, IDLE_MS,
  type LiveDeps, type ReadResult, type Stream,
} from "../src/live.ts";
import type { Call } from "../src/api.ts";
import { Scheduler } from "../src/scheduler.ts";
import type { HealthOutput } from "../src/api-types.ts";

test("cursor follows each event id, keeps it for a frame without id", () => {
  assert.equal(followCursor(5, 6), 6);
  assert.equal(followCursor(6, null), 6);
});

test("afterConnect fixes the cursor only", () => {
  assert.deepEqual(afterConnect(10, 10), { cursor: 10, reset: false });
  assert.deepEqual(afterConnect(10, 12), { cursor: 10, reset: false });
});

test("reconnect drops the cursor to events_max_id when it is lower, ", () => {
  assert.deepEqual(afterConnect(50, 7), { cursor: 7, reset: true });
  assert.deepEqual(afterConnect(50, null), { cursor: 50, reset: false });
});

test("stream status: 200 connects, 401 halts, 503 and others retry", () => {
  assert.equal(classifyStream(200), "ok");
  assert.equal(classifyStream(401), "halt");
  assert.equal(classifyStream(503), "retry");
  assert.equal(classifyStream(500), "retry");
});

test("network failure shows the line with the backoff; 503 backs off without it", () => {
  assert.deepEqual([0, 1, 2, 5, 9].map((a) => failure(true, a)), [
    { line: true, retryInS: 1 }, { line: true, retryInS: 2 }, { line: true, retryInS: 4 },
    { line: true, retryInS: 30 }, { line: true, retryInS: 30 },
  ]);
  assert.deepEqual(failure(false, 2), { line: false, retryInS: 4 });
});

// ---- the loop, with injected stream, health, sleep and clock (review finding 4) ----

type Script = { status?: number; hasBody?: boolean; reads?: ReadResult[]; throwOnRead?: boolean; openFails?: boolean; advance?: number };

function harness(scripts: Script[], healths: Array<Call<HealthOutput>>, first: number | null, stopAfterOpens = scripts.length) {
  const log: string[] = [];
  const opens: number[] = [];
  const sleeps: number[] = [];
  const globals: string[] = [];
  const clock = { t: 0 };
  const dirties: string[][] = [];
  let stoppedFlag = false;
  let halted = 0;
  let marks = 0;
  let healthCalls = 0;
  const deps: LiveDeps = {
    token: () => "tok",
    open: async (cursor) => {
      opens.push(cursor);
      const sc = scripts[opens.length - 1] ?? { status: 200, reads: [{ done: true }] };
      if (sc.openFails) throw new Error("net");
      const reads = [...(sc.reads ?? [{ done: true } as ReadResult])];
      const stream: Stream = {
        status: sc.status ?? 200,
        hasBody: sc.hasBody ?? true,
        read: async (idleMs) => {
          assert.equal(idleMs, IDLE_MS);
          if (sc.throwOnRead) throw new Error("net");
          clock.t += sc.advance ?? 0;
          return reads.shift() ?? { done: true };
        },
        close: async () => undefined,
      };
      return stream;
    },
    health: async () => {
      const h = healths[healthCalls++] ?? { kind: "disconnected" as const };
      return h;
    },
    sleep: async (s) => {
      sleeps.push(s);
      if (opens.length >= stopAfterOpens) stoppedFlag = true;
    },
    now: () => clock.t,
    stopped: () => stoppedFlag,
    markAllDirty: () => {
      marks += 1;
      const fresh = new Scheduler({ now: () => clock.t, start: () => undefined });
      fresh.markAllDirty();
      dirties.push(fresh.tick()); // the sources one all-dirty mark actually starts
    },
    setGlobal: (g) => globals.push(g.kind === "disconnected" ? `disc${g.retryInS}` : g.kind),
    halt: () => { halted += 1; },
  };
  return { deps, opens, sleeps, globals, dirties, get marks() { return marks; }, get halted() { return halted; }, get healthCalls() { return healthCalls; }, clock };
}

const okHealth = (n: number): Call<HealthOutput> => ({ kind: "ok", data: { events_max_id: n } as HealthOutput });
const frame = (id: number) => `id: ${id}\nevent: x\ndata: {}\n\n`;

test("first connect marks all five sources dirty; reconnect reopens at the last id seen", async () => {
  const h = harness([
    { reads: [{ done: false, text: frame(8) + frame(9) }, { done: true }] },
    { reads: [{ done: true }] },
  ], [okHealth(9)], 5);
  await runLive(h.deps, 5);
  assert.deepEqual(h.opens, [5, 9]);
  assert.ok(h.marks >= 3); // connect + events + reconnect
  // every mark dirties all five sources (R8: the reconnect/event path is not a four-source path):
  // one on connect, one for the event batch, one on reconnect
  assert.equal(h.dirties.length, 3);
  for (const started of h.dirties) assert.deepEqual(started, ["status", "inbox", "runs", "projectRuns", "competence"]);
  assert.equal(h.halted, 0);
});

test("reconnect after a ledger swap lowers the cursor and reopens", async () => {
  const h = harness([
    { reads: [{ done: false, text: frame(50) }, { done: true }] },
    { reads: [{ done: true }] },
    { reads: [{ done: true }] },
  ], [okHealth(7)], 5, 3);
  await runLive(h.deps, 5);
  assert.deepEqual(h.opens.slice(0, 3), [5, 50, 7]); // reopens at the last id, then health lowers it
});

test("an unknown first cursor reads health first and never opens at after=0", async () => {
  const h = harness([{ reads: [{ done: true }] }], [{ kind: "disconnected" }, { kind: "error", error: "x" }, okHealth(42)], null, 1);
  await runLive(h.deps, null);
  assert.deepEqual(h.opens, [42]);
  assert.equal(h.healthCalls, 3);
  assert.deepEqual(h.sleeps.slice(0, 2), [1, 2]);
  assert.deepEqual(h.globals.filter((g) => g.startsWith("disc")), ["disc1"]); // the 503-like error shows no line
});

test("a 401 on the stream halts without a banner", async () => {
  const h = harness([{ status: 401, hasBody: false }], [], 3);
  await runLive(h.deps, 3);
  assert.equal(h.halted, 1);
  assert.equal(h.opens.length, 1);
  assert.deepEqual(h.globals, []);
});

test("a 401 on the health read of a first load with an unknown cursor halts before opening", async () => {
  // first load whose health read answered 401, so the loop starts with no cursor: the cursor-null
  // health loop must halt on 401 rather than back off into a stream it has no token for
  const h = harness([{ reads: [{ done: true }] }], [{ kind: "unauthorized" }, okHealth(9)], null, 1);
  await runLive(h.deps, null);
  assert.equal(h.halted, 1);
  assert.deepEqual(h.opens, [], "a 401 health read never opens the stream");
  assert.equal(h.healthCalls, 1, "and reads health no further");
  assert.deepEqual(h.sleeps, [], "and backs off no further");
});

test("a 401 on the health read of a reconnect halts", async () => {
  const h = harness([{ reads: [{ done: true }] }, { reads: [{ done: true }] }], [{ kind: "unauthorized" }], 3, 2);
  await runLive(h.deps, 3);
  assert.equal(h.halted, 1);
});

test("a 503 backs off without the disconnected line", async () => {
  const h = harness([{ status: 503, hasBody: false }, { status: 503, hasBody: false }], [], 3, 2);
  await runLive(h.deps, 3);
  assert.deepEqual(h.sleeps, [1, 2]);
  assert.equal(h.globals.some((g) => g.startsWith("disc")), false);
  assert.equal(h.marks, 0);
});

test("a network failure shows the line and the backoff grows", async () => {
  const h = harness([{ openFails: true }, { openFails: true }, { openFails: true }], [], 3, 3);
  await runLive(h.deps, 3);
  assert.deepEqual(h.sleeps, [1, 2, 4]);
  assert.deepEqual(h.globals, ["disc1", "disc2", "disc4"]);
});

test("a silent stream (no byte for IDLE_MS) is a network failure with the line", async () => {
  const h = harness([{ reads: [{ idle: true }] }], [], 3, 1);
  await runLive(h.deps, 3);
  assert.deepEqual(h.globals, ["ok", "disc1"]);
  assert.deepEqual(h.sleeps, [1]);
});

test("a stream that closes at once keeps growing the backoff and never resets it", async () => {
  const h = harness([{}, {}, {}, {}], [okHealth(3), okHealth(3), okHealth(3)], 3, 4);
  await runLive(h.deps, 3);
  assert.deepEqual(h.sleeps, [1, 2, 4, 8]);
});

test("the backoff resets after a delivered byte, or after 15 s open", async () => {
  const bytes = harness([
    { openFails: true },
    { reads: [{ done: false, text: ": ping\n\n" }, { done: true }] },
    {},
  ], [okHealth(3), okHealth(3)], 3, 3);
  await runLive(bytes.deps, 3);
  assert.deepEqual(bytes.sleeps, [1, 1, 2]); // without the reset: 1, 2, 4
  const longOpen = harness([{ openFails: true }, { advance: 15000 }, {}], [okHealth(3), okHealth(3)], 3, 3);
  await runLive(longOpen.deps, 3);
  assert.deepEqual(longOpen.sleeps, [1, 1, 2]);
});

// ---- the production wiring end to end (Task 6 fix 2) ----
//
// This case runs the shipped `live.ts` against the shipped `api.ts` through `api-harness.ts`: `token`,
// `health`, `markAllDirty`, `setGlobal` and `halt` are the module's own functions, so the halt that
// live.ts reaches is the page's real one. It is the only case in this file that uses the plain
// `api.ts` instance, because a halt is permanent for a module instance and node runs this file as
// its own process. (filters.test.ts's plain-instance case covers the stream 401 halt.)
import { boot, feedStream, flush, requests, resetClock, tick } from "./api-harness.ts";

test("live.ts's production deps: a reconnect reads health, then a health 401 halts the page and aborts all five", async () => {
  try {
    const h = await boot(null, { search: "?dead=1", hash: "#token=tok" });
    // the first load leaves the five sources in flight, so the halt has something to abort
    assert.equal(h.calls.length, 6, "health and the five sources are in flight");
    startLive(h.api.getEventsMaxId());
    await flush();
    await flush();
    const opened = requests(h.calls, "events");
    assert.equal(opened.length, 1);
    assert.equal(opened[0].path, "/v1/events?after=5");
    assert.equal(opened[0].auth, "Bearer tok");
    const s1 = feedStream(opened[0]);
    await flush(); // the connection's own path: setGlobal(ok), then markAllDirty
    // the stream dies: the loop backs off 1 s and reopens
    s1.drop();
    await flush();
    await flush();
    assert.deepEqual(h.globals[h.globals.length - 1], { kind: "disconnected", retryInS: 1 });
    await tick(1_000);
    const reopened = requests(h.calls, "events");
    assert.equal(reopened.length, 2, "the loop reconnects");
    const s2 = feedStream(reopened[1]);
    await flush();
    await flush();
    const healths = requests(h.calls, "health");
    assert.equal(healths.length, 2, "a reconnect reads health first");
    const callsAtHalt = h.calls.length;
    // a 401 on that health read runs the module's own halt()
    healths[1].answer(401, { error: "unauthorized" });
    await flush();
    await flush();
    assert.equal(h.api.isHalted(), true);
    assert.deepEqual(h.globals[h.globals.length - 1], { kind: "no-token" });
    // the reconnect never reached markAllDirty, and every open source was aborted
    for (const p of ["status", "inbox", "runs", "projectRuns", "competence"] as const) {
      const c = requests(h.calls, p)[0];
      assert.equal(c.aborted, true, `the halt aborts the open ${p} request (init.signal.aborted)`);
      assert.equal(c.signal?.aborted, true, `${p} signal`);
    }
    await tick(120_000);
    assert.equal(h.calls.length, callsAtHalt, "a halted page starts no request");
    assert.equal(requests(h.calls, "events").length, 2, "the stream loop does not reopen");
    assert.deepEqual(h.globals[h.globals.length - 1], { kind: "no-token" }, "and stays no-token");
    s2.end();
    await flush();
    stopLive();
  } finally {
    resetClock();
  }
});
