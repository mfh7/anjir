# D0-02 — Domain and authority inventory (partial)

Updated: 2026-10-13 · Status: **REVIEW / investigation notes and candidate remedies, no schema selected**. This is evidence/options for D0-08, not a design decision, migration plan, acceptance PASS, or F0 authorization.

## Verified CC reconciliation supplement

[Primary-source verification](CC-PRIMARY-VERIFICATION.md) follows [PM consultation](CC-PM-CONSULTATION.md). Unpushed mini SO/Rooms sources refine this inventory: headless team work needs real Actor; single/pool direction is approved with details deferred; Rooms behavioral rev 4.1 is approved; final FH config/precedence and DB-vs-Markdown ownership are resolved. The initial VPS-only search missed these sources. References to earlier absence/OPEN below are historical where explicitly superseded; no CC implementation or Pi design approval is inferred.

## Source revision and authority

- Local CC baseline inspected: `c2251a40f6bb352189f4544b713933ab107e2afe`.
- Read-only fetched `origin/master` ref: `ec86176cb54db7d63407fc8debc9cd5103340779`; no checkout/merge performed in this probe. `git ls-tree -r origin/master -- docs` has no complete Rooms specification; available Seat/Occupancy intent and research are present at both baseline and fetched refs.
- Binding product direction: `anjir-pi/docs/PRD.md` R-07…R-10, D-014, D-023, SPEC I-01…I-06 and `docs/intent/seat-occupancy.md` mandatory AC1…AC6.
- `docs/research/2026-09-27-seat-occupancy-boundary.md` and `docs/research/2026-09-30-fh-config-prior-art.md` are prior-art/input, not final schemas. The latter explicitly says its persona direction is input, not decision. The old roadmap order text is historical and conflicts with later ordering notes; it is not authority for this D0 model.

## Domain terms already binding

| Referent | Current agreed meaning | Boundary / unresolved detail |
|---|---|---|
| Actor | Stable “who”/character, distinct from Seat and runtime; newer user direction binds Actor to model, several Actors may share a model. | Headless team-Seat work needs real Actor and source provenance; no fabricated Actor merely from runtime ID. SO legacy/live/null/override/non-team exceptions require explicit Pi adaptation. |
| Seat | Stable responsibility/capacity with contract, expertise and explicit authority boundary; exists while vacant. | Single/pool direction per Seat kind approved 2026-10-11; exact shape/cardinality/handover window deferred to SO2, not a global uniqueness law. |
| Room | Approved interaction culture/context, distinct from session, Actor, Seat and workflow stage. | Rooms rev 4.1 exists on mini branch rooms; behavioral I1–I11/§6 inherited. Project relations, participation representation/provisioning, instance cardinality/lifecycle remain OPEN. |
| Occupancy | An Actor appears in a Seat capacity through a runtime and model for scoped work/time; provenance attaches to this appearance. | Exact lifecycle, identity of an occupancy binding, concurrency, replacement and successor semantics remain OPEN. |
| Runtime / model | Distinct execution/runtime and model provenance. | Switching either must not overwrite earlier provenance; exact history/event treatment remains open. |
| Task / assignment / run | Separate work/task, assignment and execution attempt. | Correlation, accepted outcome, retry and replacement transitions belong to D0-04/05 as well as D0-02. |
| Principal | User, agent/occupancy and observer are distinct authorization subjects. | Terminal, localhost, or possession of an agent token alone does not authenticate the human user; pairing/auth mechanism remains OPEN. |

## Multi-project acceptance (binding, not optional prose)

The executable future slice must prove all of `docs/intent/seat-occupancy.md` AC1…AC6:

1. Projects A and B active concurrently, each with PM and BA seats.
2. The same Actor may occupy a seat in both projects.
3. Routing A→Seat A succeeds; accidental A→Seat B is refused.
4. Handover, provenance, obligations, verdicts/blocks, profile/brief and all seat state are project-isolated.
5. Existing `project_id` isolation remains a safety invariant.
6. Historical AC6 neither required nor forbade same-project multiplicity. User 2026-10-11 approves per-Seat-kind single/pool direction; exact schema/cardinality/handover window still OPEN. Preserve non-accidental-constraint coverage; do not pretend parallel occupancy is implemented.

Current `project_id` isolation is a safety behavior, not the final domain representation. The prior `ANJIR_DB`-per-project workaround is not equivalent to AC1…AC6.

## Read-only baseline observations (CC source)

