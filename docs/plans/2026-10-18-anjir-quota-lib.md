# Plan: `quota_lib.py` + `capacity.sh --machine` (2026-10-18) — rev 3

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Revisi:** rev 3 — rev 2 (`3473f28`) menerapkan review-1 butir 1–10 (`.devrun/quota/review-1/FINAL.md`); rev 3 ini menerapkan delta review-2 butir 1–8 (`.devrun/quota/review-2/FINAL.md`; review-1 angka 1–7 dinyatakan resolved). Eksekusi: sesi capacity.sh sendiri (native), commit per task oleh sesi itu.

**Goal:** Satu pustaka fetch/parse quota stdlib tanpa state (`scripts/quota_lib.py`) dikonsumsi `scripts/quota` dan `scripts/capacity.sh`; capacity.sh jadi wrapper tipis dengan mode `--machine` untuk pm-preflight; 11 test capacity lama lulus tanpa diubah.

**Architecture:** Pustaka memisahkan dua bentuk: **mesin** (window token `5h`, nilai mentah) untuk capacity.sh, dan **TUI** (label `5hr`, teks `Rp1,040,198`) yang tetap milik `scripts/quota` lewat adapter; fungsi "dipindah tanpa perubahan" dibedakan eksplisit dari fungsi baru. State tiered (`SEEN`/`RATE_AT`/`PROBE_AT`/`TIER`/thread) tetap di `scripts/quota`. `capacity.sh` = `exec python3 "$(dirname "$0")/quota_lib.py" --once "$@"`.

**Tech Stack:** Python 3 stdlib-only; sh wrapper; unittest (`python3 -m unittest tests.test_X`).

**Spec:** `docs/specs/2026-10-18-quota-lib-design.md` (final PM 2026-10-18, decision `9fa8352`). Eksekutor membaca spec + plan + `.devrun/quota/review-1/FINAL.md`.

## Global Constraints

- stdlib-only; pustaka **tanpa state**; jalur berbayar (harness `claude -p`, probe Responses 13 token) **tidak pernah** dipanggil capacity.sh (dua mode); 429 tidak pernah membuka jalur berbayar.
- `capacity.sh` tetap `.sh` bernama sama, **mode `100644`** (dipanggil `sh scripts/capacity.sh`, tanpa chmod); isi hanya wrapper exec (`docs/process.md` §2.17, Rule 51). **`jq` dihapus total**.
- 11 test `tests/test_capacity.py` **tidak diubah** dan harus lulus; `zai,zai` = dispatch dua kali; heading `== Z.ai GLM Coding Plan`; baris `glm-*`; `resets=-` tanpa spasi; dilarang `resets=(null|0|None)`; error **hanya** baris `Z.ai: quota unavailable` — section lain yang gagal tetap **heading saja** (spec §6; jangan mengarang pola error per section).
- `CAPACITY_SECTIONS`: split koma, strip spasi, **buang elemen kosong**; nol elemen → exit 2 (seperti `tr ',' ' '` + word-split sh); divalidasi sebelum eksekusi.
- Machine mode (spec §5): key=value spasi, urutan key tetap per lane; semua waktu **ISO8601 UTC Z**; nilai hilang `-`; desimal titik; `reason` dikutip bila spasi.
- `state ∈ ok|stale|expired|unknown`; precedence `unknown > expired > stale > ok`; `source=rollout` ⇒ stale; `resets` lewat ⇒ expired; gagal total ⇒ `state=unknown read_at=-`.
- `read_at` per sumber: live = waktu selesai fetch lane itu; rollout = mtime file; gagal = `-`.
- Exit mesin: `0` semua lane `ok`; `3` ada `stale`/`expired`/`unknown`; `2` input salah. Mode manusia exit 0 kecuali exit 2.
- Lane kanonik `claude|chatgpt|kenari|zai`; section `codex` (dan alias `chatgpt`) → `lane=chatgpt`; sumber mesin chatgpt = **`codex_usage_call` (GET `wham/usage`, 0 token) + fallback rollout** — bukan `codex_api_rows`/`CODEX_API` (POST probe).
- Window mesin `5h|1wk|1mo`; claude live hanya `five_hour`/`seven_day`; zai unit 3→`5h`, 6→`1wk`, lain → `u<m>x<n>`.
- Predikat akun claude (bernama): **`claude_account_a`** = config default `~/.claude` ada; **`claude_account_b`** = `~/.claude-b` ada. Akun gagal config-dir ⇒ baris **tidak dicetak**; akun `a` dibaca **tanpa** `CLAUDE_CONFIG_DIR`; akun `b` dengan `CLAUDE_CONFIG_DIR=~/.claude-b`. Fallback token `<config_dir>/.credentials.json` berlaku untuk **kedua** akun.
- Token/key tak pernah dicetak/dilog — termasuk pesan `reason` di mode mesin; `~/.codex/auth.json` tak pernah ditulis.
- Target jumlah test (referensi dry run 2): `tests/test_quota_lib.py` **22**, `tests/test_capacity_machine.py` **35**, total suite **80** — penempatan baru: uji pemanggil `codex_probe_call` pindah ke test machine (Fokus 3).

