> **SUPERSEDED (2026-10-19, code review round 1 finding 7).** The survivor accounting in this
> file is replaced by `REPORT.md` in this directory. It treated `_claude_config_dir`,
> `_epoch_of` and `claude_oauth_token` as verbatim carry-over (they are new/changed code),
> and it argued that "no tests" mutants were covered by subprocess suites. Do not cite it.

# Analisis survivor mutmut — `scripts/quota_lib.py` (183 survived/suspicious kode baru)

Sumber: `.devrun/quota/mutants-report/new-code-survivor-diffs.txt` (183 blok `mutmut show`),
`scripts/quota_lib.py`, `tests/test_quota_lib.py` (seleksi `tests_dir`), plan
`docs/plans/2026-10-18-anjir-quota-lib.md` §Bukti mutasi (anggaran survivor kode baru;
MANDAT: cabang header/401/429 `codex_usage_data` + argumen `home` predikat akun wajib ditutup).

Run: 1.600 mutan → 448 killed, 314 survived/suspicious, 832 "no tests". Dump ini = 183 dari 314
yang mengenai kode baru (sisa 131 = kode pindahan/lama → kandidat *carry-over* menurut plan,
di luar anggaran slice ini). Fungsi mode mesin/human (`machine_state`, `machine_lines`,
`human_lines`, `parse_sections`, `main`, `*_lines`, `default_fetchers`, `kenari/zai` renderer)
tidak muncul di dump ini karena tertutup `tests/test_capacity_machine.py` (37 test) dan
`tests/test_capacity.py` (11 test) yang DI LUAR seleksi mutmut — tercatat sebagai
**tertutup suite integrasi (di luar seleksi)**, bukan tak teruji.

## 0. Makna status "suspicious" (mutmut 3.8.0, terverifikasi dari instalasi lokal)

`mutmut-3.8.0/stats.py` memetakan **exit code pytest** → status, tanpa heuristik lain:

```
0 → survived · 1/3 → killed · 5/33 → no tests · 36/-24/24/152/255 → timeout
35 → suspicious · DEFAULT (semua kode lain, termasuk tak dikenal) → suspicious
```

Jadi **suspicious = run mutan berakhir dengan keadaan yang tidak bisa diklasifikasikan otomatis
sebagai pass/fail/no-tests** — mis. error tak tertangani saat test berjalan, kegagalan test yang
tidak bisa diatribusikan ke jalur mutan oleh seleksi berbasis coverage, atau crash proses.
Ini **bukan** kategori "hampir mati" dan bukan alasan untuk melepas mutan: ke-6 mutan suspicious
diperlakukan **persis seperti survived** (wajib dibunuh test atau dijustifikasi).

Pola ke-6 suspicious di dump ini identik: mutasi membobol **seam yang diinjeksi test**
(`opener` untuk `claude_rows`, env `ZAI_QUOTA_JSON` untuk `fetch_zai`), sehingga test gagal lewat
jalur tidak langsung (stub beracun `read_key` melempar `AssertionError`, atau pemanggilan
`urlopen`/jaringan nyata) — kegagalan "error", bukan assertion failure bersih.

**Penanganan (berlaku untuk semua 6):**

1. Tulis test **deterministik** yang membunuh mutan sebagai *assertion failure* biasa (lihat
   cluster C-4 dan G-2 di bawah: recorder `get_json`/opener + assert pemanggilan, menggantikan
   ketergantungan pada stub beracun).
2. Verifikasi per-mutan: `mutmut apply`, jalankan `python3 -m pytest tests/test_quota_lib.py -x`,
   catat kegagalan nyata; revert.
3. Bila pada run ulang status tetap `suspicious` (asosiasi coverage mutmut), catat sebagai
   *killed-manual* dengan bukti kegagalan test — jangan biarkan lolos sebagai survived.

## 1. Inventaris 183 mutan per fungsi

| Fungsi | Jumlah | survived | suspicious | Status plan |
|---|---|---|---|---|
| `codex_usage_data` | 33 | 33 | 0 | **BARU** (T3) — mandat 401/429/header |
| `retry_after` | 18 | 18 | 0 | pindahan verbatim (T2)¹ |
| `codex_rollout_machine` | 17 | 17 | 0 | BARU (mode mesin) |
| `kenari_machine_rows` | 16 | 16 | 0 | BARU (T4) |
| `codex_rollout_raw` | 15 | 15 | 0 | BARU (T3 akses mentah) |
| `claude_usage_data` | 24 | 24 | 0 | BARU (T2 akses mentah) |
| `claude_rows` | 13 | 12 | 1 | BARU (T2) |
| `fetch_zai` | 19 | 14 | 5 | BARU (T4, seam env) |
| `codex_machine_rows` | 9 | 9 | 0 | BARU (T3) |
| `fetch_kenari` | 11 | 11 | 0 | inti pindahan verbatim; seam env baru¹ |
| `claude_account_a` | 3 | 3 | 0 | BARU (T2) — mandat argumen `home` |
| `claude_account_b` | 3 | 3 | 0 | BARU (T2) — mandat argumen `home` |
| `zai_machine_rows` | 2 | 2 | 0 | BARU (T4) |
| **Total** | **183** | **177** | **6** | |

