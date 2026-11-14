# ANJIR F11: extract handover

**Status:** proposed normative slice specification, **revision 5** (2026-09-29). Scope: `docs/intent/f10.md`. F11 starts from master only after F10 merges and releases **0.17.0** only after gates and user merge approval.

## 1. Outcome and ownership

F11 creates `anjirlib/core/handover.py`, then implements its three foundation §5 rule-1 operations. `handover` imports `handoffs` for `_seat_handoff`, `_claim_seat_handoff_text`, `_auto_name`, and callback binding; handoffs has no reverse import. Commit (a) preserves every offer/accept/cancel/check transaction, CLI text result/exit, and best-effort post-commit effect. Commit (b) may add explicit-identity result-shaping helpers; old CLI functions retain text returns and environment-resolved caller semantics.

| Destination | Exact names |
| --- | --- |
| `core.handover` | `HANDOVER_NOTICE_AFTER`, `HANDOVER_CLAIM_STALE`, `HANDOVER_TAIL`, `HANDOVER_OPEN_ONLY`, `HANDOVER_ACCEPTED_WAIT`, `HANDOVER_ACCEPTED_POLL`, `_open_offer`, `handover_offer`, `handover_cancel`, `_handover_recipient`, `_seat_rebound`, `_offer_is_open`, `_cancel_offer`, `_cancel_notice`, `_handover_notice`, `_offer_file_text`, `handover_checks`, `_handover_checks_safely`, `_accept_refusal`, `_wait_for_claims`, `handover_accept`, `_send_profile_callback`, `_bind_send_profile`, `_send_profile_safely`. |
| facade/later owner | `_send_profile` remains its current facade definition through F11; Seat/Occupancy owns its final placement (profile/brief delivery per seat). F9 outbox aliases; F12 views/`_handover_status`; F13 parser/dispatch/render. |

`_handover_recipient` is F11 duty although F12 calls it through `handover` at runtime. `HANDOVER_CHECK_BUDGET` is F10-owned. Core imports neither `anjir`, F9, F12, F13, nor API.

F11 uses the F8 named-attribute/wrapper pattern: `handover._send_profile_callback` is initially unbound; `_send_profile_safely` reads it at call time and raises `RuntimeError` while unbound; `_bind_send_profile(fn)` sets it. The facade binds its own `_send_profile` definition. Thus moved `handover_accept` uses the wrapper but `_send_profile` itself is neither moved nor aliased. After F11 defines handover, core calls `handoffs._bind_handover_checks(handover._handover_checks_safely)`; facade separately calls `notices._bind_handover_checks(handover._handover_checks_safely)`. No callback is captured.

## 2. Commit (a): tests and complete patch/call-site table

Baseline is F10(b) **523**. Add exactly four structural methods in `tests/test_handover.py`: `test_f11_facade_identity_and_callback_bindings`, `test_f11_import_direction_and_callback_failures`, `test_f11_loop_and_cli_stub_patch_scan`, and `test_f11_offer_accept_check_integration`. Commit (a) must be **527** tests on Python 3 and Python 3.12 under clean `env -i`, plus diff/import-surface/direct-script/installed-symlink controls.

| Existing patch or facade route | Location | Required target/routing and structural classification |
| --- | --- | --- |
| loop-variable post-commit seams | `tests/test_handover.py:492-495` | Tuple-loop targets become `handover._send_profile_callback`, `handover._wait_for_claims`, `handover._handover_notice`; reached moved-SUT patches. Scanner expands loop tuple literals. |
| F10 checks callback | `tests/test_handoffs.py:432,451` | `handoffs._handover_checks_callback`, never facade or handover wrapper; SessionStart reaches F10 wrapper. |
| direct checks and registry guard | `tests/test_handover.py:484,562`; `tests/test_api.py:290-293` | Direct checks patch `handover.handover_checks`. API site is registry-register negative guard and in F11 targets `handover._handover_checks_safely`, proving register does not invoke it. |
| roster/session/adapters | `tests/test_handover.py:52,77,280,311,319,394,486,506,537,563,583,678,689,701,709` | `handover.roster.load_roster`, `handover.sessions._bind_session`, and late `handover.adapters_module.ADAPTERS`; facade CLI/register adapter patches are dual-boundary seams. |
| connection | `tests/test_handover.py:93,103` | Genuine facade CLI connection boundary. |
| F10 SessionStart seams | `tests/test_handoffs.py:303,323-328`, `TestSessionStartMain.main_` | `ADAPTERS`/`register_claude`/connect remain F10 seams; F11 structural scan classifies them as outside moved handover SUT. |
| sessions allowlist | `tests/test_sessions.py:71-78` | Handover entries stay valid through `adapters=ADAPTERS` pass-through; structural scan classifies them as existing F6/F11 adapter seams. The `FACADE_ADAPTER_TESTS` rule-5 module set retains the combined F7/F8 edits required by PM decision row 42. |
| CLI-arm collaborator stub | `tests/test_notices.py:702` | `handover.handover_offer`; permitted CLI-arm collaborator stub, not a moved-SUT patch. |
| F9 host check | `anjir.py:872` | Facade alias stays until F9 and calls `handover._handover_checks_safely` with local adapters. |
| F8 binding | `anjir.py:2014` | Facade calls `notices._bind_handover_checks(handover._handover_checks_safely)`. |
| CLI handover arms | `anjir.py:2217-2225` | `handover.handover_accept(conn, seat, adapters=ADAPTERS)`, cancel and offer are module-attribute calls; offer arm alone also starts sender watcher. No facade duplicate. |
| register/send checks | `anjir.py:2246,2295` | Both call `handover._handover_checks_safely(..., adapters=ADAPTERS)` through module attribute; `2245` is F10 `_deliver_seat_handoff`, not a check call. |

