# Task 15 mutation dispositions (process §2.3, class (b) rows M25 and M26)

Plan rows quoted verbatim from `docs/plans/2026-10-18-anjir-px8.md:392-393`:

> | M25 / 14,15 | query/containment shell: > cutoff not >=; omit project/slice; wrong exit precedence; legacy
> protected; command failure fails containment; count refusal/PM/foreign; require nonzero seats; omit any stable
> output field/class/escaping/order; unreadable stream fails gate or unreadable ledger passes; shell scan/rewrite
> exit | `U test_containment.py`, `U test_seat_reports.py`; exact selection/exit/text/delegation assertion fails |
>
> | M26 / 15 | gate: accept fifth arg; clone after containment1/2; truncate report; omit SCRATCH check; replace
> valid TMPDIR; git -C nonexistent TMPDIR not ancestor; omit symlink resolution; accept in-tree dir; recompute
> project prefix; fallback wrong mode/path; omit >18 bound; omit TMPDIR from either env-i; run uncommitted suite
> or omit frozen-on-suite-failure/count check | `U test_gate.py`; each input/env/no-clone/committed-suite/
> frozen/count matrix assertion fails |

## Row scope for this task

M25's query-side edits (`> cutoff not >=`, omit project/slice, exit precedence, legacy protection, report
classes, escaping, ordering, ledger/schema errors, CLI parser) target `anjirlib/core/seat_reports.py` and
`anjirlib/cli/main.py`, which Task 15 **does not change**; Task 14 recorded 35/35 killed for them
(`docs/evidence/px8/dev-14-mutation/run-summary-final.txt`). Task 15's own M25 scope is the *shell* half —
"shell scan/rewrite exit" and the delegation interface — plus M26 for `scripts/gate.sh`. Rows accumulate, so
Task 14's M25 evidence stands and is not restated here; this file records the edits that apply to the two
scripts Task 15 rewrote.

## Result

| | value |
| --- | --- |
| independent edits | **23** |
| killed | **23** |
| survivors | **0** |
| restores byte-equal (SHA-256) | 23 / 23 |
| unmutated reruns `OK` | 23 / 23 |
| focused commands | `U test_containment.py`, `U test_gate.py` (180 s alarm each) |
| raw runs | `runs/` (per-edit `.mut.cmd`, `.mut.out`, `.mut.err`, `.rerun.err`), `runs/SUMMARY-manual.jsonl` |
| final summary | `run-summary-final.txt` |
| authoritative run | the whole 23-edit set re-run against the final committed content (`65b1461`) as `.devrun/px8/dev/25-mutation-final2.*`; 23/23 killed, 23/23 `restore_equal=True`, 0 survivors. `run-command-final.txt` and `run-summary-final.txt` are that run. The earlier `.devrun/px8/dev/10-mutation-final.*` set reached the same 23/23 but two of its mutants predated the `ancestor=` diagnostic line, so it was superseded rather than reported. |

Every path in `edits.json` matches `git ls-files` byte-exact (`scripts/containment.sh`, `scripts/gate.sh`); no
case variant is used (macOS is case-insensitive, the VPS is not).

## Two survivors found and fixed in this run

The first complete run left two survivors. Both were genuine test gaps, not equivalents, and each was closed by
strengthening the named test rather than by recording a disposition:

1. **`M26-gate-truncate-report`** (first run `rc=0`): the report assertions only checked the containment
   header line, so saving `head -n 1` of the captured report still passed. Fixed by asserting the whole saved
   body in `test_g1` — the `seats=1 result=pass` header, the `run r-protected-0 kind=seat` line, all four class
   counts and the trailing `refusals`/`pm-sessions`/`warnings` sections. Re-run: **killed**
   (`rc=1/rerun=0/assert=1`).
2. **`M26-gate-omit-symlink-resolution`** (`pwd` instead of `pwd -P`, first run `rc=0`): equivalent *for the
   verdict* on this host, because `git -C` resolves symlinks itself (probe below), but the spec §12 case-3 rule
   names the resolution as the mechanism, and an unresolved `$TMPDIR` is what the rule forbids. Fixed by
   recording the resolved ancestor in the report (`tmpdir: caller <TMPDIR> ancestor=<resolved>`) and asserting
   in the new `3d` subtest that the ancestor is the symlink's **real** target, never the symlink path.
   Re-run: **killed** (`rc=1/rerun=0/assert=1`).