¹ Diklasifikasikan plan sebagai "dipindah tanpa perubahan" (carry-over) — secara ketat plan
mengizinkan tidak membunuhnya di slice ini, tetapi dump memasukkannya ke "kode baru" dan test
yang membunuhnya murah (berbagi test dengan cluster lain), jadi di sini tetap diverdict KILL.

## 2. Fakta verifikasi lingkungan (dasar verdict ekuivalen)

Diverifikasi dengan Python 3.12 di mesin ini:

1. **`urllib.request.Request` menormalisasi key header** via `str.capitalize()`:
   `"authorization"`, `"AUTHORIZATION"`, `"Authorization"` semuanya tersimpan sebagai
   `"Authorization"`; `"chatgpt-account-id"`, `"CHATGPT-ACCOUNT-ID"`, `"ChatGPT-Account-Id"`
   semuanya `"Chatgpt-account-id"`. Varian case pada nama header **tidak dapat dibedakan oleh
   test apa pun** (state objek Request identik, byte di jaringan identik) → ekuivalen.
   Varian `XX…XX` TIDAK ekuivalen (tersimpan beda → bisa dibunuh via `req.get_header(...)`).
2. **Filesystem Mac ini case-insensitive** (APFS default): `os.path.isdir(".CLAUDE")` True bila
   `.claude` ada → mutasi case pada nama direktori predikat akun tidak bisa dibunuh di mesin ini;
   pada FS case-sensitive (Linux) test predikat yang sudah ada membunuhnya.
3. **`os.path.expanduser(None)` → TypeError** (mematikan mutan `home or "~"` → `home and "~"`
   ketika dipanggil tanpa argumen).
4. **`str.rstrip(None)` = strip whitespace** (bukan "/"), `rstrip("XX/XX")` memotong karakter
   `X` dan `/` di ujung — dasar kill cluster C-3.

## 3. Analisis per fungsi (cluster + verdict + test konkret)

Semua test di bawah ditulis ke **`tests/test_quota_lib.py`** (satu-satunya file dalam seleksi
mutmut; test lain di luar seleksi tidak membunuh mutan apa pun). Helper baru yang dipakai
berulang:

```python
def recording_opener(payload=None, error=None, seen=None):
    """Opener tiruan yang merekam (req, timeout) lalu mengembalikan/melempar."""
    seen = [] if seen is None else seen
    def opener(req, timeout=None):
        seen.append((req, timeout))
        if error is not None:
            raise error
        return FakeResponse(payload)
    return opener

def http_error(url, code, headers=None):
    return urllib.error.HTTPError(url, code, "err", headers or {}, None)
```

### C-1. `retry_after` — 18 mutan — **KILL 18/18** (2 test baru `RetryAfterCase`)

Test **belum ada sama sekali** di suite (hanya dipanggil implisit oleh test 429 yang menangkap
`Exception` generik — itulah sebab 18 mutan lolos).

**Test R1 — `RetryAfterCase.test_header_both_cases_and_default`:**
`retry_after({"Retry-After": "42"}) == 42.0`; `retry_after({"retry-after": "42"}) == 42.0`;
`retry_after({}) == 180.0`; `retry_after({"Retry-After": "junk"}) == 180.0`.
→ membunuh: `_2` (lookup dibuang → default), `_3` (`and` → default), `_4`, `_5`, `_6`, `_7`
(kunci pertama dimutasi → input "Retry-After" jatuh ke default), `_8`, `_9`, `_10`
(kunci kedua dimutasi → input lowercase jatuh ke default), `_11` (TypeError pada semua input),
`_12`, `_13` (selalu default).

**Test R2 — `RetryAfterCase.test_invalid_values_fall_back`:**
`retry_after({"Retry-After": "0"}) == 180.0`; `retry_after({"Retry-After": "-3"}) == 180.0`;
`retry_after({"Retry-After": "0.5"}) == 0.5`; `retry_after({"Retry-After": "nan"}) == 180.0`;
`retry_after({"Retry-After": "inf"}) == 180.0`.
→ membunuh: `_1` (default 181 — juga kena R1 kasus `{}`), `_14` (`or True` → "0" keluar 0.0),
`_15` (`or` → "-3" keluar -3.0), `_16` (TypeError `isfinite(None)`), `_17` (`>=` → "0" keluar 0.0),
`_18` (`> 1` → "0.5" jatuh ke 180).

Catatan: `RateLimited.__init__` sendiri tidak punya survivor — mutasi yang sama di sana sudah
killed oleh run ini.

### C-2. `claude_account_a` / `claude_account_b` — 6 mutan — **KILL 4, JUSTIFY 2** (1 test baru)

