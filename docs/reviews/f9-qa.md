# F9 QA (Luna Maya seat, GLM 5.3 via `codex-p zai-codex`)

## Round 1, commit 64990cc (2026-09-30 01:12-01:29 WIB, clone `qa-f9`, ANJIR_DB inside the clone)

Report verbatim:

OK

1. **Gerbang utama**
   - **Repro:** jalankan persis `env -i HOME="$HOME" PATH="$PATH" UV_CACHE_DIR="$ROOT/.uv-cache" python3 -m unittest discover -s "$ROOT/tests" -t "$ROOT/tests"`, lalu ulangi dengan `python3.12`.
   - **Hasil:** keduanya menjalankan **546 tests**. Di sandbox ini ada **33 errors** pada `python3` dan **33 errors** pada `python3.12`; semua error terverifikasi sebagai TCP `socket.bind()` → `PermissionError: [Errno 1] Operation not permitted`, bukan kegagalan produk: `qa-gate-python3.log:1171`, `qa-gate-python312.log:906`, `qa-final-audit.log:25`.
   - Untuk menutup celah itu, aku jalankan ulang **513 non-bind tests** di kedua interpreter: `513/513 OK (skipped=2)` pada `qa-nonbind-python3.log:954` dan `qa-nonbind-python312.log:764`.
   - Ini konsisten dengan PM gate di luar sandbox yang kamu berikan: 546 OK pada `python3` dan `python3.12` under `env -i`.

2. **Commit boundary dan pure move**
   - **Repro:** `git -C "$ROOT" show -s --format='%H%n%P%n%s' 64990cc` dan `git diff --check d886820 64990cc`.
   - **Hasil:** parent `64990cc` tepat `d886820`, subject `refactor(anjir): extract outbox transport`, versi masih `0.17.0`, dan `diff --check` exit 0: `qa-final-audit.log:1`.
   - Changed paths tepat sepuluh file Commit A: `qa-final-audit.log:11`.
   - Perbandingan AST `d886820:anjir.py` versus `anjirlib/core/outbox.py` menunjukkan perubahan hanya kualifikasi collaborator menjadi module attribute, misalnya `send(...)` → `send.send(...)`, `event(...)` → `db.event(...))` dan fallback `ADAPTERS` → `adapters_module.ADAPTERS`; logika alur, SQL, field, error boundary, dan atomics tetap sama.

3. **Facade dan adapters identity**
   - **Repro:** import `anjir` dan `anjirlib.core.outbox`, cek identity sebelas nama, parse facade AST, lalu spy `core_outbox.codex_stop` saat memanggil `anjir.main(["codex-stop"])`.
   - **Hasil:** sebelas nama moved semuanya identical by object, `anjir.outbox is core.outbox`, tidak ada assignment/definition moved di facade, dan `UNDELIVERED_EVENTS` tetap facade-only: `qa-facade-surface.log:1`.
   - CLI spy membuktikan payload non-dict berubah menjadi `{}` dan kwargs berisi `adapters is anjir.ADAPTERS == True`; jadi catatan developer aman—tidak perlu melanggar scanner dengan patching `anjir.ADAPTERS`: `qa-facade-surface.log:16`.
   - Focused structural route juga pass: `test_f9_import_direction_and_facade_routes ... ok`.

4. **`anjir outbox-write` dan wrap**
   - **Repro:** dari cwd di dalam clone, dengan `ANJIR_DB` file di dalam clone dan `CODEX_THREAD_ID` UUID, jalankan `outbox-write` untuk `--new`, normal send, `--kind extend`, `--resend-of`, `--fyi`, `--verdict`, dan `wrap --title ... --unkeyed`.
   - **Hasil:** new send dan extend exit 0; record memuat field lengkap, thread dari env, `new:true/false`, `kind`, flags, dan tidak menyisakan `.tmp`: `qa-manual-writes.log:9`.
   - Normal verdict dan resend terspool dengan flag/ID benar; invalid `--fyi --verdict`, `--deadline --fyi`, dan `--max-hops 31` exit 2 dengan pesan existing: `qa-send-variants.log:1`.
   - Wrap dari Codex identity mengeluarkan `handoff queued; saved at the end of this turn`, exit 0: `qa-manual-writes.log:17`.
   - Focused `TestWrapCodex` membuktikan seat key, pane, renamed session, forged key, thread isolation, dan SQL narrowing: **13/13 OK**: `qa-focused-wrap.log:14`.

5. **`codex-stop`, drain, report, dan edge cases**
   - **Repro:** buat Codex rollout `task_started` sebelum mtime spool, lalu kirim JSON valid ke `anjir codex-stop`.
   - **Hasil:** exit 0; semua tiga spool current-turn terdrain. New send gagal karena recipient belum register, extend gagal karena conversation belum dibuka, wrap tersimpan sebagai `w-07700e24cefc`; events sesuai dan spool kosong: `qa-valid-drain-result.log:1`.
   - Report top-level keys tepat `drained_at`, `results`, `version`; `version=1`, dan setiap result mempunyai tujuh field konsisten: `qa-valid-drain-result.log:20`.
   - Non-dict `[]` dan invalid dict `{"foo":"bar"}` selalu exit 0 dan menghasilkan `stop_payload_invalid` dengan shape keys yang benar: `qa-invalid-payloads.log:1`.
   - Own bad record menghasilkan `outbox_failed` lalu file hilang; expired file menghasilkan `outbox_expired`; other-thread file dan invalid-JSON file tetap tidak diproses secara tidak sah: `qa-edge-stop-result.log:1`.
   - Report unread di-append pada stop berikutnya: `qa-append-stop-result.log:3`. Drain kosong tidak membuat report/file delivery sama sekali: `qa-empty-stop-result.log:1`.
   - Reply header `[reply_to=m-nope] answer` menghasilkan result `unmatched` plus event `reply_failed`, tanpa blocking exit: `qa-reply-stop-result.log:1`.
   - Unsafe thread `../../evil` menghasilkan `delivery_report_skipped` dan tidak membuat file delivery: `qa-report-skip-event.log:1`.

6. **Perbandingan observable terhadap base `d886820`**
   - **Repro:** `git show d886820:anjir.py > qa-base-anjir.py`, jalankan base dan current dengan argumen setara untuk outbox-write, invalid CLI, wrap Codex, dan codex-stop non-dict.
   - **Hasil:** field spool base/current identik kecuali `written_at`: `qa-base-comparison.log:8`.
   - Output dan exit status CLI juga sama persis untuk invalid new/extend, invalid verdict, wrap Codex, dan non-dict stop: `qa-cli-base-current-comparison.log:1`.

7. **Test shape**
   - **Repro:** AST hit test methods di `TestOutboxStructural`.
   - **Hasil:** tepat empat method F9: facade identity, import direction/facade routes, whole-suite patch scanner, dan drain/stop integration: `qa-final-audit.log:22`.
   - Total discovery count juga tepat **546**, sesuai rencana `542 -> 546`.

Kesimpulan QA: Commit A memenuhi F9 spec revision 3 dan AC1–AC6. Tidak aku temukan regresi produk; satu-satunya sandbox issue adalah TCP bind refusal yang sudah dikecualikan dan terbukti bukan produk failure.