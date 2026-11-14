# ORPHAN-CLOSE PM gate (2026-11-07, session ce83bc8c)

| Item | Record |
| --- | --- |
| Ticket | `3eec96b` `docs/evidence/orphan-close/ticket.md` |
| Developer | dev 1 `r-bf3ebea27ed0` (kenari DeepSeek V4.1 Flash, 10.6 min, `OK`), commit `319199c`; refused launch `r-2ab9bb4046de` (PF P2: basis `first-of-kind` conflicts with `r-24dea7962ab0`). Fix 1 `r-3c9bf13e1c27` (4.4 min, `OK`), commit `f7e9119` |
| Containment by hand (P4 inactive) | dev 1 changed only `CHANGELOG.md`, `anjirlib/cli/main.py`, `anjirlib/core/seat_runs.py`, `docs/process.md`, `docs/reference.md`, new `tests/test_seat_run_close.py` (ticket file list); fix 1 only `anjirlib/core/seat_runs.py`, `docs/reference.md`, `tests/test_seat_run_close.py` |
| Code review 1 | `r-0dc1f411f1f5` Opus, clone `/private/tmp/pm-oc-cr1/clone` at `319199c`, 4.5 min, `blocking` F1 (runner pid judged against `leader_started_at`, so a live runner never refuses; impossible test fixture). Report `f200a29`. Dispositions: F1 fix as proposed; F2 comment; F3, F4 no change (the reason is stored in `verdict_line`, the event keeps the normal shape) |
| Code review 2 | `r-ef0d1baee2e0` Opus, clone `/private/tmp/pm-oc-cr2/clone` at `f7e9119`, 4.8 min, `OK`. F1, F2 closed. F2-new (1 s tolerance untested, near-equivalent mutant): follow-when-used. F3-new (unreachable `except`): no change. Report `11f66da` |
| Mutation | developer, `.devrun/orphan-close/facts/mutations.md`: 15 mutants killed on dev 1; M5, M7 and a runner-vs-leader-start mutant re-run on fix 1 |
| Gate 1 | `gate-11f66da5be2a-1.txt`: containment pass; suite 3 failures in `test_pi_pid_namespace` (socket fixture 106 bytes > 103) under the default fallback TMPDIR `/private/tmp/anjir/73883338/g-orphan-close`. Cause: the test places 63 bytes below TMPDIR, the TMPDIR-GATE budget is 60, and a 12-character slice uses the full 43. Test-infra finding T1, follow-when-used (reopens on the next slice with a 12-character name) |
| Gate 2 | `gate-11f66da5be2a-2.txt`, `TMPDIR=/private/tmp/pm-oc-g1/t` (the gate's documented path for a long slice): containment pass; 1 error `test_snapshot_so.test_b03_restore_writer_deadline` `TimeoutExpired` (3 s) while the host load average was 63-72 (`mediaanalysisd` at 225 % CPU, a macOS process the pm did not touch). The test alone passed 3 of 3 at 2.12-2.16 s. Test-infra finding T2, follow-when-used (timing budget under host load) |
| Gate 3 | `gate-11f66da5be2a-3.txt`, same TMPDIR: containment pass, suite `Ran 2234` `OK`, frozen 15 items byte-identical, `RESULT: pass` |
| Gate 4 (release head) | `gate-e51a65ffde72-1.txt`, `e51a65f`, same TMPDIR: containment pass, suite `Ran 2234` `OK`, frozen pass, `RESULT: pass` |
