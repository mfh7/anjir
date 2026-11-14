# PF spec BA review (Kimi K3) round 2

Review of `docs/specs/2026-10-18-anjir-pf-design.md` revision 2 (author `openai/gpt-6.1-sol`, commit `7d1a6bc`),
delta against revision 1 (`dc2e773`; `git diff dc2e773 7d1a6bc -- docs/specs/2026-10-18-anjir-pf-design.md`,
reviewed in full), against `docs/intent/pf.md` (SHA-256 re-verified in the copy:
`f00400041d4faf9fe38e553777b930d5ea5a43fc73ff87d2e340e2c9b968b37f`, matches), the pm answers
(`docs/evidence/pf/ba-1-pm-answers.md`) and the decision row "PF spec BA round 1" (last row of
`docs/decisions.md`, line ~370 in the copy's log tail). Per §2.19, the delta is far below one third of the spec
(157-line diff, 8 changed sections over a ~188-line document), so this round is delta. The author differs from my
seat, so the same-model bar does not apply.

## Part 1 — round 1 findings

1. **Blocking — pre-PX8 interval has no specified containment sequencing. Resolved.**
   The pm answered: accepted product gap plus an exactly named interim manual procedure (`ba-1-pm-answers.md`,
   finding 1; decision row "PF spec BA round 1"). Revision 2 applies it verbatim: R8 (spec line 90) states "The
   pre-PX8 interval is an accepted product gap (pm answers to BA round 1 finding 1): every launch is decided by
   P1–P3 alone; P4 contributes nothing and a fresh ledger has no post-cutoff rows. AC15 remains the activation
   condition." R10 (line 104) names the interim rule 53 operation word for word (files newer than the run's start
   mark outside the run's own copy/scratch, owner per hit, result recorded in the run's evidence or log) and marks
   it "process, not product evidence: P4 never reads it". §4 (line 154) repeats both gaps under Known limits. The
   interim procedure is a pm decision inside its authority; I do not reopen it. What finding 1 required — the spec
   states the obligation, the operation and its record — is present, and the launch-order consequence (P4
   contributes nothing pre-PX8) is now explicit. Revision table row 1 matches the change.

