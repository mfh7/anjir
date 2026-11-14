# Task 15 recorded choices and plan ambiguities

Task 15 of `docs/plans/2026-10-18-anjir-px8.md` revision 5 (plan line 233), spec
`docs/specs/2026-10-17-anjir-px8-design.md` revision 4, R1/R13/R17, AC1/AC10/AC14, §12 binding.

Every choice below is consistent with the earlier `plan-ambiguities.md` records of this slice
(`docs/evidence/px8/dev-14-mutation/plan-ambiguities.md`, and the same file under `dev-2-mutation/`,
`dev-3-mutation/` … `dev-13-mutation/`): a real product seam is patched only through a *literal* attribute
name, tests never reach a production path, and a host-dependent value is read from the product rather than
copied into the test. Nothing here reopens a decided choice.

## 1. `test_g1` is the carrier for all three §12 TMPDIR cases (chosen, not ambiguous)

AC10 says "Use subtests in existing `TestGate.test_g1_clean_committed_fixture_passes` … including the fallback
path and the 18-character slice bound". I kept every case inside `test_g1` as subtests and added no method, so
`tests/test_gate.py` stays at 10 methods. The cases are named
`1`, `1b`, `2`, `3a`, `3b`, `3c`, `3d`, and `slice-length bound and the explicit-TMPDIR escape`.

## 2. Case 2 must not create `<real platform tmp>/anjir/<p8>/gate-<slice>/` (binding constraint, not a choice)

The brief forbids any test exercising the unset-TMPDIR fallback against the real `/private/tmp` or `/tmp`.
`gate.sh` therefore keeps its platform seam in one byte-exact block:

```sh
case $(uname -s) in
    Darwin) tmp_root=/private/tmp ;;
    *) tmp_root=/tmp ;;
esac
```

`GateCase.gate_copy(tmp_root)` writes a copy of `gate.sh` with exactly that block replaced by
`tmp_root='<fixture root below TMPDIR>'`, plus a copy of `containment.sh` beside it (the gate resolves
`containment.sh` from its own directory), and asserts the copy is byte-identical to the real script outside
that one block. The copy is never committed; it lives under the test's own `self.t`. The snapshot comparison in
`DONE.md` confirms no new `/private/tmp/anjir` entry.

## 3. Fixture `anjir` wrapper: this checkout, this interpreter, one isolated ledger (chosen)

Spec §12 requires delegation to "the installed wrapper on PATH". A unit test must not touch the installed
wrapper or the production database, so every shell case gets its own `bin/anjir`:

```sh
#!/bin/sh
ANJIR_DB='<fixture ledger>' exec '<this interpreter>' -B '<this checkout>/anjir.py' "$@"
```

PATH is narrowed to that directory plus `/usr/bin:/bin:/usr/sbin:/sbin`, so a missing wrapper is a real
`command not found` (asserted: a non-zero, non-1 outcome, never mistaken for a containment failure), and a
double with a chosen exit code proves stream/status preservation. `HOME` is always a fixture directory,
because `_containment_platform()` is `darwin` on this host and `containment_main` then reads
`$HOME/.anjir/runner/mac-stream.ndjson`; pointing `HOME` at the real installation would read production state.

## 4. Backend/host rows come from the product seam, evaluated in a child (chosen, matches Fix 14b)

`GateCase.child_backend()` runs a child interpreter that prints `seat_reports._containment_platform()` and maps
it through `seat_reports.BACKEND_PLATFORM`. The row is seeded from that answer, so the same fixture passes on
Linux (where `mac-seatbelt` rows are correctly wrong-host). No test copies `sys.platform` logic.

## 5. `test_claude_uid_exclusion_in_containment_tmp` is repurposed, not deleted (plan-mandated)

