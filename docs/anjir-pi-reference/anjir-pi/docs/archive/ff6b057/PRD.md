# ANJIR — Product Requirements Document

> Status: **initial product direction, not implementation approval** · Updated: 2026-10-12
>
> This file owns **problem, users, capabilities, boundaries, and success measures**. Design choices belong to [PLANNING](PLANNING.md); testable criteria belong to [SPEC](SPEC.md).

## Context and problem

The existing ANJIR, initially built around Claude Code and Codex, solves real coordination problems but acquired harness-specific delivery, session, transcript, and refresh mechanisms as the product evolved. The new experiment asks whether ANJIR can grow **natively on Pi** with less maintenance and cost **without losing the hard-won independence, traceability, and governance lessons** of ANJIR CC.

The initial product hypothesis is that a lean Pi-native runtime can delegate work and return trustworthy outcomes while ANJIR supplies the smallest necessary coordination rules. **ANJIR CC is the comparison baseline, not a blueprint to copy line-for-line.**

## Intended user and jobs

**Initial user:** the developer/operator supervising coding agents through an interactive Pi session. Later users may install ANJIR on other machines, but public distribution is not part of the first build.

Jobs to be done:

- Ask one coordinator for a coding job without manually transporting prompts/results between agent sessions.
- Know whether the delegated worker completed, failed, or was interrupted, rather than relying on reassuring prose.
- Independently verify a result and stop unsafe progression as governance matures.
- Understand the evidence, intervention burden, and cost compared with ANJIR CC.
- Let the system grow incrementally without requiring a mid-project module-extraction campaign.

## Goals (value, not solution)

| ID | Requirement / desired outcome | Stage |
|---|---|---|
| **G-01** | A Pi-native coordinator can request work from a distinct worker and obtain a correlated outcome. | M0 |
| **G-02** | Task identity and lifecycle remain distinguishable from agent role and chat session identity. | F0–M0 |
| **G-03** | Execution has traceable outcome/evidence and can report failures without pretending success. | F0–M0 |
| **G-04** | An independent reviewer can assess delivered work without self-approval. | M1 |
| **G-05** | Required blocking verdicts and authority decisions cannot be bypassed through prompts alone. | M2 |
| **G-06** | Interrupted work has explicit reconciliation/recovery behavior. | M3 |
| **G-07** | Concurrent agent work and safe self-extension can be introduced without weakening earlier contracts. | M4–M5 |
| **G-08** | Each milestone is compared with ANJIR CC using comparable tasks and transparent confounders. | M0 onward |

## Quality requirements

| ID | Requirement | Measurement owner |
|---|---|---|
| **Q-01** | Small capability scope, explicit separation of responsibilities from day zero | [SPEC F0](SPEC.md#f0-foundation-contract) |
| **Q-02** | Fewer manual transfers/interventions where Pi offers native mechanisms | [SPEC M0](SPEC.md#m0-minimal-delegation-contract) and measurement plan |
| **Q-03** | No unsubstantiated success; distinguish requested, started, completed, failed, and unknown where observed | [SPEC](SPEC.md) |
| **Q-04** | Source-of-truth ownership for task state vs agent transcript, with no assumed durable recovery at M0 | [SPEC](SPEC.md) |
| **Q-05** | Agent/provider credentials are not logged or embedded in prompts/artifacts | [SPEC](SPEC.md) |
| **Q-06** | Baseline remains intact and usable during experimentation | [PLANNING](PLANNING.md#baseline-and-measurement-strategy) |

## First usable product boundary

The first usable slice is **one coordinator → one worker → one structured result** (M0). It must be runnable on an isolated test project and assessed against a comparable ANJIR CC task. It does **not** claim review, durable recovery, multi-agent scheduling, or governance parity.

## Explicit non-goals for F0/M0

No Python-to-TypeScript line-by-line port; no new lobby UI; no fork of Pi; no Pi Durable requirement; no multi-machine deployment; no full role roster; no generic policy DSL; no provider marketplace; no replacement of ANJIR CC; no automatic commit/push/merge in initial trials.

## Success criteria and measurement

A passing F0/M0 needs verifiable acceptance and an actual worker run. Record correctness against the same task expectations, user interventions, elapsed time, model/provider configuration, available token/cost figures, and newly introduced code/operational dependencies. **Do not claim a percentage improvement before measured comparable runs.** Unavailable metrics must be marked unavailable, not estimated.

## Open product questions

- What is the smallest representative CC baseline task that can be replayed in an isolated project?
- Which live provider/model is available to both candidates, if any? Where models differ, which metrics remain comparable?
- At which milestone does reliable on-disk task persistence become required rather than optional?

Track resolution in [DECISIONS](DECISIONS.md), not in duplicate discussions here.