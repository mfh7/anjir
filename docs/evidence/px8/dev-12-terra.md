# Task 12 — development completion report

Plan: `docs/plans/2026-10-18-anjir-px8.md` revision 5, Task 12 (lines 199–209); spec R2, R3, R14 / AC11. This report completes the earlier developer run at `f983574`; it does not begin Task 13.

## Commits

| sha | subject | status |
| --- | --- | --- |
| `f490f95` | `feat(px8): launch and refresh sandboxed PM harnesses` | earlier run's Task-12 implementation and tests |
| `c6b29af` | `docs(px8): Task 12 mutation evidence and survivor dispositions` | earlier run's committed evidence |
| `1188828` | `docs(px8): drop a superseded evidence helper` | earlier evidence cleanup |
| `f983574` | `docs(px8): keep only the final mutation pass raw summary` | incoming HEAD / final evidence cleanup |
| *(this commit)* | `docs(px8): Task 12 development report` | this completion report |

No product or test change was necessary in this run: the actual `f983574` fixture already redirects the PM-launcher call in `tests/test_seat_runner.py:test_runner_reuse` to its explicit `$TMPDIR` endpoint before it invokes the real `ensure_runner`. Therefore the report commit is documentation only.

## Plan steps and earlier-run evidence

1. **Four red methods and extended reuse carrier — done as written.** `tests/test_pm_launcher.py` contains `test_pm_exec`, `test_pm_registration`, `test_pm_policy`, and `test_pm_refresh`; `test_runner_reuse` carries the bootstrap/reuse assertions. The committed mutation method table is `docs/evidence/px8/dev-12-mutation/methods.txt`.
2. **Launcher, registration/recovery, daemon/protocol/CLI wiring — done as written.** `f490f95` adds `anjirlib/core/pm_launcher.py` and changes the planned runner, sandbox, and CLI files. Its tests cover runner-before-sandbox, direct `execvpe`, no PM descriptors, kernel peer identity, PM row values (`log=''`, basename command), recovery/closure/ingestion ordering, and `pm-launch` CLI parsing.
3. **Focused U checks, mutation evidence and frozen check — done as written.** The prior command log and `docs/evidence/px8/dev-12-mutation/` retain the manual driver, JSON edits, saved original bytes, raw failing/passing runs and dispositions. The mutation table below summarizes the decisive record.
4. **Final suites — done as written by the earlier run.** Foreground `20261021T075253Z-S-857-final-foreground.{cmd,err}` reports `Ran 857 tests in 333.388s`, `OK`, rc 0. Background `20261021T082254Z-S-857-final-background.cmd` records the required non-interactive bounded command and rc 0. The brief's cited later full-suite records also include the same `Ran 857`, `OK` outcome.
5. **Thirty-run stability loops — done in this run.** Details below.

The Task-12 plan anchors were re-read from the current tree at `docs/plans/2026-10-18-anjir-px8.md:199-209`. The recorded choices remain consistent with `docs/evidence/px8/dev-12-mutation/plan-ambiguities.md`.

## Method identity

| test file | before `70198a2` | after `f983574` | delta |
| --- | ---: | ---: | ---: |
| `tests/test_pm_launcher.py` | 1 | 5 | +4 |
| `tests/test_seat_runner.py` | 13 | 13 | 0 |
| `tests/test_refresh.py` | 12 | 12 | 0 |
| discovered suite | 853 | 857 | +4 |

Source: `docs/evidence/px8/dev-12-mutation/methods.txt`. `test_refresh.py` was correctly unchanged: its existing forwarding assertion already covered the quoted command seam.

## Mutation table

Class (b) manual mutation evidence is at `docs/evidence/px8/dev-12-mutation/DISPOSITIONS.md`, `edits.json`, `mutate.py`, and `runs/SUMMARY-manual.jsonl`.

| rows | independent edits | killed by named assertion | survivors | restore / green rerun |
| --- | ---: | ---: | ---: | --- |
| M23, M27, reused M3d/M5 | 25 | 25 | 0 | every restore byte-equal; every rerun rc 0 |

The 25 individual rows cover ordering/direct exec/no seat tag/kernel identity/refresh profile/model/trash/control policy; PM storage registration/recovery/profile/monitor/area/ingest-before-ended; PM log pointer; and PM harness acceptance. No frozen scanner was changed, retargeted, or exempted.

## Production endpoint finding and proof

The earlier version of `test_runner_reuse` did reach the default production endpoint: `20261021T070004Z-U-runner-reuse3.err` records `pm_launcher.launch` → `ensure_runner` with no endpoint and `AnjirError: runner at /private/tmp/anjir-runner-501/sock did not become ready within 5 seconds`. That was before the current fixture redirect represented in `f490f95`.

At `f983574`, no suite transport path reaches the production endpoint. I created `$TMPDIR/endpoint_poison.py`, a double for `seat_runner.endpoint_dir`: a no-argument default resolution records access and raises the named assertion `production endpoint access...`; explicit fixture paths remain allowed. The sole exception is `default_endpoint()`'s pure string-contract test in `ProtocolFramesTest`, which necessarily computes (but does not bind, connect to, unlink, or otherwise access) the documented production string. The bounded whole-suite proof was:

