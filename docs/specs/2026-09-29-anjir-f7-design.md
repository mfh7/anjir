# ANJIR F7 — extract `send`: design

**Status:** proposed normative slice specification, **revision 4**.  **Scope source:** `docs/intent/f7.md`.
**Base inspected:** `8ed097c` worktree, with the F6 result present.  This document distinguishes
code-verified facts from deferred scope; it does not authorize a behaviour change.

## 1. Outcome and boundary

F7 creates `anjirlib/core/send.py` and makes the facade re-export its moved names.  It is the
foundation §4 owner of **“send, resend, delivery state”**.  The pure-move commit preserves all
CLI text, hooks, HTTP behaviour, return values, exceptions, database writes, and process exit
codes byte-for-byte/semantically as characterised by the current suite.  In particular the CLI
continues to print `{"msg_id": ..., "results": ...}` and maps capped to 3 and failed to 1
(`anjir.py:2682-2724`).  `start_watcher`, including its detached spawn implementation, is F8
notices work; the facade retains CLI parsing and loop/lock coordination and reaches moved
patchable notices names through the `notices` module attribute.

The exact moved production names are:

| Destination | Names |
| --- | --- |
| `anjirlib/core/send.py` | `delivery_state`, `send`, `resolve_resend` |
| `anjir.py` facade | imports/re-exports those same three objects by identity |

`delivery_state` moves even though it is also used by notices and views: it serves the foundation
`send.py` duty and F8/F12 use the facade re-export until their owner slice moves.  `send` includes
the existing reply, deadline, FYI and verdict paths; `resolve_resend` is its explicit-resend helper.
This is verified at `anjir.py:96-112,186-337`.

The following adjacent names **stay out of F7**: `NOTICE_SENDER`, `NOTICE_RATE`,
`BUSY_NOTICE_AFTER`, `open_messages`, `conditions`, `record_notices`, `_pending_rows`,
`pending_notices`, `_deliver_from_anjir`, `waive`, `flush_notices`, `_wait_for_logs`, `watch`,
`notify_codex_seen`, `start_watcher`, and `_safe`.  They are F8 notices/watcher work; F8 leaves a
facade alias for `_safe` because facade `watch_lock` still uses it.  `watch_lock`, the `watch`
command loop, and CLI argument parsing remain in the facade.  F7 must not absorb a caller merely
because it invokes `send`.  `_drain_outbox`, `codex_stop` and their
helpers stay F9; handoff/handover groups stay F10/F11; `reply_state` stays F12; and `main` plus
argument parsing stay F13.

## 2. F7/F8 parallel ledger — **yes, parallel is safe**

The binding decision row says a name follows the §4 duty, neither sibling imports the other's new
module, and the non-owner reaches the facade until the owner has merged.  The PM AST pre-check is
confirmed **yes** against this base: `send` references no unextracted group; notices references
send only through F8-owned `NOTICE_SENDER` and handover only through
`watch -> _handover_checks_safely`.  The source confirms the relevant seams below.

| Dependency | Current evidence | F7/F8 merge-safe handling |
| --- | --- | --- |
| notices needs delivery classification | `conditions -> delivery_state` and `notify_codex_seen -> delivery_state`, `anjir.py:375,1247` | F8's `notices` exposes `_bind_delivery_state`; the facade stores its current `delivery_state` callable there after importing `core.send` when F7 is present. `notices` never imports the facade or `core.send`. |
| send needs notices | none in `delivery_state`, `send`, or `resolve_resend`, `anjir.py:96-337` | no dependency and no F8 import in `core.send`. |
| notice sender | declaration `anjir.py:119`; notice row creation `590-618` | `NOTICE_SENDER = "anjir"` moves only with F8. F7 neither defines nor imports it. |
| notice delivery / waiver | `_deliver_from_anjir` is called by `flush_notices`, `590-620`, and is the F8 carry-over with `waive` | stays F8; F7 does not generalise it into send. |
| watcher / handover | `watch` calls `_handover_checks_safely` (`anjir.py:686-732`) | F8 uses its bound handover callback until F11; it never imports a new handover module. |

Thus either merge order preserves every name: F7-first gives F8 a facade re-export; F8-first leaves
F7's three facade definitions untouched.  When F7 merges second, its rebase keeps F8's bind line
and places it after the facade import of `core.send`.  The third structural method in §4 carries the
combined-tree check when `anjirlib.core.notices` is present: both new modules import without each
other, the three F7 facade objects are identity aliases, and F8's stored callback is
`anjir.delivery_state`, which is `anjirlib.core.send.delivery_state` by identity.  On an F7-only
tree, that F8-specific assertion is conditional; the method still rejects a literal notices import.

