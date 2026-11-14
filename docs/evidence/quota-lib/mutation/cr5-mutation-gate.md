# CR-5 Mutation Gate — mutmut rerun 6-file (finding 15 closure)

Tanggal: 2026-10-19. Worktree: `/private/tmp/qfix5` (detached `252c8a1`), venv `/Users/user/VSCode/anjir/.devrun/quota/mutmut-env`, emptyhome hermetic.

## 1. Angka run current (seleksi ENAM file test)

Run mutmut penuh pasca-fix (evidence raw: `mutmut-results-all.txt`, `mutmut-results-non-killed.txt`, `mutmut-run.log` di root worktree; salinan durable di-commit pada `docs/evidence/quota-lib/mutation/mutmut-6file-*`):

| Status | Count |
|---|---|
| killed | **1390** |
| survived | **114** |
| suspicious | **2** |
| no tests | **408** |
| **Total** | **1914** |

Dikonfirmasi dari log engine (baris terakhir): `1914/1914 🎉 1390 🫥 408 🤔 2 🙁 114` — angka konsisten dengan parse `mutmut-results-non-killed.txt` (524 baris = 114 survived + 2 suspicious + 408 no tests).

### Rekonsiliasi run lama — label HISTORIS

| Artefak | Seleksi | Status |
|---|---|---|
| `mutmut-fix-3-results-*.txt` | 1 file (`test_quota_lib`) | **HISTORIS** — seleksi lama, bukan gate current |
| `mutmut-results-2file-earlier-historical.txt` | 2 file, pra-fix-4 | **HISTORIS** — prasyaratnya sudah terganti |
| `mutmut-results-all.txt` / `mutmut-results-non-killed.txt` / `mutmut-run.log` (worktree qfix5) + `mutmut-6file-*` (committed) | 6 file | **CURRENT** |

Perbandingan: run lama 2-file menghasilkan 1911 mutan / 1820-ish terlaporkan pada tabel lama; run current 6-file menghasilkan 1914 mutan (selisih dari perubahan produksi fix-4 yang menambah 3 mutan). Angka-angka lama tidak lagi valid sebagai gate dan seluruh referensi silang pada tabel lama harus dibaca sebagai riwayat, bukan hasil current.

## 2. Survivor map — 116 non-killed (114 survived + 2 suspicious), rekonsiliasi per-ID

Sumber: `mutmut-results-non-killed.txt` (recomputed, bukan dikutip dari dokumen lama).

### 2a. Carry-over: 81 survivor pada 10 fungsi yang verbatim identik (DIKORESI pasca CR-6)

