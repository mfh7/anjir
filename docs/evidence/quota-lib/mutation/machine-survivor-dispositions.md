# Machine-survivor dispositions — quota-lib fix-3 (54 IDs)

Sumber: /tmp/machine-survivors.txt (54 ID; ids56.txt 55 baris — 1 tidak lagi survivor).
Metode: `mutmut show` per ID dari /private/tmp/qfix3, pembacaan test di
tests/test_quota_lib.py + tests/test_capacity_machine.py, dan verifikasi empiris
`mutmut apply` + pytest 2 file (restore `git checkout -- scripts/quota_lib.py`).
Suite: 256 passed, 98 subtests. Tidak ada yang di-commit.

Empiris terverifikasi (mutan benar-benar lolos suite 2 file):
- `x_claude_rows__mutmut_26` (continue→break): 256 passed — genuinely uncovered.
- `x_codex_rollout_machine__mutmut_22` (opener di-drop): 14 failed — TERBUNUH saat re-run; ini ID ke-56 yang keluar dari daftar survivor.
- `x_claude_rows__mutmut_22` (opener di-drop): 7 failed — TERBUNUH saat re-run (tidak ada di survivors.txt, konsisten).
- `x_codex_rollout_machine__mutmut_33` (`and`→`or`), `_50`, `_103` (continue→break), `_45` (300→301), `_58` (default window_minutes→None), `_83` (`or True`), `x_required_measurement__mutmut_1`: 256 passed — genuinely uncovered.

---

## Cluster A — claude_rows (9 ID)

| ID | Mutasi |
|---|---|
| x_claude_rows__mutmut_22 | drop `opener=` forwarding ke claude_usage_data (empiris: TERBUNUH oleh test_forwards_timeout_and_opener; bukan survivor baru) |
| x_claude_rows__mutmut_26 | `continue`→`break` di loop window |
| x_claude_rows__mutmut_29/30/31 | QuotaError("claude usage window is not an object") → None / XX…XX / UPPERCASE |
| x_claude_rows__mutmut_42/44/48/49 | required_measurement name "claude utilization" → None / dihapus / XX…XX / UPPERCASE |

Mengapa test tidak membedakan:
- **26**: semua fixture claude payload (`CLAUDE_USAGE`, `test_present_invalid_window_fails_the_account`) selalu menyertakan `five_hour` sebagai key pertama CLAUDE_MACHINE_WINDOWS, jadi cabang `key not in data` tak pernah terpicu pada iterasi pertama; break vs continue identik.
- **29–31**: tidak ada test yang men-trigger `QuotaError("claude usage window is not an object")` (window non-dict) — test_present_invalid_window hanya window dict tanpa utilization, dan assert-nya cuma `assertRaises(QuotaError)` tanpa pesan.
- **42–49**: pesan `name` required_measurement hanya muncul di `str(QuotaError)`; tak ada test claude yang assert pesan "claude utilization is missing".

Verdict: **TEST-WORTHY** (26, 29–31, 42–49); 22 = terbunuh ulang, bukan survivor.

Spek test (tujuan: tests/test_quota_lib.py, class ClaudeRowsCase / case yang ada):
- `test_claude_missing_first_window_still_yields_second` — payload hanya `{"seven_day": {"utilization": 41.0, "resets_at": "2026-10-22T09:00:00Z"}}`; assert `len(rows) == 1` dan `rows[0]["window"] == "1wk"` (membunuh 26).
- `test_claude_non_dict_window_message_exact` — payload `{"five_hour": "junk"}`; `assertRaises(QuotaError)`, `str == "claude usage window is not an object"` (membunuh 29–31).
- `test_claude_missing_utilization_message_exact` — payload `{"five_hour": {"resets_at": "2026-10-18T11:20:00Z"}}`; `str(ctx.exception) == "claude utilization is missing"` (membunuh 42, 44; 48/49 ikut karena XX…XX/uppercase ≠ exact match).

## Cluster B — codex_machine_rows (7 ID)

| ID | Mutasi |
|---|---|
| x_codex_machine_rows__mutmut_22/23/24 | QuotaError("codex usage window is not an object") → None / XX…XX / UPPERCASE |
| x_codex_machine_rows__mutmut_27/29/33/34 | required_measurement name "codex used_percent" → None / dihapus / XX…XX / UPPERCASE |

Mengapa test tidak membedakan: tak ada test yang memasukkan window non-dict ke `rate_limit` (test_not_an_object_message_exact hanya response bukan objek), dan test_present_invalid_primary_pct_fails_the_api_payload hanya `assertRaises(QuotaError)` tanpa memeriksa teks pesan.

