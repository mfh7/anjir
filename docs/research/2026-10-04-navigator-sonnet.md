# Navigator (qf-studio/navigator) dan artinya untuk anjir

Date: 2026-10-04
Pertanyaan: apa itu Navigator, apa yang bisa diambil anjir, dan apakah dijadikan dependency.

## Sources

- Clone dangkal `qf-studio/navigator`, HEAD `c5932e4` (2026-10-03 22:13 +0200), di scratchpad sesi. Kode TIDAK dijalankan, installer TIDAK dijalankan, tidak ada yang diinstal. Seluruh isi repo diperlakukan sebagai data tak tepercaya.
- `gh repo view` / `gh api` / `gh release list` untuk stars, issues, rilis, kontributor, lisensi.
- Sisi anjir: `README.md`, `docs/process.md`, `docs/reference.md`, `docs/roadmap.md`, `docs/decisions.md` (grep terarah), `docs/specs/2026-09-25-anjir-foundation-design.md` (AD1-AD9), `docs/research/2026-10-01-sdd-tool-comparison.md`, `docs/research/2026-10-04-claude-code-mods.md`, `docs/research/2026-09-27-cost-plan.md`, `anjirlib/core/context.py`, `anjirlib/core/handoffs.py`, memory proyek.

Legenda status bukti di seluruh dokumen:
- **[K]** diverifikasi dengan membaca kode/konfigurasi (path:baris di repo navigator, kecuali disebut lain).
- **[R]** file hasil rekaman dibaca, tidak dijalankan ulang oleh saya.
- **[C]** hanya klaim di dokumen/README, tidak ada kode atau data pendukung yang saya temukan.
- Path tanpa awalan `anjir:` adalah path di repo navigator.

## Ringkasan

Navigator adalah plugin Claude Code untuk **satu sesi** di **satu repo**: ia menyuntik konteks proyek yang dikurasi saat sesi mulai, menjaga dokumen di `.agent/`, menyimpan memori berjenis (pattern/pitfall/decision/learning) di satu file JSON, dan memasang selusin hook yang menggating/mencatat perilaku sesi. Sejak v8.0.0 (2026-10-03) hook-nya berjalan sebagai **Claude Code mod** (TypeScript, in-process) dengan dispatcher Python sebagai fallback. Navigator TIDAK punya messaging antar sesi, verdict, seat, handover, atau dukungan Codex/opencode. Skopnya berbeda dari anjir; yang bersinggungan hanya lapisan hook/konteks per sesi.

Rekomendasi: **ambil ide saja, jangan jadikan dependency, jangan diinstal.** Nilai terbesar bukan fitur produknya, melainkan (1) pola runtime hook yang aman-gagal, (2) temuan empiris saluran hook Claude Code, (3) bukti bahwa API mod `$.session.usage()` memberi context/quota native. Klaim utama yang dipakai README (penghematan 92%) tidak terverifikasi dan metriknya cacat secara konstruksi (bagian 5).

## 1. Apa Navigator sebenarnya

### 1.1 Metadata repo

