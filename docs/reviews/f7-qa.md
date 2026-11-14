# F7 QA (Luna Maya seat, GLM 5.3 via codex-p zai-codex), commit 1d18489

Run 2026-09-29 07:28-08:xx WIB in detached worktree f7-qa. Report verbatim:

OK

**Findings**
- Full suite: sandbox ran 509 tests on `python3` and `python3.12`; only 27 TCP-bind `PermissionError`s occurred. Host evidence supplied by PM: 509/509 OK on both interpreters.
- Focused gates: `test_sessions.py` 7/7 OK, `test_send.py` 38/38 OK, and all three non-socket F7 operation tests passed on both interpreters.
- Import/facade: `anjir.send`, `delivery_state`, and `resolve_resend` are identical to `anjirlib.core.send`; import-surface missing names `[]`; `http.ops_send is ops_send`; registry records `send/write/('paired',)`.
- Operation: valid Claude send returned `{"msg_id": "...", "results": {"terra": "sent"}}`. Codex, terminal, agent HTTP, unregistered, unnamed, empty recipients, `cwd`, `adapters`, `resend_of`, and wrong types were refused with `ValueError` and zero writes.
- CLI: real script from another cwd printed `anjir 0.14.0`, exit 0. Facade `main` with adapter double verified reply, verdict, `--fyi`, `--deadline`, `--resend-of`, and `--new --cross-project`; seven deliveries, correct DB flags, and no watcher for FYI.
- Worktree: `git diff --check` exit 0. No tracked or untracked file changed by QA; existing copied F7 docs remain as delivered.