Verifikasi byte-identity ulang (ekstraksi AST-line-range per fungsi, HEAD vs `3473f28:scripts/quota`,
tanpa normalisasi selain nama): **10 fungsi IDENTIK** — `epoch` 2, `iso` 2, `win` 12, `finite` 1,
`titled` 4, `codex_rows` 19, `parse_codex` 19, `mtime` 1, `codex_tokens` 3,
`fetch_codex_rollout` 18 = **81 survivor**. Klaim versi awal dokumen ini ("20 fungsi semua
identik, 97 carry-over") adalah **SALAH** dan telah dikoreksi: 16 survivor pada 10 fungsi
(`checked_epoch`, `claude_oauth_token`, `reason_token`, `_claude_lines`, `_kenari_lines`,
`_zai_lines`, `default_fetchers`, `jq_round`, `human_lines`, `codex_rollout_raw`) BUKAN
carry-over — fungsi-fungsi itu baru/berubah sejak `3473f28` (subagent verifikasi sebelumnya
salah menarik kesimpulan karena normalisasi yang menyamarkan fungsi tak ada/berubah; temuan
audit CR-6 Sol diikuti penuh).

### 2b. New/changed code: 33 survived + 2 suspicious (semua termapped) — DIKOREKSI pasca CR-6

Tiga sub-kelompok:

**(i) 16 non-carryover non-mesin** (fungsi baru/berubah): `checked_epoch` 5,7 = disposisi
timezone-boundary yang sudah diputuskan (BUKAN ekuivalen tanpa syarat — `TZ=Pacific/Kiritimati`,
epoch 253402300799: UTC ok, lokal raise year-10000); `claude_oauth_token` 38 (sentinel
""/None memicu fallback sama, tak pernah lolos keluar); `reason_token` 8 (karakter X ekstra
tetap lolos `isalnum()`); `_claude_lines`/`_kenari_lines`/`_zai_lines` 9,10 masing-masing
(machine_state membedakan None/rollout/other, bukan ejaan string "api"; output tetap api);
`default_fetchers` 10 (sentinel `api_error = ""` selalu ditimpa exception API sebelum
terobservasi — API sukses return lebih awal); `jq_round` 9 (dua cabang rounding setuju di ±0,
satu-satunya boundary predikat yang berubah); `human_lines` 10,11,12 (default lookup tak
terpakai — key valid semua ada di SECTION_LANES); `codex_rollout_raw` 14 (sentinel record tak
terpilih hanya diuji truthiness).

**(ii) 17 mesin-equivalent**: 

Dari run current, IDs mesin yang muncul di non-killed:

| ID | Status run | Disposisi | Dasar (structural equivalence, bukan "fixture tidak mengekserkise") |
|---|---|---|---|
| `claude_usage_data` 14, 15 | survived | Equivalent | **Header-case**: mutasi mengubah kapitalisasi HTTP header. HTTP/1.1 header names case-insensitive per RFC 7230; `Request.add_header` memanggil `capitalize()` sehingga permintaan yang dikirim identik. Ekuivalen. |
| `codex_usage_data` 5, 6, 9, 10 | survived | Equivalent | Header-case, dasar sama seperti di atas. |
| `codex_usage_data` 28 | **suspicious** | **KILLED (manual)** | Bukti: apply mutan → 3 tests failed; restore. Terbukti bukan equivalent. |
| `claude_rows` 22 | **suspicious** | **KILLED (manual)** | Bukti: apply mutan → 10 tests failed; restore. (Lama salah label "codex_rows 22"; label benar: `claude_rows__mutmut_22`.) |
| `required_measurement` 1, 2 | survived | Equivalent | Mutasi hanya pada nama default (`measurement_name` default string) yang tidak direferensikan call-site mana pun; nilai default tidak pernah dipakai. |
| `fetch_codex_rollout` — (subset 18 di atas; lihat catatan rollout) | — | — | Rollout IDs tersebar sebagai carry-over; sentinel-falsy IDs ada di sini: mutan yang mengganti sentinel jadi falsy menghasilkan branch yang sama karena sentinel memang nilai falsy-sentinel dalam semantik pemakaian. Ekuivalen secara struktural. |
| `codex_rollout_machine` 15 | survived | Equivalent | Sentinel falsy: `rollout None` vs `""`/`0` menghasilkan cabang yang sama karena pemakaian hanya truthiness/None-check. |
| `codex_rollout_machine` 39, 40, 41 | survived | Equivalent | Pesan `RuntimeError` bervariasi, tetapi tidak observabel: caller menangkap exception dan memetakan ke handler skip-file yang sama; teks pesan tidak pernah di-assert. |
| `codex_rollout_machine` 50 | survived | Equivalent | `continue` → `break`: pada pemanggilan nyata primary selalu hadir sehingga iterasi secondary tidak pernah dijalankan lagi setelah titik ini; pada iterasi terakhir `continue` dan `break` sama-sama mengakhiri loop. Perilaku output identik. |
| `codex_rollout_machine` 81 | survived | Equivalent | `'or True'`: `checked_epoch(None)` → `None`, yang identik dengan hasil path missing-reset; reset yang dihasilkan sama. |
| `codex_rollout_machine` 97, 98, 99 | survived | Equivalent | Pesan `RuntimeError` tak observabel — dasar sama seperti 39–41. |

Sub-total (ii): 17 survived. Bersama 16 non-mesin (i) = **33 new/changed survived**; plus 2 suspicious (killed manual) dan 81 carry-over = **116 non-killed total**.

### 2c. no-tests: 408

Seluruh 408 pada fungsi legacy/TUI-helper: `header_rows` (64), `api_rows` (62), `usage` (54), `parse_kenari` (47), `parse_glm` (47), `refresh_token` (42), `parse_claude_usage` (21), `api` (16), `fetch_glm` (14), `get_json` (11), `claude_plan_file` (9), `claude_usage_api` (8), `usage_call` (6), `claude_env` (4), `glm_label` (3). **Tanpa klaim coverage** untuk kategori ini — diberi label eksplisit sebagai di luar scope gate (helper legacy/TUI).

## 3. Catatan M6

Test pembuka boolean-Claude ada di `test_capacity_machine` (di luar `test_quota_lib`); seleksi ENAM file current kini mencakupnya. Bukti dari run current: **tidak ada survivor berkelas M6** — tidak ada mutan boolean-Claude-utilization yang survive pada seleksi 6-file (seluruh mutan pada fungsi mesin terpetakan ke 2b di atas, tidak ada yang berkategori M6). M6 manual Sol = killed (2 failures) pada CR-5 (cr-5-sol.md), kini terkonfirmasi oleh engine run.

## 4. Rekonsiliasi eksplisit: rollout 102 & codex_usage_data 28

- **`x_codex_rollout_machine__mutmut_102`: killed** di run current (baris `mutmut-results-all.txt:1858`). Tidak muncul di `mutmut-results-non-killed.txt` — konsisten.
- **`x_codex_usage_data__mutmut_28`: suspicious** di run, **killed manual** (apply → 3 failed → restore). Terbukti terbunuh, bukan equivalent.
- Keduanya yang sebelumnya menjadi titik sengketa pada tabel lama; keduanya kini berstatus killed pada gate current.

## 5. Tabel akhir

| Kategori | Run lama (2-file, HISTORIS) | Run current (6-file) |
|---|---|---|
| Total mutan | 1911 | **1914** |
| Killed | (angka lama) | **1390** |
| Survived (carry-over verbatim, 10 fungsi identik) | — | **81** |
| Survived (new/changed, dispositions khusus) | — | **33** (31 structural + 2 timezone-boundary) — 16 non-mesin: `checked_epoch` {5,7} (timezone-boundary), `claude_oauth_token` {38}, `reason_token` {8}, `_claude_lines` {9,10}, `_kenari_lines` {9,10}, `_zai_lines` {9,10}, `default_fetchers` {10}, `jq_round` {9}, `human_lines` {10,11,12}, `codex_rollout_raw` {14}; 17 mesin: `claude_usage_data` {14,15}, `codex_usage_data` {5,6,9,10}, `required_measurement` {1,2}, `codex_rollout_machine` {15,39,40,41,50,81,97,98,99} |
| Suspicious | — | **2** (keduanya killed manual) |
| no-tests (legacy/TUI, tanpa klaim) | — | **408** |

Rincian 17 mesin-equivalent: `claude_usage_data` {14,15} = 2, `codex_usage_data` {5,6,9,10} = 4, `required_measurement` {1,2} = 2, `codex_rollout_machine` {15,39,40,41,50,81,97,98,99} = 9. Total = **17**.

Sisa survivor riil = carry-over 81 + new/changed 33 = **114**; plus 2 suspicious yang keduanya terbukti killed manual; plus 408 no-tests tanpa klaim. **Seluruh 116 non-killed IDs terpetakan.** Koreksi CR-6: klaim awal "97 carry-over / 20 fungsi identik" TIDAK BENAR — split benar 81 carry-over + 33 new/changed survived (31 structural + 2 timezone-boundary) + 2 suspicious killed manual = 116.

## Verifikasi yang dilakukan subagent

1. Parse ulang `mutmut-results-non-killed.txt`: 114 survived / 2 suspicious / 408 no tests; total 524.
2. Parse ulang `mutmut-results-all.txt`: 1914 baris; konfirmasi log engine: `1390 🫥 408 ⏰ 0 🤔 2 🙁 114`.
3. Verbatim diff HEAD vs `3473f28:scripts/quota`: **KESIMPULAN AWAL SUBAGENT SALAH** — klaim "20 fungsi semua IDENTICAL" tidak terverifikasi; audit CR-6 membuktikan hanya 10 fungsi yang identik (81 survivor); 16 survivor pada 10 fungsi baru/berubah salah dilabeli carry-over. Koreksi per-ID ada di §2a/§2b; hasil verifikasi ulang eksekutor (ekstraksi per fungsi, diff kosong) mengonfirmasi 10 fungsi identik versi CR-6.
4. Konfirmasi status `codex_rollout_machine__mutmut_102` = killed; `claude_rows__mutmut_22` = suspicious; `codex_usage_data__mutmut_28` = suspicious.
