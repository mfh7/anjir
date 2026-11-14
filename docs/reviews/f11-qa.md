# F11 QA (Luna Maya seat, GLM 5.3 via `codex-p zai-codex`), commits 6c0e4a3 + 62c5200

Run 2026-09-29 18:05-18:22 WIB in throwaway clone `qa-f11` at `62c5200`, `ANJIR_DB` inside the clone (slice worktree unchanged afterwards: pm checked status and HEAD `62c5200`). Verdict OK. Report verbatim:

OK

1. **Full gates** — Aku jalankan dua gate persis dengan `env -i`. Keduanya menemukan `Ran 533 tests`, `errors=33, skipped=2`; di `python3` dan `python3.12`, jumlah traceback `PermissionError: [Errno 1] Operation not permitted` juga tepat 33, semuanya gagal bind TCP lokal. Sesuai instruksi, ini aku catat sebagai sandbox limitation, bukan product failure. Host PM sudah memberi gates 527 setelah A dan 533 setelah B pada kedua interpreter.
2. **Isolasi non-socket** — `tests/test_handover.py` hijau `65/65` di Python 3 dan 3.12. Tiga operation schema tests di `tests/test_api.py:847`, `tests/test_api.py:903`, dan `tests/test_api.py:981` juga hijau `3/3` di kedua interpreter.
3. **Commit A** — Parent chain benar: `6c0e4a3` dari `cdab2d6`, dan `62c5200` dari `6c0e4a3`. AST audit menunjukkan 15 fungsi + 6 konstanta = 21 nama pindah, dengan isi hanya berubah secara mechanical untuk module alias dan callback seam. `anjirlib/core/handover.py:1` mengimpor `handoffs`; `anjirlib/core/handoffs.py` tidak punya reverse import handover. Tepat empat `test_f11_*` ditambahkan.
4. **CLI nyata** — Dengan `ANJIR_DB` absolut di `.qa-runtime/state-cli2.db`: offer menghasilkan `h-1aa88fa9ae67` dan launch command; `status --all-sessions` menampilkan section `HANDOVER`; accept one-shot ditolak `not alive` exit 2 karena adapter benar melihat session mati; cancel sender exit 0 dan DB menjadi `cancelled / cancelled by sender`.
5. **Moved checks** — Probe `.qa-runtime/qa_routes.py:1` membuktikan `session-start=1 register=1 send=1` pemanggilan checker, dan `handoffs._handover_checks_callback is core_handover._handover_checks_safely`.
6. **AD3 operations** — Probe `.qa-runtime/qa_operations.py:1` lulus: tiga operation terdaftar sebagai write/paired dengan input closed dan output key order sesuai spec; 18 invalid identity dan 8 invalid schema ditolak sebelum write dengan ledger unchanged; offer launch benar; accept tidak print stdout; cancel menghasilkan row cancelled; fileless offer mengembalikan `file=handoff:<handoff_id>`.
7. **Wait bound** — Fake clock menghasilkan `wait=10`, `poll=0.2`, total `10.2`, 51 polls; memenuhi `10 <= total < 10.4`. Implementasi ada di `anjirlib/core/handover.py:364`.
8. **HTTP guard** — TCP bind tidak bisa diuji di sandbox. Aku panggil `Handler._route` in-process dengan bearer valid dan `registry.call` sengaja raising jika dieksekusi: ketiga `handover_offer`, `handover_accept`, dan `handover_cancel` mengembalikan `403 {"error":"write operations need a paired principal (FA)"}` tanpa menyentuh registry. Guard ada di `anjirlib/api/http.py:126`.

Tidak ada acceptance criterion F11 yang belum terpenuhi, dan aku tidak menemukan regresi non-socket.
---

# Targeted QA re-check after fix 98d7388 (GLM 5.3)

Run 2026-09-29 18:55-19:07 WIB in throwaway clone `qa-f11-r2` at `98d7388`, `ANJIR_DB` inside the clone. Verdict OK. Report verbatim:

OK

1. **Operation schema kini benar.** `handover_offer` mengharuskan `["seat", "file"]` dan tetap mengizinkan `file` bertipe string/null di `anjirlib/api/ops_handover.py:20`. Input `{"seat":"pm"}` ditolak dengan `handover_offer: $.file: required`, dan digest seluruh database tidak berubah.

2. **`file:null` dan `file:""` tetap lolos open-seat handoff.** Dengan open handoff `w-...`, keduanya mengembalikan dan menyimpan `file: "handoff:<id>"`; output lolos schema, key order benar, dan tiap offer menambah satu handover plus satu event.

3. **Absolute file tetap bekerja.** Offer dengan path absolut mengembalikan path yang sama dan launch berisi `read <absolute-path>`. Output lolos schema dan ledger bertambah tepat satu offer/event.

4. **Identity refusal tetap benar.** Terminal, Codex, nama hilang, native id kosong, dan native id non-string semuanya ditolak `ValueError` dengan digest database tidak berubah.

5. **CLI tidak berubah.** Diff `62c5200..98d7388` untuk `anjir.py` adalah 0 byte; `--file` masih optional di `anjir.py:1249`. CLI tanpa `--file` sukses memakai handoff, CLI dengan absolute file sukses, dan cancel setelah masing-masing sukses.

6. **Gate dijalankan keduanya.** `python3`: 533 tests, 33 errors, 2 skipped. `python3.12`: 533 tests, 33 errors, 2 skipped. Semua 33 error adalah sandbox `PermissionError: Operation not permitted` pada `socket.bind`, jadi tidak aku hitung sebagai product failure sesuai brief.

7. **Verdict QA re-check: lulus.** Cek fungsional in-process dan CLI memakai `ANJIR_DB` di dalam clone; tidak menyentuh `~/.anjir`.