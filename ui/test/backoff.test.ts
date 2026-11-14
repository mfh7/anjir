import { test } from "node:test";
import assert from "node:assert/strict";
import { nextDelay } from "../src/backoff.ts";

test("sequence 1,2,4,8,16,30,30,...", () => {
  const got = [0, 1, 2, 3, 4, 5, 6, 7, 50].map(nextDelay);
  assert.deepEqual(got, [1, 2, 4, 8, 16, 30, 30, 30, 30]);
});

test("bad input falls back to the first step", () => {
  assert.equal(nextDelay(-3), 1);
  assert.equal(nextDelay(Number.NaN), 1);
});
