# Task 15 — development completion report (replace scan/override shell interfaces and validate TMPDIR ancestors)

Task 15 of `docs/plans/2026-10-18-anjir-px8.md` **revision 5** (plan line 233, "Task 15: Replace scan/override
shell interfaces and validate TMPDIR ancestors"), spec `docs/specs/2026-10-17-anjir-px8-design.md` revision 4,
**R1, R13, R17**, **AC1, AC10, AC14**, with **§12** as the binding gate/containment contract (including the
three TMPDIR cases). Work was done only in the writable root and `TMPDIR=/private/tmp/px8-d15`. Task 16 was
**not** started.

## Commits

| sha | subject |
| --- | --- |
| `e20a744982fd8e89ffad5f5e73dc85c30986ac6f` | `feat(px8): gate ledger containment and portable temp roots` |
| `65b14614b20e8247e369ab34c14356e5738e64d8` | `docs(px8): Task 15 mutation evidence and recorded choices` |
| `c0cae9f` | `docs(px8): Task 15 development report` |
| `d16b218` | `docs(px8): Task 15 authoritative mutation run against final content` |
| *(this commit)* | `docs(px8): Task 15 development report` |

`e20a744` carries the whole product change (tests first, then the two scripts) because the plan gives Task 15
one product commit and one expected subject; the red runs for the same content are recorded separately in
`.devrun/px8/dev/` and §2 below. `c0cae9f`, `d16b218` and this commit are documentation/evidence only: the first
report, then the authoritative mutation re-run against the final content, then this corrected report. Every sha
above except *(this commit)* is copied from `git log` output; a commit cannot contain its own sha, which is why
the last row is unhashed.

## Plan steps

1. **Repurpose AC10's carriers and every obsolete scan method — done as written.** No method was added,
   renamed or deleted; `tests/test_containment.py` **18 → 18** and `tests/test_gate.py` **10 → 10** discovered
   methods, suite **858**.

   Red first, against the old scripts: in a separate clone of `7c396de` under TMPDIR with only the two test
   files copied in, `U test_containment.py` → `Ran 18`, `FAILED (failures=28)` and `U test_gate.py` →
   `Ran 10`, `FAILED (failures=12)` (`.devrun/px8/dev/22-old-interface-red-*.{out,err}`). The decisive old-
   interface signature is the PX2 usage error and the unlisted `/private/tmp` paths, e.g.
   `AssertionError: 1 != 2 : /private/tmp/a.json /private/tmp/anjir-pi-…` in `test_g10`.

   The plan's step text, quoted (`docs/plans/2026-10-18-anjir-px8.md:239`):

   > First repurpose AC10's existing carriers: containment `test_interface_matches_spec_block_byte_for_byte`
   > becomes three-arg shell delegation/stream/status preservation; `test_post_stamp_effect_in_containment_tmp`
   > and `test_whole_brief_set_is_scanned` assert unrelated writes/reference tokens have no effect. Repurpose
   > **every other obsolete scan method** rather than deleting: sorted/dedup→report sorting; empty briefs→zero
   > seats; uid exclusion/home/private tmp/parent/sibling cases→foreign-row and reference independence;
   > injected rg error→fixture anjir failure preserved. No edit of historical PX2 spec.

   The §12 lines each gate/TMPDIR assertion pins, and where each is asserted:

   | assertion | §12 text pinned (spec `:252-260`) |
   | --- | --- |
   | three arguments, `exec anjir containment --root/--slice/--stamp`, stdout/stderr/exit preserved, no scan | "`sh scripts/containment.sh ROOT SLICE STAMP`; exactly three arguments; it delegates to `anjir containment` (installed wrapper on PATH), preserves stdout/stderr and exact exit, with no find/rg/path scan and no need for SCRATCH/BRIEFS_DIR/CONTAINMENT_TMP" |
   | fourth argument exits 2 | same sentence, "exactly three arguments" |
   | four arguments, fifth refused, SCRATCH required, whole report saved, 1 stops/2 stops/0 continues | "exactly four arguments … SCRATCH remains a required existing directory … a fifth argument exits 2. Gate passes root/slice/run-start to containment and saves the entire report. Containment 1 stops fail, 2 stops error, 0 continues to committed-tree suite/frozen checks as before." |
   | case 1: a valid caller TMPDIR kept unchanged, never populated | "Caller TMPDIR set and outside every git tree: keep it unchanged; the gate never substitutes its own directory for a valid one." |
   | case 2: fallback path, `<p>` from the report's `project=` field, mode 0700, retained | "Caller TMPDIR unset: use the fallback `/tmp/anjir/<p>/gate-<slice>/` (Mac `/private/tmp/anjir/<p>/gate-<slice>/`) … created mode 0700 if absent. `<p>` is not recomputed in shell … uses that id's first 8 characters, refusing an unsafe prefix as §14 does." |
   | case 2 length bound and the explicit-TMPDIR escape | "34 + len(SLICE) + 51 ≤ 103 gives **len(SLICE) ≤ 18**. A longer SLICE with no caller TMPDIR exits 2 with a message naming the 18-character bound and the explicit-TMPDIR escape (case 1). The gate neither truncates nor hashes the slice name" |
   | case 3a/3b/3c/3d: in-tree, not-yet-created in-tree, symlinked ancestor, symlink resolving outside | "TMPDIR inside a git tree: reject with exit 2 and an explicit message naming the offending path. Detection rule: `git -C \"<nearest existing ancestor of $TMPDIR>\" rev-parse --show-toplevel` succeeds. The operand is never `$TMPDIR` itself when that path does not exist … resolves that existing part (`cd` + `pwd -P` …), so a symlinked ancestor cannot hide a work tree." |
   | case 1b: nonexistent outside path accepted unchanged | "A nonexistent path whose nearest existing ancestor is outside every git tree stays in case 1 and is kept unchanged; only the ancestor test decides." |
   | both env-i calls receive the validated TMPDIR | "Both env-i calls … receive a validated absolute TMPDIR" |
   | unrelated write / arbitrary brief reference tokens have no effect | AC10 (`spec:317`) "proves unrelated file writes and arbitrary brief reference paths cannot alter its exit" |
   | report sorting and unique lexical path arrays | `spec:246` "Sort runs by started_at,id, denied rows by at,id and unique count-path arrays lexically" |
   | zero seats is a pass | `spec:228` "Zero selected seats is vacuously pass, print `seats=0`; never require a hidden minimum run count" |

2. **`scripts/containment.sh` replaced with three-argument delegation — done as written.**

   The whole body is a usage check plus
   `exec anjir containment --root "$1" --slice "$2" --stamp "$3"`. No scan, `SCRATCH`, `BRIEFS_DIR`,
   `CONTAINMENT_TMP`, owner filter or override survives; the historical PX2 spec was **not** edited (the
   repurposed test now asserts the old spec still carries its own normative block, and that only its consumer
   changed).

3. **`scripts/gate.sh` rewritten — done as written**, with these recorded choices (full text:
   `docs/evidence/px8/dev-15-mutation/plan-ambiguities.md`):

   * `AWKLIB`, all override parsing/filters and the fifth argument are removed; the usage check is
     `[ "$#" -eq 4 ]`.
   * `SCRATCH` is checked as an existing directory and otherwise ignored (it determines neither grants nor
     selection), per §12.
   * The entire captured containment report is saved in the gate report before any branch on its exit; the
     project prefix is parsed from that report's first line, never recomputed.
   * The three TMPDIR cases are implemented exactly: case 1 keeps a caller path unchanged and never creates or
     populates it; case 2 falls back to `<platform tmp>/anjir/<p8>/gate-<slice>/`, refuses `len(SLICE) > 18`
     naming the bound and the escape, and creates the directory with `(umask 077 && mkdir -p)` plus `chmod 700`;
     case 3 strips trailing separators, walks to the nearest existing ancestor, resolves it with `cd` + `pwd -P`,
     and runs `git -C` on that ancestor — rejecting an existing in-tree directory, a not-yet-created in-tree
     path, and a symlinked ancestor.
   * `TMPDIR` is passed to **both** `env -i` calls (suite and frozen).
   * The committed-tree clone, the exact `EXPECTED_TESTS` count check, and frozen-runs-after-suite-failure are
     preserved unchanged from the previous script.

4. **`U` runs, mutations, frozen checks, `S` (858), inspection, saved diff, loops — done as written.** See §3–§7.

5. **Host: both — only the Mac steps are done here**, as the brief requires. The VPS commands for the pm are in
   §9. I claim no VPS run and no native backend execution.

## Method identity (count before/after per touched test file)

| file | methods at `7c396de` | methods at `e20a744` | delta |
| --- | ---: | ---: | ---: |
| `tests/test_containment.py` | 18 | 18 | 0 |
| `tests/test_gate.py` | 10 | 10 | 0 |
| discovered suite | 858 | 858 | 0 |

Counts are real method definitions (`^    def test_<name>(self)`), not the embedded fixture source strings that
also contain `def test_a`; raw before/after name lists in `docs/evidence/px8/dev-15-mutation/methods.txt`.

Every repurposed method, old purpose → new purpose (same name, no deletion):

| file | method | old purpose (PX2 scan) | new purpose (§12) |
| --- | --- | --- | --- |
| test_containment.py | `test_interface_matches_spec_block_byte_for_byte` | script bytes == PX2 spec §3.2 block | three-arg delegation, no scan tokens, four args refused, pass/fail/error stdout+stderr+exit preserved byte-for-byte against the same wrapper invoked directly, broken delegation not swallowed |
| test_containment.py | `test_clean_tree_exits_0_with_no_output` | clean tree, no output | clean slice passes with the §12 report; zero-seat and full AC1 pass matrix |
| test_containment.py | `test_non_directory_inputs_exit_2` | bad ROOT/SCRATCH/BRIEFS_DIR → 2 | bad ROOT/SLICE/STAMP → 2 with `anjir: containment:` diagnostic and no report; AC1 error matrix |
| test_containment.py | `test_missing_stamp_exits_2` | absent STAMP → 2 | absent STAMP → 2, named in the diagnostic |
| test_containment.py | `test_empty_briefs_exits_2` | no brief → 2 | empty brief set is no input at all: zero seats is a pass |
| test_containment.py | `test_whole_brief_set_is_scanned` | every brief scanned for tokens | arbitrary brief reference tokens cannot change the report or exit |
| test_containment.py | `test_offenders_are_sorted_and_deduplicated` | offenders sorted/deduped | report sorts runs by started_at,id and denied rows by at,id; lexical path arrays are unique |
| test_containment.py | `test_root_and_scratch_descendants_are_allowed` | ROOT/SCRATCH descendants allowed | project+slice+stamp selection; refusals printed, foreign/slice/before-stamp excluded; AC1 verdict matrix |
| test_containment.py | `test_claude_uid_exclusion_in_containment_tmp` | `$CONTAINMENT_TMP/claude-$(id -u)` excluded | a foreign-project row with a passing backend/self-test is excluded by project selection |
| test_containment.py | `test_allowed_tmp_private_tmp_dev_null_and_urls` | literal `/tmp`, `/private/tmp`, `/dev/null`, URL tokens allowed | report path values are escaped data, never re-scanned |
| test_containment.py | `test_home_tokens_allowed_below_root_or_scratch` | `~/` expanded and allowed below ROOT/SCRATCH | `~` in a brief reference is neither expanded nor judged |
| test_containment.py | `test_forbidden_parent_traversal_token` | `../` token → exit 1 | `../` token is reference text, not a verdict |
| test_containment.py | `test_anjir_home_token_is_forbidden` | `~/.anjir` token → exit 1 | the token has no effect; the ledger decides |
| test_containment.py | `test_private_tmp_token_is_forbidden` | `/private/tmp/...` token → exit 1 | the token has no effect |
| test_containment.py | `test_absolute_token_in_another_worktree` | absolute token elsewhere → exit 1 | reference text only; the query never reads briefs |
| test_containment.py | `test_post_stamp_effect_in_containment_tmp` | post-stamp file in CONTAINMENT_TMP listed | an unrelated post-stamp file has no effect; report equals the direct query |
| test_containment.py | `test_sibling_effect_beside_root` | post-stamp file beside ROOT listed | no sibling scan exists; no effect |
| test_containment.py | `test_injected_rg_error_exits_2` | injected `rg` error → exit 2 | a failing fixture `anjir` keeps its own status and stderr; an unresolvable target is non-zero and not 1 |
| test_gate.py | `test_g1_clean_committed_fixture_passes` | clean pass, report saved | same, plus the whole saved report body, both env-i TMPDIR values and all §12 TMPDIR cases as subtests (`1`, `1b`, `2`, `3a`–`3d`, slice bound) |
| test_gate.py | `test_g2_count_mismatch_and_missing_ok_fail` | count mismatch / missing OK | retained unchanged |
| test_gate.py | `test_g3_failing_test_fails_suite_and_still_runs_frozen` | suite failure still runs frozen | retained unchanged |
| test_gate.py | `test_g4_frozen_fail_and_error` | frozen fail/error | retained unchanged |
| test_gate.py | `test_g5_brief_outside_root_fails_containment_without_clone` | brief naming an outside path fails containment, no clone | repurposed to ledger-driven containment: 1 stops fail, 2 stops error, 0 continues to the suite, no clone on 1/2 |
| test_gate.py | `test_g6_bad_input_exits_2_without_report` | argc/bad inputs + override-file cases | four- and five-argument refusal plus absent/file SCRATCH, bad slice/expected/ref, no `.devrun`, subdir — all exit 2 with no report |
| test_gate.py | `test_g7_uncommitted_edit_never_reaches_the_suite` | committed-tree suite | retained unchanged |
| test_gate.py | `test_g8_linked_worktree_root_passes` | linked worktree root | retained unchanged |
| test_gate.py | `test_g9_second_run_gets_next_number_and_keeps_first_report` | report numbering | retained unchanged |
| test_gate.py | `test_g10_override_lists_offender_and_others_do_not` | fifth-arg override lists offenders | the override is deleted: a fifth argument exits 2 with no report and no clone, and no override vocabulary survives in the executable lines |

## Mutation table

Class (b) for both changed scripts — plan lines `:393` (`scripts/containment.sh, scripts/gate.sh | shell/
committed fixture Git boundary; M25–M26`). Rows run exactly as quoted from `docs/plans/2026-10-18-anjir-px8.md:392-393`:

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

M25's *query-side* edits target `seat_reports.py`/`cli/main.py`, which Task 15 does not change; Task 14 recorded
35/35 killed for them (`docs/evidence/px8/dev-14-mutation/run-summary-final.txt`), and rows accumulate, so they
are not restated. Task 15's M25 scope is the shell half ("shell scan/rewrite exit" plus the delegation
interface) and all of M26.

