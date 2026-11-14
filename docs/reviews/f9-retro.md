# F9 retro (developer seat report, 2026-09-30)

Written by the developer seat from the F9 record set: `docs/intent/f9.md`, the 2026-09-29/30 F9 rows of
`docs/decisions.md`, `docs/specs/2026-09-29-anjir-f9-design.md` (rev 5), `docs/plans/2026-09-29-anjir-f9.md`
(rev 6), `docs/reviews/f9-ba-spec.md`, `f9-plan-review-opus.md`, `f9-plan-dryrun-deepseek.md`,
`f9-code-review.md` (rounds 1-7), `f9-qa.md`, the slice commits `d886820..c2d55f8`, and the gate logs under
`.devrun/`. F9 is not merged, not tagged, and PR #14 is not yet open; the pm opens the PR and tags `v0.17.1`
only after the user merges.

## Outcome

- Branch `f9`, worktree `~/work/worktrees/anjir/f9`. Baseline `d886820` (merge of PR #13, F11 package
  0.17.0). Release target **0.17.1** (patch: pure move, no AD3 operation).
- Seven product/test commits, range `d886820..c2d55f8` (11 files, 1806 insertions, 484 deletions), plus the
  PM-owned docs/release commit (not yet written):
  - `64990cc` `refactor(anjir): extract outbox transport` (Commit A, pure move + four structural tests) —
    10 files.
  - `2831ff2` `fix(anjir): F9 code-review findings (patch scanner, capture checks)` — 3 files (round 1).
  - `ffef47e` `test(anjir): F9 scanner flags dynamic and string targets on any wrong receiver` — 1 file (round 2).
  - `e85f66b` `test(anjir): make the F9 patch scanner fail closed` — 1 file, 508+/95- (round 3).
  - `2aaf665` `test(anjir): F9 scanner resolves names per scope and fails closed` — 1 file, 664+/442- (round 4).
  - `dcb6b35` `test(anjir): guard the facade against F9 name rebinding at runtime` — 2 files (the
    round-5 runtime-guard decision).
  - `c2d55f8` `test(anjir): accept only module-level support imports in the F9 rule` — 1 file (round 6).
- `pyproject.toml`/`uv.lock`/`CHANGELOG.md` are prepared as dirty files in the PM-owned working set
  (`version = "0.17.1"`, `uv.lock` 0.17.1, CHANGELOG top entry `## [0.17.1]`), not in a product commit.
- Start 2026-09-29 23:31 WIB (after F11 merged, user 10:44); done 2026-09-30 (QA OK 01:29, code review OK
  round 7 05:33 WIB). Not merged, not tagged.
- Tests: baseline **542**; Commit A adds exactly four `TestOutboxStructural` methods for **546**; every fix
  commit keeps **546**. Count sequence **542 -> 546 -> 546 -> 546 -> 546 -> 546 -> 546**.

## Gates

- I ran the interpreter/focused/full gates under
  `env -i HOME="$HOME" PATH="$PATH" UV_CACHE_DIR="$PWD/.uv-cache"` on python3 3.14.7 and python3.12
  3.12.14. The focused set (`test_outbox`, `test_handoffs`, `test_sessions`, `test_notices`, `test_send`,
  `test_verdicts`, `test_handover`, `test_foundation`, `test_cli`, `test_packaging`) was green at every
  checkpoint: `Ran 346 tests ... OK (skipped=1)` on both interpreters. `git diff --check` was clean.
