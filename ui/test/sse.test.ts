import { test } from "node:test";
import assert from "node:assert/strict";
import { SseParser, resetCursor } from "../src/sse.ts";

const frame = (id: number, kind: string, data = "{}") => `id: ${id}\nevent: ${kind}\ndata: ${data}\n\n`;

test("one frame", () => {
  const p = new SseParser();
  assert.deepEqual(p.push(frame(7, "sent", '{"a":1}')), [{ id: 7, event: "sent", data: '{"a":1}' }]);
});

test("two frames in one chunk", () => {
  const p = new SseParser();
  const out = p.push(frame(1, "a") + frame(2, "b"));
  assert.deepEqual(out.map((e) => [e.id, e.event]), [[1, "a"], [2, "b"]]);
});

test("frame split over three chunks, at any boundary", () => {
  const p = new SseParser();
  assert.deepEqual(p.push("id: 3\neve"), []);
  assert.deepEqual(p.push("nt: sent\ndata: {\"x\""), []);
  assert.deepEqual(p.push(":1}\n\n"), [{ id: 3, event: "sent", data: '{"x":1}' }]);
  const whole = frame(4, "k", "hello") + frame(5, "k", "world");
  for (let i = 0; i <= whole.length; i++) {
    const q = new SseParser();
    const out = [...q.push(whole.slice(0, i)), ...q.push(whole.slice(i))];
    assert.deepEqual(out.map((e) => e.id), [4, 5], `split at ${i}`);
  }
});

test("comment ping is ignored", () => {
  const p = new SseParser();
  assert.deepEqual(p.push(": ping\n\n"), []);
  assert.deepEqual(p.push(": ping\n\n" + frame(9, "k")).map((e) => e.id), [9]);
});

test("CRLF frame, including CR and LF in separate chunks", () => {
  const p = new SseParser();
  assert.deepEqual(p.push("id: 2\r\nevent: k\r\ndata: d\r\n\r\n"), [{ id: 2, event: "k", data: "d" }]);
  const q = new SseParser();
  assert.deepEqual(q.push("id: 2\r"), []);
  assert.deepEqual(q.push("\nevent: k\r\ndata: d\r\n\r"), []);
  assert.deepEqual(q.push("\n"), [{ id: 2, event: "k", data: "d" }]);
});

test("frame without id", () => {
  const p = new SseParser();
  assert.deepEqual(p.push("event: k\ndata: d\n\n"), [{ id: null, event: "k", data: "d" }]);
});

test("multi-line data and no-space values", () => {
  const p = new SseParser();
  assert.deepEqual(p.push("id:5\ndata: a\ndata:b\n\n"), [{ id: 5, event: "message", data: "a\nb" }]);
});

test("id does not leak into the next frame; non-numeric id is null", () => {
  const p = new SseParser();
  const out = p.push("id: 1\ndata: a\n\ndata: b\n\nid: x\ndata: c\n\n");
  assert.deepEqual(out.map((e) => e.id), [1, null, null]);
});

test("stray blank lines produce no events", () => {
  assert.deepEqual(new SseParser().push("\n\n\r\n"), []);
});

test("cursor reset when the server id is below the cursor", () => {
  assert.deepEqual(resetCursor(50, 10), { cursor: 10, reset: true });
  assert.deepEqual(resetCursor(10, 10), { cursor: 10, reset: false });
  assert.deepEqual(resetCursor(10, 50), { cursor: 10, reset: false });
});
