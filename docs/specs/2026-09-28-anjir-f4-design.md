# ANJIR F4: extract `adapters`

Status: normative design for F4, **revision 3**, 2026-09-28

Scope source: `docs/intent/f4.md`, `docs/decisions.md`, and the foundation
design AD1--AD3 and sections 4--6. The intent record and decision log govern
over earlier planning material. The checkout is characterization evidence, not
authority for a product decision. The PM decisions dated 2026-09-28 on
parser/state placement, live probes, later-slice completion, views ownership,
and merge/test policy bind this revision (the 2026-09-28 decision rows
beginning “F4 moves the adapter-specific transcript parsers”, “Live-probe and
log helpers”, “F5 keeps `waive`, `adopt` and `gate`”, “Structural acceptance
checks”, and “Clarifies the live-probe row above”).

## 1. Purpose and boundary

F4 is a pure extraction of harness-adapter implementation from `anjir.py` to
`anjirlib/core/adapters.py`. It preserves how ANJIR reads harness-owned logs,
observes a harness runtime, and delivers text to Claude Code or Codex. It does
not change delivery reliability, messaging semantics, database state, or any
user-facing CLI/hook/API behaviour.

F4 is internal under AD3: it adds no operation, registry entry, schema, HTTP
route, principal, authorization rule, or server behaviour. It does not write
transcripts or rollouts; those remain read-only harness-owned sources.

## 2. Exact layout, facade import, and ownership

F4 creates `anjirlib/core/adapters.py`. It imports only stdlib modules and
`anjirlib.core.errors.AnjirError`; it does not import `anjir.py`, API, CLI,
protocol, sessions, send, notices, outbox, handover, or handoffs. In
particular it does **not** import DB or envelope helpers: the only former
candidate needing them, `delivery_state`, stays in the facade for F7.

`anjir.py` imports the adapter module and its re-exported names inside its
existing lines 20--26 hook-safe `try` block. An adapter import failure therefore
uses the existing `anjir: cannot import anjirlib (...)` stderr path and
`_hook_exit_code()` exit, rather than creating an unguarded import failure.
After that guarded import, the facade binds the re-exports directly; it must
not wrap, subclass, copy, or recreate them. Until F13, each listed F4 facade
name is the identical object from `anjirlib.core.adapters`.

### 2.1 Boundary and deferred-name ledger

Every name at the F4/F5 seam or deferred to a later extraction has exactly one
owner below. Line references are current-characterization locations in
`anjir.py`; they are not post-move destinations.

