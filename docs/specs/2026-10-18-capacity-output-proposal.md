# Rancangan output `scripts/capacity.sh` — proposal untuk PM

Tanggal: 2026-10-18
Status: **keputusan PM diterima 2026-10-18** — rancangan final (termasuk mode `--machine`
yang diminta PM) pindah ke `docs/specs/2026-10-18-quota-lib-design.md`; dokumen ini tetap
sebagai bahan input (tidak diubah PM).
Pendukung: `docs/intent/quota.md` (bagian 2026-10-18), `scripts/quota`, `tests/test_capacity.py`

## 1. Latar

`scripts/capacity.sh` adalah yang dibaca PM sebelum memilih seat/model (`docs/process.md` §2.17,
Rule 51). Saat ini outputnya teks polos tanpa sumber dan tanpa umur bacaan, sehingga angka yang
sudah basi tampil seolah valid — itu sumber insiden terakhir. Tujuan rancangan ini: **setiap baris
menjawab "berapa sisa, kapan reset, dan seberapa bisa dipercaya angka ini"**, tanpa merusak 11 test
yang ada.

Temuan dari pengukuran langsung 2026-10-18 (perlu dicatat PM agar tidak salah asumsi):

- `wham/usage` mengukur pemakaian **account-level**, jadi sudah mencakup pemakaian Sol lewat Pi.
  Terbukti: sesi Pi headless `openai/gpt-6.1-sol` berjalan, primary window naik 1% (15:34) → 7%
  (15:39) → 8% (15:43) tanpa pemanggil OpenAI lain di mesin.
  **Konsekuensi: tidak perlu lane `sol` terpisah.** Lane `codex` sudah menutupinya.
- `model_usage` hanya memuat `gpt-6-astra` karena OpenAI memberi kuota/limit khusus untuk model
  itu (analog dengan "Fable" di Claude dulu). Angka itu **bukan** sumber untuk lane codex, dan
  tidak dipakai di rancangan ini.

## 2. Bentuk yang diusulkan

Prinsip: **satu blok per lane, satu baris per jendela waktu**, plus sufiks sumber+waktu di ujung
setiap baris. Sufiks ini kunci perbaikannya.

```
== Claude (Pro)
  5hr   17.0%  ██████░░░░░░  resets 2026-10-18 16:00  left 3h02m  [api 4s ago]
  1wk   93.0%  ██████████████████░░  resets 2026-10-22 05:00  left 3d13h  [api 4s ago]

== ChatGPT (Codex)
  5hr    8.0%  ███░░░░░░░░░  resets 2026-10-18 17:14  left 4h16m  [api 4s ago]
  1wk   17.0%  ██████░░░░░░  resets 2026-10-25 03:00  left 6d11h  [api 4s ago]

== kenari (Studio)
  1mo   37.3%  ████████████░░░░░  Rp 751,856 left  resets 2026-10-26 14:40  left 8d22h  [api 4s ago]
  1wk    1.0%  ░░░░░░░░░░░░░░░░░  Rp 297,072 left  resets 2026-10-25 06:00  left 6d14h  [api 4s ago]

== Z.ai GLM Coding Plan (Lite)
  5hr    0.0%  ░░░░░░░░░░░░  0/2000  resets=-  [api 4s ago]
  1wk   95.0%  ████████████████████  9528/10000  resets=2026-10-18 20:00  left 7h16m  [api 4s ago]
```

### Sufiks sumber (kolom keputusan utama untuk PM)

| Sufiks | Arti | Bisa dipercaya? |
|---|---|---|
| `[api 4s ago]` | jalur API gratis, dibaca 4 dtk lalu | ya |
| `[api 42s ago STALE]` | API, tapi bacaan sudah tua (ambang: > 2× interval) | hati-hati |
| `[harness 11m ago STALE]` | fallback `claude -p` (membakar token) | ya, tapi mahal |
| `[probe 9m ago]` | fallback Responses 13 token | ya |
| `[rollout 10-11 14:22 STALE]` | file rollout lokal, bukan server | **tidak** — sumber lama |
| `[unknown]` | lane tidak bisa dibaca sama sekali | tidak |