The four new `tests/test_handover.py` methods prove facade identity/no duplicate; import direction and both callback bindings; exhaustive loop/CLI-stub patch scan with raising guards; and offer-accept-check end-to-end with F10 injection/F12 status. Importing facade, restoring duplicate, using an unbound/rebound callback, or retaining reached facade/loop target fails its named test.

## 3. Commit (b): AD3 operations

Add `anjirlib/api/ops_handover.py`, import it from `anjirlib/api/http.py`, and add `handover_offer_data`, `handover_accept_data`, and `handover_cancel_data` to core. These helpers take explicit AD3 identity/request values, never read environment, process cwd, or facade state, share current private logic, and shape returned rows/generated values into dicts. Operations do not print; schema and `ValueError` precede writes; `AnjirError` surfaces. Each write permits only Claude `session` identity with registered string name; Codex, terminal, missing/non-string/unregistered identity raises `ValueError` before write. Codex/terminal operation principals are FA carry-over. HTTP writes are always 403-before-execution.

| Operation | Closed input | Result and side effects |
| --- | --- | --- |
| `handover_offer` | `{seat: string, file: string|null, model?: string|null, permission_mode?: string, to?: string|null, backup?: string|null}`. A supplied `file` must be non-empty absolute path or fails `ValueError` before write. `null` and `""` use existing open-seat-handoff path and fail `AnjirError` if no such handoff exists. Defaults: `model=null`, `permission_mode="auto"`, `to=null`, `backup=null`. | `{id: string, seat: string, state: "open", file: string, launch: string}` in that order; id is `h-` plus 12 hex. `file` is `handoff:<id>` when the handoff path is used. `launch` is the CLI-equivalent command. It does **not** start the sender watcher: CLI arm retains that side effect; operation watcher start is FA carry-over. |
| `handover_accept` | `{seat: string}`. | `{id: string, seat: string, state: "accepted", text: string}`. `text` is exactly the CLI core return: `you now hold seat ...` plus newline and claimed handoff text when present; with no handoff it is only that first line. It executes core profile delivery, bounded wait, accepted notice, claim, and handover checks, all existing best-effort semantics. The wait can block up to `HANDOVER_ACCEPTED_WAIT` (10 seconds). An unregistered identity raises `ValueError` before writes, unlike CLI refusal event/notice behaviour. |
| `handover_cancel` | `{seat: string}`. | `{id: string, seat: string, state: "cancelled"}`. Terminal-user cancellation remains CLI-only. |

Add exactly six methods, all in `tests/test_api.py`: `test_handover_offer_schema_absolute_file_defaults_and_no_watcher`, `test_handover_accept_schema_text_effects_and_wait_bound`, `test_handover_cancel_schema_identity`, `test_handover_offer_http_403_before_execution`, `test_handover_accept_http_403_before_execution`, and `test_handover_cancel_http_403_before_execution`. The first three are in-process schema tests; the last three are schema-valid HTTP 403 route tests with registry guard and unchanged ledger. Commit (b) must be **533** (=527+6) tests on both interpreters. Update roadmap/release metadata after gates; release 0.17.0 only after user merge approval.

## 4. Open questions

None for PM. Seat/Occupancy ordering is outside F10/F11 scope.

## 5. Revision 5 change log

| BA revision-3 finding | Resolution/evidence |
| --- | --- |
| F11 major 1 | A supplied file must be absolute; null retains the existing open-seat-handoff path, so `abspath` never reads process cwd. |
| F11 major 2 | Accept `text` is defined exactly for handoff and no-handoff outcomes. |
| F11 major 3 | API:290-293 is corrected as registry negative guard; after F11 it targets `handover._handover_checks_safely`, matching facade route. |
| F11 major 4 | Offer watcher omission and FA carry-over are explicit. |
| F11 minor 5 | `_send_profile` remains facade definition through F11; Seat/Occupancy is named owner. Core uses named callback plus `_send_profile_safely` wrapper. |
| F11 minor 6 | Offer defaults are explicit. |
| F11 minor 7 | Operation unregistered accept differs from CLI refusal event/notice and fails before write. |
| F11 minor 8 | Accept's 10-second maximum wait is contractual. |
| F11 rev-4 minor 1 | §3 states the null-file result `handoff:<id>`, matching `handover_offer` handoff path. |
| F11 rev-4 minor 2 | §3 defines empty string as the same absent-file handoff path, matching current truthiness branch. |
| F11 rev-4 minor 3 | §2 corrects check sites to `anjir.py:2246,2295`; 2245 is F10 delivery. |
| F11 rev-4 minor 4 | §2 classifies `tests/test_sessions.py:71-78` pass-through and F8 rule-5 module-set edit. |