Mandat plan: argumen `home` predikat akun. Test `test_account_predicates` lama selalu meneruskan
`home == $HOME` (tmp) sehingga `home or "~"` dan `home and "~"` identik — itu sebab `_7` lolos.

**Test P1 — `AccountPredicatesCase.test_home_argument_is_not_the_home_env`:**
setUp: `HOME = tmp` berisi `tmp/.claude` dan `tmp/.claude-b`. Assert:
`quota_lib.claude_account_a("/no/such/home") is False`,
`quota_lib.claude_account_b("/no/such/home") is False`,
`quota_lib.claude_account_a() is True` (tanpa argumen → default `~`),
`quota_lib.claude_account_b() is True`, plus `claude_account_a(None) is True`.
→ membunuh: `claude_account_a__mutmut_7` (home truthy ≠ HOME → `home and "~"` menunjuk `$HOME/.claude` → True≠False; home=None → TypeError), `claude_account_a__mutmut_8` (default `XX~XX` → False≠True), dan `_7`/`_8` `claude_account_b` dengan alasan sama.

**JUSTIFY (2): `claude_account_a__mutmut_10` (`.claude`→`.CLAUDE`), `claude_account_b__mutmut_10`
(`.claude-b`→`.CLAUDE-B`).** Pada FS case-insensitive (APFS/HFS+ default, mesin dev saat ini)
`os.path.isdir` tidak bisa membedakan nama berbeda huruf besar/kecil — mutan perilaku-identik di
platform ini; test predikat yang sudah ada sudah mengunci kasus benar. Pada Linux (case-sensitive,
target deploy VPS) kedua mutan ini mati otomatis oleh `test_account_predicates` yang ada tanpa
test baru. Verdict: ekuivalen-platform; pastikan run mutmut terakhir memakai Linux sebelum
menutup anggaran, atau catat sebagai carry-over platform.

### C-3. `claude_usage_data` — 24 mutan — **KILL 22, JUSTIFY 2** (5 test baru `ClaudeUsageDataCase`)

Helper `ClaudeUsageDataCase`: monkeypatch `quota_lib.claude_oauth_token` → `lambda config_dir=None: "tok-abc"`
(hermetik, tidak bergantung keychain mesin) + `recording_opener`.

**Test U1 — `test_request_bearer_header_url_and_default_timeout`:**
`data = claude_usage_data(opener=rec)`; assert `len(rec.seen) == 1`,
`rec.seen[0][0].full_url == quota_lib.CLAUDE_USAGE_URL`,
`rec.seen[0][0].get_header("Authorization") == "Bearer tok-abc"`, `rec.seen[0][1] == 15`.
→ membunuh: `_1` (default 16), `_8` (req None → AttributeError), `_12` (headers hilang → None),
`_13` (`XXAuthorizationXX` → get_header None), `_16` (opener(None) → AttributeError),
`_17`, `_19` (timeout None).

**Test U2 — `test_missing_token_message_exact`:** token → None;
`assertRaises(RuntimeError)`; `str(ctx.exception) == "no claude oauth token in keychain"`;
`rec.seen == []`.
→ membunuh: `_5` ("None"), `_6` (XX), `_7` (UPPER).

**Test U3 — `test_429_is_rate_limited_with_header` (MANDAT 429):**
`error=http_error(CLAUDE_USAGE_URL, 429, {"Retry-After": "7"})` (opener selalu melempar ini);
`with self.assertRaises(quota_lib.RateLimited)`;
`str(ctx.exception) == "claude usage HTTP 429"`; `ctx.exception.retry_after == 7.0`.
→ membunuh: `_22`, `_23` (429 tak dikenali → RuntimeError, bukan RateLimited), `_24` (pesan None),
`_25`, `_27`, `_28`, `_29` (retry_after → default 180 ≠ 7.0), `_26` (argumen geser → pesan "7.0").

**Test U4 — `test_http_500_message_exact`:** `error=http_error(URL, 500)` → `RuntimeError`;
`str == "claude usage HTTP 500"`.
→ membunuh: `_30`.

**Test U5 — `test_non_dict_payload_message`:** opener sukses dengan payload `[1, 2]` →
`RuntimeError`; `str == "claude usage returned no object"`.
→ membunuh: `_32`, `_33`, `_34`.

**JUSTIFY (2): `_14` (`"authorization"`), `_15` (`"AUTHORIZATION"`).** Ekuivalen penuh:
`Request.add_header` melakukan `key.capitalize()`, sehingga ketiga ejaan menghasilkan objek
Request identik (terverifikasi: `dict(req.headers) == {"Authorization": …}` untuk ketiganya).
Test apa pun — termasuk inspeksi `req.headers` mentah — tidak dapat membedakannya; perilaku
jaringan juga identik (HTTP case-insensitive dan nama yang dikirim sudah ternormalisasi).
Mandat "header dipasang" tetap terpenuhi oleh U1 yang membuang `_12`/`_13`/`_8`.

