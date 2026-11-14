# Session wrap — claude-plan-live (2026-10-25)

## State

- Branch `claude-plan-live` (dari master `98207a6`), tip **`a4fd85b`**, tree bersih.
  Commit: `6fc4134` (plan live dari /api/oauth/profile) → `decff17` (tanda umur fallback) →
  `6b267e0` (review-1 fixes) → `e0c45bb` (design review §2.2 D1-D5) → `8bc3682` (B1 heading
  dari provenance) → `a4fd85b` (self-review fixes).
- **Suite 1157 OK** (PYTHONPATH=tests, HOME kosong); live `fetch_claude`: A="Max 5x", B="Raven".
- `docs/decisions.md` punya baris §2.2 design review (D1-D5, authority pm), sudah diperbarui
  dgn konsekuensi D1 (liveness gap).

## Update (sesi lanjutan, setelah wrap di atas)

- Tip kini di atas `a4fd85b`: `9f1f4b8` (crash start-up TUI: render memberi `datetime`, label
  memakai epoch `float`; plus D6-D8: lane non-Claude tak pernah membaca PROFILE, tanpa default
  key), `24e6ec7` (`_plan_heading` hanya menerima `datetime`), lalu commit review Opus (D9-D11 +
  tes `lane_tick`). Cek tip dengan `git log --oneline -5`.
- D9 (amends D3): plan sehat polos sampai 3600 s + interval lane (`PROFILE_EVERY`) + `PROFILE_SLACK`
  60 s; setelah profil gagal tanpa toleransi. D10: error profil = teks redup sendiri
  (`profile_error` di provenance), bukan note "waiting". D11 (cap Retry-After 3600 s) DITOLAK pm:
  Retry-After dihormati penuh (B2), due 429 = `now + max(retry_after, 600)`.
- Worker `main()` dipecah: `lane_tick(...)` level modul, dipakai tes.
- Dua review independen Opus (tip `24e6ec7`: 3 should-fix; tip `ad43054`: 3 celah tes) ditutup;
  7 mutasi diuji dan semuanya tertangkap. Sol belum me-review ulang delta `a4fd85b..`.
- Smoke pty memanggil usage API asli: Claude B bisa kena 429 (~1 jam) bila diulang-ulang.
- Nit dicatat, tidak dikerjakan: clock mundur, `profileFetchedAt` bool, cabang string mati di
  `render`.

## Bug yang diperbaiki

TUI (`scripts/quota`) judul lane Claude tampil "Pro" padahal plan sudah Max — karena plan dibaca
dari `~/.claude.json` yang hanya ditulis ulang saat Claude Code CLI start (basi setelah upgrade
billing). Kini plan dibaca live dari `GET /api/oauth/profile` (endpoint CLI sendiri, terverifikasi
ada di binary `claude`; konsisten 3x panggilan). `rate_limit_tier` → nama plan (default_claude_max_5x
→ "Max 5x"); tier generik `ai` di-skip; fallback `has_claude_*`/`organization_type`.

## Keputusan (D1-D5, pm §2.2)

- D1: state per akun {plan, fetched_at, due, error}; request hanya saat now >= due.
- D2: satu due-setter (sukses +3600; 429 +max(retry_after,600); gagal lain +600, plan/fetched_at
  disimpan, error singkat aman-tampil).
- D3: satu label function (live <=3600s polos; lebih tua "(live HH:MM)"; fallback file selalu
  bertanda "(profil 23 Okt)" / "(file, umur tak diketahui)"). Error profil = catatan worker lane;
  row usage tak pernah dibatalkan.
- D4: retry_after menerima detik & HTTP-date (email.utils.parsedate_to_datetime), jam bisa
  diinjeksi; lampau/tidak valid → default.
- D5 di luar scope: persistensi lintas restart, verifikasi schema endpoint asli.

## Review trail (Sol, 3 putaran)

- R1: 4 temuan (fallback tak bertanda; throttle 429 ditelan; generic tier "Ai"; __main__ dobel)
  → closed di `6b267e0`.
- R2: 3 temuan baru (cache tanpa batas tampil live; profile kosong mematikan pemulihan; HTTP-date
  Retry-After jadi 180s) → design review §2.2 → closed di `e0c45bb`.
- R3: 1 temuan (B1 heading menua di render) → closed di `8bc3682`.
- Self-review subagent: Ready; 2 Important + 5 Minor ditutup di `a4fd85b`.

## Next

1. **(user/PM)** review ulang delta `e0c45bb..a4fd85b` (B1 + self-review fixes) — kandidat OK.
2. Review terakhir U21 masih berjalan (menunggu hasil uji nyata di VPS) sebelum review final.
3. Merge ke master = keputusan PM/user setelah review OK.

## Context

- Endpoint profil `/api/oauth/profile` = bagian dari keluarga `api.anthropic.com/api/oauth/*`
  yang dipakai CLI resmi (satu-satunya sumber nama plan live; `/api/oauth/usage` tidak berisi plan).
- TUI mengimpor `quota_lib` (bare name, module object terpisah dari `scripts.quota_lib`) — test
  harus patch keduanya bila menstub token.
- `render(state, ...)` MENGEMBALIKAN string (bukan print) — test menangkap return value.
- Machine mode tidak menyentuh endpoint profil (kontrak key=value beku; D5).
