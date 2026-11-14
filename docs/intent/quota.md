# Quota dashboard intent record (tooling, no slice code)

## User words

> kemarin sudah dibautkan script untuk cek limit/quota claude, codex, kenari, glm. bisa ngga dibuat excutable tui kecil untuk dashboard monitorin limit/quota?

(2026-09-29 10:49 WIB, to the session that authored PR #10.)

> opsi 2, warna gunakan yang sama dengancolor brand provider

(2026-09-29 10:50 WIB, choosing option 2: stdlib TUI, per-lane refresh threads, Claude refresh every 600 s because each check spends one Haiku call.)

> dashboranya bukan dari terminal biasa?

> cara jalanin di terminal?

(2026-09-29 11:13 WIB, follow-up questions.)

> meminta izin dari anda untuk menambahkan PR#10 dari sesi lain untuk membuat tui quota monitor

(2026-09-29 11:23 WIB, to the pm. The pm answered OK with one condition, an independent code review; the user approved the Opus review at 11:24 and the pm merge with docs commit at 11:37 ("go").)

## Scope source

`scripts/quota` reads the same lanes as `scripts/capacity.sh`. It is tooling only: no anjir package, CLI or test change, so it is a patch release (0.15.1).

Words at 10:49-11:13 were relayed verbatim by the authoring session (`anjir` conversation `pr10-merge`, message `m-ad29db0b82c7`).

## User words (0.16.1: review follow-up, labels, Atria lane)

> kalau ada temuan kenapa ngga dikerjakan tadi sebelum merge? haduuh

(2026-09-29 11:49 WIB, after PR #10 merged with open findings.)

> penulisan label tidak seragam di tiap provider:  - five_hour, 5h = 5hr - seven_day, week, 1w = 1wk - month = 1mo paket subscription (jika ada) ditulis setelah nama Provider - Claude - Max 20x - Codex - Plus - Kenari - Studio - GLM - Lite

(12:35 WIB.)

> Tidak dulu. PR #11 tetap tanpa anjir quota; jangan push ke quota-fix

(13:07 WIB.)

> cek ~/VSCode/agent-orchestrator/harness/setup/atria-usage.py ini script untuk hitung usage model atria, tiap key punya limit 100jt token, jadi tampilkan di dashboard usage per key yang sudah dipakai saja

> masuk pr #11. script atria-usage.py dipindah ke anjir sini aja agak eksekusi lebih mudah dan bisa langsung di deliver?

(16:37-16:42 WIB.)

> sumber file nya adalah ~/VSCode/omniroute/misc/atria.txt jadi key 1 itu dihitung mulai dari baris ke 4 di file tersebut, ...

> ah iya, sorry aturan key 1 = baris ke 4 tetap berlaku

(17:01-17:04 WIB; the first message is cut here by the pm.)

To the pm: "PR #11 cek dengan GLM" (18:39 WIB) and "selesaikan dulu PR#11 baru 13 gimana?" (19:47 WIB).

Words above were taken by the pm from the authoring session's transcript (`f5529923-14da-4908-aa4f-8c3828b622c1.jsonl`, timestamps UTC + 7).

## User words (Atria refresh interval)

> langsung kerjakan sekarang, opsi 1 atria refresh tiap jam saja. opsi 2 saya ok.

(2026-09-29 20:09 WIB, to the pm: option 1 = own Atria interval, option 2 = SSH connection reuse.)

> haduuh, bukannya cek dulu baru disarankan. ya udah batalkan opsi 2

(20:36 WIB, after GLM blocked SSH reuse.)

## Follow-up tercatat (2026-10-13, belum dikerjakan)

- Atria lintas-mesin: `scripts/atria-usage.py` membaca rollout Codex, transkrip Claude Code,
  dan DB OpenCode **lokal Mac** + DB OpenCode **satu VPS hardcoded**
  (`ubuntu@168.110.192.238`). Harness di mesin lain tidak terhitung (under-report).
  Opsi saat dikerjakan: (a) generalisasi blok VPS jadi daftar host SSH untuk DB OpenCode,
  (b) agregasi penuh (script jalan di tiap mesin, hasil digabung).
- Key 5 (traffic lama via OmniRoute) frozen; pertimbangkan label `(arsip)`.
- Batasan permanen: pemakaian orang lain yang sharing key tidak terlihat dari log client mana pun.

## Follow-up tercatat (2026-10-18, jalur API 0 token + cadence bertingkat)

Dua endpoint pemakaian tanpa biaya ditemukan dari strings binary (Claude) dan
percobaan path backend-api (OpenAI), keduanya tanpa mengirim token ke model:

- Claude: `GET https://api.anthropic.com/api/oauth/usage` (token Keychain) →
  `parse_claude_usage()`; gagal → fallback `claude -p` (harness, ~8.300 token
  dengan `--system-prompt` + `--disallowedTools`, tanpa itu ~22.000).
- OpenAI: `GET https://chatgpt.com/backend-api/wham/usage` → `codex_usage()`,
  memberi `plan_type`, `primary_window`/`secondary_window` (`used_percent`,
  `limit_window_seconds`, `reset_at`) tanpa 13 token dari Responses probe.
  Kandidat `/backend-api/codex/usage` kena 403 Cloudflare; `wham/usage` lolos.

Cadence bertingkat (`tiered_fetch`, flag baru di `scripts/quota`):

- `--claude-every` 300 dtk / `--codex-every` 300 dtk: jalur API (0 token).
- `--claude-harness-every` 1800 dtk / `--codex-probe-every` 1800 dtk: jalur
  berbayar hanya dijalankan kalau API mati **dan** pemeriksaan terakhir jalur itu
  sudah ≥ intervalnya; selain itu error `harness/probe skipped: ...` dilempar supaya
  baris lama tetap tampil dan ditandai `stale` (tanpa belanja).
- Baris menampilkan sumber data di kolom ekstra: `api`, `harness`, atau `probe`.
- Tekanan `c`/`x` tetap cooldown 60 dtk; `r` tidak menyentuh Claude/OpenAI.
  Catatan: tekanan manual tetap melewati `tiered_fetch` (tidak memaksa jalur
  berbayar), jadi kalau API mati dan jalur berbayar belum waktunya, tekanan itu
  hanya mempertahankan data lama.

Belum dikerjakan: lintas-mesin Atria dan label `(arsip)` untuk key 5 (lihat atas).

## Follow-up tercatat (2026-10-18, 429 = tunggu, bukan API mati)

Temuan saat live: `/api/oauth/usage` akun Pro utama pernah menjawab
`HTTP 429 {"type":"rate_limit_error"}` dengan header `Retry-After: 176` (~3 menit),
sementua akun B tidak. Artinya endpoint ini punya rate-limit per akun; karena
`PROBE_AT` kosong tiap start, satu kegagalan API apa pun (termasuk 429) sempat
membuka jalan harness dan membakar ~8.300 token hanya karena server bilang "jangan
dulu".

Perilaku sekarang (`scripts/quota`):

- `_RateLimited` (dengan `retry_after` ternormalisasi) dilempar `claude_usage_api`
  dan `codex_usage_call` saat HTTP 429; `retry_after()` membaca header
  `Retry-After` dengan fallback 180 dtk.
- `tiered_fetch` menghormati `RATE_AT` (cooldown per lane), membersihkannya begitu
  API berhasil, dan **tidak pernah** membuka jalur berbayar karena 429.
- `SEEN` (kunci yang API-nya pernah menjawab) mengunci jalur berbayar saat start:
  kegagalan pertama = start-up outage → baris tetap kosong + `waiting`, tanpa
  belanja. Jalur berbayar hanya untuk kegagalan nyata (401/403/5xx/network) dan
  tetap dijaga timer `--claude-harness-every` / `--codex-probe-every` (1800 dtk).
- Render: `stale:`/`error:` (merah) untuk kegagalan nyata; `waiting:`/`waiting…`
  (kuning) saat `tiered_fetch` menolak belanja — baris lama tetap tampil.

Konsekuensi yang diterima: start bersih di tengah cooldown 429 menampilkan lane
kosong ~3 menit (dengan keterangan `waiting…`) alih-alih membakar token.

Belum dikerjakan: lintas-mesin Atria, label `(arsip)` untuk key 5 (lihat atas).

Catatan lane bebas-token (2026-10-18): Kenari (`GET /v1/account/quota`) dan z.ai/GLM
(`GET /api/monitor/usage/quota/limit`) sudah murni API lewat `get_json` — tanpa body
model, 0 token, sejak awal tidak punya jalur harness/probe sehingga tidak perlu
`SEEN`/`RATE_AT`/`PROBE_AT` dan berjalan di `--every` (120 dtk). Belum punya
penanganan `_RateLimited`: kalau kena 429 akan tampil `stale: HTTP 429` biasa
(tetap tanpa belanja). Atria satu-satunya lane dengan biaya non-token: menjalankan
`atria-usage.py` + SSH ke VPS (0 token, ada biaya proses/SSH), diatur
`--atria-every` 3600 dtk.

## Follow-up tercatat (2026-10-18, mode mesin preflight + tutup pertanyaan Sharing)

Jawaban PM atas rancangan output: capacity.sh perlu mode `--machine` (key=value per
jendela, semua waktu ISO UTC `Z`, `state` ∈ ok/stale/expired/unknown, exit 0/3/2,
lane kanonik claude/chatgpt/kenari/zai, `account` a|b untuk Claude, `remaining_rp`
bilangan bulat untuk kenari) di samping mode manusia yang tetap exit 0 (tanpa bar,
sufiks `[api]`/`[rollout STALE]`, label EXPIRED, lane Claude B, tanpa baris Sol via
Pi). Kontrak lengkap: `docs/specs/2026-10-18-quota-lib-design.md`. Dokumen proposal
tidak diubah PM (tetap sebagai input, untracked).

Pertanyaan terbuka "Subscription Sharing usage limit" **DITUTUP**: error pukul 13:19
terjadi tepat saat jendela akun mencapai 100% (aiquota sudah menampilkan 100%,
capacity.sh masih data basi) — batasnya = jendela pemakaian akun ChatGPT, jadi lane
chatgpt sudah mencakup Sol-via-Pi. Tercatat sebagai decision row `89801e5` di px8.
Sampai capacity.sh punya mode mesin, kuota ChatGPT dibaca dari aiquota; bacaan basi
capacity.sh dianggap tidak diketahui.

## Bug tercatat (2026-10-19, belum dianalisis): TUI Claude B "reset" tiap kali setelah reset jendela

Laporan user (kutipan mentah TUI, akun B/Raven):

    Claude B - Raven  updated 09:29:41
      5hr   ░░░░░░░░░░░░░░░░░░░░  reset   (window over, awaiting new data)  api
      1wk   ███████░░░░░░░░░░░░░  36.0%    1d5h  api

Gejala: setiap kali jendela 5hr melewati reset, baris 5hr Claude B menampilkan bar kosong +
label `reset` + "(window over, awaiting new data)" alih-alih persen terukur, padahal `src=api`
(usage endpoint menjawab, bukan data basi) dan jendela 1wk pada akun yang sama tetap normal.
Sangat mungkin jalur yang sama pada akun A juga, hanya tidak terlihat saat laporan.

Lingkup: TUI (`scripts/quota`, renderer jalur Claude + semantik `tiered_fetch`/usage ketika
`utilization` 0 atau resets sudah lewat) — BUKAN jalur mesin `quota_lib.py` yang baru
di-unifikasi; mode mesin live saat itu menampilkan kedua akun `state=ok` dengan persen
(`t7-live-mac.txt`). Dugaan awal (belum diverifikasi): nilai `utilization` 0/absen atau
`resets_at` lewat dari `/api/oauth/usage` sesaat setelah reset diterjemahkan TUI sebagai
"window over" alih-alih `0%`, atau parse_claude_usage mensyaratkan sesuatu yang belum dipenuhi
payload pasca-reset. Perilaku mungkin benar menunggu event pemakaian baru (endpoint bisa
mengembalikan window kosong pasca-reset), tapi tampilannya menyesatkan.

Analisis + perbaikan menyusul (terpisah dari slice quota-lib; jangan sentuh parser beku sebab
gerbang 11 test beku + spec §6). Prioritas rendah: tidak menyesatkan keputusan kuota karena
aiquota tetap rujukan user.