### C-4. `claude_rows` — 13 mutan (1 suspicious) — **KILL 13/13** (5 test tambahan `ClaudeRowsCase`)

**Test A1 — `test_b_account_normalizes_config_dir`:** dengan token monkeypatch + opener sukses
`CLAUDE_USAGE`: `claude_rows("~/.claude-b/", opener=op) → account "b"`;
`claude_rows("~/.claude-b", opener=op) → "b"`;
`claude_rows("~/.claude-bX", opener=op) → account "a"` (akhiran X bukan akun b).
→ membunuh: `_9` (`rstrip(None)` tidak memotong "/" → trailing-slash jatuh ke "a"),
`_10` (`lstrip` tidak memotong "/" → sama), `_12` (`rstrip("XX/XX")` memotong "X" → jadi "b" ≠ "a").

**Test A2 — `test_forwards_timeout_and_opener` (deterministik):**
`rec = recording_opener(CLAUDE_USAGE)`; `claude_rows(opener=rec)` →
`assertEqual(rec.seen[0][1], 15)`; lalu `rec2 = …; claude_rows(timeout=77, opener=rec2)` →
`assertEqual(rec2.seen[0][1], 77)`; `assertEqual(len(rec2.seen), 1)`.
→ membunuh: `_1` (default 16), `_20` (timeout=None), `_22` **(suspicious → killed deterministik**:
dengan opener dibuang `rec.seen` tetap kosong → assertion `len(seen)==1` gagal terlepas dari
apa pun yang dilakukan urlopen asli; lihat §0), `_23` (timeout tak diteruskan → 15 ≠ 77).

**Test A3 — `test_invalid_window_skipped_not_fatal`:** payload `CLAUDE_USAGE` diubah:
`five_hour = {"resets_at": "…"}` (tanpa `utilization`), `seven_day` valid →
`[r["window"] for r in rows] == ["1wk"]`.
→ membunuh: `_27` (`and` → `finite(w["utilization"])` KeyError), `_33` (`break` → baris kosong →
RuntimeError "no claude usage windows").

**Test A4 — `test_missing_resets_is_none`:** `five_hour` tanpa `resets_at` →
`rows[0]["resets_epoch"] is None`.
→ membunuh: `_49` (`or True` → `int(iso(None)…)` AttributeError).

**Test A5 — `test_no_windows_message_exact`:** payload `{}` → `RuntimeError`;
`str == "no claude usage windows"`.
→ membunuh: `_55`, `_56`, `_57`.

### C-5. `codex_usage_data` — 33 mutan — **KILL 29, JUSTIFY 4** (6 test baru `CodexUsageDataCase`)

Helper: HOME tmp + `.codex/auth.json` = `{"tokens": {"access_token": "tok-1",
"refresh_token": "ref-1", "account_id": "acct-1"}}` (pola test `test_usage_data_gets_wham_only`).

**Test X1 — `test_headers_account_id_and_default_timeout`:**
`data = codex_usage_data(opener=rec)` (opener sukses `WHAM`); assert
`rec.seen[0][0].full_url == quota_lib.CODEX_USAGE`,
`rec.seen[0][0].get_header("Authorization") == "Bearer tok-1"`,
`rec.seen[0][0].get_header("ChatGPT-Account-Id") == "acct-1"`,
`rec.seen[0][1] == 15`.
→ membunuh: `_1` (default 16), `_4` (`XXAuthorizationXX` → None), `_7` (value None),
`_8` (`XXChatGPT-Account-IdXX` → None), `_12` (timeout None), `_14` (timeout hilang),
`_18` (headers hilang), `_32` (`get(None, …)` → "Bearer None"), `_33` (akun None → header absen).

**Test X2 — `test_no_account_id_header_when_account_missing`:** auth.json tanpa `account_id` →
`assertIsNone(req.get_header("ChatGPT-Account-Id"))` (kontrak: header hanya dipasang bila akun
ada; memperkuat X1 terhadap regresi header selalu-pasang).

**Test X3 — `test_429_is_rate_limited_with_header` (MANDAT 429):**
opener melempar `http_error(CODEX_USAGE, 429, {"Retry-After": "7"})` →
`assertRaises(quota_lib.RateLimited)`; `str == "codex usage HTTP 429"`; `retry_after == 7.0`.
→ membunuh: `_20`, `_21`, `_22`, `_23`, `_24`, `_25`, `_26`, `_27`.

