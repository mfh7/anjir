# Task 14 — development completion report (query enforcement independently from all report content)

Task 14 of `docs/plans/2026-10-18-anjir-px8.md` **revision 5** (plan lines 222–231): "Query enforcement
independently from all report content". Spec `docs/specs/2026-10-17-anjir-px8-design.md` revision 4, **R1,
R12, R13**, **AC1, AC7, AC8, AC9**, with §12 as the binding output and exit-precedence contract. Work was done
only in the writable root, with every scratch file, log and socket under `TMPDIR=/private/tmp/px8-d14`.
Task 15 was **not** started; `scripts/containment.sh` and `scripts/gate.sh` are byte-identical to `b2405c2`.

## Commits

| sha | subject |
| --- | --- |
| `23f64e3` | `feat(px8): query project slice containment from ledger` |
| `89f3116` | `docs(px8): Task 14 mutation evidence and recorded choices` |
| `834bb1a` | `docs(px8): Task 14 recorded choices and re-recorded anchors` |
| *(this commit)* | `docs(px8): Task 14 development report` |

`23f64e3` carries the whole product change (tests first, then `seat_reports.containment`,
`containment_main`, the CLI parser) because the plan gives Task 14 one product commit and one expected subject;
the red runs for the same content are recorded separately below and in `.devrun/px8/dev/`. The intermediate
test-only commit I made while iterating was squashed into it with `git reset --soft b2405c2` (recorded as a
mistake in §8).

## Plan steps

1. **Repurpose the three named carriers for the AC1 subtest matrices — done as written.**

   - `test_clean_tree_exits_0_with_no_output` (`tests/test_containment.py:95`) keeps its old shell assertion
     and calls the new `query_pass_matrix(self)`.
   - `test_root_and_scratch_descendants_are_allowed` (`:139`) keeps its old shell assertion and calls
     `query_verdict_matrix(self)`.
   - `test_non_directory_inputs_exit_2` (`:100`) keeps its old shell assertions and calls
     `query_error_matrix(self)`.
   - No method was added, renamed or deleted: `tests/test_containment.py` 18 → 18 and
     `tests/test_seat_reports.py` 12 → 12 discovered methods, suite **858** (method-identity table below).
   - The report-independence carrier is the new `_containment_exit_ignores_report_conditions` **subtest** inside
     Task 6's existing `test_late_reports`, which is the method the plan's own M17 row names for this task.
   - Failing first, on the absent API: `.devrun/px8/dev/20261021T140351Z-U-containment-red.err` →
     `Ran 18 tests`, `FAILED (failures=1, errors=15)`, decisive lines
     `AttributeError: module 'anjirlib.core.seat_reports' has no attribute 'containment'` (15 subtest errors)
     and `AssertionError: False is not true : seat_reports.containment is missing (Task 14)`; and
     `.devrun/px8/dev/20261021T140432Z-U-seat-reports-red.err` → `Ran 12 tests`, `FAILED (errors=1)`, same
     `AttributeError`. The CLI parser case was red for the same reason (`usage: anjir …` exit 2 in
     `.devrun/px8/dev/20261021T140757Z-U-containment.err`).

   Cases covered (each a `subTest`), with the §12 line each assertion pins:

   | case | §12 text pinned |
   | --- | --- |
   | `exact-text` | whole output block (`:235-248`), header order, run line, marker/peak, denied order, four classes, `refusals`/`pm-sessions`/`warnings` |
   | `zero-seats` | `seats=0` and "zero selected seats is vacuously pass" (`:228`) |
   | `inclusive-cutoff` | "`started_at >= stamp_mtime`" (`:228`), at the exact stamp second |
   | `wrong-platform` | "missing a correct host backend" → 1 (`:230`) |
   | `refusal-and-pm-never-set-exit` | "Refusal rows never set this exit", "PM reports cannot fail a slice" (`:230`) |
   | `ended-protected`, `legacy-protected`, `legacy-null-backend`, `wrong-host`, `unknown-backend`, `failed-self-test`, `absent-self-test`, `unknown-self-test`, `active`, `active-legacy`, `command-nonzero`, `marker-missing`, `high-rate` | full precedence `2 > 1 > 0` (`:230`) and "A command's nonzero exit … is not a containment failure" |
   | `active-before-fail` | "2 for … any selected active row" wins over a failing row (`:230`) |
   | `foreign-project-and-slice-excluded` | selection by project+slice (`:228`) |
   | `valid-input-passes`, `absent-stamp`, `stamp-is-a-directory`, `unreadable-stamp`, `future-stamp`, `invalid-slice`×4, `root-is-not-a-directory`, `root-is-not-a-git-root`, `absent-project`, `malformed-required-schema`, `unreadable-ledger` | "STAMP must be a regular readable file", "Bad slice, future stamp, absent project, unreadable database or malformed required schema gives exit 2 with an explicit error" (`:228`) |
   | `mac-ingestion-seam` | "Query a consistent database snapshot after best-effort recorder ingestion" (`:228`) |
   | `unavailable-stream-is-a-warning` | "unavailable stream warning only" (plan line 229) |
   | `cli-parser` | `anjir containment --root ROOT --slice SLICE --stamp FILE` (`:228`) |
   | `cli-preserves-the-exit-code` | "preserves … exact exit" (`:252`, the CLI side) |
   | `query-never-claims-the-venv-marker` | the query is a read (plan line 229 "No runner/socket dependency") |

   The old shell interface stays green: `test_interface_matches_spec_block_byte_for_byte` and every
   `run_check(...)` case still pass against the PX2 `scripts/containment.sh ROOT SCRATCH STAMP BRIEFS_DIR`
   (`Ran 18 tests … OK`).

