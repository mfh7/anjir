# CC primary-source verification and Pi inheritance dispositions

Status: **source verification / D0 review evidence**, not approved Pi architecture, implemented CC SO/Rooms, product acceptance, or F0 authorization. Builds on [PM consultation](CC-PM-CONSULTATION.md). The user requested continuation of read-only verification and synthesis corrections.

## Acquisition and provenance

SSH alias `mini`; source machine `Users-Mac-mini`. Read-only Git commands reported clean worktrees (empty `git status --short`) and these full HEADs:

- SO: `/Users/user/work/worktrees/anjir/so`, `eda4e866edf0de77f5831cc4695ae3a896ae2730`.
- Rooms: `/Users/user/work/worktrees/anjir/rooms`, `c2f66cb3438fab9d6328a03925c9e4b37b379aa2`.
- Remote master was previously verified as `ec86176cb54db7d63407fc8debc9cd5103340779`; no merge/fetch/push performed. This verification copies files from working trees, not a new approved release.

Eight selected files were copied with SCP to disposable `/tmp/anjir-cc-primary.cQVeDi/`, then their local SHA-256 values matched a separate remote `shasum -a 256` reading. Source paths below are root-relative within the specified worktree; they are not claims that VPS master contains those versions.

| Worktree | Source | SHA-256 |
|---|---|---|
| so | `docs/intent/seat-occupancy.md` | `eaedaf25d44d41bc43a601380390f7e948371c2fcab6d0d5074baf34d2925950` |
| so | `docs/intent/so.md` | `271827e3fd783863343ae85aafb021abdbce430edad39b36b51b6544d94fbd5b` |
| so | `docs/decisions.md` | `884c8ef60fbf795cff9ff2cda22913af34324edc6fab2a66dea3ffc23dccd704` |
| so | `docs/specs/2026-09-30-anjir-so-design.md` | `eabf6188d68f98ff784faeb6fcc08f8e508cdbfcf01e6d210f92931024e61714` |
| rooms | `docs/specs/2026-09-26-anjir-rooms-design.md` | `a0e121adcd73ac132849e0aaf21461138da830f37777ebd4f9dc581856382a58` |
| master | `docs/evidence/spike-harness-pm/DECISION.md` | `0683f1ef0335ed5c1d5a1e5347776e4d1500306b7e16869c8c9381b197228532` |
| master | `docs/intent/fh-discussion.md` | `f3c4dbf17f3d9c1185b298030b2570773fc4320f1c969b1338acb4859cac888d` |
| master | `docs/process.md` | `9ec6bdbff99e10399fa52adcbe05bc082fef377beba6036edf95dc1a53821b2d` |

Read completely: Seat/Occupancy intent, SO note, Rooms behavioral spec, spike DECISION. Read targeted primary regions: SO spec §6; decisions rows named below; FH storage/ownership/lifecycle approvals (lines 290–444); process §§2.1–2.16. No claim of a complete SO specification/plan or eight-file independent review. Copied process source beyond the read range remains available for later exact routing checks. No source, configuration, ledger or live session was edited on mini.

## Verified inherited constraints versus remaining choices

### 1. Actor, Seat and parallel occupancy

**Verified:** `seat-occupancy.md`, "User words (2026-10-11)" and "Requirement changes", records user 18:32 requiring Actor for headless work and placing expertise in Seat, 18:37 approving thin Actor, 20:17 approving no-Actor refusal/override. It expressly supersedes 2026-09-27 no-persistent-Actor headless wording. SO note D2–D7/D13 and spec §6 make the concrete first-cut design visible.

**Correction for Pi:** headless team-Seat assignments need real Actor attribution as well as execution/source provenance. Model binding does not collapse Actor into model: multiple Actors may share a model, and same Actor may occupy project-scoped Seats across projects. Do not create a synthetic Actor from each runtime/run identifier merely to fill a field.

**Scope caveats:** SO has legacy Actor compatibility, live-session unknown-model/null-Actor cases, explicit no-Actor override, and outside-team-run exemption with diagnostic. These are concrete CC transition decisions, not a license for Pi to silently accept missing team attribution. The reviewed SO note still says D5 is pending, but later intent/decision row and spec rev 2.1 explicitly approve it. Use the newer source; do not edit the reviewed CC note.

**Parallel occupancy:** approved direction at 17:24 is per Seat kind, single/pool, not global uniqueness. SO note D10 and spec §6 O1 defer exact attribute/schema/cardinality/handover window to SO2. Earlier AC6 is now answered as direction, not implemented multiplicity. Pi tests must preserve AC1–AC5 and avoid accidentally deciding remaining cardinality through a schema constraint.

