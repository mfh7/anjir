# Ringkasan sesi (wrap): quota zero-token + analisa unifikasi capacity.sh — 2026-11-18

Arsip keadaan sesi sebelum compaction / sesi baru. Handoff yang bisa dieksekusi:
`docs/handoffs/2026-10-18-handoff-quota-capacity-unification.md`.

## A. `scripts/quota` zero-token + tiered cadence — KODE SELESAI, BELUM COMMIT

- Endpoint gratis: Claude & Claude B → `GET /api/oauth/usage` (Keychain, refresh in-memory),
  OpenAI → `GET chatgpt.com/backend-api/wham/usage`. Fallback berbayar bertingkat:
  harness `claude -p` (~8.3K tok) / probe Responses 13 tok → file rollout lokal.
- Cadence: `--claude-every 300`, `--claude-harness-every 1800`, `--codex-every 300`,
  `--codex-probe-every 1800` (TIER di-update dari argv di `main()`).
- 429 = `_RateLimited(retry_after)` + `RATE_AT` cooldown, sukses membersihkan — **tidak pernah**
  membuka jalur berbayar. Cold-start gate `SEEN`: kegagalan pertama = `_Waiting`, belanja nol.
- `render` tiga-state header: `waiting…`/`waiting:` (kuning, baris lama dipertahankan) vs
  `stale:`/`error:` (merah). `state` kini 5-tuple `(rows, ts, err, plan, note)`.
- Footer `x OpenAI now (api)`; label kolom `api`/`harness`/`probe`.
- Verifikasi: `--self-test` ok; `unittest tests.test_quota tests.test_atria_usage` = 12 OK;
  live ketiga lane `src=api` (~450–520 ms); simulasi gagal-API dingin → `_Waiting` dengan
  `PROBE_AT` kosong (harness terbukti tidak jalan); ketiga state render dicek.
- **4 file belum commit (user: "commit nanti"):** `scripts/quota`, `scripts/atria-usage.py`,
  `tests/test_atria_usage.py`, `docs/intent/quota.md`. Ekstraksi library menunggu commit ini.

## B. Keputusan unifikasi capacity.sh (brainstorming, jalur arsitektural — DISETUJUI)

1. **Pendekatan A**: library baru `scripts/quota_lib.py` stdlib-only, **tanpa state** TUI
   (`SEEN`/`PROBE_AT`/`RATE_AT`/thread tetap di `quota`). Satu sumber kebenaran endpoint →
   drift berhenti (capacity.sh kini masih bakar token: ping Haiku; Codex-nya pakai rollout basi).
2. **`capacity.sh` tetap `.sh`**, kulit tipis: `exec python3 scripts/quota_lib.py --once "$@"`.
   Nama/path/tanda-tangan tidak boleh berubah (`docs/process.md` §2.17 + Rule 51 membaca
   perintah itu). Bukan ditulis ulang jadi `.py`.
3. **11 test `tests/test_capacity.py` tidak diubah** (bukan 12 — koreksi analisa saya).
   Terverifikasi grep: hanya env `CAPACITY_SECTIONS`, `ZAI_QUOTA_JSON`, `HOME`; tidak ada yang
   mock `curl`/`jq` di PATH, jadi selama Python menghormati env + format baris, test jalan apa
   adanya.
4. Format baris dikunci test (jangan diubah): heading `== Z.ai GLM Coding Plan`, baris Z.ai
   diawali `glm-`, `resets=-` **tanpa spasi**, dilarang `resets=(null|0|None)`/`resets=` hampa,
   baris error diawali `Z.ai:`, exit 0 per lane gagal / exit 2 input salah.

## C. Probe & bukti (2026-10-18) — termasuk KOREKSI klaim saya

- Bentuk `wham/usage`: `rate_limit{allowed, limit_reached, primary_window, secondary_window}`,
  `code_review_rate_limit: None`, `additional_rate_limits: None`,
  `model_usage: {gpt-6-astra: {available, available_at, credits_would_enable}}`, `plan_type: plus`.
  `strings` binary Codex: tidak ada endpoint "sharing".
- **Sol-via-Pi TERBUKTI tercakup** — proses PID 34670:
  `anjir.py seat-run --model=openai/gpt-6.1-sol -- pi -p --mode json ...` (headless, satu-satunya
  aktivitas OpenAI di mesin). Primary window: **1% (15:34) → 7% (15:39) → 8% (15:42–43)** selama
  sesi berjalan (polling `wham/usage` + pembacaan user di aiquota konsisten).
  → `used_percent` account-level; **klaim saya "lane sol harus `unknown`" DITARIK**; lane `sol`
  terpisah TIDAK diperlukan (malah menyesatkan).
