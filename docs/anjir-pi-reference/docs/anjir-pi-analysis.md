# Analisis Grand Design ANJIR Pi — commit `ff6b057`

## Ringkasan

Saya meninjau `docs/anjir-pi` pada commit `ff6b057`—bukan pada working tree saat ini, karena direktori tersebut memang tidak ada di checkout sekarang. Dokumennya konsisten diposisikan sebagai **rencana dan kontrak awal**, bukan bukti bahwa ANJIR Pi sudah diimplementasikan atau diuji.

Secara keseluruhan, desainnya **kuat untuk menjaga scope, batas modul, identitas task, dan pelaporan hasil secara konservatif**. Namun, beberapa syarat paling penting—terutama kelayakan API Pi untuk menjalankan worker terpisah, bukti perilaku failure/cancellation, batas isolasi, serta baseline pengujian—masih berstatus rancangan atau belum terverifikasi. Dokumen sendiri menyebut ini sebagai pekerjaan D0; jadi kesenjangan tersebut belum otomatis berarti desainnya gagal, tetapi harus ditutup sebelum F0/M0 dianggap siap.

## Yang sudah sesuai dan kuat

- **Scope awal terkendali.** PRD membatasi target pertama menjadi satu coordinator → satu worker → satu hasil terstruktur; review independen, governance, recovery, dan multi-agent ditunda.
- **Kontrak hasil menghindari klaim sukses palsu.** `completed`, `failed`, dan `unknown` dibedakan, dan klaim model tidak dianggap bukti bahwa perubahan atau pengujian benar-benar terjadi.
- **Identitas dan tanggung jawab dipisahkan.** Dokumen membedakan `task_id`, identitas role/agent, dan Pi session ID. Pi memiliki transcript; ANJIR memiliki metadata status/result task.
- **Batas dependensi direncanakan sejak F0.** Domain tidak boleh mengimpor Pi SDK; adapter menangani runtime; extension entrypoint menangani integrasi host. Ini selaras dengan tujuan menghindari refactor batas modul di kemudian hari.
- **Kegagalan dan acceptance test cukup konkret.** SPEC mencakup error sebelum worker mulai, error setelah mulai, notifikasi ganda/terlambat, pencampuran task/session ID, dan pembatasan perubahan pada trial.
- **Scope keamanan dinyatakan secara jujur.** Dokumen menegaskan bahwa instruksi prompt bukan sandbox, dan meminta keterbatasan isolasi dilaporkan jika tidak bisa ditegakkan.
- **Status keputusan cukup jelas.** Dokumen membedakan keputusan yang disetujui, usulan, dan hal yang ditunda. Misalnya, extension-vs-embedded SDK belum diputuskan.
- **D0 secara eksplisit meminta bukti SDK dan melarang implementasi sebelum review.** Ini mencegah asumsi API berubah menjadi keputusan arsitektur tanpa verifikasi.

## Yang belum sesuai atau masih berupa gap

### 1. Kelayakan worker API belum dibuktikan

Rencana mengusulkan satu extension yang memulai worker session dan mengembalikan hasil. Namun, di dokumen itu sendiri extension-vs-embedded SDK masih berstatus **hipotesis/usulan**. Belum ada bukti bahwa API yang dipilih:

- membuat session worker yang benar-benar terpisah;
- mengembalikan identitas session yang dapat dikorelasikan ke task;
- menyediakan event completion/error yang cukup untuk menentukan status terminal;
- memberi semantik cancellation/timeout yang sesuai dengan status `unknown`.

Ini adalah gap utama untuk F0-09 dan M0-01/M0-04. Dokumen menyadari gap tersebut dan menjadikan investigasi SDK bagian D0-01.

### 2. Kontrak failure/cancellation lebih tegas daripada mekanisme yang ditentukan

SPEC meminta failure, rejected tool call, dan completion yang tidak diketahui agar tidak dilaporkan sebagai `completed`. Tetapi belum ditetapkan event/API mana yang menjadi sumber status, bagaimana timeout dibedakan dari failure, dan apa yang terjadi jika proses host mati sebelum hasil diterima. Perlu dipastikan bahwa implementasi memakai sinyal runtime yang dapat diobservasi, bukan hanya interpretasi teks worker.

### 3. “Evidence” belum dijabarkan menjadi mekanisme verifikasi

Dokumen dengan tepat menyatakan bahwa model assertion bukan bukti. Namun, `evidence_refs` masih berupa kontrak konseptual. Belum ada ketentuan tentang cara memperoleh referensi file/test report, bagaimana memastikan referensi itu valid, atau apakah tool output/event Pi cukup untuk mendukung status tersebut. Untuk M0, ini perlu dijaga sederhana tetapi eksplisit—misalnya melaporkan path dan output yang benar-benar teramati, bukan menyimpulkan verifikasi independen.

### 4. Batas isolasi masih belum terbukti

Planning meminta fixture/worktree terpisah dan tidak menganggap prompt sebagai sandbox, tetapi SPEC F0-08 dan M0-06 tidak dengan sendirinya membuktikan worker tidak bisa menulis di luar scope. Uji batas pada SPEC bahkan mengizinkan hasil berupa “fail, contain, atau state enforced isolation is unavailable.” Maka laporan M0 perlu menyatakan dengan jelas tingkat isolasi yang sungguh tersedia; jangan memberi kesan bahwa worktree otomatis menjadi sandbox.

