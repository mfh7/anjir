# PF spec BA review (Kimi K3) round 1

Review of `docs/specs/2026-10-18-anjir-pf-design.md` revision 1 (author `openai/gpt-6.1-sol`, commit `dc2e773`)
against `docs/intent/pf.md` revision 8 (SHA-256 verified in the copy:
`f00400041d4faf9fe38e553777b930d5ea5a43fc73ff87d2e340e2c9b968b37f`, matches the header), the PF and capacity rows of
`docs/decisions.md` (lines 358-368; 368 is the binding capacity row), design reviews 1-8 and the rule review under
`docs/evidence/pf/`, the supplied PX8 spec (`git show origin/px8:docs/specs/2026-10-17-anjir-px8-design.md`,
revision 4), and the current code named in the spec's evidence section. Review boundary: the four approved
launch-mistake classes, honest-mistake model, no new user decisions invented by me.

## Findings

1. **Blocking — the pre-PX8 phase ships with no containment sequencing at all, so PF v1 as specified does not stop the mistake the user opened PF over, and nothing in the record covers that interval.**

   **Spec location:** §2.4 R8 (line 90: "Ship the P4 interface inactive until PX8 integration"), §2.5 R10 (line 104:
   "Before PX8, manual containment-between-runs remains mandatory (rule 53)").

   **Evidence:** The user's trigger is the repeated skipped-containment mistake: `docs/intent/pf.md` Sources (rule 53
   repeats 52) and The user's words 15:47 WIB ("Anda terlalu banyak mengulang kesalahan, perbaiki!"), and the approved
   16:55 pm answer names "an ended run of the slice without a containment check" as one of the four refused classes.
   The decision row that is the authority for P4 (`docs/decisions.md:364`, revision 6) says: "P4 (containment between
   runs) ships with PF but is active only after PX8 merges, reading PX8 enforcement for the named run id (the old
   scanner cannot attribute writers; rule 31 forbids overrides)". The only rule 53 text available to the PF slice is
   on branch `px8` (the `pf` copy's `docs/process.md` §2.22 ends at rule 34, verified in this copy); that rule's
   operation is the old mtime scanner of `scripts/containment.sh:1-16` (as cited in this copy's PX8 spec evidence
   section), whose results P4 itself was forbidden to accept (design review 5, finding 1: an owner-agnostic scanner
   pass does not establish containment; `docs/evidence/pf/design-review-5-sol.md`). The spec does not state how the
   pm satisfies rule 53 during the PF-implements-but-PX8-open window, nor what evidence of it is recorded. The spec
   also does not state the obvious launch-order consequence: with P4 `inactive`, a fresh slice ledger has no post-cutoff
   rows, so P4 contributes nothing to any launch until PX8 merges and at least one run has ended — every pre-PX8
   launch decision is made by P1-P3 alone.

   Why blocking: the team would implement and merge PF believing the four approved mistake classes are guarded while
   the class that caused PF's creation (53 repeats 52 repeats 20/29 on 2026-10-18) remains unguarded by the product
   for the entire interval until PX8 merges — with no decided manual mechanism the pm can actually follow, since the
   only recorded scanner is the one the same decision row rejected as evidence. This is a product gap the pm must
   resolve (e.g. state the exact interim manual procedure and its record, or move P4 activation authority), not
   something I may answer.

   **After the fix:** the spec states, for the pre-PX8 interval, the exact containment sequencing obligation and the
   concrete operation/record that satisfies it (approved by the pm through the decisions log), or explicitly defers
   P4's absence to the pm as an open question for the user. AC15's gate must remain the activation condition.

2. **Blocking — the closed Pi argv grammar forbids the continuation and session-directory forms the seat process actually uses, and the spec never says whether those launches are refused or out of scope.**

   **Spec location:** §2.3 R7 argv grammar (lines 82-84): allowed Pi options are only `--provider`, `--mode`,
   `--thinking`, `--tools`, `--exclude-tools`, `--extension`/`-e` plus the `--no-*` switches; "unknown options refuse";
   "Reject resume/continue/session-selection modes which can load independent task input".

   **Evidence:** `docs/process.md` §2.19 (this copy, lines 199-206) makes second-and-later delta review rounds the
   norm, and the 2026-10-15 decision row (`docs/decisions.md`, "Rule for headless runs on kenari") makes a `-c`
   resume after a `400 upstream_rejected` standard recovery. SO/PI1 evidence shows the real seat argv carries
   `--session-dir <dir>` and round-N `-c`: `docs/reviews/so-retro.md:204` (`pi -p --mode json`, own `--session-dir`,
   round N via `-c`), `docs/decisions.md:286` (same for shadows). `docs/anjir-pi-reference/anjir-pi/docs/evidence/d0/PM-CHEAP-MODEL-ROUTING-CONSULT-REPORT.md:26`
   documents `pi -p --mode json --session-dir <dir> --model <id> "<prompt>" < /dev/null` "used for all SO runs".
   PX8 revision 4 supports this natively (`--resume-run ID` "only for Pi continuation", its §4). None of
   `--session-dir`, `--session`, `-c`/`--continue`, `--list-models`-style modes appears in the PF grammar, so under
   R7 every continuation launch and every session-directory launch refuses. The spec names no migration or scope
   statement for this — it only says the grammar "serves existing headless seats" (line 84), which is contradicted by
   the recorded launches above.

   Why blocking: as written, PF refuses a large class of correct, currently required launches (delta review rounds,
   resume recovery) with no decided alternative; the plan author would either widen the grammar ad hoc (deciding
   product scope) or PF would make the established review process unlaunchable. Whether PF v1 forbids continuation
   seats outright, or admits a defined continuation form, is a pm/product question.

   **After the fix:** the spec either (a) states explicitly that continuation/session-dir seat launches are refused in
   PF v1 with the process consequence recorded (pm decision), or (b) adds the minimal grammar/identity rules for them
   (e.g. how a continued run's brief/input is checked). AC11's argv matrix must cover the decided forms.

3. **Blocking — "the served ledger" is undefined for the pre-PX8 phase, and the multi-ledger consequence (P2 basis and P4 history silently scoped to whichever database `ANJIR_DB` names) is unstated.**

   **Spec location:** §2.2 R6 (line 76: "must exist in the served ledger"; "this project's ledger"), §2.4 R8/R9
   (lines 92, 96: "this project and slice"; "resolve the named row in the served database and current project").

   **Evidence:** The current recorder resolves the database from `ANJIR_DB` with a default of `~/.anjir/state.db`
   (`anjirlib/core/db.py:117-119`). The recorded team practice deliberately uses isolated databases for QA:
   `docs/decisions.md` PI1 hands-on QA row (2026-10-16, "isolated `ANJIR_DB`") and PI2 QA row (2026-10-17, "isolated
   `ANJIR_DB` in the scratchpad"). The intent note's P4 says "of this slice and project" without naming a ledger;
   design review 6 answered the basis question with "an ended executed same-model row" in history — history that lives
   in the main ledger. Under the spec's wording, a QA run launched against an isolated database finds no rows: R6's
   `--basis RUN_ID` refuses (row absent) and `first-of-kind` *passes vacuously* in an empty ledger; after PX8
   activation R8 sees no history at all, so an ended unpassed run recorded in the main ledger does not block a launch
   served by a second database. The spec neither defines which ledger is authoritative for P2/P4 nor forbids
   multi-database launches; AC13/AC14 test isolated databases but never the cross-ledger case.

   Why blocking: P2's basis and P4's sequencing are the two checks whose value is the *history*; silently evaluating
   them against an arbitrary per-launch database defeats both in exactly the QA/parallel configurations the team
   uses. The acceptance behavior is ambiguous: the same launch passes or fails depending on an input the spec never
   names as an input.

   **After the fix:** the spec defines the authoritative ledger for P2/P4 (one database per project; how it is
   resolved; behavior when the served database is not that one — refusal or an explicit accepted gap with pm
   authority), and adds an acceptance case for a launch whose `ANJIR_DB` differs from the project's main ledger.

4. **Blocking — AC10 promises fixtures and re-read behavior that the spec's own requirements cannot deliver, making P3 acceptance unverifiable as written.**

   **Spec location:** §3 AC10 (line 130): "use two worktrees/copy fixtures with matching project and log-root
   convention. Test ... wrong slice/project/log root, current-cwd vs log-root HEAD and 7/40-character uppercase
   prefixes."

   **Evidence:** R7 (line 80) derives the slice worktree only from the `--log` path, requires it to be a git worktree
   root *of the same project as cwd*, and requires the observed `git -C <cwd> rev-parse HEAD` to match `--head`. The
   project of a plain detached copy is the copy's own root commit (`anjirlib/core/sessions.py:139-176` computes
   `project_id` from the cwd tree — cited in the PX8 spec §1 as the identity function). Two fixtures built by copying
   one tree share its root commit, so "same project" holds only because they are copies of one project — AC10's
   "wrong project" case requires a *second unrelated* fixture project (different root commit), which the sentence does
   not say to build. More importantly, "wrong log root" is impossible to reach as a distinct failure when the log is
   under another project's tree, because project mismatch fires first; and "current-cwd vs log-root HEAD" asserts a
   behavior R7 defines only one way (actual cwd HEAD compared to `--head`), so the test name invites asserting an
   unstated comparison against the log-root HEAD. Separately, AC10 requires "Inject brief/HEAD changes before spawn
   and assert changed refusal": a unit test of the P3 module can re-invoke the check, but the normative R7 behavior is
   a re-read *inside one launch* at a point the test cannot insert itself into without the test defining a hook the
   spec does not name; AC10 does not say how the change is injected (no seam is specified anywhere in R7/R10 for it).

   Why blocking: a verifier written from AC10 must invent the missing fixtures and an injection seam, and can
   legitimately assert a HEAD comparison the requirement does not define; the criterion cannot be applied as written.
   This is exactly the kind of ambiguous acceptance behavior this review exists to catch.

   **After the fix:** AC10 names its fixtures precisely (two unrelated projects; the copy that shares project identity
   with the slice worktree; which HEAD is compared where), the changed-before-spawn case either names the
   implementation seam it uses or is moved to a recorder-level test that controls the re-read point, and R7 states the
   precedence of project mismatch vs. log-root mismatch errors.

5. **Minor — R2's input-refusal persistence conflicts with the base launch identity it depends on: the `--brief` file is part of P1/P3's checks, yet a missing/unreadable/malformed brief is required to be a *recorded* input refusal that P1/P3 need to evaluate.**

   **Spec location:** §2 R2 (line 44) and the normative order (line 46).

   **Evidence:** R2: "`FILE` resolves against cwd to an absolute regular readable file" as an input-format rule, and
   "Missing, repeated, empty or malformed PF inputs produce a recorded PF input refusal". But the same brief file is
   the object of P1's UTF-8/line scan and P3's byte-equality snapshot; the order paragraph then says "do not
   text-scan an unreadable brief" and to record the dependent checks as `not_evaluated`. So one and the same defect
   (brief path is a directory / does not exist) is simultaneously an `input` failure that produces a refusal row and
   the reason P1/P3 are `not_evaluated` — that part is coherent — but R2 never says *which* brief defects are input
   errors (not a regular file, unreadable) versus P1 failures (`encoding`, line 60), and P1 says invalid UTF-8 refuses
   as P1 while an unreadable file would already have refused as input. The boundary "readable regular file" (input)
   vs. "invalid UTF-8" (P1) is only inferable by combining two sections; an implementer can also reasonably read
   "empty" in "Missing, repeated, empty or malformed" as covering an empty *file*, refusing a legitimate empty-ish
   brief as input instead of evaluating it. AC1 tests "missing/repeated/malformed new flag" without fixing this
   boundary either.

   **After the fix:** one section (R2) enumerates exactly which brief/head/estimate/basis defects are input refusals
   and which belong to P1/P2/P3, and AC1/AC5 divide the cases the same way.

6. **Minor — the Z.ai `pct` unit rule presumes a used-percentage field the contracted schema does not establish for that lane.**

   **Spec location:** §2.2 R5 (line 72: "Z.ai used/limit must be integers ... derive used percentage as
   100×used/limit"; line 74: "Require `pct` for Claude/OpenAI/Z.ai") and the prerequisite schema in
   `docs/intent/pf.md` ("per lane window ... `used_pct` or `remaining_rp`").

   **Evidence:** The decided machine schema (intent Prerequisite; decision row `docs/decisions.md:368`) defines per
   window `used_pct` *or* `remaining_rp`; it does not name `used`/`limit` integer fields for Z.ai. R5 derives a
   percentage from fields whose only stated source is "quota-lib §4–5, §9" — a supplied document the spec itself
   labels secondary ("The proposal document is historical input; final design and the decision row supersede it",
   line 28) and whose text is not in this copy (`.devrun/` is untracked; not present). The binding row overrides only
   "its conflicting older rollout-expiry example in §7" (line 74); whether quota-lib's Z.ai window fields survive as
   contract is exactly the kind of thing AC16 is there to verify, but R5 states them as decided parser requirements.
   AC16 covers the reconciliation, so this is minor — but the normative text should mark the used/limit field names
   as contract-assumption pending AC16, as it already does for the `codex`/`chatgpt` alias.

   **After the fix:** R5 states which parts of the Z.ai line format come from the binding decision row and which are
   assumptions to be confirmed by AC16, with refusal behavior defined for a real reader that differs.

7. **Minor — R5's capacity-reader invocation environment is under-specified for the account it must preserve, and AC8's assertion list does not close it.**

   **Spec location:** §2.2 R5 (line 66: "unset is account `a`"; "When invoking capacity for `a`, remove
   CLAUDE_CONFIG_DIR entirely"; line 68: "`CAPACITY_SECTIONS` set by PF to exactly `claude`...; ignore an inherited
   section filter"; "Preserve the child account context, not a live pm profile") and AC8 (line 122).

   **Evidence:** The decision row (`docs/decisions.md:368`, point 2) bases account selection on probes where
   `CLAUDE_CONFIG_DIR` unset gives account `a` and the explicitly set path fails; the same row's Claude lane is read
   through `claude -p` (`scripts/capacity.sh:10-15` in this copy). The reader inherits more than CLAUDE_CONFIG_DIR:
   the pm's own `HOME` and whatever endpoint variables the eleven-variable scrub targets (`seat_recorder.py:16`).
   R5 says to remove/set CLAUDE_CONFIG_DIR for the reader invocation but says nothing about the rest of the reader's
   environment; "Preserve the child account context, not a live pm profile" does not determine whether the reader
   gets the pm's HOME (needed to find the account's config at all) or a scrubbed environment. AC8 asserts
   CAPACITY_SECTIONS, stdin, and the config-dir handling, but not the reader's HOME/endpoint environment. The intent
   is discoverable (child account context), so this is minor, but the acceptance list should pin it.

   **After the fix:** R5 or AC8 states the reader invocation's environment precisely (which of pm environment, child
   environment, or an explicit minimal set it receives, beyond CLAUDE_CONFIG_DIR and CAPACITY_SECTIONS).

8. **Minor — the P1 brief-token message and AC5 do not state which token spelling appears in `P1: brief line <n> contains forbidden token <token>` when the match is case-insensitive.**

   **Spec location:** §2.1 R4 (line 60).

   **Evidence:** The reference list is matched case-insensitively ("any case-insensitive substring `still apply`,
   ..."), so a brief containing "STILL APPLY" matches; the message interpolates `<token>` without saying whether it
   is the listed spelling or the matched text. Diagnostics are required to be "sufficient to correct the launch"
   (line 52); either choice is correctable, but AC5 must assert one. Trivially fixable, not implementation-blocking.

   **After the fix:** R4 names the interpolation rule (canonical listed token or matched substring) and AC5 asserts it.

## What I could not verify

- The actual `capacity.sh --machine` output/schema and its account behavior: it does not exist in this copy
  (`scripts/capacity.sh:10-35,64-86` implements only the human modes) and the brief forbids running it. P2's parser
  contract rests on `docs/decisions.md:368` plus the supplied quota-lib document (`.devrun/pf/facts/capacity/...`),
  which is not in this copy (untracked, absent), so its §4-5/§8-9 content — including the Z.ai window fields and the
  `chatgpt` lane spelling — could not be re-read.
- PX8 merged behavior: PX8 is not in this copy (the spec's A1-A5 state this honestly); I read revision 4 from
  `origin/px8` instead. Notable against the spec's assumptions: PX8's `run` payload (its §3) carries no
  `estimate`/`basis`/`head` fields, its refusal rows use `kind=refusal` where PF R3 uses `refusal` for old-row
  default `executed` — consistent naming, compatible — and its harness set includes `opencode`, which PF refuses.
  AC15 correctly defers verification; nothing further checkable now.
- The author's fact records (`.devrun/pf/facts/spec-1/`, the superpowers copy, the replay file
  `.devrun/pf/facts/replay-c1-rev3.txt`, the traceability output): all untracked and absent from this copy. I instead
  re-verified the cited code lines directly: `anjirlib/cli/main.py:449-455,556-561` (seat-run options/dispatch — the
  four PF flags absent, confirmed), `anjirlib/core/seat_recorder.py:61-96,121-153,156-159,185,203`,
  `anjirlib/core/seat_runs.py:33-59,105-124,155-219`, `anjirlib/core/db.py:96-101,114-117`,
  `scripts/capacity.sh:10-35,64-86`, `docs/templates/seat-brief.md:3-24` — all match the spec's claims. One claim is
  imprecise: "finish is called at `:203`" — the `finish` call is at line 203-205 inside the `try`; fine.
- The author's baseline-suite timeout claim and the traceability `OK: 10 requirements, 18 criteria`: not reproducible
  here (suite run forbidden; `scripts/traceability.py` would only count, and its run is a command over the spec that
  I did not execute per the brief's no-test spirit — I treat the 10 R / 18 AC inventory as plausible from the visible
  document structure: R1-R10 and AC1-AC18 are all present).
- Historical brief replay numbers (44 briefs, 31/13, nine in-tree errors): the briefs live under
  `devrun-facts/` of the author's package, not in this copy; the four independent replays by the design reviewer
  (rounds 4-8, each recomputing 31/13/9/22) and the intent's application record agree, which I accept as reviewed
  supplied evidence, as the spec does (§4).
- The 20:38 WIB user words for corrected D3: quoted in `docs/intent/pf.md` (D3) and reflected in commit `4bda9fe`'s
  message; the original chat is not in this copy. The intent text matches the brief's statement of the correction.
- Whether any current seat actually launches with `--output-format`, `--setting-sources`, `--allowedTools` etc.
  (the R7 allowlist's sufficiency for all current launches): the launchers are not in this copy; the recorded
  `--safe-mode` use (`docs/process.md:203,256`) is the one concrete counterexample found, see finding 2's scope note —
  `--safe-mode` is documented in this copy as PX5-dated, so I treat the missing `--session-dir`/`-c` forms (finding 2)
  as the live gap.
- My own model identity: the report heading names Kimi K3 because the brief and the intent note's seat table
  (`docs/intent/pf.md` "Seats for this slice") name `kenari/kimi-k3` for this seat; I have not independently read a
  source of my own identity.

blocking: pre-PX8 containment sequencing (the mistake class PF exists to stop) has no specified mechanism or record for the entire interval until PX8 merges (finding 1); the closed Pi argv grammar refuses the established continuation/session-dir launch forms with no decided alternative (finding 2); P2 basis and P4 history are evaluated against an undefined "served ledger", passing or failing by accident under the team's isolated-ANJIR_DB practice (finding 3); AC10's P3 acceptance cases require fixtures and an injection seam the requirements do not define (finding 4).
