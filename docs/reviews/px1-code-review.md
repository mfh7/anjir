# PX1 code review (Opus, claude-opus-5-5)

## Round 1 (2026-09-30 11:19-11:24 WIB, copy `cr-px1-1`, range `b54a3fd..5189fec`): OK with findings

OK

Verdict: the PX1 delivered tree is correct and in scope. The verifiers are weaker than the plan claims in four places. I confirmed each gap with an in-memory mutant that still exits 0. I found no content defect, so nothing blocks.

**Checked directly**
- **Task 1:** `docs/process.md` matches spec §2.1–§2.7 byte for byte, ending before the work-list heading.
- **Task 2:** templates have the exact titles, headings, pointers, Scope value lines and Required-checks lines.
- **Task 3:** roster pointers match spec §3. Every named baseline sentence is gone and persona text is kept.
- **Task 4:** PX1–PX3 Origin cells hold exactly the §5 pointers plus their assigned dispositions. Non-Origin cells are unchanged.
- **Roadmap history:** the roadmap diff is one hunk. Non-PX Origins are extended, not rewritten.
- **AD1:** corrected per decision row 14 and foundation §4 lines 243–244. `(Fabian 1, Luna 5.)` is kept.
- **Scope:** `b54a3fd..HEAD` touches only docs, templates and `roster.example.toml`. No product, test or script changes.
- **Rule-once:** no rule text is copied outside `docs/process.md`.
- **Gates:** all four verifiers exit 0 and `git diff --check` exits 0. I did not rerun the 546-test suite; its runs would write outside the detached copy. I rely on the PM evidence for it.

**Findings**

1. **major — `verify/task3.py:74-78`:** the absence check works on whole baseline sentences, not on the clauses the plan names.
   - **Evidence:** the two QA items are clauses inside longer sentences ("…not style preferences: when you review…", "You block only…; a reply that starts with `blocking:`…"). The verifier looks for the whole old sentence. I restored only the named clause "a reply that starts with `blocking: <reason>` opens a block…" into the QA profile, and the verifier printed `MUTANT PASSED (exit 0)`.
   - **Why it matters:** the plan's "restore one named sentence" mutation only fails because it restores the whole sentence.
   - **Fix:** check each plan-named clause string for absence.

2. **major — `verify/task4.py:103-106`:** the PX1–PX3 check only asserts that the pointer terms appear in order. It does not assert "exactly these pointers and nothing else" (plan Task 4, spec §5).
   - **Evidence:** I added "Full spec; starts after PX2 merges; must land before F12" to the PX3 Origin, and the verifier passed.
   - **Current tree:** I checked the rows by reading them, and they are correct.
   - **Fix:** remove the expected pointer and disposition text, then require the remainder to be only separators.

3. **minor — `verify/task4.py:156-160`:** the AD1 check only looks for the new wording. It does not check that the old wording is gone, or that `(Fabian 1, Luna 5.)` is still there.
   - **Evidence:** a foundation file with the old `Not core: …roster TOML parsing, envelope text.` line and without `(Fabian 1, Luna 5.)` passed.
   - **Fix:** assert that `roster TOML parsing, envelope text.` is absent from the `Not core:` line and that `(Fabian 1, Luna 5.)` is present.

4. **minor — `verify/task4.py:63`:** the baseline comparator lists `"FA —"` as a touched row, but no plan task touches the FA row. It also compares only `| [` table rows, not the rest of the roadmap.
   - **Evidence:** I appended text to the FA Origin, and the verifier passed. I confirmed by hand from the diff that nothing outside the table changed.
   - **Fix:** drop `"FA —"` from the permitted rows. Diff the roadmap text outside the table against `b54a3fd`.

5. **minor — `docs/roadmap.md` FA backlog item 3:** the item lists "Terra measurement". The work list gives that item to the F12/F13 rows, which already have it. Only cheap pilot and PM fitness belong in the FA backlog.
   - **Evidence:** spec §2.7 last row; decision row 81.
   - **Also:** items 1–3 repeat the work-list disposition wording ("in the decision-recorded principal and write-authority order", "for user review after F13 and the cheaper-PM-model trigger"). They do not say which trigger belongs to which item.
   - **Fix:** remove "Terra measurement" from item 3. Split it into "cheap pilot — trigger: user review after F13" and "PM fitness — trigger: a cheaper model is considered for the pm seat".

6. **minor — commit subjects:** the PM commit subjects differ from the plan's expected subjects for Tasks 2–4. For example, the plan says `add PX1 pointer templates` and the commit is `add PX1 pointer-only templates`.
   - **Why it matters:** §2.4 progress records store the expected subject, so they will not match.
   - **Fix:** use the plan subjects from now on, or note the difference in the retro evidence.

7. **minor — `verify/task1.py:13-23`:** text before `### 2.1` in `docs/process.md` is never compared, so copied content placed there would go unnoticed. The current tree has none.
   - **Fix:** require the target to start with `### 2.1`.

## Round 2 (2026-09-30 11:27-11:30 WIB, copy `cr-px1-2`, fix `29b0ead`): OK

Re-review done. Verdict below.

OK

**Finding 5: resolved.**
- `29b0ead` changes one hunk in `docs/roadmap.md:84-85`. Old item 3 is split into two items:
  - item 3: cheap pilot, trigger "user review after F13"
  - item 4: PM fitness, trigger "cheaper model considered for the pm seat"
- "Terra measurement" is gone from the FA backlog. It still stands in the F12/F13 Origin cells ("Terra fix-routing rule measured by PX3 seat-run metrics…"). That matches spec §2.7 line 82.
- Each trigger now matches decision row 81 ("Carry-over owners set by the user"). The quoted decision title exists verbatim in `docs/decisions.md:81`.

**Fix commit: no new defect.**
- `git diff --check` is clean.
- Nothing outside the FA backlog changed.
- The list stays numbered under **FA backlog (ordered)**, directly below the ledger table, as spec line 96 requires.
- Nit, not a finding: item 4 says "trigger" twice ("the cheaper-PM-model trigger, a cheaper model considered…"). The meaning is clear.

**PM disposition of the other findings: accepted.**
- **1–4 and 7 (verifier weakness):** accepted. The verifiers are transient evidence and are not shipped. My round-1 review checked the delivered tree directly and found no content defect. The fix belongs in PX2: shipped check tools with their own mutation tests. Condition: PX2's spec or plan must carry this lesson explicitly, not just in the decision row.
- **6 (commit subjects):** accepted as retro-only. The subjects differ in wording, not in scope. Future §2.4 progress records must use the plan's exact subjects.
- **No QA rerun:** accepted. The change touches only the roadmap and does not change any product contract.

I could not rerun the verifiers. `.devrun/px1/verify/` is not in this detached copy, so every check above is from reading the diff, the spec and the decisions.
