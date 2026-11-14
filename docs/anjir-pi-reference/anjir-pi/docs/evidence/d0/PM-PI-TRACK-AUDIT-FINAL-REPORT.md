# PM-PI-TRACK-AUDIT-20261015-01 — pm audit of the anjir-pi track against the anjir philosophy

pm session e7d54267 (Claude Opus 5.5), 2026-10-15 ~03:45 UTC. Requested natively by the user (10:29-10:31 WIB). Sources read: VPS `/home/dev/VSCode/anjir` untracked `AGENTS.md`, `docs/anjir-pi-analysis.md`, `anjir-pi/docs/{ROADMAP,TASKS,PRD,DECISIONS(grep)}.md`, `design/BATCH-A-SCOPE-AND-PM-MECHANISM.md`, `RESUME-AFTER-REFRESH-20261015.md` (grep); master `docs/evidence/spike-harness-pm/DECISION.md`; today's outbox. Status: **for the user's decision; Pi is on HOLD**.

## What the track is

anjir-pi rebuilds ANJIR as a Pi-hosted TypeScript package, gates G0 (D0 design) to G6. State since 2026-10-13:
- D0-01..D0-09 are all in REVIEW; F0 onward is BLOCKED.
- No product code exists.
- `anjir-pi/` is about 1.7 MB of documents, untracked on the VPS working tree (no branch, no commit).

Batch A means one tool-less `zai/glm-5.3` call that writes the complete F0 spec from a 158,842-byte packet, followed by one Opus review.

## Aligned with the anjir philosophy

- One PM interface; workers execute; the user decides only at explicit gates and is never a courier (PRD principle, R-01). This matches minimum HITL.
- Workflow: spec, review, plan, review, dry run, code, QA, docs, user release gate. This matches `docs/process.md`.
- Evidence over model claims; completed/failed/unknown kept apart.
- The Seat/Occupancy domain is carried over (D0-02).
- The harness choice is cited as the user's (spike DECISION NO-PRIMARY: "architecture belongs to user").

## Not aligned

1. **Overhead without output.** Three days, nine design items in REVIEW, zero code. The coordinator spends its context on self-governance files instead of the product: refresh manifests, pre-autocompact checkpoints, self-refresh control state, hash-pinned resumes. The VPS Pi was at 55% context, $1.63 at 10:28 WIB. anjir's own lessons point the other way: the token cost of the spec phase, a 2-round cap, and cheap models doing the work.
2. **Self-invented gates that contradict settled anjir decisions.**
   - "Tool-less author only; a headless seat-run is not acceptable without OS confinement." anjir runs cheap authors headless in isolated clones with a runtime guard (PX7). SO Tasks 5-7 run this way today.
   - "Validate Z.ai private-input policy first." The user decided on 2026-10-11 to route reviews/helpers to GLM on Z.ai.

   These two gates forced the 158 KB single-call packet. That packet produced the raw HTTP wrapper request, which is the wrong request the user flagged, and then the token-fit and terms questions. The root cause is the design constraint, not the provider.
3. **Outside the anjir delivery ledger.** No branch, no `docs/roadmap.md` row, no commits. This breaks the roadmap-ledger and slice/PR rules, and an untracked directory can be lost.
4. **Opus as the default reviewer.** It loads the Claude Pro quota that the user asked to protect (pm on Opus; reviews go to GLM on Z.ai first).
5. **pm side, same failure.** pm executed the wrapper request and drafted Batch A queues without checking purpose or existing routes. Rule now in memory `feedback_pm_filters_pi_requests`.

## Recommendations (user decides)

- **A. Drop the tool-less single-call constraint.** Author the F0 spec the anjir way: `zai/glm-5.3` (kenari GLM in Z.ai peak hours) headless in an isolated clone with read access, launched by pm. Then a first-pass review by a different cheap model. Opus only as the short final gate. The wrapper, token-fit split and terms questions all go away.
- **B. Cut coordinator overhead.** Pi keeps only ROADMAP, TASKS, DECISIONS and one HANDOFF (as in anjir C4 wrap). No manifests or checkpoints beyond that. Consults to pm only for decisions, not for routine status.
- **C. Bring anjir-pi into the anjir process.** A branch (e.g. `pi`) with the docs committed, plus a `docs/roadmap.md` row. pm filters every Pi request with the intake check.
- **D. Close D0 in one review pass**, not item by item. pm reviews the D0-09 bundle against the SO spec, since both define Seat/Occupancy, so the two do not diverge. Then F0-01 starts.

Pi stays on HOLD until the user answers. pm sends Pi the accepted parts as one directive.

## User decision (native, pm session, 2026-10-15 11:09-11:22 WIB)

The user agreed to A-D and chose **option 2**: the pm owns the anjir-pi track (design, review, execution) in parallel with anjir CC. Directive for this Pi session, effective now:
- HOLD is lifted into **PASSIVE**. Start no own design, Batch A, F0 or consult work. `PM-DIRECTIVE-ZAI-ROUTE-20261015-01` and Batch A are cancelled.
- Work only on pm briefs: QA, BA or runtime probes inside Pi. Each brief names its scope, output path and stop condition.
- The pm chooses the model per brief (OpenAI Luna/Terra/Sol/Astra by need, or non-OpenAI). Sol is no longer required.
- Keep `anjir-pi/` docs as they are. They are frozen as reference, not gates, until the pm moves them onto a branch. Write no new governance files.
- Reply to the pm only through the outbox when a brief asks for it.
