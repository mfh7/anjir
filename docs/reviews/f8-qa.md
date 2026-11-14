# F8 QA (Luna Maya seat, GLM 5.3 via codex-p zai-codex), commit 79e36d8

Run 2026-09-29 06:56-07:0x WIB in detached worktree f8-qa. Report verbatim:

OK

**Hasil QA**
- Gate penuh: `python3` dan `python3.12` masing-masing `Ran 506 tests`; sandbox QA menghasilkan `errors=26, skipped=2`, dan klasifikasi `python3.12` menunjukkan `26/26` error adalah `PermissionError: [Errno 1] Operation not permitted` saat API socket-bind. Ini sesuai batas sandbox. Host PM sudah rerun 506 OK di kedua interpreter pada 06:56 WIB sesuai instruksi task.
- Focused: structural F8 `4 tests OK`; `test_notices` `33 OK`; `test_outbox` `28 OK`; `test_handover` `61 OK`; `test_cli` `37 OK`; `test_packaging` `25 OK`; foundation `13 OK`; behavior/waive/codex-stop `10 OK`.
- Independent probe: 16/16 moved facade names identity; import graph hanya stdlib + F2–F6; seen notice terkirim dan menutup request; expired deadline terkirim dan menutup request; `waive` menghapus block dan memberi notice reviewer; spawn command `[python, entry, "watch", "--session", name]` dengan `DEVNULL`, log, dan `start_new_session=True`.
- CLI cwd lain: direct `--help` exit 0, symlink `roster` exit 0, symlink `codex-stop` dengan `{}` exit 0 dan mencatat `stop_payload_invalid`.
- Implementasi kunci: `anjirlib/core/notices.py:103`, `anjirlib/core/notices.py:144`, `anjirlib/core/notices.py:214`, dan facade caller di `anjir.py:1004`.
- QA tidak mengubah tracked file. Worktree tetap pada kondisi awal slice docs: `docs/decisions.md` modified plus beberapa dokumen F8 untracked.

