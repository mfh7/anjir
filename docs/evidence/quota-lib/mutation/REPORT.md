# Mutasi — `scripts/quota_lib.py` setelah perbaikan code review round 1 (finding 7)

2026-10-19 · branch `quota-lib` · mutmut **3.8.0**
(`/Users/user/VSCode/anjir/.devrun/quota/mutmut-env/bin/mutmut`, hanya dieksekusi) ·
salinan kerja `$TMPDIR/mut/final` (klon lokal, di luar semua git tree repo) ·
konfigurasi sementara di salinan itu (bukan di repo):

```ini
[mutmut]
source_paths=scripts/quota_lib.py
tests_dir=tests/test_quota_lib.py
```

Run: `HOME=$TMPDIR/empty-home TMPDIR=$TMPDIR mutmut run` (offline; tidak ada provider, tidak ada
keychain, tidak ada jaringan). Hasil mentah: `mutmut-results-after.txt` (`mutmut results --all true`),
`mutmut-results-non-killed.txt` (`mutmut results`), `manual-verification.txt` (verifikasi per-mutan
untuk setiap survivor non-verbatim), `killed-manual-evidence.txt` (dua mutant manual reviewer),
`new-code-survivor-diffs.txt` (diff 21 survivor non-verbatim), `survivor-classification.txt`.

## 1. Angka

| Status | Jumlah |
|---|---|
| killed | **1322** |
| survived | **89** |
| suspicious | **1** (`claude_rows__mutmut_22`, dibuktikan killed-manual) |
| no tests | 408 |
| total | 1820 |

Effective killed = 1322 + 1 killed-manual = **1323**.

## 2. Klasifikasi survivor menurut kepemilikan diff terhadap `3473f28`

Metode: setiap fungsi/kelas `scripts/quota_lib.py` dibandingkan dengan fungsi bernama sama di
`git show 3473f28:scripts/quota`. **Verbatim** = sumber identik byte-per-byte. **Changed** = ada di
`3473f28` tetapi sumbernya berubah (rasio kemiripan `difflib` dicatat). **New** = tidak ada di
`3473f28`. Pemetaan nama mutan → fungsi mengikuti mangling mutmut (`x_` prefiks, `__` untuk `_`
awal, `ǁKelasǁ` untuk metode).

| Kepemilikan | Mutan | killed | survived | suspicious | no tests |
|---|---|---|---|---|---|
| new | 1106 | 1085 | 20 | 1 | 0 |
| changed | 192 | 99 | 1 | 0 | 92 |
| verbatim | 522 | 138 | 68 | 0 | 316 |
| **total** | **1820** | **1322** | **89** | **1** | **408** |

Rincian per fungsi (dari `survivor-classification.txt` dan `mutmut-results-after.txt`):

- **new, 20 survived**: `_claude_lines` 2, `_kenari_lines` 2, `_zai_lines` 2, `checked_epoch` 2,
  `claude_usage_data` 2, `codex_usage_data` 4, `human_lines` 3, `codex_rollout_raw` 1,
  `jq_round` 1, `reason_token` 1.
- **changed, 1 survived**: `claude_oauth_token` 1 (fungsi ini juga punya 55 killed).
- **verbatim, 68 survived**: `parse_codex` 18, `fetch_codex_rollout` 18, `win` 12, `codex_rows` 8,
  `titled` 4, `codex_tokens` 3, `iso` 2, `epoch` 1, `finite` 1, `mtime` 1.

**Carry-over** (plan §Bukti mutasi: hanya kode pindahan **verbatim** yang boleh dicatat sebagai
carry-over) = **68 mutan verbatim** di 10 fungsi. Tidak satu pun dari 21 survivor new/changed masuk
kategori itu; semuanya punya disposisi tertulis di §3.

## 3. Disposisi setiap survivor new/changed (21 mutan, 0 tanpa disposisi)

Verifikasi per-mutan dijalankan dengan `mutmut apply <mutan>` pada salinan bersih, lalu
`python -m pytest tests/test_quota_lib.py -q`, lalu `git checkout -- scripts/quota_lib.py`
(`manual-verification.txt`). Mutan yang **menggugurkan test** tercatat sebagai killed-manual; yang
**tidak** menggugurkan test dibuktikan ekuivalen secara perilaku di bawah.