### 2. Project identity and Rooms

**Project:** user 17:31 delegates analysis; SO note D9 replaces alias-table proposal with tracked project ID, worktree lookup/fallback and explicit fork/origin-warning limits. This is delegated PM-selected/reviewed design, not an unreviewed unknown requiring the same user selection again. Pi adaptation must expose relevant limitations rather than invent a stronger clone/fork-separation guarantee. A different Pi identity mechanism would require a reasoned divergence, not erasure of delegated history.

**Rooms:** rev 4.1 is approved behavioral scope. Principles separate Room from Actor/runtime/workflow stage; Rooms are not simply task-stage labels or message containers. I1–I11 preserve epistemic status, scoped authority, traceable subjects, non-repetitive clarification and visible review completeness. §6.4 already requires reviewer ≠ author and revision-specific verdicts. These are inherited constraints, not genuinely OPEN behavioral semantics.

**Still deliberately OPEN:** §1/§8 excludes storage/schema/topology, Room↔conversation cardinality, Actor↔runtime representation, participation provisioning/entity, user representation, verdict/gate/hop location, culture composition/injection, transport, inter-Actor authority model, tracked-subject representation. Do not silently settle these to complete a design. SO's newer Actor/Seat direction refines the older provisional Rooms terminology; do not copy its provisional Actor=role definition over the separation approved later.

**Independence precision:** reviewer cannot be author is approved behavior; laundering authorship by changing runtime/Seat must not negate it. Exact source/context/model predicates and overrides remain Pi design details. Full capability-grant lifecycle is not established by a verdict belonging to a revision.

### 3. Config and ownership

**Verified supersession chain:** decision rows "FH order and config persistence revised" (line 90), "Configuration storage decided" (line 140), "Seat/Occupancy is cut in two and started" (line 265); FH "Storage decisions" user 10:08/10:10; SO D1.

**Already selected:** read-only versioned defaults, separate installation config.db, project file, CLI > env > project > config.db > defaults, explicit bootstrap/store overrides, user-principal configuration writes, state.db holds configuration hash rather than copied config, roster retirement via one-time import. AD2 splits stores by recovery goal; AD8 paired UI persona/agent CRUD without repeated terminal confirmation, sensitive policy/bootstrap remain terminal-only. Final configuration direction is not undone by deferral to SO2; first SO cut keeps roster behind `config.effective`.

**Ownership already resolved:** FH user 14:43 keeps DB operational handoffs separate from project Markdown artifacts, no automatic bidirectional merge/import. User 14:44 defines explicit closed/retired lifecycle and provenance-preserving deletion limits; 14:46 marker-proven per-entry installed-hook ownership and explicit install/uninstall only. Backup precedes GC; age alone never authorizes retirement/deletion. Older D0 references calling DB/Markdown ownership unresolved need correction.

**New Pi details:** runtime data directory realization, Node driver, migration/restore execution and package settings trust boundary still require design/tests. Inherited bootstrap paths do not authorize editing existing user settings, auto-importing roster, or reinstalling CC. Persona format/delivery remain SO2 OPEN; expertise-to-Seat supersedes older persona requirements.

### 4. Workflow, review and continuity

Process §§2.1–2.16 confirms evidence-based model boundaries, two blocking rounds per logical component requiring PM design review, mutation/risk-targeted verification classification, PM-only commits, recorded skip policy, changed-artifact re-review/hash guarding, scope-change sub-slice, calibrated blocking, first-pass → code review → QA. First-pass findings are inputs, not verdicts until PM/reviewer dispositions them.

CC model-routing guards/thresholds and Python mutmut commands are harness/language-specific; inherit safety intent rather than copy untested TS equivalents. Named-slice exceptions/delegations are not unrestricted Pi authority. Pi D-025 already supplies scoped minimal-HITL direction; do not reopen routine delegation or import SO-only reviewer exceptions.

**Still new/OPEN:** retry/replacement/stall numeric budgets, exactly which Pi independence dimensions enforce provenance, cancellation/late-result fencing, checkpoint consistency/durable wakeup, proactive Pi thresholds. Two design-blocking rounds is not permission for two blind transient retries. Process §2.11 waits for active jobs at CC refresh; Pi's active-result checkpoint design must explicitly adapt this rather than claim CC proves the race safe.

### 5. API ownership and release authority

Pi already agrees one explicit scheduler/write owner (D-020/SPEC A-07); do not mark that principle OPEN just because CC is multi-writer. Its lock/generation/recovery mechanism is still a design/test question. Public DTO errors/revision/idempotency/snapshot/epoch details remain additional Pi contracts. No full event-sourcing or distributed architecture inferred.

