# F4 retro (written by the pm, 2026-09-28)

The co-pm seat is dormant while Opus holds pm (decision 2026-09-28), so the pm wrote this retro itself.

## Outcome
- PR #5, branch `f4`. Product commits `0a720a7` (pure move of 15 names to `anjirlib/core/adapters.py`) and `e439184` (three structural tests), plus this docs commit. Release 0.13.1: F4 is the first of the F4/F5 pair to merge, so no rebase was needed.
- Tests 486 -> 489. The pm reran the full suite on the host under `env -i` after each product commit: 489 OK on python3 3.14.7 and python3.12.
- The developer reported that the pre-merge smoke passed on both python3 and the venv python: stdout, stderr and rc were identical to the `ef3786a` baseline. QA separately compared the installed executable with direct `anjir.py` from `/tmp` and found them byte-identical.
- User checkpoints after GO: none until merge approval. F4 ran in parallel with F5 from the same master, from 09:40 to about 11:45 WIB.

## Review trail
- Spec: Terra authored it; Fabian (Fable) blocked revisions 1 and 2 and gave OK on revision 3. The blocks were owner disagreements between the F4 and F5 boundary ledgers. The pm settled them in `docs/decisions.md`, in the live-probe row and the row that starts "Clarifies the live-probe row above". The criterion is database access, not a session-row argument.
- Plan: Terra authored it; Opus blocked revisions 1 and 2 and gave OK on revision 3. The DeepSeek literal dry run of revision 2 was OK and caught the same `$PWD`-after-`cd` bug as Opus.
- Code review: Opus, OK with minor findings. It was rerouted from Terra after the Codex lane hit its usage limit.
- QA: Luna (GLM 5.3), OK. The 24 `test_api.py` socket-bind errors are the sandbox TCP limit, not a defect.

## Recorded differences
- The spec says the shared `setUp`/`rollout` of `TestMidTurnReply` move. The plan keeps a self-contained `setUp`/`payload` in `test_outbox.py` for its one outbox test; only `rollout` and the ten direct `saw_in_turn` tests move. The plan is correct, because the staying test needs that `setUp`.
- Release versions are 0.13.1 and 0.13.2, not 0.14.0 and 0.15.0. `CHANGELOG.md` says a refactor bumps the patch (decision row starting "Corrects the").
- Developer deviation, accepted by code review: the two moved `subprocess.run` timeout tests patch `"anjirlib.core.adapters.subprocess.run"` (fully qualified). It resolves to the same object.

## What cost time
- The first DeepSeek dry run hung for 28 minutes with no output. `opencode run` launched in the background with an open stdin waited on it. Always pass `< /dev/null`, and keep every file the run needs inside its worktree.
- Two spec rounds were spent aligning two parallel ledgers. Next time the pm gives both spec authors the boundary criterion before the first draft, not after review.
- The Codex lane ran out mid-review (reset 12:22 WIB). `scripts/capacity.sh` showed 11% of the 5-hour window at 09:40, but running two parallel Terra authoring rounds used the rest.
- The pm's own brief bug: `${o^^}` is bash-only; zsh failed it and the first BA run got an empty brief.

## Follow-ups (not F4 scope)
- `TestSessionStartMain` leaks `CLAUDE_CODE_SESSION_ATTENDED` from agent sessions: 3 tests fail on master unless the suite runs under `env -i`.
- Code review minors: `from anjirlib.core import adapters` adds a module-level name `adapters` to the facade, where about 18 functions use a local of the same name. The duplicate-definition scan misses tuple and augmented assignments. Both are candidates for a later cleanup slice.
- F6 spec: `NOTICE_SENDER` is used by `upsert_session` (F6) but moves in F8.
