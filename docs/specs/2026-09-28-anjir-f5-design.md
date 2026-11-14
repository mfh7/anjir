# ANJIR F5: extract `protocol`

Status: normative design for F5, revision 3, 2026-09-28

Scope source: `docs/intent/f5.md`, `docs/decisions.md`, and the foundation
design AD1--AD3 and sections 4--6. The intent authorizes F4 and F5 to proceed
in parallel up to separate PRs awaiting the user's merge approval. This is a
modularization slice, not a change to messaging, review authority, or CLI
behaviour.

## 1. Purpose and boundary

F5 creates `anjirlib/core/protocol.py` for the ledger-only protocol rules that
are presently embedded in `anjir.py`: conversation/hop accounting, project
scope validation, reply claiming, and the read-only determination of open
verdict blocks. It is extraction step 4 in the foundation order.

**Verified in the current checkout.** The candidate rules use only SQLite,
time, standard-library terminal/environment reads, `AnjirError`, and F2's DB
helpers. They do not call `ADAPTERS`, adapter classes, transcript readers, or
the F4 delivery-state functions. `claim_replies` is a ledger write, not an
envelope parser; it therefore belongs here, as the F3 review required.

F5 is an internal-helper module. Foundation §5 rule 1 gives `protocol` no
operation-wrapper step; accordingly, F5 adds no registry entry, HTTP route,
schema, API authorization path, or operation wrapper. The AD3 registrations
for `extend`, `waive`, and `adopt` are owned by **FA**, the API-first rewrite,
not by F4 or F5, as decided by the PM on 2026-09-28
(`docs/decisions.md`, 2026-09-28 row beginning “F5 keeps”). It changes no
SQLite schema or rows, outbox/delivery file ownership, CLI/hook wording,
argument parsing, HTTP behaviour, exit status, or external message/envelope
format.

## 2. Exact extraction contract

### 2.1 Names that move to `anjirlib/core/protocol.py`

The pure-move commit moves these names, with their existing signatures,
return values, exceptions, SQL, events, constants, and behaviour unchanged:

| Responsibility | Names |
| --- | --- |
| Hop constants and terminal-origin check | `HOP_UNIT`, `HOP_CEILING`, `HARNESS_ENV_MARKERS`, `STALE_RESERVED`, `COUNTED`, `by_user_allowed` |
| Conversation and message-row primitives | `open_conversation`, `get_conv`, `_put_message`, `mark_stale_reserved`, `_participants`, `reserve`, `finish` |
| Extension and project scope | `extend`, `_check_scope` |
| Reply and block rules | `claim_replies`, `_block_cleared`, `open_blocks` |

`protocol.py` imports DB collaborators through its defining module at call
time (for example `db.tx`, `db.event`, and `db._col`), rather than capturing
patchable DB names with `from ... import NAME`. It may import `AnjirError` from
`anjirlib.core.errors`. It must not import `anjir.py`, `roster`, `envelope`,
`adapters`, `sessions`, `send`, `notices`, `outbox`, `handover`, `handoffs`,
`views`, `api`, or CLI modules.

`anjir.py` remains the executable compatibility facade and re-exports every
moved name above (including underscored helpers and constants) from
`anjirlib.core.protocol`. Existing callers importing or calling
`anjir.open_conversation`, `anjir.reserve`, `anjir.open_blocks`, and the other
moved names therefore retain their current import surface until F13.

### 2.2 Boundary and deferred-name ledger

The following adjacent names do not move in F5. Their placement is deliberate;
moving them would either import a later group or change a pure move into a
redesign.

Every F4/F5 boundary name and every specifically deferred name has one owner
below. “Move” means its defining implementation moves in the named slice;
“stay” means it remains a facade compatibility name until that owner moves it.
The F4 rows implement the PM's live-probe/log-helper decision as clarified by
the 2026-09-28 decision row beginning “Clarifies the live-probe row above”.
The composite and AD3 rows implement the PM decisions beginning “F5 keeps”
and “Clarifies the live-probe row above”.

