# F8 code review (claude-opus-5-5, headless read-only), commit 79e36d8

Run 2026-09-29 06:56-07:0x WIB. Report verbatim:

OK

F8 code review: developer DeepSeek V4.1 Flash, reviewer Opus 5.5, diff `8ed097c..79e36d8`. No blocking or major findings.

**What was checked**
- **Move list:** all 16 names in spec §2 moved to `anjirlib/core/notices.py`. The only body change is rewriting calls to go through module aliases: `db.*`, `adapters_module.ADAPTERS`, `envelope.new_msg_id`, `protocol.*` and `sessions.get_session`.
- **Facade:** `anjir.py` re-exports every moved name by identity.
- **Bindings:** the three binding seams exist, and an unbound one raises its own `RuntimeError`.
- **Call sites:**
  - The handover arm, the send arm and `codex_stop` call `notices.start_watcher`. `codex_stop` also calls `notices.notify_codex_seen`.
  - `open_messages` stays a facade call, as the 2026-09-29 decision row says.
- **Spawn:** the spawned command is unchanged; the script path is now the bound `realpath(anjir.__file__)`.
- **Shared test patch:** `tests/support.py` now patches `notices.start_watcher`, without `create=True`.
- **Old behaviour kept:** tests that patch `anjir.handover_checks` still reach `watch`. The stored callback is the facade `_handover_checks_safely`, which looks up `handover_checks` at call time (`tests/test_handover.py:560-567`). No test patches `anjir.delivery_state` on a moved notice path.
- **Focused rerun:** `test_notices`, `test_sessions`, `test_handover` and `test_verdicts` on python3.12 under `env -i`: 131 tests, OK. I did not rerun the full suite.

**Merge order:** F8 merges safely in either order. F7's plan reads `notices._delivery_state_callback`, which F8 defines at `notices.py:33`. The facade binds its callables at `anjir.py:2186`, after any F7 `core.send` import near the top of the file. Whichever slice rebases second gets a text-only conflict around `anjir.py:96-125`. The rows dated 2026-09-29 in `docs/decisions.md` already cover the shared `FACADE_ADAPTER_TESTS` and allowlist edits and the `FACADE_SEND_STUBS` entry.

**Findings**
1. **minor** `anjir.py:494-497`: four blank lines remain where the moved functions were cut (E303). Fix: keep two.
2. **minor** `anjir.py:16`: the facade no longer uses `select`; only `_wait_for_logs` did. Fix: remove it from the import line.
3. **minor** `tests/test_notices.py`, `test_notices_import_graph_and_cross_slice_bindings`: F7 is detected with `try: import anjirlib.core.send / except ImportError`. If `send.py` exists but its own import fails, the combined-tree identity check is silently skipped. Fix: use `importlib.util.find_spec`, as F7's plan does (line 61).
4. **minor** `anjir.py:124-125`: the sessions section header now says "facade re-exports both", which is unclear because `NOTICE_SENDER` has moved out. Fix: drop the F8 clause.
5. **minor (evidence)** Spec §6 requires a record showing every mutation was reversed, and nothing in the commit records it. The two import mutations the developer reported (`core.send`, `core.handover`) fail with `ImportError` when the module loads, not at the named assertion. That is acceptable, because the import-allowlist equality check in the same test also rejects them. Fix: record it in the PR or the developer report.
