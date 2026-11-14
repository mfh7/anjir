# ANJIR Pi — Acceptance contracts

Revision: 2 + D-026 source-reconciliation clarification · Updated: 2026-10-13 · Status: **draft pending D0 contract review**. I-05 and occupancy wording align with newer verified user direction; IDs/count and acceptance status unchanged.

Owns observable checks, not task status or implementation instructions. [PRD](PRD.md) owns requirements; [PLANNING](PLANNING.md) owns approach. Original foundation/runtime error tests are retained and expanded for the clarified product. Proposed tests below are NOT passing evidence.

## Evidence / semantics

Every report identifies command, environment/version, scope, exit code, artifact and observed result. Use **PASS / FAIL / PENDING / NOT APPLICABLE** distinctly. Pure fake tests do not prove real runtime, containment, installation or autonomous recovery. A gate with applicable unknown checks remains PENDING.

`Task`, `Assignment`, `Run`, `Session`, `Actor`, `Seat`, `Room`, `Occupancy` have distinct IDs. Runtime settled is not work accepted; acceptance/review/release are separate states. Exact schemas/transitions are D0 deliverables. No success inferred from assistant text, prompt acceptance, `agent_end` or zero process exit alone. Evidence pointers are checked against actual artifacts/commands where applicable.

## F — Foundation / retained original F0 contracts

| AC | Observable check |
|---|---|
| F-01 | One package has ownership/import rules; domain/application cannot import Pi/HTTP/UI/provider secrets. Architecture negative fixture fails on forbidden dependency. |
| F-02 | Narrow fake execution port without Pi types proves correlation/legal transitions. Pre-start throw, invalid transitions, start/terminal ordering and mixed IDs have negative tests. |
| F-03 | Operational state persists/reopens with binding/task/blocker/approval/pending-action identity intact; Pi transcript is not duplicated into this ledger. Schema version/migration tests exist. |
| F-04 | Events carry task/entity/scope, ordering/correlation and version. Late/duplicate result cannot create contradictory terminal states or unauthorized repeated action. |
| F-05 | Documented test/build commands fail nonzero; ownership/fake/contract tests run without credentials; secret inspection and diff prove baseline untouched. |
| F-06 | Installed Pi API feasibility has source/signature evidence and an isolated probe; unverified or unsupported points remain explicit. |

## I — Identity / occupancy

| AC | Observable check |
|---|---|
| I-01 | Actor/persona, Seat/authority/contract, Room/participation, Occupancy, runtime/model and task/run are distinct; vacancy is not nonexistent Seat. |
| I-02 | Profile/contract delivered for every acting context, live/headless, with version and actual provenance. Role alone does not grant routing authority. |
| I-03 | Projects A/B simultaneously support PM/BA contexts; same Actor can occupy seats in both; A→A routes; accidental A→B refused. |
| I-04 | Profiles, handover, wrap, pending obligations, verdicts/blocks and state do not leak across projects. Existing project isolation preserved. |
| I-05 | Headless team-Seat run records real assigned Actor plus source/runtime/model; no persistent Actor fabricated merely from a run ID. Missing Actor/explicit exceptions follow reviewed policy, not silent omission. Changing session/Seat/harness does not erase authorship/independence conflicts. |
| I-06 | whoami after compact/restart resolves current project/occupancy/Seat/Room/work/runtime and obligations; missing/ambiguous/stale binding cannot perform authority-bearing command. |

D-026 refines earlier AC6: per-Seat-kind single/pool direction approved, exact schema/cardinality/handover window still OPEN. Tests must not silently impose a global uniqueness law or claim full pool activation.

## R — Runtime proof / retained M0 negative cases

| AC | Observable check |
|---|---|
| R-01 | PM sends task to distinct Pi worker without copy/paste; both session refs and task/run correlation observed. |
| R-02 | One valid final run produces one normalized result; handled prompt without execution, provider error, tool rejection, interruption, truncation and unknown completion do not fabricate success. Recovered tool errors follow documented final-outcome policy. |
| R-03 | Subscribe-before-start, parent cancellation, timeout cleanup and idempotent unsubscribe/dispose verified; worker does not continue silently after timeout. |
| R-04 | Explicit resource/tool/model configuration prevents unexpected ANJIR recursive delegation and unapproved discovered resources. Duplicate/sibling calls are serialized/rejected or safely handled under documented policy. |
| R-05 | Optional CC run uses same port, scoped identity, loadout/provenance and outcome rules. Missing executable/auth is reported unavailable, not product-wide failure or fake PASS. |

## W — First usable workflow / governance

| AC | Observable check |
|---|---|
| W-01 | User enters through PM; workers author/review spec and plan, dry-run, implement and QA all defined tests; PM creates docs/release preparation without user transporting prompts/results. |
| W-02 | Demonstrated blocking review returns to author and re-review clears only the relevant revision; downstream stage cannot run with unmet prerequisite or open required block. |
| W-03 | Author cannot independently approve same artifact/revision merely by changing Seat/session/harness; agreed independence policy enforced by code. |
| W-04 | Dry-run contradiction and QA failure return to proper owner/stage and require evidence of repair/retest; PM prose cannot bypass. |
| W-05 | Retry/replacement/stall/escalation obey bounded policy, preserve provenance and do not repeat effectful actions without reconciliation. |
| W-06 | PM picks/executes next eligible task inside approved backlog scope; new scope requires user gate. |
| W-07 | Release action is blocked without authenticated scoped user approval; question/prose/agent token/stale approval cannot authorize it. Changing reviewed/approved target invalidates approval as specified. |