| Name | Current file:line | Move or stay in F5 | Owner slice | Basis |
| --- | --- | --- | --- | --- |
| `HOP_UNIT` | `anjir.py:28` | move | F5 `protocol` | ledger hop constant; no adapter dependency |
| `HOP_CEILING` | `anjir.py:28` | move | F5 `protocol` | ledger hop constant; no adapter dependency |
| `HARNESS_ENV_MARKERS` | `anjir.py:87` | move | F5 `protocol` | terminal-origin rule constant |
| `STALE_RESERVED` | `anjir.py:89` | move | F5 `protocol` | reservation crash-window constant |
| `COUNTED` | `anjir.py:140` | move | F5 `protocol` | counted message-status constant |
| `by_user_allowed` | `anjir.py:93` | move | F5 `protocol` | terminal-origin rule used by `extend` |
| `open_conversation` | `anjir.py:99` | move | F5 `protocol` | conversation ledger primitive |
| `get_conv` | `anjir.py:112` | move | F5 `protocol` | conversation ledger primitive |
| `_put_message` | `anjir.py:119` | move | F5 `protocol` | message-row ledger primitive |
| `mark_stale_reserved` | `anjir.py:129` | move | F5 `protocol` | reservation ledger rule |
| `_participants` | `anjir.py:143` | move | F5 `protocol` | hop-accounting primitive |
| `reserve` | `anjir.py:152` | move | F5 `protocol` | reservation ledger rule |
| `finish` | `anjir.py:190` | move | F5 `protocol` | reservation completion rule |
| `extend` | `anjir.py:198` | move | F5 `protocol` | pure extension rule; FA later registers AD3 operation |
| `_check_scope` | `anjir.py:658` | move | F5 `protocol` | project-scope rule |
| `claim_replies` | `anjir.py:226` | move | F5 `protocol` | atomic reply-claim rule |
| `_block_cleared` | `anjir.py:242` | move | F5 `protocol` | open-block predicate |
| `open_blocks` | `anjir.py:254` | move | F5 `protocol` | open-block ledger query |
| `STALE_AFTER` | `anjir.py:90` | stay | F4 `adapters` | adapter turn-observation threshold; it must survive either merge order |
| `_home` | `anjir.py:281` | stay | F4 `adapters` | harness-home reader |
| `_newest` | `anjir.py:285` | stay | F4 `adapters` | transcript/rollout reader |
| `_scan_back` | `anjir.py:290` | stay | F4 `adapters` | transcript/rollout reader |
| `_read_from` | `anjir.py:307` | stay | F4 `adapters` | transcript/rollout reader |
| `claude_delivery_state` | `anjir.py:325` | stay | F4 `adapters` | PM decision: adapter-specific parser |
| `codex_delivery_state` | `anjir.py:341` | stay | F4 `adapters` | PM decision: adapter-specific parser |
| `DELIVERY_PARSERS` | `anjir.py:354` | stay | F4 `adapters` | adapter parser registry |
| `Claude` | `anjir.py:376` | stay | F4 `adapters` | harness adapter |
| `_decode_output_text` | `anjir.py:427` | stay | F4 `adapters` | Codex-adapter helper |
| `Codex` | `anjir.py:447` | stay | F4 `adapters` | harness adapter |
| `ADAPTERS` | `anjir.py:1684` | stay | F4 `adapters` | harness-adapter registry |
| `_socket_accepts` | `anjir.py:917` | stay | F4 `adapters` | runtime probe without DB connection |
| `_log_size` | `anjir.py:667` | stay | F4 `adapters` | F4 moves it: no `conn` parameter or SQL, despite its session-row argument; decision beginning “Clarifies the live-probe row above” |
| `_alive_cached` | `anjir.py:1402` | stay | F4 `adapters` | F4 moves it: no `conn` parameter or SQL, despite its session-row argument; decision beginning “Clarifies the live-probe row above” |
| `_session_dead` | `anjir.py:930` | stay | F6 `sessions` | has a `conn` parameter and SQL access; PM helper decision |
| `delivery_state` | `anjir.py:357` | stay | F7 `send` | reads session rows; PM decision assigns its orchestration to F7 |
| `project_id` | `anjir.py:75` | stay | F6 `sessions` | project identity dependency of later composites |
| `get_session` | `anjir.py:540` | stay | F6 `sessions` | session lookup dependency |
| `session_by_native` | `anjir.py:547` | stay | F6 `sessions` | caller-session lookup dependency |
| `send` | `anjir.py:679` | stay | F7 `send` | session/envelope/adapter orchestration |
| `resolve_resend` | `anjir.py:809` | stay | F7 `send` | resend orchestration |
| `_deliver_from_anjir` | `anjir.py:897` | stay | F8 `notices` | notice delivery dependency of `waive` |
| `NOTICE_SENDER` | `anjir.py:552` | stay | F8 `notices` | notice-sender constant; moves with its F8 notice consumer, per decision beginning “Clarifies the live-probe row above” |
| `waive` | `anjir.py:953` | stay | F8 `protocol` completion | earliest after F4 adapters, F5 rules, F6 sessions, and F8 notice delivery are core-owned |
| `adopt` | `anjir.py:985` | stay | F6 `protocol` completion | earliest after F4 adapters and F6 `_session_dead`/session lookup are core-owned |
| `gate` | `anjir.py:1003` | stay | F6 `protocol` completion | earliest after F4 adapters and F6 project/session/liveness dependencies are core-owned; it remains a hook, not an AD3 operation |
| `main` | `anjir.py:3090` | stay | F13 CLI | CLI parsing/dispatch owner |
| `outbox_write` | `anjir.py:1691` | stay | F9 `outbox` | named later extraction group |
| `handover_offer` | `anjir.py:1337` | stay | F11 `handover` | named later extraction group |
| `claim_text` | `anjir.py:2082` | stay | F10 `handoffs` | named later extraction group |
| `inbox_text` | `anjir.py:2565` | stay | F12 `views` | named later extraction group |
| `TestVerdictParse` | `tests/test_protocol.py:144` | stay | F3 `envelope` | envelope/schema coverage, not protocol behaviour |
| `reply_state` | `anjir.py:2600` | stay | F12 `views` | view/read-model helper; its only callers are view renderers, per decision beginning “Clarifies the live-probe row above” |
| `TestReplyState` | `tests/test_protocol.py:157` | stay | F12 `views` | coverage for the F12 view/read-model helper |