| Mutan | Diff | Disposisi |
|---|---|---|
| `x_claude_oauth_token__mutmut_38` | `token = None` → `token = ""` | **Ekuivalen.** Keduanya falsy; `if token:` mengambil cabang yang sama, dan nilai itu tidak pernah keluar dari fungsi (fallback file yang menentukan hasil). Dibuktikan: `bool("") == bool(None) == False`. |
| `x_checked_epoch__mutmut_5` | `fromtimestamp(epoch, dt.timezone.utc)` → `(epoch, None)` | **Survives on a timezone boundary, not unconditional equivalence.** Local conversion can exceed datetime year 9999 while UTC does not: with `TZ=Pacific/Kiritimati`, epoch `253402300799` is valid in UTC but local conversion raises `ValueError: year 10000 is out of range`. This range-validation path is outside ordinary quota timestamps; retain this written boundary disposition. |
| `x_checked_epoch__mutmut_7` | argumen tz dihapus (`fromtimestamp(epoch)`) | **Survives on the same timezone boundary, not unconditional equivalence.** The `Pacific/Kiritimati` / epoch `253402300799` case distinguishes UTC validation from local validation as above. |
| `x_reason_token__mutmut_8` | charset `"._:/+-"` → `"XX._:/+-XX"` | **Ekuivalen.** `XX` hanya menambah huruf `X` yang sudah lolos `isalnum()`; predikat anggota himpunan tidak berubah untuk karakter apa pun. Dibuktikan untuk `parse`, `HTTP 429`, `a.b`, `no-key`, `a~b`. |
| `x_claude_usage_data__mutmut_14` | header `"Authorization"` → `"authorization"` | **Ekuivalen.** `urllib.request.Request` menormalkan nama header; `header_items()` menghasilkan `('Authorization', 'v')` untuk ketiga ejaan. |
| `x_claude_usage_data__mutmut_15` | `"Authorization"` → `"AUTHORIZATION"` | **Ekuivalen**, alasan sama. |
| `x_codex_usage_data__mutmut_5` | header `"Authorization"` → `"authorization"` | **Ekuivalen**, alasan sama. |
| `x_codex_usage_data__mutmut_6` | `"Authorization"` → `"AUTHORIZATION"` | **Ekuivalen**, alasan sama. |
| `x_codex_usage_data__mutmut_9` | `"ChatGPT-Account-Id"` → `"chatgpt-account-id"` | **Ekuivalen.** `Request` menyimpan `('Chatgpt-account-id', 'v')` untuk ketiga ejaan. |
| `x_codex_usage_data__mutmut_10` | `"ChatGPT-Account-Id"` → `"CHATGPT-ACCOUNT-ID"` | **Ekuivalen**, alasan sama. |
| `x__claude_lines__mutmut_9` | `machine_state("api", …)` → `("XXapiXX", …)` | **Ekuivalen.** `machine_state` hanya membedakan `None` / `"rollout"` / lainnya; string lain berperilaku persis seperti `"api"`. Dibuktikan untuk reset `None`/`50`/`150` → `ok/expired/ok` identik. |
| `x__claude_lines__mutmut_10` | `"api"` → `"API"` | **Ekuivalen**, alasan sama. |
| `x__kenari_lines__mutmut_9` | `"api"` → `"XXapiXX"` | **Ekuivalen**, alasan sama. |
| `x__kenari_lines__mutmut_10` | `"api"` → `"API"` | **Ekuivalen**, alasan sama. |
| `x__zai_lines__mutmut_9` | `"api"` → `"XXapiXX"` | **Ekuivalen**, alasan sama. |
| `x__zai_lines__mutmut_10` | `"api"` → `"API"` | **Ekuivalen**, alasan sama. |
| `x_jq_round__mutmut_9` | `if x >= 0` → `if x > 0` | **Ekuivalen.** Pada `x == 0.0` dan `-0.0` kedua cabang menghasilkan `0`; untuk semua `x != 0` predikatnya sama. Dibuktikan untuk `0.0`, `-0.0`, `0.4`, `-0.4`. |
| `x_human_lines__mutmut_10` | `SECTION_LANES.get(section, section)` → `.get(section, None)` | **Ekuivalen pada domain terpanggil.** `human_lines` hanya menerima section yang sudah lolos `parse_sections`/`HUMAN_HEADINGS`, dan `set(HUMAN_HEADINGS) ⊆ set(SECTION_LANES)`, jadi fallback tidak pernah terpakai. Dibuktikan dengan mencetak kedua himpunan. |
| `x_human_lines__mutmut_11` | `.get(section)` (fallback `None` bawaan) | **Ekuivalen**, alasan sama. |
| `x_human_lines__mutmut_12` | `.get(section, )` (fallback `None` bawaan) | **Ekuivalen**, alasan sama. |
| `x_codex_rollout_raw__mutmut_14` | `last = None` → `last = ""` | **Ekuivalen.** Sentinel falsy; `if last:` dan `return` setelah loop berperilaku sama. Dibuktikan: `bool("") == bool(None) == False`. |

**Killed-manual** (mutan yang `mutmut` klasifikasikan survived/suspicious tetapi test-nya gagal
nyata saat diterapkan): `x_claude_rows__mutmut_22` (`opener` dibuang dari pemanggilan
`claude_usage_data`; **7 test gagal**). Bukti lengkap di `manual-verification.txt`.

**Tidak ada survivor new/changed tanpa disposisi**: 19 ekuivalen + 2 timezone-boundary dispositions = 21 surviving dispositions, plus 1 suspicious mutant killed manually.

## 4. Dua mutant manual reviewer (finding 7) — keduanya KILLED

Diterapkan pada salinan `$TMPDIR/mut/manual`, dijalankan, lalu dipulihkan byte-per-byte
(`killed-manual-evidence.txt`):

