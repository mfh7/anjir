# R3.1 Task 6 fix 2 continuation (code-writer)

writable-root: /Users/user/work/worktrees/anjir/r3-1
Rules: docs/process.md §2.6.
stored brief: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/briefs/t6-fix-2c.md

Temporary files go under the TMPDIR of your environment.

Your previous turn ended on a provider error (`400 upstream_rejected`) while you were editing your mutation driver. The brief `.devrun/r3-1/briefs/t6-fix-2.md` and all its rules still bind; read it again. Your edits so far are in the tree (`ui/test/api-harness.ts`, `ui/test/filters.test.ts`, `ui/test/live.test.ts`); your driver was in the temporary directory of the previous run, which may be gone: write a new one in this run's temporary directory if needed.

Continue from where you stopped: finish the tests, run every mutation (O2, O4, O7, O8 and each wiring-table row) with the per-row `subprocess.run(..., timeout=600)` and `node --test --test-timeout=120000`, write `.devrun/r3-1/t6-wiring-table.md`, append the "Fix 2" mutation records and the progress and ambiguity entries, then run the checks the brief lists. Keep each tool call's input small (one file edit per call). Report as the brief says; final line `OK` or `blocked: <reason>`.