`TestVerdictParse` (`tests/test_protocol.py:144`) is F3 envelope/schema
coverage and remains owned by F3. `TestReplyState`
(`tests/test_protocol.py:157`) remains in that file temporarily but is owned
by F12 `views`, with `reply_state`; F5 neither changes nor claims either
class.

This leaves `waive`, `adopt`, and `gate` in the facade in F5 without changing
their authority or behaviour. Their rows name the earliest completion slice
from the code, rather than orphaning the protocol rules: `adopt` and `gate`
complete in F6; `waive` completes in F8. Each moves into `protocol` then,
while `gate`'s CLI hook entry remains a CLI wrapper. This is the binding PM
decision, not a new product choice in this specification.

For the shared F4/F5 merge contract, F4's moved-name list includes
`_socket_accepts`, `_log_size`, and `_alive_cached`. F4 re-exports all three
through the facade, includes them in its parameterized all-moved-name identity
test and `testdata/import_surface.txt` check, and keeps **N=3**: expanding
that parameterized structural coverage is not a fourth test. This is required
by the decision beginning “Clarifies the live-probe row above”; it does not
alter F5's own 18-name move list or F5's **486 + 3 = 489** target.

## 3. Dependency rule and F4 merge safety

In the F5 pure-move commit, `protocol.py` has this allowed outbound dependency
set:

```
protocol  ->  core.db, core.errors, Python stdlib
```

It has no dependency on F4. F4 (`adapters`) likewise must not import
`protocol.py`: its extracted adapter classes, registry, and transcript parsing
remain independent of hop, scope, claim, and block rules. `delivery_state`
itself stays for F7 under the PM decision. Thus either PR can land first.

