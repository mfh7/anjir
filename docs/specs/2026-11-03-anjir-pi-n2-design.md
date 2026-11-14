# PI-N2 — Pi sessions obey verdict blocks

Status: draft
Revision: 2
Design note: docs/intent/pi-n2.md
Intent: docs/intent/pi-n2.md (user 2026-11-03 04:56 WIB: PI-N2 before FH1 and R1; scope by the PM under the PI-N1 disposition matrix)
superpowers: n/a
Version class: minor (behavior change for Pi callers)

Rules: docs/process.md §2.1, §2.7, §2.9, §2.12, §2.13, §2.14.

## Outcome and invariants

A registered Pi session with an open blocking verdict (or in a project with an orphaned block) cannot complete
`git commit`, `git merge`, `git push` or `git rebase` through the anjir-generated hooks; it can again after the same
reviewer's `OK`. Invariants (B2b §6, PI1 §3.4):

- I1 Identity-free caller (no `CODEX_THREAD_ID`, `CLAUDE_CODE_SESSION_ID`, `PI_SESSION_ID`) exits 0 before any
  database access.
- I2 Caller order is Codex, then Claude, then Pi; an inherited `PI_SESSION_ID` never overrides a Codex or Claude
  marker.
- I3 Missing database or any database error fails open with the existing visible line; exit 10 only for an actual
  refusal.
- I4 Pending requests are listed and never gate.
- I5 Claude and Codex behavior is byte-for-byte unchanged (same output, same exit codes).

## Ownership and boundaries

Python core only: `anjirlib/cli/main.py` (hook text, `gate` CLI shortcut), `anjirlib/core/protocol.py` (`gate`).
No TypeScript change, no Pi extension change, no user settings or global file change. Hooks already installed keep
their old text until `anjir gate --install-hooks` runs again (CHANGELOG upgrade note). Not a security boundary
(B2b §2).

## Requirements

- **R1** The generated hook's identity shortcut treats `PI_SESSION_ID` as an agent identity, so a Pi caller reaches
  `anjir gate`.
- **R2** The `anjir gate` CLI shortcut treats `PI_SESSION_ID` as an agent identity.
- **R3** `protocol.gate` resolves a Pi caller through `sessions.session_by_native(conn, "pi", pid)` after the Codex
  and Claude lookups, and applies the same block, orphan and pending rules to it.
- **R4** An unregistered Pi caller gets the existing unregistered handling of `protocol.gate` (same text and exit as
  an unregistered Claude caller).
- **R5** PF refusal holds for Pi: a Pi `anjir seat-run` without the PF inputs is refused (regression test only, no
  code change).

## Acceptance criteria

- **AC1** (R1, R3) Unit test in a disposable git fixture with only `PI_SESSION_ID` set and a registered Pi session
  holding an open block: the installed `pre-commit` hook exits nonzero and no commit is created; after the same
  reviewer's `OK`, the commit succeeds.
- **AC2** (R2, R3) `anjir gate` with only `PI_SESSION_ID`: open block -> exit 10 with the block line; no block -> 0;
  pending only -> 0 with the pending line; orphaned project block -> 10.
- **AC3** (I1, I2, I3) Identity-free -> 0 without opening the database; `CLAUDE_CODE_SESSION_ID` + `PI_SESSION_ID` ->
  Claude row used; missing database -> 0.
- **AC4** (R4) Unregistered `PI_SESSION_ID` -> same result as an unregistered Claude id in the existing test.
- **AC5** (I5) Existing gate and hook tests pass unchanged.
- **AC6** (R5) `anjir seat-run ... -- pi ...` without `--head` exits 2 with `pf: input: --head is required` and
  spawns no child.
- **AC8** (R3, I2) An unregistered Codex or Claude marker next to a registered `PI_SESSION_ID` resolves to the Pi
  session (lookup result, as `sessions._caller_row`), so a block recorded by `send` against that Pi session gates.
- **AC7** (R1-R3) Live on the VPS: a real Pi session registered with anjir, an open `blocking:` verdict on it, `git
  commit` in a scratch repo refused; after `OK`, allowed.

## Open questions

None.

## Change log

| Revision | Finding | Section changed | Evidence |
| --- | --- | --- | --- |
| 1 | — | all | first draft |
| 2 | CR-1 findings 1, 3 | AC6 wording, AC8 added | `docs/evidence/pi-n2/cr-1.md` |
