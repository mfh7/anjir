# ANJIR F8: extract `notices`

Status: revision 3, 2026-09-29. This normative F8 slice implements the user's
“Cleanup F6, go f7 dan F8” intent in `docs/intent/f8.md`: F7 and F8 proceed in
parallel from `8ed097c`, each only up to its PR and then waits for the user's
merge approval. Facts marked *verified* were checked against that checkout;
the 2026-09-29 PM decisions are binding.

## 1. Scope, outcome, and AD3

F8 creates `anjirlib/core/notices.py` and moves the notice and watcher
implementation there. `anjir.py` remains the executable compatibility facade:
every moved facade-visible object is a direct identity alias of its core
object, never a wrapper, copy, or fallback. CLI text, hook behaviour, HTTP API,
durable schema/state, and exit codes are unchanged.

Foundation AD3 names `waive`, but no `notices` operation. F8 therefore has no
step (b): it moves `waive` with its notice delivery mechanics, without
registering it, changing authority, or adding an HTTP route. The PM's
2026-09-29 decision puts `waive` in `notices`, superseding only the earlier
2026-09-28 instruction that placed it in `protocol`; putting it in `protocol`
would create a notices/protocol cycle.

F8 is a pure move and releases at patch level. The version is merge-order
specific: F8-first releases **0.14.1**, then F7's AD3 `send` operation releases
**0.15.0**; F7-first releases **0.15.0**, then F8 releases **0.15.1**. No
version changes in F8's pure-move commit.

## 2. Exact boundary

| Destination | Exact names | Reason |
| --- | --- | --- |
| `anjirlib/core/notices.py` | `NOTICE_SENDER`, `NOTICE_RATE`, `BUSY_NOTICE_AFTER`, `open_messages`, `conditions`, `record_notices`, `_pending_rows`, `pending_notices`, `_deliver_from_anjir`, `waive`, `flush_notices`, `_safe`, `_wait_for_logs`, `watch`, `notify_codex_seen`, `start_watcher` | They implement notice tracking/delivery or watcher behaviour. `_safe` moves because `start_watcher` uses it; its remaining facade user reaches the facade alias. This includes all production `flush_notices` callers and `notify_codex_seen -> start_watcher`. Verified in `anjir.py:119,341-453,590-621,624-730,1239-1255`. |
| `anjir.py` (CLI/facade) | `watch_lock`, `main`'s `watch` and `waive` arms, `codex_stop`, `UNDELIVERED_EVENTS` | It retains executable entry, argument parsing, its `watch` CLI arm's lock/entry coordination, CLI dispatch/rendering, F9 outbox and view-facing state. It re-exports `_safe` by identity for `watch_lock`. The PM decision resolves the foundation wording: the CLI starts the watcher flow; `notices.start_watcher` owns the detached-spawn implementation and is the test patch seam. |
| F7 `send` | `delivery_state` | Foundation §4 assigns delivery state to `send.py`; `conditions` and `notify_codex_seen` call it at `anjir.py:375,1247`. |
| F11 `handover` | `_handover_checks_safely` and its helpers/constants | `watch` calls it at `anjir.py:700`; handover checks remain F11. |

`_put_message`, `finish`, and `by_user_allowed` are F5 `protocol` objects;
`new_msg_id` is F3 `envelope`; `get_session` is F6 `sessions`; transaction and
event helpers are F2 DB; adapters are F4. F8 imports defining core modules by
module alias and resolves patchable members at call time; it never imports
`anjir.py`. `sessions._RESERVED_SENDER` remains a private sessions value: its
existing equality test may read the facade alias, but `sessions` never imports
`notices`.

## 3. Parallel F7/F8 contract

**Yes: F7 and F8 may proceed in parallel from `8ed097c`, through PRs only.**
Neither imports the other's new module. `NOTICE_SENDER` moves only with F8;
F7 neither defines nor imports it. F7's `send` body has no F8 moved-name read.
Facade callers of moved patchable notices names resolve them through the
`notices` module attribute, never a copied facade alias: `codex_stop` uses
`notices.notify_codex_seen`, `notices.open_messages`, and
`notices.start_watcher`; the handover and send CLI arms use
`notices.start_watcher`. The facade still re-exports each object by identity
for compatibility.

| Direction | Verified dependency | Required merge-safe handling |
| --- | --- | --- |
| F8 notices → F7 send | `conditions` and `notify_codex_seen` call `delivery_state`. | `notices` calls its bound stored callback; it never imports `core.send` or `anjir`. |
| F8 notices → F11 handover | `watch -> _handover_checks_safely`. | `watch` calls its bound stored callback; it never imports `core.handover` or `anjir`. |
| F8 notices → its spawn entry | `notify_codex_seen -> start_watcher`; `start_watcher` uses `_safe`, the entry-script path and `Popen`. | `notify_codex_seen` calls the `notices.start_watcher` module object. `_safe` is local to notices. A separate facade binding supplies the facade entry-script path; no facade import. |
| F7 send → F8 notices | None in `delivery_state`, `send`, or `resolve_resend`. | No F8 import. The facade send arm calls `notices.start_watcher`. |

