# PX3 — Seat-run metrics and data retro: design note

## In plain words (approved by the user with the start signal)

anjir records every seat run (which work, which phase, which seat and model, start, end, verdict) and reports durations per phase. The pm writes each retro from that data; the developer adds only a section on plan ambiguities.

## Sources

docs/intent/px.md table "The 13 points" rows 4 and 9; roadmap PX3 row.

Technical design choices are made in the spec from these sources and code facts (docs/decisions.md "Tabletop simulation of PR1 under the new process").

## User approval

> ok tanpa hitl sama sekali

(2026-09-30 22:46 WIB; approves the plain-words section below as this slice's design note and start signal for spec and plan writing only; scope confirmed at 22:48: no development and no merge without a later start signal. Full record: `docs/intent/px.md`.)