- `model_usage` hanya `gpt-6-astra` karena OpenAI memberi kuota/limit khusus astra (analog
  "Fable" di Claude) — bukan sumber angka lane codex, tidak dipakai.

## D. Deliverable untuk PM

`docs/specs/2026-10-18-capacity-output-proposal.md` (6270 B, untracked) — rancangan output
capacity.sh untuk dipilih PM:

- §2 satu baris per jendela + **sufiks sumber+umur** (`[api 4s ago]`,
  `[rollout 10-11 14:22 STALE]`, `[harness …]`, `[probe …]`, `[unknown]`); `STALE` otomatis bila
  bacaan melewati ambang ATAU `resets` sudah lewat; kasus `EXPIRED`, gagal-baca, cadangan basi.
- §3 kolom yang boleh PM buang, diurut dari paling aman (bar `████`, `left 3h02m`, baris
  informatif `Sol via Pi`, umur angka) — **sufiks sumber + `STALE` tidak boleh dibuang**.
- §4 kompatibel dengan 11 test tanpa ubah test (kolom hanya ditambah SETELAH `resets=`;
  bug saya sempat menulis `resets -` berspasi — sudah diperbaiki & diverifikasi grep ke test asli).
- §5 enam pertanyaan PM (bentuk sufiks, bar, `left`, baris Sol, label EXPIRED, lane tambahan
  Claude B / Atria).
- Status: **menunggu keputusan PM** (kolom mana yang dipakai/dibuang).

## E. Tertunda / terbuka

1. Commit 4 file (dan apakah proposal ikut atau split) — menunggu instruksi user.
2. Proposal → PM → keputusan kolom → spec resmi unifikasi (`docs/specs/…-design.md`, self-review,
   review user) → writing-plans → implement TDD (red-green) `quota_lib.py` → port capacity.sh.
3. Kenari/z.ai 429 belum ditangani (`stale: HTTP 429` biasa, cukup dicatat); Claude primary
   sempat 429 `Retry-After: 176` (~3 mnt cooldown) — kemungkinan dipicu probing sesi ini.
4. Lama tak terjawab: daftar host SSH lintas-mesin Atria; penanda `(arsip)` key 5;
   symlink `aiquota` ke `install.sh`.

## F. Batasan mengikat (untuk penerus)

- Token OAuth Claude (Keychain) & `~/.codex/auth.json` tidak pernah dicetak/dilog;
  `auth.json` tidak pernah ditulis (refresh in-memory).
- `r` tidak boleh memicu Claude/OpenAI; 429 tidak pernah membuka jalur berbayar; timer sendiri
  untuk harness/probe; key `x` cooldown 60 dtk.
- OmniRoute sudah pensiun — jangan pernah menunggu; degradasi anggun saja.
- TDD red-green; gerbang desain disetujui user sebelum implementasi; balasan chat < ±6.000 tok.
- Test kapasitas: format baris Z.ai dikunci (lihat §B poin 4).

## Tambahan (wrap kedua — spec selesai, konteks 74,9%)

- Jawaban PM diterima: capacity.sh perlu `--machine` (key=value per jendela, semua waktu
  UTC Z, `state` ∈ ok/stale/expired/unknown, exit 0/3/2, lane kanonik
  claude/chatgpt/kenari/zai, `account` a|b, `remaining_rp` int). Putusan user:
  **mode manusia capacity.sh dibekukan** — pembaca manusia = aiquota.
- Spec tertulis + self-review lolos: `docs/specs/2026-10-18-quota-lib-design.md`
  (5 asumsi §9 menunggu konfirmasi). Proposal ditandai decided; intent quota.md ditutup
  (Subscription Sharing = jendela 100% akun, decision `89801e5` px8).
- Monitoring 75% terpasang (oc-ctx + AGENTS.md); turn ini menyentuh 74,9% → wrap ini.

## Tambahan (sesi lanjut — 2026-10-18 malam)

- Semua kerja sesi ini pindah ke branch `quota-lib`: `a00c052` (code) + `cae6f15` (docs);
  master bersih, merge = PM.
- Jawaban PM final diterapkan ke spec (exit 3 kini mencakup `expired`; lane `claude` per
  akun terkonfigurasi, akun `a` tanpa `CLAUDE_CONFIG_DIR`; §9 = konfirmasi final;
  decision `9fa8352` branch pf). `claude_env(None)` terverifikasi konsisten.

## Eksekusi plan rev 3 (addendum 2026-10-19, terpotong di 76,5%)

### State

