# PI-N2 design note — Pi sessions obey verdict blocks

## In plain words

When a reviewer answers `blocking: ...`, anjir stops the blocked session from committing, merging, pushing or
rebasing until the same reviewer says `OK`. Today this stop works for Claude and Codex sessions only. A Pi session
skips it: the git hooks exit early and the gate check looks only for the Claude and Codex markers. PI-N2 makes a
Pi session obey the same stop, with no change for Claude, Codex or the user's own terminal.

## Components

- Generated git hooks (`anjirlib/cli/main.py:158`): the early "no agent identity, exit 0" line also accepts
  `PI_SESSION_ID`.
- `anjir gate` CLI (`anjirlib/cli/main.py:805`): the terminal shortcut also accepts `PI_SESSION_ID`.
- `protocol.gate` (`anjirlib/core/protocol.py:257`): resolves the caller Codex, then Claude, then Pi, through the
  existing `identity.from_env` / `sessions.session_by_native` order (Pi last, PI1 §3.4).
- Hook re-install path: existing `anjir gate --install-hooks`; an installed hook from an older release keeps its old
  text until re-installed (upgrade note).

## Data flow

Pi session runs `git commit` -> hook -> `anjir gate` -> caller resolved as the registered Pi session -> open block
for that session or an orphaned project block -> exit 10 and the commit stops; no block -> exit 0.

## Error handling

Unchanged from B2b §6: missing database or any database error fails open with the visible line; only an actual
open block refuses (exit 10). An unregistered Pi caller gets the existing unregistered diagnostic. An inherited
`PI_SESSION_ID` never overrides a Claude or Codex marker (Pi last).

## Decided choices

1. Scope = PI4 R1 only (PI4 spec `docs/specs/2026-10-22-anjir-pi4-design.md` §4.1 on `pi4`, AC1). Basis: PM decision
   2026-11-03 under the PI-N1 disposition matrix ("PM/user scope"), after the user set PI-N2 before FH1 and R1
   (2026-11-03 04:56 WIB).
2. PI4 R5, R6, R7 (safe headless launch, reviewed-input check, fresh capacity) are not rebuilt: PF 0.26.0 already
   enforces them inside `anjir seat-run`, Pi included (`docs/specs/2026-10-18-anjir-pf-design.md` §2.1-2.3). PI-N2
   adds one regression test that a Pi `seat-run` without PF inputs is refused.
3. PI4 R2 (Pi context and refresh) is delivered by PI-N1 (`R2a` moved). R3, R4, R8-R12 and the audit rules
   R001-R246 stay `needs a decision`; the next anjir-pi slice proposes them.
4. No change to user settings or global files.

## Open unknowns needing a spike

None. All three code points and the identity order are verified on master `13641d2`.

## Seats for this slice

Small logic change: code-writer, then code-reviewer (cloud Opus), behavior-verifier on the VPS with a real Pi
session (live commit refused under an open block, allowed after `OK`).

## User approval

Start signal: user 2026-11-03 04:56 WIB (PI-N2 first) and option B (roll on without confirmation). Scope chosen by
the PM per the disposition matrix; the user may override.