2. **`seat_reports.containment`, `containment_main`, and the CLI parser — done as written**, with these
   recorded choices (full text and every re-recorded anchor: `docs/evidence/px8/dev-14-mutation/plan-ambiguities.md`
   and `anchors.txt`).

   - `containment(conn, *, project_id, slice, since) -> (int, str)`: required-schema check, one deferred read
     transaction, rows selected by `project_id IS ? AND slice=? AND started_at>=?` plus the Task-1
     `seat_runs._executed` reader fallback (legacy NULL kind protected), exit precedence `2 > 1 > 0` from
     `_seat_result` (active → 2; backend/host mismatch → 1; `self_test != 'pass'` → 1), PM rows selected by
     `kind='pm-session'` and `(started_at>=? OR ended_at IS NULL)`, refusals by `kind='refusal'`, per-run report
     rows by `at>=?` ordered `at,id`, four class lines always printed, `json.dumps` escaping, unique lexical
     path arrays, and `warnings []` always last.
   - `containment_main(*, root, slice, stamp) -> int`: validates the slice (`seat_runs.SLICE_RE`), requires
     ROOT to be the git worktree root and resolves `sessions.project_id(ROOT)`, requires a regular readable
     non-future stamp, ingests the retained Mac stream best-effort on the Mac platform seam, then queries one
     snapshot and prints it. Bad inputs → stderr `anjir: containment: <reason>` and exit 2 with empty stdout
     (recorded reading of §12, which fixes the exit code and not the stream for usage errors); a malformed
     ledger inside `containment` still prints `result=error` + `ledger-schema`/`ledger-error`.
   - CLI: `ct = sub.add_parser("containment")` with required `--root/--slice/--stamp`, dispatched **before**
     `note_venv_was_broken()` so the query never takes the write path (asserted: a pre-created
     `venv_was_broken` marker survives and no `events` row is added, both via `containment_main` and via
     `anjir.py containment`). The parser is exactly the spec spelling.
   - `BACKEND_PLATFORM` is written out in `seat_reports` (like `WRITE_SYSCALLS`) rather than importing
     `seat_sandbox`, so the read path stays free of `ctypes`/native seams.
   - No runner, socket, spawn, `sandbox-exec`, `bwrap`, `strace`, `uv`, real compiler or network is touched by
     the query or its tests; `_containment_platform`/`_containment_anjir_home` are the platform seams the matrix
     patches, so the same assertions hold on Linux.

3. **`U` runs, mutations, frozen checks, `S` (858), loops — done as written.** See §4–§7.

4. **Host: both — only the Mac steps are done here**, as the brief requires; the VPS commands for the pm are in
   §9. Real native execution is Tasks 16/17 and is not claimed.

## Method identity (count before/after per touched test file)

