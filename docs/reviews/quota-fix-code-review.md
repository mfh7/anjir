# quota-fix code review (Opus 5.5), `scripts/quota` 0.15.2

Follow-up to PR #10 (`docs/reviews/pr10-code-review.md`): every finding there is fixed on branch
`quota-fix` before merge, per the rule that review findings are never parked as follow-up. Reviewer:
`claude -p --model claude-opus-5-5 --permission-mode plan --no-session-persistence`, each round in a
detached `git archive` copy in the authoring session's scratchpad, 2026-09-29.

| Round | Head | Verdict | Open findings after the round's fix |
| --- | --- | --- | --- |
| 1 | `bca03bb` | OK, 3 minor + 4 nits | fixed in `8a601e6` (nit 6 no change) |
| 2 | `8a601e6` | OK, 2 nits | fixed in `bcc0634` |
| 3 | `bcc0634` | OK | none |
| 4 | `90bac9c` (user-requested labels + plan in header) | OK, 4 low + 2 info | fixed in `8a7d9c9` |
| 5 | `8a7d9c9` | OK | none (2 info notes: `glm_label(3, 0)` shows `?`, float window sizes truncate; APIs send integers) |

## Round 1 (verbatim)

OK — nothing blocking. Seven small follow-ups below: three minor, four nits.

**Checks run:**
- `python3 scripts/quota --self-test` prints `ok`.
- `unittest discover -p test_quota.py` ran 1 test, OK. It also passes with `-W error::ResourceWarning`.
- `claude --help` lists `--no-session-persistence`.

**Prior findings:**
- **Fixed:** the major (stale Codex data after `resets_at`) and minors 2, 4, 5, 6, 7, 8, 9 and 10.
- **Only partly fixed:** minor 3 (`r` spending a Haiku call). The 60 s gap counts from the last `c` press, not from the last Claude check, and the CHANGELOG line was not updated.

**Findings:**

1. **minor** `scripts/quota:208`
   - **Problem:** the new floor check lets NaN and inf through.
     - I checked: `Event.wait(nan)` returns at once, so `--every nan` makes every lane loop without pause against its API.
     - `Event.wait(inf)` raises `OverflowError`, so `--every inf` kills that worker thread and the lane stays at "loading…". This part is inferred, not run.
   - **Fix:** `if not (10 <= args.every < 1e6 and 60 <= args.claude_every < 1e6): ap.error(...)`, or check with `math.isfinite`.

2. **minor** `scripts/quota:236,250`
   - **Problem:** `claude_last` only records `c` presses. A scheduled Claude check followed by `c` spends two Haiku calls a few seconds apart. `c` also does nothing for the first 60 s after startup and gives no feedback.
   - **Fix:** have the worker update a shared `claude_last` when the Claude lane starts `fn()`, and compare against that. Optionally show the remaining cooldown.

3. **minor** `CHANGELOG.md:13`
   - **Problem:** it still says "`r` refreshes now". The behavior has changed:
     - `r` now skips Claude.
     - `c` triggers Claude, at most once per 60 s.
     - `--every` must be at least 10 and `--claude-every` at least 60.
     - Codex rows show how old the data is.
     - Rows whose window has already reset show as `reset`.
   - **Fix:** update the CHANGELOG entry. Prior finding 3 asked for this.

4. **nit** `scripts/quota:82-84`
   - **Problem:** on timeout the code calls `p.kill()` but never `p.communicate()`. The child is not reaped and its pipes stay open until garbage collection.
   - **Fix:** call `p.kill(); p.communicate()` before the `raise`.

5. **nit** `scripts/quota:130`
   - **Problem:** `mtime(f)` is called a second time. If the rollout is deleted after it was read, it returns 0 and the header shows `data 01-01 07:00`.
   - **Fix:** read the mtime once, before `open`.

6. **nit** `scripts/quota:235`
   - **Problem:** `SIGTSTP` is set to `SIG_IGN`, and the `claude -p` child inherits that across exec. It is harmless today.
   - **Fix:** none needed; noting it only.

7. **nit** `tests/test_quota.py:15`
   - **Problem:** `self_test()` prints `ok` into the unittest output.
   - **Fix:** wrap the call in `contextlib.redirect_stdout(io.StringIO())`.

This report is also saved in `/Users/user/.claude/plans/you-are-the-code-zazzy-prism.md`.

## Round 2 (verbatim)

