// R3.1 Task 7 fix 1 (review 1 B1, m5): a source mark (a Retry click, or a view change that dates a
// source) lasts until an outcome lands, never until the first publication. The retried read's own
// `loading: true` publication keeps the old error and the old completed time, so a mark that ended on
// any publication would drop while the request is still in flight (review 1 B1): the region would show
// its stale error and its Retry, and it would be counted failed for the whole read.
import { test } from "node:test";
import assert from "node:assert/strict";
import { TIMEOUT_MS, emptyPanels, type PanelError, type Panels, type PanelState } from "../src/api.ts";
import type { Panel } from "../src/scheduler.ts";
import { dropLanded, retryMarkDone, type SourceMark } from "../src/source-marks.ts";

function state<T>(patch: Partial<PanelState<T>> = {}): PanelState<T> {
  return { data: null, error: null, loading: false, completedAt: null, ...patch };
}

const HTTP: PanelError = { kind: "http", operation: "status", elapsedMs: 1_500, timeoutMs: TIMEOUT_MS, message: "boom" };
const TIMEOUT: PanelError = { kind: "timeout", operation: "status", elapsedMs: TIMEOUT_MS, timeoutMs: TIMEOUT_MS };

test("a mark ends only on a new outcome, never on the loading publication", () => {
  const mark: SourceMark = state({ error: HTTP, completedAt: 900_000 });
  // the click: nothing published yet, so the mark is still waiting
  assert.equal(retryMarkDone(mark, mark), false);
  // the retried read started: the source keeps its old error and completed time and only sets loading
  assert.equal(retryMarkDone(mark, state({ error: HTTP, completedAt: 900_000, loading: true })), false);
  // and a second loading publication of the same in-flight read still does not end it
  assert.equal(retryMarkDone(mark, state({ error: HTTP, completedAt: 900_000, loading: true })), false);
  // a timeout lands: its own error object is the outcome
  assert.equal(retryMarkDone(mark, state({ error: TIMEOUT, completedAt: 900_000, loading: true })), true);
  // an HTTP error lands
  assert.equal(retryMarkDone(mark, state({ error: { ...HTTP, message: "again" }, completedAt: 900_000 })), true);
  // a success lands
  assert.equal(retryMarkDone(mark, state({ error: null, completedAt: 1_000_000 })), true);
  // loading returning to false with no new error or completed time is an outcome too (a network drop)
  assert.equal(retryMarkDone(mark, state({ error: HTTP, completedAt: 900_000, loading: false })), true);
  // a mark taken while the source was already loading still ends when that read lands
  const inflight: SourceMark = state({ error: HTTP, completedAt: 900_000, loading: true });
  assert.equal(retryMarkDone(inflight, state({ error: null, completedAt: 1_000_000 })), true);
});

test("a mark with no earlier read ends on the first completed answer", () => {
  const mark: SourceMark = state();
  assert.equal(retryMarkDone(mark, state({ loading: true })), false);
  assert.equal(retryMarkDone(mark, state({ completedAt: 5 })), true);
});

test("dropLanded forgets only the sources that landed an outcome", () => {
  const p: Panels = emptyPanels();
  p.status = state({ error: HTTP, completedAt: 900_000 });
  p.inbox = state({ error: HTTP, completedAt: 900_000 });
  const marks = new Map<Panel, SourceMark>([["status", p.status], ["inbox", p.inbox]]);
  // the status read starts: nothing landed, so both marks stay
  const started: Panels = { ...p, status: state({ error: HTTP, completedAt: 900_000, loading: true }) };
  assert.equal(dropLanded(marks, started), marks, "an unchanged map keeps its identity, so no rerender loops");
  // the inbox answer lands: only that mark goes
  const landed: Panels = { ...started, inbox: state({ error: null, completedAt: 1_000_000 }) };
  assert.deepEqual([...dropLanded(marks, landed).keys()], ["status"]);
  // a closed source (loading back to false, no new outcome) ends its own wait
  const dropped: Panels = { ...started, inbox: state({ error: HTTP, completedAt: 900_000, loading: false }) };
  assert.deepEqual([...dropLanded(marks, dropped).keys()], ["status"]);
  // an empty map is returned as it is
  const none = new Map<Panel, SourceMark>();
  assert.equal(dropLanded(none, landed), none);
});
