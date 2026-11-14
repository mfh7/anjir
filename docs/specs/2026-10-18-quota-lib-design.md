# Design: `scripts/quota_lib.py` + `capacity.sh --machine` (2026-10-18)

Status: **final — dikonfirmasi PM 2026-10-18** (5 asumsi §9 dijawab; decision `9fa8352` di branch pf).
Input: jawaban PM atas `docs/specs/2026-10-18-capacity-output-proposal.md` (2026-10-18),
`docs/intent/quota.md`, keputusan `89801e5` di px8 (Subscription Sharing = jendela 100% akun).

## 1. Problem

- Dua implementasi quota (capacity.sh vs aiquota) drift: capacity.sh membakar token tiap
  baca (ping Haiku) dan jalur Codex-nya membaca rollout lokal basi → angka basi tampil
  sah (insiden Sol 13:19: aiquota sudah 100%, capacity.sh masih lama).
- pm-preflight membaca capacity.sh dengan mesin (POSIX sh, Mac + VPS, harness apa pun);
  bar, spasi rata, "4s ago", dan waktu tanpa zona (`resets=2026-10-17T23:22`) rapuh
  untuk di-parse.
- Angka harus datang dari satu sumber: capacity.sh dan aiquota tidak boleh lagi bisa
  menampilkan angka berbeda.

## 2. Goal

1. `scripts/quota_lib.py` — pustaka fetch/parse **stdlib-only, tanpa state**, dipakai
   `scripts/quota` (TUI aiquota) dan `scripts/capacity.sh`.
2. `sh scripts/capacity.sh --machine` — mode mesin sesuai kontrak PM (§5).
3. Mode manusia **dibekukan apa adanya** (output persis seperti sekarang), **exit 0
   selalu**, sehingga 11 test `tests/test_capacity.py` tidak berubah. Perbaikan untuk
   pembaca manusia tidak dikerjakan di capacity.sh — putusan user 2026-10-18:
   manusia membaca aiquota (§6).

## 3. Non-goals

- Bukan rewrite `scripts/quota`: state tiered (`SEEN`, `RATE_AT`, `PROBE_AT`, `TIER`,
  thread, key `x`/`r`) tetap di situ; pustaka tidak tahu timer.
- Nama/path/pemanggilan `capacity.sh` tidak berubah (`docs/process.md` §2.17, Rule 51).
- 11 test `test_capacity.py` tidak diubah.
- Lane Atria di capacity.sh: belum diminta PM (jalur kuotanya belum diketahui).
- Mengganti label waktu mode manusia (keluhan zona waktu dijawab oleh mode mesin).
- Perbaikan mode manusia capacity.sh (sufiks sumber, label EXPIRED, lane Claude B,
  `left`, bar) — **dibatalkan**: aiquota adalah antarmuka manusia (putusan user
  2026-10-18).

## 4. Kontrak pustaka (`scripts/quota_lib.py`)

- Impor biasa oleh `scripts/quota` dan dipanggil wrapper `capacity.sh`:
  `exec python3 "$(dirname "$0")/quota_lib.py" --once "$@"` (path relatif skrip, aman
  dari cwd apa pun; `--machine` diteruskan). Hanya sh + python3 + curl — **jq dihapus
  total** (3 pemakaian pindah ke python).
- Fungsi per lane mengembalikan **nilai mentah**, bukan teks:
  - `fetch_claude(config_dir=None)` / `fetch_claude_b()` → rows
    `[{window, pct, resets_epoch, account}]` (account `a` / `b`; b = `~/.claude-b`).
  - `fetch_codex_usage()` → rows dari `wham/usage` (api, 0 token);
    `fetch_codex_rollout()` → rows + `asof` = mtime file (fallback basi).
  - `fetch_kenari()` → `[{window, pct, remaining_rp:int, resets_epoch}]`.
  - `fetch_zai(json=None)` → `[{window, used:int, limit:int, resets_epoch}]`;
    seam `ZAI_QUOTA_JSON` tetap dihormati.
  - `iso_z(epoch)` → `YYYY-MM-DDTHH:MM:SSZ`; semua waktu keluaran mode mesin UTC Z.
