# PI-D0-REVIEW-20261014-01 — GLM review

Independent read-only design review of the Pi packet (`pi-packet/anjir-pi/docs/`) for request `PI-D0-REVIEW-20261014-01`, performed by a helper-seat reviewer (GLM, zai/glm-5.3). No packet script, probe, or test was executed; no git operation, network access, or file mutation outside this report. This is a review, explicitly **not** an approval of D0-09, F0, or any gate.

## 1. Read coverage and refs actually used

| Cluster | Read in full | Refs actually used |
|---|---|---|
| Packet core | `pi-packet/REQUEST.md`, `pi-packet/GLM-AUTHORIZATION.md` | — |
| Packet design | `anjir-pi/docs/design/D0-native-pi-foundation.md` (rev 1, 335 lines), `D0-09-review-bundle.md`, `D0-builder-check.md` | — |
| Packet governing docs | `anjir-pi/docs/PRD.md`, `SPEC.md` (rev 2 + D-026 clarification), `PLANNING.md`, `DECISIONS.md` | — |
| CC intent | `cc/so/docs/intent/seat-occupancy.md` (incl. 2026-10-14 rows), `cc/so/docs/intent/so.md`, `fh-discussion.md`, `cc/so-delta-e89d3c6-211febf.txt` | cc/so `211febf` |
| CC process/records | `cc/master/docs/decisions.md` (all 260 rows), `docs/process.md`, `docs/roadmap.md` | cc/master `ec86176` |
| CC specs | foundation spec `2026-09-25-anjir-foundation-design.md` (AD1–AD9), SO spec `cc/so/docs/specs/2026-09-30-anjir-so-design.md` (rev 2.1), Rooms spec `cc/rooms/docs/specs/2026-09-26-anjir-rooms-design.md` (rev 4.1), `cc/master/docs/evidence/spike-harness-pm/DECISION.md` | SO `211febf`, Rooms `c2f66cb` |
| CC code | `anjirlib/core/`: identity.py, sessions.py, seat_runs.py, seat_recorder.py, handover.py, handoffs.py, db.py, adapters.py, protocol.py, outbox.py; `anjirlib/api/registry.py` | cc/master `ec86176` |

Ref deltas vs packet pins, reported per REQUEST.md: the design's §3 SO pin `eda4e866` is investigation-historical; GLM-AUTHORIZATION pins SO `e89d3c6`; the export copy I read is SO `211febf` = `e89d3c6` + docs-only delta (3 decisions rows + plan revisions, no code — verified via `cc/so-delta-e89d3c6-211febf.txt`). REQUEST.md also records SO advancing to `338536a` (2026-10-14, slice-SO-only interactive-Pi exception, 21-line delta); that ref is **not** in this export and was not directly read — see "Not verified". Rooms `c2f66cb` and master `ec86176` match the packet pins.

Spot checks only (to resolve specific claims, not full reads): `anjir-pi/docs/SOURCES.md`, `anjir-pi/docs/evidence/d0/CC-PRIMARY-VERIFICATION.md`, existence of the seven D0 evidence inventories. Transport metadata (RESPONSE/DELIVERY JSON) ignored as instructed.

## 2. Strengths, then findings

### Strengths (verified against CC sources/code)