## 3. Core dependencies and import direction

`core.send` imports only owner modules below it, through module attributes where patchable.  It
must never import `anjir`.

| Dependency | Evidence and required handling |
| --- | --- |
| db | `tx`, `event`, `_col`, `_checkpoint` used at `anjir.py:205-312`; import `anjirlib.core.db as db`, look them up at call time. |
| adapters | `ADAPTERS`, `DELIVERY_PARSERS`, `_read_from`, `_log_size`, delivery/liveness used at `96-112,188,235,262-285`; import `anjirlib.core.adapters as adapters_module`; default is `adapters or adapters_module.ADAPTERS`, never a definition-time capture. |
| envelope | `new_msg_id`, `build_envelope`, `parse_verdict`, `envelope_header` at `112,203,226,266`; import `anjirlib.core.envelope as envelope`. |
| sessions | `get_session` at `198,200`; import `anjirlib.core.sessions as sessions`. This is why F7 starts from F6. |
| protocol | stale reservation, conversation/scope, reply claims, reserve/finish, blocks and hop constants at `189-286`; import `anjirlib.core.protocol as protocol`. |
| errors/time | `AnjirError` and `time.time` preserve current error/retry/deadline semantics. |

Unextracted callers are deliberately one-way: F9 outbox calls facade `resolve_resend` and `send`
(`anjir.py:1179-1198`); F11 handover tests/callers may call facade `send`; F12 `reply_state` calls
facade `delivery_state` (`1950-1974`); CLI `main` calls facade `resolve_resend`/`send`
(`2682-2727`).  No core module imports the facade, so these dependencies cannot make a cycle.

## 4. Invariants and acceptance: pure move (commit a)

1. The moved functions retain their current signatures and all observable semantics, including the
   one retry only for `OSError`, no retry for `AnjirError`, all current event names, checkpoint,
   resend recipient selection, and the reply-unlock rule when no recipient sends.  The existing
   `TestSend`, `TestResend`, `TestDeadline`, `TestB2aStates`, and `TestSendScopeCli` stay in
   `tests/test_send.py`, unchanged, and call the facade with explicit `adapters`. `TestVerdictSend`
   is in `tests/test_verdicts.py` on `VBase`; it remains with the verdict owner and uses the facade.
   Cross-group tests likewise remain with their owner.
2. Patch seams move to where the moved code reads them: send/delivery tests patch
   `anjirlib.core.send.adapters_module.ADAPTERS`, `DELIVERY_PARSERS`, `_read_from`, and
   `envelope`/`sessions`/`protocol` module attributes as applicable.  Doubles used as registries
   must raise on indexing/attribute use, not merely when called.  Default lookup is executed at
   call time.  No `mock.patch("anjir.send")`, `mock.patch("anjir.resolve_resend")`, or
   `mock.patch("anjir.delivery_state")` remains for a reached moved SUT.
3. Retarget the five CLI-through-`main` send paths that currently patch `anjir.ADAPTERS` to
   `anjirlib.core.send.adapters_module.ADAPTERS`: `tests/test_send.py:341`,
   `tests/test_verdicts.py:94`, `tests/test_handover.py:562,581`, and
   `tests/test_notices.py:244`.  `tests/test_verdicts.py:359` reaches `gate`, not `send`, and
   remains an allowed facade `ADAPTERS` patch.  The two handover paths also reach distinct facade
   functions, so each keeps its required facade patch while separately patching the core send
   adapter seam: `TestHandoverWiring.test_a_failing_check_never_breaks_the_command_and_is_recorded`
   is labelled `register`, and `TestHandoverWiring.test_send_runs_the_checks` is labelled
   `handover`. This is a required dual patch, not a forbidden moved-SUT facade patch. Update F6's
   `FACADE_ADAPTER_TESTS` by removing only `TestVerdictSend.test_cli_verdict_flags`,
   `TestSendScopeCli.send`, and `TestWatcher.test_cli_send_starts_watcher_unless_fyi`; retain the
   two handover keys with those `register` / `handover` labels. Its structural allowlist must accept
   `send.adapters_module` for all five send paths. `TestDeliveryState` (`tests/test_adapters.py:233`)
   remains an F7-owned delivery-state test: it passes adapters explicitly and needs no patch retarget.
   No reached moved SUT may retain a facade adapter patch except these required handover facade seams.