Verified CC first-pass → code review → QA is the proposed baseline under D-026; exact Pi independence predicates/overrides and release granularity require D0 review. Do not silently port model-specific routing or treat a first-pass finding as a binding verdict.

## C — Wrap / continuity

| AC | Observable check |
|---|---|
| C-01 | Wrap writes validated durable artifact plus metadata/source pointers and operational snapshot boundary; narrative cannot create approval, clear blocker or establish identity. |
| C-02 | Active-branch/artifact provenance and coverage recorded; abandoned/omitted attempts are not promoted to current decisions; secrets excluded. Long-session capture fits documented budget or reports incomplete. |
| C-03 | Manual wrap and automated pre-refresh/handover/compaction triggers demonstrated. Failure/empty summary cannot silently cause destructive reset; explicit fallback/cancel outcome recorded. |
| C-04 | Compact, context reset/session replacement and responsibility handover are distinct; correct binding/contract/obligations persist or transfer atomically; old execution cannot keep transferred authority. |
| C-05 | Successful compact/reset schedules next eligible work without editor submit/user prompt; actual worker completion event wakes PM. No deadlock from command-only session APIs in lifecycle hooks. |
| C-06 | Worker result during checkpoint/refresh is reconciled once; crash before/after effect is classified, not blindly retried. Persisted pending actions survive host restart. |
| C-07 | Explicit user stop and pending approval prevent automatic continuation; compaction failure/abort does not produce fabricated resumed success. |
| C-08 | Old wrap/resumed branch cannot roll back ledger, resurrect expired authority or reuse consumed approval. Stale artifacts trigger current-state reconciliation. |
| C-09 | Compare bounded critical-fact recall and correct next action after native compaction versus wrap-assisted continuity; no quality superiority claimed without actual runs. |

End hooks cannot guarantee checkpoint on crash; drill recovery from last durable checkpoint and later recorded events.

## A — API / office readiness

| AC | Observable check |
|---|---|
| A-01 | Structured commands/queries and stable error/schema contracts used by extension/fakes; HTTP client need not import domain/runtime internals or scrape DB/transcript. |
| A-02 | Pi and future HTTP adapters invoke same policy/operations; no adapter-specific authority bypass. Public API does not expose arbitrary internal methods. |
| A-03 | User, agent/occupancy and observer principals distinguished. Localhost/terminal/token alone does not prove human approval; writes and project/Room reads enforce agreed scope. |
| A-04 | Input validation, expected revision/conflict and applicable idempotency protect effectful commands; audit records source and authority. |
| A-05 | Snapshot cursor + persisted ordered events support replay/reconnect/duplicate delivery; events and state transitions consistent; retention/resync behavior specified. |
| A-06 | Query projections distinguish occupied/executing/waiting/blocked/disconnected and expose real participants/obligations. No inferred animation state from agent prose. |
| A-07 | State survives extension reload/session change; one scheduler/write owner; embedded API availability documented. Future service host needs no domain rewrite and cannot accidentally double-dispatch. |

Foundation checks A contracts in-process; network authentication/transport PASS requires later real adapter drills, not fake tests.

## S — Safety

| AC | Observable check |
|---|---|
| S-01 | Isolated fixtures and read-only baseline; no automated real commit/push/merge or installation-wide mutation in initial trials. Audit all worker paths, not only coordinator. |
| S-02 | Path escape/absolute path/symlink, shell/Git, network and credential boundary tests establish actual containment scope. Worktree/cwd/prompts/hints are not claimed sandbox. |
| S-03 | Unauthorized operations and approval bypass attempts rejected mechanically; timeout/cancel cannot dispatch delayed effectful calls under verified adapter scope. |
| S-04 | Unknown containment prevents governed write-capable go-live; read-only narrowed probe limitation labeled. Secrets excluded from prompts/logs/artifacts/events/public package. |

## P — Public-install preparation

| AC | Observable check |
|---|---|
| P-01 | Clean supported machine installs Pi package without developer tooling/hardcoded paths/manual native compilation; setup creates external user state and documents prerequisites. |
| P-02 | Host SDK packages not bundled as duplicate runtime copies; version/capability check and tested OS/Node/Pi matrix reject unsupported combinations clearly. |
| P-03 | Pi-only product works without Python ANJIR or CC; CC capability/config errors are explicit and local. |
| P-04 | Migration/backup/restore and upgrade drills preserve operational IDs/obligations; uninstall does not remove user data without approval. |
| P-05 | Published allowlist excludes research/private transcripts/secrets; license/dependency review and repository-history audit completed before publication/public visibility. |

## B — Comparison

B-01: matched CC fixture, pinned baseline/acceptance, independent clean runs; record actual model/provider/thinking/context/tools, results, interventions, elapsed time and observed token/usage. Label unavailable metrics, metadata cost versus invoice and confounders. Count operational dependencies/review stalls; fewer files alone is not reliability proof.

## Acceptance-change rule

F0 package/production code begins only after D0 review selects schemas/legal transitions, authority/identity/continuity/outcome decisions and the bounded implementation packet. Contract revisions require decision/evidence; no checklist promotion without commands and artifacts.