The equivalence probe that motivated the second fix (recorded because it is the reason the property needed an
observable seam rather than a verdict-only assertion):

```text
$ sh "$TMPDIR/equiv-probe.sh" "$TMPDIR/equiv-probe-run"
probe=.../root/.devrun/gs/link-out
  logical=.../root/.devrun/gs/link-out
  physical=.../outside
  git -C <logical>  -> OUTSIDE
  git -C <physical> -> OUTSIDE
  verdict: SAME classification
probe=.../outside/link-in
  logical=.../outside/link-in
  physical=.../root
  git -C <logical>  -> .../root
  git -C <physical> -> .../root
  verdict: SAME classification
```

## Per-edit table

| edit | row | target | property pinned | result |
| --- | --- | --- | --- | --- |
| `M25-containment-accept-four-args` | M25 | `scripts/containment.sh` | exactly three arguments | killed |
| `M25-containment-omit-stamp-arg` | M25 | `scripts/containment.sh` | `--root/--slice/--stamp` delegation | killed |
| `M25-containment-truncate-stdout` | M25 | `scripts/containment.sh` | stdout preserved verbatim | killed |
| `M25-containment-drop-stderr` | M25 | `scripts/containment.sh` | stderr preserved verbatim | killed |
| `M25-containment-flatten-exit` | M25 | `scripts/containment.sh` | exact exit preserved | killed |
| `M25-containment-scan-and-rewrite-exit` | M25 | `scripts/containment.sh` | no shell scan/rewrite | killed |
| `M26-gate-accept-fifth-arg` | M26 | `scripts/gate.sh` | fifth argument refused | killed |
| `M26-gate-clone-after-containment-fail` | M26 | `scripts/gate.sh` | no clone after containment 1 | killed |
| `M26-gate-truncate-report` | M26 | `scripts/gate.sh` | whole report saved | killed |
| `M26-gate-omit-scratch-check` | M26 | `scripts/gate.sh` | SCRATCH required | killed |
| `M26-gate-replace-valid-tmpdir` | M26 | `scripts/gate.sh` | case 1 kept unchanged | killed |
| `M26-gate-probe-nonexistent-tmpdir` | M26 | `scripts/gate.sh` | nearest existing ancestor | killed |
| `M26-gate-omit-symlink-resolution` | M26 | `scripts/gate.sh` | existing part resolved physically | killed |
| `M26-gate-accept-in-tree-tmpdir` | M26 | `scripts/gate.sh` | case 3 rejected | killed |
| `M26-gate-recompute-project-prefix` | M26 | `scripts/gate.sh` | `<p>` from the report | killed |
| `M26-gate-fallback-mode` | M26 | `scripts/gate.sh` | fallback 0700 | killed |
| `M26-gate-fallback-wrong-path` | M26 | `scripts/gate.sh` | fallback path shape | killed |
| `M26-gate-omit-slice-bound` | M26 | `scripts/gate.sh` | len(SLICE) <= 18 | killed |
| `M26-gate-omit-tmpdir-suite-env` | M26 | `scripts/gate.sh` | suite env-i TMPDIR | killed |
| `M26-gate-omit-tmpdir-frozen-env` | M26 | `scripts/gate.sh` | frozen env-i TMPDIR | killed |
| `M26-gate-run-uncommitted-suite` | M26 | `scripts/gate.sh` | suite on the committed clone | killed |
| `M26-gate-omit-count-check` | M26 | `scripts/gate.sh` | exact EXPECTED_TESTS count | killed |
| `M26-gate-omit-frozen-on-suite-failure` | M26 | `scripts/gate.sh` | frozen runs after a suite failure | killed |

## Notes

* No class-(a) module changed, so no mutmut run belongs to this task (`db.py`, `seat_runs.py`, `context.py`,
  `refresh.py` are untouched). The plan's own table lists `scripts/containment.sh, scripts/gate.sh` as class (b).
* No frozen scanner or inventory was edited; `scripts/verify_frozen_items.py` reports `OK: 15 frozen items
  byte-identical to e0129c1`.
* The driver restores the original bytes in a `finally` block, so an interrupted run leaves no mutant. After
  every run the driver recomputed SHA-256 and recorded `restore_equal=True`; the post-run tree check also
  matched the pre-run hashes.
