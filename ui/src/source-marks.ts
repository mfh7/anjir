// Source marks (R3.1 Task 7 fix 1, review 1 B1 and m5). A mark is a snapshot of one source taken at
// the moment the page asked for that source again: a Retry click, or a filter/slice change that dated
// the source. The region reads the mark as "the answer I am waiting for has not landed yet", so a
// Retry shows its loading state from the click and a filter change does not print the previous
// selection's counts as if they were current.
//
// The mark ends when an outcome lands, never on any publication (review 1 B1). The retried read's own
// start publishes `{ loading: true }` and keeps the previous `error` and `completedAt`, so a rule that
// ended on the first new object would drop the mark for the whole request: the region would show its
// stale error and Retry, and count a failed panel, while the read was still on its way.
//
// Pure: no DOM, no React, no clock. The page holds the map and feeds it every published snapshot.
import type { PanelError, Panels, PanelState } from "./api.ts";
import type { Panel } from "./scheduler.ts";

// The three fields a mark is about: an outcome is a new error, a new completed read, or a source that
// has closed (a network failure publishes `loading: false` and changes neither of the other two).
export type MarkShape = {
  error: PanelError | null;
  completedAt: number | null;
  loading: boolean;
};

// A mark is the whole panel snapshot at the click, so the page can hand it back as it is.
export type SourceMark = PanelState<unknown>;

// True when the source this mark waits for has landed an outcome. `loading: true` is the read
// starting, not an outcome; the mark's own snapshot is not an outcome either (a source that was
// already in flight when the mark was taken ends on its next non-loading publication).
export function retryMarkDone(mark: MarkShape, next: MarkShape): boolean {
  if (mark.error !== next.error) return true;
  if (mark.completedAt !== next.completedAt) return true;
  return !next.loading && next !== mark;
}

// Forget every source that landed an outcome. An unchanged map keeps its identity so a caller can
// hold it in React state without scheduling a render per published snapshot; the marks themselves are
// snapshots, and a source that published nothing keeps the very object it was marked with.
export function dropLanded<M extends MarkShape>(
  marks: ReadonlyMap<Panel, M>, panels: Panels,
): ReadonlyMap<Panel, M> {
  if (marks.size === 0) return marks;
  let next: Map<Panel, M> | null = null;
  for (const [panel, mark] of marks) {
    if (!retryMarkDone(mark, panels[panel])) continue;
    if (next === null) next = new Map(marks);
    next.delete(panel);
  }
  return next ?? marks;
}
