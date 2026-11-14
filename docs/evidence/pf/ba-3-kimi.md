# PF spec BA review (Kimi K3) round 3

Delta check of `docs/specs/2026-10-18-anjir-pf-design.md` revision 2.1 (`ddad2a4`) against revision 2 (`7d1a6bc`),
per the diff `git diff 7d1a6bc ddad2a4 -- docs/specs/2026-10-18-anjir-pf-design.md`. The diff touches five
places: the revision header, the R7 Pi-continuation paragraph, AC11, AC19, and three new revision-table rows.
Checked against my round 2 findings 9-11 and the pm answers (`docs/evidence/pf/ba-2-pm-answers.md`), which I
do not reopen.

## Round 2 findings

9. **Minor — AC19 default-resolution leg not realizable as written. Resolved.**
   AC19 (spec line 148) now states: "separately verify default resolution with ANJIR_DB unset under a fresh
   isolated HOME with no pre-existing `.anjir/state.db`; create database B at `<isolated-HOME>/.anjir/state.db`.
   This default-resolution leg is POSIX-scoped (macOS and the VPS)." This applies the pm answer exactly (fresh
   HOME, B at the default path, POSIX scope). The fixture is now realizable and its isolation is unambiguous.

10. **Minor — AC11 omits continue-switch spellings and `--continue=` rejection. Resolved.**
    AC11 (spec line 134) now requires "valid bound continue using `-c` and `--continue` in separate passing
    cases" and adds refused inputs "mixed-alias repetition (`-c` together with `--continue`), `--continue=VALUE`".
    The alias-dedup requirement of R7 (line 84) is now detectable by the binding test, matching the pm answer.

11. **Minor — pre-PF continuation consequence unstated. Resolved.**
    R7 (line 86) adds: "Known limit (pm BA round 2 finding 11): continuation of a run recorded before PF with
    null `pi_session_dir` refuses in PF v1. PF is fail-closed; those runs are finished or restartable as a fresh
    launch, and no historical identity exception is defined." The pm allowed R7 or §4; placement in R7 next to
    the rule is appropriate. AC11 (line 134) names the valid-continue fixture as "an earlier post-PF row with a
    recorded `pi_session_dir`" and adds "continuation of a pre-PF run with null `pi_session_dir`" as a refusal
    case. Both elements of the pm decision are applied.

## New findings on the 2.1 delta

None. The diff is surgical: the revision-table rows 9-11 (lines 180-182) correctly cite sections (AC19; AC11;
R7+AC11) and evidence files; the header revision bump is consistent; no requirement or criterion IDs change, so
the traceability count (R1-R10, AC1-AC20) stands. The new R7 sentence is consistent with the surrounding
fail-closed grammar and introduces no contradiction or ambiguity.

OK