- Prinsip: **parse mentah, format di pemanggil** — `Rp1,040,198`, label `5hr`, bar,
  suffix sumber hidup di `quota` (TUI); capacity mencetak mode mesin (§5) dan mode
  manusia beku (§6); pustaka tidak pernah mengekspos token/key (baca `~/.codex/auth.json` & token Claude tanpa mencetak).
- Jalur berbayar (harness `claude -p`, probe 13 token) **tidak pernah** dipanggil dari
  jalur capacity.sh — hanya `quota`/tiered_fetch yang boleh memakainya, lewat timer
  sendiri. capacity.sh dua mode = jalur gratis saja (+ rollout Codex sebagai fallback
  yang jelas ditandai stale).
- Error = exception berpesan (mis. `"HTTP 429"`); caller menentukan `state`/`reason`.

## 5. Kontrak mode mesin — `sh scripts/capacity.sh --machine`

Satu baris per jendela, key=value dipisah spasi, urutan tetap:

```
lane=claude account=b window=5h used_pct=19.0 resets=2026-10-18T11:20:00Z read_at=2026-10-18T08:55:02Z source=api state=ok
lane=chatgpt account=- window=5h used_pct=8.0 resets=2026-10-18T10:14:00Z read_at=2026-10-18T08:55:03Z source=api state=ok
lane=kenari account=- window=1wk used_pct=1.0 remaining_rp=297072 resets=2026-10-24T14:40:28Z read_at=2026-10-18T08:55:03Z source=api state=ok
lane=zai account=- window=1wk used=9528 limit=10000 resets=2026-10-18T10:38:09Z read_at=2026-10-18T08:55:03Z source=api state=ok
lane=zai account=- window=5h used=- limit=- resets=- read_at=- source=- state=unknown reason="HTTP 429"
```

- **Lane kanonik** (untuk pemetaan model preflight: `openai/*`→chatgpt,
  `kenari/*`→kenari, `claude-*`→claude, `zai/*`→zai): `claude`, `chatgpt`, `kenari`,
  `zai`. Section `codex` (nama lama, dipertahankan agar config/docs lama tetap jalan)
  dicetak sebagai `lane=chatgpt`; alias section `chatgpt` juga diterima (test memakai
  `bogus` untuk unknown, jadi alias tidak menyentuh test).
- Urutan key per lane:
  - `claude`, `chatgpt`: `lane account window used_pct resets read_at source state [reason]`
  - `kenari`: `lane account window used_pct remaining_rp resets read_at source state [reason]`
  - `zai`: `lane account window used limit resets read_at source state [reason]`
- `account` = `a`/`b` hanya untuk `claude`; `-` untuk lane lain. Tiap **akun
  terkonfigurasi** dicetak terpisah per jendela (maks 4 baris: `a`-5h, `a`-1wk, `b`-5h,
  `b`-1wk); akun **tanpa config dir tidak dicetak** (mis. VPS dev mungkin hanya `a`).
  Preflight memilih baris akun milik child. Pembacaan: akun `a` = config default —
  **`CLAUDE_CONFIG_DIR` harus di-unset** (probe PM 19:57 WIB: set eksplisit ke `~/.claude`
  → `OAuth session expired and could not be refreshed`); akun `b` =
  `CLAUDE_CONFIG_DIR=~/.claude-b`. `claude_env(None)` di `scripts/quota` sudah konsisten
  (tanpa var).
- Semua waktu **ISO8601 UTC `Z`** (`resets`, `read_at`). Nilai tak ada = `-`. Desimal
  titik. `reason` adalah satu token; bila bermengandung spasi ditulis `"..."`
  (contoh: `reason="HTTP 429"`).