After either order, `anjir.py` is the temporary bridge:

```
later facade consumers (send/notices/outbox/handover/views/CLI)
                  -> anjir compatibility names -> core.protocol -> core.db
F4 adapters       -> core adapters only                         (no protocol edge)
```

The verified present inter-group uses that F5 must preserve are:

| Consumer group | F5 dependency |
| --- | --- |
| F7 send | `mark_stale_reserved`, `get_conv`, `_check_scope`, `claim_replies`, `reserve`, `finish`, `_put_message`, `_participants`, `open_blocks`, hop constants |
| notices/outbox/handover/handoffs | `open_conversation`, `get_conv`, `_put_message`, `_check_scope`, `extend`, `open_blocks`, `by_user_allowed`, or hop ceiling, at their current facade call sites |
| views/render and CLI | `get_conv`, `open_blocks`, `by_user_allowed`, `STALE_RESERVED`, and hop ceiling; they remain facade consumers |
| F4 adapters | none |

The F5 implementation must not call a facade name. Conversely, facade
consumers may keep resolving re-exported names at runtime during this slice.
That is the compatibility bridge, not a second implementation. No copied
protocol function or fallback implementation may remain in `anjir.py`.

## 4. Invariants

### 4.1 Ledger and messaging

- Conversation creation retains duplicate rejection, `cross_project`, fixed
  versus automatic hop base, peer-extension count, `conv_open` event, and
  timestamps.
- Reservation remains transactional. It retains automatic participant growth,
  the ceiling, no shrinking, reopening on growth, duplicate/reserved crash
  handling, cap handling, attempts, one consumed hop per reservation, message
  fields/statuses, and the existing events.
- `mark_stale_reserved` still changes only old `reserved` rows to `unknown`;
  their consumed hop remains consumed.
- `finish` retains its transaction-B `sent`/`failed` status, error and event.
- `extend` retains empty-reason refusal, peer-extension limit, user-terminal
  rule, event kinds, return value, and error codes. `by_user_allowed` retains
  the current injected `isatty`/`env` inputs and its default standard-library
  reads; F5 does not make it an API identity check.
- Project-scoped conversations still reject cross-project sender/recipient
  pairs unless `cross_project` is set, with the current error and code.
- `claim_replies` still atomically accepts only sent, unclaimed, ordinary
  message rows addressed to the replier; it returns the same valid-row dicts
  and invalid IDs, and does not claim an ID twice.
- `open_blocks` retains waiver, adoption, recipient, superseded-revision, and
  later-verdict-request/OK clearing semantics. It remains a ledger query and
  does no liveness check.

### 4.2 Compatibility

- Direct imports from `anjir` and all current direct calls retain the same
  values and error conditions. The facade imports its moved names rather than
  wrapping, copying, or adapting them.
- `anjir send`, `extend`, `waive`, `adopt`, `gate`, `codex-stop`, handover,
  watcher, installed symlink, direct-script invocation, hooks, and HTTP keep
  their existing output and exit codes. F5 introduces no intentional output
  change.
- Existing durable conversation/message/event data remain usable with no
  migration, regeneration, pairing, configuration, or user action.

## 5. Tests, patch targets, and acceptance

The implementation has one F5 product commit: a pure move. There is no second
operation/API commit.

### 5.1 Test placement and patch rules

`tests/test_protocol.py` is the module test home. In the pure-move commit,
the tests that directly characterize moved implementation must resolve its
functions through `anjirlib.core.protocol`:

- retain `TestHops` and `TestHopBudget` there, changing their system under
  test from facade names to the protocol module;
- rename/move the current reply-claim-only `TestEnvelope` to a protocol-named
  class in that file, because F3 owns pure envelope parsing while F5 owns
  `claim_replies`;
- move `TestOpenBlocks` from `tests/test_verdicts.py` to
  `tests/test_protocol.py` and target the protocol module.

