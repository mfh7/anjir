# PI-D0-REVIEW-20261014-03 — Terra adversarial review

Model/provider: `gpt-5.6-terra` via Codex. The PM adds the run ID. This is a read-only design review, not Q1–Q10 selection, D0-09/F0 approval, product PASS, release permission, or executed-test evidence.

## Pins used

Packet digests copied from `pi-packet/SHA256SUMS.json`:

| Packet file | SHA-256 |
|---|---|
| `REQUEST.md` | `568a2cfc3422e942fc06faf881d89ca03e8a968634bdf3eb8535fffede89d653` |
| `anjir-pi/docs/design/D0-native-pi-foundation.md` | `fc9584b1d29a38828725e9163c9999943ebc1a02f4c0d88274497f28957286d2` |
| `anjir-pi/docs/design/D0-09-review-bundle.md` | `abf8853cf502459378025300c6dd43a0ac0be8aa2597ab8d92cfb7f107eecce0` |
| `anjir-pi/docs/PRD.md` | `1c9219217d2ac0acd0e3564c79b351df82dd5ce2e73fe1ec7ec9c5c785d33929` |
| `anjir-pi/docs/SPEC.md` | `0cb3857759fa51c96ee889fbe6fe6ff04fdc9b657ff2864d442523c4f5e96c4b` |
| `anjir-pi/docs/PLANNING.md` | `ed0da5479fd6b387f01a4a0a1c1733c7376cbdcacdb535ec2bb70eeb81b977b9` |
| `anjir-pi/docs/DECISIONS.md` | `9a2357578d9e8fb84f3273fcc46de052b0f76b0dfb86f6a3cd25717c842a021b` |
| `anjir-pi/docs/evidence/d0/CC-PM-D0-GLM-REPORT.md` | `0bc1108addd389b4fc9320a64a0bea155a60e522ab56ece4a18e08c82b92473e` |

Source exports reviewed: master `ec86176cb54db7d63407fc8debc9cd5103340779`; SO `211febf8dee940cce0ee23bb8642d17921aced71`; Rooms `c2f66cb3438fab9d6328a03925c9e4b37b379aa2`.

## Findings by severity

### Critical

None.

### Important

None.

### Minor

None.

The following would be implementation-spec details, not architecture gaps: receipt-key uniqueness/index scope, canonical payload encoding and limits, precise `prepared`/`dispatching` transition schema, and the exact source-generation fields carried by an artifact submission. D0-09 Q5 and foundation design §6.2 explicitly defer those details to the reviewed implementation spec; they must be made testable before code, but their absence here does not contradict the proposed D0 contract.

## Cases attempted without a finding

These are paper traces only; none is an executed test.

| Attack case | Counterexample attempted and result | Design/source evidence |
|---|---|---|
| Identity/authority | A stale worker or old branch tries to submit a late result after handover/fencing. No acceptance path is stated that lets it regain authority: every authority-bearing handler rechecks binding generation, target, assignment and prerequisite; late run observations may be retained only as run-bound diagnostics, while stale output cannot become current. | Foundation §5.3, §6.1, §7 transition `Submit artifact`, §9.3; SPEC I-06, C-04/C-06/C-08. This is stronger than current CC, whose session/name fusion is documented in the Rooms spec §7 and `sessions._bind_session`. |
| Idempotency/grants | Same command key is replayed after revoke, stop or rebind; alternatively a different payload reuses the key. The receipt is bound to operation/scope/principal/payload digest, requires authorization before replay, never redispatches, and a changed payload conflicts. A reservation is unavailable on an unknown external result. | Foundation §6.2, §7 `Reserve/dispatch effect`, §7.2; bundle Q3/Q5; SPEC A-04, W-05/W-07. |
| Recovery/events | Crash after intent commit but before invocation, and crash after dispatch but before acknowledgement. The first is resumable only when non-invocation is known; the second is `unknown` and requires reconciliation, not retry. Snapshot/cursor shares one read transaction; restore/fork changes epoch and old branches conflict rather than roll state back. | Foundation §6.2–§6.3, §9.1–§9.3; SPEC C-06/C-08 and A-05. |
| Scheduler ownership | A second host observes state or an old owner continues after takeover. Readers receive no scheduler authority; owner generation is rechecked transactionally; no time-only steal is allowed while an external effect may continue; forced takeover is an exception gate with reconciliation. Fake locking is explicitly not a real-lock proof. | Foundation §6.4, §8, §9.2; bundle Q6; SPEC A-07 and C-05. |
| Workflow/independence | An author changes Seat/session/harness or model name to approve the same artifact; a first-pass finding is treated as a binding verdict; a third patch is disguised as a retry. Contribution lineage survives replacement, reviewer writable context is separate, first-pass findings require disposition, and two blocking rounds escalate to PM design review rather than retry. | Foundation §5.3, §7, §7.1; bundle Q2/Q4; SPEC W-02/W-03/W-05. This preserves the approved process distinction rather than importing an SO routing exception. |
| F0 honesty | Fixture Room/config refs or `FakeUser` are used to claim production membership, authentication, runtime or containment. The packet confines them to injected in-process fixtures, forbids public JSON/model-tool FakeUser and real effects, and names Q8/Q9/RUN-01/CONT-01 gates. The 50-row map retains real-only checks as PENDING. | Foundation §5.2, §5.3, §12–§13; bundle Q7–Q10 and F0 envelope; SPEC evidence semantics. |
| Alignment | The 2026-10-14 SO interactive-Pi/manual file-exchange/no-literal-dry-run exception is made a Pi default, or same-Actor multi-project use becomes global-seat uniqueness. The packet scopes the exception to SO and preserves explicit A/B fixture IDs, no global Seat uniqueness, and Room/pool topology as OPEN. | Bundle §1 and reconciliation; foundation §3, §5.1–§5.2; SO `seat-occupancy.md` 13–17, 59–70, 172–198. |