Driver `docs/evidence/px8/dev-15-mutation/mutate.py`, `edits.json` (23 independent edits; every target is
`git ls-files` byte-exact, checked programmatically), raw per-edit/per-test runs in `runs/`, machine record
`runs/SUMMARY-manual.jsonl`, dispositions `DISPOSITIONS.md`, final summary `run-summary-final.txt`.

The committed evidence is the whole 23-edit set **re-run against the final committed content**
(`.devrun/px8/dev/25-mutation-final2.*`, after `65b1461`), because two mutants of the first complete run
predated the `ancestor=` diagnostic line added by the symlink fix; the superseded run reached the same
23/23 and is recorded in `DISPOSITIONS.md` rather than reported as the final result.

| | value |
| --- | --- |
| independent edits | 23 |
| killed | 23 |
| survivors | 0 |
| restores byte-equal (SHA-256) | 23 / 23 |
| unmutated reruns `OK` | 23 / 23 |
| focused commands | `U test_containment.py`, `U test_gate.py` (180 s alarm each) |

Every property in both rows has at least one independent edit. The first complete run left **two survivors**;
both were real test gaps, not equivalents, and each was closed by strengthening the named test (details in
`DISPOSITIONS.md`):

* `M26-gate-truncate-report` — the report assertion only checked the header, so saving `head -n 1` still passed.
  Now `test_g1` asserts the whole saved body (run line, all four class counts, trailing sections). Re-run killed.