**Test X4 — `test_401_refreshes_token_and_retries_with_new_account` (MANDAT 401 + header):**
opener berurutan: panggil-1 → `http_error(CODEX_USAGE, 401)`; panggil-2 → `WHAM`.
Monkeypatch `quota_lib.codex_refresh_token` → recorder yang mencatat argumen dan mengembalikan
`("tok-2", "acct-2")`. Assert: hasil sukses; recorder refresh dapat `"ref-1"`;
`len(rec.seen) == 2`; request ke-2: `get_header("Authorization") == "Bearer tok-2"` dan
`get_header("ChatGPT-Account-Id") == "acct-2"`.
→ membunuh: `_28` (`!= 401`), `_29` (`== 402`), `_30` (pesan None — juga diuji X5),
`_36` (`if refresh:` terbalik → langsung raise sebelum retry → hasil tidak pernah sukses),
`_37` (unpack None → TypeError), `_38` (refresh dipanggil dengan None → recorder melihat argumen),
`_39` ("Bearer None" di retry), `_40` (header akun hilang di retry), `_41`, `_42`
(TypeError arity: `get()` kurang argumen), `_43` (`new_account and account` → akun lama "acct-1" ≠ "acct-2").

**Test X5 — `test_401_without_refresh_reraises_and_skips_refresh`:** auth.json tanpa
`refresh_token`; opener selalu 401; refresh-recorder dipasang dengan assert `calls == []` →
`assertRaises(quota_lib.CodexUnauthorized)`; `str == "codex usage HTTP 401"`.
→ memperkuat `_30`; membunuh `_36` secara deterministik di jalur refresh-kosong (mutan memanggil
`codex_refresh_token(None)` → recorder terisi → assert `[]` gagal) tanpa menyentuh jaringan nyata.

**Test X6 — `test_500_message_exact`:** `http_error(CODEX_USAGE, 500)` → `RuntimeError`;
`str == "codex usage HTTP 500"`.
→ membunuh: `_31`.

**JUSTIFY (4): `_5` (`"authorization"`), `_6` (`"AUTHORIZATION"`), `_9` (`"chatgpt-account-id"`),
`_10` (`"CHATGPT-ACCOUNT-ID"`).** Ekuivalen penuh via `str.capitalize()` pada
`Request.add_header` (terverifikasi: ketiga ejaan `ChatGPT-Account-Id` menghasilkan key tersimpan
identik `"Chatgpt-account-id"`). Kontrak "header dipasang/benar nilainya" terkunci oleh X1/X4
yang membuang `_4`, `_7`, `_8`, `_18`, `_33`, `_40`, `_43`.

### C-6. `codex_machine_rows` — 9 mutan — **KILL 9/9** (4 test tambahan `CodexMachineRowsCase`)

**Test M1 — `test_not_an_object_message_exact`:** `codex_machine_rows([1])` → `RuntimeError`;
`str == "codex usage response is not an object"`.
→ membunuh: `_2`, `_3`, `_4`.

**Test M2 — `test_non_dict_rate_limit_is_windows_error`:** `codex_machine_rows({"plan_type":
"plus", "rate_limit": "bogus"})` → `assertRaises(RuntimeError)` (mutan `_11` melempar
`AttributeError` saat `rl.get` → tidak tertangkap → test gagal); `str == "no rate_limit windows
in codex usage response"`.
→ membunuh: `_11`, dan dengan pesan persis juga `_49`, `_50`, `_51` (payload `{"plan_type": "plus"}`).

**Test M3 — `test_primary_missing_secondary_kept`:** `rate_limit` hanya `secondary_window` valid
→ `[r["window"] for r in rows] == ["1wk"]`.
→ membunuh: `_26` (`break` → RuntimeError).

**Test M4 — `test_invalid_primary_pct_skips_to_secondary`:** `primary_window = {"used_percent":
"junk"}`, `secondary_window` valid → `rows == ["1wk"]`.
→ membunuh: `_35` (`break` di blok `except` → RuntimeError).

### C-7. `fetch_kenari` — 11 mutan — **KILL 11/11** (1 test baru `FetchKenariRequestCase`)

Test lama memakai `get_json = lambda *a, **k: KENARI` (menerima argumen apa pun) — semua mutan
argumen lolos. Baris yang dimutasi adalah baris pindahan verbatim (lihat catatan carry-over §1),
tetapi test ini murah dan berbagi pola dengan `fetch_zai`.

**Test F1 — `test_get_json_called_with_exact_url_header_value`:** monkeypatch
`quota_lib.read_key` → recorder (path + hasil `"dummy-key"`); monkeypatch `quota_lib.get_json` →
recorder args; HOME tmp berisi `~/.config/opencode/kenari.key`. `fetch_kenari()`; assert
`read_path == quota_lib.KENARI_KEY` dan
`get_json_args == ("https://kenari.id/v1/account/quota", "authorization", "Bearer dummy-key")`.
→ membunuh: `_8` ("Bearer None"), `_10` (URL None), `_11` (header None), `_12` (value None),
`_13`, `_14`, `_15` (arity 2), `_16` (URL XX), `_17` (URL UPPER), `_18` (header XX), `_19` (header UPPER).
Catatan: kasus `get_json` dipanggil dengan argumen tak sesuai = TypeError → run gagal → killed.

### C-8. `kenari_machine_rows` — 16 mutan — **KILL 16/16** (2 test tambahan `KenariMachineRowsCase`)