| Name | Current file:line | F4 action | Owner slice | Basis |
| --- | --- | --- | --- | --- |
| `STALE_AFTER` | `anjir.py:90` | move | F4 `adapters` | Adapter turn threshold; keep distinct from F5's `STALE_RESERVED`. The row beginning “Structural acceptance checks” requires both after either merge order. |
| `_home` | `anjir.py:281` | move | F4 | Harness-home lookup. |
| `_newest` | `anjir.py:285` | move | F4 | Harness-log discovery. |
| `_scan_back` | `anjir.py:290` | move | F4 | Harness JSONL reader. |
| `_read_from` | `anjir.py:307` | move | F4 | Adapter log-offset reader. |
| `claude_delivery_state` | `anjir.py:325` | move | F4 | Adapter-specific Claude transcript parser; row beginning “F4 moves the adapter-specific transcript parsers”. |
| `codex_delivery_state` | `anjir.py:341` | move | F4 | Adapter-specific Codex rollout parser; same binding row. |
| `DELIVERY_PARSERS` | `anjir.py:354` | move | F4 | Registry of the two adapter parsers; same binding row. |
| `delivery_state` | `anjir.py:357` | stay | F7 `send` | Orchestrates session-row read, offset and envelope header; foundation §4 assigns delivery state to `send.py`, as the row beginning “F4 moves the adapter-specific transcript parsers” binds. |
| `Claude` | `anjir.py:376` | move | F4 | Claude adapter implementation. |
| `_decode_output_text` | `anjir.py:427` | move | F4 | Used only by `Codex.saw_in_turn`. |
| `Codex` | `anjir.py:447` | move | F4 | Codex adapter implementation. |
| `_log_size` | `anjir.py:667` | move | F4 `adapters` | Takes no `conn` and runs no SQL; it is an adapter log helper under the row beginning “Clarifies the live-probe row above”. |
| `send` | `anjir.py:679` | stay | F7 `send` | Send orchestration and delivery offset ownership. |
| `conditions` | `anjir.py:851` | stay | F8 `notices` | Consumer of delivery/liveness state, not an adapter. |
| `_socket_accepts` | `anjir.py:917` | move | F4 | Standalone AF_UNIX runtime probe; no DB access, under the row beginning “Live-probe and log helpers”. |
| `_session_dead` | `anjir.py:930` | stay | F6 `sessions` | Takes `conn` and reads the session row, so it remains a session helper under the row beginning “Clarifies the live-probe row above”. |
| `waive` | `anjir.py:953` | stay | F8 `protocol` completion | It stays facade-compatible until F8; `_deliver_from_anjir` is also used by `flush_notices`, as the row beginning “Clarifies the live-probe row above” binds. |
| `adopt` | `anjir.py:985` | stay | F6 `protocol` completion | It stays facade-compatible until F6, as the row beginning “Clarifies the live-probe row above” binds. |
| `gate` | `anjir.py:1003` | stay | F6 `protocol` completion | It stays facade-compatible until F6, as the row beginning “Clarifies the live-probe row above” binds. |
| `_alive_cached` | `anjir.py:1402` | move | F4 `adapters` | Takes no `conn` and runs no SQL; the cached adapter liveness helper moves with `Claude.is_alive(s)` under the row beginning “Clarifies the live-probe row above”. |
| `ADAPTERS` | `anjir.py:1684` | move | F4 | The sole `{"claude": Claude, "codex": Codex}` registry. |
| `notify_codex_seen` | `anjir.py:1855` | stay | F8 `notices` | Notice projection consumer. |
| `codex_stop` | `anjir.py:1874` | stay | F9 `outbox` | Stop-hook/outbox orchestration. |
| `claim_replies` | `anjir.py:226` | stay | F5 `protocol` | Ledger write; the row beginning “F3 keeps adapter/session/render-dependent roster and whoami behavior” assigns it to F5. |
| `codex_messages` | `anjir.py:2240` | stay | F10 `handoffs` | Tail formatting, not rollout parsing. |
| `pred_tail` | `anjir.py:2348` | stay | F10 `handoffs` | Handoff tail consumer. |
| `register_claude` | `anjir.py:2363` | stay | F6 `sessions` | Session registration. |
| `session_start` | `anjir.py:2451` | stay | F6 `sessions` | Session-start orchestration. |
| `_deliver_from_anjir` | `anjir.py:897` | stay | F8 `notices` | Notice delivery dependency of `waive` and `flush_notices`; it remains facade-compatible until F8. |
| `NOTICE_SENDER` | `anjir.py:1208` | stay | F8 `notices` | Notice sender configuration moves with notices, as the row beginning “Clarifies the live-probe row above” binds. |
| `reply_state` | `anjir.py:2600` | stay | F12 `views` | Its only callers are `_open_verdicts_lines`, `_unanswered_lines`, and `log_text`; the row beginning “Clarifies the live-probe row above” assigns it to views. |
| `TestReplyState` | `tests/test_protocol.py:157` | stay | F12 `views` | Read-model/view coverage; it remains in its current file until F12 moves it, under the same binding row. |
| `STALE_RESERVED` | `anjir.py:89` | stay | F5 `protocol` | Protocol reservation threshold; must survive adjacent-conflict resolution with F4's `STALE_AFTER` (row beginning “Structural acceptance checks”). |
| `upsert_session` | `anjir.py:555` | stay | F6 `sessions` | Session binding/orchestration. |
| `_send_profile` | `anjir.py:618` | stay | F6 `sessions` | Registration-follow-up delivery, owned with session binding. |
| `watch` | `anjir.py:1276` | stay | F8 `notices` | Watcher/notices orchestration. |

The facade re-exports every F4-moved name above, including underscored helpers
and `STALE_AFTER`. Thus `anjir.ADAPTERS is adapters.ADAPTERS`, `anjir.Claude is
adapters.Claude`, and the same identity rule applies to every F4 row marked
move. Existing facade consumers keep using the facade alias until their own
slice moves. They do not acquire an adapter-to-protocol dependency.

## 3. F5 seam and merge rule

The allowed dependency direction is:

```
db/errors + envelope (F2/F3) --> F7 delivery_state / F6 sessions
stdlib + errors              --> F4 adapters --> later consumers
F5 protocol                  --> db/errors only
```

F4's module has no F5 dependency. F5's `protocol.py` must not import F4;
F5's later facade consumers may use F4 compatibility aliases until their own
move. `delivery_state` remains in the facade and F7, so F4 does not import
`db._col` or `envelope_header`. The parser registry moved to F4 is consumed by
that future F7 orchestrator through `adapters.DELIVERY_PARSERS` or its facade
identity alias; it is not duplicated.

The first F4/F5 slice that passes QA merges as 0.13.1. The second rebases onto
the new master, retains both `STALE_AFTER` and `STALE_RESERVED`, restates its
test counts, reruns both full suites and the import-surface test on the
combined tree, then releases as 0.13.2. This follows the newest decision row
beginning “Corrects the”, which supersedes the version numbers in the row
beginning “Structural acceptance checks”. The second PR owner resolves adjacent
imports/constants and version/CHANGELOG conflicts during that rebase.

## 4. Invariants

- Claude transcript lookup, model/permission selection, turn state, socket
  liveness, and newline-delimited AF_UNIX delivery remain behaviourally
  unchanged.
- Codex rollout lookup, model/turn-start lookup, in-turn reply proof,
  `/usr/sbin/lsof` liveness, and `codex queue --thread ... --message ...`
  delivery remain unchanged, including existing 5-second and 10-second
  timeouts and `AnjirError` text.
- Partial/malformed JSONL tolerance, stale/rotated-log reads, parser outcomes,
  and `_socket_accepts` tri-state semantics remain unchanged.
