# ANJIR F6: extract `sessions` (revision 3)

Status: draft, 2026-09-28. This normative slice implements `GO F6` in
`docs/intent/f6.md`. The foundation scope and the three 2026-09-28 PM
decisions at the end of `docs/decisions.md` are binding; they supersede
conflicting revision-1 text.

## 1. Scope and sequence

F6 has the two required foundation steps.

1. **(a) Pure move:** create `anjirlib/core/sessions.py`; move the
   session-ledger, registration, and caller-identity names in §2. Move
   `adopt` and `gate` to `anjirlib/core/protocol.py`, not sessions.
   The facade re-exports moved compatibility names by identity, with only the
   adapter pass-through and the admitted `register_claude` signature exception
   in §3. CLI/hook parsing, output,
   schema, durable data, and authority do not change.
2. **(b) AD3 operations:** register exactly `sessions` (read) and
   `register` (write), their schemas, and tests (§5). This is required new
   API surface, not a change to existing CLI/hook semantics.

F6 owns session identification/binding, project identity, definite liveness,
registration, and caller identity. F6 completes the protocol adoption/gate
rules. F7 owns send/resend/delivery state; F8 owns notices, `NOTICE_SENDER`,
and `waive`.

| Destination | Names |
| --- | --- |
| `core.sessions` | `project_id`, `get_session`, `session_by_native`, `upsert_session`, `_bind_session`, `_session_dead`, `register_claude`, `caller_session`, `_caller_row`, `_caller_name` |
| `core.protocol` | `adopt`, `gate` |

`delivery_state`, `send`, and `resolve_resend` remain F7. `NOTICE_SENDER`,
`waive`, `_deliver_from_anjir`, rendering, handover/watch/views/CLI,
`session_start`, and `codex_stop` remain facade/later-slice work. Facade
paths reaching moved `register_claude`, `upsert_session`, `adopt`, or
`gate` may change solely for the adapter pass-through or the signature
exception stated in §3.

## 2. Dependency and behaviour invariant

`core.sessions` imports only stdlib plus `core.adapters` (as a module
alias), `core.db`, and `core.errors`. It never imports `anjir.py`,
`protocol`, CLI/API/render/HTTP, F7/F8, outbox, handover, handoffs, or views.
`core.protocol` imports `core.sessions` and `core.adapters` as modules and looks up
`sessions.get_session`, `sessions.session_by_native`,
`sessions.project_id`, and `sessions._session_dead` at call time.

```
facade -> core.protocol -> core.sessions -> core.adapters, core.db, core.errors
                       -> core.adapters, core.db, core.errors
F7 send -> core.sessions
```

There is no `sessions -> protocol` edge, hence no cycle. This implements the
PM decision and foundation ownership of “gate rules.” The facade re-exports all
moved names without implementation/copy/wrapper/fallback; each public moved
name has object identity. Private names retain identity where facade-visible.

The move preserves: project SHA/`None`; lookup errors/`None`; reserved-name,
live-name, Claude `/clear`, transaction, rename-history, project/timestamp,
and event semantics; all three liveness outcomes/cache; register naming and
model/upsert flow; caller-environment precedence/errors; and every current
`adopt`/ `gate` scope, event, fail-open, text, and exit-status rule.
`Claude` and `_socket_accepts` are read at call time through
`adapters_module.Claude` and `adapters_module._socket_accepts`; core tests
patch those attributes, never facade aliases.

`NOTICE_SENDER = "anjir"` remains facade/F8-owned. Sessions uses a private
reserved-name value equal to that literal, never imports the facade, and a test
asserts equality with `anjir.NOTICE_SENDER` until F8 consolidates it.

## 3. Adapter and patch-target invariant

Every moved function that already has an `adapters` argument resolves a missing value at
call time as `adapters_module.ADAPTERS`, not an import-bound name. This is
the direct-core default. Every facade path that reaches such a moved function
passes `adapters=ADAPTERS`; therefore its existing `anjir.ADAPTERS` patch
still reaches real facade CLI/hook callers. `_bind_session` has no such
parameter: handover acceptance continues to call it directly, and is covered
by its direct-core seam rather than a claimed pass-through.

`register_claude(conn, sid, sock, cwd, name=None, adapters=None)` is the one
admitted exception to the pure move: its new optional parameter exists only to
forward the facade adapter seam to `upsert_session`; absent it uses the same
call-time core default. The two facade call sites--`session_start` and CLI
`main(["register", ...])`--must pass `adapters=ADAPTERS`. This preserves the
existing facade `anjir.ADAPTERS` patches in `tests/test_roster.py` (the
four `TestProfileDelivery` CLI-register cases and
`TestSeatInheritance.test_new_holder_of_a_seat_inherits_the_open_block`) and
`tests/test_handoffs.py` (the Claude `TestSessionStart` helper paths). The
mocked `register_claude` case in
`TestSessionStart.test_rule_a_seat_key_on_clear` is amended to accept/assert
that keyword. Direct core tests patch `sessions.adapters_module.ADAPTERS`
instead.