4. Add exactly three structural methods (not behavioural duplicates), each naming and executing its
   mutation before reverting it: (a) facade identity/no duplicate definition for all three names;
   mutation: restore a facade `def send`; (b) import allowlist/no facade import and recursive AST
   scan of all test assignment targets (`Assign`, `AnnAssign`, tuple/list targets); mutation: add
   `import anjir` to `core/send.py` or rebind `anjir.send` in a test; (c) sibling boundary and
   late-bound adapter default; mutation: add `import anjirlib.core.notices` or freeze
   `adapters_module.ADAPTERS` in a default.  This third method conditionally executes the
   combined-tree binding assertion in §2 when F8 is present. Each mutation must fail its named
   test. The scanner must recurse assignment targets and its guard doubles must raise when used,
   per F6 retro; it need not claim coverage for the logged deeper-chain/`setattr` gap.
5. Test count after commit (a) is **502 + 3 = 505** on Python 3 and 3.12. `git diff --check`, the
   full discovery suite on both interpreters under `env -i`, and the existing import-surface/direct
   script/symlink controls pass.  No release/version change occurs in commit (a).

## 5. AD3 step (b): required operation

Yes: the foundation AD3 list gives F7 an operation.  Its exact text is **“send (includes replies
and verdicts)”** (foundation §3/AD3).  `delivery_state` and `resolve_resend` are internal helpers,
not operations.

Add `anjirlib/api/ops_send.py`, import it as `ops_send` in the `anjirlib.api` import list of
`anjirlib/api/http.py`, and register exactly one `send` write operation, allowed principal `paired`,
following the existing F6 write pattern.  The operation receives resolved identity and
explicit request data; it does no printing, argparse, `os.getcwd()` or environment read.  It returns
the JSON-serialisable `{ "msg_id": string, "results": object }` equivalent of
the present CLI result and lets `AnjirError` surface under the same registry treatment as F6.

The operation accepts **only** a resolved Claude `session` identity with a registered string
`name`.  It rejects, with `ValueError` before any write, a Codex identity (whose sends remain on the
outbox path), an unregistered identity (`name is None`), and a `terminal` identity.  It takes no
`cwd`: core `send` uses none, and `registry.call` forwards only closed-schema arguments.  The
identity selects the sole sender; request data cannot provide or override `sender_name`.

