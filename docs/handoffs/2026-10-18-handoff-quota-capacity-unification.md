# Handoff: lanjut unifikasi capacity.sh ↔ scripts/quota (2026-10-18)

## Why

Satu sumber kebenaran endpoint quota menghentikan drift yang sudah terbukti mahal
(capacity.sh masih memanggil `claude -p` Haiku = token terbakar; jalur Codex-nya membaca
rollout lokal basi). Ringkasan lengkap sesi, probe, dan koreksi klaim:
`docs/handoffs/2026-10-18-session-wrap-quota-capacity.md` — **baca ini dulu**.

## Goal

`capacity.sh` tetap `.sh` sebagai kulit tipis → `exec python3 scripts/quota_lib.py --once "$@"`;
library stdlib-only tanpa state TUI; 11 test `tests/test_capacity.py` lulus **tanpa diubah**.

## State (verified 2026-10-18 ~16:25)

- **Branch `quota-lib`** (master tak tersentuh; merge = PM); tree bersih, HEAD = commit rev 3.
  Spec final (PM 2026-10-18, decision `9fa8352`). Plan v1 → review-1 blocking (butir 1–10)
  → rev 2 menerapkan review-1; delta review-2 blocking → **rev 3 (commit ini)**
  menerapkan butir 1–8 `.devrun/quota/review-2/FINAL.md` (review-1 1–7 resolved).
- **§9 FINAL dijawab PM 2026-10-18** (decision `9fa8352` branch pf): `expired` → exit 3;
  lane `claude` per akun terkonfigurasi (akun `a` tanpa `CLAUDE_CONFIG_DIR`, akun `b`
  `~/.claude-b`); rollout kadaluarsa → `expired`; gagal total → `read_at=-`; tanpa
  jendela per-model. Sudah diterapkan ke spec.
- **Spec unifikasi tertulis & self-review lolos**: `docs/specs/2026-10-18-quota-lib-design.md`.
  Jawaban PM: mode `--machine` (kontrak penuh: key=value per jendela, UTC Z, state
  ok/stale/expired/unknown, exit 0/3/2, lane kanonik, akun a/b, `remaining_rp` int).
  Putusan user: **mode manusia capacity.sh DIBEKUKAN** — manusia baca aiquota (§6 spec).
  Proposal ditandai "keputusan PM" → rujuk spec; `docs/intent/quota.md` ditutup:
  Subscription Sharing = jendela 100% akun ChatGPT, lane chatgpt mencakup Sol
  (decision `89801e5` px8).
- Fakta probe yang mengikat: `wham/usage` account-level sudah mencakup Sol-via-Pi
  (terbukti 1% → 8% saat sesi Pi-Sol `pi -p --model openai/gpt-6.1-sol` satu-satunya
  aktivitas OpenAI); **lane `sol` terpisah TIDAK diperlukan**; `model_usage` hanya
  `gpt-6-astra` (pool terpisah ala "Fable") — bukan sumber angka.
- Monitoring context: `oc-ctx` (`~/.local/bin/oc-ctx`), aturan di AGENTS.md global —
  wrap di 75% (150.000/200.000 token terkalibrasi), autocompact ~90%.

## Next steps (in order)

1. **(user)** **Plan rev 3 selesai** (8 butir review-2 diterapkan) → kirim
   `docs/plans/2026-10-18-anjir-quota-lib.md` ke PM untuk cek delta.
2. **(agent)** TDD per plan rev 3 Task 1–7; 11 test lama tak disentuh; VPS run di Task 7;
   bukti mutasi mutmut + tabel manual; blocker jaringan dipasang SEBELUM langkah apa pun
   yang bisa mengeluarkan `urlopen` (pelanggaran brief dry run 2 dicatat PM).

## Constraints (binding)

- Nama/path/cara panggil `capacity.sh` tidak berubah (`docs/process.md` §2.17, Rule 51).
- Format baris Z.ai dikunci test: heading `== Z.ai GLM Coding Plan`, baris diawali
  `glm-`, `resets=-` **tanpa spasi**, error diawali `Z.ai:`, exit 0 per lane gagal /
  exit 2 input salah. Kolom baru hanya **setelah** `resets=`.
- Token OAuth (Keychain Claude, `~/.codex/auth.json`) tak pernah dicetak/dilog;
  `auth.json` tak pernah ditulis. 429 tak pernah membuka jalur berbayar; `r` tak boleh
  picu Claude/OpenAI.
- `quota_lib.py` tanpa state: `SEEN`/`RATE_AT`/`PROBE_AT`/`TIER`/thread tetap di `scripts/quota`.

## Files (read in this order)