| Reached system under test | Required `project_id` patch |
| --- | --- |
| `core.sessions._bind_session` or `upsert_session` | `sessions.project_id` |
| `core.protocol.gate` | `sessions.project_id` |
| facade code that itself computes a project | `anjir.project_id` |

Thus `TestGate`, including its CLI helper and
`test_gate_cli_refusal_uses_exit_code_10`, patches `sessions.project_id`;
it is not a facade exception. Status/standup retain a facade patch only when
their facade function computes it. Every `ADAPTERS` patch follows the same
rule: facade only for an explicit facade pass-through; otherwise patch
`sessions.adapters_module.ADAPTERS` or `protocol.adapters_module.ADAPTERS`.

Structural coverage enumerates every literal and dynamic patch of
`anjir.project_id`/`ADAPTERS`, classifies its reached path, and rejects a
wrong target. A test that reaches both a facade project computation and core
`_bind_session` may patch both `anjir.project_id` and `sessions.project_id`;
each patch must be classified to its own reached call. No test may retain an
old facade patch merely because the old implementation used it.

`tests/test_protocol.py` is amended in two existing structural assertions:

1. Its allowed-imports boundary admits exactly `anjirlib.core.sessions` and
   `anjirlib.core.adapters` in addition to db/errors, while still rejecting
   every other `anjirlib` import and every facade import. A mutation which
   inserts `import anjir` (or `anjirlib.core.roster`) in `protocol.py` must
   fail that assertion; removing either newly allowed module while its
   required import remains must fail too.
2. `MOVED_NAMES` adds `adopt` and `gate`, so literal facade patch targets for
   them are refused like the earlier protocol names. A mutation which adds
   `mock.patch("anjir.adopt")` or `mock.patch("anjir.gate")` in a test must
   make the literal-patch assertion fail.

## 4. AD3 operations (step b)

Create `anjirlib/api/ops_sessions.py`, importing sessions as
`core_sessions` and following `ops_roster.py`. Decorated operations only
delegate to core data functions; they do not print, parse args, or read cwd or
environment.

| Operation | Kind/principals | Input schema | Output schema |
| --- | --- | --- | --- |
| `sessions` | read / `any` | object, no properties | object with only `sessions`: array ordered by `name` ascending. Each record has exactly `name,harness,last_model,model_source,tier,project_id,last_seen` in that field order. `name,harness` are strings; `last_model,model_source,tier,project_id` are string/null and `last_seen` is number/null. Recorded ledger only: no liveness probe/environment/cwd read. |
| `register` | write / `paired` | object with required string `cwd`, required string/null `socket`, optional string/null `name`; no other properties | one post-registration record with exactly the same fields/types and field order as a `sessions` item. |

`register` requires identity `principal:"session"`, `harness:"claude"`, and a
string native id. It applies exactly the existing Claude naming, model
(`Claude.current_model`/`transcript`), and upsert rules. A Codex session is
refused before writing with the schema-valid existing API error object
`{"error": string}` (in-process: `ValueError`; HTTP remains the existing 403
paired-principal response); its message directs the caller to the existing
`name` or `codex-stop` paths. Terminal, HTTP-agent, incomplete identities, and
invalid input likewise fail before writing. The edge passes identity; input
supplies cwd/socket/name. The operation binds only: unlike CLI `register`, it
does not call `_send_profile`, `_deliver_seat_handoff`, handover checks, or
checkpointing. Before FA, `sessions` is read-token HTTP; `register` works
in-process but HTTP POST returns the existing 403 paired-principal response
without executing a write. Neither operation calls `caller_session` or
`_caller_name`, so neither reads process environment identity.

## 5. Tests and acceptance

The historical F5 combined-tree record is the required clean baseline: 492
discovered tests on `python3` and `python3.12`; developer/QA measures it again
and stops on a difference. Step (a) is **492 + 4 = 496**: it adds
`test_sessions_facade_reexports_by_identity_and_has_no_definitions`,
`test_notice_sender_value_matches_facade`,
`test_f6_patch_targets_and_mutation_controls`, and
`test_register_claude_facade_adapter_pass_through`. The amended
allowed-imports and `MOVED_NAMES` assertions in `tests/test_protocol.py` are
existing tests, not extra count. Step (b) is **496 + 6 = 502** (equivalently
**492 + 10**): it adds `test_sessions_operation_schema_and_order_in_process`,
`test_sessions_operation_http_read_has_no_probe`,
`test_register_operation_claude_schema_in_process`,
`test_register_operation_rejects_invalid_identity_or_input_without_write`,
`test_register_operation_refuses_codex_with_schema_valid_error`, and
`test_register_operation_http_403_has_no_session_or_event`. Full suites use
`env -i HOME="$HOME" PATH="$PATH" UV_CACHE_DIR=...`.

