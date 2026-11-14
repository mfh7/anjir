# Audit arah anjir-pi setelah Task 17

## Kesimpulan

**Arah sekarang sudah membuat Pi menjadi peserta anjir, tetapi belum menjadikan anjir sebuah pengalaman PM yang Pi-native.** PI1–PI3 bukan pekerjaan sia-sia: transport, identitas, profil, dan handover yang dibangun layak dipertahankan. Masalahnya adalah batas arsitektur dan urutan delivery setelah itu.

**Rekomendasi saya: Pi-native bertahap, bukan rewrite.** Pi extension TypeScript menjadi pemilik integrasi PM dengan runtime Pi; Python tetap menjadi sumber kebenaran untuk seat, occupancy, verdict, handover, konfigurasi, dan ledger. SDK/RPC dipakai untuk sesi yang memang dimiliki launcher/controller; MCP menjadi antarmuka operasi dan resources yang terpilih. Containment PX8 tetap dipakai sebagai batas OS.

**PI4 jangan dijalankan seluruhnya tanpa evaluasi ulang, tetapi juga jangan dibuang.** Pertahankan inventaris aturan, keputusan pengguna, dan acceptance evidence-nya; pecah delivery sehingga pembuktian PM-on-Pi tidak menunggu seluruh mesin policy lintas-harness selesai.

---

## 1. Batas audit dan status yang benar

Audit ini membandingkan:

- `master` pada snapshot yang diberikan;
- rencana PI4 di `origin/pi4`, sampai `236f626`;
- PX8 hanya pada launcher PM dan rencana cutover;
- dokumentasi Pi 1.3.0 yang disediakan.

Ini audit sumber dan arah, **bukan pengujian runtime baru**. Angka suite dari retro adalah hasil historis, bukan suite yang saya jalankan.

**“Setelah Task 17” tidak boleh dibaca sebagai “PI4 sudah selesai.”** History PI4 berisi desain, spec, review, dan plan. Commit `236f626` serta `origin/pi4:docs/decisions.md:371` menyatakan development belum mulai: menunggu merged base PX8/PF/SO2, prerequisite `afab42d`, baseline hijau, dan dry run ulang. PX8 mempunyai Task 17 tersendiri; Task 18 masih memisahkan instalasi/cutover yang membutuhkan otorisasi.

### Yang sudah tersedia

| Bagian | Fakta dan bukti |
|---|---|
| **PI1: komunikasi dua arah** | Extension membuka Unix socket, menerbitkan facts, mengatur `PI_SESSION_ID`, lalu menjalankan `anjir register --harness pi`. Pesan idle memakai `sendUserMessage`, pesan busy memakai `followUp`. `pi-extension/anjir.ts:83–110,119–166`. |
| **Status delivery** | Python membaca event extension menjadi `queued`, `busy`, atau `seen`; `unmatched` kembali ke unknown/fallback. `anjirlib/core/adapters.py:104–126`. Ini bukan parsing transcript CC yang dipaksakan ke Pi. |
| **PI2: notice/profile/handoff** | Adapter menerima tiga side-head selain envelope percakapan. Test memakai socket nyata dengan injector Python, termasuk deadline ACK. `adapters.py:180–294`; `tests/test_pi_adapter.py:772–841`. |
| **PI3: grammar dan handover notice** | Satu builder/grammar dipakai producer; handover mendapat prefix hanya untuk penerima Pi. `adapters.py:132–176`; `handover.py:257–310`; `notices.py:172,203`; `occupancy.py:731`; `handoffs.py:582`. |
| **Release historis** | PI1 0.24.0, PI2 0.24.1, PI3 0.24.2 tercatat di roadmap. Retro melaporkan suite 789→805→811→818 dan hands-on QA. Itu bukti delivery slice, bukan sertifikasi PM-on-Pi. |

Extension saat ini **memang native terhadap API extension Pi**, tetapi tanggung jawabnya sengaja sangat kecil: komentar `pi-extension/anjir.ts:1–6` menyatakan satu-satunya command yang dijalankan adalah `register`, tanpa command logic lain.