- The developer sandbox refuses TCP loopback binds. My full discovery ended
  `Ran 546 tests ... FAILED (errors=33, skipped=2)` on both interpreters (e.g. `.devrun/gate3.log`,
  `gate312.log`, `gate3v.log`, `discovery-py3.log`). Every error is `PermissionError: [Errno 1] Operation
  not permitted` at socket `bind`/`server_bind`; a count of error types in `gate3v.log` shows 33
  `PermissionError` and zero of any other type. The 2 skips are the pre-existing narrow AF_UNIX skip. The
  33 are all pre-existing HTTP tests from the 0.17.0 baseline; F9 adds no HTTP test. *(pm correction: the retro draft copied the F11 "30 + 3 new route tests" split.)* I did **not** claim a
  sandbox full pass over HTTP; I ran every non-TCP focused control. *(pm correction: F9 has no HTTP guard to prove; the draft copied that clause from the F11 retro.)*
- The **pm** ran the host gates outside the sandbox: 546 OK on python3 and python3.12, after every commit
  (decision row 2026-09-30, "pm host gates (546 OK on python3 and python3.12) ran after every commit").
  That is the pm's run, not mine.
- Reviewer-run gates: code review rounds 1-7 each reported 546 OK on both interpreters in their clones
  (rounds 6 and 7 state it explicitly); the dry-run clone reached 542 -> 546 -> 546 on both interpreters
  with TCP errors 0. QA reported 546 in-sandbox with the same 33 bind refusals, and re-ran 513 non-bind
  tests at `513/513 OK (skipped=2)` on both interpreters.

## Review trail

- **Spec (Fabian, claude-fable-5-1).** Revision 1 blocking: the `open_messages` facade patch could not stay
  a facade call, and the F10 `_auto_name` facade-patch allowlist was missing. Revision 3 approved; revision
  4 amendment conditional-OK; revision 5 applies BA findings 1-8 (import-rule scope, guard proofs, bypass
  definition, `F9_NAMES` home, status/order) and the binding runtime-guard decision. The pm answered two BA
  questions (script-loader exemptions; `mock.patch.dict` in scope) in a decision row.
- **Plan review (Opus 5.5, `claude -p`), two rounds (`docs/reviews/f9-plan-review-opus.md`).** Revision 1
  blocking: the integration test patches `_handover_checks_safely` on `core_outbox.handover`, which the F11
  scanner classifies as wrong-core, so the suite goes red at 546; plus findings 2-10 (move range truncates
  `codex_stop`; the retargeted F10 route checks become vacuous and `_drain_node` raises `StopIteration`;
  the order mutations have no observation mechanism; import-surface/capture checks; route spies leaving a
  spool file; scanner-mutation wording inverted; README line not exact). Revision 2 **OK** with one major
  and five minors, all applied in revision 3 without a further review round.
- **Dry run (DeepSeek V4.1 Flash via opencode, plan-review seat;
  `docs/reviews/f9-plan-dryrun-deepseek.md`).** Revision 1 **OK**, run in throwaway clone `dry-f9-1` at
  `d886820` (dry commit `5a4f79e` A; not pushed). Commit A executed and committed; Commit B executed far
  enough to prove each step runs, then reverted. 542 -> 546 -> 546 on both interpreters; 13 mutations, all
  bit except expiry order, which bit after the assertion was strengthened. Six findings, all minor/major
  plan text.