Fixture baru (test-lokal):

```python
KENARI_EDGE = {"plan": {"name": "Studio", "windows": {
    "month":  {"remaining_rp": 1040198, "resets_at": "2026-10-26T14:40:23Z", "used_rp": 159802},
    "equal":  {"used_rp": 50, "remaining_rp": 50, "resets_at": None},
    "zero":   {"resets_at": None},                      # used & remaining hilang -> 0/0
    "custom": {"used_rp": 10, "remaining_rp": 90, "resets_at": None},  # key tak dikenal
}}}
```

**Test K1 — `test_pct_math_and_zero_defaults`:**
`rows = kenari_machine_rows(KENARI_EDGE)`; assert
`rows[0]["pct"] == 159802 / 1200000 * 100`; row `equal`: `pct == 50.0`;
row `zero`: `used_rp == 0`, `remaining_rp == 0`, `pct == 0.0`.
→ membunuh: `_17` (used default 1 → pct 100 & used_rp 1), `_24` (remaining 1 → remaining_rp 1),
`_25` (pct None), `_26` (and False → 0.0), `_27` (or True → 0/0 ZeroDivisionError),
`_28` (/100), `_29` (used*(…)), `_30` (used-rem), `_31` (*101), `_32` (kondisi `used-rem`
falsy di jendela equal → 0.0 ≠ 50.0), `_33` (else 1.0 → zero window ≠ 0.0).

**Test K2 — `test_unknown_window_key_falls_back_and_pct_key_kept`:**
row `custom`: `r["window"] == "custom"`; `r["pct"] == 10.0`.
→ membunuh: `_42` (default None), `_43`, `_44` (KeyError tanpa default). Mutasi `_45`
(`"XXpctXX"`) dan `_46` (`"PCT"`) mati di K1/K2 karena setiap akses `r["pct"]` jadi KeyError.

### C-9. `zai_machine_rows` — 2 mutan — **KILL 2/2** (1 test tambahan `ZaiMachineRowsCase`)

**Test Z1 — `test_missing_values_default_to_zero`:** fixture `ZAI_ZERO = {"code": 200, "data":
{"level": "glm-coding-plan", "limits": [{"type": "TOKENS_LIMIT", "unit": 3, "number": 5}]}}`
(tanpa `usage`/`currentValue`); assert `(rows[0]["used"], rows[0]["limit"]) == (0, 0)`.
→ membunuh: `_37` (used default 1), `_45` (limit default 1).

### C-10. `fetch_zai` — 19 mutan (5 suspicious) — **KILL 19/19** (3 test baru `FetchZaiRequestCase`)

Test seam lama memakai stub beracun yang melempar `AssertionError` — gagal sebagai ERROR, bukan
assertion, itulah asal status suspicious (§0). Test baru di bawah membunuh semua 19 secara
deterministik sebagai assertion failure.

**Test Q1 — `test_get_json_and_read_key_args_without_env` (jalur key):**
env `ZAI_QUOTA_JSON` dibersihkan; monkeypatch `read_key` → recorder + `"zkey"`;
monkeypatch `get_json` → recorder args + `ZAI`. `fetch_zai()`; assert
`read_path == quota_lib.GLM_KEY` dan
`get_json_args == ("https://api.z.ai/api/monitor/usage/quota/limit", "Authorization", "zkey")`.
→ membunuh: `_10` (key None), `_11` (read_key(None)), `_12`, `_13`, `_14` (arg None),
`_15`, `_16`, `_17` (arity 2), `_18`, `_19` (URL), `_20`, `_21`, `_22` (nama header).

**Test Q2 — `test_env_file_wins_and_get_json_never_runs` (seam env; membunuh suspicious):**
env `ZAI_QUOTA_JSON` → file fixture ZAI; monkeypatch `get_json` → recorder; siapkan juga key-file
tiruan agar jalur key bila bocor tidak error tapi terekam. `data = fetch_zai()`; assert
`data == ZAI` dan `recorder.calls == []`.
→ membunuh: `_1` (path None → jatuh ke jalur key → get_json terpanggil → assert `[]` gagal),
`_2` (and False → sama), `_5`, `_6` (nama env dimutasi → env tak terbaca → jalur key jalan),
`_7` (kondisi terbalik → sama) — ke-5 suspicious ini sekarang mati sebagai assertion bersih.

**Test Q3 — `test_explicit_json_path_beats_env`:** set `ZAI_QUOTA_JSON` → file-B;
`fetch_zai(json_path=file-A)` → `data == isi(file-A)`.
→ membunuh: `_3` (`or True` → env selalu menang → isi file-B).

Pertahankan juga dua test seam lama (`test_env_json_stops_before_read_key`,
`test_missing_env_file_raises_without_key`) sebagai jaring pengaman tambahan.

### C-11. `codex_rollout_machine` — 17 mutan — **KILL 17/17** (6 test baru `CodexRolloutMachineCase`)