- **Vocabulary window mesin: `5h`, `1wk`, `1mo`** (label TUI `5hr` tidak dipakai di
  mode mesin). Pemetaan sumber → window:
  claude `five_hour`→`5h`, `seven_day`→`1wk` — API live hanya mengembalikan dua jendela
  ini (probe PM; `seven_day_opus`/`seven_day_sonnet` hanya ada di fixture test) dan mode
  mesin hanya mencetak kunci yang terpetakan;
  codex `primary`→`5h`, `secondary`→`1wk`; kenari `month`→`1mo`, `week`→`1wk`;
  zai unit 3→`5h`, unit 6→`1wk`, unit lain → token mentah `u<m>x<n>`.
- **`state` ∈ `ok` | `stale` | `expired` | `unknown`**:
  - `ok`: terbaca dari API, `resets` belum lewat (atau `resets=-` memang tak ada —
    jendela tanpa reset tetap `ok`, lihat contoh fixture zai).
  - `expired`: terbaca, tetapi `resets` sudah lewat → kemungkinan sudah pulih, nilai
    belum diperbarui; preflight minta bacaan ulang, bukan tolak permanen.
  - `stale`: `source=rollout` **selalu** stale.
  - `unknown`: fetch/parse gagal → value lain `-`, `source=-`, `reason` diisi.
  - Precedence: `unknown` > `expired` > `stale` > `ok` (PM final: rollout kadaluarsa →
    `expired`, lebih spesifik dari `stale`).
- `read_at`: waktu data diperoleh (live = saat fetch selesai; rollout = mtime file).
  Gagal total → `state=unknown read_at=-`, **bukan** waktu percobaan (PM final).
  Preflight menghitung umur sendiri dari `read_at` (>30 menit = tolak, PF P2), bukan
  dari teks.
- **Exit code mode mesin**: `0` = semua lane `state=ok`; `3` = ada lane `stale`/`expired`/
  `unknown` (PM final: exit 3 = "bacaan tidak layak dipakai untuk keputusan"; PF P2
  menolak run bila ada `state≠ok` atau `read_at` >30 menit); `2` = input salah (section
  tak dikenal/kosong — perilaku lama). Mode manusia tetap `0` kecuali exit 2.
- `CAPACITY_SECTIONS` tetap berlaku di kedua mode (filter lane, validasi sebelum
  eksekusi).

## 6. Mode manusia: dibekukan (putusan user 2026-10-18)

Tidak ada perbaikan. Output mode manusia capacity.sh tetap **persis seperti sekarang**
(heading, baris `glm-*`, `resets=-`, `Z.ai: …`, format waktu sekarang) — hanya
implementasinya pindah dari jq ke python saat port (§11), sehingga 11 test lulus tanpa
diubah. Pembaca manusia memakai **aiquota**: kolom sumber, label window-over (peran
EXPIRED), lane Claude B, bar, dan cadence bertingkat sudah ada di sana. Baris
"Sol via Pi" tetap tidak jadi (keputusan `89801e5` px8: Subscription Sharing = jendela
100% akun ChatGPT, lane chatgpt mencakup Sol). Bila kelak dibutuhkan `left 3h02m`
untuk manusia, itu penambahan aiquota — bukan capacity.sh.

## 7. Kasus tepi

- HTTP 429 → `state=unknown reason="HTTP 429"` (atau pesan server) — tidak pernah
  memicu jalur berbayar.
- `nextResetTime` null/absen → `resets=-`, state tetap `ok` bila data terbaca.
- Rollout Codex basi → `source=rollout state=stale`, `read_at=mtime`; meski `resets`
  sudah lewat sekalipun (asumsi precedence §9.4).
- Kenari `resets_at` null → `resets=-`.
- Pemetaan zai: unit tak dikenal tetap tercetak (`window=u9x1`) — tidak di-drop, agar
  preflight tahu ada jendela yang belum dipetakan.