- `anjirlib/core/db.py` has one `sessions` table with globally unique `name` primary key and unique `(harness,native_id)`. Its `project_id` is nullable. It stores harness/native session ID, socket, cwd, project id and last model together; there is no Actor, Seat-definition, Room or Occupancy table.
- `anjirlib/core/sessions.py:project_id()` uses the lowest Git root-commit SHA in the cwd, or `None` when not in a repository. `get_session()` addresses globally by name; `_bind_session()` writes a session row and project ID. This is existing scope behavior, not a sufficient durable project identity decision. Distinct clones/forks sharing a root commit can alias; work outside Git receives `None`, and current project-scope checks can treat two null IDs as equal. These are identity-model risks to cover, not newly verified exploit claims.
- `anjirlib/core/roster.py` loads `roster.toml` beside the database; roster key is a seat-like name and profile fields are global to that DB, not scoped to a project. `roster_data()` treats the session row named for the seat as occupancy and reports only harness/model, without a live identity guarantee.
- `anjirlib/core/identity.py` distinguishes recorded `session`, `terminal`, and `agent_http`; terminal is not user authentication. This predates the new PRD's explicit principal model and is not proof that future user/agent/observer authorization is complete.
- `anjirlib/api/ops_sessions.py` lets a registered Claude session bind its own native identity to caller-supplied cwd/socket/name; the read projection returns project ID but no Actor/Occupancy. `ops_roster.py:whoami` projects the supplied identity to a recorded session and roster Seat by name, with no live probe. `ops_handover.py` restricts handover writes to a registered named Claude session; Codex follows a different outbox/handoff path. These are existing harness-specific compatibility rules, not a complete authorization policy for user, agent, and observer principals.
- `anjirlib/core/protocol.py:_check_scope()` enforces project equality for sender, recipient and conversation except explicit cross-project conversations. This is an invariant to preserve, not the final Seat/Occupancy model.
- `anjirlib/core/handover.py` offers/accepts by Seat name; open-offer uniqueness is globally on `handovers.seat`, and accept rebinds/renames the session row to the Seat name. The code explicitly assumes one session holds one named seat. It is prior behavior, not the desired successor/Occupancy semantics.
- `anjirlib/core/handoffs.py` stores project ID but also derives key `seat:<name>` from the global roster; write-side supersession matches an open handoff by key without project ID, and `_seat_handoff()` also reads by key without project ID. This is a potential scope-collision area for AC4, not a demonstrated exploit or a resolved fix.
- `anjirlib/core/outbox.py` revalidates project scope for cross-session delivery and keeps a Codex handoff's key only when the thread/name may use it. This protects a key boundary but still depends on current global session names/roster. End-to-end AC3/AC4 tests must cover normal APIs and outbox delivery paths.
- `anjirlib/core/seat_runs.py` records phase/seat/model/project_id per run. This is useful provenance precedent but is not the full actor/occupancy/task domain.
- `docs/research/2026-09-28-multi-project-anjir-db.md` records an executed workaround: separate `ANJIR_DB` per project creates isolated namespaces and permits duplicate `pm` names, but the DBs cannot message each other and have no combined view. It explicitly is not Seat/Occupancy acceptance.
- `docs/research/2026-09-30-config-storage-evaluation.md` describes a user-approved configuration direction at the time: installation-global persona/Seat definitions in `config.db`, project selection in a project file, and project-scoped seat contexts/occupancy/state in `state.db`. Treat this as a relevant prior decision/input to reconcile with current D-023 and product scope, not as permission to implement its table layout. It identifies the important separation of reusable definitions from project state.

These are code observations at `c2251a4`; they do not claim the existing tests fail or that a product migration is approved.

## Unresolved options to carry to D0-08

### Project identity

- **A. Git-root identity only:** preserves existing behavior and is cheap; cannot distinguish multiple logical projects sharing a root and may be unstable across history replacement/import.
- **B. Durable registered project ID:** stable across clones/renames and supports explicit membership; requires registration/config UX, migration, and policy for duplicate checkouts.
- **C. Hybrid:** a durable project record with repository/root fingerprints as aliases/diagnostics; more complete but introduces conflict/merge semantics.

These were initial options. Verified SO D9 supplies a delegated PM-selected/reviewed tracked-ID/worktree/root-fallback mechanism with explicit fork/origin limits. Adapt that baseline or justify divergence, not another request to decide the same CC mechanism. Preserve cross-project refusal across headless/API callers; no schema or clone-association implementation is selected by this inventory.

### Room meaning

Initial one-project/task/named-scope suggestions did not have the approved Rooms source. Rooms rev 4.1 defines Lobby/Meeting/Dev/Review behavior, epistemic transitions and scoped authority; Rooms are explicitly not workflow stages. Those behavioral meanings are not OPEN. The spec deliberately leaves Room↔conversation cardinality, participation/user representation, runtime topology, culture injection and inter-Actor authority model OPEN; a project-default or task instance must not settle those covertly. Session display names cannot substitute for the domain referent.

### Occupancy succession and concurrency

