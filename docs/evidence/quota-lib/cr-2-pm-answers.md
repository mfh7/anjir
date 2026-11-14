# quota-lib code review round 2 — pm answers and design review (2026-10-19 12:45 WIB)

Review: Sol (`openai/gpt-6.1-sol` via Pi), seat `code-review`, run `r-ffd7c7f75602`, report `cr-2-sol.md`, verdict `blocking`, majors 9-10, minor 11. Reviewed head `f780a16`. Round-1 dispositions in the report are accepted as measured (1, 3, 6 fixed; 2, 5 fixed for the reported cases; 4 not fully fixed, carried by 10; 7 carried by 11; 8 no change). All three new findings are accepted.

## Design review (process §2.2)

**Component.** Machine-mode parse and state of `scripts/quota_lib.py` (provider payload -> row values; row -> `state` and exit). Second blocking round on this component: round 1 findings 2 and 4 (report `cr-1-sol.md`, diff `3473f28..2063d98`), round 2 findings 9 and 10 (report `cr-2-sol.md`, head `f780a16`). Finding 9 repeats the class of 2; finding 10 repeats the class of 4. Both round-1 fixes patched the reported cases one site at a time; the same class survived at the next site.

**Shared invariants.**

- **I1, measured-or-unknown.** Every value printed on an `ok`/`expired`/`stale` row comes from a present, finite provider number (legitimate `0` included). A missing, `null`, boolean, non-numeric or non-finite required measurement is a parse failure of that lane (or that Claude account): one `unknown` row, values `-`, `reason=parse`, exit 3. Nothing is coerced to `0` (`w.get(...) or 0` and `get(..., 0)` are banned on the machine path). A window the provider does not report at all (Claude/ChatGPT window key absent) stays omitted, as today; a window object that is present but lacks its measurements is a failure, not an omission.
- **I2, one judging clock.** `read_at` is each source's own acquisition time (per lane; per Claude account; rollout mtime for ChatGPT rollout), unchanged. `state` is judged for every row against one clock value `judged_at`, read once after the last selected lane has been fetched and before any row is rendered. No row is judged against its own `read_at` or against another lane's intermediate clock.

**Alternatives.**

- A. Patch the two reported sites (Kenari `or 0`; pass the lane clock instead of `account_read_at` as Claude `now`). Rejected: round 1 did exactly this and the class moved. A2 leaves the cross-lane variant open (Claude A resets while Kenari or Z.ai is still being fetched; the Claude row was already rendered against an earlier clock).
- B. Per-lane re-read of the clock at render time. Rejected: rows of earlier lanes are still judged before later fetches finish; output is consumed only after the last line.
- C. **Selected.** One shared required-measurement helper used by every machine row builder (Kenari and Z.ai; `_zai_int` becomes that helper or its caller), and a two-phase `machine_lines`: phase 1 fetches every selected lane inside its existing failure boundary and records `read_at`; phase 2 reads `judged_at = clock()` once and renders every row with `now=judged_at`. A fixed `now` argument keeps its meaning (both clocks equal `now`).

**Reason.** C removes both classes structurally: there is one place a measurement becomes a number and one place a state is judged, so a new provider or account cannot reintroduce either defect without bypassing a named helper that the tests pin.

**Required change.**

1. Kenari machine path: `used_rp` and `remaining_rp` are both required per window through the shared helper; empty window object, either one missing, `null`, boolean or non-finite -> lane `unknown`, `reason=parse`, exit 3. `used_rp=0, remaining_rp=N` stays a valid `0.0`%; `used_rp=0, remaining_rp=0` is a parse failure (no denominator), not `0.0`%. Human mode keeps the specified failure behavior (heading only for Kenari, exit 0).
2. `machine_lines` becomes two-phase per I2 for all four lanes; per-account and per-lane failure containment and per-source `read_at` are unchanged.
3. Tests, through `default_fetchers()` and the real `sh scripts/capacity.sh --machine` wrapper where the finding used it: Kenari `{"week":{}}`, each measurement missing alone, `null`, `true`, `"x"`, `NaN`, and the `0/0` case; Claude B fetch crosses A's reset (A `expired`, A `read_at` = A completion time, exit 3); cross-lane case: a later lane's fetch crosses an earlier lane's reset (earlier row `expired`); a test that fails if any row is judged against its own `read_at`.
4. Finding 11: give mutants `checked_epoch` `_5` and `_7` a boundary-specific disposition (survive only at the year-10000 local/UTC boundary, e.g. `Pacific/Kiritimati` epoch `253402300799`) or a killing test, and correct the arithmetic to 21 surviving new/changed dispositions plus one suspicious manual kill in `mutation/REPORT.md` and `fix-1-deepseek.md`.

**Verifier and mutation evidence.** mutmut re-run on `scripts/quota_lib.py` with the six quota test files after the fix; every surviving mutant in the shared helper and in the phase-2 judging code gets a killing test or an individual disposition. Required manual mutants (each must be killed): (M3) helper returns `0` for `None`; (M4) phase 2 judges with each row's `read_at`; (M5) phase 2 reads the clock before the last lane's fetch. Whole-suite gate in a fresh clone (Mac) and VPS, as round 1. Code review round 3: Sol, same reviewer, on the fix delta plus this design review.

## Routing

Decision 2026-09-30 "Code-review fix routing": one DeepSeek fix round on this component has ended blocking again, so this fix goes to Terra (`gpt-5.6-terra` via Codex), not DeepSeek. kenari is also down since ~12:35 (`500`, quota API timeout 12:40). Capacity is checked before the run.
