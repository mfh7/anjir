# F4 post-implementation QA: luna-maya seat (GLM 5.3 via codex-p zai-codex, workspace-write sandbox), commit e439184

Run 2026-09-28 11:30-11:37 WIB in copy ~/work/worktrees/anjir/f4-qa. Final answer verbatim:

OK

- **Deliverable**: HEAD `e4391848af9a5ec5201ef6d4db079697545eca3c` di slice F4.
- **Suite gates**: `env -i HOME="$HOME" PATH="$PATH" python3 ...` dan `python3.12 ...` masing-masing menjalankan **489 tests**. Lokal sandbox: `FAILED (errors=24, skipped=2)`, dan semua 24 error adalah `PermissionError [Errno 1] Operation not permitted` saat socket bind. Ini sesuai environment limit yang sudah ditandai; PM host WIB 11:29 melaporkan **489 OK** di kedua interpreter.
- **Focused adapters**: kedua interpreter `Ran 31 tests`, `OK (skipped=1)`. Coverage meliputi model/turn/liveness, stale transcript/rollout, parser states, offset reset, unavailable logs, `Codex.saw_in_turn`, dan transport. Satu skip adalah socket-bind sandbox.
- **Structural/import**: `test_f4_facade_reexports_are_identical`, `test_f4_move_has_no_facade_definition_or_backedge`, dan `test_codex_deliver_uses_adapter_subprocess_collaborator` semua `ok`. Import-surface juga `ok`. Direct identity check: `IDENTITY_NAMES=15`, `IDENTITY_ALL_IS=True`.
- **CLI**: dari `/tmp`, executable `anjir` vs direct `anjir.py` dengan interpreter wrapper sama: `--help` rc `0/0` dan byte-identical; invalid arg rc `2/2` dan byte-identical.
- **Workspace**: tidak ada file tracked yang aku ubah; hash dokumen salinan sebelum/sesudah sama. Status dirty awal tetap hanya dokumen salinan QA.
PM note: the 24 `test_api.py` socket-bind errors are the QA sandbox TCP limit; the pm reran the full suite on the host at 11:29 WIB: 489 OK on python3 3.14.7 and python3.12.
