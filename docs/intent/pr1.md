# PR1 — `anjir refresh`: design note

## In plain words (approved by the user with the start signal)

One command replaces a pm session whose context is full: it writes the handover note, hands the pm seat to a fresh session, opens that session, and waits until the new session accepts. It refuses while background work the session started is still running and lists that work; a wait option waits for it instead. The slice also adds tests for the 43 test blind spots mutmut found in the context measurement code.

## Sources

docs/intent/px.md "User words on pm session refresh and quota" (15:27-15:35); decisions "anjir refresh slice after PX2", "mutmut pilot result"; roadmap PR1 row. Open unknown for a pm spike before the spec: whether ending a session kills the background jobs it started.

Technical design choices are made in the spec from these sources and code facts (docs/decisions.md "Tabletop simulation of PR1 under the new process").

## User approval

> ok tanpa hitl sama sekali

(2026-09-30 22:46 WIB; approves the plain-words section below as this slice's design note and start signal for spec and plan writing only; scope confirmed at 22:48: no development and no merge without a later start signal. Full record: `docs/intent/px.md`.)

## User words on the refresh threshold under Claude Pro

> Kalau nanti pindah ke subs Pro  threshold harus diturunkan jadi 30%

(2026-10-01 09:05 WIB; from the switch to Claude Pro on 2026-10-02 the pm refreshes at 30% measured context instead of 40%.)

> Tetap 50%

(2026-10-01 09:11 WIB; the `anjir gate` refusal for the pm session stays at 50%.)

## Development start signal

> 1-4 ok

(2026-10-01 09:16 WIB; item 2 of the pm's list: development start signal for the slices with approved plans in the roadmap order PR1 -> PX3 -> F12 -> F13 -> FH1, monitoring views beside FH1. Each merge still waits for the user. Item 1 approved the PS merge (PR #17), item 4 the cleanup of dry-run temp files under /private/tmp.)