The plan lists this method among the obsolete scan cases to repurpose ("uid exclusion/home/private
tmp/parent/sibling cases→foreign-row and reference independence"). It keeps its name and now asserts that a
**foreign-project row carrying a passing backend and self-test** is excluded by §12's project selection. The
old `$CONTAINMENT_TMP/claude-$(id -u)` exclusion has no replacement because the scan is gone; that is the
substance of the repurposing, and the method name is retained only to keep discovery constant.

## 6. `test_injected_rg_error_exits_2` (repurposed): what "preserved" means now

The old property was "an `rg` failure other than 'no match' exits 2 (no fail-open)". The shell no longer runs
`rg`, so the equivalent property is that a failing delegation target's own status and stderr pass through
unchanged (asserted with a fixture double that exits 2), and that an unresolvable target is non-zero and **not**
1. Keeping the old name avoids a discovery change; the docstring states the new meaning.

## 7. `SCRATCH` in `gate.sh` (spec text, resolved as written)

§12 says SCRATCH "remains a required existing directory for compatible operator invocation but does not
determine grants or query selection". The gate checks `[ -d "$scratch" ]` and otherwise ignores it. `test_g6`
covers the absent directory and a file-in-its-place; the old `ofile_*` override cases are gone with the
override.

## 8. The fifth argument (spec text, resolved as written)

"Delete all fifth-argument override parsing and owner filters; a fifth argument exits 2." The gate's usage check
is `[ "$#" -eq 4 ]`, so four- and five-argument calls both exit 2 with the usage line and write no report.
`test_g10` asserts exactly that and additionally scans the executable lines for any surviving override
vocabulary (`OVERRIDE`, `AWKLIB`, `$5`, `$ofile`, `parse(`).

## 9. Case 3's resolution is recorded in the report (added observable, justified)

`pwd -P` vs `pwd` is equivalent for the *verdict* on this host, because `git -C` resolves symlinks itself (probe
in `DISPOSITIONS.md`). The spec names resolution as the mechanism ("resolves that existing part (`cd` + `pwd
-P` …), so a symlinked ancestor cannot hide a work tree"), so a verdict-only assertion would let the mechanism
be removed. The gate therefore records `tmpdir: caller <TMPDIR> ancestor=<resolved>` and the `3d` subtest
asserts the recorded ancestor is the symlink's real target. This adds a diagnostic line to the saved report; it
does not change any exit code, and the report's containment body is unchanged.

## 10. `umask 077 && mkdir -p` for the fallback (implementation detail, recorded)

The fallback path has three components (`anjir`, `<p8>`, `gate-<slice>`); `mkdir -m 700` sets only the last.
`(umask 077 && mkdir -p "$TMPDIR")` makes every component this creates 0700, and the explicit `chmod 700`
guarantees the leaf even when the directory already existed. `test_g1` case 2 asserts the leaf is 0700.

## 11. `TMPDIR` for the caller cases must be genuinely outside every git tree (test-fixture fact)

`PARENT` is `<checkout>/.devrun/ps`, which is inside the developer work tree, so a `TMPDIR` created there is a
correctly rejected case-3 path. `GateCase.outside(name)` allocates under the brief's `TMPDIR`
(`/private/tmp/px8-d15`), which is outside every git tree, and cleans up per owned root.

## 12. No new methods; two methods repurposed with new names kept (plan-mandated)

`tests/test_containment.py` 18 → 18 and `tests/test_gate.py` 10 → 10 discovered methods. The plan permits
"names may be updated to the new behavior"; I kept every old name to make the identity check trivially
auditable (`methods.txt`). Suite discovery stays 858.

## 13. Class (b), M25/M26 only, no mutmut (plan-mandated)

`scripts/containment.sh` and `scripts/gate.sh` are listed as class (b) in the plan's own table. No class-(a)
module changed in this task, so no mutmut run belongs to it; M25's query-side edits were Task 14's (35/35 killed)
and are not restated. The 23 Task-15 edits are in `DISPOSITIONS.md` and `edits.json`.

## 14. VPS host (brief-mandated stop)

Task 15 is "Host: both". Only the Mac steps are done here; the VPS commands are listed in `DONE.md` for the pm.
The tests themselves are host-independent by construction (platform seam read from the product, forced-Linux
run green), but I do not claim a VPS run.