User/agent separation and explicitly scoped authority are inherited constraints. Pairing implementation and cross-Actor grant lifecycle remain distinct pending designs. Existing merge/user gating and prepared-PR sequence do not resolve all future Pi PR/push/tag bundle semantics; release target/grant granularity stays D0-09 review. Preparation authorization is not release approval.

### 6. Spike and evaluation gates

Full spike document confirms NO-PRIMARY, negative-control/non-baseline T3 and mandatory prerequisites before further experiments/holding PM Seat: identical contract, passing baseline before model comparison, model-vs-harness separation, request-first deletion and containment proof. This does not block preparation or authorize experiments.

Unresolved contradictions remain in that document: hierarchy eliminates Pi on C4, verdict marks C4-Pi not applicable; "Next" calls T3 floor reference, instrument section explicitly denies that. Preserve contradiction and final NO-PRIMARY; do not opportunistically select a primary or call invalid T3 calibrated baseline. Existing honest-mistake containment is not a malicious-process sandbox. Whole-worker OS mechanism and evaluation task/model/cost/fixture execution remain separate pending gates.

## 2026-10-14 M-1/M-2 delta recheck after external GLM review

The acquisition table above remains the original historical eight-file snapshot, not current SO working-tree hashes. Rechecked through read-only `git log`, `git diff --name-only`, and the complete diffs of all changed files between historical SO `eda4e866edf0de77f5831cc4695ae3a896ae2730` and review-time `211febf8dee940cce0ee23bb8642d17921aced71`:

| Ref | Source movement / scope |
|---|---|
| `338536a864bb9b5ef20caeb27b891899aa770898` | 2026-10-14 Seat/Occupancy user words and decision row: interactive Pi developer/manual file exchange, GLM plan review, no literal dry run, **slice-SO-only**; general process unchanged and no Pi-adapter order |
| `e89d3c625f0e4318b6dfe6bbf767046810892b73` | Dispatch-era SO plan revision 2; baseline-test ownership/sequence changes, not new product approval |
| `211febf8dee940cce0ee23bb8642d17921aced71` | Reviewer export/current observed SO tip; later plan revisions/design-review records and reviewed-plan row, no implementation code change |

Exactly three changed paths: `docs/decisions.md`, `docs/intent/seat-occupancy.md`, `docs/plans/2026-10-11-anjir-so.md`. Complete diffs read, including plan baseline-identifier/test-ownership, context/refresh task ownership and sweep/gate refinements. `anjirlib`, `docs/intent/so.md` and SO spec rev 2.1 are unchanged across these commits. Master remains `ec86176cb54db7d63407fc8debc9cd5103340779`; Rooms remains `c2f66cb3438fab9d6328a03925c9e4b37b379aa2`.

**Conclusion:** the design/bundle inheritance claims were re-checked against this complete source delta and are unaffected. The SO-specific routing/dry-run exception stays slice-only, not a Pi-product override. Plan review progress is not completed SO implementation. This is targeted delta verification, not a new full SO plan/spec review, runtime/CC suite rerun, or clean-working-tree guarantee.

[External GLM report](CC-PM-D0-GLM-REPORT.md), SHA-256 `0bc1108addd389b4fc9320a64a0bea155a60e522ab56ece4a18e08c82b92473e`, independently checked inheritance at `211febf` and requested these source anchors. It explicitly did not directly read ref `338536a` or recompute source-export hashes; the author's complete diff inspection above covers that source-delta gap, not all other reviewer omissions. See [review record](CC-PM-D0-REVIEW.md) for provenance and remaining review/authorization boundaries.

## Reduced review queue for D0-08/09

1. Adapt inherited identity/Room behavior/config/process, documenting any deliberate divergence. Do not ask again whether these approved constraints exist.
2. Keep deliberately open Room participation/storage/topology/grant details and exact single/pool/handover shape explicit; determine bounded F0 deferral without covert schema choice.
3. Review Pi-specific execution/outcome/independence predicate, checkpoint/recovery, idempotency/event contracts, owner locking, retry/stall mechanism and values.
4. Review real-user auth/release-action granularity, driver/platform/data-path realization and containment enforcement.
5. Select/freeze representative evaluation task and calibrated protocol only at its authorization gate.

Formal D0 design may now consume this reduced queue. Nothing in this source verification is a PASS for SO/Rooms implementation, runtime adapter, benchmark, containment, actual worker skill delivery or F0 production work.
