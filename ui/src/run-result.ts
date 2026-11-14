// The ledger's result rule, in one place (spec R10, R13; AC11, AC13; review 1 finding 2).
//
// Two page parts print the same finished run's result: the Runs panel's Result chip (`runs-view.ts`
// `runRecords`) and the Projects strip's "Last run" line (`readability.ts` `latestRun`). Both import the
// one function here, so the two can never disagree about the same ledger row — the strip used to print
// the ledger's own `none` word where the panel showed the exit code.
//
// Pure: no DOM, no React, no network and no clock. `ResultRow` is the structural subset the rule reads,
// so the Runs panel's generated row type and the strip's smaller row type both satisfy it without either
// module depending on the other.
//
// The rules:
//  - a refusal comes first (it keeps its id and is why the run never started), then an unfinished row
//    ("running"), then the ledger's existing verdict, then the exit code;
//  - the ledger's `none` verdict is its "no verdict" word (`seat_runs._VERDICTS`), not a result to print:
//    the chip shows the exit code instead;
//  - green and red are for results only (`DESIGN.md` Colour use); a row the page cannot classify is ink;
//  - a reason comes from `verdict_line` or `override_reason` alone, never from the seat, the model or the
//    exit code.

export type Tone = "ok" | "bad" | "plain";

const FAILED_VERDICTS = new Set(["blocking", "blocked", "error", "failed", "refused"]);

// The fields the result rule reads. A caller's row may carry more; this is all the rule may look at.
export type ResultRow = {
  kind: string | null;
  ended_at: number | null;
  exit_code: number | null;
  verdict: string | null;
  verdict_line: string | null;
  override_reason: string | null;
};

// R13/DESIGN.md: a pass is green (a `ok` verdict, or exit 0 when the ledger recorded no verdict), a
// failure is red (a blocking/blocked/error verdict, a nonzero exit, any refusal), and a row with no
// result yet is plain ink. The verdict decides before the exit code, because `seat_runs.log_verdict`
// records both and the verdict is the sentence the run itself gave.
export function resultTone(row: ResultRow): Tone {
  if (row.kind === "refusal") return "bad";
  if (row.ended_at === null) return "plain";
  const verdict = row.verdict;
  if (verdict === "ok") return "ok";
  if (verdict !== null && FAILED_VERDICTS.has(verdict)) return "bad";
  if (row.exit_code !== null) return row.exit_code === 0 ? "ok" : "bad";
  return "plain";
}

export type RunResult = {
  kind: "refused" | "running" | "result";
  text: string;
  tone: Tone;
  // Review 1 m2: the exit code the chip's verdict word would otherwise hide, as its own small line under
  // the chip (`exit 3`), and null when the chip already is the exit code, the run never ran, or the
  // ledger recorded no exit at all. Both values the ledger holds stay on the page.
  exit: string | null;
  // R13: a reason, from `verdict_line` or `override_reason` only, and null when the ledger recorded
  // neither, so the page prints no sentence it was not given. A refusal's reason is the same field, and an
  // executed row's is its own `verdict_line` (review 1 m3): the Task 7 body printed that line for every
  // run, and R13 limits where a reason comes from, not whether a run may show it.
  reason: string | null;
};

function text(value: string | null | undefined): string | null {
  return value === null || value === undefined || value === "" ? null : value;
}

// The ledger's `none` verdict is its "no verdict" word (`seat_runs._VERDICTS`), not a result to print:
// `resultTone` already reads it as absent, so the chip reads the exit code beside it (review 1 m2).
function verdictText(value: string | null | undefined): string | null {
  const verdict = text(value);
  return verdict === "none" ? null : verdict;
}

// R13: refused takes precedence over everything else (a refusal row is why the run never ran), an
// unfinished row reads "running" whatever a stale column holds, and a finished row reads its existing
// verdict, else its exit code, else says that no result was recorded.
export function runResult(row: ResultRow): RunResult {
  if (row.kind === "refusal") {
    return {
      kind: "refused",
      text: "refused",
      tone: "bad",
      exit: null,
      reason: text(row.verdict_line) ?? text(row.override_reason),
    };
  }
  if (row.ended_at === null) {
    return { kind: "running", text: "running", tone: "plain", exit: null, reason: null };
  }
  const verdict = verdictText(row.verdict);
  const reason = text(row.verdict_line);
  const exit = row.exit_code === null ? null : `exit ${row.exit_code}`;
  if (verdict !== null) {
    // The chip is the verdict word, so the exit code it would otherwise hide sits under it.
    return { kind: "result", text: verdict, tone: resultTone(row), exit, reason };
  }
  if (row.exit_code !== null) {
    return { kind: "result", text: `exit ${row.exit_code}`, tone: resultTone(row), exit: null, reason };
  }
  return { kind: "result", text: "no result recorded", tone: "plain", exit: null, reason };
}