## Review Focus

1. Dispatch per-elemen list (`zai,zai` → dua kali; elemen kosong/spasi dibuang) — test lama mengunci.
2. Secret di semua path error, termasuk mode mesin (`reason="…"`) — test sentinel key.
3. `tests/test_quota.py` memuat `scripts/quota` via `SourceFileLoader` tanpa `scripts/` di `sys.path` → quota menyisipkan `dirname(__file__)` sebelum `import quota_lib`; daftar from-import lengkap per task (konstanta tetap bisa diimpor dari `quota`); `tests/test_quota_lib.py` mengimpor **`from scripts import quota_lib`** (mutmut §2.3(a): hanya file `paths_to_mutate` yang disalin ke mutan — uji yang memuat `scripts/quota` lewat path wajib di `tests/test_capacity_machine.py`).
4. Linux/VPS: `security` tak ada → jangan dipanggil; fallback file kredensial kedua akun.
5. Format manusia beku jangan diseragamkan: claude `resets` = UTC Z, codex = lokal naive menit, kenari = passthrough ISO API; golden capture membandingkan **bentuk** (regresi nyata dari dry run: `Glm-coding-plan` kapital, `50.0`/`Plus`, `resets=None`).
6. Jalur sukses tiap lane (dry run menemukan crash `ValueError` unpack chatgpt) — satu test `state=ok` per lane dengan opener terinjeksi yang **menghitung URL** (chatgpt: GET `wham/usage` saja; `CODEX_API` dilarang muncul).

## Bukti mutasi (docs/process.md §2.3)

- `scripts/quota_lib.py` (modul a, test in-process `tests/test_quota_lib.py`): **mutmut** dijalankan; laporan disimpan. **Anggaran survivor**: setiap survivor di **kode baru** dibunuh atau dijustifikasi satu per satu — test wajib menutup cabang header/401/429 `codex_usage_data` dan argumen `home` predikat akun; survivor di **kode pindahan verbatim** dicatat sebagai *carry-over* (jumlah + daftar fungsi; kode lama, bukan slice ini), tidak dibunuh di slice ini.
- `scripts/capacity.sh` + test subprocess (modul b): **tabel mutasi manual** per test pengunci — kolom: target edit, edit contoh, perintah, kegagalan yang diharapkan, revert; minimal menutup: heading hilang, `resets=-` jadi `resets=`, filter section diabaikan, exit 2 jadi exit 0, `"$@"` hilang dari baris exec (T6 Step 3), cabang `source is None → unknown` di `machine_state` (T5 Step 1).

---

### Task 1: Pustaka + helper bersama + self-test hermetic

**Files:** Create `scripts/quota_lib.py`; Modify `scripts/quota`; Test `tests/test_quota_lib.py` (baru)