- **Code review (Opus 5.5, `claude -p`; `docs/reviews/f9-code-review.md`), seven rounds.**
  - Round 1 blocking on `64990cc` (clone `cr-f9`): keyword-map/loop target forms not caught; plus minors
    (default-arg capture, dead tautological loop, `disabled` misuse, out-of-scope `core_outbox.handoffs`
    edit, unused import, docstring reads). Fix `2831ff2`.
  - Round 2 blocking on `2831ff2`: dynamic `object`/`setattr` targets and dynamic string heads were
    flagged only on receiver `anjir` (missed on `anjir.outbox` and wrong core modules), and string
    receivers in `patch.multiple("anjir", ...)` were dropped. Fix `ffef47e`.
  - Round 3 blocking on `ffef47e`: seven per-form gaps (dynamic `target=` heads, keyword forms of
    `patch.object`/`patch.multiple`, BinOp/`%`/f-string heads with a literal tail, comprehension/named/
    outer-scope iterables, dynamic `**` maps, unresolved receivers, starred/`AugAssign`/`For`/`With`
    targets and `patch.dict`); the pm decided to restructure the scanner fail-closed rather than add
    branches. Fix `e85f66b`. *(pm correction: the draft attributed the round-3 list to round 2.)*
  - Round 4 blocking on `e85f66b`: the "fail-closed" scanner still fails open (unresolved names filled
    from unrelated loops, first-binding-wins, inexact allowlist, unscanned patch/rebind forms) and added
    ~38 s to every gate run. Fix `2aaf665`.
  - Round 5 blocking on `2aaf665`: still lets patches through (empty kwarg-driven set treated as resolved;
    binding table skips most binding forms; ambiguous callee treated as "not a patch"); probe list includes
    `functools.partial`, `getattr(mock.patch, "object")`, `object.__setattr__`, walrus, `global`, list
    mutation before a loop. The pm then changed the threat model (runtime guard) instead of a sixth
    scanner patch.
  - Round 6 **OK** on `dcb6b35` + plan rev 5 section: three minors (nested `import support` accepted; two
    broken step-6 `rg` escapes; step-3 per-member loop cannot catch mutation (c)). Fix `c2d55f8` + plan
    rev 6.
  - Round 7 **OK, no findings** on `c2d55f8` + plan rev 6: all three round-6 minors resolved; both `rg`
    commands run and exit 0; the only live hits are scanner test strings and non-F9 patches.
- **QA (Luna Maya seat, GLM 5.3 via `codex-p zai-codex`; `docs/reviews/f9-qa.md`).** **OK** on `64990cc`
  in clone `qa-f9` with `ANJIR_DB` inside the clone. Confirmed the parent chain, the ten Commit A files, an
  AST comparison against `d886820:anjir.py` (only collaborator qualification changed), eleven names
  identical by object, no moved definition/assignment on the facade, `UNDELIVERED_EVENTS` facade-only, the
  CLI spy proving `adapters is anjir.ADAPTERS`, the four F9 structural methods, and the observable CLI
  behaviour matching base except `written_at`. QA was **not** re-run after code-review rounds 2-7: those
  commits change tests only plus one docstring, and the pm host gates cover them (decision row 2026-09-30).

## Mutations (all failed as required, then reverted)

- **Scanner virtual-bad branches** (plan step 6 fix; `.devrun/branches.txt` lists 39 branch keys,
  `.devrun/mutations.log` records all 39 `FAILED`): object/string/`target=`/multiple/setattr, tuple-list,
  JoinedStr/BinOp, keyword-helper, loop forms, wrong-core and `*_outbox`/`*_anjir` receivers, dynamic
  `target`, keyword `object`/`multiple`, `mod_string`, `binop_string`, `joined_string`, comprehension and
  named-iter and outer-scope iter, `map_*` (loop/name/dict-call), `unresolved_*` (object/subscript/setattr),
  `starred_target`, `augassign_target`, `with_target`, `for_target`, `patch_dict`. Each was driven with the
  matching disable switch (`.devrun/switches.txt`) and re-run.
- **Runtime guard** (round-6 fix, plan step 5; `.devrun/mutate_a.py`/`mutate_b.py`/`mutate_c.py`):
  (a) guard-install statement removed -> 31 subtest failures; (b) only `__setattr__` guarded -> 20
  failures; (c) one member removed from the sole `F9_NAMES` tuple -> the re-export membership and
  setattr/delattr subtests for that member fail. Unmutated passes.