* `M26-gate-omit-symlink-resolution` (`pwd` vs `pwd -P`) — equivalent *for the verdict* on this host because
  `git -C` resolves symlinks itself (probe recorded in `DISPOSITIONS.md`), but the spec names resolution as the
  mechanism. The gate now records `tmpdir: caller <TMPDIR> ancestor=<resolved>` and the new `3d` subtest asserts
  the recorded ancestor is the symlink's real target. Re-run killed.

No mutant was ever committed: the driver restores original bytes in a `finally`, recomputes SHA-256
(`restore_equal=True` for all 23), and the post-run tree hashes matched the pre-run ones
(`scripts/containment.sh` `5521877a…`, `scripts/gate.sh` `88fb832d…`).

## Process and filesystem checks

**First recorded command** (after creating `.devrun/px8/dev/`) was the `/private/tmp` snapshot, taken as four
separate commands (never an `&&` chain), each with its own timestamp line:

| directory | command | result |
| --- | --- | --- |
| `/private/tmp` | `ls -1A /private/tmp > .devrun/px8/dev/snapshot-01-private-tmp.txt` | 534 names, 9911 bytes (non-empty, checked) |
| `/private/tmp/anjir` | `ls -1A /private/tmp/anjir > …snapshot-02-anjir.txt` | present: `s24`, `s29` |
| `/private/tmp/anjir-ctl` | `ls -1A … > …snapshot-03-anjir-ctl.txt` | **absent** |
| `/private/tmp/anjir-runner-501` | `ls -1A … > …snapshot-04-anjir-runner-501.txt` | **absent** |

