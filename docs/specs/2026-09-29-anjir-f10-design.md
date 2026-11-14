# ANJIR F10: extract handoffs

**Status:** proposed normative slice specification, **revision 5** (2026-09-29). Scope: `docs/intent/f10.md`; binding decisions are the 2026-09-29 PM rows, including rows 50–57. F11 starts from master only after F10 merges. F10 releases **0.16.0** only after gates and user merge approval.

## 1. Outcome, boundary, and invariants

F10 creates `anjirlib/core/handoffs.py` in commit (a), then adds the three foundation §5 rule-1 AD3 operations in commit (b). Commit (a) is a pure move: returns, ledger writes, CLI/hook text and exits, SIGALRM/timeout policy, claim/lineage/tail rules, delimiter limits, and SessionStart fail-open behaviour remain unchanged. `claim_text`, `_claim`, and `_inject_handoff` move together; `anjir.claim_text = handoffs.claim_text` is an identity alias for the locked import surface, not a residual facade definition. Commit (b) may add result-shaping helpers, including a write helper where required; moved CLI functions retain their text returns.

`wrap_main` remains a facade until F13: it parses arguments, reads stdin, prints, opens connections, and calls F9 `outbox_write`. `_connect_any` and `_caller_ident` remain with it. It calls moved handoffs names through `handoffs` module attributes: this is the recorded facade call-site exception, not a compatibility duplicate.

`HANDOVER_CHECK_BUDGET` moves with `SESSION_START_BUDGET`, because the same assignment supplies moved `session_start_main`. `_thread_may_use` remains facade/F9; its only caller group is F9 `_drain_outbox`. Until F9, `_drain_outbox` may use facade aliases of `write_handoff`, `_seat_of`, and `AUTO_KEY`, unless a reached test patches that route.

## 2. Ownership, callback, and patch seams

| Destination | Exact names |
| --- | --- |
| `core.handoffs` | `HANDOFF_TITLE_MAX`, `HANDOFF_BODY_MAX`, `HANDOFF_BODY_WARN`, `LIST_DAYS`, `LIST_MAX`, `DELIM_OPEN`, `DELIM_CLOSE`, `AUTO_KEY`, `CODEX_INJECTED_PREFIXES`, `START_TOKENS`, `START_CHARS`, `TMUX_BIN`, `SESSION_START_BUDGET`, `HANDOVER_CHECK_BUDGET`, `_delim`, `_check_handoff`, `_handoff_key`, `write_handoff`, `_key_label`, `_saved_text`, `open_handoffs`, `_age`, `_list_lines`, `_handoff_source`, `_inject_handoff`, `_claim`, `claim_text`, `_seat_of`, `_auto_name`, `tokens`, `_rows`, `_cc_chain`, `cc_messages`, `codex_messages`, `_inside`, `_tail`, `_fit`, `_tmux_pane`, `pane_key`, `lineage_swap`, `pred_tail`, `_Timeout`, `_raise_timeout`, `_deadline`, `start_text`, `session_start`, `session_start_main`, `_seat_handoff`, `_deliver_seat_handoff`, `_claim_seat_handoff_text`. |
| new F10 callback seam | `_handover_checks_callback`, `_bind_handover_checks`, `_handover_checks_safely`: these are new F10 names, not moves. |
| facade/later owner | `wrap_main`, `_connect_any`, `_caller_ident`, `_thread_may_use`; existing facade `_handover_checks_safely` definition stays through F10; F9 outbox; F11 offer/accept/cancel/check; F12 views; F13 parser/dispatch/render. |

`_auto_name` moves with handoffs. Its current callers are `start_text`, `wrap_main`, F9 `_thread_may_use`, **and F11 `handover_accept`**; F11 imports it from `handoffs` at call time.

F10 follows F8's named-attribute-plus-wrapper pattern (`core/notices.py:34,59-62`): `handoffs._handover_checks_callback` is initially unbound; its wrapper reads it at call time and raises `RuntimeError` while unbound; `_bind_handover_checks(fn)` sets it. The facade binds its current check **definition**, not an alias. F11 subsequently binds `handoffs._bind_handover_checks(handover._handover_checks_safely)`; no closure captures a callback and handoffs imports neither F11 nor facade.

`_deliver_seat_handoff(adapters=None)` resolves its default late from `handoffs.adapters_module.ADAPTERS`. Facade `register`/`name` call the module attribute with `adapters=ADAPTERS`; core does not read facade state. `session_start` leaves F6's facade adapter pass-through set: five paths become four.

