# BA review, PX8 spec revision 4, round 4 (delta)

Scope: the delta `b60e866 → 950ec9d` on `docs/specs/2026-10-17-anjir-px8-design.md`, checked against the pm answer `docs/evidence/px8/ba-3-pm-answers.md:5`, the design note `docs/intent/px8.md` (SHA-256 `086c439a…` re-computed in this copy, matches revision 15), the decision log and the author's fact record `.devrun/px8/facts/spec-4/`. Writer/reviewer separation holds: revision 4 author is DeepSeek V4.1 Flash (`950ec9d`, recorded in the brief and the commit message); I am not that model (I state no model name; I read none from a source). The delta is exactly 8 insertions / 3 deletions in the one file (`git diff --numstat`), touching only the header revision line, §12 case 3, AC10, the two new §19 paragraphs and the new §19 table row. `git diff --check` exits 0.

## Round-3 finding

| # | Status | Evidence |
|---|---|---|
| N5 Case-3 detection misses a nonexistent TMPDIR inside a checkout | **Closed** | §12 case 3 (spec line 256) now runs `git -C "<nearest existing ancestor of $TMPDIR>" rev-parse --show-toplevel`, defines the operand operationally (strip trailing separators, walk up until the path exists, resolve with `cd` + `pwd -P`), keeps the pm's "stated equivalent allowed; nothing weaker" wording, and states the consequence: a not-yet-created directory under a checkout is rejected because `git -C` on a nonexistent path fails rc 128 before any repository lookup. This is exactly the pm fix ("resolves the nearest existing ancestor of `$TMPDIR` (after `realpath` of the existing part) and runs the `rev-parse` test there", `docs/evidence/px8/ba-3-pm-answers.md:5`); the pm answer allowed a stated equivalent, so no new decision was needed. AC10 (spec line 317) gains the subtest case inside the existing `test_g1` carrier: a not-yet-created in-tree path (`<worktree>/.devrun/px8/notexist-xyz`) rejected with exit 2 and no clone, including a symlinked existing part (the `realpath` clause of the pm answer), plus the partition-closing case (nonexistent path with outside-tree ancestor stays in case 1 unchanged). I re-ran the probe myself in this copy with git 2.56.0: `git -C <copy>/.devrun/px8/notexist-xyz rev-parse --show-toplevel` → `fatal: cannot change to …`, rc 128; the nearest existing ancestor `<copy>/.devrun/px8` → the copy's toplevel, rc 0 — matching `.devrun/px8/facts/spec-4/probe-ancestor.txt` and confirming the old rule misclassified and the new rule rejects. |

I do not disagree with the pm decision in `ba-3-pm-answers.md`.

## New findings

None.

Checks behind this:

- **No earlier change undone.** The revision-3 case-1/case-2 wording, the `<p>` source rule, the 34 + len(SLICE) ≤ 103 arithmetic and 18-character bound, and the PM Trash-cleanup owner survive verbatim (spec lines 254–258, 260). The only remaining occurrence of the old literal rule `git -C "$TMPDIR" rev-parse` is inside the historical revision-3 §19 row (line 384), which correctly records history and is not a live rule. Revision-2/3 §13/§14/§5/§18 changes are untouched (delta numstat covers only the five hunks listed above).
- **Consistency with the rest of the spec.** R17 and §14 require TMPDIR "outside every git tree"; the ancestor rule classifies the same input space as the intent (a path lies in a work tree iff its nearest existing ancestor does), so it adds no new requirement. The partition is now total: existing path → tested directly; nonexistent path → ancestor test decides case 1 vs case 3, stated explicitly in both §12 and AC10. The rejection message still names the offending (caller-supplied) path, so case 1's "never substitutes its own directory for a valid one" is unbroken. §17's count stays 818 + 40 = 858 (line 331 confirmed) because AC10 adds subtests, not methods; all cited carrier methods exist at the cited lines (`tests/test_gate.py:85,131,145,182,205,238`; `tests/test_containment.py:86,124,212` — all confirmed in the copy).
- **Fact record verified.** `head.txt` (head `dbf5f61` on `px8`, intent hash match — re-verified independently), `probe-ancestor.txt` (re-run, matches), `checks.txt` (placeholder scan, header, counts, old-rule grep, diff checks — spot-confirmed), `commands.md` (accurate description of the above). I re-ran `scripts/traceability.py` on the revision-4 spec read-only: `OK: 20 requirements, 20 criteria`, exit 0, matching `traceability.txt`. `scripts/gate.sh:11,83,95` still show the slice validation and the two `env -i` calls the patch leaves untouched (confirmed).
- **§19 record.** The revision-4 row names §12 and AC10, cites `ba-3-kimi.md` N5, `ba-3-pm-answers.md:5`, `spec-4/probe-ancestor.txt` and `scripts/gate.sh:11,83,95` — all present and correct. Its knock-on statement ("header revision number and this §19 record; no other section, requirement or criterion changed") matches the numstat.

## Could not verify

- I did not run the test suite or any test module, per scope; the gate, sandbox and harness behavior described is future implementation and unverified here.
- The symlinked-ancestor behavior of the future shell walk (`cd` + `pwd -P`) is specified text, not executed; I verified only that the pm answer's `realpath`-of-existing-part requirement is faithfully transcribed.
- The 104-byte `sun_path`, 51-byte suffix and 43-byte area figures are inherited from §14/intent component 8, unchanged this round and not re-measured.
- The author's claimed superpowers SKILL.md reading and the spec-3 record contents were taken as supplied; the revision-4 outputs I re-verified are the ones listed above.
- My own runtime/model identity is not recorded in any source I read; per the brief I state no model name.

OK
