# R3.1 Task 5 finish brief (code-writer)

writable-root: /Users/user/work/worktrees/anjir/r3-1
Rules: docs/process.md §2.6.

Temporary files go under the TMPDIR of your environment.
Operator paths (references, not writable grants):
operator .devrun/r3-1/: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/
stored brief: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/briefs/t5-finish.md
original Task 5 brief: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/briefs/t5.md

Work only inside the writable root. Perform no git writes (no commit, no checkout, no stash, no reset). Install nothing: never run `pnpm add`, `pnpm install`, `pnpm update`, `npm`, `npx` or `pnpm dlx`. Do not read or write the live ledger `~/.anjir`; tests use temporary databases only. Headless commands that could wait for input use `< /dev/null`. Ask nothing; nobody will answer.

## Situation

An earlier developer run of Task 5 (`r-982e596517c0`) wrote the implementation into this tree and was killed by a host crash while it ran its M5 mutation script. Its temporary area (the mutation script, saved bytes and mutation log) is gone. The pm checked the tree after the crash: `python3 -m unittest discover -s tests -t tests -p test_ui.py` gives `Ran 90 tests … OK`, `python3 scripts/ui_checks.py --root .` exits 0, the CSP literal and the guard lines are intact, and no mutation from the lost script is left in `anjirlib/api/http.py` or `scripts/ui_checks.py`. No report, no `.devrun/r3-1/t5-mutations.md` and no "Task 5" entries in `.devrun/r3-1/progress.md` or `.devrun/r3-1/plan-ambiguities.md` exist yet.

## Task

Finish Task 5 exactly as the original brief `.devrun/r3-1/briefs/t5.md` says; every rule, binding disposition, file list and check in it applies unchanged. Read it first, then the uncommitted diff (`git diff` and the untracked files under `anjirlib/ui/static/assets/` and `ui/src/fonts.css`) to learn what is already done. Do not redo finished work; review it against the brief and fix only what is wrong or missing.

Remaining, at least:
1. Check the implementation against every requirement and disposition in the original brief and the plan's Task 5 section; fix gaps. Record any you find and fix.
2. Run M5-serve and M5-build by hand as the original brief says (class (b), apply, run, confirm failure, restore from saved bytes, never via git; `python3 -u`). Before starting, save byte copies of every file you will mutate, and after the last row confirm each restored file is byte-identical to its saved copy. Write the full table to `.devrun/r3-1/t5-mutations.md`.
3. All checks of the original brief: `-p test_ui.py`, T, B, G, B a second time with identical file set and hashed names (both listings in `.devrun/r3-1/t5-mutations.md`), `python3 scripts/ui_types.py` twice.
4. Checkpoints to `.devrun/r3-1/progress.md` under "Task 5", ambiguities (or `none`) under "Task 5" in `.devrun/r3-1/plan-ambiguities.md` (append; never rewrite earlier headings).

Report: files changed by Task 5 overall, each command's summary line, the M5-serve and M5-build tables, the static file listing, anything you could not do. Final line: `OK` or `blocked: <reason>`.