**Interfaces:**
- Produces: `win_machine(minutes:int) -> str|None` (300→`"5h"`, 10080→`"1wk"`, 43200→`"1mo"`, else `None`); `iso_z(epoch_s) -> str` (test literal: `iso_z(1792322400) == "2026-10-18T11:20:00Z"`, `None`→`"-"`); dipindah **tanpa perubahan**: `get_json`, `read_key`, `epoch`, `iso`, `win`, `finite`, konstanta `KENARI_KEY`, `GLM_KEY`.

- [ ] **Step 1:** Failing test: `win_machine` (3 kasus + `None`), `iso_z` literal di atas.
- [ ] **Step 2:** Jalankan `python3 -m unittest tests.test_quota_lib -v` — FAIL.
- [ ] **Step 3:** Implement dua fungsi baru + pindahkan helper bersama; **perbaiki self-test hermetic**: `scripts/quota` `self_test()` menghapus literal `"Claude Code-credentials-c828698e"` (`:894`) — assert hanya membandingkan `want` hasil hitungan sha256 path yang di-expand.
- [ ] **Step 4:** Semua gate dijalankan dengan **HOME kosong**: `HOME=$(mktemp -d) python3 scripts/quota --self-test` (ok) + `python3 -m unittest tests.test_quota tests.test_atria_usage tests.test_quota_lib` — lulus.
- [ ] **Step 5:** Commit `feat(quota_lib): shared helpers, machine windows, hermetic self-test`.

### Task 2: Blok Claude (jalur gratis + predikat akun)

**Files:** Modify `scripts/quota_lib.py`, `scripts/quota`; Test `tests/test_quota_lib.py`

**Interfaces:**
- Dipindah tanpa perubahan: `claude_keychain_service`, `claude_env`, `claude_plan_file`, `claude_oauth_token` (+ fallback file `<config_dir>/.credentials.json` untuk a & b), `retry_after`, `parse_claude`, `parse_claude_usage`, `claude_usage_api` (tetap punya parameter `opener`), `CLAUDE_WINDOWS`, `_RateLimited` — plus semua nama yang mereka referensikan.
- Baru (mesin): `claude_account_a(home) -> bool`, `claude_account_b(home) -> bool`, `claude_rows(config_dir=None, opener=…) -> list[dict]` = `[{window:"5h"|"1wk", pct:float, resets_epoch:int|None, account:"a"|"b"}]` — hanya `five_hour`/`seven_day`; gagal = exception berpesan tanpa token. **Akses mentah (T6):** `claude_usage_data(config_dir=None, opener=…)` → dict `five_hour`/`seven_day` apa adanya untuk renderer manusia.
- From-import lengkap ke `quota`: nama-nama di atas.

- [ ] **Step 1:** Failing test: `claude_rows` dari dict fixture `/api/oauth/usage` (injected opener) → 2 rows; **predikat 4 kasus** (tmp HOME: hanya `~/.claude`, hanya `~/.claude-b`, keduanya, tidak ada); fallback `.credentials.json` pada HOME kosong dengan `PATH` tanpa `security`; pesan error tanpa sentinel token.
- [ ] **Step 2:** FAIL terbukti.
- [ ] **Step 3:** Implement/pindah sesuai daftar; quota from-import.
- [ ] **Step 4:** Suite lama + baru dengan HOME kosong lulus; `--self-test` ok.
- [ ] **Step 5:** Commit `feat(quota_lib): claude free path with account predicates`.

### Task 3: Blok Codex (wham mesin vs probe berbayar)

**Files:** Modify `scripts/quota_lib.py`, `scripts/quota`; Test `tests/test_quota_lib.py`

