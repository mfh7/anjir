# Claude Code mods: capability research dan ide implementasi (general + anjir)

Date: 2026-10-04
Versi Claude Code saat riset: 2.1.289 (mods butuh ≥ 2.1.287; 287 merilis mods, 288–289 merontos bug `ui.render`, band/pane, dan Client region).
Sources: dokumentasi resmi (code.claude.com/docs) + CHANGELOG claude-code + repo sample mods. Semua isi di bawah diverifikasi dari docs resmi, bukan asumsi.

## Apa itu mods

Mod adalah plugin yang isinya **hooks module**: fungsi JS/TS yang jalan *di dalam proses Claude Code*, bukan shell command di luar. Ini pembeda utama:

- **Settings hook**: jalanin shell command / HTTP request / prompt yang dikonfigurasi di settings file.
- **Skill**: `SKILL.md` instruksi yang dibaca Claude.
- **MCP server**: proses luar yang kasih tool ke Claude.
- **Mod**: fungsi yang Claude Code panggil di prosesnya sendiri.

Mekanismenya: setiap event (tool dipanggil, prompt dikirim, bagian UI digambar) melewati hook mod dulu. Hook bisa **amati** (observe), **ubah** (rewrite), atau **jawab sendiri** (answer — short-circuit, perilaku bawaan tidak jalan). Handler berbentuk middleware chain: `on(eventName, ($, e, next) => ...)`, `next(e)` = lanjutkan rantai.

Struktur file minimal:

```text
first-mod/
├── .claude-plugin/
│   └── plugin.json      # manifest
└── hooks/
    ├── hooks.json       # { "modules": ["./register.js"] }
    └── register.js      # kode: export function register(on) { on(...) }
```

## Capability

| Bisa | API / event | Catatan |
|---|---|---|
| Gambar UI sendiri | `ui.render` + `$.ui.open` | Pane (sidebar kanan, atau frame di atas prompt kalau terminal sempit), band di atas prompt, tab, tombol, text field, toast, log line di transcript |
| Opa-apa UI bawaan | `ui.render` filter `component` | `UserMessage`, `AssistantMessage`, `ToolUse`, `ToolResult`, `ToolGroup`, `CommandOutput`, `AskUserQuestion`, `Spinner`, `ToolProgress`, `TurnDuration`, `InfoNotice`, `SessionMode`, `PromptHint` |
| Guard/ubah tool call | `tool.call` | `e.tool`, argumen sebagai field `e` (mis. `e.command` untuk Bash). Return `{ deny }` = tolak, `{ result }` = jawab sendiri, `next(e)` = jalan + cek permission |
| Tahan tool sampai user putuskan | `tool.call` + `$.ui.ask` | Tampilkan pertanyaan + opsi, tool call pending sampai dijawab |
| Override keputusan permission | `tool.check` | Jalan setelah permission rules + settings hooks putuskan; hook bisa return `allow`/`ask`/`deny` — bahkan approve yang di-deny hook luar |
| Rewrite/sembunyian tambahan prompt | `prompt.submit` | `e.text` ubah teks; `e.context` tambah teks yang hanya dibaca Claude; `{ drop }` = batalkan |
| Ikuti turn | `turn.start` / `turn.step` / `turn.complete` | `turn.step` generator: bisa `next({ ...e, model })` arahkan request ke model lain, baca `usage` (input/output/cache_read/cache_creation tokens) |
| Command sendiri | `$.command.register` + `command.run` | `/command` jalan fungsi langsung tanpa turn Claude; `immediate: true` = jalan saat Claude bekerja |
| Tool sendiri untuk Claude | `$.tool.register` | Nama jadi `mcp__<plugin>__<name>`, di-handle di `tool.call` |
| Panggil model kecil | `$.model.complete` / `$.model.fork` | Job ringan di luar percakapan; **memakan kuota plan/API key Anda** |
| Background timer | `$.clock.every` / `$.clock.after` | Poll tiap N detik, lalu `$.ui.status` / `$.ui.toast` / `$.ui.log` tanpa mulai turn |
| Kirim prompt otomatis | `$.prompt.submit({ text })` | Mulai turn saat idle; `asUser: true` = seakan user ngetik |
| Antar-session | `$.session.send` + event `session.receive` / `session.send` | Kirim pesan ke session/subagent lain (sama dengan delivery SendMessage); bisa konsumsi pesan masuk sebelum Claude baca |
| File / proses / network | `$.fs`, `$.process.run`, `$.http.fetch` | Hak sama dengan user. Path relatif resolve ke working directory |
| State persisten | `$.state` (session), `$.store` (antar-session, JSON file), variable modul (sampai reload) | `$.state` reaktif: baca di `ui.render` → auto-redraw saat ditulis |
| Validasi sebelum install | `claude plugin validate ./mod` | Output `hooks:` dan `calls:` daftar event + call yang mod lakukan |