Helper builder: `rollout(dir, name, payload_dict_or_none, mtime_s, raw_bytes=None)` — menulis
file jsonl (atau byte mentah), mengatur `os.utime`.

**Test O1 — `test_newest_by_mtime_beats_filename_desc`:** dua file: `…T09-00-00` pct 44,
mtime 1790657700 (lama); `…T08-00-00` pct 33, mtime 1790657900 (terbaru). Assert
`rows[0]["pct"] == 33.0` dan `read_at == 1790657900`.
→ membunuh: `_6`, `_9` (sort leksikografis menurun memilih `…T09` → pct 44).

**Test O2 — `test_newest_by_mtime_beats_filename_asc`:** dua file: `…T08-00-00` pct 44 mtime
LAMA; `…T09-00-00` pct 33 mtime TERBARU. Assert pct 33.
→ membunuh: `_7`, `_10`, `_12` (reverse dilepas/None/False → urutan leksikografis naik memilih
`…T08` → pct 44).

**Test O3 — `test_slice_is_exactly_20`:** 20 file TANPA `rate_limits` (mtime terbaru, urutan
rapat) + 1 file tertua DENGAN `rate_limits`. `assertRaises(RuntimeError)` dengan
`str == "no codex rollout with rate_limits"`.
→ membunuh: `_13` (`[:21]` memasukkan file valid ke-21 sehingga loop menemukan data dan TIDAK melempar RuntimeError, berbeda dari `[:20]` yang raise).


**Test O4 — `test_invalid_utf8_line_still_parses_later_line`:** SATU file: baris-1 byte UTF-8
tidak valid (mis. `b"\xff\xfe junk\n"`), baris-2 JSON `rate_limits` valid. Assert
`rows[0]["pct"] == …` (data terbaca).
→ membunuh: `_15`, `_17`, `_18`, `_19` (`errors` dilepas/dimutasi → `UnicodeDecodeError`
(ValueError) → file diskip → RuntimeError ≠ hasil).

**Test O5 — `test_newest_corrupt_file_falls_back_to_older`:** file terbaru JSON rusak
(`{"payload":` terpotong) + file valid lebih lama. Assert data dari file lama.
→ membunuh: `_23` (`break` → RuntimeError).

**Test O6 — `test_unknown_window_label_passthrough_and_message`:**
(a) `primary` dengan `window_minutes: 90` → `rows[0]["window"] == "90min"` →
membunuh `_27`, `_28`, `_29` (default label dihapus → None).
(b) HOME kosong → `assertRaises(RuntimeError)`; `str == "no codex rollout with rate_limits"` →
membunuh `_42`, `_43`, `_44`.

### C-12. `codex_rollout_raw` — 15 mutan — **KILL 14, JUSTIFY 1** (6 test baru `CodexRolloutRawCase`)

**Test W1/W2 — sort:** pola O1/O2 yang sama (dengan payload `rate_limits` yang mengandung
`primary`) → membunuh `_6` (lex-desc), `_9` (key dilepas).

**Test W3 — `test_slice_is_exactly_20_raw`:** pola O3 → membunuh `_13`.

**Test W4 — `test_invalid_utf8_then_valid_line`:** pola O4 (untuk `codex_rollout_raw`:
`UnicodeDecodeError` tidak tertangani `except OSError` → propagasi ValueError → test gagal
deterministik) → membunuh `_16`, `_18`, `_19`, `_20`.

**Test W5 — `test_line_without_marker_is_skipped`:** SATU file: baris-1 tanpa `"rate_limits"`,
baris-2 valid → assert data dari baris-2. → membunuh `_24` (`break` → RuntimeError).

**Test W6 — `test_broken_json_line_is_skipped`:** SATU file: baris-1 mengandung `"rate_limits"`
tapi JSON rusak, baris-2 valid → assert data baris-2. → membunuh `_31` (`break` → last None).

**Test W7 — `test_rate_limits_without_primary_is_ignored`:** SATU file dengan
`{"payload": {"rate_limits": {"plan_type": "x"}}}` (tanpa `primary`) →
`assertRaises(RuntimeError)`. → membunuh `_32` (`or` → `last = r` truthy → tidak raise).

**Test W8 — `test_unreadable_newest_entry_falls_back`:** sebuah DIREKTI bernama
`rollout-2026-10-18T10-00-00.jsonl` (mtime terbaru; `open()` → `IsADirectoryError` = OSError)
+ file valid lebih lama → assert data file valid. → membunuh `_37` (`break` → RuntimeError).

**Test W9 — `test_message_exact`:** HOME kosong → `str == "no codex rollout with rate_limits"` →
membunuh `_38`, `_39`, `_40`.

**JUSTIFY (1): `_14` (`last = None` → `last = ""`).** Keduanya sentinel falsy; setiap jalur hanya
mengecek `if r and r.get("primary")` (menimpa) dan `if last:` (mengembalikan) — tak ada jalur yang
membedakan `""` dari `None`. Ekuivalen-ekspresi.