## 8. Portabilitas VPS (seat pm anjir-pi, HOME = dev)

- Hanya `sh` + `python3` + `curl` (python3 sudah terpakai capacity.sh sekarang;
  `jq` hilang). Tanpa dependensi opencode service/sqlite.
- Semua path memakai `~`/HOME dev: `~/.codex/auth.json`, `~/.claude`, `~/.claude-b`,
  `~/.config/opencode/kenari.key`, `GLM_KEY`.
- **Risiko utama**: token Claude dibaca dari Keychain macOS (`security
  find-generic-password`) — tidak ada di Linux. Pustaka wajib punya fallback file
  kredensial (`<config_dir>/.credentials.json`) saat `security` tak tersedia/gagal.
  **Verifikasi di VPS saat implementasi** (format file perlu dicek di sana).

## 9. Konfirmasi PM (final 2026-10-18)

Dasar: PF P2 (`docs/intent/pf.md` — semua window harus `state=ok`, `read_at` ≤30 menit),
§2.22 rule 51 (reset lewat = tidak layak dipakai), decision row `9fa8352` (branch pf).
Sudah diterapkan di §5:

1. `expired` ikut exit 3 seperti `stale`/`unknown` — exit 3 = "bacaan tidak layak dipakai
   untuk keputusan".
2. Lane `claude`: baris per **akun terkonfigurasi** × jendela; akun tanpa config dir tidak
   dicetak; akun `a` dibaca tanpa `CLAUDE_CONFIG_DIR` (probe 19:57 WIB), akun `b` dengan
   `~/.claude-b`; preflight memilih baris akun milik child.
3. Rollout yang `resets`-nya lewat: `expired` menang (lebih spesifik dari `stale`).
4. Fetch gagal total: `state=unknown read_at=-` — bukan waktu percobaan.
5. Tidak ada jendela per-model: API live hanya mengembalikan `five_hour`/`seven_day`
   (`opus`/`sonnet` hanya fixture test) → baris hanya untuk kunci terpetakan.

Token window `5h` (vs label TUI `5hr`) dikunci dari contoh PM sendiri — tidak perlu
ditanya.

## 10. Testing (TDD red-green)

- **Tidak diubah & tetap lulus**: 11 test `tests/test_capacity.py` (mode manusia
  exit 0, format Z.ai), 3 `tests/test_quota.py`, 9 `tests/test_atria_usage.py` —
  tanpa test baru untuk mode manusia (dibekukan, §6).
- Baru (`tests/test_quota_lib.py` / `tests/test_capacity_machine.py`):
  - grammar mode mesin per lane (urutan key, ISO Z, dash, kutip `reason`);
  - state matrix (429→unknown, resets lewat→expired, rollout→stale, ok);
  - exit 0/3/2 mode mesin (3 mencakup `stale`/`expired`/`unknown`); exit 0 mode manusia
    pada lane gagal;
  - `codex`→`lane=chatgpt`, alias `chatgpt`, filter `CAPACITY_SECTIONS`;
  - akun claude a/b; `remaining_rp` bilangan bulat; zai `used`/`limit` bilangan bulat;
    pemetaan window (unit 3→5h, unit 6→1wk);
  - fixtures JSON per lane (seam `ZAI_QUOTA_JSON` dipakai ulang).
- Verifikasi hidup: kedua mode di Mac, lalu sekali di VPS sebagai dev (§8).

## 11. Urutan implementasi

1. Commit 4 file kerja zero-token (prasyarat; menunggu perintah user).
2. Review spec ini (PM) → jawaban §9 → writing-plans.
3. Red: test pustaka + mode mesin. Green: `quota_lib.py` → port `capacity.sh` jadi
   wrapper → `scripts/quota` mengimpor pustaka.
4. Verify: 11+12 test lama, test baru, jalur hidup kedua mode, simulasi 429/expired/
   rollout, sekali jalan di VPS.