2. **Blocking — closed Pi argv grammar refuses continuation/session-dir forms. Resolved.**
   The pm chose option (b): admit the minimal forms (`ba-1-pm-answers.md`, finding 2). Revision 2 adds
   `--session-dir` to the Pi value options and `-c`/`--continue` ("one canonical option, not repeatable through
   aliases") to the switches (line 84), softens the resume/continue rejection with "except the explicitly bound Pi
   continuation below" (line 82), and adds a dedicated paragraph (line 86): `--session-dir DIR` must resolve outside
   every git worktree under R4's inspection rules, its resolved path is persisted as `pi_session_dir` in `pf_json`,
   `-c` requires it plus an earlier ended executed Pi row with the same project, slice, seat and exact model and an
   equal recorded `pi_session_dir`; new brief/prompt undergo the same P1/P3 checks; `--session` and selector-based
   `--resume` stay refused. AC11 (line 134) covers all five matrix cases the pm answer named plus in-git directory
   refusal. The delta-round and `upstream_rejected` recovery launches (`docs/process.md` §2.19; decision row
   "Rule for headless runs on kenari", 2026-10-15) are launchable under this grammar. The `pi_session_dir` metadata
   link is declared a technical choice (§4), as the pm answer allowed ("The spec author chooses how the directory is
   linked"). See finding 11 for one residual unverifiable sub-rule inside this resolution.

3. **Blocking — "served ledger" undefined; multi-ledger consequence unstated. Resolved.**
   R6 (line 76) now opens: "The served ledger is the database resolved by the launching anjir: `ANJIR_DB`, else
   `~/.anjir/state.db` (verified `anjirlib/core/db.py:123`)". I verified the code fact in the copy: `db.py:122-123`
   defines `db_path()` returning `os.environ.get("ANJIR_DB", os.path.expanduser("~/.anjir/state.db"))`; the cited
   line 123 is the return line — accurate. The accepted gap is stated with pm attribution ("pm BA round 1 finding
   3"), and new AC19 (line 144) is exactly the acceptance case finding 3 required: two databases A/B, basis present
   only in A refuses when served by B, B's empty history permits `first-of-kind`, an ended unpassed post-cutoff row
   in A blocks A but not B, and the B behavior is documented as the accepted gap. This is the pm's authority
   decision; it is applied without distortion.

4. **Blocking — AC10 fixtures and injection seam undefined. Resolved.**
   AC10 (line 130) is rewritten as the pm decided: fixtures are named precisely (project X with two
   worktrees/copies sharing its root commit; unrelated project Y with a different root commit, no project-file
   identity override); project mismatch (Y's log root) is asserted to precede any log-root/convention error; the
   distinct log-root error uses a log under X's second worktree outside `.devrun/<slice>/`; HEAD comparison is
   stated one way ("compare only `git -C <cwd> rev-parse HEAD` against `--head`, never against log-root HEAD");
   the changed-before-spawn case moved to new AC20 with the named seam `pf_before_spawn_hook`. R7 (line 80) states
   the error precedence and the hook contract (production no-op, cannot authorize or skip validation, revalidation
   after the call). The cited project-identity code fact (`anjirlib/core/sessions.py:164-176`) is verified: lines
   164-166 are the root-commit fallback and 174-176 are `project_id`; the citation is exact enough.

5. **Minor — input vs P1/P3 boundary unclear. Resolved.**
   R2 (line 44) now enumerates input refusals exactly ("missing required flags; repeated flags; empty flag values; a
   brief path that is missing, not a regular file or unreadable; and head/estimate/basis values malformed under the
   grammars below"), states "Empty refers to a flag value, not file length: an empty readable brief is evaluated by
   P1/P3", and assigns UTF-8/content to P1 and binding to P3/P2. AC1 (line 110) tests the input side including
   directory/unreadable brief paths; AC5 (line 116) asserts the empty-readable-brief and UTF-8 split. The division
   matches between requirements and criteria.

6. **Minor — Z.ai `used`/`limit` fields stated as decided contract. Resolved.**
   R5 (line 72) now says: "The Z.ai `used`/`limit` integer field names are a contract assumption pending AC16,
   supported by the unmerged quota-lib plan, not established by the binding decision row's `used_pct`/`remaining_rp`
   framing. If the real reader differs, refuse with `P2: unreadable capacity` (code `reading`, exit 2 ...), never
   silently adapt or accept." AC16 still reconciles against the real reader, and revision 2's AC16 text says "No
   real-output pass is claimed in revision 2." This is exactly the marking the finding required.

7. **Minor — capacity reader invocation environment under-specified. Resolved.**
   R5 (line 68) now specifies: "The reader receives the same scrubbed environment as the child (the recorder's
   endpoint-variable scrub applied), with HOME kept, then CLAUDE_CONFIG_DIR removed for account a or set for b as
   above, and CAPACITY_SECTIONS set by PF." AC8 (line 122) adds "child HOME retained, a scrubbed endpoint variable
   absent" to the capture list. The eleven-variable scrub it references is the one documented in
   `docs/process.md` §2.11 (line 82). Matches the pm answer.

8. **Minor — token spelling in the P1 message. Resolved.**
   R4 (line 60) adds "`<token>` uses the canonical listed spelling, not the matched text (lower-case listed spelling
   for case-insensitive reference phrases)"; AC5 (line 116) asserts it with upper-case `STILL APPLY` → token
   `still apply`. Matches the pm answer.

All eight round 1 findings are applied in the spec as the pm answers require; none of the applications distorts a
pm decision, and the two accepted gaps (findings 1, 3) are pm-authority decisions I do not reopen.

## Part 2 — new findings on the revision 2 delta

9. **Minor — AC19's "default resolution under isolated HOME" test is not realizable as written without
   un-named machinery.**

   Spec location: §3 AC19 (line 144): "Resolve A via ANJIR_DB and separately verify default resolution under
   isolated HOME."

   Evidence: the served-ledger rule AC19 tests is `ANJIR_DB`, else `~/.anjir/state.db`
   (`anjirlib/core/db.py:122-123`, verified). `os.path.expanduser("~")` resolves from `HOME` on POSIX but from
   `USERPROFILE`/`HOMEDRIVE`/`HOMEPATH` on Windows; the AC preamble does not restrict the suite to POSIX, and AC18
   requires the whole suite to pass on "the implementation tree" (which the evidence record runs on macOS and the
   VPS — both POSIX, so likely fine in practice). The real gap is elsewhere: to "verify default resolution", the
   test must prove PF's basis/P4 reads landed in `<isolated-HOME>/.anjir/state.db` and not in A, i.e. it must
   create a database at the default path and distinguish reads between it and A. AC19 never says to create B at
   that path; read literally, "B's empty history permits first-of-kind" then describes an empty *default* database
   the test has not been told to provision, and "never consult the main/live ledger" requires a home directory that
   provably has no pre-existing `state.db` — satisfied only if the isolated HOME is fresh, which is also unstated.

   Why minor, not blocking: every fix is obvious to a plan author (fresh isolated HOME; create B at
   `<HOME>/.anjir/state.db`; POSIX-only fixture note), the tested behavior itself is fully defined by R6, and the
   finding does not change any launch decision. But as written a verifier can legitimately implement the AC19
   isolation differently and still claim compliance.

   After the fix: AC19 (or the AC preamble) states the default-resolution case uses a fresh isolated `HOME`, that
   database B is created at `<isolated-HOME>/.anjir/state.db`, and that the default-resolution leg is POSIX-scoped
   or expanduser-agnostic.

10. **Minor — AC11's argv matrix omits a case its own requirement makes load-bearing: `-c`/`--continue`
    spelled the other way, and the `--continue=`-form rejection.**

    Spec location: §2.3 R7 (line 84: "`-c`/`--continue` (one canonical option, not repeatable through aliases)")
    and §3 AC11 (line 134).

    Evidence: the model option's matrix explicitly covers all spellings ("exactly-one model long/equals/Codex-short
    spellings", AC11), and R7's duplicate/alias rule for the continue switch is new normative text in revision 2:
    "duplicate options ... refuse" covers `--continue --continue` and `-c -c`, but the "not repeatable through
    aliases" clause exists precisely to refuse `-c` together with `--continue`, and AC11's added continuation list
    (fresh with `--session-dir`, valid bound continue, continue without `--session-dir`, another seat's/model's
    directory, in-git directory) never exercises the alias-mixed repetition, nor either spelling of the switch in
    the valid-continue case. An implementation that deduplicates only identical spellings would pass every listed
    AC11 case while violating the requirement. Similarly `--continue=something` is a value option spelling applied
    to a switch — refused by the grammar's "Value options support `--name=value`" scoping, but untested.

    Why minor: the requirement text is unambiguous; only the binding test list under-covers it, so the defect is
    detectability, not behavior.

    After the fix: AC11's continuation cases name the switch spelling(s) used in the valid case and add the
    mixed-alias repetition (`-c` + `--continue`) and `--continue=VALUE` as refused inputs.

11. **Minor — the bound-continuation rule has no defined behavior for the pre-PF historical rows it is most
    likely to meet first.**

    Spec location: §2.3 R7 (line 86): "-c`/`--continue` requires ... an earlier ended executed Pi row in the
    served ledger with the same project, slice, seat and exact model and an equal recorded `pi_session_dir`";
    "This metadata link is a technical choice, not a claim that historical rows contain it."

    Evidence: `pi_session_dir` exists only in `pf_json`, a column R3 adds with PF; every executed Pi row recorded
    before PF merges (the rows that established the continuation practice cited in round 1 finding 2 —
    `docs/reviews/so-retro.md:204`, `docs/decisions.md:286`) has null metadata. The spec says honestly that it does
    not claim historical rows contain the value, but it never states the consequence: a `-c` launch continuing any
    pre-PF Pi run refuses, because no earlier row can have an equal recorded `pi_session_dir`. The practice the pm
    answer found 2 decision was meant to preserve (the 2026-10-15 kenari `-c` recovery rule;
    `docs/evidence/pf/ba-1-pm-answers.md` finding 2) is recoverable only for runs recorded after PF ships. Nothing
    in §4's Known limits names this; AC11's "valid bound continue" case implicitly requires the fixture's earlier
    row to carry `pi_session_dir`, which is only possible for a post-PF row, but the AC does not say so.

    Why minor: the refusal behavior is derivable from the text (null ≠ equal → refuse; fail-closed is PF's default
    posture everywhere), so no launch behavior is ambiguous; what is missing is the spec's acknowledgment that
    continuation of pre-PF runs is refused in PF v1, which is a product consequence the pm should see stated, and a
    one-line AC11 fixture clarification. I do not treat this as a reopened pm decision: the pm answer chose the
    mechanism class ("linked through persisted PF metadata") and this is its unavoidable edge, but the spec's own
    standard (§1: "Persisted diagnostics must be sufficient"; §4 lists accepted limits explicitly) is to name such
    edges.

    After the fix: R7 or §4 states that `-c` continuation of runs recorded before PF (null `pi_session_dir`)
    refuses in PF v1, and AC11 names the earlier row in its valid-continue case as a post-PF row with recorded
    `pi_session_dir`.

## What I could not verify

- `.devrun/pf/facts/spec-2/code-facts.txt` and `spec-2/traceability.txt` (cited in R6, R7 and §6): `.devrun/` is
  untracked and absent from this copy. I re-verified the underlying facts directly instead:
  `anjirlib/core/db.py:122-123` (`ANJIR_DB` else `~/.anjir/state.db` — matches R6) and
  `anjirlib/core/sessions.py:139-176` (project id: tracked project file, main-worktree fallback, root-commit sha —
  matches R7's fixture premise). Both check out.
- The revision 2 traceability claim (`OK: 10 requirements, 20 criteria`, §6): running `scripts/traceability.py`
  is a command execution over the tree, which the brief's no-test spirit excludes; instead I inventoried the
  document: R1–R10 (10 requirements) and AC1–AC17 plus AC18, AC19, AC20 (20 criteria, all present, no duplicates or
  gaps in numbering beyond the intentional insertion of AC19/AC20 out of order in §3 — AC20 appears between AC10
  and AC11, AC19 between AC17 and AC18; ordering is cosmetic, IDs are unique and each names its requirements).
  Plausible as stated.
- The quota-lib document (`.devrun/pf/facts/capacity/2026-10-18-quota-lib-design.md` §4–5, §8–9) behind the Z.ai
  `used`/`limit` assumption and the `chatgpt` alias: absent from this copy. Revision 2 now correctly labels these
  as assumptions pending AC16 rather than contract, so the unverifiability no longer hides a normative claim.
- PX8 merged code: still absent from this copy; A1–A5 remain honestly labeled integration assumptions with AC15 as
  the gate. Nothing new to check in the delta.
- The pm answer's premise for finding 2 ("Pi runs carry `--session-dir`"): the launchers themselves are not in
  this copy; the recorded evidence cited in round 1 (`docs/reviews/so-retro.md:204`, `docs/decisions.md:286`, the
  anjir-pi d0 report) stands unchanged and revision 2 is consistent with it.
- `docs/templates/seat-brief.md` and `docs/process.md` updates that R10 mandates: correctly not present in this
  revision — they are implementation-phase deliverables checked by AC17, not spec content.
- My own model identity: the heading names Kimi K3 from the brief and the intent's seat table; this round I also
  read `PI_MODEL=kimi-k3`, `PI_PROVIDER=kenari` from my own session environment, consistent with
  `kenari/kimi-k3`.

OK
