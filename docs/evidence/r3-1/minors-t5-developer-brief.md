# R3.1 Task 5 review-1 minors brief (code-writer)

writable-root: /Users/user/work/worktrees/anjir/r3-1
Rules: docs/process.md §2.6.

Temporary files go under the TMPDIR of your environment.
Operator paths (references, not writable grants):
operator .devrun/r3-1/: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/
operator facts: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/facts/
stored brief: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/briefs/minors-t5.md
For a developer seat these operator paths lie inside writable-root and stay writable by path; operator ownership there is procedural, not a sandbox guarantee.

Work only inside the writable root. Perform no git writes (no commit, no checkout, no stash, no reset). Install nothing. Do not use `npx` or `npm` (they write logs outside the writable root); use `pnpm --dir ui ...` only. Do not read or write the live ledger `~/.anjir`; tests use temporary databases only. Headless commands that could wait for input use `< /dev/null`. Ask nothing; nobody will answer.

## Task

Fix six minor findings of the Task 5 code review, report `docs/reviews/r3-1-t5-review-1.md` (findings m1-m4, m6, m7), as accepted in the 2026-11-05 "Task 5 review 1" row at the end of `docs/decisions.md`. Read the report's finding text for each; the fix is the one that row names:
- m1: `scripts/ui_checks.py` `check_css_urls` reports an unclosed `url(` (count `url\(` case-insensitively and compare with the `CSS_URL_RE` match count). Planted case: built CSS ending in `url(data:image/png;base64,AAAA` with no `)`.
- m2: built CSS with any backslash escape, or with `image-set(` holding a quoted string, is rejected. Planted cases: `u\72l(https://evil.example/x.png)`, `@\69mport "https://e/x.css"`, `image-set("https://evil.example/x.png" 1x)`.
- m3: `check_vite_config` rejects `\balias\b` anywhere in the comment-stripped config and requires `assetsInlineLimit\s*:\s*0\s*[,}\n]`. Planted cases: `resolve: { "alias": { "@": "/src" } }`, shorthand `resolve: { alias }`, `assetsInlineLimit: 0.5 * 8192`.
- m4: `check_static_set` requires each font file to start with the four bytes `wOF2`. Planted cases: a zero-byte face and a face with other bytes.
- m6: `tests/test_ui.py` `TestUiCommittedBuild.test_committed_index_and_references` also collects every `/ui/assets/*.woff2` named by `url(` in the committed CSS and GETs each: assert 200, `content-type` `font/woff2`, body equal to the file, `content-security-policy` equal to `CSP_LITERAL`.
- m7: one test asserts `ui_checks.ASSET_RE.pattern == http.ASSET_RE.pattern` (import both the way `tests/test_ui.py` already imports them).
- m5: no change.

The current committed build must still pass every guard (G `ok`): if a new rule rejects it, stop and report `blocked:` with the guard output; do not loosen the rule silently.

Files you may change: `scripts/ui_checks.py`, `tests/test_ui.py`. Nothing else (no `anjirlib/`, no `ui/`, no static file). Checkpoints to `.devrun/r3-1/progress.md` under "Task 5 minors", ambiguities (or `none`) to `.devrun/r3-1/plan-ambiguities.md` under a "Task 5 minors" heading (append; never rewrite earlier headings), mutation records to `.devrun/r3-1/minors-t5-mutations.md`.

Order: write the planted (failing) tests first and run them red; implement; run the checks. Mutation class (b) (docs/process.md §2.3; the test file spawns subprocesses): for each of m1-m4 and m7 remove the new check by hand, run `-p test_ui.py`, confirm the new test fails, restore from saved bytes (never via git, sha256 identity asserted), record each row. Run a mutation script with `python3 -u`.

## Checks before you stop

Run from the writable root:
- `python3 -m unittest discover -s tests -t tests -p test_ui.py`: green.
- `python3 scripts/ui_checks.py --root .`: `ok`.
- `pnpm --dir ui test`: green (unchanged; you change no TypeScript).
- Do NOT run the full Python suite: the pm runs it outside the sandbox.

Report: files changed, each command's summary line, the mutation table, anything you could not do. Final line: `OK` or `blocked: <reason>`.