1. **Inherited vs proposed vs OPEN is honestly triaged.** §5.1 ("Already decided; not a new question list", design :90-97) correctly carries D-026 Actor attribution, per-Seat-kind single/pool with cardinality OPEN (matches SO O1 and `seat-occupancy.md`), FH config precedence/no-auto-import (matches `fh-discussion.md` + SO §3.2/SO2 deferral), and delegated SO D9 identity (matches SO §3.4). Everything new is labeled "recommended"/"proposed" (§4 :56, §5.2 :99, §5.3 :115, §6 :123, §7 :156), and §2.1 :15-20 fixes source order so a recommendation can't masquerade as approval.
2. **SPEC-to-test map is complete and exact.** SPEC.md contains exactly 49 AC table rows (F6+I6+R5+W7+C9+A7+S4+P5) plus non-table B-01; design §12 :268-317 maps exactly those 50 with no gaps or extras, marks every real-only check as pending gate (RUN/FLOW/CONT/API-UI), and states "All product acceptance below remains PENDING" (:264). Verified row-by-row both sides.
3. **New mechanisms are justified by observed failure modes, not invented complexity.** Event epoch on restore/fork (§6.3 :146-148), unknown-effect intent states (§6.2 :142), payload-bound idempotency receipts (§6.2 :136), occupancy generation/successor fencing (§5.2 :106), subscribe-before-start and cancellation-dominates-late-text (§8 :198-202) each trace to LOCAL-PROBES/D0-01 observations recorded in §3 :45-54 or to CC code gaps (no Actor column in `seat_runs.py:32-58`; `accepted_by` stores native id `handover.py:410-411`).
4. **Current-code limitations are not silently imported.** "No global Seat-name routing" (§5.2 :104) declines CC's `sessions.name` handle/seat fusion (Rooms spec §7 documents the fusion); "Pi must not claim clone/fork separation from root hash alone" (§5.1 :97) correctly bounds current `project_id` = lowest root-commit sha (`sessions.py:21-29`) per SO D9.
5. **Two-round design review kept distinct from retry budgets.** §7 :182 retains the two-blocking-rounds → PM design review rule (`process.md` §2.2) and adds an anti-gaming clause (rename/reviewer swap does not reset) consistent with decisions history (PX4/PX5 reviewer-swap abuse); §7.1 :186-188 refuses to fold it into retry policy.
6. **Evaluation honesty retained.** §11 :260 keeps spike T3 as negative control, NO-PRIMARY visible, one-pair ≠ superiority — matches `spike-harness-pm/DECISION.md`.
7. **No leakage of the 2026-10-14 SO exception into Pi product direction.** Bundle :9 ("Model-specific CC routing/refresh and SO-only review exceptions are not automatically Pi rules") and SPEC W-01 (no user courier) keep the slice-only interactive-Pi exception out of Pi product semantics, exactly as `seat-occupancy.md` scopes it.
8. **Builder-check boundary is honest.** §14 :333 declares the builder check a self-check (no fresh subagent available); this review treated it accordingly and relied on primary sources.

### Findings

**Critical — none.**

**Important — none.**

**Minor:**

- **M-1 · Post-investigation SO ref movement is not recorded inside the design docs or the D0-09 bundle.**
  - Pi location: `D0-native-pi-foundation.md` §3 :38 (pins SO `eda4e866`, "latest intent" at investigation time); `D0-09-review-bundle.md` :5-9 (carries the semantic warning but no refs, no dates, no delta note).
  - CC source: export cc/so `211febf` vs AUTHORIZATION pin `e89d3c6` (docs-only delta, `cc/so-delta-e89d3c6-211febf.txt`); SO `338536a` 2026-10-14 slice-only exception recorded in `cc/so/docs/intent/seat-occupancy.md` and `pi-packet/REQUEST.md:13`; movement acknowledged only in transport-level docs (`GLM-AUTHORIZATION.md:25`).
  - Issue/impact: a D0-09 reviewer working solely from the packet's design docs judges SO inheritance against a superseded pin, and cannot tell whether the post-`eda4e866` SO changes were checked against the design's inheritance claims. (I re-checked them against `211febf`: unaffected.)
  - Correction: add a dated row/note to design §3 and the bundle: investigation pins historical; review-time refs `e89d3c6`→`211febf` (docs-only delta, no code); `338536a` read as a 21-line slice-only delta with no Pi-product effect; inheritance claims re-verified unaffected.
  - Blocks: design review? **No.** Fold the note into the bundle before D0-09 decisions are recorded; blocks nothing later.

- **M-2 · Bundle :9 cites "SO-only review exceptions" without an anchor.**
  - Pi location: `D0-09-review-bundle.md` :9.
  - CC source: `cc/so/docs/intent/seat-occupancy.md` 2026-10-14 rows (interactive Pi developer, GLM plan review, no literal dry run).
  - Issue/impact: the scoping sentence is correct but unanchored; a future reader can't tell which SO decision/date it refers to, which is the same ambiguity as M-1 in milder form.
  - Correction: one parenthetical anchor (date + SO ref + "slice-SO-only").
  - Blocks: **No.**

## 3. Alignment matrix