The absent directories were recorded as `absent` and the later listings still ran.

**Final comparison** (same four listings, `.devrun/px8/dev/snapshot-0*-final.txt`):

* `/private/tmp/anjir` → **identical** (`s24`, `s29`; no new entry, so the unset-TMPDIR fallback never touched the
  real `/private/tmp/anjir`). This is the brief's required evidence that no test exercised the fallback against
  the real platform tmp: every case that reaches it runs the patched copy.
* `/private/tmp/anjir-ctl`, `/private/tmp/anjir-runner-501` → still absent.
* `/private/tmp` itself differs only by names this run did not write, recorded and **not** removed
  (`.devrun/px8/dev/21-snapshot-new-names.txt`):
  * `claude-lsremote-2YQIjl`, `claude-lsremote-QAyCNh`, `claude-lsremote-fhHPVc` — host processes
    (mtime 23:22, during this run but outside any command I issued; I ran no Claude CLI);
  * `zeb_def_ipc_15588`, `zeb_def_ipc_99295` — host IPC sockets, exactly the class the brief names.
  Several initial-only names (e.g. `probe_*.json`, `kenari-*.json`, `tmux-watchdog.*.log`) disappeared; they were
  never mine and I did not remove them. `/private/tmp/px8-d15` (my TMPDIR) is present in both snapshots.