OK — nothing blocking. Every finding from both reviews is fixed except the CHANGELOG ones, which are out of scope. I found no bugs or regressions; there are 2 nits.

**Checks run:**
- `python3 scripts/quota --self-test` prints `ok`.
- `unittest discover -p test_quota.py` ran 1 test, OK, including with `-W error::ResourceWarning`. It no longer prints `ok` into the test output.
- `--every nan` and `--claude-every inf` are both rejected with the argparse error.

**Prior review (1–10):**
- **Major (old Codex data):** fixed. Rows whose window is over show as `reset`, dimmed, at 0%, and the Codex header shows `data MM-DD HH:MM` (`:132`, `:190-192`).
- **Minor 2 (SIGTERM/SIGHUP/Ctrl-Z):** fixed. SIGTERM and SIGHUP now go through `sys.exit`, so the `finally` block runs. SIGTSTP is ignored.
- **Minor 3 (`r` spending a Haiku call):** fixed. `r` skips Claude. `c` triggers Claude, with a 60 s gap counted from the worker's last Claude check (`:223`, `:254`).
- **Minors 4–10:** fixed.
  - Value floors plus `isfinite` (`:209-211`).
  - `clear()` at the top of the worker loop (`:221`).
  - Claude errors now include the exit code and the first stderr line (`:91-92`).
  - The `claude -p` child now runs in the temp dir, uses `--no-session-persistence`, and is tracked and killed on exit.
  - `with open` is used, `OSError` is skipped per file, and only the newest 20 rollouts are read.
  - `clean()` strips control characters from labels, extra text and errors.
  - `tests/test_quota.py` exists.

**Round 1:**
- **1 (NaN/inf):** fixed.
- **2 (shared cooldown):** fixed. The worker records the time when each Claude check starts. The only side effect: `c` does nothing for the first 60 s, because a Claude check just ran at startup.
- **4 (`kill` without `communicate`):** fixed.
- **5 (second `mtime` call):** fixed. The mtime is read before `open`, and a deleted file is skipped through `OSError`.
- **6:** no change, as agreed.
- **7 (self-test output in unittest):** fixed.

**Findings:**

1. **nit** `scripts/quota:263`
   - **Problem:** `list(CHILDREN)` copies a set that a worker thread may change at the same moment. In theory this can raise `RuntimeError: Set changed size during iteration` when quitting, which would skip terminal restore. That is inferred, not reproduced, and the window is tiny.
   - **Fix:** guard `CHILDREN` with `lock`, or wrap the kill loop in `try/except RuntimeError` so the restore lines always run.

2. **nit** `scripts/quota:301`
   - **Problem:** trailing whitespace after `},`.
   - **Fix:** remove it.

## Round 3 (summary)

OK: both round-2 nits fixed (kill loop wrapped in `try/except RuntimeError` so terminal restore always
runs; trailing whitespace removed), the diff adds nothing new, no findings remain open. Self-test,
`test_quota.py` with `-W error::ResourceWarning` and `py_compile` pass.

## Round 4 (summary)

User request 12:35 WIB: uniform labels (`5hr`, `1wk`, `1mo`) and the plan after the provider name
(`Claude - Max 20x`, `Codex - Plus`, `Kenari - Studio`, `GLM - Lite`). Verdict OK with 4 low findings:
`titled()` lowercased the rest of a word, a fixed `:<5` label column misaligned unmapped labels
(`seven_day_opus`), `glm_label` crashed on a string `number`, the Claude plan lookup missed
`AttributeError`; 2 info: a Pro tier named `default_claude_ai` would show `Ai`, `win(300.0)` gave `5.0hr`.

## Round 5 (summary)

OK: all six round-4 items fixed and covered by self-test asserts; no findings remain open.

## Atria review of PR #11 (via pm)

Atria Dawn Preview reviewed head `bfe1ea3` in a detached copy (report in the pm scratchpad,
`pr11-atria-r1.md`). Verdict OK with 4 minors, all fixed before merge: SIGQUIT added to the
terminal-restore signals; a malformed Codex `window_minutes` now skips that rollout (`ValueError`
caught) instead of failing the lane; the footer shows the `c` cooldown (`c Claude (57s)`); this
roadmap row names PR #11. Also closed the noted dangling `Claude - ` header when the plan is only
control characters. Fix commit `4d3a20a`; the pm asks Atria to re-check.

## User-reported Ctrl-C traceback (13:37 WIB)

