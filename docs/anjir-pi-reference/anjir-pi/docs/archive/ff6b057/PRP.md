# ANJIR — PRP-001: D0 Design Investigation

> **PRP = Product Requirements Prompt** (working convention; rename if your team uses a different expansion), an agent-ready execution packet for **one bounded assignment**.
> Status: **ready for D0 read-only execution** · Updated: 2026-10-12
>
> PRP does not own product requirements, milestone status, or architecture decisions. Those live in [PRD](PRD.md), [TASKS](TASKS.md), and [DECISIONS](DECISIONS.md). Future coding work gets a new versioned PRP rather than silently rewriting this one.

## Assignment

Complete [D0-01](TASKS.md) and propose the evidence needed for [D0-02](TASKS.md): a **smallest-viable native-Pi architecture design note** that preserves boundaries from Day 0 and is sufficient for F0→M0. This is an **investigation/design task only**. Do not implement ANJIR, install global tools, rewrite ANJIR CC, or pre-approve F0.

## Inputs — read these, do not paraphrase them into substitute authority

- [PRD](PRD.md): user value, scope, non-goals.
- [SPEC](SPEC.md): F0 and M0 acceptance contracts, including failure cases.
- [PLANNING](PLANNING.md): proposed seams and alternatives to test.
- [DECISIONS](DECISIONS.md): status of binding vs proposed choices.
- Reference baseline: private GitHub `mfh7/anjir` at `c2251a40f6bb352189f4544b713933ab107e2afe`, **read-only**, specifically `anjirlib/core/{adapters,db,protocol,seat_runs,seat_recorder,handover,refresh}.py` and `docs/process.md`. Read only relevant regions; the repo is not a migration target.
- Inspect **locally installed Pi SDK version and source/API signatures**; validate differences against current official docs rather than trusting generalized claims.

## Required outputs (design note, not production files)

Write `docs/design/D0-native-pi-foundation.md` in the **new experiment workspace** (create only if workspace exists and writes are authorized), or deliver the same text for review without repository mutation:

1. Installed Pi version, extension entrypoint, SDK session/worker API, event delivery, error/cancel semantics, and precise file/API evidence.
2. Minimal dependency-direction diagram + single-module ownership table + import rules.
3. Minimal session/task/role ID mapping and state owner; limitations of in-memory state.
4. Verified approach for `Pi extension → one worker session → correlated result`, OR concrete proof of an SDK limitation and the smallest fallback.
5. Interface sketch for fake runtime and an integration probe; no unnecessary framework APIs.
6. Plan to satisfy every F0 and M0 acceptance ID **by reference** (do not re-copy the criteria).
7. Known risks, unfounded assumptions, decisions requiring review, and a proposed smallest F0 task breakdown.
8. CC baseline task candidate and controls for a fair comparison; coordinate with [D0-03](TASKS.md).

## Execution boundaries

- Investigation is read-only on ANJIR CC. No changes, releases, PRs, or commits to that repository.
- No global environment changes and no secrets in design artifacts.
- Source-code exploration may read relevant Pi files, but do not fork, patch, or vendor Pi for D0.
- If a required capability is unavailable, report **UNVERIFIED/BLOCKED**, reference the attempted API or evidence, and propose the smallest probe. Do not infer success from documentation alone.
- Do not expand scope to M1+, distributed systems, UI redesign, Pi Durable, or complete CC parity.

## Reporting format

```text
D0-01: PASS | FAIL | PENDING
SDK/version evidence: <refs>
Recommended entrypoint: <one selection + reason>
Core boundaries: <owned components + forbidden dependencies>
Unverified assumptions: <explicit list>
Proposal for D0-02: <design artifact link>
Review needed: <decisions with options>
```

## Completion / stop rule

Stop after producing the reviewable design note and evidence. **No F0 implementation until D0-04 approval.** The reviewer validates against [SPEC F0](SPEC.md#f0-foundation-contract) and [PLANNING](PLANNING.md); status updates go to [TASKS](TASKS.md), not into this prompt.