`TestVerdictParse` is F3 envelope/schema coverage and remains in its current
test file; `TestReplyState` is F12 `views` coverage and also remains there
until F12 moves it. `TestVerdictSend`, `TestWaiveAdopt`, and `TestGate` exercise
facade/composite orchestration that remains outside this move. They stay where
they are, while their existing calls through the facade validate compatibility.

**Verified in the current checkout.** No test currently patches an F5 moved
symbol with `mock.patch.object(anjir, ...)`; the found `ADAPTERS` and
`project_id` patches target adapter/CLI seams. Therefore F5 has no existing
protocol patch target to redirect. QA must nevertheless reject a change that
adds a facade patch for a core-resolved dependency, or that leaves a copied
implementation to keep such a patch working.

### 5.2 Acceptance checks

QA can verify the pure move as follows:

1. The verified baseline is **486** discovered tests on each of `python3` and
   `python3.12`. F5 adds exactly **N=3** structural suite tests, so its PR
   target is **486 + 3 = 489** on each interpreter. The three new tests assert:
   (a) every section-2.1 facade attribute has object identity with the protocol
   attribute; (b) `anjir.py` contains no definition of a moved name; and (c) a
   patch of a DB collaborator at `anjirlib.core.db` is resolved at protocol
   call time, while no moved name is patched on `anjir`. Moving existing tests
   does not add cases.
2. Run the full suite with `python3 -m unittest discover -s tests -t tests`
   and `python3.12 -m unittest discover -s tests -t tests`; both must pass at
   489. Any other count or behavioural failure blocks the move unless
   explicitly authorized.
3. Run the F5-focused tests (`tests/test_protocol.py`,
   `tests/test_verdicts.py`, `tests/test_send.py`, and the existing outbox
   scope cases in `tests/test_outbox.py`) and demonstrate all section-4.1
   invariants:
   concurrent reserve, stale reserve, automatic cap growth, direct project
   scope rejection, reply-claim atomicity, duplicate-conversation rejection,
   block clearing, waiver/adoption visibility, and terminal/peer extension
   refusals.
4. The three new structural tests are mandatory suite tests, not manual QA:
   import `anjir` and `anjirlib.core.protocol`; prove the identity aliases,
   prove no duplicate definition in `anjir.py`, and prove the DB patch target
   rule. Existing `ADAPTERS`/`project_id` patches remain unchanged because
   their facade consumers remain in the facade.
5. Execute the existing F1 import-surface and another-cwd subprocess checks:
   both the installed `anjir` symlink and direct `anjir.py` work from another
   cwd. Their stdout, stderr and exit status remain unchanged.
6. Merge-order check: on F5-only, F4-then-F5, and F5-then-F4 checkouts,
   import `anjir`, run the required suite, and run `testdata/import_surface.txt`.
   On the combined tree assert both `STALE_RESERVED` and `STALE_AFTER` survive,
   and inspect imports to prove neither core module imports the other.
7. Release order is binding: the first slice that passes QA merges and releases
   **0.13.1**. The second rebases onto that master, preserves both stale
   constants, restates its now-current count, reruns both full suites and the
   import-surface test on the combined tree, then releases **0.13.2**. For F5,
   its own fixed addition remains N=3; if it is second its target is the
   rebased baseline plus 3. This follows the PM decision of 2026-09-28
   (`docs/decisions.md`, row beginning “Corrects the”).

## 6. Migration, exclusions, and open questions

There is no data migration and no new persistent state. F5 does not alter
SQLite schema, canonical-ledger ownership, roster ownership, transcript
ownership, outbox spool/delivery-report ownership, principals, read-token
authority, or HTTP-write policy.

Out of scope: F4 adapters and live probing; F6 sessions; F7 send; notices,
outbox, handover and handoffs; the composite `waive`/`adopt`/`gate` extraction;
views/render/CLI; API operations; output redesign; retries; `SIGALRM` and
broad-exception cleanup; and any product change to hops, scope, verdicts,
blocks, or user authority.

Open product questions: none identified. The user intent and foundation
already constrain this slice to a pure `protocol` extraction. If implementing
the named later composite completion would require a different ownership
boundary or observable behaviour, that is an unresolved technical/product
decision and must be returned for review rather than decided in F5.