| Mutant | Edit | Hasil | Restore |
|---|---|---|---|
| M1 | `claude_accounts()`: `if claude_account_a():` → `if False:` | **KILLED** — 295 test, 9 failures (antara lain `ClaudePerAccountFailureCase.test_a_fails_b_still_attempted_and_kept`, `DefaultFetchersCase.test_claude_accounts_listing`) | `byte_equal= True` |
| M2 | `claude_oauth_token()`: `except (OSError, ValueError):` → `except (OSError,):` | **KILLED** — 295 test, 2 errors (`CredentialsFallbackCorruptFileCase.test_corrupt_credentials_file_returns_none`, `..._empty_...`) | `byte_equal= True` |

SHA-256 sebelum dan sesudah restore identik: `1e3bf3267b3ae9511160a7f588e26a59ab9ae3125353d290b1c66e290578022c`.

M2 **tidak** terbunuh oleh suite sebelum perbaikan ini: run pertama (tanpa
`CredentialsFallbackCorruptFileCase`) memberi `OK`. Test itu ditambahkan justru untuk memenuhi
mandat "kedua mutant manual harus killed", dan commit `test(quota_lib): kill the reviewer's second
manual mutant` mencatatnya.

## 5. Koreksi klaim lama (yang digantikan berkas ini)

`REPORT.md` sebelumnya menyatakan:

1. `_claude_config_dir` dan `_epoch_of` adalah "kode pindahan verbatim" — **salah**: keduanya
   **baru** (tidak ada di `3473f28`). Sekarang: `_claude_config_dir` 6 mutan, semua killed;
   `_epoch_of` 3 mutan, semua killed.
2. `claude_oauth_token` "verbatim" — **salah**: fungsi ini **changed** (rasio 0.675; fallback file
   dan alur error baru). Sekarang: 56 mutan, 55 killed + 1 ekuivalen terdokumentasi.
3. 832 mutan "no tests" dianggap "tertutup suite integrasi, bukan celah" — **klaim itu dibuang**.
   Angka sekarang 408 "no tests", dan `survivor-classification.txt` menunjukkan mereka milik fungsi
   verbatim/`changed` yang memang tidak dipanggil test seleksi (`codex_api_rows` 62,
   `fetch_codex_api` 16, `claude_usage_api` 8, `codex_usage_call` 6, dan helper verbatim). Tidak ada
   klaim cakupan perilaku untuk mereka.
4. Sebelumnya fungsi mode mesin/manusia (`machine_lines`, `human_lines`, `main`, `default_fetchers`,
   renderer) berada **di luar** seleksi mutmut. Sekarang `tests/test_quota_lib.py` menguji semuanya
   in-process (lihat kelas `MachineStateCase`, `MachineLinesCase`, `DefaultFetchersCase`,
   `HumanRenderCase`, `MainDispatchCase`, `LaneStateAndFailureIdentityCase`,
   `CredentialsFallbackCorruptFileCase`, …), jadi mutan mereka benar-benar dievaluasi: `machine_lines`
   119 mutan semua killed, `human_lines` 36/39 killed (3 ekuivalen), `default_fetchers` 27/27 killed,
   `main` 25/25 killed.

## 6. Batas

- `mutmut` 3.8.0 melewati mutan ter-cache; setiap run di atas memakai salinan klon baru tanpa
  `mutants/`, jadi tidak ada hasil cache yang terbawa.
- `mutmut` 3.8 tidak punya `restore`; pemulihan per-mutan memakai `git checkout --` dan diverifikasi
  dengan SHA-256.
- Tidak ada provider, keychain, atau jaringan yang disentuh: `HOME` kosong di bawah `$TMPDIR`,
  `ZAI_QUOTA_JSON`/`KENARI_SEAM_JSON` untuk fixture, opener terinjeksi.

## 7. Fix-2 rerun (2026-10-19)

The Fix-2 run used mutmut 3.8.0 in a fresh `$TMPDIR/mutmut-fix-2` copy with
`source_paths = ["scripts/quota_lib.py"]`, test selection
`tests/test_quota_lib.py` and `tests/test_capacity_machine.py`, and
`also_copy = ["scripts/"]`. `also_copy` is required because the wrapper tests execute
`scripts/quota_lib.py` by path from the mutant tree. The final selection was **1838** mutants:
**1326 killed, 102 survived, 2 suspicious, 408 no tests**. The raw output is retained under
`.devrun/quota/fix-2/mutmut-results-all.stdout`.

The fix-2 aggregate render-path claim is superseded by the durable fix-3 rerun evidence below.
Raw current statuses, including the surviving equivalent `_claude_lines`, `_kenari_lines`, and
`_zai_lines` source-string mutations, are committed as `mutmut-fix-3-results-*.txt`; each has an
individual ID disposition in `fix-3-survivor-dispositions.md`. Manual M3-M7 evidence is committed
as `m3-m7-manual.log`, including byte-equal restoration after each application.