`STALE` muncul bila salah satu dari: bacaan melebihi ambang umur, **atau** `resets` sudah lewat
(window habis, angka tidak lagi berarti).

### Kasus khusus yang perlu keputusan PM

**a. `resets` sudah lewat** (window habis, server belum kirim data baru):
```
  5hr    0.0%  ░░░░░░░░░░░░  resets 2026-10-18 15:00  EXPIRED  [api 4s ago]
```

**b. Gagal baca** — tetap satu baris, tanpa bar palsu:
```
== Z.ai GLM Coding Plan
  Z.ai: quota unavailable (HTTP 429, retry in 3m)  [unknown]```

**c. Lane yang tidak ada endpoint-nya** — `unknown`, bukan angka pinjaman:
```
== Sol via Pi
  unknown — tercakup di angka ChatGPT (Codex) account-level
```
(Catatan: baris ini hanya informatif; boleh dibuang kalau PM rasa tidak perlu.)

**d. Cadangan bertingkat** — jika API mati dan jalur berbayar belum jalan, umurkan data lama:
```
  5hr   36.0%  ████████████░░░░  resets 2026-10-18 18:00  left 5h16m  [rollout 10-11 14:22 STALE]
```

## 3. Kolom mana yang bisa dibuang PM

Diurutkan dari paling aman dibuang:

1. **Bar (`████░░░░`)** — hiasan murni. Angka persen sudah cukup. *Aman dibuang.*
2. **`left 3h02m`** — turunan dari `resets`; menghemat pikiran PM tapi bisa dihitung. *Aman dibuang.*
3. **Baris `Sol via Pi` (2c)** — informatif, tidak mempengaruhi pilihan seat. *Aman dibuang.*
4. **Umur dalam sufiks (`4s ago`)** — hanya sumber+`STALE` yang wajib; angka umurnya sendiri
   bisa dilepas kalau dianggap ramai. *Boleh dipangkas jadi `[api]` / `[rollout STALE]`.*
5. **`Rp ... left` di kenari** — pengganti persen, berguna karena limit Kenari berbasis rupiah.
   *Saran: pertahankan.*
6. **`0/2000` di Z.ai** — numerator/denominator asli dari API. *Saran: pertahankan.*

Yang **tidak** boleh dibuang: **sufiks sumber** dan penanda **`STALE`**. Itu inti perbaikan;
tanpa keduanya angka basi kembali tampil sah.

## 4. Dampak ke 11 test `tests/test_capacity.py`

Ke-11 test berjalan dengan `["sh", SCRIPT]` dan hanya memakai env `CAPACITY_SECTIONS`,
`ZAI_QUOTA_JSON`, `HOME`; tidak ada yang mengganti `curl`/`jq` di PATH. Yang dikunci test:

- heading `== Z.ai GLM Coding Plan`
- baris Z.ai diawali `glm-` (nama `level`)
- mengandung `resets=-` bila `nextResetTime` null/absen; dilarang `resets=(null|0|None)` dan
  `resets=` tanpa nilai
- kegagalan = tepat satu baris `Z.ai: ...`, exit 0
- filter section dihormati; section tak dikenal/kosong = exit 2

**Kesimpulan: rancangan di §2 kompatibel dengan ke-11 test tanpa diubah**, karena perubahan hanya
menambahkan kolom *setelah* `resets=` dan menambah baris `Sol via Pi` (bukan baris Z.ai). Dua hal
yang akan merusak test dan karena itu harus dihindari: mengubah heading Z.ai, dan mengubah
posisi/format `resets=`.

## 5. Pertanyaan untuk PM

1. Sufiks sumber: bentuk penuh `[api 4s ago]` atau dipangkas `[api]`?
2. Bar `████░░░░`: dipertahankan atau dibuang?
3. `left 3h02m`: dipertahankan atau dibuang?
4. Baris `Sol via Pi` (2c): perlu atau tidak?
5. Kasus `EXPIRED` (2a): perlu label khusus, atau cukup `STALE`?
6. Ada lane lain yang PM butuhkan (mis. Claude B, Atria) yang saat ini tidak ada di capacity.sh?
