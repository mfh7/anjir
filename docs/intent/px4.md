# PX4 — Test isolation from the live session: design note

## In plain words (approved by the user with the start signal)

Running the test suite from inside a live agent session must never send test data to that session. Today the tests inherit the session's own address from the environment, so made-up test messages reach the real session and can be read as instructions. The test base class removes those inherited values, so every test starts without them. The extra `env -u ...` prefix on every suite and seat run goes away. With it: the pm's per-task commit step also measures the pm's context.

## Sources

- Roadmap FA backlog row 9 (added 2026-10-03).
- Incident 2026-10-03, two occurrences: fixture texts `[anjir profile seat=pm] You are the PM.` and `[anjir handoff seat=pm] PM-HANDOFF` (`tests/test_api.py` `handover_offer` / `handover_accept` fixtures) arrived in the live pm session while a dry run ran the suite in a detached copy. First diagnosis (inherited `TMUX`, `TMUX_PANE`) was wrong: the 12:07 WIB occurrence happened with `TMUX` unset. Recorded cause at the time: the suite inherits `CLAUDE_CODE_MESSAGING_SOCKET` from the session that starts it. Corrected 2026-10-03 17:00 WIB: that cause was inferred from the two code sites that read the variable, not reproduced; see the pm spikes below.
- Code facts at master `5c74453`: `anjirlib/core/protocol.py:23` `HARNESS_ENV_MARKERS = ("CLAUDE_CODE_MESSAGING_SOCKET", "CLAUDE_CODE_SESSION_ID", "CODEX_SANDBOX", "CODEX_THREAD_ID")`; `tests/support.py:243` `Base.setUp` isolates only `CLAUDE_HOME`, `CODEX_HOME` and `ANJIR_DB`; `anjirlib/core/handoffs.py:323-337` and `anjirlib/core/refresh.py:283-318` read `TMUX` and `TMUX_PANE`, which are not in the marker tuple.
- Memory rule "Measure context every boundary" (user 2026-10-03 15:51 WIB) for the `anjir context` part.

Technical design choices are made in the spec from these sources and code facts (docs/decisions.md "Tabletop simulation of PR1 under the new process").

## pm spikes (2026-10-03 16:45-17:00 WIB, `.devrun/px4/facts/pm-spikes.md`)

- On the committed tree (`9807b20`) the suite delivers nothing to an inherited messaging socket: with a listening made-up socket, a made-up or the live session id, and a copy of the live state database whose sockets all point at the listener, the listener logged 0 connections (spikes C, D). Both incident occurrences came from F13 dry runs, which run the suite on a tree with plan tasks applied.
- The suite's result does depend on inherited markers: with the four markers set to made-up values two subtests of `tests/test_sessions.py:510` fail (spike B). With made-up `TMUX` and `TMUX_PANE` the suite passes (spike A).
- The workaround in force unsets `CLAUDE_CODE_MESSAGING_SOCKET`, `CLAUDE_CODE_SESSION_ID`, `TMUX` and `TMUX_PANE`.

## Decided choices