Acceptance requires:

1. Focused tests cover all moved names: reserved-name equality, rebind/rename/
   rollback, every liveness outcome/cache and adapter seam, registration/name
   selection, caller precedence, adoption, and all gate outcomes.
   `test_rename_keeps_the_block` remains in `tests/test_verdicts.py` as
   mixed protocol/session/send integration coverage.
2. Every `project_id` and `ADAPTERS` test patch meets §3; gate patches
   `sessions.project_id`, while facade registration/handover/CLI coverage
   proves its explicit adapter pass-through or uses the direct-core seam.
3. Structural tests prove re-export identity, no duplicate facade definition,
   import graph/no cycle, notice-value equality, and literal/dynamic patch
   classification. Mutation controls fail for a wrapper/copy, forbidden
   import, wrong patch target, notice-value drift, and each mutation stated in
   §3's two `test_protocol.py` amendments. Step (a) updates `protocol`'s
   docstring: it no longer claims to be "Ledger-only" and accurately states
   its liveness-dependent adoption/gate rules.
4. `sessions` passes input/output schemas in-process and HTTP with no live
   probe, excludes `socket`, `native_id`, and `cwd`, and proves fixed row/field
   order. `register` passes the Claude-only input/output schemas in-process,
   rejects Codex with the stated schema-valid error and invalid identity/input
   without writes, performs no CLI-only side effects, and returns HTTP 403
   without session/event. Schema lists the stated kind and principals.
5. Both full suites, import surface, direct-script and installed-symlink
   another-cwd controls pass with matching stdout/stderr/exit status. Importing
   facade, sessions, protocol, and F4/F5 modules together succeeds.

## 6. F7, exclusions, and open questions

**F7 cannot be built from the same master in parallel.** `send` looks up
sender/recipients with `get_session`; F7 must start from/rebase on F6 and use
the F6 contract. F6 has no F7 call. F7 alone decides whether
`delivery_state` keeps its current missing-row `None` behaviour rather than
using raising `get_session`.

Out of scope: F7 send/resend/delivery state; F8 notices/waive; F9-F13;
migrations; output redesign; liveness-policy changes; retries; FA pairing/
authority; release/merge policy.

**Open product questions:** none. **Open technical questions:** none blocking.

## 7. Revision log (BA F6 review)

| Finding | Revision-2 change |
| --- | --- |
| B1 | §3 retargets gate paths to `sessions.project_id` and narrows facade exceptions. |
| B2 | §3 selects call-time core defaults plus explicit facade adapter pass-through. |
| B3 | §§1–2 place `adopt`/ `gate` in protocol and prove the acyclic direction. |
| B4 | §§1 and 4 restore register/caller identity and define two AD3 operations/schemas/tests. |
| 5 | §3 uses `adapters_module`, avoiding parameter shadowing. |
| 6 | §2 states call-time `Claude`/`_socket_accepts` seams. |
| 7 | §2 and §5 require private/public notice-value equality. |
| 8 | §5 names the mixed rename/block integration test. |
| 9 | §6 defers delivery-state missing-row semantics to F7. |
| 10 | §5 retains 492 as historical and requires a fresh baseline. |
| Re-review B1 | §5 fixes the per-step count at 492+4=496 then 496+6=502 and names every new test. |
| Re-review B2 | §3 amends the allowed-imports boundary and `MOVED_NAMES`, including the failure mutation for each. |
| Re-review B3 | §3 admits the sole signature exception, names both call sites and every affected facade test seam. |
| Re-review B4 | §4 applies the PM decision: Claude-only registration; Codex refusal/error schema and test are explicit. |
| Re-review 5 | §3 corrects the `_bind_session` claim: it has no adapter parameter and remains direct-core coverage. |
| Re-review 6 | §4 applies the PM's non-sensitive field boundary; socket, native id, and cwd are excluded. |
| Re-review 7 | §4 fixes ascending row order and the record's field order, both asserted by schema coverage. |
| Re-review 8 | §4 excludes profile/handoff/checkpoint side effects from the operation and §5 requires their absence. |
| Re-review 9 | §4 states both operations avoid `caller_session`/`_caller_name` and environment reads. |
| Re-review 10 | §3 permits and classifies dual facade/core project patches for a single integration test. |
| Re-review 11 | §5 requires the protocol docstring correction in step (a). |