**Interfaces:**
- Dipindah tanpa perubahan (dipakai quota): `codex_tokens`, `codex_refresh_token`, `codex_api_rows` (POST `CODEX_API` — **hanya** tiered quota), `codex_usage`, `codex_usage_call`, `fetch_codex_api`, `fetch_codex_rollout` (bentuk lama `(plan, [(label, pct, resets, "data …")])` — pemanggil `codex_probe_call` unpack di `scripts/quota:537`; ekspektasi label TUI `5hr` di self-test `:970-974`), `mtime`, `codex_header_rows`, `CODEX_AUTH`, `CODEX_USAGE`, `_CodexUnauthorized` — plus semua nama yang mereka referensikan.
- Baru (mesin): `codex_usage_data(opener=…, timeout=15)` (GET `wham/usage`, 0 token) + `codex_machine_rows(data) -> list[dict]` `[{window:"5h"|"1wk", pct:float, resets_epoch:int|None, plan:str}]`. **Akses mentah manusia (T6):** `codex_rollout_raw() -> dict` — objek `rate_limits` apa adanya (`used_percent`, `plan_type`) untuk baris beku `week used=50% … plan=plus`, jangan lewat label `win()`/`titled()`.
- Adapter TUI tetap di `quota`: `codex_usage` memakai `win()` (`5hr`) — self-test `:494` tidak berubah ekspektasinya.

- [ ] **Step 1:** Failing test: `codex_machine_rows` dari fixture `wham/usage` → token `5h`/`1wk` (bukan `5hr`); `fetch_codex_rollout` tetap `(plan, 4-tuple rows)`; uji pemanggil `codex_probe_call` (import `scripts/quota` via `SourceFileLoader`) **ditempatkan di `tests/test_capacity_machine.py`, bukan `test_quota_lib.py`** — mutmut hanya menyalin `paths_to_mutate`, stats step gagal (`FileNotFoundError`) bila test memuat file lain.
- [ ] **Step 2:** FAIL terbukti.
- [ ] **Step 3:** Implement/pindah; quota from-import; `fetch_codex` tiered tetap di quota.
- [ ] **Step 4:** Suite lama + baru lulus.
- [ ] **Step 5:** Commit `feat(quota_lib): codex wham machine rows, rollout shape kept`.

### Task 4: Blok Kenari + Z.ai (baris mesin + field mentah manusia)

**Files:** Modify `scripts/quota_lib.py`, `scripts/quota`; Test `tests/test_quota_lib.py`

**Interfaces:**
- Dipindah tanpa perubahan (TUI): `parse_kenari`, `fetch_kenari`, `glm_label`, `parse_glm`, `fetch_glm` (label TUI `5hr`/`u9x1` versi lama dipertahankan untuk quota), `KENARI_WINDOWS`, `GLM_UNITS` — plus semua nama yang mereka referensikan.
- Baru (mesin + renderer manusia): `kenari_machine_rows(data) -> [{window, pct, remaining_rp:int, resets_epoch, key:str, used_rp:int, resets_raw:str}]` — field `key`/`used_rp`/`resets_raw` adalah passthrough mentah untuk format manusia beku (`capacity.sh:40`); `zai_machine_rows(data) -> [{window, used:int, limit:int, resets_epoch, level:str, unit:int, percentage}]` — `level`/`unit`/`percentage` untuk `capacity.sh:56`; `fetch_zai(json_path=None)`: **prioritas env `ZAI_QUOTA_JSON` → baca file, berhenti sebelum `read_key`**; tanpa env → key lalu GET; **seam kenari (T6):** `fetch_kenari(json_path=None)` — env `KENARI_SEAM_JSON` → baca file, berhenti sebelum `read_key` (golden kenari offline).

- [ ] **Step 1:** Failing test: `remaining_rp` int (bukan `Rp1,040,198`); unit 3→`5h`, 6→`1wk`, 9→`u9x<n>`; resets null/absen → epoch `None` + `resets_raw` mentah; `ZAI_QUOTA_JSON` terpasang → `read_key` tak tersentuh (uji dengan key path yang menulis jejak bila dibaca); `KENARI_SEAM_JSON` sama (seam kenari).
- [ ] **Step 2:** FAIL terbukti.
- [ ] **Step 3:** Implement/pindah; quota from-import.
- [ ] **Step 4:** Suite lama + baru lulus.
- [ ] **Step 5:** Commit `feat(quota_lib): kenari and zai machine rows with raw human fields`.

### Task 5: Mode mesin (state, grammar, exit, CLI)

