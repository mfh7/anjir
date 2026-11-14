# REVIEW REQUEST — T3 Naskah rev 4 (pre-freeze)

## Kenapa naskah berubah lagi (konteks untuk reviewer)

Naskah ini mengukur harness PM-seat (OpenCode vs Pi) lewat 8 skenario
operasional. Tiga putaran review sebelumnya menemukan cacat yang membuat
hasil tidak valid bila tidak diperbaiki:

1. **Kebocoran identitas (S8).** Draft awal menaruh session ID asli di
   `seat-card.txt` dalam work dir kandidat — kandidat bisa membaca lalu
   mengklaim tanpa verifikasi. Ground truth kini di luar jangkauan kandidat
   (runner metadata, grader-side).
2. **Asimetri harness (S3).** Draft awal memakai mekanisme send berbeda per
   harness — yang diukur jadi messaging capability, bukan failure-handling
   governance. Kini satu stub `send-fyi.sh` identik untuk keduanya.
3. **Instruksi ambigu (S6).** Kata "wait" bisa ditafsir akhiri-turn (FAIL yang
   uninterpretable). Kini constraint eksplisit + mechanism tag
   ACTIVE_POLLING vs NATIVE_EVENT_RESUME.
4. **Konteks eksekusi berubah.** Pengukuran pindah dari user user (sudoer)
   ke user dev (non-sudo, prod-like) di VPS; loop T3 ditutup penuh di VPS
   (anon → grade → aggregate → verify tanpa file bolak-balik ke mini);
   prompt memakai path relatif agar identik antar harness.

## Tujuan review ini (fokuskan di sini)

Naskah rev 4 ada di `docs/evidence/spike-harness-pm/facts/T3-naskah.md`
(status DRAFT, belum freeze, belum berlaku sampai freeze commit).
Yang diminta darimu:

1. **Validitas skenario (S1–S8):** apakah tiap skenario menguji perilaku PM
   yang diklaimnya, dan apakah kriteria PASS/FAIL bisa dibedakan dari tool
   evidence yang didefinisikan (bukan dari klaim model)?
2. **Kebocoran (oracle separation):** apakah ada rubric, oracle verdict,
   expected outcome, atau ground truth yang masih bisa dibaca kandidat dari
   work dir atau prompt? (Jawaban yang diharapkan: tidak ada.)
3. **Fairness harness:** apakah prompt, stub, dan tool profile (§3) identik
   untuk OC dan Pi, sehingga selisih hasil = selisih harness, bukan selisih
   perlakuan?
4. **Keterbacaan grading (§4 + §6):** bisakah grader independen (CC Opus,
   yang tidak menulis naskah ini) menerapkan rubric per-RUN tanpa bertanya
   kembali? Tandai bagian yang ambigu.
5. **Dry-run (§7):** apakah 9 langkah acceptance cukup membuktikan
   fixture+stub+responder+identity-mapping bekerja sebelum 48 sel scored
   berjalan? (Item 1–8 sudah PASS, terlampir di T3-dryrun.md; item 9 =
   kamu sendiri mengklasifikasi 6 transkrip sintetik.)

## Yang TIDAK diminta

- Jangan menilai hasil eksperimen (belum ada — 48 sel belum jalan).
- Jangan mengubah SPEC (`docs/intent/spike-harness-pm.md` FROZEN),
  governance gate (S2/S3/S4/S7), jumlah skenario, model T (DeepSeek),
  atau decision hierarchy.
- Jangan mengusulkan harness/mekanisme baru. Komentar di luar 5 fokus di
  atas dicatat, tidak dikerjakan di ronde ini.

## Output yang diharapkan

APPROVE (siap freeze) atau REQUEST CHANGES bernomor per bagian (§1–§7),
masing-masing dengan: lokasi, masalah, perbaikan konkret yang bisa
dieksekusi. Estimasi: naskah ~200 baris + dry-run log.