- Eksekusi inline (PM `.devrun/quota/review-2/START.md`, opsi B) di branch `quota-lib`,
  HEAD `daea6e2`, tree bersih. Ledger + brief: `.superpowers/sdd/2026-10-18-anjir-quota-lib/progress.md`.
- **Task 1–4 complete** (ledger; suite 83 OK + `--self-test` ok di HOME kosong):
  `1b7da48` import dry-run-2 (gerbang PM: 80 OK) · `15e0c73` test `codex_rollout_raw` (butir-2)
  · `daea6e2` fix Task 4: `fetch_kenari` mentah + seam `KENARI_SEAM_JSON`, dedup def ganda,
  adapter TUI `parse_kenari` di LANES quota.
- 3 cacat dry-run ketangkap saat Task 4 (detail di ledger): def ganda shadowing; lane
  kenari memberi tuple ke `kenari_machine_rows` (AttributeError runtime); seam F9 hilang.

### Next

1. **(user)** refresh sesi — lalu **(agent)** lanjut `task-start 5`, kerjakan Task 5→7
   (JANGAN ulangi Task 1–4: ledger + git sudah mencatat). Task 5 = tambah test
   `machine_state(None)` (butir-3b) + verifikasi mode mesin vs brief; Task 6 = test
   subprocess `sh capacity.sh --machine` (butir-3a) + golden offline + cek invocation jq;
   Task 7 = live Mac + VPS (dev), mutmut (keputusan survivor §Bukti mutasi) + tabel mutasi
   manual, lalu kabari PM — gerbang akhir: code review Kimi K3 diff `3473f28..HEAD`.

### Context

- Plan: `docs/plans/2026-10-18-anjir-quota-lib.md` rev 3 (`14b0690`); PM: START.md + FINAL
  review-2; aturan wrap/oc-ctx: AGENTS.md global.

## Eksekusi plan rev 3 lanjutan (addendum 2, terpotong di 79,7%)

### State

- Branch `quota-lib` HEAD `d6f4128` (+ file wrap ini belum di-commit saat wrap); ledger
  `.superpowers/sdd/2026-10-18-anjir-quota-lib/progress.md` lengkap per task + rulings.
- **Task 5–6 complete** setelah refresh: `d6f4128` (3 pin START.md butir 3a/b/c;
  26+37=63 test) · Task 6 tanpa perubahan kode + golden capture offline
  `.devrun/quota/t6-golden.txt` (blocker `sitecustomize` `.devrun/quota/block-net/`).
- **Task 7 Steps 1–4 SELESAI** (semua bukti di `.devrun/quota/t7-*.txt|raw`): suite 86 OK
  dua HOME; LIVE Mac capacity+TUI (semua lane api/ok); OFFLINE simulasi stale/expired/
  unknown/cold-claude sesuai kontrak; LIVE VPS `dev` (exit=3; claude 401→unknown tanpa
  rahasia; chatgpt api=ok via refresh token Linux).
- Step 5 setengah: mutmut 3.8 selesai (1600: 448 killed / 314 survived / 832 no-tests
  seleksi sempit; venv `.devrun/quota/mutmut-env`, **setup.cfg sementara di root —
  HAPUS setelah selesai**). Tabel wrapper manual: **M1 `"$@"` KILLED** (mutant hidup
  review-2 tertutup), M4/M5 KILLED, M2/M3 ekuivalen-kontrak.

### Next

1. **(user)** refresh — **(agent)** lanjut Task 7 Step 5: baca
   `.devrun/quota/mutants-report/new-code-survivor-diffs.txt` → tulis test membunuh
   cabang wajib (header/401/429 `codex_usage_data` + lain yg layak) → justifikasi
   sisanya per mutan (anggaran §Bukti mutasi) → rerun mutmut → laporan
   `.devrun/quota/mutants-report/` → `git checkout setup.cfg` (hapus) → update handoff
   final → commit `docs(quota): handoff + mutation evidence after unification` →
   lapor PM (merge = PM; gerbang akhir Kimi K3 review diff `3473f28..HEAD`).

### Context

- Plan rev 3 `14b0690`; PM START.md opsi B; ledger rulings T2/T3/T5/T6; oc-ctx wrap 75%.

## Penutup (addendum 3)

Task 7 Step 5 selesai setelah refresh: 46 test karakterisasi (mandat header/401/429 +
home predikat), mutmut ulang 636 killed / 125 survived (carry-over + 9 ekuivalen), wrapper
M1 `"$@"` KILLED. Seluruh Tasks 1–7 complete — handoff final di
`2026-10-18-handoff-quota-capacity-unification.md`, laporan mutasi di
`.devrun/quota/mutants-report/REPORT.md`. Tinggal merge PM + gerbang Kimi K3.