```
PYTHONPATH=. perl -e 'alarm shift; exec @ARGV' 900 \
  /Users/user/.anjir/venv/bin/python -B "$TMPDIR/endpoint_poison.py" < /dev/null
```

` .devrun/px8/dev/20261021T085348Z-P-endpoint-poison-suite3.err` says `Ran 857 tests in 342.935s` / `OK`; its `.out` ends `endpoint poison proof: production_endpoint_uses=0`. An initial version of the proof double had a keyword-only signature and caused two `default_endpoint(uid, platform)` `TypeError`s (`20261021T084709Z-P-endpoint-poison-suite2.err`); I corrected the double and reran it successfully. This was a proof-script mistake, not a repository change. The prior broad poison probes under the earlier run were also over-broad; `endpoint-poison5` is the corrected earlier focused evidence (`ran=30 ... production_endpoint_uses=0`).

## Stability loops

Each invocation had its own 180-second `perl` alarm; each test family was one separate command, never an aggregate alarm.

| record | command | result |
| --- | --- | --- |
| `20261021T085951Z-L30-pm-launcher` | `U test_pm_launcher.py` ×30 | 30/30 rc 0 |
| `20261021T090133Z-L30-seat-runner` | `U test_seat_runner.py` ×30 | 30/30 rc 0 |
| `20261021T092316Z-L30-refresh` | `U test_refresh.py` ×30 | 30/30 rc 0 |

All per-iteration rc lines are retained in the respective `.devrun/px8/dev/*.out` files. The known `test_s14_signal_forwarding` flake did not occur.

## Process and temporary-directory checks

- Start snapshot: `.devrun/px8/dev/20261021T084524Z-R-private-tmp-snapshot.{cmd,out,err}` covers direct `/private/tmp` names and `/private/tmp/anjir`, `/private/tmp/anjir-ctl`, and `/private/tmp/anjir-runner-501`.
- Final check: `20261021T092418Z-Z-process-and-tmp-check.out`. `pgrep -fl "$TMPDIR"` had no output (rc 1 internally, treated as the expected no-process condition): no fixture process from this run remained.
- The final comparison leaves `/private/tmp/anjir` (`s24`, `s29`) unchanged, `/private/tmp/anjir-ctl` absent, and `/private/tmp/anjir-runner-501/runner.lock` unchanged. Direct-root additions `px8-g10d` and `zeb_def_ipc_16274`, plus parent-directory timestamp/link-count changes, appeared between snapshots; neither was named by this run's commands and neither is under this run's TMPDIR. I did not delete or change them or the PM-owned runner directory.
- **Writes outside this copy or `$TMPDIR`: none.** The check above plus `git status --short` showed only the untracked seat brief `BRIEF.md`; run logs are under `.devrun/px8/dev/` and the poison driver is `$TMPDIR/endpoint_poison.py`. No `/tmp` or `/private/tmp` path outside `$TMPDIR` was a write target, and no network, install, SSH, sudo, or remote Git operation ran.

## VPS commands for the PM

Task 12 is host both; this seat completed only the Mac/developer evidence. From the authorized VPS task clone, with PM-provisioned short outside-git `TMPDIR` and VPS interpreter in `PY`, run:

```sh
perl -e 'alarm shift; exec @ARGV' 180 "$PY" -B -m unittest discover -s tests -t tests -p test_pm_launcher.py < /dev/null
perl -e 'alarm shift; exec @ARGV' 180 "$PY" -B -m unittest discover -s tests -t tests -p test_seat_runner.py < /dev/null
perl -e 'alarm shift; exec @ARGV' 180 "$PY" -B -m unittest discover -s tests -t tests -p test_refresh.py < /dev/null
perl -e 'alarm shift; exec @ARGV' 180 "$PY" -B scripts/verify_frozen_items.py < /dev/null
perl -e 'alarm shift; exec @ARGV' 900 "$PY" -B -m unittest discover -s tests -t tests < /dev/null
sh -c 'perl -e '"'"'alarm shift; exec @ARGV'"'"' 900 "$PY" -B -m unittest discover -s tests -t tests > "$TMPDIR/S-857-vps-background.out" 2>&1 < /dev/null & pid=$!; wait "$pid"'
```

Expect the focused files and frozen check green, then `Ran 857 tests` / `OK` foreground and background. The PM must also perform the mandated separate 30× loops with per-invocation alarms and host process/temp checks. Real terminal input, resize, and configured profile refresh remain Tasks 16/17 host checks, not claims from these mocks.

## Mistakes

1. The earlier run left Task 12 without `DONE.md`, without its own initial `/private/tmp` snapshot, and without the requested loops because of provider interruption. This completion run supplied the snapshot, endpoint proof, loops, final checks, and report.
2. My first snapshot command assumed `.devrun/px8/dev/` existed in this clone; redirection failed before it could create a file. I then created that ignored directory in the writable root and took the required snapshot immediately.
3. My first endpoint-proof script lacked import path setup; its bounded run failed before tests. The second used `PYTHONPATH=.` but exposed the keyword-only double error; the third corrected version passed. Both failures and their outputs are retained.

OK