Ctrl-C raised `KeyboardInterrupt` out of `select.select` and printed a traceback after the terminal
restore. The entry point now catches `KeyboardInterrupt` and exits 0; pty check: exit 0, no
traceback, alternate screen left. Sent to the pm for Atria's re-check together with the 4 minors.

## Atria re-check of `396da5b` (via pm)

All 4 round-1 minors and the Ctrl-C fix verified. 3 new minors, fixed before merge: `fetch_codex`
also catches `TypeError` (null `used_percent`, non-numeric `resets_at`), with self-test cases for both
(`397d44a`); the roadmap row gives a closed range and names PR #11 once; the CHANGELOG names the SIGQUIT
restore and the clean Ctrl-C exit.

## GLM 5.3 re-check of `911b5bd` (via pm; Atria returned 429)

Report in the pm scratchpad (`pr11-glm-r1.md`). Blocking: the Atria counter subprocess was not
tracked, so quitting could leave `atria-usage.py` and its ssh running. Majors: non-finite percents
crashed the render; one corrupt Codex JSONL line failed the whole Atria lane; `atria-usage.py` ran
all logic at top level, untested. Minor: open range in the roadmap row. Fixes (`880def6`): every
child runs through `run_child` in its own process group, tracked in `CHILDREN` and killed as a group
on quit or timeout (pty check: `q`, SIGTERM and Ctrl-C during an Atria fetch leave no process;
`test_timeout_kills_the_whole_process_group` fails with a plain `kill`); `finite()` guards every
percent parser (self-test cases for all four lanes); `atria-usage.py` split into pure functions with
`tests/test_atria_usage.py` (fixture logs, rows, ssh output, fake keys), skipping corrupt lines, rows
and files; its `-v` output is byte-identical to the previous version on live data; closed range.

## GLM 5.3 round 2 on `057948d`

Report in the pm scratchpad (`cr-pr11-glm2.md`). Blocking: a daemon worker could spawn a new child
after the quit path took its `CHILDREN` snapshot, leaving `atria-usage.py` and its ssh alive. Major:
`opencode_rows` did not validate the OmniRoute timestamp, so one bad `time.created` raised in
`charge_before_log` and failed the lane. Fixes (`aefc30e`): `SPAWN` lock guards `CHILDREN` and a
`STOPPING` event together; `shutdown_children()` sets `STOPPING`, kills and reaps every group, and
`run_child` refuses to spawn once it is set (`test_shutdown_kills_running_children_and_blocks_new_spawns`
fails when the refusal is removed); OmniRoute rows with a non-integer timestamp are skipped (fixture
rows `"bad"` and `None`). Live `-v` output still byte-identical to the original script.

## GLM 5.3 round 3 on `fa663b6` (via pm, verbatim)

Run 2026-09-29 19:52-20:01 WIB in a detached copy of `fa663b6`; pm host gates 532 OK on python3 and python3.12. Verdict OK, no findings.

OK

Findings: tidak ada temuan baru yang wajib diperbaiki.

- Spawn-after-quit sudah tertutup: `SPAWN` + `STOPPING` mencegah child baru setelah shutdown dimulai, dan semua process group di-kill/reap di `scripts/quota:101` dan `scripts/quota:113`. Test race-nya benar-benar bite di `tests/test_quota.py:39`.
- `time.created` OmniRoute yang malformed sekarang dikonversi dalam `try` dan row-nya diskip; agregasi row valid tetap terjaga di `scripts/atria-usage.py:92` dan `tests/test_atria_usage.py:60`.
- Secret aman: key hanya di-read, di-hash SHA-256, dan tidak masuk argv/output; fingerprint VPS dihitung di VPS. Tidak ada interpolasi data tidak terpercaya ke perintah SSH di `scripts/atria-usage.py:164`.
- Atria lane berjalan saat startup, setiap `--every` (default 120 detik), dan saat `r`; setiap eksekusi melakukan empat SSH call statis. Kegagalan/timeout ditangani sebagai error lane tanpa menghentikan dashboard.
- Tidak ada absolute home path baru; path memakai `~`/`HOME`, meskipun target path dan VPS memang spesifik pengguna sesuai tujuan script.
- Versi dan rilis konsisten: `0.16.1` di `pyproject.toml:3`, `uv.lock:7`, `CHANGELOG.md:7`, dan `docs/roadmap.md:126`.
- `python3 scripts/quota --self-test` lolos. Suite diizinkan menjalankan 532 test: 30 error + 2 failure berasal dari environment/test lama (termasuk sandbox socket), bukan file PR ini. Atria lane dan live dashboard tidak dijalankan.

