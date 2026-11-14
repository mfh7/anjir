# Task 14b completion report

## Commit

```
d9ecdf487036952e993f9ec840abd496e28a5797 test(px8): pin the containment platform seam in host-dependent subtests
```

(The SHA and subject above are copied from `git log -1` after the final amend.) No product code changed.

## Defect, reproduction, and explanation

The first recorded shell command created `.devrun/px8/dev/private-tmp-snapshot.txt` with `ls -1A` output for `/private/tmp`, `/private/tmp/anjir`, `/private/tmp/anjir-ctl`, and `/private/tmp/anjir-runner-501`; its pipe-to-`grep -q .` check established that it was non-empty.

Before the fix, I wrote `$TMPDIR/force-linux/sitecustomize.py`, which sets `sys.platform = 'linux'`, and ran both focused files with that directory first on `PYTHONPATH`. This reaches the real product seam because `_containment_platform()` is `"darwin" if sys.platform == "darwin" else "linux"`; it also reaches every CLI subprocess because Python imports `sitecustomize` in that fresh interpreter. The result reproduced the VPS signature exactly:

* `test_containment.py`: `Ran 18`, six failures: `cli-parser`, plus `ended-protected`, `legacy-protected`, `command-nonzero`, `marker-missing`, and `high-rate`.
* `test_seat_reports.py`: `Ran 12`, one failure: `MacTest.test_late_reports`.

The relevant specification text is `docs/specs/2026-10-17-anjir-px8-design.md` §12:

> “Exit precedence: 2 for bad/unreadable input or any selected active row; otherwise 1 for a selected row missing a correct host backend or self-test pass …; otherwise 0.”
>
> “A command's nonzero exit/verdict is not a containment failure if enforcement passed and completion is established …”
>
> “Refusal rows never set this exit. PM rows … appear separately; PM reports cannot fail a slice.”

`seat_reports._seat_result` implements this by comparing `BACKEND_PLATFORM[row["sandbox_backend"]]`, the recorded `host_platform`, and `_containment_platform()`. Therefore a `mac-seatbelt` / `darwin` fixture is intentionally a wrong-host failure when judged by the Linux seam. The direct `query_verdict_matrix` rows and `MacTest._containment_exit_ignores_report_conditions` were host-dependent because they seeded a Mac row without pinning the seam. `query_error_matrix` also invokes the real CLI: an in-process patch does not propagate to its `sys.executable anjir.py containment` child, so that child judged its Mac row against the child host.

## Change summary

* `tests/test_containment.py`
  * The ledger row helper now derives default backend/host values from `seat_reports._containment_platform()` and the product-owned `seat_reports.BACKEND_PLATFORM` mapping, rather than from copied platform logic.
  * The error carrier pins the direct query as Mac before seeding its protected row.
  * Its CLI carrier launches a short child probe that imports `seat_reports` and calls the same `_containment_platform()` seam the actual CLI uses. It seeds the CLI row with that child platform's matching backend, then restores the direct-call Mac fixture. Thus the subprocess path is host-independent without pretending an in-process patch crosses `exec`.
  * Fixture-ledger construction temporarily removes an inherited `ANJIR_DB`, so the required inherited-environment run cannot collapse independent fixture ledgers into one database.
* `tests/test_seat_reports.py`
  * The Mac-recorder report-condition carrier patches `reports._containment_platform` to `darwin` around the direct containment query. Its existing assertion still means that marker/rate/late reports do not alter a protected Mac row's exit.

## Verification

All commands used `perl -e 'alarm shift; exec @ARGV'` (180 seconds for focused files; 900 for suite; 3600 for mutation/loops), with `/dev/null` stdin where appropriate.

* Normal focused run: `test_containment.py` — `Ran 18`, `OK`; `test_seat_reports.py` — `Ran 12`, `OK`.
* Forced-Linux run using the `sitecustomize` seam injection above, including CLI children: `Ran 18`, `OK`; `Ran 12`, `OK`.
* With `ANJIR_CLAUDE_COMMAND=/nonexistent/claude`, `ANJIR_DB=$TMPDIR/fake-inherited.db`, and `ANJIR_SEAT_RUN=1`: both focused files passed (`18` and `12` tests respectively).
* Mutation driver:
  `docs/evidence/px8/dev-14-mutation/mutate.py docs/evidence/px8/dev-14-mutation/edits.json $TMPDIR/mutation-runs`
  completed with all **35/35 killed** and every `restore_equal=True`. Its raw summary is byte-equal to the already committed `docs/evidence/px8/dev-14-mutation/run-summary-final.txt`, so no separate docs evidence commit was needed.
* Foreground full suite: `Ran 858 tests in 371.657s`, `OK`.
* Background full suite used the required `sh -c '... > "$TMPDIR/full-suite-background.txt" 2>&1 < /dev/null & pid=$!; wait "$pid"'` form under a 900-second alarm; it exited 0. Its captured output is `$TMPDIR/full-suite-background.txt`.
* Loops, each invocation separately alarmed at 180 seconds and each loop launched as its own command: `test_containment.py` **30/30 OK** (`Ran 18` each); `test_seat_reports.py` **30/30 OK** (`Ran 12` each).

## Process and filesystem checks

`pgrep -fl px8-d14b` returned no processes after the suite and loops.

The final `/private/tmp` comparison was made with the same four `ls -1A` listings as the initial snapshot. It did **not** match. Observed changes were:

* added `/private/tmp/homebrew-sandbox20261021-52495-9hgq0v`;
* added `/private/tmp/anjir/s24` and `/private/tmp/anjir/s29`;
* `/private/tmp/anjir-ctl` and `/private/tmp/anjir-runner-501`, which existed during the initial snapshot, were absent at the final check (the final `ls` reported ENOENT).

I did not create, remove, move, chmod, or otherwise repair any of those names manually. The full suite necessarily starts fixture processes and is the only operation in this run that could plausibly have caused the `s24`/`s29` names, but this final check alone cannot establish ownership; the Homebrew sandbox name may be an unrelated host process. They are recorded rather than altered, as required.

## Writes outside the copy/TMPDIR

No direct shell/editor write was issued outside the writable copy or `$TMPDIR=/private/tmp/px8-d14b`. The initial/final comparison above nevertheless observed the four external filesystem changes listed in the preceding section, with ownership not established. `BRIEF.md` is pre-existing/untracked in the writable copy; `DONE-14b.md` is intentionally uncommitted.

## Mistakes

1. The first inherited-environment focused run exposed that `px8_ledger` honored inherited `ANJIR_DB`, making all matrices share one fake ledger. I fixed the fixture helper to suppress that inherited value while constructing its explicitly named fixture database, amended the task commit, and reran the inherited-environment proof.
2. I cannot establish ownership of the post-suite `/private/tmp` changes from the permitted final comparison, so I have not claimed a clean external-write check.

blocking: final `/private/tmp` snapshot differs and the ownership of the observed external changes cannot be established without further probes; no external path was modified to conceal or repair it.