## 3. Commit (a): tests and complete patch table

Verified baseline: **513** tests. Add exactly four structural methods in `tests/test_handoffs.py`: `test_f10_facade_identity_and_callback_definition_exception`, `test_f10_import_and_callback_binding`, `test_f10_patch_target_scan`, and `test_f10_facade_and_f9_routes`. Commit (a) must be **517** tests on Python 3 and Python 3.12 under clean `env -i`, plus `git diff --check`, import-surface, direct-script, and installed-symlink controls. No release metadata changes in (a).

| Existing patch/route | Location | Required target and structural classification |
| --- | --- | --- |
| moved helper patches | `tests/test_handoffs.py:14,252,256,296,396,431,450,514` | `handoffs._tmux_pane`, `_claim`, `pane_key`, `_seat_of`; reached moved-SUT patches. |
| keyword-driven SessionStart patch | `tests/test_handoffs.py:433-436,462,478,489,516,527,539`, `TestSessionStartMain.main_` | Dynamic receiver and keyword/AST patch strings become `handoffs`; `SESSION_START_BUDGET` and `pred_tail` are moved-SUT. Structural scanner expands keyword keys, `Assign`/`AnnAssign`, and dynamic patch strings. |
| checks callback | `tests/test_handoffs.py:432,451` | `handoffs._handover_checks_callback`, never facade `_handover_checks_safely`; reached wrapper seam. Identity test exempts the retained facade definition. |
| adapters/register | `tests/test_handoffs.py:303,323-328` | `handoffs.adapters_module.ADAPTERS` and `handoffs.sessions.register_claude`; reached moved-SUT seam, proving explicit `adapters=self.ad`. |
| stale F6 allowlist and SessionStart adapter test | `tests/test_sessions.py:83,89,507-522` | Remove or retarget stale `TestSessionStart.start` allowlist entries; `test_register_claude_facade_adapter_pass_through` patches `handoffs.adapters_module.ADAPTERS` and `handoffs.sessions.register_claude`, proving `adapters=self.ad`. Reached moved-SUT seam. |
| SessionStart connection | `TestSessionStartMain` | Genuine facade CLI connection boundary; every collaborator reached after connection is a handoffs seam. |
| register-operation negative guard | `tests/test_api.py:290-293` | Registry `register` test, not facade `register`; its raising guard targets `handoffs._deliver_seat_handoff` and proves the operation never performs CLI delivery. |
| register/name delivery | `tests/test_handover.py:678,689,701,709` | Facade CLI routes through `handoffs._deliver_seat_handoff(..., adapters=ADAPTERS)`; dual-boundary route, not a moved-SUT test patch. |
| support roster route | `tests/support.py:233-237,270-276` | `HBase` reaches `_deliver_seat_handoff`; `core_roster.load_roster` at 274-276 is the reaching dependency for `_seat_of` (not facade `load_roster` at 270-272). Retained setup/dependency seams. |
| F9 drain | `anjir.py:748-760` | Explicit F9-deferred facade aliases only; scanner rejects any other F10 facade duplicate. |

The four new methods prove facade identity/no residual moved definition (including `claim_text`, except the retained callback definition), import direction plus unbound/bound callback, exhaustive patch classification (including keyword, loop/list/tuple and dynamic forms), and facade adapter/F9 negative routes. Named mutations—restoring a moved facade definition, importing `anjir`, bypassing/capturing callback, or retaining a reached facade/dynamic target—must fail their named structural test.

## 4. Commit (b): AD3 operations

Add `anjirlib/api/ops_handoffs.py` and import it from `anjirlib/api/http.py`. Every operation takes AD3-resolved identity; it never prints, parses arguments, reads environment/facade state/implicit cwd, and returns a closed JSON dict. Schema and operation-body `ValueError` happen before a write; `AnjirError` surfaces as in F6/F7. `handoffs_list` uses HTTP **POST**, because the router reads its arguments from the POST JSON body. Reads have schema tests in-process and over HTTP; writes have schema tests in-process and schema-valid HTTP **403-before-execution** route-rule tests.

`handoffs_list` accepts every identity resolved by the API, including HTTP `agent`, because it is a read. Each write (`wrap`, `claim`) accepts only a Claude `session` principal with registered string name; Codex, terminal, missing/non-string/unregistered identities raise `ValueError` before any write. Codex/terminal writes are FA carry-over. Operation `wrap` deliberately has no `unkeyed` input: the existing CLI `--unkeyed` path remains; unkeyed operation wrap is FA carry-over.

