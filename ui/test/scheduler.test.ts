import { test } from "node:test";
import assert from "node:assert/strict";
import { Scheduler, PANELS, type Panel } from "../src/scheduler.ts";
import { nextDelay } from "../src/backoff.ts";

function make() {
  const clock = { t: 100000 };
  const started: Panel[] = [];
  const s = new Scheduler({ now: () => clock.t, start: (p) => started.push(p) });
  const count = (p: Panel) => started.filter((x) => x === p).length;
  return { clock, started, s, count };
}

test("burst of 20 dirty marks gives one start per panel, then at most 1 per 2 s", () => {
  const { clock, s, started } = make();
  for (let i = 0; i < 20; i++) { s.markAllDirty(); s.tick(); }
  assert.equal(started.length, 5);
  for (const p of PANELS) s.done(p, true);
  // new burst inside the 2 s window: nothing starts
  for (let i = 0; i < 20; i++) { s.markAllDirty(); clock.t += 50; assert.deepEqual(s.tick(), []); }
  assert.equal(started.length, 5);
  // window elapsed (2000 ms from the start): one more start per panel
  clock.t = 100000 + 2000;
  s.tick();
  assert.equal(started.length, 10);
  // no 2 s window ever holds two starts of one panel
  for (const p of PANELS) s.done(p, true);
  s.markAllDirty(); clock.t += 1999; assert.deepEqual(s.tick(), []);
  clock.t += 1; assert.equal(s.tick().length, 5);
});

test("no start while that panel has a request in flight", () => {
  const { clock, s, count } = make();
  s.markDirty("inbox"); s.tick();
  clock.t += 10000; s.markDirty("inbox");
  assert.deepEqual(s.tick(), []);
  assert.equal(count("inbox"), 1);
  assert.equal(s.nextWakeAt(), null);
  s.done("inbox", true);
  assert.deepEqual(s.tick(), ["inbox"]); // the mark made during flight is kept
  assert.equal(count("inbox"), 2);
});

test("other panels are independent of a panel in flight", () => {
  const { s } = make();
  s.markDirty("runs"); s.tick();
  s.markDirty("runs"); s.markDirty("status");
  assert.deepEqual(s.tick(), ["status"]);
});

test("failed or timed-out request is eligible only after nextDelay(attempt)", () => {
  const { clock, s, count } = make();
  s.markDirty("status"); s.tick();
  let failedAt = clock.t;
  for (let attempt = 0; attempt < 8; attempt++) {
    clock.t += 2000; // spacing already elapsed: only the backoff is measured
    s.done("status", false);
    failedAt = clock.t;
    const wait = nextDelay(attempt) * 1000;
    assert.equal(s.nextWakeAt(), failedAt + wait, `wake ${attempt}`);
    clock.t = failedAt + wait - 1;
    s.markAllDirty(); // extra marks never shorten the backoff
    assert.ok(!s.tick().includes("status"), `early start at attempt ${attempt}`);
    clock.t = failedAt + wait;
    assert.ok(s.tick().includes("status"), `no start at attempt ${attempt}`);
  }
  assert.equal(count("status"), 9);
});

test("a failure retries without any new mark", () => {
  const { clock, s } = make();
  s.markDirty("runs"); s.tick();
  clock.t += 2000;
  s.done("runs", false);
  clock.t += 999;
  assert.deepEqual(s.tick(), []);
  clock.t += 1;
  assert.deepEqual(s.tick(), ["runs"]);
});

test("D6 spacing still applies when the backoff is shorter", () => {
  const { clock, s } = make();
  s.markDirty("runs"); s.tick();
  s.done("runs", false); // backoff 1 s, but 2 s spacing from the start
  clock.t += 1999;
  assert.deepEqual(s.tick(), []);
  clock.t += 1;
  assert.deepEqual(s.tick(), ["runs"]);
});

test("a panel in backoff does not delay the others", () => {
  const { clock, s } = make();
  s.markDirty("runs"); s.tick();
  clock.t += 2000; s.done("runs", false); // 1 s step
  clock.t += 1000; s.tick();
  clock.t += 2000; s.done("runs", false); // 2 s step
  s.markAllDirty();
  assert.deepEqual(s.tick().sort(), ["competence", "inbox", "projectRuns", "status"]);
  clock.t += 1999;
  assert.ok(!s.tick().includes("runs"));
  clock.t += 1;
  assert.ok(s.tick().includes("runs"));
});

test("success resets the attempt count", () => {
  const { clock, s } = make();
  s.markDirty("inbox"); s.tick();
  s.done("inbox", false);
  clock.t += 2000; s.tick();
  s.done("inbox", false);
  assert.equal(s.attempts("inbox"), 2);
  clock.t += 4000; assert.deepEqual(s.tick(), ["inbox"]);
  s.done("inbox", true);
  assert.equal(s.attempts("inbox"), 0);
  clock.t += 2000; s.markDirty("inbox"); assert.deepEqual(s.tick(), ["inbox"]);
  clock.t += 2000; s.done("inbox", false);
  clock.t += 1000; // back to the 1 s step, not 4 s
  assert.deepEqual(s.tick(), ["inbox"]);
});

test("a reconnect mark dirties all five sources", () => {
  const { s } = make();
  assert.deepEqual(s.tick(), []);
  s.markAllDirty();
  assert.deepEqual(s.tick(), [...PANELS]);
});

test("nextWakeAt reports spacing for a dirty idle panel", () => {
  const { clock, s } = make();
  assert.equal(s.nextWakeAt(), null);
  s.markDirty("status"); s.tick(); s.done("status", true);
  s.markDirty("status");
  assert.equal(s.nextWakeAt(), clock.t + 2000);
});
