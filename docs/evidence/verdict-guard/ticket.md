# VERDICT-GUARD ticket (short ticket path, `docs/process.md` §2.23)

User decision 2026-11-06 (AskUserQuestion, R3.1 Task 9 review 2 refused): "Perbaiki produk dulu": the verdict comes
from the first line of the report file, and the Claude review guards count per task, not per slice.

## Why (plain words)

`anjir seat-run` records a review's verdict by scanning the reviewer's final chat text. Our review briefs put the
verdict on the first line of the report file instead, so three R3.1 Opus reviews were recorded `none`
(`r-a7228ddc969b` T7 review 2 was `blocking`, `r-8894ece9b0e4` T8 review 1 was `blocking`, `r-7e8a4a6734cc` T8
review 2 was `OK`). The guards `claude-after-ok` and `claude-two-blocks` read that wrong history and refused T9
review 2. Even with correct verdicts the guards count over the whole slice, so a task's first review is refused
because an earlier task ended `OK` or had two blocks; `docs/process.md` §2.2 counts blocks per component.

## Replay on the recorded runs (slice r3-1, phase code-review, seat code-reviewer, Claude models)

True verdicts from each report's first line: T6 r2 blocking, T6 r3 blocking, T7 r1 blocking, T7 r2 blocking,
T8 r1 blocking, T8 r2 OK, T9 r1 blocking (T6 r1 ran on a model that is not Claude).

| Guard | Refuses | Of those the process requires |
|---|---|---|
| per slice (today), true verdicts | 5: T7 r1, T7 r2, T8 r1, T8 r2 (`claude-two-blocks`), T9 r1 (`claude-after-ok`) | 0 (§2.2 needs a design review only after two blocks on the same component) |
| per task (this ticket), true verdicts | 0; a third Claude round on T6 or T7 would be refused | the T7 third round: yes (T7 had its design review after round 2) |

Limit: the per-task count sees only Claude rounds; rounds on other models stay counted by the pm's rounds ledger
(`docs/process.md` rule 97).

## Contracts

C1. `anjir seat-run --task ID`: optional, at most once (a repeat or an empty value is a recorded refusal, the same
way `--brief` is), `ID` matches `[A-Za-z0-9._-]{1,64}`. Stored in a new nullable column `seat_runs.task`, added by
the existing additive migration path (an old ledger gains the column; no row is rewritten).

C2. `guard_rules`: when the new run names a task, the Claude history for `claude-after-ok` and `claude-two-blocks`
is only the rows with the same project, slice, phase, canonical seat and the same `task`. A row with no task is
not in a tasked run's history. A run without `--task` keeps today's behaviour exactly (all rows of the slice,
tasked or not). `model-separation`, `no-first-pass`, `no-project` and the `senior-advisor` exemption are unchanged.
The refusal message names the task when one is given.

C3. Report verdict for runs that are not Pi JSON: `--result-root ROOT --result-file RELPATH` is accepted without
`--pi-json`, with the same containment and freshness rules the Pi path uses (snapshot before the child starts; the
file must be new or changed and inside the root). When the pair is supplied, the file is the only verdict
evidence: the verdict is `parse_verdict` of the first nonempty line of the fresh file; the final chat text is not
read. A missing, stale, uncontained file, or a first line with no verdict, records `none` with one diagnostic line
on stderr. A nonzero exit still records `error`. Without the pair, today's whole-log scan is unchanged.

C4. The Pi JSON path (`--pi-json`, with or without a result-file pair) is unchanged.

C5. Docs: `docs/reference.md` seat-run synopsis and flags; `docs/process.md` §2.17 (the `claude-after-ok` /
`claude-two-blocks` sentence) and §2.18 (the recorder refusal list) say the count is per task when `--task` is given
and that a review brief names the report as the result file. `CHANGELOG.md` entry under Unreleased.

## Tests to pass

- Guard: the replay above as a fixture (eight tasked rows) gives zero refusals; a third Claude round on T7 is
  refused `claude-two-blocks` naming the task; a run on T9 after T8's `OK` is allowed; an untasked run over the same
  rows gives today's refusals; untasked legacy rows are not counted for a tasked run.
- CLI: `--task` repeated, empty, or with a bad character is refused before any child starts; the value is stored.
- Migration: a ledger without `seat_runs.task` gains it; existing rows read `NULL`.
- Report verdict (non-Pi): fresh file first line `OK` gives `ok`; `blocking: x` gives `blocking`; final text `OK` with
  file `blocking: x` gives `blocking`; missing, unchanged (stale) or outside-root file gives `none` plus diagnostic;
  nonzero exit gives `error`; no pair keeps the whole-log result.
- Pi JSON tests unchanged and green.
- Full Python suite green (pm, fresh clone); mutation pass on `guard_rules` and the new verdict function (pm).

Release: minor (new flag), through the release tool (§2.10).
