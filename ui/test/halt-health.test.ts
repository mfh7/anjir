// Task 6 fix 3, code-line table (PM design review 2, "Required change" item 6): the production
// wiring for `live.ts:75` — the `unauthorized` check in the loop that reads health before a stream
// whose cursor is unknown (a first load whose health read failed, so `eventsMaxId` is null).
//
// It needs the plain `api.ts` instance (live.ts's production dependencies bind it) and that instance
// un-halted at this file's start, hence a file of its own: node gives each test file its own process
// and a halt is permanent for a module instance.
import { test } from "node:test";
import assert from "node:assert/strict";
import { boot, flush, requests, resetClock, tick } from "./api-harness.ts";

test("a 401 on the health read that starts an unknown-cursor stream halts the page before it opens", async () => {
  try {
    // the first-load health read fails (a 500, not a 401): start() does not halt and knows no cursor
    const h = await boot(null, { search: "?dead=1", healthStatus: 500 });
    assert.equal(h.api.isHalted(), false);
    assert.equal(h.api.getEventsMaxId(), null, "no cursor: health did not answer");
    for (const p of ["status", "inbox", "runs", "projectRuns", "competence"] as const) {
      assert.equal(requests(h.calls, p).length, 1, `the first load leaves ${p} in flight`);
    }
    const live = await import("../src/live.ts");
    live.startLive(null);
    await flush();
    const healths = requests(h.calls, "health");
    assert.equal(healths.length, 2, "an unknown cursor reads health before opening at after=0");
    assert.equal(requests(h.calls, "events").length, 0, "and never opens before that answer");
    const callsAt401 = h.calls.length;
    // a 401 on that health read runs the module's own halt
    healths[1].answer(401, { error: "unauthorized" });
    await flush();
    assert.equal(h.api.isHalted(), true);
    assert.deepEqual(h.globals[h.globals.length - 1], { kind: "no-token" });
    for (const p of ["status", "inbox", "runs", "projectRuns", "competence"] as const) {
      assert.equal(requests(h.calls, p)[0].aborted, true, `the halt aborts the open ${p} request`);
    }
    await tick(120_000);
    assert.equal(h.calls.length, callsAt401, "a halted page starts no request");
    assert.equal(requests(h.calls, "events").length, 0, "and never opens the stream");
    assert.deepEqual(h.globals[h.globals.length - 1], { kind: "no-token" }, "and stays no-token");
    live.stopLive();
  } finally {
    resetClock();
  }
});