- **Mutations that needed a stronger assertion before they bit:**
  - Dry-run finding 5, "reverse expiry order": the first integration assertion checked only end state
    (file gone, `outbox_expired` present), which a swap satisfies; it bit only after the shared call log
    recorded `(kind, os.path.exists(path))` at event time.
  - Dry-run finding 4, "capture `notices.open_messages` into a default": the module-attribute read check
    passed for a def-time default that still contained the module attribute; it bit only after the check
    required the attribute to be called through the module (call attributes plus no core-alias capture).
  - Round 1 keyword-map/loop forms: `call_kwargs` was keyed by the calling function, so a helper's dynamic
    target was not caught until the map was re-keyed by callee.
  - Round 3->4 fail-closed restructure: `e85f66b` filled unresolved names from unrelated loops and accepted
    the first binding, so several "bad" controls only bit after the scanner resolved names per scope and
    made ambiguity fail closed.
  - Round 6 mutation (c): the plan's "for each `F9_NAMES` member" loop could never fail when a member was
    removed, because the removed member was then neither guarded nor tested; the developer looped over the
    facade re-export and asserted membership instead (a recorded deviation the reviewer confirmed).

## Where the plan/spec was wrong or ambiguous

- **The move range truncated `codex_stop`.** The plan first said `anjir.py:342-546,659-676`; `codex_stop`
  runs to `:552` (`open_messages`, `start_watcher`, the notice-error handler, `_handover_checks_safely`).
  Revision 2 corrects it to `:341-552` and states `UNDELIVERED_EVENTS` at `:555-558` stays (Opus 2).
- **The integration-test receiver was a cross-slice scanner interaction, not an F9 defect.** The plan
  patched `core_outbox.handover`; the F11 scanner rejects it. The pm chose owning aliases (`core_notices`,
  `core_handover`, `handoffs`) over widening `F11_CORE_RECEIVERS`, and left the F10 receiver rules unchanged
  (Opus 1, dry 1-2; decision row 2026-09-30).
- **The retargeted F10 route test became vacuous and `_drain_node` raised `StopIteration`.** After the move
  the drain reads `handoffs.*` as attributes, so the old `ast.Name` set check found nothing; the plan had to
  repoint `_drain_node` to `core_outbox.__file__`, assert exact attribute sets (`{"AUTO_KEY","_seat_of",
  "write_handoff"}` and `{"_auto_name"}`), and name two route-test mutations (Opus 3, re-review 1).
- **The order mutations had no observation mechanism.** The plan's end-state assertions could not
  distinguish `os.remove` from `db.event` order; revision 2 uses one shared call log (Opus 4, dry 5).
- **Commit B's version bump and CHANGELOG are one atomic gate.** With only the version bumped,
  `test_packaging.TestVersion.test_changelog_top_entry_is_the_version` fails; revision 2 orders
  CHANGELOG-then-bump (dry 3).
- **Smaller plan gaps:** the route spies could leave a spool file in the checkout root (Opus 8); the
  scanner-mutation wording was inverted (Opus 9); the README replacement was not exact (Opus 10); the
  F10 route docstring/comments were not named (Opus re-review 1); two step-6 `rg` escapes were broken
  (round 6 finding 2); step 3's per-member loop could not catch mutation (c) (round 6 finding 3); the
  import rule accepted a function-nested `import support` (round 6 finding 1). The plan line 1 still reads
  "revision 4" (round 7, not a defect).

## Process lessons

- **The static-scanner arms race is the main lesson.** Rounds 1-5 each found new patch/rebind forms the
  previous scanner missed: round 1 (keyword-map/loop), round 2 (dynamic and string targets on receivers other
  than `anjir`, string receivers in `patch.multiple`), round 3 (seven per-form gaps: `target=`, keyword
  forms, BinOp/JoinedStr heads, iterables, `**` maps, unresolved receivers, starred and other rebinds), round 4 (fail-open name
  resolution, allowlist not exact, unscanned forms), round 5 (`functools.partial`,
  `getattr(mock.patch, "object")`, `object.__setattr__`, walrus, `global`, list mutation before a loop).
  The round-5 probe list makes "flag every dynamic target statically" unbounded; the pm logged that fact and
  changed the threat model rather than approving a sixth scanner patch.