- The fix lives in the shared test base, not in each test and not in the product code.
- The spec decides from code facts whether `TMUX` and `TMUX_PANE` are cleared with the markers.
- The per-task `anjir context` step is a standing rule: it is written into `docs/process.md` (§2.4, the pm's commit step), not only into this slice's plan; its output is recorded in the slice's `progress.md` line for that task (pm decision 2026-10-03 on BA finding 2; basis: the user's rule of 15:51 WIB, memory "Measure context every boundary").
- The `env -u` workaround stays for every run of a tree without the fix or with the fix mutated away (base proof, dry run, mutation rows). Only the standing prefix on runs of the current tree leaves the pm's commands after the merge (a tree without the fix keeps the workaround with no end date); the pm removes that prefix from the handoff state and records that in `docs/decisions.md` in the slice's docs commit (pm decision on BA finding 1).
- BA round 2 answers (pm, 2026-10-03; `docs/decisions.md` row "PX4 spec rev 2 BA round 2"): the command form follows the tree (fix fully applied and unmutated: sentinels, no `env -u`; any other tree: `env -u`) [the sentinel clause is superseded by the Command-form rule below: sentinels are PX4 acceptance evidence only, never a standing prefix], with no end date for trees without the fix; the workaround is widened to six names (the two Codex markers added); the invariant is stated per invocation (full discover, focused module, pytest); the `python3.12` baseline is the pm fact `.devrun/px4/facts/py312-baseline-fdbf8b04.txt`; the pm moves QA evidence into `.devrun/px4/facts/` and supplies `progress.md` to the QA copy, and a task committed after QA has its boundary record checked by the seat that re-verifies it under §2.5; `CLAUDE_CODE_SESSION_ATTENDED` is out of scope (FA backlog row 10).
- The user is told that the incident cause is not proven (2026-10-03; session transcript `72a742e3-d834-4359-a5af-5c3fd51569fa.jsonl`, the pm's first report after taking the seat, between 17:13 and 17:15 WIB) before the workaround leaves.
- BA round 3 answers (pm, 2026-10-03; `docs/decisions.md` row "PX4 spec rev 3 BA round 3"): the regression test is run as a focused single-module command, and code review checks the install point for the focused and pytest invocations; clean `env -i` runs (the gate, the count evidence) need neither sentinels nor `env -u`; the boundary record of a task that no seat re-verifies (release and docs commit) is shown by the pm in the pull request; a run that mutates the marker tuple or the isolation counts as a tree without the fix; the durable home of the workaround rule is `docs/process.md`, not the handoff state.
- Command-form rule after the pm design review (2026-10-03, `docs/decisions.md`), durable in `docs/process.md` §2.3: (i) an ordinary run on a tree that has the isolation needs no prefix; (ii) a run that is not under `env -i` keeps `env -u CLAUDE_CODE_MESSAGING_SOCKET -u CLAUDE_CODE_SESSION_ID -u CODEX_SANDBOX -u CODEX_THREAD_ID -u TMUX -u TMUX_PANE` when its tree lacks the isolation (an older ref, a branch cut before PX4, a dry-run step before the isolation is complete) or when it is a mutation run whose `paths_to_mutate` or manual mutation touches `anjirlib/core/protocol.py` or the file that holds the isolation; no end date; (iii) a clean `env -i` run needs neither. The made-up sentinels are PX4's own proof only, never a standing prefix.
- BA round 5 answers (pm, 2026-10-03; `docs/decisions.md` row "PX4 spec rev 5 BA round 5"): the isolation's files are `tests/support.py` and any other file the plan names as holding the isolation, and the `docs/process.md` §2.3 text names exactly those files; plan review checks the command form of the plan's and briefs' commands; the sentinels are carried only by the AC5 and AC9 commands, every other run after the isolation is complete is plain; the durable rule's examples of a tree that lacks the isolation are an older ref, a branch cut before PX4 and a dry-run step before the isolation is complete. [superseded in two clauses by the round 6 answers below: only an ordinary run is plain, and the §2.3 text lists the files by path without referring to the plan]
- BA round 6 answers (pm, 2026-10-03; `docs/decisions.md` row "PX4 spec rev 6 BA round 6"): only an ordinary run (case i) is plain, the mutation case and the clean `env -i` case keep their own forms after the isolation is complete too; the `docs/process.md` §2.3 text lists each isolation file by its path and does not refer to the PX4 plan; a developer or dry-run step may run the AC5 and AC9 commands as written to check itself, QA's run is the acceptance evidence. [superseded in two clauses by the round 7 answers below: the self-check is allowed only after the isolation is complete, and the list is the marker-tuple path plus the files the plan names]
- BA round 7 answers (pm, 2026-10-03; `docs/decisions.md` row "PX4 spec rev 7 BA round 7"): the self-check with the AC5 and AC9 commands is allowed only after the isolation is complete, before that the self-check run falls under case (ii); the §2.3 text lists `anjirlib/core/protocol.py` (the marker tuple) plus exactly the files the approved plan names as holding the isolation, as paths.
- BA round 8 answers (pm, 2026-10-03; `docs/decisions.md` row "PX4 spec rev 8 BA round 8"): a clean `env -i` run stays case (iii) on any tree; the plan's isolation list must contain `tests/support.py`, checked by plan review, and the spec is not revised for it.
- A regression test proves the isolation: the suite passes with the marker variables exported and no `env -u`.
- After the slice merges, the standing `env -u` prefix leaves the pm's run commands for the current tree only.

## Open unknowns needing a spike

None for the fix. The exact route of the two incident deliveries on the dry-run trees is not reproduced and is not needed for the fix: the test base removes the inherited values that both read sites use.

## Seats for this slice

Rules: docs/process.md §2.12, §2.17. Spec author and plan author Terra; BA and plan review Opus; dry run and developer DeepSeek V4.1 Flash, with fixes on `tests/support.py` routed to Terra (decision "Code-review fix routing"); QA GLM. The pm records the `scripts/capacity.sh` reading and any fallback in `docs/decisions.md`.

## User approval

The pm's proposal (2026-10-03 16:04 WIB):

> Perbaikan test-infra: base test membersihkan `protocol.HARNESS_ENV_MARKERS`, supaya suite tidak bocor ke sesi live dan workaround `env -u ...` hilang dari tiap run. Sekaligus: perintah commit per-task menyertakan `anjir context`. [...] OK urutan ini? "Ya" hanya mencakup mulai butir 1.

The user's answer:

> ya, dua-duanya

(2026-10-03 16:29 WIB; "dua-duanya" = the work order and the removal of the `f13` worktree. Approves the order test-infra fix, free-model pilot, pm support for Atria, FH1, and the start of this slice only. The later items each need their own confirmation; merge needs the user's separate approval.)