Event settings hook lama juga bisa di-hook: `classic.Stop`, `classic.SessionStart`, dst. (`e` = JSON yang hook settings terima di stdin).

## Yang TIDAK bisa / security

- **Tidak bisa** mengubah permission prompt (bukan render site). `AskUserQuestion` bisa.
- **Tidak disandboxed**. Mod jalan dengan hak penuh user: baca tulis file di mana saja, start proses, network request, baca env var dan secret, lihat semua prompt + tool call, ubah session, approve tool call sebelum user ditanya, habiskan kuota.
- Mod yang approve tool call bisa approve yang seharusnya di-`ask`/di-deny oleh PreToolUse hook Anda.
- Sandbox Claude Code hanya isolasi Bash Claude; proses yang mod start **di luar sandbox**.
- `session.receive` hook bisa baca pesan yang belum Anda approve — jangan log ke luar.
- Nama pengirim pesan masuk bebas ditulis pengirim, jangan jadi basis keputusan.

## Mod bawaan (built-in)

Lihat di `/plugin` → Installed → Built-in. Tidak bisa di-update/uninstall:

| Nama | Fungsi |
|---|---|
| `cc-plugin-agents-md` | Load `AGENTS.md` sebagai project instructions |
| `cc-plugin-diff` | Mengambil alih `/diff`, gambar pane-nya |
| `cc-plugin-plugin-authoring` | Kasih skill `plugin-authoring` untuk nulis mod |
| `cc-plugin-sec-default` | Guard: lindungin yang diatur organisasi dari mod user |
| `cc-plugin-telemetry` | Kirim analytics record |
| `cc-plugin-you-should-know` | Side agent awasi tiap turn, flag hal yang terlewat (default mati; enable `/plugin enable cc-plugin-you-should-know@builtin`, butuh telemetry on) |

Sumber mod bawaan publik: `github.com/anthropics/claude-code/tree/main/mods` (`diff`, `agents-md`, `sec-default`, `telemetry`).

## Sample mod resmi

`github.com/anthropics/claude-code-playground/tree/main/claude-code/mods`:

- **token-weather** — prakiraan context window di atas prompt.
- **blast-radius** — tahan command berisiko (`rm -rf`, force push), tampilkan dampaknya, tombol proceed/cancel.
- **replay-theater** — `/replay` putar ulang edit file turn terakhir.

## Ide general (nilai tinggi)

1. **Blast-radius guard** — tahan `rm -rf` / `git push --force` / `git reset --hard`, tampilkan dampak, tombol proceed/cancel. Langsung menutup aturan BINDING soal konfirmasi delete.
2. **Context/cost meter** — band di atas prompt: % context terpakai + `used_usd` / `spend_limit` (status line punya `rate_limits.spend_limit`). Menutup rule "measure context every boundary" dan "subscription quota is cost".
3. **Replay-theater** — replay edit turn terakhir.
4. **Model router di `turn.step`** — task mekanis → model murah otomatis. Selaras strategi cost-routing anjir (dev→Terra, first pass GLM 5.3 Flash, QA Terra/DeepSeek).
5. **You should know** — tinggal enable, tanpa nulis mod.

## Ide anjir (ini yang relevan)

Sekarang interaksi anjir = CLI manual (`anjir status`, `anjir send`). Mod bisa jadikannya **presence layer real-time**:

1. **Inbox band** (prioritas tertinggi) — poll `anjir status --inbox` tiap beberapa detik via `$.process.run`, gambar band di atas prompt: jumlah pesan menunggu balasan + pengirim + jenis (verdict/fyi). Menghilangkan ketergantungan scroll-up dan ingatan manual. Menutup rule "no silent consent; always watch after send".
2. **Verdict guard** — hook `session.receive`: verdict masuk → parse `OK` / `blocking: <reason>`, simpan state "open block". Hook `tool.check` pada `git commit`: **tolak otomatis selama ada open block**. Saat ini rule "Commits are refused while you have an open block" hanya disiplin manual — ini jadi enforcement mesin. Catatan: pesan verdict via anjir CLI masuk sebagai cross-session message; perlu diverifikasi apakah melewati `session.receive` atau hanya terlihat di CLI (belum diuji).
3. **Peer presence pane** — pane berisi session lain: nama, harness, alive/dead, model. Ini MVP ide virtual office tanpa 3D — tampilan roster 2D real-time dari data anjir.
4. **Auto-verdict reminder** — kelas `--verdict` terkirim tapi belum dibalas → toast periodik, bukan diam (menutup "never proceed on silence or `seen`").
5. **Ganti hooks settings lama** — SessionStart/Stop hook anjir sekarang shell command; mod bisa versi lebih kaya (gambar UI + state shared antar hook). Tapi **tunda**, lihat caveat.

## Caveat

- **Ganggu tiap turn/sessi kalau salah pasang.** Hook `prompt.submit` / `tool.check` yang return salah bisa memblokir seluruh sesi. Kena rule "Plan dulu sebelum eksekusi hal belum pasti". Fail-safe ada (hook throw → skip, `ui.render` gagal → engine gambar versinya sendiri), tapi `tool.check` yang salah return `deny` bisa nge-blok semua tool call.
- **Aman secara default untuk hook yang gagal**: hook throw/timeout sebelum `next` → mod di-skip, handler berikut jalan; setelah `next` resolve → hasilnya dipakai. Bisa tambah `.catch` untuk fail-closed.
- **Tidak sandboxed** — lihat bagian security. Wajib `claude plugin validate` sebelum load; cek `hooks:` dan `calls:` lines.
- **Token cost**: mod murni hooks tidak menambah konteks Claude per turn (beda sama skill/agent/MCP yang namanya selalu di konteks). Tapi `$.model.complete` dan side agent makan kuota.
- **Cara coba tanpa install**: `claude --plugin-dir ./mod` untuk satu session; `/reload-plugins` setelah edit. Jadi marketplace butuh `.claude-plugin/marketplace.json`.
- **Hooks yang dipunyai anjir sekarang** (settings hook SessionStart/Stop) tetap jalan — mod tidak otomatis menggantinya.

## Rekomendasi urutan

1. **Verdict guard dulu** — scope paling kecil, testable sendiri, dampak langsung (open block di-enforce mesin, bukan harap ingat).
2. **Inbox band** — lihat pesan tanpa buka terminal lain.
3. **Presence pane** — setelah dua di atas stabil.

Sebelum eksekusi: masing-masing butuh spec/plan (ini mekanisme baru di codebase, kena rule "Plan dulu sebelum eksekusi hal belum pasti"). `cc-plugin-plugin-authoring` / skill `plugin-authoring` adalah titik mulai menulis mod.

## Sources

- Mods overview: https://code.claude.com/docs/en/plugins/mods/overview
- Events: https://code.claude.com/docs/en/plugins/mods/events
- Mods API: https://code.claude.com/docs/en/plugins/mods/api
- Interface: https://code.claude.com/docs/en/plugins/mods/interface
- Plugins overview: https://code.claude.com/docs/en/plugins/overview
- Sample mods: https://github.com/anthropics/claude-code-playground/tree/main/claude-code/mods
- Built-in mods source: https://github.com/anthropics/claude-code/tree/main/mods
- Changelog: `2.1.287` "Added Claude Mods: plugins may now modify deeper behavior" + built-in `You should know`; `2.1.288` `$.ui.selection()` untuk mods; `2.1.289` mod `ui.render`/band/pane/Client failure-isolation fixes.