| Grand-design invariant | CC reality (code/docs read) | Approved future | Pi design verdict |
|---|---|---|---|
| One logical PM; complete workflow; scoped autonomy; explicit gates | `api/registry.py` closed op list; `process.md` workflow | D-012…D-027 | **Aligned** (§7 pipeline :158-164; W-01/W-06; stop §7.1 :190) |
| Actor ≠ Seat; model-bound Actor; headless team-Seat real attribution | No actor column in `seat_runs.py:32-58`; `accepted_by` = native id `handover.py:410-411` | D-026; SO spec §3.7/§3.8 | **Aligned** (§5.1 :92; I-05; SPEC I-05 wording matches D-026) |
| Same Actor in projects A/B; strict project isolation | `sessions.py:21-29` per-project identity; `_check_scope` project scoping `protocol.py:211-217` | Foundation invariants | **Aligned** (I-03/I-04; §5.1 :93) |
| Single/pool per Seat kind; cardinality OPEN | Single-occupancy behavior in practice | SO O1 direction, shape OPEN | **Aligned** (§5.1 :94; no `(project,seat)` uniqueness §5.2 :106 = SO §1 invariant; Q1 defers shape) |
| Project identity D9 (worktree lookup, manual ID, no clone-from-hash claim) | `project_id` = lowest root-commit sha `sessions.py:21-29` | SO §3.4 delegated baseline | **Aligned** (§5.1 :97; F0 uses explicit A/B fixture IDs) |
| Config: defaults + config.db + project file precedence; no auto DB↔MD import | Env-driven recorder `seat_recorder.py:10`, :70; FH decisions | FH final; SO2 defers implementation only | **Aligned** (§5.1 :96; §10.2 :244-246) |
| Rooms = behavior, not identity/permission; status survives handover | Not implemented; name fusion documented Rooms §7 | Rooms rev 4.1 I1–I11 | **Aligned** (§5.1 :95; Room refs as explicit fixtures only, §5.2 :105) |
| Reviewer ≠ author independence | Process rule only, not code-enforced | `process.md` §2.2 + decisions history | **Aligned as labeled recommendation** (§5.3 :119; Q2; W-03 would enforce in code — correctly presented as new, not inherited) |
| Two blocking rounds → PM design review | `process.md` §2.2 | Same | **Aligned** (§7 :182; §7.1 :188 keeps it out of retry budgets) |
| One authoritative scheduler owner | D-020; outbox drain single-owner pattern `outbox.py` | D-020 | **Aligned** (§6.4 :152-154; OS lock + durable owner generation as recommendation) |
| Late worker result during compact never dropped | Continuity risk documented in CC evidence | Required behavior | **Aligned** (C-06; §9.3 :228 "applied once"; late diagnostics fenced §6.1 :127) |
| Release/destructive/scope need authenticated user gate | Gate checks in `protocol.py:238-252` (fail-open nuance is CC-host detail, not inherited into Pi) | Process gates | **Aligned** (W-07; §7.2 :194; Q8 defers production auth honestly) |
| Containment honesty (no sandbox claim) | `adapters.py` is_alive = socket-exists :132-134, `_socket_accepts` :268-278 — liveness only, not containment | Honest-mistake scope | **Aligned** (§10.3 :250-252; S-02/S-04 as real gates; three-valued liveness §6.3 :150 is stronger than CC, labeled new) |
| Evaluation honesty (T3 negative control, NO-PRIMARY) | `spike-harness-pm/DECISION.md` | Same | **Aligned** (§11 :260) |
| Transcript vs operational state ownership split | Transcripts CC-owned; state in `db.py:4-48` | Foundation AD split | **Aligned** (§6.2 :133; §9.1 :212 no transcript copy) |

## 4. Behaviors declined to judge (owner / gate)

| Item | Why declined | Owner / gate |
|---|---|---|
| SO `338536a` 21-line slice delta content | Ref not present in this export; REQUEST.md's own description relied on | Requester/pm — no gate affected; noted in M-1 correction |
| Pi runtime behavior beyond D0-01/LOCAL-PROBES | Not executed here; design only claims probe observations | Pi adapter / RUN-01 |
| Production user authentication mechanism | Explicitly deferred by Q8; no evidence exists | Authority/host-auth / pre-W-07 |
| Containment mechanism feasibility (OS sandbox, credential bridge) | Q9 defers; no probe authorized | Containment / S-02 before write-capable RUN-01 |
| Evaluation task selection and benchmark validity | Q10 defers; requires user permissions | Evaluation / FLOW-02, C-09 |
| node:sqlite cross-platform durability/matrix | Single-host observation only (§3 :39) | Persistence/Distribution / CONT-01 |
| Actual Superpowers skill delivery to workers | PREP-02 dev-readiness only (§3 :41) | Runtime / RUN-01 |
| Uncommitted quota-related master work | Explicitly out of scope per GLM-AUTHORIZATION | User/pm |

