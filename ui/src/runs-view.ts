// Recent seat runs, derived from one runs answer (spec R10, R12, R13, R15; AC11, AC13, RF5).
// Pure: no DOM, no React, no network and no clock of its own, so every browser-checkable rule the
// plan's Task 10 row names is pinned by a node test (plan finding 6). Spec m10 puts the derivation —
// actor identity, result/refusal precedence, reason source, timing and the shared project label — in a
// `.ts` file for exactly that reason, and `components/runs.tsx` only renders what this module returns.
//
// The rules it settles:
//  - a run keeps its real id even when it was refused, and every other field the ledger returned
//    (phase, seat, model, actor, project, result, timing, stack, tier, containment); the page adds no
//    fixture row and drops no field (R10, R13);
//  - the actor is the configured name with its id from `competence.actors`; an unconfigured actor or a
//    failed competence read shows the id alone, and a null actor says "no actor recorded" in words,
//    never a dash and never a name inferred from the seat (R13, DESIGN.md Names);
//  - a refusal comes first (it keeps its id and is why the run never started), then an unfinished row
//    ("running"), then the ledger's existing verdict, then the exit code; a refusal's reason comes only
//    from `verdict_line` or `override_reason`, never from the seat, the model or the exit code (R13);
//  - the ledger's `none` verdict is no verdict (`resultTone` already reads it that way), so the chip shows
//    the exit code; when a real verdict fills the chip the exit code stays on the page as its small line
//    under it (`exit 3`), and an executed row's own `verdict_line` stays reachable through the same shared
//    disclosure a refusal's reason uses (review 1 m2, m3);
//  - the project is the one shared label rule (`projectLabel`), and a row shows its own slice, so the
//    panel never rewrites the server's exact-slice answer into the filter it happens to hold (R10, R15).
import type { RunsOutput } from "./api-types.ts";
import type { ActorLike, StatusData } from "./readability.ts";
import type { RegionKind } from "./region-state.ts";
import { projectLabel } from "./readability.ts";
// Review 1 finding 2: the result rule lives in its own module so the Projects strip's latest-run line
// reads the same answer as this panel. It is re-exported here, where its consumers already import it.
import { runResult, type RunResult } from "./run-result.ts";

export { resultTone, runResult, type ResultRow, type RunResult, type Tone } from "./run-result.ts";

type RunRow = RunsOutput["runs"][number];

// The actor line of a run (R13): the configured name with its id, the bare id when the configuration
// does not hold it (or the competence read failed), and "no actor recorded" for a null actor. There is
// no fourth state: a run always draws the line.
export type RunsActor =
  | { kind: "named"; id: string; name: string }
  | { kind: "id"; id: string }
  | { kind: "none-recorded" };

export function runsActor(actor: string | null | undefined, actors: ActorLike[] | null): RunsActor {
  if (actor === null || actor === undefined || actor === "") return { kind: "none-recorded" };
  const configured = actors === null ? undefined : actors.find((a) => a.id === actor);
  return configured === undefined
    ? { kind: "id", id: actor }
    : { kind: "named", id: actor, name: configured.name };
}

// DESIGN.md Layout: only a unit stays together, so the number and its unit are joined by a no-break
// space and never split across a line. Only a *running* row has no elapsed time yet: a refusal is
// "not run" (it never started) and an unfinished row is "not ended" (DESIGN.md Types of value).
// One decimal for minutes and hours, because a run is measured, not rounded to a fake whole number.
export function durationText(seconds: number): string {
  const s = Math.max(0, Math.round(seconds));
  if (s < 60) return `${s}\u00a0s`;
  if (s < 3600) return `${(s / 60).toFixed(1)}\u00a0m`;
  if (s < 86400) return `${(s / 3600).toFixed(1)}\u00a0h`;
  return `${(s / 86400).toFixed(1)}\u00a0d`;
}

export function runTime(row: RunRow): string {
  if (row.kind === "refusal") return "not run";
  if (row.ended_at === null) return "not ended";
  return durationText(row.ended_at - row.started_at);
}

// One run, as the panel draws it. Every allow-listed field the ledger returned is carried through:
// the panel renders them as labelled two-column records below its own 40rem container, so a narrow
// panel hides nothing (R12).
export type RunRecord = {
  id: string;
  slice: string;
  phase: string;
  seat: string;
  model: string;
  project: string;
  actor: RunsActor;
  result: RunResult;
  time: string;
  startedAt: number;
  endedAt: number | null;
  stack: string | null;
  tier: string | null;
  containment: string | null;
};

// R3.1 Task 12 fix 3 (D4): the runs read asks for the newest 50 rows (`api.ts` sends `limit: 50`), so the
// head's real summary is "N of the 50 latest". The constant is pinned against `api.ts` by a test, so the
// copy and the request cannot drift.
export const RUNS_LIMIT = 50;

export function runsMeta(kind: RegionKind, data: RunsOutput | null): string {
  if (data === null || (kind !== "full" && kind !== "empty" && kind !== "cached")) {
    return `… of the ${RUNS_LIMIT} latest`;
  }
  return `${data.runs.length} of the ${RUNS_LIMIT} latest`;
}

// R3.1 Task 12 fix 4 (D7): the Run cell's own value. A run the ledger returned without an id says so in
// words, muted, rather than printing an empty cell; a real id keeps its mono look and its no-wrap rule.
export function runIdText(id: string | null | undefined): { text: string; muted: boolean } {
  if (id === null || id === undefined || id === "") return { text: "no run id", muted: true };
  return { text: id, muted: false };
}

// R3.1 Task 12 fix 4 (D7): the muted stack/tier line under the time. Containment is printed only when the
// ledger recorded one, so the line never reads `containment -` for a run that never had a sandbox.
export function stackLine(stack: string | null | undefined): string {
  return `stack ${stack === null || stack === undefined || stack === "" ? "-" : stack}`;
}

export function tierLine(tier: string | null | undefined): string {
  return `tier ${tier === null || tier === undefined || tier === "" ? "-" : tier}`;
}

export function containmentLine(containment: string | null | undefined): string | null {
  return containment === null || containment === undefined || containment === "" ? null : `containment ${containment}`;
}

// R10/R13: the rows in the ledger's own order (the read answers newest first), each with the one shared
// project label and the shared escaped body for its reason. A null answer has no rows; the Region
// wrapper already says what belongs there (R9).
export function runRecords(
  data: RunsOutput | null, status: StatusData | null, actors: ActorLike[] | null,
): RunRecord[] {
  if (data === null) return [];
  return data.runs.map((row) => ({
    id: row.id,
    slice: row.slice,
    phase: row.phase,
    seat: row.seat,
    model: row.model,
    project: projectLabel(row.project_id, status),
    actor: runsActor(row.actor, actors),
    result: runResult(row),
    time: runTime(row),
    startedAt: row.started_at,
    endedAt: row.ended_at,
    stack: row.stack,
    tier: row.tier,
    containment: row.containment,
  }));
}