## 4. Tabel ringkas

**183 = KILL 174 + JUSTIFY 9** (termasuk 6 suspicious semuanya masuk rencana KILL deterministik;
 JUSTify = ekuivalen-ekuivalen: 4× case header Request, 2× case direktori APFS, 1× sentinel
falsy `rollout_raw._14`, ... (rincian: C-2 ×2, C-3 ×2, C-5 ×4, C-12 ×1).

| # | Test baru (berurutan prioritas) | File | Estimasi mutan mati |
|---|---|---|---|
| P1 | `CodexUsageDataCase` X1–X6 (header/401→refresh→retry/429 — **MANDAT**) | test_quota_lib.py | 29 |
| P2 | `AccountPredicatesCase.test_home_argument_is_not_the_home_env` (**MANDAT home**) | test_quota_lib.py | 4 |
| P3 | `RetryAfterCase` R1–R2 | test_quota_lib.py | 18 |
| P4 | `FetchZaiRequestCase` Q1–Q3 (menggantikan pola stub beracun; 5 suspicious → killed) | test_quota_lib.py | 19 |
| P5 | `ClaudeUsageDataCase` U1–U5 | test_quota_lib.py | 22 |
| P6 | `ClaudeRowsCase` A1–A5 (A2 membunuh 1 suspicious) | test_quota_lib.py | 13 |
| P7 | `CodexRolloutMachineCase` O1–O6 | test_quota_lib.py | 17 |
| P8 | `CodexRolloutRawCase` W1–W9 | test_quota_lib.py | 14 |
| P9 | `KenariMachineRowsCase` K1–K2 | test_quota_lib.py | 16 |
| P10 | `CodexMachineRowsCase` M1–M4 | test_quota_lib.py | 9 |
| P11 | `FetchKenariRequestCase` F1 | test_quota_lib.py | 11 |
| P12 | `ZaiMachineRowsCase` Z1 | test_quota_lib.py | 2 |
| — | **Total** | | **174** |

**Setelah test ditulis:** jalankan ulang `mutmut run` (seleksi sama); ekspektasi: 174 mutan di
dump ini berpindah ke killed, tersisa 9 justifikasi yang dicatat satu per satu di laporan mutasi
(plan: justifikasi eksplisit, bukan dibuang diam-diam). Migrasi 6 status `suspicious` → `killed`
harus diverifikasi per-mutan (§0 butir 3) karena asosiasi coverage mutmut bisa tetap menandainya
`suspicious` walaupun test gagal; bila terjadi, catat sebagai killed-manual dengan bukti.

## 5. Justifikasi ekuivalen (9 mutan, rincian)

| Mutan | Alasan |
|---|---|
| `claude_account_a__mutmut_10`, `claude_account_b__mutmut_10` | Case-insensitive FS (APFS): `isdir(".CLAUDE") ≡ isdir(".claude")`; di Linux case-sensitive mati oleh test predikat yang sudah ada. |
| `claude_usage_data__mutmut_14`, `_15` | `Request.add_header` → `key.capitalize()`: ejaan header ternormalisasi identik ke `"Authorization"`; byte jaringan identik. |
| `codex_usage_data__mutmut_5`, `_6` | Sama, untuk `"Authorization"`. |
| `codex_usage_data__mutmut_9`, `_10` | Sama, untuk `"ChatGPT-Account-Id"` (ketiga ejaan → `"Chatgpt-account-id"`). |
| `codex_rollout_raw__mutmut_14` | `last = ""` vs `None`: keduanya falsy, tidak ada jalur yang membedakannya. |

(Varian `XX…XX` pada nama header TIDAK ekuivalen dan semuanya masuk rencana KILL — dibunuh oleh
assert `req.get_header(...)`.)

## 6. Di luar cakupan 183 ini (catatan untuk laporan akhir plan)

- **832 "no tests"**: mutan pada fungsi yang tidak terasosiasi dengan test mana pun dalam seleksi
  `tests_dir = tests/test_quota_lib.py` — didominasi fungsi mode mesin/human yang memang diuji di
  `tests/test_capacity_machine.py` + `tests/test_capacity.py` (**tertutup suite integrasi, di luar
  seleksi**; menambah test di dua file itu TIDAK membunuh mutan dalam seleksi ini). Bila anggaran
  mutmut menuntut, opsi lanjutan adalah run terpisah dengan `tests_dir` gabungan — di luar tugas
  analisis ini.
- **131 survivor lainnya** (314 − 183): pada kode pindahan/lama → kandidat *carry-over* sesuai
  plan (dicatat jumlah + daftar fungsi, tidak dibunuh di slice ini).
- `retry_after` dan inti `fetch_kenari` secara plan termasuk pindahan verbatim; di analisis ini
  tetap diverdict KILL karena berbagi test dengan cluster mandat/seam (biaya ~0).