- `delivery_state` retains its current SQL/session-row read, offset-reset and
  envelope-header behaviour in the facade; F4 moves only its adapter parsers.
- CLI arguments, stdout/stderr, hook/API behaviour, exit codes, database rows,
  schema, retry/error policy, permissions and transport commands are unchanged.
- Core adapter implementation resolves its own globals. Direct implementation
  tests may patch `adapters.subprocess.run`; patching `anjir.subprocess.run`
  also affects the shared stdlib module today, so F4 does not claim that it is
  invalid. Unmoved facade consumers retain all 20 existing facade `ADAPTERS`
  patches until their owner moves.

## 5. Tests and acceptance

The decision baseline is **486** discovered tests per interpreter. F4 adds
**N = 3** suite tests, so its required post-move count is **486 + 3 = 489** on
both `python3` and `python3.12`.

The three new tests assert:

1. every F4 moved facade name has object identity with
   `anjirlib.core.adapters`;
2. no moved name still has a definition in `anjir.py`, and `adapters.py` has
   no import of the facade/protocol/later modules;
3. a patched `adapters.subprocess.run` is the collaborator used by
   `Codex.deliver`, proving the implementation's patch seam without asserting
   that the shared `anjir.subprocess` module is ineffective.

`TestAdapters` and `TestPermissionMode` move their direct system-under-test
references to `anjirlib.core.adapters`. The parser-only cases move from
`TestDeliveryState` into an adapter-owned parser test class. The remaining
`delivery_state(conn, m, adapters)` cases stay facade/F7 coverage (their
temporary file location does not change in F4), because that orchestrator does
not move. `TestMidTurnReply` does **not** move wholesale: its first test at
`tests/test_outbox.py:307` exercises `codex_stop` and `send`, so it remains in
`test_outbox.py` as a self-contained outbox test. Its shared `setUp` and
`rollout` helper at lines 292--322, together with all **10** direct
`Codex.saw_in_turn` tests at lines 324--388, move to the adapter test home as
`TestCodexSawInTurn`. This changes test location and class structure only; it
does not change the 486 + 3 = 489 test contract.

QA acceptance is all of the following:

1. Run `python3 -m unittest discover -s tests -t tests` and the equivalent
   `python3.12` command; each passes 489 tests.
2. Run focused adapter tests proving Claude and Codex model/turn/liveness and
   transport behaviour, missing/stale transcript/rollout cases, parser states,
   offset reset, unavailable logs, and `Codex.saw_in_turn`.
3. Run the three structural tests above, including direct facade/core identity
   and the no-duplicate/no-back-edge assertion.
4. Verify the installed executable and direct `anjir.py` invocation from
   another cwd retain stdout, stderr and exit status.
5. On the combined tree, the second PR reruns both full suites and the
   identity/import-surface test after rebase, and inspection confirms both
   stale constants remain. A failure, a duplicate definition, a facade import
   back-edge, count difference, or observed behaviour change blocks merge.

## 6. Exclusions and open questions

No migration or user action occurs. F4 excludes F5 protocol extraction;
F6 sessions and its later `adopt`/`gate` protocol completion; F7
send/delivery-state orchestration; F8 notices and its later `waive` protocol
completion; F12 views/read-model ownership; outbox, handover, handoffs, CLI,
API changes, new harnesses, retries, timeout changes, and product-policy work.
There are no open product questions: the PM made the placement and merge
decisions cited above.

## Revision 2 changes

- Applied the PM rows beginning “F4 moves the adapter-specific transcript
  parsers”, “Live-probe and log helpers”, “F5 keeps `waive`, `adopt` and
  `gate`”, and “Structural acceptance checks”: parser-only F4 move,
  `delivery_state` to F7, explicit live-probe/session-helper split, and
  rebase-first merge order.
- Added a complete boundary/deferred-name ledger, guarded facade-import rule,
  486 + 3 test contract, mixed `TestMidTurnReply` split, and executable
  combined-tree acceptance checks.
- Review response: (1) `delivery_state` now stays for F7; (2) all four
  live/log helpers have explicit rows; (3) mixed `TestMidTurnReply` is split
  by test method; (4) the second-PR rebase is an acceptance check; (5) the
  count is 486 + 3; (6) the decision log records the F4/F5 authorization and
  findings; (7) the shared-subprocess patch claim is corrected; (8) adapter
  imports are inside the hook-safe facade guard.

## Revision 3 changes

- Applied the row beginning “Clarifies the live-probe row above”: `_log_size`
  and `_alive_cached` now move to F4 `adapters`; `adopt` and `gate` complete
  in F6, `waive` in F8; `_deliver_from_anjir` and `NOTICE_SENDER` are F8; and
  `reply_state` plus `TestReplyState` are F12 views.
- Corrected `_decode_output_text` to `anjir.py:427`, replaced all decision-row
  numbers with their opening words, and specified the exact 1/10
  `TestMidTurnReply` split and helper home. The three structural tests and the
  required count remain 486 + 3 = 489.
- Version correction: the newest decision row beginning “Corrects the” sets
  the pure-refactor releases to 0.13.1/0.13.2.
