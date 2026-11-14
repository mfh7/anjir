# ANJIR Pi — Immediate queue

Updated: 2026-10-14 · **Preparation review / D0; no F0 implementation yet**.

- [x] Save [pre-autocompact checkpoint](PRE-AUTOCOMPACT-CHECKPOINT.md), approval boundaries and durable full PM-routing reply excerpts. User's recording request is NOT pilot approval and does not request assistant-triggered compact/reset.
- [x] Compare checkpoint against raw pre-autocompact history; record [reconciliation](evidence/d0/AUTOCOMPACT-HISTORY-RECONCILIATION.md). Checkpoint saved before compact; handoff finished after; stale Atria/Terra summary must not override retained updates.
- [x] Verify user's provider/owner correction with PM: `zai/glm-5.3` via Z.ai, PM launches; Pi coordinates/collects. Withdraw assistant's unapproved paid Kenari HTTP detour. [Confirmation](evidence/d0/GLM-PROVIDER-OWNER-CORRECTION.md)
- [x] Local user "lanjut" recorded for one PM-owned no-tools Z.ai validation; delivered bounded request; PM identified curl candidate without inference. [D-030](DECISIONS.md)
- [x] Single Z.ai text validation completed; retrieve outbox/report and verify hash + selected request/response facts. Native user approved/executed curl after classifier denied PM execution. No unattended launch claim. [Result](evidence/d0/ZAI-TEXT-VALIDATION-RESULT.md)
- [x] Adopt [PM outbox polling](PM-OUTBOX-PROTOCOL.md) in root AGENTS: exact-ID pending → terminal → report/hash verification; bounded wait/resume, no user courier or background-daemon claim.
- [x] User-directed low-context/minimum-HITL rule recorded in AGENTS/[policy](CONTEXT-WRAP-REFRESH-POLICY.md); PM prior art consulted and outbox report verified; 16/16 offline policy/native-storage simulation cases pass. No live controller/refresh claim.
- [x] Finalize/hash/verify [current wrap](RESUME-NOW.md) and manifest; revised Sol50/60/70 simulation 16/16 PASS, static docs PASS. Old 35%/strict <50% superseded.
- [x] Check user's PM-script correction: existing VPS pi-send confirmed; collect/hash preflight via outbox. No live `/new` performed.
- [x] Native-gate outbox collected/hash-verified: standing `/new`+bootstrap authority granted; old no-reset instruction superseded. Native/local user require successor `openai/gpt-6.1-sol`; PM sets/checks before bootstrap.
- [ ] Stage `PI-SELF-REFRESH-GO-20261015-01` with verified manifest; PM waits final source/no tools +60s quiet +idle empty UI/exact target, sends one `/new`, verifies successor ID+Sol then bootstrap. Dynamic state/outbox distinguish planned/armed/completed. No retry/kill/classifier bypass/user lifecycle courier.
- [ ] In fresh session, continue already-permitted bounded Batch A scope/capacity/input and allowed PM launch-mechanism preparation without “next?” HITL. Classifier restriction still unresolved for autonomous execution. No author/reviewer launch, pilot replay, provider fallback or F0. [Allocation](design/F0-spec-plan-task-allocation.md)

Checklist and TASKS pointers only. Rationale/authority: PRD/DECISIONS. Investigation packet: PRP.

- [ ] PREP-01 — User completeness review of preserved discussion and revised documents. [TASKS](TASKS.md)
- [x] PREP-02 — Authorized personal Pi v7.0.0 installation/reload and development readiness reconciled; actual product-worker integration remains later acceptance. [Readiness](SKILL_READINESS.md)
- [ ] D0-01 — Verify installed Pi 1.2.0 APIs and define isolated probes. [TASKS](TASKS.md)
- [ ] D0-02 — Identity/occupancy/principal design and unresolved cardinality/Room options. [TASKS](TASKS.md)
- [ ] D0-03 — Fix representative CC/Pi fixture and measurement controls. [TASKS](TASKS.md)
- [ ] D0-04 — Define API/event/projection contracts. [TASKS](TASKS.md)
- [ ] D0-05 — Define persisted workflow/gates/failure policy. [TASKS](TASKS.md)
- [ ] D0-06 — Define wrap/refresh/continuation protocol and probes. [TASKS](TASKS.md)
- [ ] D0-07 — Probe install/SQLite/platform/containment choices within authorized scope. [TASKS](TASKS.md)
- [ ] D0-08 — Formal [design rev 1](design/D0-native-pi-foundation.md) and builder self-check submitted for REVIEW; all 50 SPEC rows mapped, fake F0 bounded. D0-01…D0-07 remain REVIEW. [TASKS](TASKS.md)
- [ ] D0-09 — REVIEW: Q1–Q7 accepted/Q8–Q10 deferrals confirmed, spec/plan preparation authorized (D-029). Accept [model/task allocation](design/F0-spec-plan-task-allocation.md) before worker launches; coding remains unauthorized. [TASKS](TASKS.md)

Do not merge/pull master, install globally, publish, create releases or start F0 under a documentation-preparation request. Status changes belong to TASKS; next-session snapshot belongs to HANDOFF.
