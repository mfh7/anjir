> **SUPERSEDED (2026-10-19, code review round 1 finding 7).** The survivor accounting in this
> file is replaced by `REPORT.md` in this directory. It treated `_claude_config_dir`,
> `_epoch_of` and `claude_oauth_token` as verbatim carry-over (they are new/changed code),
> and it argued that "no tests" mutants were covered by subprocess suites. Do not cite it.

# Laporan implementasi test karakterisasi + run mutmut ulang (slice 183 survivor)

Sumber rencana: `.devrun/quota/mutants-report/survivor-analysis.md` §3 (cluster C-1..C-12).
Semua test ditulis ke `tests/test_quota_lib.py` (satu-satunya file test dalam seleksi mutmut).
`scripts/quota_lib.py` TIDAK diubah (diverifikasi `git status` bersih di akhir).

## Angka sebelum vs sesudah

| Status (mutmut 3.8.0) | Sebelum | Sesudah | Delta |
|---|---|---|---|
| killed | 448 | 636 | +188 |
| survived | 314 | 125 | −189 |
| suspicious | 6 | 7 | +1 |
| no tests | 832 | 832 | 0 |
| **Total** | 1600 | 1600 | |

- Run ulang: full re-run 1.600 mutan (cache dihapus, lihat "Mekanika mutmut" di bawah);
  log `.devrun/quota/mutmut-run-after.log`, dump `.devrun/quota/mutants-report/mutmut-results-after.txt`
  (`mutmut results` hanya mencetak non-killed: 125 survived + 7 suspicious + 832 no-tests;
  killed = 1600 − 964 = 636).
- **+7 killed-manual**: 7 mutan yang klasifikasinya tetap `suspicious` diverifikasi per-mutan
  dengan `mutmut apply` + `pytest tests/test_quota_lib.py` — SEMUANYA gagal test nyata
  (bukti per-mutan: `.devrun/quota/mutants-report/killed-manual-evidence.txt`).
  **Effective killed = 643** (448 → 643, +195).
- Breakdown +195: **174 sesuai anggaran 183** (167 net survived→killed di fungsi cluster
  + 7 killed-manual) + **21 kill carry-over bonus** dari test baru yang berbagi helper lama
  (`codex_tokens` −9, `RateLimited.__init__` −6, `codex_rows` −4, `parse_codex` −1, `win` −1).

Suite: `HOME=$EMPTY python3 -m unittest tests.test_quota tests.test_atria_usage
tests.test_quota_lib tests.test_capacity tests.test_capacity_machine` → **Ran 132 tests ... OK**
(86 sebelumnya + **46 test baru**). `HOME=$EMPTY python3 scripts/quota --self-test` → ok.

## Test baru per cluster (46 total) — verdict per cluster