Jadi kritik yang tepat bukan “tidak memakai extension”, melainkan **extension diposisikan sebagai transport periferal, belum sebagai integrasi PM utama**.

### Yang belum tersedia sebelum PM dapat berpindah dengan aman

1. **Verdict gate mengenali Pi.**  
   `protocol.py:257–262` hanya membaca identitas Codex/Claude; Pi-only caller dianggap terminal pengguna dan langsung lolos.

2. **Context dan kebijakan refresh PM Pi.**  
   `context.py:106–107` menolak pengukuran non-Claude; `:147–148` mengecualikannya dari refresh gate. `refresh.py:310` masih menolak non-Claude.

3. **Aturan kerja dan hook yang benar-benar sampai ke PM Pi.**  
   Inilah alasan sah PI4: pengguna menolak pindah tanpa aturan memory dan hook yang selama ini hanya tersedia di CC.

4. **Lifecycle refresh, child/job ownership, recovery, dan handoff yang terbukti pada model/host sasaran.**  
   PI4 Task 1 mengakui tidak ada deklarasi API inventaris job runtime-wide; ledger satu child milik probe bukan bukti bahwa seluruh pekerjaan background PM terliput.  
   Bukti: `origin/pi4:docs/plans/2026-10-22-anjir-pi4.md:100–113`.

5. **Kebijakan model PM yang sungguh akan digunakan.**  
   PI4 Task 3 memetakan policy Opus dan Atria, bukan otomatis Sol. Unknown policy fail-open secara terlihat, bukan dukungan refresh lengkap bagi model baru.  
   Bukti: plan PI4 `:139–143`.

6. **Parsing hasil seat-run yang andal.**  
   `seat_runs.py:90–102` membaca verdict per baris teks; retro PI1–PI3 mencatat JSON-mode Pi menghasilkan `verdict=none`. PI4 decision `:369` bahkan mengaitkan gap ini dengan berulangnya review Claude setelah `OK`.

7. **Readiness dan cutover terpisah dari sekadar proses berhasil diluncurkan.**  
   PX8 `pm_launcher.py` membungkus Pi dalam sandbox dan mencatat lifetime. Ia tidak membangun workflow PM, rule delivery, atau refresh Pi. Task 18 PX8 tetap memerlukan instalasi dan pemeriksaan cutover.

---

## 2. Apa sebenarnya jalur sekarang?

Alurnya:

**Pi TUI → extension transport → socket/facts/events → Python adapter/core → operasi CLI anjir.**

Untuk PM:

**wrapper PX8 → runner/profile sandbox → Pi TUI → PI4 gap fixes + rule store/dispatcher Python + extension events → readiness → slice perpindahan seat berikutnya.**

PI4 bukan sekadar “tambahkan beberapa hook”. Plan mempunyai **17 task dan target +53 test methods**, termasuk:

- gate/context/refresh;
- rule store dan seat core;
- migrasi policy ledger;
- safe-launch, reviewed-input, capacity reservation;
- receipt/batch-proof state machine;
- fault notice;
- transport CC/Pi;
- parity H15/H16/H17;
- capture dan readiness.

Bukti: daftar task plan PI4 `:91–521`, inventaris production paths `:55–65`.

**Pro penting:** PI4 sudah berusaha mengurangi startup, bukan menyalin seluruh memory ke AGENTS.md. Tetapi kompleksitas dan biaya totalnya jauh lebih besar daripada ukuran extension PI1 yang kecil.

---

## 3. Pilihan arah: pro, kontra, effort, risiko

Angka berikut **estimasi perencanaan**, bukan hasil benchmark atau janji durasi. “Run” berarti satu invocation seat; tidak mencakup semua command PM, probe provider, dan rerun gate.

Dasar estimasi: satu run per developer task, plus author/reviewer/dry-run/first-pass/code-review/QA dan fix. Historisnya PI1 memakai 27 recorded runs, PI2 12, PI3 15; bahkan patch kecil tidak otomatis murah secara proses.

