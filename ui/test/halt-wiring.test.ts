// Task 6 fix 3 (code review 3, finding B3): the two R9 halt wirings the earlier rounds left
// unpinned, plus m3-1 (an empty `#token=` counts as no token).
//
// Every case drives the shipped `api.ts` / `live.ts` through `api-harness.ts`: no hand-built copy of
// the halt path and no stub of the module under test. This file exists because a halt is permanent
// for a module instance (`halted` is module state with no reset) and node gives each test *file* its
// own process: the plain `api.ts` instance — the one `live.ts`'s production dependencies bind — must
// start this file un-halted, so the source-401 case below can run the live loop on it.
import { test } from "node:test";
import assert from "node:assert/strict";
import { boot, feedStream, flush, requests, resetClock, tick } from "./api-harness.ts";

test("a 401 on a source while the stream is open closes the stream and never reopens it", async () => {
  try {
    // the plain module: the instance live.ts's production dependencies reach
    const h = await boot(null, { search: "?dead=1", hash: "#token=tok" });
    assert.deepEqual(h.stubs.urls, ["/ui?dead=1"]);
    const live = await import("../src/live.ts");
    live.startLive(h.api.getEventsMaxId());
    await flush();
    const opened = requests(h.calls, "events");
    assert.equal(opened.length, 1);
    assert.equal(opened[0].path, "/v1/events?after=5");
    assert.equal(opened[0].auth, "Bearer tok");
    const s1 = feedStream(opened[0]);
    await flush(); // the connection's own path: setGlobal(ok), then markAllDirty
    assert.deepEqual(h.globals, [{ kind: "ok" }]);
    // the five sources are still in flight, so the stream's own mark starts nothing yet
    const status = requests(h.calls, "status")[0];
    const callsBefore401 = h.calls.length;
    // a 401 on a source runs the module's halt, stream open or not
    status.answer(401, { error: "unauthorized" });
    await flush();
    assert.equal(h.api.isHalted(), true);
    // the halt's hook (onHalt/stopLive) closed the open stream: its fetch signal is aborted, so the
    // connection is not left dangling until the server ends it
    assert.equal(opened[0].aborted, true, "the halt closes the open stream");
    assert.equal(opened[0].signal?.aborted, true, "the stream's own signal is aborted");
    // one no-token line and nothing after it: the other four aborted requests record nothing, and
    // setGlobal's !halted guard keeps a late banner off a halted page
    assert.deepEqual(h.globals, [{ kind: "ok" }, { kind: "no-token" }]);
    h.api.setGlobal({ kind: "disconnected", retryInS: 1 });
    await flush();
    assert.deepEqual(h.globals, [{ kind: "ok" }, { kind: "no-token" }], "a halted page publishes no banner");
    // the dropped connection must not reopen with the rejected token, not even after many backoffs
    s1.drop();
    await flush();
    await tick(120_000);
    assert.equal(requests(h.calls, "events").length, 1, "the stream never reopens with the rejected token");
    assert.equal(h.calls.length, callsBefore401, "a halted page starts no request");
    assert.deepEqual(h.globals, [{ kind: "ok" }, { kind: "no-token" }], "and stays no-token");
    live.stopLive();
  } finally {
    resetClock();
  }
});

test("a 401 on the first-load health read halts before any source starts", async () => {
  try {
    // the first health read answers 401: start() must halt there, not start the five sources
    const h = await boot("health-401", { search: "?dead=1", healthStatus: 401 });
    assert.equal(h.api.isHalted(), true);
    assert.deepEqual(h.globals, [{ kind: "no-token" }]);
    assert.equal(h.published.length, 0, "the halt publishes no panel state");
    assert.deepEqual(h.calls.map((c) => c.path), ["/v1/health"], "the first load stops at health");
    // and nothing runs later: no source, no refresh, no second health read
    await tick(120_000);
    assert.deepEqual(h.calls.map((c) => c.path), ["/v1/health"], "a halted first load starts no source");
    assert.equal(h.calls[0].auth, "Bearer tok");
    assert.deepEqual(h.globals, [{ kind: "no-token" }]);
    assert.equal(h.published.length, 0);
  } finally {
    resetClock();
  }
});

test("an empty #token= counts as no token: no request, the no-token line, and the fragment dropped", async () => {
  try {
    const h = await boot("empty-token", { search: "?dead=1", hash: "#token=" });
    // `#token=` with no value is not a token (R9/R15): the page halts before health
    assert.equal(h.api.getToken(), null);
    assert.equal(h.api.isHalted(), true);
    assert.deepEqual(h.calls, [], "an empty token starts no request at all");
    assert.deepEqual(h.globals, [{ kind: "no-token" }]);
    assert.equal(h.published.length, 0, "no panel state is published");
    // the empty fragment is cleaned like any other, and the search survives
    assert.deepEqual(h.stubs.urls, ["/ui?dead=1"], "the fragment is dropped even when it carries no value");
    await tick(120_000);
    assert.deepEqual(h.calls, []);
    assert.deepEqual(h.globals, [{ kind: "no-token" }]);
  } finally {
    resetClock();
  }
});