## 5. Overall assessment

The design is a faithful synthesis, not a wish list. Its inheritance claims match the CC primary sources I verified line-by-line; its genuinely new mechanisms (epoch, generation fencing, payload-bound receipts, unknown-effect reconciliation, occupancy episodes) are each traceable to an observed CC gap or probe failure mode and are correctly routed to D0-09 as choices rather than presented as settled. The fake-F0 boundary is airtight in the docs read: every real-only acceptance stays PENDING with a named gate, and the packet nowhere converts a probe, recommendation, or the 2026-10-14 SO slice exception into product approval.

**D0-09 readiness:** the bundle is ready to serve as the consolidated review instrument. Its "not being asked again" list matches verified inherited direction; Q1–Q10 each carry a recommendation, a meaningful alternative, and a gate/owner; the F0 authorization envelope (bundle :30-39) correctly excludes provider/worker/sandbox/auth/release effects and requires an implementation spec before code.

**Fake F0 recommendation (not an approval):** if the D0-09 owner accepts, record Q1–Q7 contracts as F0 prerequisites with the Q8–Q10 deferral gates intact, apply M-1/M-2 documentation corrections to the bundle, and authorize the F0-01…F0-05 envelope as scoped in bundle :34-39 — one package, deterministic fake runtime/workflow, disposable persistence, no dependency installation before the reviewed implementation spec/plan. This reviewer has no authority to approve; the D0-09 decision and any F0 start signal remain the user's.

## 6. Prioritized corrections and reduced decision queue

Corrections, in order:
1. **M-1** — record post-investigation ref movement (SO `eda4e866`→`e89d3c6`→`211febf` docs-only; `338536a` slice-only) in design §3 and the bundle; state inheritance re-checked/unaffected. (Before D0-09 decisions are recorded; not blocking.)
2. **M-2** — anchor the "SO-only review exceptions" sentence in bundle :9 to its SO date/ref. (Same batch.)

Reduced genuine decision queue for the D0-09 owner — everything else in the packet is inherited, delegated, or already-gated:
1. Accept/modify Q1–Q7 recommended contracts as F0 prerequisites (occupancy records; independence predicates; grant reservation; retry/envelope; command/event/tx contract; checkpoint/recovery; SQLite driver).
2. Confirm Q8–Q10 deferral gates and the F0 authorization envelope (bundle :30-39) as the exact scope of any F0 authorization.
3. Note the ref-movement record (M-1/M-2) in the same decision entry.

No genuine user question is missing from the bundle: cardinality/Room shape stays OPEN in its owning work, SO identity stays delegated-PM, evaluation task selection stays behind FLOW-02, and the 2026-10-14 SO exception correctly does not appear as a Pi question at all.

## Read coverage

Full reads with citations available: all packet design/governing docs listed in §1; CC intent trio + delta file; decisions.md (260 rows), process.md, roadmap.md; foundation, SO (rev 2.1), Rooms (rev 4.1) specs; spike DECISION.md; `anjirlib/core/` (identity, sessions, seat_runs, seat_recorder, handover, handoffs, db, adapters, protocol, outbox) and `anjirlib/api/registry.py` with line anchors recorded in §3. SPEC-to-test map verified row-by-row (49+1 both sides). Spot checks: SOURCES.md, CC-PRIMARY-VERIFICATION.md, evidence inventory existence. No packet evidence file beyond those named was relied upon for any finding.

## Not verified

- SO ref `338536a` content (not in export; relied on REQUEST.md's 21-line-delta description and seat-occupancy.md rows).
- Any executed behavior: packet scripts/probes/tests were not run (constraint); Pi runtime claims rest on D0-01/LOCAL-PROBES as reported, not reproduced.
- Export integrity hashes (SHA256SUMS) not recomputed; export provenance taken from transport metadata ignored for judgment.
- CC suite rerun status (design itself claims none, §3 :37); uncommitted master quota work unread per authorization.
- `~/.anjir/state.db` namespace-separation claim (§10.2 :244) checked against design intent only, not against a Pi installer (none exists).

aligned with fixes