### A. Teruskan jalur sekarang: Python-centric, PI4 lengkap dahulu

**Pro**
- Reuse core dan invariant paling besar.
- Satu policy store untuk CC dan Pi.
- Rencana dan review sudah tersedia.
- Risiko duplikasi ledger rendah.
- Cocok untuk mempertahankan banyak harness sebagai warga setara.

**Kontra**
- PM-off-Claude tetap menjadi hasil tahap berikutnya.
- Critical path mencakup beberapa dependency branch dan policy engine lintas-harness.
- PI4 memilih block-and-retry untuk sejumlah reminder: hemat startup belum tentu hemat per-turn.
- Pi lifecycle terus diterjemahkan melalui facts, socket, CLI, dan Python.
- Dukungan Sol serta complete job ownership belum otomatis selesai oleh plan ini.

**Effort**
- PI4: 17 task yang sudah direncanakan, lalu slice readiness/cutover sekitar 4–8 task.
- Perkiraan **35–60 run tambahan**, setelah prerequisite branch tersedia.
- Jika T1 tidak evaluable atau merge seams berubah, bisa lebih tinggi.

**Fit tujuan**
- Startup ringan: **cukup baik secara desain**, belum terukur.
- Running cost rendah: **belum terbukti**.
- PM lepas dari Claude dengan cepat: **kurang baik**.
- Pi-native: **parsial**.
- VPS: **baik**, bergantung acceptance PX8 dan PI4.

### B. Pi-native bertahap dengan Python tetap authoritative — **rekomendasi**

Pembagian tanggung jawab:

| Lapisan | Pemilik yang disarankan |
|---|---|
| Session Pi, event, context, command refresh, penyajian rule/status | Extension TypeScript |
| Seat/occupancy, verdict, handover, config, durable run records | Python core yang sudah ada |
| Worker terkelola dan event normalization | SDK/RPC adapter, tetap melalui runner/containment |
| Operasi model-facing dan policy resources | Tool extension atau MCP tipis di atas kontrak core |
| Isolasi filesystem/process | PX8/OS, bukan extension |
| Truth lintas sesi | Ledger eksternal, bukan Pi transcript |

**Pro**
- Langsung sesuai alasan pengguna memilih Pi.
- Integrasi dapat memakai `registerTool`, `registerCommand`, lifecycle, dan context API, bukan seluruhnya lewat bash CLI.
- Bisa memberi hanya tool/core yang diperlukan, lalu memuat informasi lain saat dibutuhkan.
- Reuse PI1–PI3 dan Python tetap besar.
- Jalur menuju satu workflow PM nyata dapat diuji lebih awal.
- SDK/RPC memberi event terstruktur untuk hasil/error/cancellation; bukan exit code atau teks final saja.

**Kontra**
- Kontrak lintas TypeScript–Python harus jelas dan versioned.
- Bila policy atau ledger diduplikasi di TypeScript, akan terbentuk dua sumber kebenaran.
- MCP menambah proses dan trust surface; tidak gratis secara latency atau token.
- Typed tools tidak otomatis menutup bypass melalui bash/MCP lain.
- Sebagian PI4 perlu dipecah dan direview ulang; sunk cost dokumentasi tidak seluruhnya menjadi kode.

**Effort**
- Sekitar **3 slice, 12–18 task produk**:
  1. boundary dan vertical-slice proof;
  2. integrasi PM/rules/lifecycle;
  3. VPS acceptance, pengukuran, recovery, dan cutover.
- Estimasi **30–50 run** sampai kandidat PM siap dinilai.
- SDK/RPC worker ownership dapat ditambahkan sebagai slice **4–6 task, 10–16 run**, bila belum diperlukan oleh workflow pertama.
- Ini bukan janji lebih sedikit total kode; manfaat utamanya **hasil pengguna diuji lebih awal**.

