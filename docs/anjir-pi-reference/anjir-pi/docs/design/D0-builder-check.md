# D0 design — builder self-check

Status: **author self-check only**, not an independent builder/code review or D0 approval. Installed Superpowers v7 `brainstorming/builder-check-prompt.md` was read. No subagent tool available; no new provider/reviewer run launched. Target: [D0-native-pi-foundation.md](D0-native-pi-foundation.md), revision 1.

## Boundary

Question: could a builder prepare a bounded implementation spec/plan without guessing consequential intent? This is a design/review packet, not an approved implementation plan; exact schemas/types/SQL/test commands must be fixed in the implementation spec before a developer run. Product acceptance remains pending. Review judges requirement/authority/provenance and the fake-versus-real boundary; it does not claim sandbox or host-runtime proof.

## Ranked consequential questions

| Rank | Question / why a wrong guess matters | Resolution in design / remaining gate |
|---|---|---|
| 1 | Does the older I-05/no-persistent-Actor wording permit headless team work with no Actor? That would violate later user direction and distort attribution | Reconciled SPEC I-05/PRD/PLANNING with D-026. Real assigned Actor + immutable execution source; do not fabricate Actor from a run. CC exemptions are explicit adaptation work, not silent missing attribution |
| 2 | Will the minimal Room/occupancy schema covertly pick provisioning, topology or exclusivity? That would settle user-deliberate OPEN questions | Design §5.2 and Q1 bound F0 to explicit fixture refs/catalog, no default Room/provisioning/pool semantics or global Seat uniqueness. Full I-01/A-06 behavior still real-composition pending; deferral requires D0-09 approval |
| 3 | Can a fake authenticated-user fixture or local tool flag become production approval? That would bypass W-07 | Test-only injected principal outside public DTO; no production auth endpoint/real release executor in F0 (§5.3/Q8). Actual host/user boundary remains required before live actions |
| 4 | What happens after an external effect may have started but its acknowledgment was lost? Repeating could duplicate release/worker side effects | Durable dispatching/unknown/reconciliation; reserve grant with effect intent; unknown does not free a retry; replay receipt never redispatches (§6.2/§7.2). Stable effect correlation/reconciliation must be specified/tested; fake test is not external exactly-once proof |
| 5 | Do stale replayed commands check current authority, and does expected revision make legitimate receipt replay impossible? Wrong ordering can leak data or mutate twice | Schema/scope/current authority before receipt return; same principal/scope/payload digest required; expected revision applies to new mutation; stale authority denied even on replay (§6.2). Exact errors/canonicalization become implementation-spec contract |
| 6 | Does single scheduler ownership rely on a PID/time lease that can be stolen while old work continues? That can double dispatch | D-020 principle retained; recommend real OS lock + durable generation, no PID/time-only takeover; F0 fake owner then real multi-process/reload gate (§6.4). Actual lock mechanism cannot be claimed implemented by fake tests |
| 7 | What if compaction returns empty text or a result arrives after checkpoint? That can lose obligations or fake resumed success | Nonempty critical coverage, digest/cursor, late-result replay, authoritative current whoami/gates; listener retained; failed compact cancels, no summary grants (§9). Actual actionable-context wakeup/transition remains CONT-01 |
| 8 | Are two blocking rounds a retry cap? That can let repeated design failure loop or silently waive review | Explicit inherited PM design review per logical component; numeric runtime limits separately parameterized, missing policy no automatic replacement (§7.1/Q4) |
| 9 | Which config owns Actor/Seat/Room refs, and can project text relocate host state? Wrong defaults may overwrite CC data or grant untrusted policy | Read-only injected F0 Config catalog; final config store/precedence inherited, no roster import; separate Pi namespace and trusted setup/path allowlist before real install (§10.2). Exact namespace/bootstrap/platform paths await scoped realization, not implicit reuse of CC home |
| 10 | Does native Pi SDK require unconfined in-process workers? That would negate containment | Native SDK may run inside isolated worker host; thin PM adapter is not worker sandbox; no governed write-capable worker before S-02/S-04 (§8/§10.3/Q9). Mechanism/network/auth bridge unresolved and blocks live writes |
| 11 | Does new master change fixture/benchmark pin or turn invalid spike T3 into baseline? That would invalidate comparison | Fixture pin remains c2251a4 candidate; NO-PRIMARY/T3 calibration exclusions retained; candidate task/fault setup and provider execution separate gate (§11/Q10) |

## Author fixes and decisions deferred

Self-check clarified fake Room/config deferral, real Actor wording, target-artifact authorship versus merely referenced upstream inputs, receipt/auth/revision ordering, grant reservation/unknown-effect recovery, restore epoch, missing-policy retry behavior, actual OS owner proof versus fake lock, active-work drain/late replay, and SDK worker-host containment compatibility. Late result ingestion remains an authenticated run observation under the current scheduler after occupancy fencing; it cannot accept stale work or restore old authority. Required future race tests are not called observed PASS. These are recommendations/contract clarifications for review, not user-selected implementation.

Questions Q1–Q7 require a scoped D0-09 selection so a builder can write a concrete implementation spec. Q8–Q10 may remain explicitly deferred only with their live-action no-go/owner/gates. This check therefore does **not** report "nothing important left" or implementation readiness. It reports a reviewable design with a consolidated remaining decision boundary, not an independent `OK`.

## Validation expectation

Static checks must validate all relative links, archive byte identity, requirement coverage, exact 50 unique SPEC rows and field completeness. Check map IDs against SPEC and investigation map, not just count. Run offline existing probe/provenance scripts for fresh scoped evidence; do not run product/provider/benchmark/install probes to pretend pending checks passed. Fresh command outputs/status belong in HANDOFF; this check cannot replace semantic review.