`notices` provides private binding seams `_bind_delivery_state`,
`_bind_handover_checks`, and `_bind_entry_script`. During facade module
initialisation, after the facade has established its `delivery_state` and
`_handover_checks_safely` aliases, it binds the current callable objects and
the current facade entry-script path. The callbacks are **stored callables**,
not a call-time facade lookup. A use before its required binding raises a
deterministic `RuntimeError` identifying the unbound callback; it is an
initialisation defect, not a fallback to the facade. The entry script is
likewise an explicit bound value, not a facade import. This establishes all
bindings before a CLI or hook entry can call `conditions`, `watch`, or
`notify_codex_seen`.

If F8 merges first, its facade binds the pre-F7 `anjir.delivery_state`; when
F7 rebases it replaces that facade name with its `core.send` identity alias and
performs the same binding after its imports. If F7 merges first, the F8 facade
binds that already-imported alias. Thus F7 has no F8-specific duty beyond
retaining `delivery_state` as a facade name. A later F11 integration similarly
rebinds the handover callback after it replaces its facade alias. The seam is
allowed despite the general facade precedent because otherwise the numerous
notice functions that call `delivery_state` would remain unextracted.

Required graph after either sibling merge:

```
anjir.py (CLI/facade) -> core.notices -> core.{db, adapters, envelope, protocol, sessions}
       |                  |        |        |
       +-- bind stored ---+        |        +-- handover callback (no core.handover import)
           delivery_state          +-- entry-script value; notices.start_watcher spawns
           (no core.send import)
```

## 4. Dependencies outside F7

| Group | Verified dependency | Handling without a facade import |
| --- | --- | --- |
| F9 outbox | `codex_stop` calls `notify_codex_seen`, `open_messages`, then `start_watcher`. | Until F9 owns `codex_stop`, its facade body calls the three `notices` module attributes; no notices-to-outbox edge. |
| F10 handoffs | No direct call from checked notice functions to a handoff helper. | No edge is introduced. |
| F11 handover | `watch` calls `_handover_checks_safely`. | Stored callback in §3; `handover` is not imported. |
| F12 views | Views query/render notice state; `reply_state` uses F7 delivery state. | No notices-to-views edge or output refactor. |
| F13 CLI | CLI dispatches `watch`/`waive` and begins watcher flow from send/handover paths. | The send/handover starts call `notices.start_watcher`; parsing, rendering, and the `watch` CLI arm's lock coordination stay facade-side. |

## 5. Behaviour invariants

The pure move preserves, without policy reinterpretation:

1. Notice rows deduplicate by `(msg_id, recipient, condition)`, remain pending
   until delivery, aggregate/rate-limit per sender, and retain
   `notice_suppressed`, `notice_sent`, and `notice_failed` events.
2. Existing conditions and terminal closure rules remain: deadline, dead,
   seen-without-reply, busy-after-30-minutes, and unknown liveness. Codex seen
   is evaluated after its drain; failed notice work never breaks `codex-stop`.
3. Notice messages remain reserved, `kind="notice"`, with no hop/scope/reply
   claim and unchanged information-only text. Missing targets keep pending
   rows; `_deliver_from_anjir` keeps one attempt and its `finish` path.
4. `waive` retains its user-terminal predicate, refusal/error/event behaviour,
   reviewer selection, block update, and notice text. It gains no principal or
   HTTP write route.
5. `watch` retains liveness rules, event order, recheck-before-exit, waits, and
   handover-check fail-open behaviour. `start_watcher` retains the exact
   detached command line, stdio and new-session behaviour; it takes no lock.
   `watch_lock` remains in the facade and retains the lock behaviour using its
   `_safe` identity alias. The spawn implementation lives in notices while
   invocation remains from CLI/hook flows through module attributes.

## 6. Tests and acceptance

The verified F6 baseline is **502** tests. F8 step (a) adds exactly four
structural methods. If F8 merges first, the required count is **506** on both
`python3` and `python3.12` under the established `env -i` environment. If F7
merges first, F8 rebases on F7's **509** and the required count is **513** on
both interpreters. Existing notice, verdict, handover, outbox, CLI and API
coverage retargets only reached moved implementation; no step (b) count exists.

1. `test_notices_facade_reexports_by_identity_and_has_no_definitions` checks
   every moved name, including `flush_notices` and `start_watcher`, is an
   identity alias and AST rejects facade definitions/bindings. **Mutation:**
   restore `def flush_notices` or wrap `waive` in `anjir.py`; it fails.