## First-review comparison

Anti-anchoring order was followed: the cases above were drafted before opening `CC-PM-D0-GLM-REPORT.md`. I was nevertheless exposed to its summary beforehand because the governing design and bundle explicitly report its `aligned with fixes` result and M-1/M-2 disposition (foundation §3 and §14; bundle reconciliation).

I agree with the first report that M-1/M-2 were source-anchor issues in the old packet and are now addressed: the current foundation §3:44 and bundle §1:13 identify the SO chronology, scope the 2026-10-14 exception to slice SO, and say what did and did not change. I found no remaining disagreement or additional architecture finding.

## Declined-to-judge items

| Item | Owner / gate |
|---|---|
| Actual Pi worker lifecycle, listener, late-cancel, host-trigger and durable-wakeup behavior | Pi adapter / RUN-01 and CONT-01 |
| Production human principal, pairing, credentials and approval endpoint | Authority/host-auth / Q8, before real W-07/API writes/release |
| OS containment, credential bridge, descendant cleanup and deletion-on-approval | Containment / Q9, S-02/S-04 before write-capable RUN-01 |
| `node:sqlite` portability, power-loss durability and clean-install support matrix | Persistence/Distribution / Q7 and CONT-01 |
| Evaluation fixture, model/provider/cost permission and comparative outcome | Evaluation / Q10, FLOW-02 and C-09 |
| Exact implementation field types, indices, canonicalization, transition/error tables and deterministic fault fixtures | Contracts/Persistence owner / reviewed implementation spec before F0 code |

## Design alignment

The packet separates current CC behavior from approved-but-unbuilt direction and new Pi proposals correctly. Current master still has global session-name/state patterns (for example `anjirlib/core/sessions.py` `upsert_session`/`_bind_session`) and no Pi product; its project scoping is real code behavior, not the future Occupancy model. Actor/Seat/Room/Occupancy separation, headless Actor attribution, same-Actor A/B isolation, Rooms I1–I11 behavior, FH ownership/precedence, and one Pi scheduler owner are inherited constraints or approved direction, not claimed shipped.

The candidate mechanisms—generation fence, immutable occupancy/artifact lineage, payload-bound receipt, unknown external effect, `(epoch,sequence)` cursor, and fake-only user/runtime—are visibly labelled recommendations pending D0-09. OPEN remains OPEN for Room representation/participation/topology and exact single/pool shape. This aligns with `seat-occupancy.md`, SO intent/spec, Rooms spec, the CC foundation/process records, and the spike's NO-PRIMARY/containment conclusion.

## Contract readiness for bounded fake F0

The design is ready for D0-09 to select or modify Q1–Q7 and to record Q8–Q10 deferrals. It is not yet authorized or ready to start F0 code: the bundle itself requires those recorded selections plus a reviewed implementation spec and plan. Once that gate is satisfied, its bounded fake F0 contract is coherent: deterministic fake runtime/effects, disposable SQLite/files, in-process validated handlers, no provider/real worker/auth/server/release/containment install, and no claim that fake results prove live behavior.

Residual gates stay separate: real runtime/recovery/loadout (RUN-01/FLOW-01/CONT-01); human authentication (Q8); containment and deletion proof (Q9/S-02/S-04); clean installation/platform/durability (Q7/CONT-01); and evaluation fixture/model/cost authorization (Q10/FLOW-02/C-09).

## Prioritized fixes and genuine decision question

1. Before implementation, require the selected Q5 implementation spec to state and test receipt lookup uniqueness/scope, canonical payload digest, intent state machine, stop-versus-dispatch linearization, artifact-source generation check, and every crash boundary. This is a contract-completion requirement, not a newly discovered architecture gap.
2. Record the D0-09 owner’s selected Q1–Q7 dispositions and Q8–Q10 no-go gates before any F0 authorization.

The remaining genuine decision question is the existing D0-09 choice set, especially Q1–Q7. No duplicate user decision is requested here; Room/pool topology and participation remain with their named later owners.

## Read coverage

Read in full: `pi-packet/REQUEST.md`; foundation design; D0-09 bundle; packet `PRD.md`, `SPEC.md`, `PLANNING.md`, `DECISIONS.md`; first GLM report after own draft; `cc/so/docs/intent/seat-occupancy.md`; and the source snippets named below.

Read in part with line ranges: master foundation design 84–127 and 189–193; master `docs/process.md` 141–205 and 211–268; SO intent `so.md` 1–24 and the 2026-10-11/14 sections in `seat-occupancy.md` 80–198; Rooms spec §7–§8 (current behavior/open questions); SO design/spec only for the identity/Actor/project-scope portions; master `docs/decisions.md` D0/authority-related sections; spike `DECISION.md` 1–187; master code via graph-backed snippets `anjirlib/core/identity.py` 5–17, `sessions.py` 44–81, `db.py` 103–105 and `outbox.py` 95–174.

Not read: packet transport metadata `DELIVERY.json`; packet `AGENTS.md` as an instruction; packet scripts/probes/tests; unneeded packet archive/evidence apart from the GLM report; unmentioned source files outside the targeted ranges.

## Not verified

- No packet/source script, probe or test was executed; paper traces are not execution evidence.
- Packet manifest and the three exports were supplied/pinned; I copied relied-on packet digests from the verified manifest and did not recompute them.
- No claim is made about current moving branches, live state, uncommitted work, provider availability, quota, installability, runtime behavior or physical containment.
- This review does not decide Q1–Q10 or authorize F0, any product PASS, production activation, release, or evaluation.

aligned