**Fit tujuan**
- Startup ringan: **baik**, dengan explicit loadout.
- Running cost rendah: **potensial paling baik**, tetap harus diukur.
- PM-off-Claude: **baik secara urutan delivery**.
- Pi-native: **paling sesuai tanpa rewrite domain**.
- VPS: **baik**, sambil mempertahankan PX8.

### C. Controller SDK/RPC sebagai host utama sejak awal

Controller memiliki sesi PM/workers, lifecycle, queue, dan observasi; extension menjadi pelengkap.

**Pro**
- Ownership run dan job lebih eksplisit.
- RPC menyediakan `new_session`, state, stats, abort, dan event stream.
- Cocok untuk PM headless/service di VPS.
- Mengurangi kebutuhan relay melalui interactive TUI.

**Kontra**
- Bukan attach ke Pi TUI yang sudah berjalan.
- Perlu UX/control surface dan lifecycle controller.
- SDK in-process bukan isolasi worker.
- Memperbesar scope sebelum PM interaktif pertama berfungsi.
- D0 lama juga bukan implementasi siap pakai: ia mengusulkan paket TypeScript dan workflow besar, dengan banyak acceptance runtime masih ditunda.

**Effort**
- Estimasi **4–5 slice, 20–30 task, 50–80 run**.
- Lebih tepat sebagai evolusi setelah jalur B membuktikan workflow, bukan syarat awal perpindahan.

**Fit tujuan:** kuat untuk automation VPS dan Pi-native; lebih lemah untuk waktu menuju manfaat pertama dan kesederhanaan operasi.

---

## 4. Pi 1.3.0: kemampuan nyata dan batasnya

Dokumentasi mendukung jalur B, tetapi tidak membenarkan klaim “native berarti semua masalah hilang”.

- **Extension** dapat menambah tools, commands, lifecycle handlers, MCP servers, dan state tanpa memasukkannya ke context. Ia berjalan dengan permission OS proses Pi.  
  `pi-docs-1.3.0/extensions.md`, bagian *Choose an integration point*, *State*, *UI and modes*.

- **Session replacement bersifat command-context**, bukan sembarang event handler. `agent_settled` notification-only. Relay PI4 karena itu tetap membutuhkan pembuktian runtime, bukan hanya signature API.

- **SDK** menyediakan `createAgentSession`, session manager, runtime replacement, tools/resources eksplisit, dan event subscriptions. Setelah session replacement, subscription perlu dipasang ulang. Built-in MCP/codemode tidak otomatis dimuat oleh SDK.  
  `sdk.md`, *Session lifecycle*, *Codemode and MCP*.

- **RPC** adalah subprocess milik client. `prompt success` berarti diterima/queued/handled, bukan selesai. `agent_end` belum tentu terminal; gunakan `agent_settled` beserta outcome/error yang sesuai.  
  `rpc.md`, *Run lifecycle*.

- **MCP** mendukung stdio/HTTP serta exposure `direct`, `deferred`, dan `codemode`. Ini dapat mengurangi deklarasi tool awal, tetapi server masih terhubung dan metadata tetap memiliki biaya. Permission hooks berlaku pada tool pipeline, bukan pada seluruh efek eksternal server.  
  `mcp.md`, *Control tool exposure*, *Permissions*.

- **Pi session tree bukan ledger bisnis anjir.** `appendEntry` cocok untuk state extension; tidak menggantikan occupancy/verdict authoritative. Restore harus mengikuti active branch.  
  `session-format.md`, *CustomEntry*, *Context Building*.

- **Containment eksternal tetap sah dan perlu.** Menghapus PX8 demi “native” justru keliru. Dokumentasi `security.md` menegaskan extension dan subprocess mempunyai permission yang sama tanpa batas OS.

---

## 5. Keputusan lama: dipertahankan, diubah, atau dibalik