2. `test_notices_import_graph_and_cross_slice_bindings` permits only stdlib and
   F2--F6 core imports, rejects facade/F7/F9--F13/API/CLI imports, and proves
   the stored delivery and handover callbacks plus entry-script value are bound
   from the facade. In a combined tree it asserts the delivery callback is
   `anjir.delivery_state`; only in the combined F7 tree it also asserts
   `core.send.delivery_state` by identity. It clears each required callback
   binding and proves the specified `RuntimeError`. **Mutation:** add `import
   anjir`/`core.send`, bind a stale callable, or remove a binding; it fails.
3. `test_notices_patch_targets_and_assignment_scanner` recursively scans
   `Assign`/`AnnAssign` tuple/list targets. Reached notice seams patch
   `notices.adapters_module`, callbacks, `notices.notify_codex_seen`, and
   `notices.start_watcher`; the shared `tests/support.py` patch retargets from
   `anjir.start_watcher` to `notices.start_watcher`. The facade caller tests
   prove their module-attribute lookups reach those patches. It rejects old
   moved `anjir.*` notice patches for a reached moved SUT.
   Guard doubles are real mappings/objects that raise on lookup/use.
   **Mutation:** rebind `anjir.NOTICE_RATE` or patch `anjir.flush_notices`; it
   fails.
4. `test_notices_start_watcher_spawn_is_byte_identical` patches the core
   `subprocess.Popen` collaborator and asserts the established command,
   `stdin`, `stdout`, `stderr`, `start_new_session`, and log path byte-for-byte
   against the current `anjir.start_watcher` contract; it also proves
   `notify_codex_seen` and every facade caller reach that core seam, `watch`
   reaches the recording handover callback, and `watch_lock` preserves its
   independent lock result. **Mutation:** change the spawned command, bypass a
   `notices` module attribute, or replace the callback with a direct handover
   import; it fails.

Acceptance also requires the existing `TestWatcher.test_cli_send_starts_watcher_unless_fyi`,
`TestCodexSeen`, `TestWaiveAdopt`, and handover-watcher tests; import-surface
and direct-script/installed-symlink controls; their captured CLI stdout/stderr
and exit-status assertions; imports of facade plus F4--F8 modules when F8 is
first and facade plus F4--F8 plus F7 when F7 is present; and recorded reversal
of every mutation above.

## 7. Open questions

**Open product questions:** none. F8 changes neither authority nor product
semantics.

**Open technical questions:** none blocking. The binding and entry-script
seams above are PM-decided integration contracts, not unresolved choices.

## 8. Revision 3 log

| BA finding | Revision 3 change |
| --- | --- |
| Revision-2 Blocking 1 (facade callers bypass patch seam) | Applied PM correction: `codex_stop`, and handover/send CLI call sites use `notices` module attributes; acceptance proves every route is patched. |
| Revision-2 Blocking 2 (`_safe`) | Moved `_safe` to notices and requires its facade identity alias for `watch_lock`. |
| Revision-2 Major 3 (test counts) | Stated 506 for F8-first and 513 after the F7-first 509 baseline. |
| Revision-2 Minor 4 (lock claim) | Separated lock behaviour (`watch_lock`) from lock-free `start_watcher` spawn behaviour. |
| Revision-2 Minor 5 (loop/lock wording) | Restricted facade lock wording to the `watch` CLI arm. |
| Revision-2 Minor 6 (unbound callback) | Defined deterministic `RuntimeError` failure and a binding-removal mutation. |
| Revision-2 Minor 7 (conditional F7) | Made `core.send` identity and F7 imports conditional on the combined/F7-present tree. |
| Revision-2 Minor 8 (evidence range) | Split the evidence range so `_safe` is explicitly moved and `watch_lock` explicitly stays. |
| Revision-1 Blocking 1 (`flush_notices`) | Retained its exact move-list entry, identity assertion, and evidence. |
| Revision-1 Blocking 2 (`notify_codex_seen -> start_watcher`) | Retained the moved edge, entry-script binding, graph, and spawn coverage; the module-attribute correction above completes its patch seam. |
| Revision-1 Blocking 3 (`waive` destination) | Retained the PM-superseded `notices` destination and cycle rationale. |
| Revision-1 Blocking 4 (versions) | Retained the PM merge-order version contract. |
| Revision-1 Major 5 (delivery binding) | Retained stored callbacks, initialisation order, combined identity check, and F7's limited facade-name duty. |
| Revision-1 Major 6 (third graph edge) | Retained the explicit spawn edge in the ledger and graph. |
| Revision-1 Minor 7 (evidence) | Retained complete evidence, now split to distinguish moved `_safe` from retained `watch_lock`. |
| Revision-1 Minor 8 (`_RESERVED_SENDER`) | Retained sessions ownership, facade test access, and no reverse import. |
| Revision-1 Minor 9 (CLI control) | Retained the byte-identical spawn control, now separated from lock control. |
| Revision-1 Minor 10 (intent boundary) | Retained the PR-waits-for-user-merge-approval scope limit. |