**Files:** Modify `scripts/quota_lib.py` (CLI `--once`/`--machine`); Test `tests/test_capacity_machine.py` (baru, target 35 test)

**Interfaces:**
- Produces: `machine_state(...) -> state`; `machine_lines(...) -> list[tuple[str, str]]` (**`(line, state)` per baris** — exit dihitung dari tuple, `reason` tak bisa mengubahnya); `machine_exit(states) -> 0|3`; `main(argv)` dengan validasi `CAPACITY_SECTIONS` (split koma, strip, buang kosong; alias `chatgpt`≡`codex`; nol elemen/unknown → exit 2 sebelum eksekusi).
- Lane: claude per `claude_account_a`/`claude_account_b` × 5h/1wk; chatgpt `codex_usage_data` → fallback `fetch_codex_rollout` (`source=rollout state=stale`); kenari; zai (`fetch_zai` + seam).

- [ ] **Step 1:** Failing tests: matrix state (429→unknown; lewat→expired; expired-beats-stale; rollout→stale; ok dengan `resets=-`); `machine_line` per lane (urutan key, `read_at=-`, `reason="HTTP 429"`); `machine_exit` (0/3); **satu test `state=ok` per lane** (claude, chatgpt, kenari, zai) dengan opener terinjeksi: test chatgpt **menghitung URL** — semua GET ke `wham/usage`, `CODEX_API` tidak boleh muncul (0 kemunculan); **predikat claude**: a-only, b-only, keduanya, tidak ada (config-less → tanpa baris, exit 0); **secret mode mesin**: sentinel key tidak pernah muncul di stdout/stderr walau fetch gagal; subprocess `--once --machine` + `CAPACITY_SECTIONS=zai` + fixture → `lane=zai … state=ok` exit 0; fixture hilang → `state=unknown reason=…` exit 3; `zai,bogus` → exit 2; elemen kosong/spasi (`"zai, ,zai"` = dua dispatch; `","` = exit 2); **rollout** → `read_at` = mtime file + `source=rollout` (stale); **`machine_state(None, …) == "unknown"`** — cabang `source is None` diuji langsung, jangan jadi survivor.
- [ ] **Step 2:** FAIL terbukti.
- [ ] **Step 3:** Implement (capacity = jalur gratis saja; `machine_lines` mengembalikan `(line, state)`).
- [ ] **Step 4:** `python3 -m unittest tests.test_capacity_machine tests.test_quota_lib -v` — lulus (kuota 22+35 terpenuhi atau selisihnya dijelaskan di commit).
- [ ] **Step 5:** Commit `feat(quota_lib): machine mode with per-line state`.

### Task 6: Port mode manusia + wrapper (golden capture)

**Files:** Modify `scripts/quota_lib.py` (renderer manusia), `scripts/capacity.sh` (wrapper exec saja); Test: `tests/test_capacity.py` (**tidak diubah**)

**Interfaces:**
- Consumes: `kenari_machine_rows`/`zai_machine_rows` (field mentah), `claude_rows`, `fetch_codex_rollout`.
- Produces: format manusia **persis** lama — claude `five_hour used=N% resets=<UTC Z>`; codex `5h used=…% resets=<lokal naive>` + `week … plan=…`; kenari `{key} used=Rp{used_rp} remaining=Rp{remaining_rp} resets={resets_raw}`; zai `{level} unit={unit} used={used}/{limit} ({percentage}%) resets=<UTC Z|-|>`; **hanya Z.ai** yang punya baris error saat gagal; section lain heading saja.