| # | Kelas / test baru | Jumlah | Mutan mati | Sisa hidup + alasan | Selisih vs analisis |
|---|---|---|---|---|---|
| C-1 | `RetryAfterCase`: `test_header_both_cases_and_default`, `test_invalid_values_fall_back` | 2 | 18/18 | 0 | sesuai |
| C-2 | `AccountPredicatesCase.test_home_argument_is_not_the_home_env` (**MANDAT home**) | 1 | 4/6 (`_7`,`_8` a+b) | `claude_account_a/b__mutmut_10` (`.claude`→`.CLAUDE`) — ekuivalen FS APFS case-insensitive; di Linux mati oleh `test_account_predicates` yang ada | sesuai (KILL 4 / JUSTIFY 2) |
| C-3 | `ClaudeUsageDataCase` U1–U5 (`test_request_bearer_header_url_and_default_timeout`, `test_missing_token_message_exact`, `test_429_is_rate_limited_with_header`, `test_http_500_message_exact`, `test_non_dict_payload_message`) | 5 | 22/24 | `claude_usage_data__mutmut_14/_15` (case nama header → `Request.add_header` capitalize, ekuivalen penuh) | sesuai (KILL 22 / JUSTIFY 2) |
| C-4 | `ClaudeRowsCase` A1–A5 (`test_b_account_normalizes_config_dir`, `test_forwards_timeout_and_opener`, `test_invalid_window_skipped_not_fatal`, `test_missing_resets_is_none`, `test_no_windows_message_exact`) | 5 | 12/13 + **1 killed-manual** (`claude_rows__mutmut_22`, opener dibuang; 7 test gagal nyata — 6 gagal via jalur error stub, 1 via assertion `test_forwards_timeout_and_opener`) | 0 | analisis A2 memang memprediksi mutan ini tetap `suspicious` di klasifikasi coverage; ditutup sebagai killed-manual sesuai §0.3 |
| C-5 | `CodexUsageDataCase` X1–X6 (`test_headers_account_id_and_default_timeout`, `test_no_account_id_header_when_account_missing`, `test_429_is_rate_limited_with_header`, `test_401_refreshes_token_and_retries_with_new_account`, `test_401_without_refresh_reraises_and_skips_refresh`, `test_500_message_exact`) (**MANDAT header/401/429**) | 6 | 28/33 + **1 killed-manual** (`codex_usage_data__mutmut_28` = `== 401` → `!= 401`; berpindah survived→suspicious; 3 test 401 gagal nyata) | `codex_usage_data__mutmut_5/_6` (`Authorization` case) + `_9/_10` (`ChatGPT-Account-Id` case) — ekuivalen penuh via `key.capitalize()` | sesuai (KILL 29 / JUSTIFY 4) |
| C-6 | `CodexMachineRowsCase` M1–M4 (`test_not_an_object_message_exact`, `test_non_dict_rate_limit_is_windows_error`, `test_primary_missing_secondary_kept`, `test_invalid_primary_pct_skips_to_secondary`) | 4 | 9/9 | 0 | sesuai |
| C-7 | `FetchKenariRequestCase.test_get_json_called_with_exact_url_header_value` | 1 | 11/11 | 0 | sesuai |
| C-8 | `KenariMachineRowsCase` K1–K2 (`test_pct_math_and_zero_defaults`, `test_unknown_window_key_falls_back_and_pct_key_kept`, fixture `KENARI_EDGE`) | 2 | 16/16 | 0 | sesuai |
| C-9 | `ZaiMachineRowsCase.test_missing_values_default_to_zero` | 1 | 2/2 | 0 | sesuai |
| C-10 | `FetchZaiRequestCase` Q1–Q3 (`test_get_json_and_read_key_args_without_env`, `test_env_file_wins_and_get_json_never_runs`, `test_explicit_json_path_beats_env`) | 3 | 14/19 + **5 killed-manual** (`fetch_zai__mutmut_1/_2/_5/_6/_7` — 5 suspicious lama; `test_env_file_wins_and_get_json_never_runs` gagal di SEMUA mutan ini sebagai kegagalan test deterministik, plus `ZaiSeamCase` lama ikut gagal) | 0 | analisis memprediksi 5 suspicious ini mati sebagai assertion bersih di run ulang; klasifikasi mutmut tetap `suspicious` (asosiasi coverage memilih subset yang kena jalur error), ditutup killed-manual sesuai §0.3 |
| C-11 | `CodexRolloutMachineCase` O1–O6 (`test_newest_by_mtime_beats_filename_desc/_asc`, `test_slice_is_exactly_20`, `test_invalid_utf8_line_still_parses_later_line`, `test_newest_corrupt_file_falls_back_to_older`, `test_unknown_window_label_passthrough`, `test_empty_home_message_exact`) | 7 | 17/17 | 0 | O6 dipecah jadi 2 test (label 90min + pesan HOME kosong) |
| C-12 | `CodexRolloutRawCase` W1–W9 (`test_newest_by_mtime_beats_filename_desc/_asc`, `test_slice_is_exactly_20_raw`, `test_invalid_utf8_then_valid_line`, `test_line_without_marker_is_skipped`, `test_broken_json_line_is_skipped`, `test_rate_limits_without_primary_is_ignored`, `test_unreadable_newest_entry_falls_back`, `test_message_exact`) | 9 | 14/15 | `codex_rollout_raw__mutmut_14` (`last = None` → `""`) — sentinel falsy ekuivalen | sesuai (KILL 14 / JUSTIFY 1) |

**Total 183 = 174 killed (167 via run + 7 killed-manual) + 9 justified** — persis verdict analisis §4.
Tidak ada mutan anggaran yang tersisa hidup tanpa justifikasi.

## Verifikasi mandat plan

1. **Cabang header/401/429 `codex_usage_data` (33 mutan):** semua mutan fungsional mati.
   Sisa hidup hanya 4 mutan ekuivalen case-nama-header (`_5/_6/_9/_10`, `capitalize()` pada
   `Request.add_header` — byte jaringan & objek Request identik) + `_28` (jalur 401) yang
   mati manual (bukti: 3 test 401 gagal, `killed-manual-evidence.txt`).