Its closed request schema has required `conv` (existing conversation id), `recipients` (non-empty
list of registered recipient names), and `text` (string).  Optional fields are `reply_to` (list of
message ids, default empty), `fyi` (boolean, default false), `deadline` (number of minutes, passed
to the core's existing positive-finite validation), and `verdict` (boolean, default false).  The
schema rejects unknown fields and wrong JSON types before delegation.  The registry has no
`minItems` keyword, so the operation body must reject an empty `recipients` list with `ValueError`
before calling core `send` or making any write.  It does **not** accept `cwd`, `resend_of`, `msg_id`,
`sender_model`, or `adapters`: the latter three are core/internal controls; `resend_of` remains
CLI/outbox-only together with `resolve_resend`.

The operation delegates this existing-conversation request to `core.send.send`, including current
reply and verdict semantics.  It does not create conversations and therefore does not perform
`--new`, `--cross-project`, `--max-hops`, the CLI scope pre-check, or the empty-conversation
rollback.  It also does not run CLI-only `_handover_checks_safely` or `start_watcher`; watcher
process start remains CLI/notices work.  These exclusions are deliberate scope, not silent loss of
the corresponding CLI behaviour.  CLI dispatch itself is unchanged in F7.

The in-process schema/delegation tests and HTTP 403-before-execution test add exactly four methods:

- operation schema/result and reply/verdict delegation into an existing conversation; mutation:
  omit `verdict` or return a non-serialisable tuple;
- Claude-only identity and invalid-input rejection, covering Codex, unregistered and terminal
  identities plus an empty recipient list before any write, with message/event snapshot unchanged;
  mutation: validate after `send`, permit Codex, or accept an empty list;
- defaulted adapter pass-through with a registry double in which facade `anjir.ADAPTERS` raises and
  `core.send.adapters_module.ADAPTERS` holds the fake; mutation: dereference facade `ADAPTERS` or a
  captured default;
- HTTP write refusal: a schema-valid **Claude paired** request receives the established 403 before
  the body is read or the operation executes, with no message or event; mutation: call the
  operation before the HTTP write guard.

On an F7-first tree, step (b) is **505 + 4 = 509 (baseline 502 + N, N=7)** on both interpreters;
the rebased F8 then adds four structural methods for **513**.  On an F8-first tree, F8 establishes
**506** and rebased F7 adds its three plus four methods for **513**.  The rebase restates and runs
the applicable count on both interpreters. HTTP remains write-refused until FA; no claim of an HTTP
write is made.  Because step (b) adds a public operation, the release is order-dependent: if F7
merges first, F7 releases **0.15.0** and rebased F8 releases **0.15.1**; if F8 merges first, F8
releases **0.14.1** and rebased F7 releases **0.15.0**.

When either slice rebases second, it must retain both slices' edits to the shared
`tests/test_sessions.py` structural allowlist and `tests/test_notices.py` watcher test; neither
slice may discard the other's change during conflict resolution.

## 6. Deferred scope and open questions

There is no unresolved F7 product or authority question.  New conversations, resend and watcher
start for operation sends are expressly deferred to FA; they are not accepted inputs or side
effects in F7.

## 7. Revision 2 change log

| BA finding | Revision 2 resolution |
| --- | --- |
| Blocking 1: operation identity open | §5 now requires registered Claude `session` identity and refuses Codex, unregistered and terminal identities before any write. |
| Blocking 2: input, resend, new-conversation, side-effect and error contract missing | §5 closes schema and hidden parameters, excludes resend/new-conversation/CLI side effects, and states F6-style `AnjirError` treatment. |
| Blocking 3: version contradiction | §5 states both PM-recorded merge orders and versions. |
| Blocking 4: F8 seam/rebase/callback wrong or omitted | §2 specifies `_bind_delivery_state`, both `conditions` and `notify_codex_seen`, second-merge placement, and combined-tree callable assertion. |
| Non-blocking 5: stay list and `watch_lock` ownership | §1 distinguishes F8 notices duties from facade `watch_lock`/process boundary and names `notify_codex_seen`. |
| Non-blocking 6: `TestVerdictSend` destination | §4 identifies `tests/test_verdicts.py` and retains it with its verdict owner. |
| Non-blocking 7: facade `ADAPTERS` patch sites | **Superseded by revision 4 §4.3:** the correct map treatment is three removals plus two retained, relabelled handover keys. |
| Non-blocking 8: HTTP paired wording | §5 says schema-valid Claude-paired request and asserts the existing pre-body, pre-execution 403 guard. |
| Non-blocking 9: CLI source range | §1 corrects the send-arm range to `anjir.py:2682-2724`. |
| Non-blocking 10: F8 `flush_notices` ledger omission | §1 explicitly assigns `flush_notices` outside F7 to F8; F8's own revision must list it in its move ledger. |

## 8. Revision 3 change log

| BA re-review finding | Revision 3 resolution |
| --- | --- |
| Blocking 1: §4.3 patch-site list falsely included `gate`, omitted three send paths, and forbade required dual patches | §4.3 names all five send paths, retains `tests/test_verdicts.py:359` as the `gate` facade path, requires the two handover dual patches, and requires the F6 map/allowlist update. |
| Blocking 2: `cwd` contradicted the closed schema | §5 removes `cwd` from the operation, schema exclusions, and acceptance wording; it records the registry forwarding and core-send basis. |
| Non-blocking 3: non-empty recipients was not expressible by the registry schema | §5 requires an operation-body `ValueError` before delegation/write and adds its no-write acceptance case. |
| Non-blocking 4: counts were base-specific | §5 states and requires rerun/restatement for both F7-first and F8-first counts. |
| Non-blocking 5: combined-tree assertion lacked an owner and F7-only condition | §2/§4 assign it to the third structural method and make the F8-specific assertion conditional. |
| Non-blocking 6: stale watcher/process-spawn wording | §1 and §5 place `start_watcher` implementation/spawn in F8 notices, while retaining facade CLI coordination and the operation's no-side-effect boundary. |
| Non-blocking 7: `TestDeliveryState` owner omitted | §4.3 explicitly assigns it to F7 and records why it needs no patch retarget. |

## 9. Revision 4 change log

| BA re-review finding | Revision 4 resolution |
| --- | --- |
| Blocking 1: §4.3 removed two handover keys that must remain facade seams | §4.3 removes only the three named send keys, retains the two handover keys, and labels them `register` / `handover`; all five receive the core send adapter seam. |
| Non-blocking 2: HTTP did not import the new operation module | §5 requires `ops_send` in `anjirlib.api.http`'s operation-module import list. |
| Non-blocking 3: rebase rule omitted shared test edits | §5 requires the second slice to retain both slices' edits to `tests/test_sessions.py` and `tests/test_notices.py`. |
| Non-blocking 4: five send test classes had no destination | §4.1 states that the five named classes stay unchanged in `tests/test_send.py`. |
| Non-blocking 5: raising registry double did not identify its maps | §5 assigns the raising map to facade `anjir.ADAPTERS` and the fake to `core.send.adapters_module.ADAPTERS`. |
| Non-blocking 6: §7's three-site row was obsolete | §7 now explicitly marks that historical row superseded by this revision's §4.3. |