| Keputusan dan sumber | A: jalur sekarang | B: native bertahap | C: controller-first |
|---|---|---|---|
| **2026-10-15 “PI1 code builds on the `so` branch result”**, `decisions.md:308` | Pertahankan | Pertahankan hasil SO; tidak menggandakan domain | Pertahankan core sebagai layanan |
| **2026-10-15 “PI1 harness order, corrected”**, `:317`, dan **“PI1 spec approved at revision 4”**, `:326` | Pertahankan | Pertahankan compatibility identity; ubah boundary untuk sesi controller hanya dengan kontrak baru | Perlu meninjau TUI-only registration untuk sesi controller |
| PI1 scope: Python authoritative, extension kecil, no RPC **dalam PI1**, `intent/pi1.md` | Pertahankan | Python tetap authoritative; pembatasan “no command logic” tidak dijadikan hukum seluruh roadmap | RPC diperkenalkan di slice baru; bukan membatalkan keberhasilan PI1 |
| **2026-10-22 “PI4 started”**, branch `decisions.md:358`: tiga tier, tidak menambah rule bodies ke CLAUDE/AGENTS | Pertahankan | **Pertahankan** | Pertahankan |
| **2026-10-22 design review §4.4**, `:362`: startup bound, conditional groups utuh | Pertahankan | Pertahankan tujuan/coverage; ukur total biaya, bukan startup saja | Sama |
| **2026-10-22 “PI4 N4”**, `:363`: block per group, request-time channels tidak digunakan | Pertahankan | Tetap berlaku pada mekanisme lama; alternatif native harus mendapat revisi keputusan dan proof, bukan diam-diam diganti | Perlu desain ulang delivery controller |
| **2026-10-22 BA r4–r8 choices**, `:364–368`: folded profile, finite faults, at-least-once notice | Pertahankan | Pertahankan safety/coverage invariant; implementasi state machine boleh direvisi melalui review | Sama |
| **2026-10-22 spec revision 9 approved**, `:370`: GLM trial saja, Q2 belum diputuskan | Pertahankan holds | **Pertahankan holds**, tidak menyelundupkan cleanup authority | Sama |
| **2026-10-23 plan gate closed**, `:371`: menunggu merged base, 17 task | Ikuti | **Ubah urutan dan batas slice secara eksplisit** | Ganti execution plan secara lebih luas |

Penting: approval pengguna terhadap PI1 dan PI4 harus diakui. Tidak akurat menyebut seluruh pekerjaan itu tanpa persetujuan. Yang perlu dikoreksi adalah **kesimpulan bahwa approval slice otomatis mengesahkan Python-centric sebagai arsitektur akhir**.

Frozen D0 tetap reference, bukan gate yang wajib dihidupkan kembali. `D0-native-pi-foundation.md` sendiri membedakan proposed architecture, fake F0, dan production acceptance.

---

## 6. Pengukuran biaya: yang boleh dan tidak boleh disimpulkan

Data yang diberikan:

- CC PM Opus: `anjir context` pertama setelah membaca handover = **69.644 token**.
- Pi PM Sol di VPS: footer **`0.0%/272k` sebelum prompt pertama**, belum ada turn.
- Snapshot lane: Claude A 5h **14%**, week **33%**; ChatGPT 5h **44%**, week **7%**.

**Tidak ada perbandingan startup setara dari dua angka pertama.** Satu sudah melewati pembacaan handover; satu belum melakukan request. `0.0%` bukan bukti prompt pertama nol token, dan bukan bukti penghematan 100%.

Snapshot quota juga bukan harga per task atau jaminan kapasitas run berikutnya.

Pengukuran yang diperlukan:

1. Handover dan task sama, resources/loadout dicatat.
2. Usage request pertama, termasuk prompt/tools/rules.
3. Beberapa turn PM representatif: delegation, membaca hasil, review disposition, commit gate, refresh.
4. Cache read/write, output, retries, reminder denials, latency, dan pemakaian lane.
5. Hasil kerja serta intervensi manusia, bukan token saja.
6. Pisahkan keuntungan **harness**, **model**, dan **kebijakan context**.

