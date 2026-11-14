# F5 retro (written by the pm, 2026-09-28)

The co-pm seat is dormant while Opus holds pm (decision 2026-09-28), so the pm wrote this retro itself. F5 ran in parallel with F4; the process lessons shared by both slices are in `docs/reviews/f4-retro.md` and are not repeated here.

## Outcome
- PR #6, branch `f5`. Product commits after rebase onto F4 (`c5bebd5`, 0.13.1):
  - `6e13042`: pure move of 18 names to `anjirlib/core/protocol.py`.
  - `76462a8`: three structural tests.
  - `f35cc7f`: code-review fix that makes the boundary checks bite.
- Plus this docs commit. Release 0.13.2, the second of the F4/F5 pair.
- Tests: 486 -> 489 on the F5-only tree, 492 on the combined tree. The pm reran the full suite on the host under `env -i`:
  - F5-only tree: 489 OK at 11:23 and at 12:15 WIB.
  - Combined tree: 492 OK at 14:11 WIB.
  - Each run used python3 3.14.7 and python3.12.
- The rebase had one conflict, in `anjir.py`: the facade import block and the constants region. The resolution kept both imports inside the hook-safe `try`. `STALE_RESERVED` comes from `protocol` and `STALE_AFTER` from `adapters`, both by identity. The pm checked the constants on the host.

## Review trail
- Spec: Terra authored it. Fabian (Fable) blocked revisions 1 and 2 over the shared F4/F5 boundary ledger and gave OK on revision 3. Revision 3.1 corrected the release numbers after the DeepSeek dry run found 0.14.0/0.15.0 still in §5.2.
- Plan: Terra authored it. Opus blocked revision 1: the focused-test command could not import, and the docs commit was incomplete. Opus gave OK on revision 2. The DeepSeek literal dry run of revision 2 passed every gate (489 OK on both interpreters), then ended with exit 1 on an unrequested mutation experiment in `/tmp`. The pm accepted the recorded gate evidence.
- Code review (Opus, rerouted from Terra after the Codex usage limit): blocking. Structural test (b) had a dead branch: the literal `"anjir.<name>"` check ran after a `not isinstance(node, ast.Call)` continue. DeepSeek fixed it in `f35cc7f` and proved it bites by mutation. Opus re-review: OK.
- QA (Luna, GLM 5.3): OK before rebase, including a temporary-clone check of both merge orders (492). Post-rebase QA: `docs/reviews/f5-qa.md`.

## What F5 adds to the lessons
- Only a mutation test catches a structural test that looks strict but can never fail. The plan asked for AST checks, and the dry run and the developer both reported them green. Next slice: every structural test task in a plan names one mutation that must make the test fail, and the developer records its result.
- The code reviewer ran the suite from a live seat and saw fixture output ("Om Pusing" sending to "terra") that looked like real anjir messages. The pm confirmed that neither message ID exists in the live `~/.anjir/state.db`: the tests use temporary `ANJIR_DB` files. A reviewer brief should say this up front.

## Follow-ups (not F5 scope)
- `waive` and `NOTICE_SENDER` move to `protocol` with F8, `adopt` and `gate` with F6. Registering `extend`, `waive` and `adopt` as operations is FA.
- Structural test gaps noted by code review, minor: top-level `with`/`for`/`while` bindings and `patch.dict`/`patch.multiple` targets are not scanned.