2. **Argumen `home` predikat akun:** `claude_account_a/b__mutmut_7` dan `_8` semuanya killed
   oleh `AccountPredicatesCase.test_home_argument_is_not_the_home_env` (argumen `/no/such/home`
   vs `$HOME` tmp vs tanpa argumen/None). Sisa `_10` = mutasi case direktori, mati otomatis di
   Linux case-sensitive oleh test predikat lama — carry-over platform sesuai analisis C-2.

## Selisih / temuan vs survivor-analysis.md

1. **`urllib.request.Request.get_header` di Python 3.15 TIDAK menormalisasi** (persis;
   `add_header` tetap menyimpan `key.capitalize()` → `"Chatgpt-account-id"`). Analisis §2.1
   mengasumsikan `get_header` ikut capitalize; test X1/X2/X4 disesuaikan memakai key ternormalisasi
   `"Chatgpt-account-id"`. Kontrak "header dipasang + nilai benar" tetap terkunci; varian
   `XX…XX` tetap dibedakan (mati), varian case tetap ekuivalen — verdict analisis tidak berubah.
2. **5 mutan `fetch_zai` (1,2,5,6,7) tetap berstatus `suspicious`** di klasifikasi mutmut walau
   test baru (`test_env_file_wins_and_get_json_never_runs`) gagal deterministik pada semuanya —
   pola persis §0 butir 3 (asosiasi coverage memilih subset yang melewati jalur error). Ditutup
   sebagai **killed-manual** dengan bukti kegagalan test nyata per-mutan.
   `claude_rows__mutmut_22` juga tetap `suspicious` (diprediksi analisis) — killed-manual.
3. **`codex_usage_data__mutmut_28` berpindah survived → suspicious** (satu-satunya transisi ke
   suspicious); diverifikasi killed-manual (3 test 401 gagal).
4. **Koreksi catatan analisis C-1:** `RateLimited.__init__` BUKAN tanpa survivor — ada 14
   survived sebelum run ini; 6 di antaranya kini killed oleh test baru (429 cases), 8 tersisa
   sebagai carry-over (di luar anggaran 183).
5. **Q2 diimplementasikan dengan recorder `read_key`** (bukan file-key tiruan seperti teks
   analisis) — tujuan sama: kebocoran jalur key terekam sebagai assertion, bukan error.
6. O6 dipecah 2 test; jumlah total test baru 46 (analisis mengestimasi ±45, plan ±40).

## Sisa 125 survived (semua DI LUAR anggaran 183)

Carry-over kode lama/pindahan: `claude_oauth_token` 33, `parse_codex` 18,
`fetch_codex_rollout` 18, `win` 12, `codex_rows` 8, `RateLimited.__init__` 8,
`claude_keychain_service` 5, `titled` 4, `codex_tokens` 3, `iso` 2, plus 1 masing-masing
(`epoch`, `finite`, `_claude_config_dir`, `mtime`, `_epoch_of`) — dan 9 mutan ekuivalen
terjustifikasi di atas. Kandidat slice berikutnya menurut plan; tidak disentuh di sini.

## Mekanika mutmut (catatan prosedur)

- `mutmut run` **melewati mutan yang sudah punya verdict** (cache di
  `mutants/scripts/quota_lib.py.meta` → `exit_code_by_key`). Run pertama setelah test baru
  ditambahkan TIDAK menguji ulang apa pun. Paksa full re-run dengan menghapus
  `mutants/scripts/quota_lib.py{,.meta,.spans}` + `mutants/mutmut-stats.json`
  (backup meta-before: `.devrun/quota/mutants-report/mutmut-meta-before.json`).
  Mengosongkan `exit_code_by_key` saja menghasilkan run "0/0" (daftar antrean ikut hilang).
- mutmut 3.8.0 **tidak punya perintah `restore`**; `mutmut apply` untuk verifikasi manual
  harus dibalik dengan `git checkout -- scripts/quota_lib.py` (dilakukan, tree bersih).
- Verifikasi manual memakai pytest dari mutmut-env; jalur error sempat mencoba koneksi
  (gagal cepat, offline) pada mutan yang membuang `opener` — tidak memengaruhi verdict.