| Operation | Closed input | Exact JSON result / semantics |
| --- | --- | --- |
| `handoffs_list` read | `{cwd: string, days?: number|null, limit?: integer|null}`; non-empty `cwd`. Omitted `days` is `LIST_DAYS`; `days: null` means all ages; otherwise finite `>=0`. Omitted, `null`, or `0` `limit` means all rows; a positive integer caps count, with **no upper bound**. | `{handoffs: [{id, age_seconds, key_label, author_name, title}]}` in this key order. String fields except numeric non-negative `age_seconds`; unknown author is `"?"`. Current open rows newest first; never exposes body, cwd, project/native ids, or claimed fields. Invalid type/range fails before query. `cwd` only resolves `project_id` read-only; loopback path restriction is FA carry-over. |
| `wrap` write | `{cwd: string, title: string, body: string}`. `cwd` must be a non-empty string or `ValueError`; title/body must be non-empty strings satisfying `_check_handoff` limits or `AnjirError`; wrong types fail `ValueError`, all before write. | `{id: string, key: string|null, state: "open"}`; id is `w-` plus 12 hex. Uses moved validation/write logic. No stdin, identity selection, F9 queue, print, `_saved_text` long-body warning, or `_checkpoint`; those are CLI effects. |
| `claim` write | `{id: string}`; `who` is supplied only by identity. | `{id: string, state: "claimed"|"already_claimed_by_self"|"claimed_by_other"|"superseded", text: string, claimed: boolean}`. `state` is this closed operation-outcome enum, not raw ledger state. `claim_text` and write helper `claim_data` share one implementation; `text` is exact complete `claim_text`, including `note:`. `claimed=true` only for atomic winner; text is never null; unknown id remains `AnjirError`. |

Add exactly six methods, all in `tests/test_api.py`: `test_handoffs_list_schema_order_exclusions_in_process`, `test_handoffs_list_schema_over_http`, `test_wrap_schema_identity_and_no_cli_effect`, `test_claim_state_matrix_identity_and_text`, `test_wrap_http_403_before_execution`, and `test_claim_http_403_before_execution`. The first four are the required in-process schema tests; the last two are the required write HTTP route tests with registry guard and unchanged ledger. Commit (b) must be **523** (=517+6) tests on both interpreters. Update roadmap/release metadata only after gates; release 0.16.0 only after user merge approval.

## 5. Open questions

None for PM. Seat/Occupancy ordering is outside F10/F11 scope.

## 6. Revision 5 change log

| BA revision-3 finding | Resolution/evidence |
| --- | --- |
| F10 blocking 1 | §4 limits Claude identity to writes; list accepts every resolved identity, including HTTP agent, as F6 `sessions` does. PM decision row 55 binds it. |
| F10 major 2 | §4 states omitted `days=LIST_DAYS` and omitted `limit=None`, matching `open_handoffs`. |
| F10 major 3 | Replaced: §4 now follows PM row 57 with no upper bound. |
| F10 major 4 | `wrap.title` is required string; null is no longer admitted. |
| F10 major 5 | `unkeyed` is removed from the operation input; the CLI path remains and operation support is FA carry-over (PM row 56). |
| F10 minor 6 | `claim.text` is defined as complete `claim_text`, including `note:`. |
| F10 minor 7 | §3 adds `tests/support.py:270-274` and all four `tests/test_handover.py` register/name routes with classifications. |
| F10 minor 8 | §3 corrects API:290-293: registry-register negative guard, not facade register; target evidence remains `_deliver_seat_handoff`. |
| F10 rev-4 major 1 | §2–3 retarget `tests/test_sessions.py:83,89,507-522`; F6 pass-through changes 5→4. |
| F10 rev-4 major 2 | §4 removes the limit upper bound; `LIST_MAX` remains SessionStart-only. |
| F10 rev-4 major 3 | §2 makes callbacks new, retains facade definition, and exempts it from identity test. |
| F10 rev-4 minor 4 | §4 closes `claim.state` enum. |
| F10 rev-4 minor 5 | §3 corrects roster seam and adds `HBase` route. |
| F10 rev-4 minor 6 | §4 states cwd/title/body validation and errors. |
| F10 rev-4 minor 7 | §1/§4 authorize shared write helper `claim_data`. |
| F10 rev-4 minor 8 | §4 states POST for list HTTP schema. |