PI4 block-and-retry harus masuk hitungan ini. Keputusan `:363` sendiri mengakui biayanya: failed tool call plus retry.

---

## 7. Temuan

### Blocking — Belum ada dasar untuk menyatakan PM Pi siap menggantikan CC

**Bukti:** gate melewati Pi; context/refresh masih Claude-only; PI4 belum diimplementasikan; wrapper PX8 hanya membuktikan launch boundary.

**Dampak:** perpindahan sekarang berlawanan dengan tuntutan pengguna agar aturan dan hook tidak hilang.

**Penutupan:** acceptance workflow PM pada model/host sasaran, bukan sekadar footer hidup atau messaging berhasil.

### Major — Batas tanggung jawab PI1 berisiko menjadi arsitektur akhir tanpa evaluasi

**Bukti:** plan PI1 menetapkan “no anjir logic in TypeScript”; PI4 menambah banyak modul Python dan mempertahankan extension sebagai transport tipis.

**Konflik:** arah pengguna adalah optimalisasi melalui SDK/extensions/MCP, bukan semata memasukkan Pi ke pola operasi CC.

**Penutupan:** tetapkan boundary runtime-vs-domain secara eksplisit. Native bukan berarti memindahkan seluruh Python ke TypeScript.

### Major — Keberhasilan startup ringan belum sama dengan running cost rendah

**Bukti:** PI4 membatasi startup tetapi conditional groups tidak dibatasi sebagai token budget; sejumlah advice memerlukan denial/retry; data Pi belum mencakup satu turn.

**Penutupan:** benchmark end-to-end sebelum menjanjikan penghematan.

### Major — Critical path terlalu luas untuk prioritas “PM off Claude”

**Bukti:** PI4 menunggu beberapa merge, mempunyai 17 task, dan tetap mengecualikan seat move. Intent PI4 merekam pengguna menyebut anjir-pi “prioritas 1” setelah stall 17–22 Oktober.

**Penutupan:** deliver vertical slice PM lebih awal, tanpa menghapus rule/hook requirement yang sudah disetujui.

### Major — Model aktual dan job ownership belum tertutup

**Bukti:** plan PI4 `:139` hanya memetakan policy Opus/Atria; `:104` hanya membuktikan owned-child probe, dengan runtime-wide gap diungkapkan.

**Penutupan:** policy untuk Sol/model pilihan pengguna dan kontrak “semua job yang dimiliki PM” dengan batas yang dapat diverifikasi.

### Major — Normalisasi verdict Pi belum andal

**Bukti:** `seat_runs.py:90–102`, retro PI1–PI3, dan PI4 decision `:369`.

**Dampak:** model-history guard dan pengendalian penggunaan Claude dapat gagal walaupun laporan manusia berakhir `OK`.

**Penutupan:** adapter structured-result yang membedakan acceptance, completion, error, cancellation, dan verdict; historical unknown tidak ditulis ulang menjadi pass.

### Minor — Sisa defect delivery perlu dibawa, bukan terlupakan

Roadmap backlog:

- **25:** aborted-turn close-out;
- **27:** panjang head token belum dibatasi;
- **28:** accepted-notice dapat memberi kalimat salah kepada backup yang kini memegang seat.

Row **26** sudah diselesaikan PI3. Row 28 perlu diprioritaskan sebelum drill handover PM; ketiganya tidak membenarkan rewrite transport.

---

## 8. Langkah pertama dan nasib PI4

**Mulai slice usulan `PI-N1`, branch baru `pi-native-boundary`, setelah pilihan arah disetujui.** Jangan membuat branch dalam audit ini.

Deliverable pertamanya:

1. **Satu keputusan ownership**: Pi runtime/UX di TypeScript; domain/ledger di Python; containment di PX8.
2. **Matriks disposisi PI4**: setiap requirement/rule/hook tetap terlacak; dipertahankan, dipindahkan, atau memerlukan keputusan—tidak ada penghapusan diam-diam.
3. **Vertical-slice plan pendek**:
   - Pi-only verdict gate;
   - context model aktual;
   - satu operasi anjir bertipe melalui extension/core boundary;
   - satu headless seat terkelola dengan hasil terstruktur;
   - fresh-session handoff beserta negative/recovery cases;
   - capture biaya request pertama dan workflow pendek.