### 5. Baseline perbandingan belum operasional

PRD/SPEC meminta perbandingan yang sepadan dengan ANJIR CC dan melarang klaim peningkatan sebelum ada pengukuran. Itu arah yang baik, tetapi kandidat task, acceptance criteria bersama, fixture, dan cara menghitung intervensi belum dipilih. TASKS juga menunjukkan D0-03 masih READY. Tanpa itu, hasil perbandingan berisiko tidak apple-to-apple.

### 6. Ada ketegangan antara “satu package” dan pembagian seam

Dokumen mengusulkan satu TypeScript package, sekaligus menetapkan domain/application/adapter/entrypoint sebagai pemilik berbeda. Ini tidak kontradiktif, tetapi perlu diputuskan apakah batas akan ditegakkan lewat struktur folder, aturan import, atau keduanya—dan bagaimana negative fixture pada F0-02/F0-01 dibuat. Nama/path modul memang sengaja belum ditetapkan.

### 7. Status F0/M0 masih draft

PRD menyebut produk pertama sebagai slice M0; ROADMAP menempatkan F0 sebagai fondasi wajib sebelumnya. Ini konsisten jika dipahami bahwa M0 baru bisa lulus setelah F0. Namun, seluruh acceptance criteria masih draft dan dokumen meminta D0-04 sebelum coding. Jadi acceptance tersebut belum boleh diperlakukan sebagai approval final.

## Pemeriksaan versi Pi dan dampak v1.2.0

Di mesin ini, paket Pi yang terpasang adalah **`@earendil-works/pi-coding-agent` v1.1.0**. Saya memeriksa API/source lokal dan rilis resmi v1.2.0. API lokal v1.1.0 memang mengekspor `AgentSession` dan `createAgentSessionRuntime`, serta memiliki event/session lifecycle dan mekanisme extension. Ini memberi bahan untuk investigasi D0, tetapi **belum membuktikan sendiri** alur worker terpisah yang dirancang dokumen.

Rilis v1.2.0 mencatat perubahan seperti skema konfigurasi yang dipublikasikan dan perubahan perilaku `before_agent_start` untuk run yang dimulai lewat `pi.sendMessage(..., { triggerTurn: true })`. Perubahan tersebut relevan bila desain memakai extension-triggered run atau bergantung pada event setup sebelum turn. Rilis juga menyebut perubahan perilaku sesi saat run mulai—termasuk `isIdle()` dan antrean pesan—yang harus diperhatikan untuk menghindari asumsi tentang concurrency.

Namun, berdasarkan catatan rilis yang diperiksa, v1.2.0 **tidak terlihat sebagai pengganti API worker/session yang secara langsung menutup gap utama**. Tidak ada dasar dari rilis itu untuk menyimpulkan bahwa ia menambahkan jaminan worker terisolasi, hasil task terstruktur, cancellation/recovery, atau governance. Jadi:

- **Dapat membantu:** investigasi extension-triggered runs dan pemahaman perilaku event/busy-state yang lebih tepat.
- **Tidak otomatis menutup:** pembuktian worker session terpisah, korelasi task-result, semantik completion/failure/cancel, isolasi, dan recovery.
- **Tetap perlu probe:** jalankan eksperimen kecil di v1.2.0 untuk API session yang benar-benar hendak dipakai, termasuk completion, error, duplicate/late event, dan cancellation.

Saya tidak menemukan checkout/source lokal v1.2.0 yang bisa diperiksa berdampingan dengan instalasi v1.1.0. Kesimpulan tentang v1.2.0 di atas didasarkan pada catatan rilis resmi, bukan hasil build atau probe langsung terhadap paket v1.2.0.

## Prioritas sebelum melanjutkan ke F0

1. Selesaikan **D0-01** dengan membandingkan API lokal v1.1.0 terhadap v1.2.0 dan memeriksa signature/source yang terkait langsung dengan worker lifecycle.
2. Buat probe minimum untuk memverifikasi session terpisah, referensi session, event completion/error, dan cancellation; catat hasil aktual sebagai PASS/FAIL/PENDING.
3. Pilih fixture dan task baseline **D0-03**, berikut acceptance criteria yang sama untuk ANJIR CC dan Pi.
4. Tutup pilihan arsitektur serta aturan import di **D0-02**, lalu lakukan review **D0-04** sebelum F0.
5. Pada M0, laporkan batas isolasi dan sumber evidence dengan tepat; jangan menyamakan selesai menjalankan agent dengan hasil kerja yang telah diverifikasi atau disetujui.

**Penilaian akhir:** dokumen sudah sesuai sebagai grand design bertahap dan cukup disiplin dalam membedakan aspirasi dari keputusan. Gap terbesarnya bukan kekurangan Pi v1.1.0 yang telah terbukti, melainkan **belum adanya bukti API/runtime untuk desain yang diusulkan**. Upgrade ke v1.2.0 layak diuji karena ada perubahan extension-run/event yang relevan, tetapi belum cukup untuk dianggap menutup gap tersebut.