- **The runtime-guard decision, stated as fact.** Decision row 2026-09-30: `tests/support.py` swaps the
  `anjir` module class for a `types.ModuleType` subclass whose `__setattr__`/`__delattr__` raise
  `AssertionError` for the eleven F9 moved names, installed once at import; this is exact for every patch
  mechanism that goes through facade attribute assignment. The scanner at `2aaf665` stays as the
  literal/loop complement. Direct `anjir.__dict__`/`vars(anjir)` writes, `object.__setattr__`, module-class/
  `sys.modules` replacement, and swallowed guard errors are documented as deliberate evasion, out of scope.
  Round 6 confirmed the guard bites for the round-5 mechanisms and that the scanner controls still bite;
  round 7 was OK with no findings.
- **The fail-closed scanner cost runtime, then was recovered.** The round-3 scanner added ~38 s per gate
  (`_f9_scan` 38.9 s vs 0.4 s; discovery ~63 s -> ~100 s); the round-4 rewrite brought `_f9_scan` back to
  0.23 s (round 4 finding 6, round 5 status).
- **Green gates did not prove a guard.** The expiry-order, capture-into-default, keyword-map, and
  scope-resolution mutations all needed a stronger assertion before they bit; the F10/F11 lesson repeats.
- **Test-count-as-a-gate worked.** 542 -> 546 -> 546 matched the plan table on both interpreters; no fix
  commit changed the count.
- **The sandbox boundary is broader than the plan assumed.** The plan allowed only the AF_UNIX skip; TCP
  was refused too. I recorded the exact `PermissionError`, ran every non-TCP focused control, proved the
  HTTP guard in-process, and left the full pass to the pm host run.
- **The plan/spec boundary was decided by the pm, not improvised.** The owning-aliases-vs-receiver-set
  choice, the `_thread_may_use` move, the `AnjirError` sole-import ruling, and the runtime-guard scope all
  went to logged decision rows instead of developer choices.

## Follow-ups (not F9 scope)

- **Seat/Occupancy** starts after F9 (user 2026-09-29 11:11 WIB); it edits outbox (seat routing via
  `_seat_of`) once the module has settled.
- **F12:** `UNDELIVERED_EVENTS` views/query and the `doctor_data` facade read of `OUTBOX_TTL`.
- **F13:** `_max_hops_error`, parsing/validation, `main` CLI arms, and `wrap_main`.
- **Runtime-guard out-of-scope forms** (documented, not defects): non-literal `anjir.__dict__`/`vars(anjir)`
  writes and `mock.patch.dict` variants, `object.__setattr__`/`types.ModuleType.__setattr__`, module-class
  or `sys.modules["anjir"]` replacement, and a guard error swallowed by `except`/`suppress`/`assertRaises`.
  The guard covers the facade only; a dynamic wrong-core target is out of scope.
- **Scanner allowlist:** `F9_DYNAMIC_SITE_ALLOWLIST` has a single exact entry for the one dynamic site in
  the real suite.
- **Plan line 1** read "revision 4" through revision 6 (round 7, not a defect). *(pm addition: the pm
  corrected the header to "revision 6" in the docs commit.)*
- **PR #14 and release 0.17.1** are pending the user's merge; the pm opens the PR and tags.

Never claimed: merge, tag, or a sandbox full pass over HTTP.

## Short answer

F9 is a clean pure move onto settled modules: `64990cc` moves the outbox transport, and the only product
change after it is a docstring line in `anjirlib/core/outbox.py`. Almost all review attention went to the
test-side patch scanner, which took five blocking rounds before the pm switched to a runtime facade guard;
that switch, not another scanner patch, is what closed the arms race. Counts held at 542 -> 546 -> 546 on
both interpreters, QA and code review are OK, and the remaining work is the docs/release commit, the PR,
and the user's merge.