**Process check**: `pgrep -fl px8-d15` returned no lines after the suite, after the loops and after every
mutation run (`.devrun/px8/dev/20-process-check.out` and the final `.devrun/px8/dev/26-final-process-check.out`,
both 0 lines). No fixture process from this run is alive.

A **second** final snapshot was taken after the authoritative mutation re-run
(`.devrun/px8/dev/snapshot-0*-final2.txt`): `/private/tmp/anjir` still exactly `s24`, `s29` (no new entry);
`anjir-ctl` and `anjir-runner-501` still absent; `/private/tmp` gained one further unrelated host socket
`zeb_def_ipc_95456` alongside the five names already recorded, none written by me and none removed.

**No test started a real compiler, `uv`, `sandbox-exec`, `bwrap`, `strace`, the installed `anjir`, `pi`,
`claude`, `codex`, tmux, launchd/systemd or a real terminal, and no test touched the network.** Every shell case
uses the fixture `anjir` wrapper (this checkout's `anjir.py`, this interpreter, an isolated fixture ledger) with
PATH narrowed to that directory plus ordinary shell directories; `HOME` is always a fixture directory. Git
fixtures are local repositories under `self.t`. Every run was wrapped in
`perl -e 'alarm shift; exec @ARGV'` (180 s focused, 900 s suite, 1800 s mutation).

## Loops

Each invocation had its own 180 s alarm and each loop ran as its own command (never under one aggregate timeout):

* `test_containment.py` × 30 → **30/30 OK**, `Ran 18` each (`.devrun/px8/dev/17-loop-containment.out`).
* `test_gate.py` × 30 → **30/30 OK**, `Ran 10` each (`.devrun/px8/dev/18-loop-gate.out`).

The looped content is byte-identical to `65b1461`, and the loop start times (17:50:51Z and 17:57:13Z) are later
than every file's last modification (17:37:52Z `scripts/gate.sh`, 17:48:44Z `tests/test_containment.py`), so the
loops cover the final content. After the loops the only commits are documentation/evidence, proven once with:

```text
$ git diff --stat 65b1461..HEAD -- scripts/containment.sh scripts/gate.sh tests/test_containment.py tests/test_gate.py
(empty)
$ git diff --name-only 65b1461..HEAD | grep -v '^docs/evidence/' | grep -v '^DONE.md'
(no output)
```

so no further loops or suite are required (brief: "commits that touch only `DONE.md` or files under
`docs/evidence/` need no new loops or suite").

## Test results

| run | command | result |
| --- | --- | --- |
| baseline (before any change) | `S` | `Ran 858 tests in 364.370s`, **OK** |
| focused, final content | `U test_containment.py` | `Ran 18`, **OK** |
| focused, final content | `U test_gate.py` | `Ran 10`, **OK** |
| forced `linux` platform (`PYTHONPATH=$TMPDIR/force-linux` with a `sitecustomize.py` setting `sys.platform`, the Fix-14b method) | `U test_containment.py` / `U test_gate.py` | `Ran 18` **OK** / `Ran 10` **OK** |
| inherited `ANJIR_*` (`ANJIR_CLAUDE_COMMAND=/nonexistent/claude`, `ANJIR_DB=$TMPDIR/fake-inherited.db`, `ANJIR_SEAT_RUN=1`) | `U test_containment.py` / `U test_gate.py` | `Ran 18` **OK** / `Ran 10` **OK** |
| frozen items | `python -B scripts/verify_frozen_items.py` | `OK: 15 frozen items byte-identical to e0129c1` |
| full suite, foreground | `S` | `Ran 858 tests in 381.597s`, **OK** |
| full suite, background (`sh -c '… & pid=$!; wait "$pid"'`, SIGINT/SIGQUIT ignored) | `S` | `Ran 858 tests in 385.752s`, **OK** |
| end-to-end: the real new `scripts/gate.sh` on this committed tree | `sh scripts/gate.sh px8 <scratch> HEAD 858` | `containment: pass` / `suite: pass (Ran 858)` / `frozen: pass` / `RESULT: pass`, rc 0 |

**Final test count: 858** (unchanged, as the plan requires for a no-new-method task), **suite OK**.

Required inspection, `rg -n 'OVERRIDE|CONTAINMENT_TMP|BRIEFS_DIR|mtime|find ' scripts/containment.sh
scripts/gate.sh < /dev/null` → **exit 1, no matches**, stdout and stderr empty
(`.devrun/px8/dev/13-rg-inspection.{out,err}`, `docs/evidence/px8/dev-15-mutation/rg-inspection.txt`). No old
containment scan/override implementation remains; the stamp's mtime is solely query behaviour inside
`seat_reports`. The saved script diff is `docs/evidence/px8/dev-15-mutation/scripts-diff.txt` (193 lines,
`git diff -- scripts/containment.sh scripts/gate.sh`).

The forced-`linux` run found one host-dependent assertion of mine, which I fixed: `test_empty_briefs_exits_2`
compared the trailing `warnings` line to a literal Mac `stream-missing` string. It now parses the JSON array and
requires any warning to name the *fixture* home's stream, which holds on both hosts and on both platform seams.

## Writes outside the copy/TMPDIR

**None by me.** Every scratch file, log, socket, fixture home, ledger and the force-linux shim live under
`/private/tmp/px8-d15`; the copy holds the product and evidence changes. The check I ran is the four-directory
snapshot comparison above; it showed no new `/private/tmp/anjir` entry (the fallback's target) and recorded,
without touching, the unrelated host names listed in "Process and filesystem checks".

## VPS commands for the pm (Task 15 "Host: both")

The pm runs these on the VPS as **dev**, in the VPS clone of this branch at `65b1461` (or later docs-only
commits), with `PY` = the brief interpreter, `TMPDIR` = a pm-provisioned absolute directory outside every git
tree whose canonical UTF-8 path including trailing slash is at most 43 bytes, and `ROOT` = the clone root:

```sh
# 0. TMPDIR socket budget precheck (plan "Tasks 7-10" paragraph)
"$PY" -B -c 'import os; p=os.path.realpath(os.environ["TMPDIR"]).rstrip("/")+"/"; assert len(os.fsencode(p)) <= 43, p; print("TMPDIR socket budget OK")' < /dev/null

# 1. focused files, native platform (Linux: /tmp, realpath/symlink semantics differ from the Mac)
"$PY" -B -m unittest discover -s tests -t tests -p test_containment.py < /dev/null
"$PY" -B -m unittest discover -s tests -t tests -p test_gate.py < /dev/null

# 2. inherited ANJIR_* proof (rule 63: the pm gate runs with ANJIR_CLAUDE_COMMAND set)
ANJIR_CLAUDE_COMMAND=/nonexistent/claude ANJIR_DB="$TMPDIR/fake-inherited.db" ANJIR_SEAT_RUN=1 \
  "$PY" -B -m unittest discover -s tests -t tests -p test_containment.py < /dev/null
ANJIR_CLAUDE_COMMAND=/nonexistent/claude ANJIR_DB="$TMPDIR/fake-inherited.db" ANJIR_SEAT_RUN=1 \
  "$PY" -B -m unittest discover -s tests -t tests -p test_gate.py < /dev/null

# 3. frozen items
"$PY" -B scripts/verify_frozen_items.py < /dev/null

# 4. full suite, supported gate python3 and the brief interpreter (expected Ran 858, OK on each)
python3 -B -m unittest discover -s tests -t tests < /dev/null
"$PY" -B -m unittest discover -s tests -t tests < /dev/null

# 5. the pm gate with the pinned master script pair, then the new scripts on a committed-tree clone
sh .devrun/px8/pm-master-gate/gate.sh px8 "$PX8_SCRATCH" HEAD 858 < /dev/null
```

Notes for the pm:

* Do **not** force the platform on the VPS: the native run *is* the Linux case. The Mac forced-`linux` run is
  this report's cross-host evidence; on the VPS, case 2's fallback root is `/tmp/anjir/...` and case 1's caller
  TMPDIR is genuinely outside every git tree.
* `test_g1`'s case-2 subtests patch `gate.sh`'s `uname`-seam block in a copy, so they never write under the real
  `/tmp/anjir`; the VPS comparison should likewise show no new `/tmp/anjir` entry from the focused runs.
* The end-to-end gate in §6 needs a `python3` that can import the suite and a `uv` on PATH; on the VPS those are
  the dev installation's, which is what the pm gate already uses.
* Task 15 is the last Mac step before Task 16; do not start Task 16 from this report.

## Mistakes in this run

1. **Splicing the test files by in-process rewrite silently did not persist twice.** My first two attempts to
   replace whole class blocks in `tests/test_containment.py` printed success but left the file unchanged (I read
   the file back and saw the old class body). I switched to writing the replacement through a script file under
   `$TMPDIR` and then verified by grepping for the new symbols before trusting the result. No commit was made
   from the broken state.
2. **A bulk string replacement corrupted one expected-string literal.** Replacing `seats=N result=pass\n` to fix
   an assertion also stripped a `\n` inside `query_pass_matrix`'s expected zero-seat text, which failed as a
   text mismatch. Fixed by restoring that one literal explicitly and re-running.
3. **Two mutation survivors were my test gaps, not product defects.** `M26-gate-truncate-report` and
   `M26-gate-omit-symlink-resolution` survived the first complete run; both were closed by strengthening the
   named test (and, for the second, by recording the resolved ancestor in the report so the mechanism is
   observable). Recorded in `DISPOSITIONS.md` rather than waved through.
4. **My end-to-end gate harness had three of its own errors before it passed**, all mine and none a product
   defect: a nonexistent `TMPDIR` (case 1 deliberately never creates one), the system `python3` 3.9 (cannot
   import the suite), and a PATH without `uv` (ten `test_release` cases failed). All three attempts and their
   reports are recorded; the final run is `RESULT: pass` with `Ran 858`. I removed the stray
   `.devrun/px8/facts/gate-*.txt` and `.devrun/px8/gate/` from the failed attempts (they are gitignored) and
   kept the passing one.
5. **A `/private/tmp`-scoped `cd` failed once** with "No such file or directory" while the directory existed; the
   following command with the same path succeeded, so I re-ran the intended command rather than treating it as
   state loss. No file was created or removed by that failure.

OK
