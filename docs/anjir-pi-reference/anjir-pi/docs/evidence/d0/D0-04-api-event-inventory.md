# D0-04 — API / event contract inventory (partial)

Updated: 2026-10-13 · Status: **REVIEW / source observations and candidate contracts, no ANJIR Pi API design frozen**. Read-only inventory of the CC baseline and binding Pi requirements. Not a spec, implementation plan, acceptance PASS, or F0 authorization.

## Authority / requirements

- Pi requirements: `anjir-pi/docs/PRP.md` §4 and `SPEC.md` A-01/A-02 plus event/state requirements; API must be host-independent application operations shared by extension, tests and later clients, with no arbitrary internal-method exposure or DB/transcript scraping.
- CC source baseline inspected: `c2251a40f6bb352189f4544b713933ab107e2afe`. It is reference material, not the ANJIR Pi API contract or a port blueprint.
- D-019 prefers structured operations and event/cursor contracts; loopback HTTP/SSE is a direction, not final transport authorization. D-020 says embedded-first with one scheduler/write-authority owner. D-023 leaves schema versioning, errors, idempotency, event cursors/retention/resync, transaction boundaries, principal/auth and exposure OPEN.

## Existing CC registry and HTTP observations

- `anjirlib/api/registry.py` sets `API_VERSION = 1`; operations declare `READ`/`WRITE`, input/output schema dictionaries and an allowed-principal tuple (default read `ANY`, write `PAIRED`). `registry.call()` validates input then calls `fn(conn, identity, **args)` and returns its object without validating the output against the declared schema.
- Registry validation is a small local subset: type, enum, required, properties, `additionalProperties`, and array `items`. It does not implement complete JSON Schema semantics or constraints such as string length, numeric bounds, pattern, formats, oneOf or nullable rules beyond explicit type arrays. Input schemas must forbid extra keys to prevent caller arguments overriding `conn`/`identity`.
- Current operation modules reuse core data helpers rather than duplicating SQL in endpoint bodies. This is a useful ownership precedent, but operation set still reflects legacy seat/session/conversation/handover concepts and two different harness-specific handoff paths.
- `anjirlib/api/http.py` implements localhost HTTP with a file-backed bearer token; host header restrictions aim to resist DNS rebinding. It refuses all writes with 403 until FA/pairing, and supplies an `agent_http` identity for reads. This token is not proof of a paired user.
- HTTP read operations return 200 on success, 404 for unknown route/operation, 400 for invalid JSON/schema/value errors, 401 for bad/missing bearer token, 403 for denied host or writes, 413 for oversized bodies, 422 for roster validation errors, and 500 for unexpected exceptions. These observed status codes are not a new stable Pi API promise.
- Request body limit is 1 MiB. `POST` bodies are parsed as JSON; non-POST routes pass empty args. The handler opens a read-only DB connection for every operation; no write operation is invoked over HTTP today.
- `anjirlib/api/ops_roster.py:whoami` returns a current record projection, but projection is based on supplied legacy session identity and roster name; it is neither a live liveness check nor the product's authoritative Actor/Seat/Occupancy context resolver.

## Existing event stream / persistence observations

- `events` is a SQLite table with integer autoincrement `id`, timestamp `at`, `kind`, optional `conv_id`/`msg_id`, and JSON string `detail`. There is no event envelope/schema version, aggregate revision, causation/correlation field, snapshot marker or retention metadata in the table declaration.
- Most write paths insert events in their ledger transaction; `_try_event()` is explicitly best-effort for read-only contexts and swallows SQLite failures. Thus event persistence is not universally authoritative for every observation.
- `GET /v1/events?after=<integer>` streams rows with `id > after`, ordered by ID, batches of at most 500, SSE `id` and event name set to the row ID/kind, and heartbeat comments after 15 seconds. It polls `MAX` indirectly by querying at 0.5-second intervals, holds a read-only DB connection for the stream, and caps concurrent streams at 16.
- In the inspected code there is no documented retention/resume floor, cursor compaction, snapshot-and-cursor handshake, explicit `reset/resync` message, schema-version negotiation, or payload-size cap per event. If consumers resume after deleted rows (or if future retention is introduced), the server has no way to signal a gap. These are gaps to analyze, not proof of a current client-visible loss.
- Read projections and event stream are separate requests/connections; the source does not define an atomic “snapshot at event cursor N” protocol. The Pi design must decide whether the client can tolerate eventual reconciliation or needs a transactionally correlated snapshot/cursor.

## D0-04 design questions to carry forward (no decision)

1. **Operation boundary/versioning:** which minimal domain actions/queries need stable public contracts, and whether versioning is global or operation/DTO-scoped. Keep Pi extension and future host adapter on one policy path; do not expose arbitrary internals.
2. **Authority context:** operation invocation should resolve principal and current occupancy/scope rather than trusting a seat name or client-supplied project ID. Need to reconcile actor/seat/project/room boundaries and API writes with D0-02 and FA principles.
3. **Errors:** define stable machine-readable codes plus safe messages/retryability/details; separate validation, authorization, conflict/revision, unavailable runtime, and internal failures. Never return raw sensitive exception content by default. Current status mapping is descriptive precedent only.
4. **Idempotency and concurrency:** identify which writes are naturally idempotent, require idempotency keys, compare expected entity/aggregate revision, or return conflict; distinguish retryable provider/runtime work from durable state commands. Decide transactional boundaries with D0-05.
5. **Queries:** explicit projections should identify scope, freshness/liveness semantics, provenance and pagination. Do not return full transcript/secret-bearing session internals to UI/observers.
6. **Events:** specify event envelope, scope, sequence/cursor, ordering, transactionality, duplicate behavior, replay, retention, payload/redaction, and cross-process notification/wakeup policy. State whether SSE is required initially or only later.
7. **Snapshot/resync:** decide snapshot+cursor consistency, stale cursors, retention gap handling, reconnect and heartbeat semantics before client relies on an unbounded event log.
8. **Host/auth:** loopback/bearer read-only is not user authentication. Reconcile pairing/auth, local process boundaries, future HTTP writes, request-size/time limits, host checks, and one scheduler owner; do not open a public listener in investigation.

## Contract recommendation supplement

[Gap dispositions and test map](D0-dispositions-and-test-map.md) sketches minimum operations, safe structured errors/versioning, transactional authority/revision/idempotency checks, event envelope, epoch/sequence snapshot cursor and explicit resync. Initial no-pruning policy is proposed, not selected. Future HTTP/SSE remains deferred; application contracts are not transport/auth acceptance. These recommendations make pending design decisions explicit for review without copying the legacy API.

## Unverified / limits

- No API server was started, no token/config was read or created, no network/socket operation was run, and no real event-stream client was tested.
- This does not select HTTP/SSE, an event-sourcing architecture, an error DTO, a public API version scheme, a schema validator, retention policy, or database driver.
- This evidence does not close D0-04 and does not authorize API implementation. Continue after reconciling with D0-02 domain and D0-05 state/transaction design.