Verdict: **TEST-WORTHY** (semua 7).

Spek (tests/test_quota_lib.py, CodexMachineRowsCase):
- `test_codex_non_dict_window_message_exact` — `{"rate_limit": {"primary_window": "x"}}`; `str == "codex usage window is not an object"` (22–24).
- `test_codex_missing_used_percent_message_exact` — `{"rate_limit": {"primary_window": {"limit_window_seconds": 18000}}}`; `str == "codex used_percent is missing"` (27, 29, 33, 34).

## Cluster C — kenari_machine_rows (11 ID)

| ID | Mutasi |
|---|---|
| x_kenari_machine_rows__mutmut_29/31/35/36 | name "kenari used_rp" → None/dihapus/XX…XX/UPPERCASE |
| x_kenari_machine_rows__mutmut_40/42/46/47 | name "kenari remaining_rp" → idem |
| x_kenari_machine_rows__mutmut_51/52/53 | QuotaError("kenari quota window has zero denominator") → None/XX…XX/UPPERCASE |

Mengapa test tidak membedakan: RequiredMachineMeasurementCase hanya `assertRaises(QuotaError)` tanpa teks; pesan zero-denominator (test_kenari_zero_is_measured…) juga tanpa assert pesan.

Verdict: **TEST-WORTHY** (semua 11).

Spek (tests/test_quota_lib.py, RequiredMachineMeasurementCase):
- `test_kenari_missing_measurement_messages_exact` — window `{"used_rp": None, "remaining_rp": 10}` → `str == "kenari used_rp is missing"`; `{"used_rp": 10, "remaining_rp": None}` → `"kenari remaining_rp is missing"` (29–47).
- `test_kenari_zero_denominator_message_exact` — `{"used_rp": 0, "remaining_rp": 0}` → `str == "kenari quota window has zero denominator"` (51–53).

## Cluster D — required_measurement default (2 ID)

x_required_measurement__mutmut_1/2: default `name="measurement"` → XX…XX/UPPERCASE.

Verdict: **EQUIVALENT/WEAK** — default `name` tak pernah dipakai: keempat call-site machine selalu mengirim `name` eksplisit, dan tak ada jalur test (atau produksi) yang mengeksekusi cabang `name="measurement"` default; mutasi string default tak teramati. (Empiris: mut_1 → 256 passed.)

## Cluster E — codex_rollout_machine (25 ID)

| ID | Mutasi |
|---|---|
| _15 | `last = None` → `""` |
| _32 | `continue`→`break` pada baris JSON yang gagal parse (dalam loop line) |
| _33 | `isinstance(candidate, dict) and candidate.get("primary")` → `or` |
| _39/40/41 | RuntimeError("no rate_limits in rollout") (kasus `last` kosong) → None/XX…XX/UPPERCASE |
| _45 | `("primary", 300)` → `("primary", 301)` |
| _46/47 | `("secondary", 10080)` key → "XXsecondaryXX"/"SECONDARY" |
| _48 | `10080` → `10081` |
| _50 | `continue`→`break` jika key tak ada di `last` |
| _53/54/55 | QuotaError("rollout window is not an object") → None/XX…XX/UPPERCASE |
| _58/60 | default `window_minutes` → None/dihapus |
| _72/74/78/79 | name "rollout used_percent" → None/dihapus/XX…XX/UPPERCASE |
| _83 | `if resets_at is not None` → `if ... or True` |
| _99/100/101 | RuntimeError("no rate_limits in rollout") (kasus `out` kosong) → None/XX…XX/UPPERCASE |
| _103 | `continue`→`break` pada handler QuotaError (fallback ke file lebih lama) |

