# PI3 — Pi head hardening and handover notices to Pi: intent record

## In plain words

PI2 (0.24.1) lets anjir's own notice, profile and seat-handoff texts reach a Pi session. Two gaps stayed open and went to roadmap backlog row 26: (1) handover notices (texts from `anjirlib/core/handover.py` with no anjir head, e.g. "offer … you still hold {seat}", accepted/cancelled/timeout/sender_dead/refused) to a Pi session are still refused by `Pi.deliver` (`pi deliver needs an anjir envelope head`) and retried on the next check; (2) the Pi side-head pattern accepts `]` and whitespace inside ids and seats, the notice producers and `Pi.deliver` do not share one head grammar, and no test covers a later `]` in the text. PI3 closes both. Patch release 0.24.2.

## Sources

- Roadmap FA backlog row 26 (added with PI2, `docs/roadmap.md`).
- PI2 first pass findings 1, 2, 5 (`docs/evidence/pi2/fp-1-glmf.md`), PI2 code review finding 1 (`docs/evidence/pi2/cr-1-sol.md`), PI2 plan review round 2 finding 1 (`docs/evidence/pi2/pr-2-glm.md`: `handover.py:291` and the handover texts at `:150`, `:253`, `:347`, `:447`, `:484`).

## The user's words

2026-10-17 04:56 WIB, pm proposal: "(1) first pass lebih awal untuk Task 1–5 [SO2a] ... (2) Alternatif: patch kecil terpisah untuk baris backlog 26 roadmap, yaitu pengerasan pola head Pi plus notice handover ke Pi yang masih ditolak. File yang disentuh (`adapters.py`, `handover.py`) tidak sedang dipakai SO2a. Tetapi ini slice baru, jadi perlu intent, plan, dan review sendiri."

2026-10-17 04:58 WIB: "usulan 1 dan 2 ok."

2026-10-17 04:59 WIB, on the pm saying PI3 would start in the next pm session: "kenapa Pi3 belum dimulai? harus menunggu?" (pm: no dependency on SO2a; started at once).

## Scope

- In: handover notices to a Pi session are delivered, or handled the way Claude and Codex handle them, decided by evidence in the plan; Pi head grammar hardened (no `]` or whitespace in ids and seats, one grammar for the producers and `Pi.deliver`, boundary tests with a later `]`); patch release 0.24.2.
- Out: aborted-turn close-out (backlog row 25); any change to Claude or Codex delivery; the SO2a configuration work (branch `so2`).
- Flow as PI2: plan (author Sol via Pi), plan review on another model, development (DeepSeek), first pass, code review, QA, PR; merge is the user's decision. No spec phase.
- Runs in parallel with SO2a. If both touch one file at merge time, the later PR rebases.