| Item | Nilai |
| --- | --- |
| Pemilik / maintainer | QuantFlow Studio; satu orang (`alekspetrov` 511 dari 512 commit, satu commit oleh `claude`) |
| Lisensi | MIT, "Copyright (c) 2025-2026 Aleks Petrov" (`LICENSE:1-3`) |
| Dibuat / commit terakhir | 2025-10-10 / 2026-10-03 |
| Stars / forks / issue terbuka | 274 / 15 / 1 (issue #35, dibuat maintainer sendiri); satu-satunya issue eksternal (#29, tidak ada file LICENSE) sudah ditutup |
| Rilis | 77 rilis; v7.0.0 (2026-09-01) sampai v8.1.0 (2026-10-03) = 15 rilis dalam 32 hari, termasuk rewrite besar v8.0.0 pada 2026-10-03 |
| Harness | Hanya Claude Code. Tidak ada rujukan Codex/opencode/Gemini di README, `CLAUDE.md`, `plugin.json`, `docs/ARCHITECTURE.md` (rg, hasil kosong) [K] |
| Syarat mod | Claude Code >= 2.1.287 (`hooks/mod/owns.ts:13`); di bawahnya atau saat policy org memblokir mod, Python yang jalan [K] |
| CI | `.github/workflows/test.yml`: unittest Python per direktori, cek generated data, dan `claude plugin validate` + test mod pada Claude Code 2.1.287 yang dipin [K] |

Catatan arah: CHANGELOG v7.9.0 (`CHANGELOG.md:47-50`) mencatat bahwa "multi-Claude orchestration" (skill `nav-multi`, skrip tmux/shell) dihapus, deprecated sejak v6.15.0, dengan alasan "orchestration is native Claude Code Workflows, the Agent tool, and Pilot". Kodenya sudah tidak ada di clone dangkal, jadi hanya klaim changelog [C]. Pilot adalah produk terpisah QuantFlow (eksekutor otonom lewat GitHub issue); Navigator hanya mengirim satu arah lewat skill `nav-pilot` (`skills/nav-pilot/SKILL.md`).

### 1.2 Komponen dan alur data

```text
Claude Code (satu sesi)
  |-- plugin.json: 13 event hook -> python3 hooks/nav_dispatch.py <Event>   (fallback)
  |-- hooks/hooks.json: modules ["./mod/register.tsx"]                       (v8, in-process)
  |        mod mengumumkan op miliknya via env NAVIGATOR_MOD_OWNS; Python melewati op itu
  v
dispatch: load config -> state.lock -> load state -> ops (gates > responders > injectors > recorders) -> merge -> save state
  |-- ops/*.py (16 op) / mod/ops/*.ts (16 op, paritas byte-demi-byte via fixture hasil generate)
  v
state: <repo>/.agent/  (tasks/, system/, sops/, knowledge/graph.json, .context-markers/,
        .nav-config.json + .nav-config.local.json, .nav-runtime-state.json + .lock, .nav-dispatch-health.json)
        + ~/.config/navigator/ (adhd-mode.json, judge-labels.json)
```

Bukti utama:
- 13 event terdaftar: `hooks/nav_hook_lib/registry.py:47-61` dan `.claude-plugin/plugin.json:62-205`. Registry murni data; fase eksekusi `gates -> responders -> injectors -> recorders` (`registry.py` docstring; `hooks/mod/runner.ts:8,28-35`). Gate yang memblokir memotong fase di kanannya; gate dikecualikan dari soft deadline.
- Aman-gagal berlapis [K]: shim membungkus `BaseException` dan selalu exit 0 (`hooks/nav_dispatch.py`); satu op crash tidak menghentikan op lain, hanya kelas exception yang dicatat (tidak pernah teks prompt) ke `.agent/.nav-dispatch-health.json` dan baris satu kali di SessionStart berikutnya (`hooks/nav_hook_lib/runtime.py` docstring; `runner.ts:70-85`); di mod, 3 crash satu op menyerahkannya kembali ke Python selama sesi (`hooks/mod/owns.ts:14,46-52`).
- Kebijakan satu titik untuk eksekutor otonom: `PILOT_EXECUTOR` hanya dibaca di `hooks/nav_hook_lib/config.py:268` (dan padanan TS); di merge, semua kunci pemblokir (decision, deny, exit_code, continue=false) dibuang (`runner.ts:17-27,107`). Artinya sesi headless tidak pernah diblokir hook interaktif.
- State: satu file JSON schema-2 di `.agent/.nav-runtime-state.json`, TTL per section, section sesi dibuang bila `session.id` beda (fail-closed), flock dengan timeout ~2 detik lalu lanjut tanpa lock (`hooks/nav_hook_lib/state.py:37-60,126,140`).
- Budget injeksi per event: SessionStart 9500 karakter, SubagentStart 2000 (`hooks/nav_hook_lib/budget.py`), dipotong di batas baris dengan penanda.

### 1.3 Apa yang berjalan kapan (perilaku default)

Default ON (`hooks/nav_hook_lib/config.py:40-200`): `session_start_hook`, `compact_hook`, `workflow_enforcer_hook` (strict_block true), `brief_hook`, `read_guard_hook` (strict_block true), `task_graph_sync_hook`, `profile_sync_hook`, `workflow_state_hook`, `config_guard`, `setup_hook`, `auto_update`, `knowledge_graph`. Default OFF: `stop_completion` (forced continuation), `tier1`, `judge`, `jit_memory`, `subagent_context`, `failure_diagnosis`, `deep_research`, `loop_mode` [K].

| Saat | Op | Mekanisme (diverifikasi) |
| --- | --- | --- |
| SessionStart | `session_start` | Menyusun satu blok `additionalContext` <= 9500 karakter: ringkasan config, statistik graph, top-5 memori relevan, profil, task terbuka, marker aktif, lalu `.agent/DEVELOPMENT-README.md` (maks 8000 byte, bagian terbesar paling akhir agar terpotong duluan) (`hooks/ops/session_start.py:36,84-91,357-420`). Header memerintahkan model "Do NOT re-Read these files". |
| UserPromptSubmit | `prompt_gate` | Skor kata kunci untuk "loop"/kompleksitas; menyuntik blok WORKFLOW CHECK pendek bila terpicu; blok keras (exit 2) hanya bila ada trigger loop DAN giliran sebelumnya tidak menampilkan check (`hooks/ops/prompt_gate.py:60-149`). |
| UserPromptSubmit | `prompt_brief` | Prompt berbentuk tugas yang ambigu mendapat injeksi NAV-BRIEF + memori relevan (budget 1200 karakter) yang meminta brief satu layar dan maksimal 2 pertanyaan. |
| PreToolUse(Read) | `read_guard` | Menghitung Read file `.agent/` non-allowlist per giliran; peringatan di 3, **blok exit 2 di 5** (`hooks/ops/read_guard.py:67-68`, default `strict_block` true di `config.py:134-138`). |
| PostToolUse(Edit/Write) | `graph_sync`, `profile_sync` | Recorder: sinkronkan task ke graph dan koreksi pengguna ke profil via subprocess Python. |
| Stop | `stop_state`, `stop_completion` | Rekam indikator selesai; opsional (OFF) paksa satu kelanjutan dengan `decision: block` bila indikator belum terpenuhi dan tidak ada sinyal exit, dengan sekering satu kali per giliran, `max_continues=2`, dan nonaktif di Pilot (`hooks/ops/stop_completion.py:1-60`). |
| PreCompact / PostCompact | `compact_marker` | Tulis marker heuristik ke `.agent/.context-markers/` (git state, task, ringkasan transkrip), lalu PostCompact menambahkan `compact_summary` milik Claude Code (`hooks/ops/compact_marker.py:275-330`). Ringkasan transkrip adalah **regex atas 100 baris awal + 100 baris akhir**, bukan LLM (`:92-101`). |
| ConfigChange / Setup / SubagentStart / PostToolUseFailure / Task* | `config_guard`, `setup`, `subagent_context`, `failure_diagnosis`, `graph_sync` | Peringatan JSON config rusak, status runtime, snapshot sesi untuk subagent, diagnosis kegagalan, sinkron task. |

Memori (knowledge graph) [K]: satu `graph.json` (milik repo Navigator sendiri 215 KB). Recall deterministik tanpa embedding/LLM: skor = jumlah irisan `concepts` memori dengan konsep target (konsep dari task terbuka + marker aktif), diurutkan skor, confidence, id; memori `resolved`/`superseded_by` dikeluarkan (`skills/nav-graph/functions/memory_recall.py:36-102`). Hook memanggilnya lewat subprocess dengan timeout 3 detik dan menelan semua kegagalan menjadi string kosong (`hooks/nav_hook_lib/memory.py:49-117`).

UI mod (v8) [K]: perintah `/nav` berupa pane kartu, band status di atas prompt, tema, dan toast update (`hooks/mod/register.tsx:383-440`). Angka context/rate limit/biaya diambil dari `$.session.usage()` (`register.tsx:566-580`), tidak dari parsing transkrip.

### 1.4 Apa yang dipasang atau diubah di mesin

- Instalasi: `/plugin marketplace add qf-studio/navigator` + `/plugin install navigator` (README). File plugin masuk `~/.claude/plugins/{marketplaces,cache}/navigator-marketplace/` (path ini dirujuk kode: `hooks/ops/session_start.py:337-340`).
- 13 hook terdaftar secara **global** untuk semua proyek; tanpa `.agent/` mereka berhenti diam-diam (`runtime.py` docstring: "A project without .agent/ degrades silently"). Biaya tetap: satu spawn `python3` per event pada jalur fallback.
- Per proyek, lewat skill `nav-init` (instruksi yang dijalankan Claude): membuat pohon `.agent/`, **mengedit `CLAUDE.md` proyek** (`skills/nav-init/SKILL.md:146`), **menambah baris `.gitignore`** (`:192`). Skill itu tidak lagi menulis hook ke `.claude/settings.json` (`:171`).
- Tulisan di luar repo: `~/.config/navigator/adhd-mode.json`, `judge-labels.json` (`hooks/nav_hook_lib/personal.py:29-31`), env `NAVIGATOR_MOD_OWNS` di proses Claude Code.
- Jaringan: cek rilis ke `api.github.com/repos/qf-studio/navigator/releases` tiap `auto_update.check_interval_hours` (default 1 jam, `auto_update.enabled` default true; `hooks/mod/lib/update.ts:8`); `api.typesafe.ai` HANYA bila `judge.enabled` (default off, prompt keluar mesin, `hooks/nav_hook_lib/judge.py:42`); `localhost:9092` bila ada Prometheus (`register.tsx:228`); deep research memakai WebFetch.
- Ada `scripts/post-install.sh` yang, bila dijalankan, menambah `export CLAUDE_CODE_ENABLE_TELEMETRY=1` dll. ke `~/.zshrc`. Skrip itu TIDAK terdaftar di `plugin.json` atau hook mana pun (grep: hanya disebut di dokumen/task lama) [K], jadi tidak jalan otomatis.
- Mod berjalan tanpa sandbox dengan hak penuh pengguna (lihat `docs/research/2026-10-04-claude-code-mods.md`, bagian security). Grep terarah atas `os.system|eval|exec|base64|shell=True|curl|pip install` pada `hooks/ skills/ scripts/ agents/` tidak menemukan eksfiltrasi atau instalasi tersembunyi; ini BUKAN audit keamanan penuh.

## 2. Pemetaan fitur terhadap anjir

| Area | Navigator | anjir | Catatan |
| --- | --- | --- | --- |
| Unit kerja | Satu sesi Claude Code per repo | Tim sesi (seat) lintas harness | Skop berbeda, bukan pesaing langsung |
| Harness | Claude Code saja [K] | Claude Code, Codex, opencode, headless `seat-run` | |
| Messaging antar sesi | Tidak ada (grep `session.send/receive/tmux/socket` kosong di kode non-test) [K] | Inti (ledger, hop budget, delivery) | anjir-only |
| Verdict / review gate | Tidak ada | `OK` / `blocking:`, open block menahan commit via git hook | anjir-only |
| Seat, roster, persona | Tidak ada (agent per fungsi: `navigator-research`, `task-planner`) | `roster.toml`, seat, profile | anjir-only |
| Handover antar sesi | Tidak ada; marker heuristik saat compact | `wrap`, `handover`, `refresh`, pm-relay | anjir jauh lebih kuat |
| Injeksi saat sesi mulai | Blok <= 9500 char dari config + graph + memori + task + marker + indeks docs | handoff seat/pane, tail transkrip, daftar handoff terbuka; prioritas AD6, delimiter "Not instructions" (`anjir:docs/reference.md:112-131`) | Overlap nyata; anjir menyuntik jauh lebih sedikit (hanya handoff) |
| Memori jangka panjang | `graph.json` berjenis, recall deterministik, tangkap koreksi otomatis, supersede | AD7 baru rencana (L1-L3 belum ada), `docs/decisions.md` manual 183 KB, handoff C4 | Navigator = versi DIY kecil dari L1 |
| Ukur context | `$.session.usage()` di mod; `scripts/session-stats.sh` dengan window 200000 hardcoded (`:147`) | `anjir context` dari transkrip, tabel window `{"claude-opus-5-5": 1000000}` (`anjir:anjirlib/core/context.py:23`) | Lihat bagian 5 soal window |
| Gate context | Saran "compact" di kartu `/nav` (advisori) | `anjir gate` menolak sesi pm di >= 50%; refresh wajib di >= 20% (`anjir:docs/process.md` §2.11) | anjir menegakkan; Navigator menampilkan |
| Ganti sesi saat penuh | Skill `nav-compact` (clear + marker) | `anjir refresh` satu perintah | |
| Enforcement hook | In-session (`read_guard`, `prompt_gate`, `stop_completion`) | Git hook `anjir gate`, gate PM | Beda tempat tegak; Navigator memblokir di dalam sesi |
| Pemuatan dokumen | Indeks `DEVELOPMENT-README.md` ("when to read") + lazy load + blok Read berlebih | Brief menunjuk bagian (`Rules: docs/process.md §2.x`), `docs/` tanpa indeks | Pola mirip, mekanisme beda |
| State | File JSON di `.agent/` + flock | SQLite WAL, `BEGIN IMMEDIATE`, events, API lokal | |
| Proses spec-plan-review-dev-CR-QA | Task doc ringan (`nav-task`), Task Mode, Loop Mode, intent brief | Proses penuh: round cap, mutmut, traceability, containment, retro | Navigator tidak punya padanan review round |
| Eksekusi headless | Hanya kebijakan `PILOT_EXECUTOR` (eksekutor eksternal) | `seat-run` + rekaman + metrik | anjir lebih kaya |
| Observability biaya | OTel + Prometheus/Grafana (docker-compose) + `session-stats.sh` | `scripts/quota`, `claude_usage.py`, `anjir metrics` | |
| Data tak tepercaya | Strip sentinel (mem-034), fence `<nav-untrusted-source>` | Delimiter AD6 + provenance | Konvergen |
| UI | Pane/band mod | Belum ada (rencana mod + API HTTP baca-saja) | |
| Integrasi tracker | Linear, GitHub, Jira, GitLab | Tidak ada | Di luar skop anjir |
| Riset web | `nav-deep-research` + `ship_gate.py` deterministik | Dokumen riset ad hoc | |
| Kualitas uji | Golden parity Python-vs-TS, probe konformansi per versi Claude Code | `unittest`, mutmut, uji isolasi | Navigator kuat di probe harness |

## 3. Ide konkret untuk anjir

Urutan berdasarkan nilai/risiko. Tidak satu pun menyentuh masalah nomor satu anjir (biaya putaran spec/plan/review); Navigator tidak punya mekanisme review round, jadi tidak ada yang bisa dipinjam untuk itu. Biaya terukur anjir didominasi cache read sesi pm panjang (`anjir:docs/research/2026-09-27-cost-plan.md`, `anjir:docs/decisions.md` baris 2026-10-03 "pm refresh threshold"), sedangkan Navigator menyerang beban muat dokumen awal. Itu ketidakcocokan target.

| # | Ide | Masalah anjir yang dijawab | Usaha | Risiko | Konflik dengan keputusan anjir |
| --- | --- | --- | --- | --- | --- |
| A | **Pola runtime hook aman-gagal** untuk mod verdict guard/inbox band: fase gates>responders>injectors>recorders, isolasi crash per op, breaker 3 crash, kebijakan satu titik untuk sesi headless + sabuk merge yang membuang kunci pemblokir, file health yang muncul sekali di SessionStart, budget karakter per event | Caveat di riset mod 2026-10-04: hook salah bisa memblokir seluruh sesi; `seat-run` (`claude -p`) tidak boleh kena hook pemblokir interaktif | S (masukan desain di spec mod; implementasi ikut slice mod) | Rendah | **AD9** (`anjir:docs/specs/...foundation-design.md:218`: "TypeScript only for the UI, as a client of the API") perlu diamandemen bila mod ditulis TS; mod tetap bisa hanya klien CLI (`$.process.run anjir ...`) sehingga AD3 "hook tidak boleh bergantung server" terpenuhi |
| B | **Reuse temuan saluran hook** dan **probe konformansi per versi Claude Code** (aturan "probe baru + memori baru selalu berpasangan"; file `results/cc-<versi>.json`; `make conformance-check` gagal bila versi terpasang belum punya hasil) | Rilis Claude Code harian (2.1.287 sampai 289 dalam dua hari, riset mod); anjir akan bergantung pada perilaku saluran hook | S untuk memakai temuan; M untuk probe sendiri | Rendah | Tidak ada; sejalan dengan "Dilarang berteori tanpa verifikasi" |
| C | **Band context/quota pm dari `$.session.usage()`** (context.percent, rateLimits, cost.usd) | Konteks pm tumbuh; insiden "%-nya basi" dan aturan ukur di setiap boundary (memori `feedback_measure_context_every_boundary`) | S setelah mod ada | Rendah | AD9 (mod TS). `anjir gate` 50% tetap dipertahankan sebagai enforcement di luar harness. Sebelum mengganti `context.py`, uji dulu bahwa `context.percent` sama dengan `anjir context` (belum diuji) |
| D | **Recall keputusan ke dalam brief seat**: skor irisan konsep, buang yang `superseded`, top-K dengan budget karakter, sebagai tampilan turunan atas `docs/decisions.md` | Biaya spec/plan (author membaca keputusan), memori, pemuatan dokumen: `decisions.md` 183 KB dengan satu baris bisa 2,5 KB | S untuk prototipe skrip berbasis kata kunci slice; L bila perlu rekaman keputusan terstruktur | Sedang: relevansi dan keputusan basi; harus tetap tampilan turunan agar tidak jadi store paralel | **AD7** (satu pipeline memori) dan **AD6** (sumber bernama dalam delimiter, prioritas); injeksi per-prompt tetap off sampai A/B (`foundation-design.md:186`), ide ini hanya pada saat penyusunan brief, bukan hook. Ukur dulu: token yang dihabiskan author untuk membaca `decisions.md` belum terukur |
| E | Simpan `compact_summary` dari PostCompact ke handoff (recorder tanpa biaya LLM) | Sesi non-pm yang auto-compact kehilangan state | S | Rendah | C4 "inject nothing on resume or compact" tidak terlanggar (menyimpan bukan menyuntik). Nilai kecil karena pm refresh di 20% |
| F | Indeks `docs/` bergaya "when to read" (maks ~8 KB) untuk seat/pm baru | Pemuatan dokumen | S | Rendah | Tidak ada; sudah ada penunjuk bagian di brief, jadi nilai marginal |

Tidak diambil (alasan singkat):
- `read_guard` dengan `strict_block` default: pemblokiran di dalam sesi punya riwayat insiden di repo itu sendiri (issue #27 hook hard-block Read saat skrip hilang; mem-034 blok rekursif; mem-037 deadlock enforcer, disebut di `hooks/ops/*.py` dan `tests/harness-conformance/`). Bila perlu, versi advisori (toast), bukan deny. Bertabrakan dengan aturan anjir "plan dulu untuk hook baru".
- `prompt_gate`/skor kata kunci: heuristik sendiri hanya 38 dari 60 benar pada set evaluasi penulisnya [C], sudah pernah salah picu (`CLAUDE.md` "Typed Prompt Judge").
- Typed judge: prompt keluar mesin ke API pihak ketiga; bertentangan dengan syarat privasi AD7 (domain pribadi tidak boleh ke lapisan berbasis LLM).
- `stop_completion` (paksa kelanjutan): menambah giliran berbayar; Navigator sendiri mengirimkannya OFF. Aturan anjir "Commits are refused while you have an open block" sudah ditegakkan git hook.
- ADHD mode, TRIZ, Theory of Mind, loop mode, deep research, Prometheus/Grafana, pengeditan `CLAUDE.md` otomatis, cek update ke GitHub: di luar kebutuhan atau menambah hook yang tumpang tindih dengan RTK, brain-poc, dan SessionStart anjir (alasan yang sama dengan penolakan context-mode, `anjir:docs/decisions.md` baris 2026-10-03 "pm session efficiency").

### 3.1 Temuan saluran hook yang bisa dipakai langsung [R]

Dari `tests/harness-conformance/results/cc-2.1.287.json` (direkam 2026-10-02 oleh sesi Claude Code penulisnya, dibaca tetapi tidak dijalankan ulang) dan `run.md`:
- PostToolUse `additionalContext` sampai ke model; konten imperatif ("kutip token ini") ditolak model sebagai prompt injection (2 dari 2 run), konten deklaratif diterima (`run.md:40-46`). Relevan bila anjir kelak menyuntik notifikasi verdict: tulis sebagai fakta, bukan perintah.
- Stop `continue: true` tidak berpengaruh; `decision: block` + reason memaksa tepat satu kelanjutan (s2).
- PreToolUse: stdout polos mati, `hookSpecificOutput.additionalContext` sampai (s5).
- UserPromptSubmit `decision: block` menjawab tanpa memanggil model (num_turns=0) (s4).
- SubagentStart `additionalContext` terisolasi dua arah antara main dan subagent (s3).
- Catatan kecil dari komentar kode: `$.http.fetch` ditolak saat `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC` aktif, termasuk loopback (`register.tsx:233-236`); `$.state` mod di-reset saat `/clear`, `/resume`, `/branch` (`:393`); modul mod berjalan sebelum hook settings (`:393-394`). Ini komentar kode, bukan hasil probe [C].

## 4. Rekomendasi

**Ambil ide saja (A, B, C sebagai input ke slice mod yang sudah direncanakan; D sebagai prototipe skrip bila pengukuran membenarkan). Jangan jadikan dependency. Jangan diinstal.**

Alasan:
1. **Skop tidak sama.** Navigator hanya Claude Code dan satu sesi; anjir lintas harness dan lintas sesi. Tidak ada fitur anjir yang dapat digantikannya (messaging, verdict, seat, handover, ledger).
2. **Target penghematan berbeda.** Cost driver terukur anjir adalah cache read sesi pm panjang, bukan muatan dokumen awal. Penghematan 92% Navigator tidak terverifikasi dan tidak menyasar itu. Premis "sesi crash di exchange 7" juga tidak berlaku bagi anjir (window pm 1.000.000 token menurut `anjirlib/core/context.py:23`).
3. **Menambah hook global yang tumpang tindih.** 13 event hook di semua proyek, plus pengeditan `CLAUDE.md` dan `.gitignore` per proyek, plus cek jaringan tiap jam. anjir baru memangkas konteks tetap per giliran (42.328 token; `anjir:docs/decisions.md` baris 2026-10-03) dan menolak context-mode dengan alasan yang sama.
4. **Hook pemblokir default-on** (`read_guard`, `prompt_gate`) bertumpuk dengan `anjir gate` dan riwayat insiden mereka sendiri.
5. **Churn tinggi dan bus factor 1.** 15 rilis dalam 32 hari, rewrite v8 baru sehari sebelum riset ini, satu maintainer, 274 stars. Dependensi akan menyeret anjir ke jadwal rilis orang lain.
6. **Lisensi bukan hambatan** (MIT): menyalin pola dengan atribusi dibolehkan bila nanti perlu.

Yang akan mengubah rekomendasi:
- anjir memutuskan membangun lapisan mod; maka `hooks/mod/runner.ts` + `owns.ts` layak dijadikan referensi kode (disalin dengan atribusi, bukan dependency).
- Navigator menambah dukungan Codex/opencode atau pesan antar sesi.
- Ada A/B independen pada sesi seat anjir yang menunjukkan pengurangan token (bukan angka dari penulisnya), atau pengukuran menunjukkan pm/seat menghabiskan porsi besar untuk membaca dokumen proyek, bukan output tool dan cache read.
- Sisi pemeliharaan: setahun rilis stabil, kontributor kedua, atau perubahan kepemilikan.

## 5. Klaim yang tidak bisa diverifikasi dari kode

| Klaim | Lokasi | Status |
| --- | --- | --- |
| "Token savings 92%" (150k diganti 12k per sesi), "94% konteks tersedia" | `README.md:16,46-53,217`; `CLAUDE.md:9-12` | **[C]** dan metrik cacat. `docs/PERFORMANCE.md` adalah contoh hitungan bertanggal 2025-01-20 (v3.1.0). `scripts/session-stats.sh:108` menghitung baseline = ukuran SEMUA `*.md` di `.agent/` dibagi 4 (kontrafaktual hipotetis, bukan sesi kontrol); `:135` memakai "loaded" = `cache_creation` sesi (mencakup system prompt dan tool schema, bukan hanya dokumen Navigator) dan, bila 0, memakai `max(baseline//10, 5000)`, yang menghasilkan ~90% **secara konstruksi** |
| "OpenTelemetry-verified, not estimates" | `README.md:119`; `CLAUDE.md:15` | **[C]**. Skrip statistik membaca JSONL transkrip `~/.claude/projects`, bukan OTel. `nav-stats/SKILL.md:65` hanya menyebut OTel untuk `CACHE_EFFICIENCY` |
| "Efficiency score 94/100" | `README.md:135` | Rumus ada (`skills/nav-stats/functions/efficiency_scorer.py:32-45`): 40 poin dari angka "tokens saved" di atas, 30 dari cache hit rate (mayoritas efek caching Claude Code, bukan Navigator), 30 dari context < 40%. **[K]** untuk rumus, **[C]** untuk makna |
| "Sesi 20+ exchange vs 5-7", "context akhir 95% vs 35%" | `README.md:49-51,101` | **[C]**, tanpa data. Window 200k hardcoded (`session-stats.sh:147`) vs 1M untuk model pm anjir |
| "10x produktivitas", "0 restart/minggu", "efisiensi riset 99,8%" | `docs/PERFORMANCE.md` ringkasan | **[C]** |
| "Marker = 97% kompresi konteks" | `README.md:202` | **[C]**; marker aktual adalah regex head+tail (`compact_marker.py:92-101`) |
| Agent riset "60-80% token savings" | `CLAUDE.md:271`; `agents/navigator-research.md:15` | **[C]** |
| LSP: pertanyaan who-calls turun dari 9 request/284k ke 5/142k konteks | `README.md:157-159`; `CLAUDE.md` "Code Intelligence" | **[C]**. Ada `scripts/agent_tool_counts.py`, transkripnya tidak ada di repo. Angka "context tokens" kemungkinan kumulatif lintas request |
| Judge: akurasi tier 38 ke 53 dari 60 prompt, ~0,7 detik, ~$0,00003/prompt | `README.md:179-183`; `CLAUDE.md` "Typed Prompt Judge" | **[R]** sebagian: fixture 60 prompt dan respons rekaman ada (`hooks/nav_hook_lib/fixtures/judge_eval_recorded.json`, 60 entri, dibaca) dan `scripts/judge_eval.py --replay` dapat menghitung ulang offline; saya tidak menjalankannya. Label dibuat penulis sendiri; n kecil |
| Paritas Python vs TypeScript "byte untuk byte" | `CLAUDE.md` "Navigator Runtime" | Fixture golden dan CI ada (`tests/golden/`, `Makefile`, `.github/workflows/test.yml`) **[K]** keberadaan; tidak dijalankan oleh saya |
| Hasil probe S1-S6 pada Claude Code 2.1.205/241/287 | `tests/harness-conformance/results/*.json` | **[R]** hanya rekaman; tidak diulang. Direkam oleh sesi penulis |
| Multi-Claude orchestration "deprecated" karena sudah ada fitur native | `CHANGELOG.md:47-50` | **[C]**; kodenya sudah dihapus dan clone dangkal tak punya riwayat |
| "Same principles Anthropic recommends", "Proven" | `README.md:215`; `CLAUDE.md` | Retorika, tidak dapat diverifikasi |

## 6. Yang tidak diperiksa

- Tidak ada kode yang dijalankan (termasuk `judge_eval.py --replay`, `make test`, `claude plugin validate`); semua status [K] berasal dari pembacaan.
- Tidak membaca seluruh 805 file; terbaca langsung: README, `CLAUDE.md`, `plugin.json`, registry, runtime, state, budget, config, ops (`session_start`, `read_guard`, `compact_marker`, `prompt_gate`, `stop_completion`, `jit_memory`, `subagent_context`, `config_guard`), mod (`runner.ts`, `owns.ts`, `update.ts`, sebagian `register.tsx`), `memory_recall.py`, `ship_gate.py`, `efficiency_scorer.py`, `session-stats.sh`, `nav-init` SKILL, harness-conformance. Tidak dibaca: skill `product-design`, `visual-regression`, `nav-triz`, `nav-onboard`, `nav-release`, sebagian besar `graph_manager.py`/`graph_maintenance.py`, `judge.py`/`judge.ts`.
- Riwayat git sebelum HEAD tidak diperiksa (clone `--depth 1`), jadi isi `nav-multi` yang dihapus tidak dapat dinilai.
- Ukuran dampak pada anjir (token author membaca `decisions.md`, kesetaraan `context.percent` dengan `anjir context`) belum diukur; ide C dan D bergantung pada pengukuran itu.