Mengapa test tidak membedakan:
- **_15, _33**: fixture rollout selalu dict dengan `primary` truthy; `""` dan `or` tetap menghasilkan perilaku sama pada data yang ada. Kasus `candidate` non-dict atau tanpa primary tak pernah dibuat (rollout dengan rate_limits list).
- **_32, _50**: semua fixture punya primary+secondary dan baris valid; cabang skip tak pernah jadi iterasi pertama-terakhir yang membedakan break/continue. Empiris _50: 256 passed.
- **_45, _48**: `minutes` hanya dipakai sebagai default `window_minutes`; semua fixture menyertakan `window_minutes` eksplisit, jadi default tak pernah dipakai. Empiris _45: 256 passed.
- **_46/47**: semua fixture punya `secondary`; key tak pernah hilang.
- **_53–55**: tak ada test window non-dict di rollout.
- **_58/60**: idem _45 — default `window_minutes` tak pernah diekserjise. Empiris _58: 256 passed.
- **_72–79**: pesan "rollout used_percent is missing" tak pernah diassert (kasus rollout tanpa used_percent tak ada test-nya).
- **_83**: semua fixture rollout punya `resets_at` non-None, jadi cabang else (None) tak terpicu. Empiris: 256 passed.
- **_39–41, _99–101**: kasus rollout dengan rate_limits tapi semua window tidak layak (out kosong) dan kasus `last` falsy tanpa QuotaError tidak ada di suite; pesan "no rate_limits in rollout" tak diassert (test_slice_is_exactly_20 & test_empty_home_message_exact hanya assert "no codex rollout with rate_limits").
- **_103**: fallback-antara-file hanya diuji untuk file corrupt (RuntimeError/ValueError path — `continue` di except kedua), bukan untuk file yang melempar QuotaError (mis. used_percent junk). Empiris: 256 passed.

Verdict: campuran.

**TEST-WORTHY** (perilaku nyata I1/validasi yang belum terkunci): _53–55, _72–79, _99–101, _103.
- `test_rollout_non_dict_window_message_exact` (RolloutDirCase): rollout `{"primary": "x"}` → `str(QuotaError) == "rollout window is not an object"` (53–55).
- `test_rollout_missing_used_percent_message_exact`: `{"primary": {"window_minutes": 300, "resets_at": 1}}` → `str == "rollout used_percent is missing"` (72–79).
- `test_rollout_all_windows_invalid_raises_parse_error`: rollout terbaru `{"primary": {"used_percent": "junk", "window_minutes": 300}}`, rollout lebih lama valid → assert baris yang dipakai pct-nya dari file lama; jika tak ada fallback, `str(QuotaError) == "rollout used_percent is missing"` (membunuh _103: break berhenti di file QuotaError sehingga parse_error dinaikkan padahal file lama valid).
- `test_rollout_windows_present_but_empty_raises_runtime_message`: `{"payload": {"rate_limits": {"plan_type": "plus"}}}` (rate_limits dict tanpa primary/secondary; `last` truthy, `out` kosong) → `str(RuntimeError) == "no rate_limits in rollout"` (99–101).

**EQUIVALENT/WEAK** (default/dead-branch tak tereksekusi): _15, _32, _33, _39–41, _45, _46, _47, _48, _50, _58, _60, _83.
Justifikasi ringkas: _15/_33 hanya berbeda untuk candidate non-dict/tanpa primary yang tak ada di fixture; _39–41 duplikat kasus `last` falsy yang tak terjangkau (file tanpa rate_limits valid selalu melalui jalur out-kosong atau corrupt); _45/_48/_58/_60 default `minutes` selalu tertutup `window_minutes` eksplisit di fixture (empiris _45, _58 pass); _46/_47 key `secondary` selalu ada; _32/_50 break-vs-continue tak teramati pada fixture primary-first lengkap; _83 semua fixture punya resets_at.

Catatan: jika salah satu test TEST-WORTHY di atas ditambahkan (khususnya yang mengekserjise default `window_minutes`), _45/_48/_58/_60 ikut terbunuh gratis; tanpa itu mereka EQUIVALENT terhadap suite saat ini.

---

## Ringkasan

- Total 54 ID: 1 (x_claude_rows__mutmut_22) terbukti terbunuh ulang saat verifikasi; sisa 53 disposisi.
- TEST-WORTHY: 35 ID (8 claude_rows: _26/_29–31/_42–49; 7 codex_machine_rows; 11 kenari_machine_rows; 9 rollout: _53–55/_72–79/_99–101/_103).
- EQUIVALENT/WEAK: 18 ID (required_measurement 2, rollout _15/_32/_33/_39–41/_45–48/_50/_58/_60/_83 = 16).
- Estimasi test baru: 9 test (2 claude_rows + 1 claude message gabungan + 2 codex_machine_rows + 2 kenari + 4 rollout — dapat digabung: realistis 8–10 test kecil, semua exact-message atau satu-fixture).
- Dampak ke keputusan merge fix-3: TIDAK mengubah. Semua survivor adalah kelalaian asersi pesan-error eksak dan cabang default yang tak diekserjise fixture — bukan bug logika di kode produksi. I1 gate (required_measurement, zero denominator, fallback rollout) berperilaku benar; yang kurang adalah penguncian teks pesan dan beberapa edge (missing first window, QuotaError fallback antar rollout). Test baru dapat mengikuti sebagai commit test-only pasca-merge tanpa mengubah kode fix-3.
