# ANJIR — Decision Log

> Updated: 2026-10-12 · Single owner of **why a choice was made, its authority, and whether it is binding**.
>
> **AGREED** = explicitly accepted in discussion. **PROPOSED** = recommended, requires D0 review. **DEFERRED** = intentionally not chosen now. **OPEN** = no decision. An assistant's suggestion is not automatically approved.

## D-000 — Document ownership

- **Status:** AGREED · **Source:** user's explicit instruction, 2026-10-12.
- **Decision:** `PRD (apa) → PLANNING (gimana) → TASKS (daftar kerja/status) → TODO (sekarang) → HANDOFF (lanjut berikutnya)`.
- **Rule:** TODO = checklist + TASKS pointer, no why. TASKS = status + PLANNING/PRP pointer, no how. PLANNING = approach + PRD pointer, not a second PRD. HANDOFF = State/Next/Context + pointers only. Why moves upward; operational detail moves downward.
- **Additional owners:** ROADMAP = milestones/gates; SPEC = testable contracts; PRP = one bounded agent execution packet; DECISIONS = choice rationale and authority. No pair of files owns the same facts.

## D-001 — Project identity

- **Status:** AGREED · **Source:** user naming decision, 2026-10-12.
- **Decision:** Keep product name **ANJIR**. In docs use **ANJIR CC** for current Python/Claude Code/Codex baseline and **ANJIR Pi** for native experiment. These are descriptive labels, not new product names or version numbers.
- **Why:** Avoid naming detour and premature claims of a new major version.

## D-002 — Native experiment, CC as baseline

- **Status:** AGREED · **Source:** user strategy correction and confirmation, 2026-10-12.
- **Decision:** Build the **smallest ANJIR native on Pi**, benchmarked against existing **ANJIR CC**, rather than porting all Python features or treating CC architecture as the required blueprint.
- **Why:** Reduce inherited harness-specific complexity; learn from real CC failure cases while letting Pi-native capability dictate design.

## D-003 — Foundation boundaries from Day 0

- **Status:** AGREED · **Source:** user explicitly rejected deferring structure until later, 2026-10-12.
- **Decision:** Establish module ownership/dependency boundaries and regression checks at F0 **before** broad feature growth. Keep feature set small.
- **Why:** ANJIR CC required disruptive late slicing/extraction; prevent a repeat without building speculative infrastructure.

## D-004 — Single runtime direction

- **Status:** AGREED in direction, **implementation details OPEN** · **Source:** user questioned retaining Python; agreed native-smallest direction.
- **Decision:** Prefer **TypeScript-native Pi** for the new experiment. Python ANJIR remains reference; it is not a mandatory runtime dependency.
- **Why:** Avoid maintaining IPC and dual-runtime coordination if native Pi can do the work.
- **Pending:** Exact extension vs embedded SDK hosting is not yet decided.

## D-005 — Core/adapter separation

- **Status:** PROPOSED · **Owner for next decision:** D0 design review.
- **Proposal:** Domain logic must not import Pi SDK; a narrow adapter owns runtime calls; extension entrypoint owns registration, not governance; separate task ID from session and role identity.
- **Why:** Testability, source-of-truth clarity, and preventing late module extraction.
- **Validation needed:** Feasible minimal import boundaries using the installed Pi APIs; automated negative test.

## D-006 — M0 proof target

- **Status:** AGREED in scope, **API strategy PROPOSED**.
- **Decision:** Start with one coordinator delegating to one worker; add independent verification/governance only after earlier evidence.
- **Why:** Smallest useful Pi-native proof without pretending it already equals ANJIR CC.
- **Proposal to validate:** One Pi extension plus worker session via SDK; no bespoke message bus.

## D-007 — State ownership and recovery

- **Status:** PROPOSED / DEFERRED.
- **Proposal:** Pi owns conversation history; ANJIR owns task state/decisions. In-memory state can be used for early proof if loss-on-restart is explicit.
- **Deferred:** Choosing SQLite schema, Pi Durable, replay/idempotent recovery machinery, and multi-machine persistence until evidence demands them.
- **Why:** Do not confuse transcript continuation with authoritative task completion or duplicate the legacy ledger prematurely.

## D-008 — Safety and authority

- **Status:** AGREED principle; specific M2 policy implementation DEFERRED.
- **Decision:** Baseline must remain unmodified; initial Pi trials use isolated projects and no automatic commit/push/merge. Future governance cannot rely on prompts alone.
- **Why:** ANJIR CC demonstrated both useful deterministic guards and procedural gaps (notably Co-PM calls not tool-enforced in `docs/process.md` §2.21).

## D-009 Fixed CC reference snapshot

- **Status:** OBSERVED baseline fact, **not a design choice** · Checked in connected GitHub repository.
- **Reference:** `mfh7/anjir`, `master`, commit `c2251a40f6bb352189f4544b713933ab107e2afe`, `pyproject.toml` version `0.22.0`; repository has newer/uncommitted states only if separately verified.
- **Use:** Pin comparisons; do not assume live Mac mini working tree matches this commit.

## D-010 — Decisions not yet made

- **Status:** OPEN.
- **Questions:** Minimal extension/SDK API surface? Baseline task fixture? Exact TypeScript folder names? Event semantics/ordering? Initial state store? Pi SDK version? Provider parity for benchmark?
- **Resolution:** D0 evidence and user/design review; then record new decision IDs rather than rewriting the history.

## D-011 — Premature complexity

- **Status:** DEFERRED.
- **Not now:** Monorepo, general workflow engine, full roster, new lobby UI, hosted service, Pi fork, distributed scheduler, Pi Durable by default, Python port, speculative marketplace, full legacy parity.
- **Why:** Complexity must be justified by observed demand and reviewed at the milestone where it becomes necessary.

## Decision change rule

Append a new ID or explicitly supersede the prior entry with linked evidence; never silently promote **PROPOSED** to **AGREED**. If D0 invalidates an assumption, record the contradiction and change the plan before writing production code.