# F6 QA (Luna Maya seat, GLM 5.3 via codex-p zai-codex), commit c81e22d

Run 2026-09-29 00:41-00:5x WIB in detached worktree f6-qa. Report verbatim:

blocking: `register` tanpa `name` dapat mengembalikan row sesi lain, bukan row post-registration

- **Unmet criterion:** spec §4 mengharuskan `name` optional dan output tepat satu post-registration record. Implementasi membuang nama efektif dari `register_claude`, lalu memakai `name=None` ke `session_rows`; akibatnya mengambil semua row dan mengembalikan row pertama alphabetical (`anjirlib/core/sessions.py:181`, `anjirlib/core/sessions.py:182`, `anjirlib/core/sessions.py:185`).
- **Repro:** temp DB berisi `aaa`; panggil `registry.call("register", ..., {"cwd":..., "socket":None})` tanpa `name`, `native_id="new-sid"`.
- **Output:** `operation_returned={'name':'aaa',...,'last_model':'old-model',...}`; sebenarnya row baru adalah `new_native_record=[{'name':'claude-new-sid',...,'last_model':'qa-model',...}]`; assertion gagal: `returned 'aaa', but new native id is 'claude-new-sid'`.
- **Test gap:** `test_register_operation_claude_schema_in_process` hanya membuktikan named registration pada ledger satu row; tidak menguji optional `name` dengan row lain yang sorts lebih dulu.
- **Checks lain lolos:** focused F6(a) 319/319 dan non-HTTP F6(b) 267/267 di Python 3.14/3.12; empat in-process operation tests 4/4; import surface dan CLI/symlink dari cwd lain OK; facade identity 12/12; mutation notice/patch-target/forbidden-import gagal sebagaimana diharapkan.
- **Suite lengkap:** kedua interpreter menemukan 502 tests; 26 errors semuanya `PermissionError` TCP bind dan 0 product failures di sandbox ini. Host evidence dari PM (502 OK di kedua Python) tersedia, tapi tidak menghapus blocker repro di atas.
- Tidak ada tracked file kuubah; status akhir tetap hanya dokumen slice yang sudah ada sejak awal.
---

# QA re-check after fix 43dfe8a (GLM 5.3), 2026-09-29 00:58-01:0x WIB. Report verbatim:

OK

- Repro fix terkonfirmasi: unnamed `register` sekarang mengembalikan `claude-new-sid`, bukan `aaa`; ledger tetap `[aaa, claude-new-sid]`. Probe menampilkan `last_model: "qa-model"` dan `model_source: "transcript"`. Perubahan kunci ada di `anjirlib/core/sessions.py:178`.
- Regression test di `tests/test_api.py:301` lolos pada `python3` dan `python3.12`: `Ran 4 tests ... OK`.
- Mutation control di salinan `/tmp`: kode `sessions.py` dikembalikan ke `c81e22d`, test gagal dengan `AssertionError: 'aaa' != 'claude-new-sid'`, exit `1`.
- Recheck risiko: F6(a) `Ran 319 tests ... OK (skipped=1)` dan F6(b) non-HTTP `Ran 267 tests ... OK (skipped=1)` di kedua interpreter.
- Full suite TCP tidak diulang di sandbox ini; pakai host evidence yang kamu berikan: 502 OK di `python3` dan `python3.12`.
- `git diff --check` lolos. Tidak ada tracked file kuubah; status akhir tetap hanya dokumen slice yang sudah kotor sejak awal.