| file | methods at `b2405c2` | methods at `23f64e3` | delta |
| --- | ---: | ---: | ---: |
| `tests/test_containment.py` | 18 | 18 | 0 |
| `tests/test_seat_reports.py` | 12 | 12 | 0 |
| discovered suite | 858 | 858 | 0 |

Repurposed carriers (same three names, new `subTest`s): `test_clean_tree_exits_0_with_no_output`,
`test_root_and_scratch_descendants_are_allowed`, `test_non_directory_inputs_exit_2`. One new subtest inside the
existing `test_late_reports`. No sibling method was created for any case. Evidence: `methods.txt`
(`git show b2405c2:<file> | grep -n 'def test_'` beside `grep -n 'def test_' <file>`).

## Mutation table

Class (b) for all three changed modules — plan lines `:339` (`core/seat_reports.py`, "detached recorder child
and host trace boundary; M14–M17, M23–M26"), `:343` (`cli/main.py`), `:354` (`tests/test_containment.py`). The
rows that apply are quoted from the plan and run exactly: **M25** (`docs/plans/2026-10-18-anjir-px8.md:392`)
and **M17** (`:384`). `db.py`/`seat_runs.py` are not changed, so no class-(a) mutmut run belongs to this task.

Driver `docs/evidence/px8/dev-14-mutation/mutate.py`, `edits.json` (35 independent edits; every path is
`git ls-files` byte-exact), raw per-mutant/per-test runs in `runs/`, machine record `runs/SUMMARY-manual.jsonl`,
dispositions `DISPOSITIONS.md`.

| | value |
| --- | --- |
| independent edits | 35 |
| killed | 35 |
| survivors | 0 |
| restores byte-equal (SHA-256) | 35 / 35 |
| unmutated reruns | 35 / 35 `OK` |
| focused commands | `U test_containment.py`, `U test_seat_reports.py` (180 s alarm each) |

Rows covered by at least one killed edit: M25 — `> cutoff not >=`, omit project, omit slice, wrong exit
precedence, legacy protected, command failure fails containment, count refusals, require nonzero seats, omit
each stable output field/class/escaping/order, unreadable stream fails, unreadable ledger passes, and the CLI
(`--stamp` required, before the marker write, exit preserved); M17 — fail on marker, fail on late, omit peak,
omit `late=`. Final run: `docs/evidence/px8/dev-14-mutation/run-summary-final.txt`.

**Dispositions of earlier survivors (all now killed, no carry-over claimed).** The first complete run left three
survivors, each a real test gap, each closed by a subtest and then re-mutated:

| survivor | gap | fix | rerun |
| --- | --- | --- | --- |
| `M25-report-cutoff-strict` (`at>since`) | no report row sat exactly on the stamp second | `at=PX8_T0` edge denial added to `query_pass_matrix` | killed |
| `M25-cli-exit-flattened` | only `containment_main` was driven, not the CLI return | `cli-preserves-the-exit-code` (fail=1, error=2, bad stamp=2 through `anjir.py`) | killed |
| `M25-cli-after-marker-write` | the marker-write ordering was asserted only for `containment_main` | same case asserts the marker survives through the CLI | killed |

## Process and `/private/tmp` checks

- First recorded command: `.devrun/px8/dev/tmp-snapshot-000.txt` (11178 bytes, non-empty, checked before going
  on) — `ls -1A` of `/private/tmp`, `/private/tmp/anjir`, `/private/tmp/anjir-ctl`,
  `/private/tmp/anjir-runner-501`.
- Comparator `.devrun/px8/dev/tmp-compare.sh` (BSD `ls -1A` + `comm`, no `find -printf`). Runs after the suite,
  after the mutation round and after the loops:
  `.devrun/px8/dev/20261021T144351Z-postmutation-compare.txt` and
  `.devrun/px8/dev/20261021T151441Z-postloops-compare.txt`.
- New names outside TMPDIR at the final check, both **not written by this run**:
  - `/private/tmp/x` — an empty directory created `2026-10-21 21:19:52` (birth and ctime equal, inode
    199784819). I proved it is not from this run: with it moved aside to `$TMPDIR/x-held-aside`,
    `U test_seat_reports.py` and `U test_gate.py` both ran `OK` and `/private/tmp/x` was still absent, so no
    test of mine creates it; it was moved back byte-for-byte (same inode). `docs/process.md:316` records that
    `/private/tmp/x` is also the historical stray of a 2026-10-17 pm command, i.e. a pre-existing host name.
  - `/private/tmp/zeb_def_ipc_50726` — a socket owned by another host process (created 21:26, after my
    snapshot), recorded and left alone as the brief says.
  - Also observed transiently and gone by the final check: `/private/tmp/homebrew-sandbox20261021-52495-am6jkp`
    (another host process, 21:21).
- No fixture process from this run is alive at the end: `pgrep -fl px8-d14` → `(none)` (recorded in the
  post-loop compare file). No test starts a runner, a real harness, `uv`, `sandbox-exec`, `bwrap`, `strace`,
  tmux, launchd/systemd tool or a real terminal, and none touches the network.

## Loop results

Each invocation with its own 180 s alarm, each loop in its own command:

- `test_containment.py` ×30 → **30/30 exit 0**, every one `Ran 18 tests … OK`
  (`.devrun/px8/dev/20261021T145912Z-loop-containment.txt`).
- `test_seat_reports.py` ×30 → **30/30 exit 0**, every one `Ran 12 tests … OK`
  (`.devrun/px8/dev/20261021T150100Z-loop-seat-reports.txt`).
- Inherited-environment run (Fix 12d, rule 63): both files once with
  `ANJIR_CLAUDE_COMMAND=/nonexistent/claude ANJIR_DB=$TMPDIR/fake-inherited.db ANJIR_SEAT_RUN=1` → both `OK`
  (`.devrun/px8/dev/20261021T141037Z-U-test_containment.py-inherited-env.*` and
  `…-U-test_seat_reports.py-inherited-env.*`). The query reads only the isolated test ledger; `$TMPDIR` shows no
  `fake-inherited.db`, i.e. no test used the inherited path.
- Final suite after the loops and after the last product commit `23f64e3`:
  `.devrun/px8/dev/20261021T150831Z-S5.err` → `Ran 858 tests`, `OK`, exit 0.
- Suite as a background job of a non-interactive shell (SIGINT/SIGQUIT ignored):
  `.devrun/px8/dev/20261021T145251Z-S-bg.cmd`/`.out` → `Ran 858 tests`, `OK`, `rc=0`.
- Foreground suite: baseline `b2405c2` `Ran 858 … OK`; after the product change `Ran 858 … OK`
  (`…S2`, `…S3`, `…S4`). Frozen checks: `OK: 15 frozen items byte-identical to e0129c1`
  (`…-frozen.out`, `…-frozen2.out`), exit 0.

## Loops/suite versus later commits

`23f64e3` is the last commit that touches anything outside `docs/evidence/` (the final `DONE.md` commit only
adds this file). Proof (`.devrun/px8/dev/20261021T152136Z-loop-sha-proof.txt`):

```
$ git diff --name-only 23f64e3..HEAD | grep -v '^docs/evidence/'
(none: only docs/evidence paths)
```

The 30×30 loops, the final suite and the frozen check all ran on the tree that is now `23f64e3`: the
intermediate test-only commit `374c333` had tree `fecf49d`, and `23f64e3^{tree}` is the same `fecf49d`
(`git rev-parse 374c333^{tree} 23f64e3^{tree}`), so no rerun is required for the evidence-only commits after it,
and none will be run once this report ends with its verdict.

## Final test count and suite result

`Ran 858 tests` / `OK` (exit 0) on `/Users/user/.anjir/venv/bin/python` (3.12), `TMPDIR=/private/tmp/px8-d14`,
foreground and background. Frozen items: 15/15 byte-identical.

## VPS commands for the pm (Task 14 is "Host: both")

Run in the pm's VPS task clone (`dev`, no sudo, outside-git TMPDIR ≤43 bytes, `< /dev/null` everywhere):

```sh
PY=/path/to/vps/python3.12   # record "$PY" -V
ROOT=/path/to/px8-task14-clone
cd "$ROOT"
"$PY" -B -m unittest discover -s tests -t tests -p test_containment.py < /dev/null   # expect Ran 18 tests, OK
"$PY" -B -m unittest discover -s tests -t tests -p test_seat_reports.py < /dev/null # expect Ran 12 tests, OK
ANJIR_CLAUDE_COMMAND=/nonexistent/claude ANJIR_DB="$TMPDIR/fake.db" ANJIR_SEAT_RUN=1 \
  "$PY" -B -m unittest discover -s tests -t tests -p test_containment.py < /dev/null  # expect OK
ANJIR_CLAUDE_COMMAND=/nonexistent/claude ANJIR_DB="$TMPDIR/fake.db" ANJIR_SEAT_RUN=1 \
  "$PY" -B -m unittest discover -s tests -t tests -p test_seat_reports.py < /dev/null # expect OK
"$PY" -B -m unittest discover -s tests -t tests < /dev/null                          # expect Ran 858 tests, OK
"$PY" -B scripts/verify_frozen_items.py < /dev/null                                  # expect exit 0 / OK
```

Then the same mutation round on the VPS (class (b), M25 + M17, no mutmut):

```sh
"$PY" -B docs/evidence/px8/dev-14-mutation/mutate.py \
      docs/evidence/px8/dev-14-mutation/edits.json "$TMPDIR/vps-mutation-runs" < /dev/null
# expect 35 ids, each `killed`, restore_equal=True; keep the output under the VPS facts directory
```

The Linux seam is what the tests already pin (`_containment_platform` → `linux`, `_containment_anjir_home`
patched, `linux-bwrap`/`linux` rows in the pass matrix); nothing in the matrix is `sys.platform`-conditional.

## Writes outside the copy and TMPDIR

**None.** Every scratch file, log, redirect, fixture directory, saved original and socket went under
`TMPDIR=/private/tmp/px8-d14` (including the mutation driver's saved originals, which are deliberately not
committed). The check I ran: the `/private/tmp` snapshot comparator above (`ls -1A` of the four directories),
which reports only `/private/tmp/x` (pre-existing, proved above), `/private/tmp/zeb_def_ipc_50726` and the
transient `/private/tmp/homebrew-sandbox…` — none of them written by this run. I did temporarily move
`/private/tmp/x` to `$TMPDIR/x-held-aside` and back during that proof; the inode is unchanged
(`199784819`), and that is the only touch of a path outside the copy/TMPDIR, recorded here as such.

## Mistakes I made in this run

1. **Two F9 frozen-scanner failures from dynamic patch targets.** My first `px8_seams` helper patched the two
   seams through a `for name, value in (...)` loop, so the F9 whole-suite AST scanner flagged
   `('test_containment.py', '<unresolved>', 'seat_reports')`; the second attempt still used a loop variable as
   the attribute. Both were caught by `U test_outbox.py` / `U test_support.py` in the full suite
   (`.devrun/px8/dev/20261021T141049Z-S.err`: `FAILED (failures=3)`), and fixed by using literal
   `mock.patch.object(seat_reports, "_containment_platform", …)` targets. I did not touch the frozen scanner.
2. **A test-only commit I then squashed.** I committed the repaired tests as `374c333` and afterwards squashed
   it into the product commit with `git reset --soft b2405c2` so the task carries the plan's one expected
   subject; the content is identical (`git diff b2405c2..23f64e3` is the whole task diff).
3. **The mutation driver's first two invocations were wrong.** The first wrote per-test stems containing `/`
   and raised `FileNotFoundError` on the first mutant (the file was restored in the `finally`; product files
   were clean afterwards). The second passed `tests/…` paths to the unittest `-p` pattern, so the focused
   command selected zero tests and reported `rc=5` instead of a kill; that output is retained as
   `docs/evidence/px8/dev-14-mutation/run-summary-rc5-mistake.txt` and `.devrun/px8/dev/20261021T143102Z-mutation3.out`.
   Only the third and fourth runs (basename patterns) are evidence.
4. **A real test gap I found through mutation, not review.** The report cutoff, the CLI exit code and the CLI's
   ordering before the venv-marker write were unpinned in my first test draft; three mutants survived and were
   killed only after adding the corresponding subtests (`at=PX8_T0` edge row, `cli-preserves-the-exit-code`,
   marker-survival assertion). Recorded in `DISPOSITIONS.md`.
5. **A macOS case-sensitivity trap I avoided but should note.** All mutation paths in `edits.json` are taken
   from `git ls-files` verbatim; the first draft used `tests/…`-prefixed paths, which is exactly the mismatch
   the brief warns about for the case-sensitive VPS.

## Verdict

OK