- **A. Immutable occupancy episodes with explicit end/successor:** strong provenance and stale-runtime fencing; operations must transfer open obligations transactionally.
- **B. Mutable Seat→current runtime binding:** simple lookup, but risks losing historical author/runtime identity and letting an old runtime retain authority unless fenced.
- **C. Multiple concurrent occupancies:** useful for collaboration/parallel workers but needs conflict/independence policy and task-scoped rights. This is not approved by the open same-project cardinality question.

Cross-project same-Actor occupancy is required; per-Seat-kind multiplicity direction is approved, exact mechanics remain deliberately undecided. A Seat contract or Actor role alone grants no action authority; commands must resolve explicit current occupancy/authority context and reject absent, ambiguous, stale or transferred bindings.

### Persona, Seat contract, and configuration

Persona format remains input/OPEN, but storage is not: final approved FH decision selects separate config.db, project file and versioned read-only defaults with explicit precedence; SO2 defers realization, first SO cut reads roster behind config.effective. Newer user direction binds Actor to model and places expertise in Seat. Preserve configuration ownership/hash/version and user-principal-write/agent-read boundaries, without automatic import or layout implementation. See primary verification for bootstrap/policy restrictions and supersession.

## Additional read-only source check (2026-10-13)

Inspected `anjirlib/core/sessions.py` and `anjirlib/core/handover.py` at the pinned local baseline `c2251a40f6bb352189f4544b713933ab107e2afe` to sharpen the stale-binding and provenance questions:

- `sessions.project_id(cwd)` returns the sorted lowest root-commit SHA for a Git checkout and `None` for a non-repo or failed Git query. `_bind_session()` persists that value on the session row. This confirms the described legacy scope signal; it does not authenticate project membership or distinguish logical projects sharing that root.
- `_bind_session()` changes recorded message sender/recipient/verdict-adopter names and notice recipients when the same `(harness,native_id)` is renamed, emits `session_renamed`, deletes conflicting session rows, then writes the new row and emits `session_bound` in the transaction. The code comment explicitly notes a reused socket path can belong to an unrelated session; a Claude `/clear` (new ID, same socket) leaves old blocks orphaned rather than carrying them. This is name/session compatibility behavior, not immutable occupancy provenance.
- `upsert_session()` refuses replacing a differently identified live session under the same name; a liveness-check exception fails closed as alive. Liveness can still be unknown in documented cases (for example Codex sandbox or missing Claude socket). A future authority resolver therefore needs to distinguish recorded binding, proven liveness, and permission to act; a stale name or successful local process check alone is not enough.
- Handover's `_seat_rebound()` compares current session `(harness,native_id)` with offer sender identity and detects a rebound relative to that offer. Open-offer lifecycle includes cancellation/notice claims and timeouts, but is keyed to the legacy seat/session binding. This is useful precedent for detecting superseded bindings, not the product successor protocol; transfer of obligations and authority fencing must be explicit and atomic in the future domain model.
- `identity.from_env` and operation-edge resolution are harness/session-derived; `terminal` and `agent_http` remain distinct principals. The source does not provide a user-authenticated principal or prove who is operating a terminal. The inventory found no complete Rooms specification in the inspected baseline/fetched docs tree.
- The root `docs/process.md` makes review independence operational for its own workflow through phase/model separation and explicit first-pass/code-review sequencing, while also documenting exceptions and override paths. This is evidence that independence is multidimensional and phase-specific, not a generic `Actor != Actor` rule. It is not automatically the Pi policy; D-023 still requires choosing relevant Actor/source/session/model/revision dimensions and governing override authority.

### Resulting domain guardrails for D0-08 (not schema decisions)

1. Treat authority as a resolved, scoped, current binding with provenance, not a session name, Seat label, cwd-derived root hash, PID/socket, or model identity alone.
2. Replacement must fence the superseded runtime before any successor can exercise Seat authority. Preserve historical attribution and define what happens to each open obligation; an unknown liveness result must not silently prove either ownership or death.
3. Enforce independence against the relevant artifact/revision and workflow phase, using recorded provenance and explicit policy; do not assume distinct seats or names imply independent review.
4. Keep user, agent/occupancy, and observer authorization subjects distinct. A local endpoint/token is transport capability only unless a separately reviewed pairing/auth mechanism binds it to a user.
5. Carry project/scope through every operation and event, including handover/outbox paths; keep AC4/AC5 as executable cross-path tests. No scope inference from a Room name is established.

## Next investigation

D0-02 is submitted for **REVIEW**, now with verified inherited constraints in [primary verification](CC-PRIMARY-VERIFICATION.md) and corrected [dispositions/test map](D0-dispositions-and-test-map.md). Remaining review concerns Room representation/lifecycle/relations, Pi adaptation of delegated project identity, exact single/pool/successor/obligation mechanics, persona format and Pi config realization, independence predicates/auth grants. Approved Room behavior/config precedence/headless Actor direction are not reopened. Do not write schema/CLI/migrations or settle deliberately OPEN cardinality in this inventory.