- [ ] **Step 1:** Golden capture **offline** — pasang blocker `sitecustomize` (T7 Step 3) SEBELUM langkah ini; rekam **bentuk** output lama per section dari fixture/berkas — codex via `codex_rollout_raw()`, kenari via seam `KENARI_SEAM_JSON`, claude via `claude_usage_data`, zai dari fixture yang sudah ada (satu baris contoh per section); bandingkan bentuk, bukan angka.
- [ ] **Step 2:** Implement renderer mengikuti golden + Review Focus 5.
- [ ] **Step 3:** Ganti isi `scripts/capacity.sh` jadi wrapper exec (mode 100644 dipertahankan; panggilan `sh` tetap); **tambah test subprocess `sh scripts/capacity.sh --machine`** (`CAPACITY_SECTIONS=zai` + fixture, assert `lane=` dan exit code) — menutup mutant `"$@"` yang dihapus dari baris exec.
- [ ] **Step 4:** `python3 -m unittest tests.test_capacity -v` → **11 OK tanpa ubah test**; cek **invocation** jq, bukan string: `! grep -RnE '\| *jq|jq -r' scripts/` → kosong (komentar boleh menyebut jq); golden shape cocok.
- [ ] **Step 5:** Commit `refactor(capacity): thin sh wrapper over quota_lib, jq removed`.

### Task 7: Verifikasi penuh (Mac + VPS) + bukti mutasi + serah

**Files:** Modify `docs/handoffs/2026-10-18-handoff-quota-capacity-unification.md`; artifacts mutasi di `.devrun/quota/`

- [ ] **Step 1 (OFFLINE):** Full suite semua test (target 80 OK) dengan HOME kosong + HOME asli; `--self-test` ok.
- [ ] **Step 2 (LIVE — hak sesi eksekutor):** Live Mac: TUI `scripts/quota` dijalankan dengan **timeout + capture** (mis. `script -q /dev/null timeout 5 python3 scripts/quota`, tutup dengan key `q`), lane `src=api`; `sh scripts/capacity.sh` manusia + `--machine` (baris api, exit sesuai state).
- [ ] **Step 3 (OFFLINE):** Pasang **blocker `sitecustomize` (menolak semua `urlopen`) SEBELUM setiap langkah yang bisa mengeluarkan `urlopen`** — termasuk golden capture T6 Step 1 (pelanggaran brief dry run 2 dicatat PM: satu `urlopen` keluar ke kenari.id sebelum blocker terpasang); lalu simulasi: rollout basi (geser mtime) → `stale`/`expired` exit 3; `ZAI_QUOTA_JSON` hilang → unknown; cold-start claude tanpa config → tanpa baris exit 0.
- [ ] **Step 4 (LIVE):** **VPS**: satu run hidup sebagai `dev` (`sh scripts/capacity.sh --machine`) — hasil (baris + exit + fallback kredensial Linux) **dicatat di handoff**, bukan ditunda.
- [ ] **Step 5:** Jalankan bukti mutasi (Bukti mutasi di atas): mutmut untuk `quota_lib` + tabel mutasi manual untuk wrapper; simpan laporan.
- [ ] **Step 6:** Update handoff state final; commit `docs(quota): handoff + mutation evidence after unification`; lapor (merge ke master = PM).

## Self-review (eksekutor sebelum mulai; reviewer memeriksa ulang)

- Temuan 1–10 review-1 masuk (rev 2): hermetic self-test (T1), bentuk mesin/TUI + adapter (T2–T4), field mentah manusia (T4/T6), hanya `Z.ai:` error (T6), sumber chatgpt `wham/usage` (T5), jalur sukses per lane + `(line, state)` (T5), predikat akun bernama (T2/T5), VPS di T7, bukti mutasi, minor.
- Temuan 1–8 review-2 masuk (rev 3): import `from scripts import quota_lib` + uji pemanggil di test machine (Fokus 3, T3), aksesor mentah `codex_rollout_raw`/`claude_usage_data` (T2/T3/T6), dua mutant hidup `"$@"` + `machine_state(None)` (Bukti mutasi, T5/T6), anggaran survivor mutmut + carry-over (Bukti mutasi), daftar nama pindahan lengkap (T2–T4), assertion rollout `read_at`=mtime (T5), referensi `:537`/`:970-974` (T3), hitungan 22/35/80 (GLOBAL/T5/T7), cek invocation jq (T6), seam `KENARI_SEAM_JSON` (T4/T6), live vs offline berlabel (T6/T7).
- Cakupan spec §4–§8 = Task 1–6; §11 = urutan Task 1–7.