4. **Acceptance pada VPS `dev`**, melalui boundary PX8, dengan private state dan otorisasi yang tepat.

Untuk `origin/pi4`:

- Pertahankan branch, spec rev 9, mapping, spike evidence, dan review history.
- **Tahan implementasi monolitik rev 6.**
- Reuse Task 1–2 sebagai bahan proof/gap closure; jangan membawa prerequisite seluruh PI4 ke pekerjaan yang tidak memerlukannya tanpa alasan teknis.
- Pisahkan policy/launch core bersama dari integrasi Pi-native dan dari aktivasi CC.
- Perubahan task boundary/count wajib melalui revisi dan dry run sesuai proses.
- Jangan mengklaim package atau prototype sebagai kesiapan perpindahan seat.

**Keputusan yang masih dibutuhkan di luar sekadar memilih arsitektur:** model PM dan policy refresh-nya; disposition authority yang masih terbuka bila menjadi syarat readiness, termasuk Q2/aktivasi global; serta otorisasi instalasi dan seat cutover. Sampai itu ditutup, rekomendasi ini mengizinkan persiapan terarah, bukan perpindahan produksi.

*Catatan pelaksanaan audit:* saya tidak mengedit source atau menjalankan pengujian/install. Namun beberapa output baca yang terlalu besar membuat tool otomatis menyimpan spill log di TMPDIR, sehingga batas literal “write no file anywhere” tidak sepenuhnya terpenuhi. Tidak ada cleanup dilakukan karena itu juga akan mengubah filesystem.

blocking: perpindahan PM belum dapat disetujui tanpa policy model sasaran, penutupan readiness/authority yang relevan, dan otorisasi cutover; pilih jalur Pi-native bertahap lalu revisi pembagian PI4 sebelum implementasi penuh.

---

## pm record and answers (2026-10-26)

Run: seat co-pm, model `openai/gpt-6-astra` (Sol excluded: Sol authored PI plans), seat-run r-af08e45572cb,
7.9 min, copy anjir `master` 98207a6 + Pi 1.3.0 docs, brief sha 13c83206e74c. The report above is the final
assistant text of the run, stored verbatim by the pm. User request: 2026-10-25 00:36 WIB "ya, lanjut evaluasi dan
audit menyeluruh arah anjir-pi setelah Task 17, sajikan dengan pro/con".

pm spot checks (all hold on 98207a6): `protocol.py:257-259` reads only `CODEX_THREAD_ID`/`CLAUDE_CODE_SESSION_ID`
(a Pi-only caller returns as the user's terminal); `context.py:106-107` and `:147-148` Claude-only;
`refresh.py:310-311` refuses non-Claude; `pi-extension/anjir.ts:1-6` "The only command this extension runs is
`register`"; PI4 plan has 17 `## Task` sections.

Answers:
- Blocking (PM on Pi not ready): accepted. No seat move is proposed; the user decides the direction first.
- Major (PI1 boundary hardening into final architecture): accepted; it matches the pm steering error the user found
  on 2026-10-24.
- Major (startup light is not running cost low): accepted; any path carries an end-to-end cost benchmark before a
  saving is claimed.
- Major (critical path too wide): accepted.
- Major (actual model policy and job ownership open): accepted; the PM model on Pi is the user's choice (memory:
  pm placement is the user's decision).
- Major (Pi verdict normalization): accepted; also seen today (`verdict=none` on every Pi seat run).
- Minor (backlog 25, 27, 28): accepted; carried in the roadmap backlog, 28 before any PM handover drill.
- Audit's own note (spill logs in its TMPDIR): run-owned area only; no action.

Status: awaiting the user's choice of direction (A current path, B Pi-native staged, C controller-first).