1. `docs/handoffs/2026-10-18-session-wrap-quota-capacity.md` — ringkasan sesi lengkap
2. `docs/specs/2026-10-18-capacity-output-proposal.md` — rancangan output untuk PM
3. `docs/intent/quota.md` — bagian 2026-10-18
4. `scripts/quota`, `scripts/capacity.sh`, `tests/test_capacity.py` — kode & 11 test pengunci

## Verification

- Baseline sebelum port: `python3 scripts/quota --self-test` ok;
  `python3 -m unittest tests.test_quota tests.test_atria_usage` = 12 OK;
  `python3 -m unittest tests.test_capacity` = 11 OK.
- Setelah port: 11 test lama lulus **tanpa ubah test** + test lib baru (parser per lane,
  penanda STALE, lane tanpa endpoint = `unknown`, format baris identik).

## Report to user

Satu paket bahasa outcome: library berdiri, capacity.sh menempuh jalur 0-token,
11+11 test lulus, dan setiap baris membawa sumber+umur sehingga angka basi tak lagi
tampil sah.

## Addendum eksekusi final (2026-10-19, sesi pasca-wrap)

- Plan rev 3 dieksekusi penuh di branch `quota-lib` (opsi B, inline): import dry-run-2 →
  Tasks 1–7 **complete** — ledger `.superpowers/sdd/2026-10-18-anjir-quota-lib/progress.md`
  (rincian per-task + rulings).
- Verifikasi: suite **132 test OK** (HOME kosong & HOME asli) + `scripts/quota --self-test` ok.
- **LIVE Mac**: `capacity.sh` manusia + `--machine` semua lane `source=api state=ok` exit 0
  (dua akun claude tampil); TUI 5 lane src=api, keluar bersih via `q`
  (`.devrun/quota/t7-live-mac.txt`, `t7-tui-live.raw`).
- **OFFLINE** (blocker `sitecustomize` `.devrun/quota/block-net/`): rollout basi→`stale` exit 3,
  `expired` exit 3, fixture zai hilang→`unknown` exit 3, cold-start claude→tanpa baris exit 0
  (`t7-offline.txt`); golden capture 4 section identik format lama (`t6-golden.txt`).
- **LIVE VPS** `ssh vps-dev` (Linux): claude 401→`unknown` tanpa rahasia; chatgpt
  `source=api state=ok` via refresh token; kenari/zai key absen→`unknown`; exit=3;
  `capacity.sh` mode 100644 dipanggil via `sh` (`t7-live-vps.txt`).
- **Bukti mutasi**: `.devrun/quota/mutants-report/REPORT.md` — 1.600 mutan, 643 effective
  killed, 125 survived (carry-over + 9 ekuivalen terjustifikasi); anggaran 183 mutan kode baru
  = 174 killed + 9 justified; **mutant hidup review-2 (`"$@"` wrapper) KILLED**.
- Selanjutnya (PM): merge branch `quota-lib` → gerbang akhir **Kimi K3 code review diff
  `3473f28..HEAD`**.

> Laporan utuh untuk PM (commit, verifikasi, bukti, rulings): `docs/handoffs/2026-10-19-laporan-eksekusi-quota-lib.md`.

## Addendum CR-4 (2026-10-19 malam)

Round 4 Sol `blocking` (14-16) → eksekutor fix 4: `86fd285` (rollout gate present-vs-absent
primary; identitas window `or minutes`; provenance error chatgpt) + `57895cd` (laporan +
disposisi: 8 mutan non-ekuivalen dibunuh test, rollout 102 & codex_usage_data_28 =
killed-status-basi, Kenari 29 = artefak subtests). Gate eksekutor 310 OK + self-test ok;
red-watch 8/8 pada fix-3. `DONE.md` pindah ke `docs/evidence/quota-lib/fix-3/DONE.md`.
Sisa: gate PM + round 5 Sol.

## Addendum CR-5 (2026-10-19, malam)

Round 5 Sol: 14 & 16 FIXED; 15 terbuka hanya karena gate mutmut ditunda → eksekutor
mengirimkannya (`f91fc09`): rerun penuh **enam file** di 252c8a1 → **1914 mutan = 1390
killed + 114 survived + 2 suspicious + 408 no-tests**; 116 non-killed terpetakan penuh
(81 carry-over verbatim + 33 new/changed survived: 31 ekuivalen struktural + 2 timezone-boundary; + 2 killed manual — dikoreksi pasca CR-6 dari klaim awal 97/17); rollout 102 &
codex_usage_data 28 = killed; file status lama berlabel historis; M6-class tak lagi
lolos seleksi. Tanpa perubahan produksi. Laporan: `docs/evidence/quota-lib/fix-5-executor.md`,
bukti: `docs/evidence/quota-lib/mutation/cr5-mutation-gate.md` + `mutmut-6file-*`.
Sisa: gate PM + round 6 Sol.
