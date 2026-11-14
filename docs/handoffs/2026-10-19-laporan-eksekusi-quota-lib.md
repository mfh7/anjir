# Laporan eksekusi — unifikasi quota/capacity ke `quota_lib.py` (plan rev 3)

2026-10-19 · eksekutor sesi · branch **`quota-lib`**, HEAD **`c50e26a`** (di atas master `85266fe`)
· semua **Tasks 1–7 complete** · ledger per-task + rulings:
`.superpowers/sdd/2026-10-18-anjir-quota-lib/progress.md`

## Outcome

Library stdlib `scripts/quota_lib.py` berdiri tanpa state (TUI `SEEN`/`RATE_AT`/thread tetap di
`scripts/quota`); `scripts/capacity.sh` tinggal wrapper `sh` tipis mode 100644; format output
manusia **persis** format lama (jq dihapus, 11 test beku lulus tanpa diubah); mode mesin
`key=value state=…` dengan exit 0/3/2.

## Commit (kode terpisah dari dokumen)

| commit | isi |
|---|---|
| `14b0690` | plan rev 3 (PM approve, tanpa dry-run 3) |
| `1b7da48` | import artefak dry-run-2 + `quota_lib.py` (diff dibaca penuh sebelum commit) |
| `15e0c73` | uji karakterisasi `codex_rollout_raw` (Task 3) |
| `daea6e2` | perbaikan 3 cacat dry-run TDD: duplikasi `fetch_kenari`/`fetch_glm`, tuple tak ter-render di lane mesin, seam `KENARI_SEAM_JSON` hilang (Task 4) |
| `d6f4128` | pin START.md butir 3: wrapper `sh capacity.sh --machine`, `machine_state(None)`, `read_at` rollout = mtime (Task 5) |
| `19228ee` | **46 test karakterisasi** — anggaran survivor 174 mutan (Task 7) |
| `c50e26a` | handoff final + bukti mutasi (dokumen; wrap: `4181c19`, `17d4c0a`) |

## Verifikasi

- Suite **132 test OK** di HOME kosong **dan** HOME asli; `scripts/quota --self-test` ok.
- **LIVE Mac** (`t7-live-mac.txt`, `t7-tui-live.raw`): `capacity.sh` manusia + `--machine`
  semua lane `source=api state=ok` exit 0 (dua akun claude tampil); TUI 5 lane src=api,
  keluar bersih via `q`.
- **LIVE VPS** `ssh vps-dev`, Linux (`t7-live-vps.txt`): exit 3 jujur — claude 401 →
  `unknown` **tanpa rahasia**; chatgpt `source=api state=ok` via refresh token; kenari/zai
  key absen → `unknown`; `capacity.sh` mode 100644 dipanggil via `sh`.
- **OFFLINE** dengan blocker `sitecustomize` (`t7-offline.txt`): rollout basi → `stale` exit 3;
  resets lewat → `expired` exit 3; fixture zai hilang → `unknown` exit 3; cold-start claude
  tanpa config → tanpa baris exit 0. Golden capture 4 section identik format lama
  (`t6-golden.txt`).

## Bukti mutasi (`.devrun/quota/mutants-report/REPORT.md` — lokal, tidak ter-track git)

- mutmut 3.8.0, 1.600 mutan `quota_lib.py`, seleksi `tests/test_quota_lib.py`:
  sebelum 448 killed/314 survived → sesudah **636 killed (+7 killed-manual = 643 effective) /
  125 survived**; 125 = carry-over kode pindahan verbatim + 9 ekuivalen tervalidasi.
- **Anggaran 183 mutan kode baru = 174 killed + 9 justified**; mandat plan terpenuhi
  (cabang header/401/429 `codex_usage_data`, argumen `home` predikat akun).
- 832 "no tests" = artefak seleksi mutmut — fungsi mode mesin/human dicover penuh 48 test
  suite integrasi (`test_capacity_machine` 37 + `test_capacity` 11), semua hijau.
- Mutasi manual wrapper: **M1 hapus `"$@"` (mutant hidup review-2) KILLED**; dirname→`.` dan
  python3→python KILLED; M2 `$1` + M3 hapus `--once` = ekuivalen-kontrak (justified).

## Rulings penting (rincian di ledger)

- `parse_claude` tetap di `scripts/quota` (jalur harness/paid) — tak dipindah.
- Skala `utilization`: `/api/oauth/usage` = persen (identik kode TUI lama); jq `*100` lama untuk
  endpoint harness stream yang **berbeda**.
- `_num()` gaya-jq ("50" untuk integral) mengikuti spec §6; selisih kosmetik hanya pada JSON
  float integral.
- Test yang menutup kode impor ditulis setelah impor (karakterisasi) bila red-watch mustahil
  tanpa menghapus kode — sesuai ruling Task 3, tercatat di ledger & pesan commit.

## Di luar plan

- `oc-ctx` (tooling monitoring) diperbaiki: setelah compaction ia membaca pesan pra-compaction
  (palsu 81% padahal aktual 39%). Kini hanya assistant sesudah `type='compaction'` terakhir
  yang diukur; giliran pertama pasca-compaction dilabeli "belum terukur" exit 0.

## Catatan untuk reviewer Kimi K3

- Artefak bukti (`.devrun/quota/…`) lokal, tidak ter-git — keputusan plan; angka & kesimpulannya
  diringkas di atas dan di addendum handoff
  `docs/handoffs/2026-10-18-handoff-quota-capacity-unification.md`.
- Gerbang akhir = code review diff **`3473f28..HEAD`**; **merge ke master = keputusan PM**.