## 7. BA review-response notes

| BA finding | Revision-3 disposition |
| --- | --- |
| B1: protocol scope reduction orphaned `waive`/`adopt`/`gate` | Resolved: §2.2 names F6 for `adopt`/`gate` and F8 for `waive` as the earliest dependency-complete slices; §1 and §2 cite the binding PM decision. |
| B2: `extend` AD3 operation owner unstated | Resolved: §1 assigns registration of `extend`, `waive`, and `adopt` to FA and explains that F5 has no operation step. |
| B3: 486 count contradicted new structural checks | Resolved: §5 fixes F5 at 486+3=489, names all three new suite assertions, and defines the second-merge rebase rule. |
| N4: only one merge order and stale-constant loss risk | Resolved: §5 requires F5-only, F4-then-F5, and F5-then-F4 checks plus `import_surface.txt` after the second merge. |
| N5: wrong F4 ownership for `_log_size`/`_session_dead` | Resolved: §2.2 applies the PM helper decision: `_log_size`/`_socket_accepts`/`_alive_cached` move in F4; DB/SQL-reading `_session_dead` is F6. |
| N6: second release version omitted | Resolved: §5 names 0.13.1 for first QA merge and 0.13.2 for the rebased second merge. |
| N7: scope invariant lacked direct evidence | Resolved: §5 includes direct project-scope rejection and the existing outbox scope cases in the focused run. |
| N8: non-protocol test classes lacked owners | Resolved: §2.2 assigns `TestVerdictParse` to F3 and, under the later binding decision, `TestReplyState` to F12 without moving either in F5. |
| N9: parallel-GO intent trace lacked a decision row | Resolved: §1 scope source and `docs/decisions.md` row dated 2026-09-28 beginning “F4 (`adapters`) and F5 (`protocol`)” record the user-authorized parallel boundary. |
| Re-review B1: `_log_size`/`_alive_cached` had conflicting/no effective move owner | Resolved: §2.2 applies the database-access criterion in the decision beginning “Clarifies the live-probe row above”; both move in F4, and the shared F4 import/identity contract is explicit. |
| Re-review B2: `waive`/`adopt`/`gate` completion slice disagreed | Resolved: §2.2 retains the binding owners: `adopt` and `gate` complete in F6, `waive` in F8. |
| Re-review N3: `TestReplyState` owner conflicted | Resolved: §2.2 and §5.1 assign it with `reply_state` to F12 `views`, as the newest decision binds. |
| Re-review N4: focused proof omitted direct scope rejection | Resolved: §5.2 adds `tests/test_send.py`, the existing direct scope-rejection coverage. |
| Re-review N5: `NOTICE_SENDER` lacked a ledger row | Resolved: §2.2 assigns it to F8 `notices` with `_deliver_from_anjir`, as the newest decision binds. |
| Re-review N6: roadmap lacked the later carry-over | Reason: this spec does not edit the roadmap; the decision beginning “Clarifies the live-probe row above” assigns the F6/F8 carry-overs to their slice-docs commit. |
| Re-review N7: later composite import-cycle risk | Reason: outside F5; §6 routes any changed ownership boundary or observable behaviour to review, and the F6/F8 slice docs must evaluate their resulting dependency graph. The decision supplies an owner, not a waived dependency check. |
| Re-review N8: F4 line reference | Reason: addressed to the F4 author; F5 already records `_decode_output_text` at verified `anjir.py:427`. |

## Revision 3 changes

Applied the newest 2026-09-28 decision beginning “Clarifies the live-probe row
above”: F4 moves `_log_size` and `_alive_cached` under the database-access
criterion; its import/identity coverage includes both without changing N=3;
`NOTICE_SENDER` is F8; and `reply_state`/`TestReplyState` are F12. Added the
existing direct scope test to the focused acceptance run and recorded a
disposition for every re-review finding.

Revision 3.1: corrected the first and second merge releases to 0.13.1 and
0.13.2 under the 2026-09-28 decision row beginning “Corrects the”.