pm note: Atria rounds on `bfe1ea3` and `396da5b` are recorded above; Atria returned `429 Too Many Requests` on four later runs (12:51-17:17 WIB), so the user chose GLM 5.3 at 18:39 WIB. In the `396da5b` round Atria started the live dashboard in a pty several times despite the brief, which likely spent a few Claude Haiku checks (not verified per run).

Atria now has its own `--atria-every` refresh interval (default 3600 s, finite and >= 60; the other lanes keep `--every`) (2026-09-29 20:09 WIB, user-requested).

## Atria hourly interval (user 20:09 WIB): GLM 5.3 rounds 4-5 (via pm, verbatim)

Developer: DeepSeek V4.1 Flash via Codex, in a pm clone of `quota-fix`. First version also added SSH `ControlMaster` reuse (pm proposal, user OK 20:09); GLM round 4 blocked it because the persisted master escapes the process-group kill. User 20:36 WIB dropped SSH reuse; the second version keeps only the hourly Atria interval plus `lane_intervals`/`refresh_lanes` and their self-test. pm host gates on the final tree: 532 OK on python3 and python3.12.

### Round 4

blocking: ControlPersist dapat menyisakan SSH master setelah dashboard quit

1. blocking, `scripts/atria-usage.py:25` — `ControlPersist=60` membuat OpenSSH master tetap hidup di background sampai 60 detik setelah client awal selesai. Tetapi `scripts/quota:113-130` hanya melacak proses `atria-usage.py`; setelah proses itu selesai normal, proses dihapus dari `CHILDREN`, dan `scripts/quota:133-143` hanya membunuh process group child yang masih tercatat. Jadi user menekan `q` setelah Atria fetch selesai bisa menyisakan SSH master dan melanggar invariant review sebelumnya di `docs/reviews/quota-fix-code-review.md:150-159`. Test baru di `tests/test_atria_usage.py:33-36` hanya memeriksa tiga option string; test process-group di `tests/test_quota.py:24-66` tidak membahas background master OpenSSH. Fix: tutup master secara deterministik setelah SSH terakhir (misalnya `ssh -O exit` dengan penanganan error dan concurrent run), atau gunakan ControlPath run-scoped yang selalu dibersihkan pada finally, atau redesain tanpa master yang melewati process-group kill. Tambahkan test yang benar-benar membuktikan master tidak tersisa pada normal completion, quit, timeout, dan concurrent run.

2. minor, `scripts/quota:324-325` — mapping interval baru tidak punya test yang bite. Self-test hanya memvalidasi nilai dan penolakan argumen di `scripts/quota:473-480`; tidak menguji bahwa lane Atria memakai `atria_every` sementara semua lane non-Claude lain tetap memakai `every`, dan `r` tetap menendang lane non-Claude. Fix: ekstrak konstruksi lane menjadi fungsi kecil atau tambahkan test perilaku yang mengassert mapping dan refresh kick secara terpisah dari terminal loop.

Validasi offline: `scripts/quota --self-test` lolos; `tests/test_atria_usage.py` dan `tests/test_quota.py` berjumlah 10 test dan lolos.

### Round 5

OK

1. Tidak ada temuan baru.

- Dua blocking/minor sebelumnya resolved: `scripts/atria-usage.py:25` tidak lagi memakai `ControlMaster`/`ControlPersist`, dan `scripts/quota:493-497` menguji mapping interval serta kick `r` secara langsung.
- `scripts/quota:311-318` memvalidasi `--atria-every` finite dan >= 60; `scripts/quota:321-336` benar memetakan Claude/Atria/lane lain tanpa mengubah logika `main()` lain.
- `scripts/quota:326-329` mempertahankan perilaku `r`: semua lane kecuali Claude ditendang, termasuk Atria.
- `change.diff` hanya menyentuh `CHANGELOG.md`, review record, dan `scripts/quota`; `scripts/atria-usage.py` serta `tests/test_atria_usage.py` tidak berubah.
- Validasi: `python3 scripts/quota --self-test` lolos; `python3 -m unittest tests.test_quota tests.test_atria_usage -v` lolos 9 test. Live dashboard dan `scripts/atria-usage.py` tidak dijalankan.
