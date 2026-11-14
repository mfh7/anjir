# SO2a QA round 1: pm answers (2026-10-18, written 15:50 WIB)

Reviewer: Kimi K3 (`kenari/kimi-k3` via Pi), seat `luna-maya`, run `r-cb0f8772ec39`, log `.devrun/so2/qa-1.md`, 53.8 min; transcript model checked: 352 assistant records, all `kimi-k3`. Verdict `OK`, 2 minor. Report: `qa-1-kimi.md`. Raw QA outputs: `.devrun/so2/facts/qa-1/` (suite runs, q-tests, hands-on homes H1-H10). Containment check after the run (`.devrun/so2/facts/qa-1/containment-after-qa1.txt`, stamp `run-start-cr10`, covers code review round 10 and QA round 1): exit 1 lists only path tokens of stored briefs and the pm's own writes on `px8`; no file written by either seat outside its copy.

1. **Minor, accepted; cause is the pm brief, no product change.** The QA brief told the seat to run the suite with `TMPDIR` under `devrun-review/` inside its git clone, against §2.22 rule 52; the 4 failures + 7 errors are the known fixture effect of an in-tree TMPDIR (`tests/support.py:240-252`). The seat's second run with no TMPDIR override (macOS default outside every git tree) is `Ran 836 tests` `OK`, matching the pm gates. Process fix: §2.22 rule 53 on `px8` (brief prose checked for in-tree TMPDIR, not only the launcher).
2. **Minor, no action.** 836 vs the plan's 835 is the recorded Task 10 t31 amendment (+1, decision row 2026-10-17 "SO2a Task 10 scope"); Task 12's final gate uses 836.

Open for Task 12, as the report lists: AC31, AC32, AC33 doc parts (`README.md:175`, `docs/reference.md:22`), AC34, AC36. Next: Task 12 after PX8 containment ships (SO2a final gate waits for PX8).
