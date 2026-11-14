# SO retro (pm report, 2026-10-16)

Rules: docs/process.md §2.18 (template pointer; this report records supplied evidence only).

## Outcome

SO first cut is PR-ready, not merged or released by this task. Range: `8cc9f9e..899b569`, plus Task 14 documentation. The binding contract is spec revision 2.1, AC67, and plan revision 4 Task 14. Code review closed at round 3; QA round 2 is OK. The recorded PM AC68 gate on `cb66035` passed with a containment override; the later gate on `79804b1` and independent QA rerun report 789 tests OK. This documentation helper did not rerun the full suite or release tool.

SO2 remains necessary for full Seat/Occupancy completion: config.db/bootstrap/defaults/import/configuration CLI, AD2/AD8, UI CRUD, persona format/redelivery, single/pool, Rooms actor referent. FH1 owns health reporting/rotation; SQLite-version measurement remains roadmap backlog row 24.

H1 is partial, not a claim that both installed harnesses passed. The Claude side passed the recorded live registration/resume, mismatch refusal and eventual live handover. In `.devrun/so/facts/h1-real-harness.txt`, project `12fa623cf646c10738a8b20f8c0091eb1996ef14`, actual model `claude-haiku-5-5`, session A `f5de1c51-24df-4dc1-afbd-9a7a63bcbb04` held `o-c5607c19cf87`; live session B `4cc56eac-b30c-4897-a630-d7ae0047d4f9` accepted `h-259a135beeef` into `o-7d803de83ee0` at 05:07 WIB. Startup/resume payloads and profile events are recorded. Earlier headless attempts failed because of missing handoff input, shell invocation errors and dead receivers; they are not successful handovers. The final accept emitted the expected profile. This record does not show a real known-model actor-correction transition, /clear socket continuation or a no-correction-profile experiment; unit/core coverage is not substituted for missing live evidence. Codex H1 was not run: it requires a disposable CODEX_HOME containing a copy of the user's auth.json, awaiting the user's OK. No credential was copied by this task.

## Seat-run data

Verbatim `.devrun/so/metrics-so.txt` (not recomputed):

# Seat runs: so

Runs: 29 (open: 0). Projects: 1. First start: 2026-10-11 19:07. Last end: 2026-10-16 01:38. Wall: 6151.6 min. Times: WIB.

## Per phase

| Phase | Runs | Active min | Wall min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| spec | 11 | 87.1 | 118.0 | 5 | 4 | 1 | 1 | 0 | 0 |
| plan | 8 | 86.7 | 3723.9 | 5 | 3 | 0 | 0 | 0 | 0 |
| develop | 0 | 0.0 | — | 0 | 0 | 0 | 0 | 0 | 0 |
| first-pass | 1 | 61.7 | 61.7 | 0 | 1 | 0 | 0 | 0 | 0 |
| code-review | 7 | 55.2 | 70.9 | 2 | 1 | 0 | 4 | 0 | 0 |
| qa | 2 | 10.4 | 13.7 | 1 | 1 | 0 | 0 | 0 | 0 |
| total | 29 | 301.1 | 6151.6 | 13 | 10 | 1 | 5 | 0 | 0 |

## Per seat and model

| Phase | Seat | Model | Runs | Min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| spec | fabian | zai/glm-5.3 | 2 | 16.9 | 2 | 0 | 0 | 0 | 0 | 0 |
| spec | helper | claude-sonnet-5-5 | 3 | 16.4 | 0 | 3 | 0 | 0 | 0 | 0 |
| spec | helper | gpt-6.1-sol | 2 | 7.4 | 0 | 0 | 1 | 1 | 0 | 0 |
| spec | helper | zai/glm-5.3 | 2 | 21.0 | 1 | 1 | 0 | 0 | 0 | 0 |
| spec | spec-author | gpt-5.6-terra | 1 | 1.2 | 1 | 0 | 0 | 0 | 0 | 0 |
| spec | spec-author | gpt-6.1-sol | 1 | 27.4 | 1 | 0 | 0 | 0 | 0 | 0 |
| plan | plan-author | gpt-5.6-terra | 4 | 34.0 | 4 | 0 | 0 | 0 | 0 | 0 |
| plan | plan-review | zai/glm-5.3 | 4 | 52.7 | 1 | 3 | 0 | 0 | 0 | 0 |
| first-pass | code-review | kenari/glm-5-3-flash | 1 | 61.7 | 0 | 1 | 0 | 0 | 0 | 0 |
| code-review | code-review | claude-opus-5-5 | 2 | 10.2 | 1 | 1 | 0 | 0 | 0 | 0 |
| code-review | code-review | openai/gpt-5.6-terra | 1 | 2.3 | 1 | 0 | 0 | 0 | 0 | 0 |
| code-review | developer | kenari/deepseek-v4-1-flash | 2 | 1.0 | 0 | 0 | 0 | 2 | 0 | 0 |
| code-review | developer | openai/gpt-6.1-sol | 2 | 41.8 | 0 | 0 | 0 | 2 | 0 | 0 |
| qa | luna-maya | openai/gpt-5.6-terra | 2 | 10.4 | 1 | 1 | 0 | 0 | 0 | 0 |

## Runs

| Id | Phase | Seat | Model | Start | End | Min | Exit | Verdict | Verdict line | Override |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| r-e5eb24d7bd70 | spec | helper | claude-sonnet-5-5 | 2026-10-11 19:07 | 2026-10-11 19:12 | 5.5 | 0 | blocking | blocking: unchanged roster yields no actors, so D5 refuses every run and D4 give |  |
| r-d71ac9cdaf3d | spec | helper | claude-sonnet-5-5 | 2026-10-11 19:17 | 2026-10-11 19:22 | 4.6 | 0 | blocking | blocking: finding 1 — D8 copies the whole `state.db` on every writable connect w |  |
| r-09edd0cabc3d | spec | helper | claude-sonnet-5-5 | 2026-10-11 19:33 | 2026-10-11 19:39 | 6.4 | 0 | blocking | blocking: D8's copy takes the backup from the connection that holds `BEGIN IMMED | claude-two-blocks: section 2.2 design review of the snapshot and migration component is recorded in docs/intent/so.md Revision 4 check 3 (de51720); round 3 is the delta round of the same reviewer |
| r-9dd48a8b060d | spec | helper | zai/glm-5.3 | 2026-10-11 19:43 | 2026-10-11 19:55 | 12.7 | 0 | blocking | blocking: the thin Actor component (D2-D5, D13) has two blocking rounds (round 1 |  |
| r-f083c0a8c2d8 | spec | helper | zai/glm-5.3 | 2026-10-11 19:57 | 2026-10-11 20:05 | 8.3 | 0 | ok | OK |  |
| r-4decdbf2f264 | spec | helper | gpt-6.1-sol | 2026-10-11 20:01 | 2026-10-11 20:02 | 1.0 | 0 | blocked | blocked: Perintah baca terkena penolakan sandbox: `zsh: can't create temp file f |  |
| r-589fa0f03f73 | spec | helper | gpt-6.1-sol | 2026-10-11 20:03 | 2026-10-11 20:09 | 6.4 | 0 | none |  |  |
| r-9aea6b6672f7 | spec | spec-author | gpt-6.1-sol | 2026-10-11 20:16 | 2026-10-11 20:43 | 27.4 | 0 | ok | OK |  |
| r-4cbebb5c042e | spec | fabian | zai/glm-5.3 | 2026-10-11 20:45 | 2026-10-11 20:58 | 13.0 | 0 | ok | OK |  |
| r-e85e0cc672d3 | spec | spec-author | gpt-5.6-terra | 2026-10-11 20:59 | 2026-10-11 21:00 | 1.2 | 0 | ok | OK |  |
| r-f30e4b3b0d56 | spec | fabian | zai/glm-5.3 | 2026-10-11 21:01 | 2026-10-11 21:05 | 3.9 | 0 | ok | OK |  |
| r-143bd0ee1938 | plan | plan-author | gpt-5.6-terra | 2026-10-11 21:05 | 2026-10-11 21:15 | 10.0 | 0 | ok | OK |  |
| r-2bfa41a286e5 | plan | plan-review | zai/glm-5.3 | 2026-10-14 09:37 | 2026-10-14 09:51 | 13.7 | 0 | blocking | blocking: Tasks 5–12 leave the 723 baseline tests red with no task assigned to u |  |
| r-5c0382615b58 | plan | plan-author | gpt-5.6-terra | 2026-10-14 10:02 | 2026-10-14 10:06 | 3.8 | 0 | ok | OK |  |
| r-63526cdeeaac | plan | plan-review | zai/glm-5.3 | 2026-10-14 10:07 | 2026-10-14 10:23 | 16.6 | 0 | blocking | blocking: the Baseline compatibility ownership table and task Files omit baselin |  |
| r-b66c150893e2 | plan | plan-author | gpt-5.6-terra | 2026-10-14 10:24 | 2026-10-14 10:32 | 7.8 | 0 | ok | OK |  |
| r-e671b87fdc31 | plan | plan-review | zai/glm-5.3 | 2026-10-14 10:33 | 2026-10-14 10:45 | 12.7 | 0 | blocking | blocking: `anjirlib/core/context.py` (`pm_refresh_gate`, the `anjir gate` exit-1 |  |
| r-76965ba492e7 | plan | plan-author | gpt-5.6-terra | 2026-10-14 10:46 | 2026-10-14 10:59 | 12.5 | 0 | ok | OK |  |
| r-2c862e953495 | plan | plan-review | zai/glm-5.3 | 2026-10-14 10:59 | 2026-10-14 11:09 | 9.8 | 0 | ok | OK |  |
| r-a930a0f98915 | first-pass | code-review | kenari/glm-5-3-flash | 2026-10-15 23:10 | 2026-10-16 00:12 | 61.7 | 0 | blocking | blocking: B1 — seated Codex sessions cannot reply through the Stop hook (reply c |  |
| r-3a665f84a35c | code-review | code-review | claude-opus-5-5 | 2026-10-16 00:12 | 2026-10-16 00:16 | 3.8 | 0 | blocking | blocking: B1 — a seated Codex session's Stop-hook replies are matched by its han |  |
| r-65410796ccac | code-review | developer | kenari/deepseek-v4-1-flash | 2026-10-16 00:18 | 2026-10-16 00:18 | 0.6 | 0 | none |  |  |
| r-f73e7bcb95ba | code-review | developer | kenari/deepseek-v4-1-flash | 2026-10-16 00:24 | 2026-10-16 00:24 | 0.4 | 0 | none |  |  |
| r-8fdf02c6718a | code-review | developer | openai/gpt-6.1-sol | 2026-10-16 00:25 | 2026-10-16 00:50 | 25.7 | 0 | none |  |  |
| r-369987163cdb | code-review | code-review | claude-opus-5-5 | 2026-10-16 00:54 | 2026-10-16 01:01 | 6.3 | 0 | ok | OK |  |
| r-5fa5cf659e0c | code-review | developer | openai/gpt-6.1-sol | 2026-10-16 01:01 | 2026-10-16 01:17 | 16.0 | 0 | none |  |  |
| r-bb6445057d9c | code-review | code-review | openai/gpt-5.6-terra | 2026-10-16 01:21 | 2026-10-16 01:23 | 2.3 | 0 | ok | OK |  |
| r-dd18a34adf9e | qa | luna-maya | openai/gpt-5.6-terra | 2026-10-16 01:24 | 2026-10-16 01:32 | 7.4 | 0 | blocking | blocking: AC43 and AC68 failed under the mandated private `TMPDIR` run. |  |
| r-7dd3356e576d | qa | luna-maya | openai/gpt-5.6-terra | 2026-10-16 01:35 | 2026-10-16 01:38 | 3.0 | 0 | ok | OK |  |

## Unrecorded runs

The metrics are not total implementation effort. The 2026-10-14 decision explicitly says interactive Pi developer tasks use the file loop and have no seat_runs row; from Task 5 the developer and shadows used headless Pi, with JSONL cost/time evidence described in decisions. The supplied report has zero develop rows; that does not mean zero development. Shadows are score-only, never committed. H1's operator-driven probes are separate evidence, not counted here as recorder runs. No unsupported complete duration/cost total is inferred.

## Commits

Verbatim `git log --oneline 8cc9f9e..HEAD` at input HEAD `899b569` (newest first):

```text
899b569 docs(so): decision rows (FIX-1 routing, gates, QA, H1) and roadmap row 24
d150924 docs(so): QA round 2 OK (Terra via Pi); H1 still open
11d41fb docs(so): QA round 1 blocking (TMPDIR inside checkout, pm brief error) + pm answers
caa2646 docs(so): code review round 3 OK (Terra via Pi), code review closed
79804b1 fix(so): FIX-2 code review round 2 (watch keeps internal keys, viewer-project display, status keeps handle, N3 scoping completed)
77d541d docs(so): code review round 2 OK (Opus) + pm answers (4 new minors to FIX-2)
142108d fix(so): FIX-1 code review round 1 (B1 seated Codex replies, M1 handle grammar, M2 stale pointers, minors 1-4/6, N2, N3)
7b45823 docs(so): first pass + code review round 1 (both blocking on B1) and pm answers
cb66035 test(so): SO Task 13 six-project proof, six writers, frozen inventory, normalization independence
da11f9a feat(views): SO Task 12 effective-project views, API wire data, doctor findings
2b9a672 feat(occupancy): SO Task 11 profile delivery and occupancy provenance
3205dfd feat(handover): SO Task 10 project-scoped handover and handoff transfer
39eb112 feat(seat-runs): SO Task 9 headless run actors, context pointers, recorder contract
830f3b9 feat(occupancy): SO Task 8 occupancy lifecycle, continuation, provenance-safe state
cf1fc92 feat(occupancy): SO Task 7 actor selection and model-bound session occupancy
d2f8957 feat(occupancy): SO Task 6 party addresses, centralized session lookup and send scope
8eadffe test(snapshot): b06 reader restore bound 7.5 s, outer deadline 9.0 s
579c000 feat(occupancy): SO Task 5 seat migration 1->2 and concurrent transition safety
3983211 feat(sessions): SO Task 4 project identity, origin safety and identity error paths
5d81516 feat(config): SO Task 3 effective roster configuration and legacy actors
8f4b066 feat(db): SO Task 2 terminal-only bounded restore
63315b9 feat(db): SO Task 1 safe version-0 snapshot and schema stage
211febf docs(anjir): SO plan revision 4 reviewed (plan review round 4 OK, two minors carried to the Task 10 brief)
ae1b040 docs(anjir): SO plan revision 4 (gpt-5.6-terra, r-76965ba492e7): context.py to Task 10, sweep commands
8a7bb1c docs(anjir): SO plan design review on unowned production modules (context.py to Task 10)
7ba5737 docs(anjir): SO plan revision 3 (gpt-5.6-terra, r-b66c150893e2) after plan review round 2 and the pm design review
e78a707 docs(anjir): SO plan design review after two blocking rounds on the baseline-test list
e89d3c6 docs(anjir): SO plan revision 2 (gpt-5.6-terra, r-5c0382615b58) after plan review round 1 (blocking, seven findings)
338536a docs(anjir): SO developer in the user's Pi session, plan review on GLM without dry run (user 2026-10-14)
eda4e86 docs(anjir): SO plan revision 1 (gpt-5.6-terra, r-143bd0ee1938), not yet reviewed
4fe06a2 docs(anjir): SO spec revision 2.1 reviewed (BA round 2 OK), plan run started
f6dd868 docs(anjir): SO spec revision 2.1 after BA round 1 (OK, three minor), no-actor refusal approved
49b0f76 docs(anjir): SO spec revision 2 (gpt-6.1-sol, r-9aea6b6672f7), user words of 20:16 and 20:17
efa2713 docs(anjir): SO: note review OK (round 5), gpt-6.1-sol trial, user words of 19:55 and 20:01
e457529 docs(anjir): SO design note revision 6 after note review round 4
0b85424 docs(anjir): SO: user waiver of 19:44, GLM OK replaces the Sonnet OK on the note review
b2e7f27 docs(anjir): SO design note revision 5 after note review round 3
17fefc6 docs(anjir): SO: user routing of 19:37, no further Sonnet runs, GLM on Z.ai
de51720 docs(anjir): SO design note revision 4 after note review round 2
10bf580 docs(anjir): SO design note revision 3 after note review round 1; Atria off SO reviews
```

## Review trail

Links below are durable review records; scratch paths mentioned inside them are historical evidence, not instructions to write outside this tree.

| Stage | Model / run | Verdict and disposition | Record |
| --- | --- | --- | --- |
| First pass, round 1 | kenari/glm-5-3-flash, r-a930a0f98915 | blocking: seated Codex replies matched handle instead of address; B1 confirmed by code review | [first pass](../evidence/so/fp-1-glm-flash.md) |
| Code review, round 1 | claude-opus-5-5, r-3a665f84a35c | blocking B1; accepted majors/minors assigned FIX-1; minor 5 rejected as pre-existing; N1 recorded as handle erratum | [review](../evidence/so/cr-1-opus.md), [PM answers](../evidence/so/cr-1-pm-answers.md) |
| Code review, round 2 | claude-opus-5-5, r-369987163cdb | OK: accepted round-1 findings resolved/pinned; four new minors assigned FIX-2; 589/607 roster mutants killed, 18 justified | [review](../evidence/so/cr-2-opus.md), [PM answers](../evidence/so/cr-2-pm-answers.md) |
| Code review, round 3 | openai/gpt-5.6-terra, r-bb6445057d9c | OK on FIX-2 delta 142108d..79804b1: internal watch keys, viewer-relative display, status handle and remaining project scoping resolved/pinned | [review](../evidence/so/cr-3-terra.md) |
| QA, round 1 | openai/gpt-5.6-terra, Luna Maya, r-dd18a34adf9e | blocking AC43/AC68 under mandated checkout-local TMPDIR; PM identifies brief/environment error, not product regression; AC67 excluded | [QA](../evidence/so/qa-1-terra.md), [PM answers](../evidence/so/qa-1-pm-answers.md) |
| QA, round 2 | same seat/model, r-7dd3356e576d | OK: default temp AC43 Ran 1 OK; AC68 Ran 789 in 130.260s OK, exit 0; finding resolved, other round-1 results stand; AC67 still Task 14 | [QA](../evidence/so/qa-2-terra.md) |

No separate first-pass OK is invented: its blocking B1 was resolved through the recorded code-review chain. H1 scope/limits are stated above separately from QA's core-method results.

## Baseline comparison

Spec baseline: 723 methods (Python 3.12.14). Final recorded PM/QA count: 789 = 723 + 66 named methods; fixes strengthen existing methods/subtests, adding no methods. The AC68 decision records `RESULT: pass`, suite/frozen pass, at cb66035 with containment override, and the later gate at 79804b1. QA round 2 independently reports exit 0. Code review round 1 accepts fresh config mutmut 212/216 killed and four equivalents (not the stale run); round 2 accepts final roster 589/607 and 18 justified survivors. These are reported records, not new executions here. SO is a new feature, not a pure extraction; no speedup against F12/F13 is inferred from the non-comparable and incomplete timing data.

## Process lessons

- Task 13 developer containment breach: nine scratch/backup files were written under /private/tmp, outside its clone. The AC68 decision records a 47-path override with ownership, a stale stamp corrected to the actual run start, no product effect, and deletion awaiting user approval. The recorded prevention is to stamp before each developer run and explicitly repeat that /tmp is not writable. No cleanup outside this tree was performed here.
- kenari `400 upstream_rejected`: root cause remains unverified. The user-approved rule is one resume with `-c` after at least five minutes, then switch model on a second failure. Task 7 moved to MiMo; FIX-1's two failures wrote nothing and switched to Sol through Pi. Do not call this a code defect or invent a provider cause.
- `claude-after-ok`: recorder refused a third Opus code-review run after round 2 OK. Round 3 used Terra through Pi and returned OK, preserving different writer/reviewer models; the requested Opus rerun was not forced with an override.
- QA TMPDIR brief error: forcing tempfile under the Git checkout turned intended non-Git fixtures into Git paths, causing baseline and AC43 failures. The PM corrected the brief and the same QA seat/model independently reran default-temp AC43/AC68 successfully; no product/test weakening was needed.
- Plan review's exhaustive baseline list was an open-ended pre-implementation inventory. The recorded design review retained it as guidance, required cited per-task baseline updates with stable identifiers, and used fresh-clone gates. The production-owner sweep assigned refresh.py/context.py to Task 10 instead of waiting for another missing-module finding.
- b06 timing: production keeps busy_timeout=2000/TRUNCATE; measured SQLite 3.53.1 checkpoint time exceeded the initial outer bound. The user accepted test bounds 7.5/9.0 seconds; the multi-version recommendation is deferred to backlog row 24, not silently represented as a universal two-second checkpoint.

### Decision record (verbatim SO rows and related historical scope/ownership inputs)

Later rows supersede earlier ones; historical config.db/roster-retirement and headless rules below are not first-cut shipping claims. Source: `docs/decisions.md`.

| Date | Decision | Basis | Authority | Link |
| --- | --- | --- | --- | --- |
| 2026-09-29 | Seat/Occupancy starts after F9 instead of after F11 (still before Rooms plan rev 3): F9 now runs last, and outbox uses seat routing (`_seat_of` in `_drain_outbox`), so Seat/Occupancy edits outbox too and should wait until it has moved. | User: "ok  Seat/Occupancy dikerjakan setelah F9" (11:11 WIB), `docs/intent/f10.md`; Fabian F10/F11 review question. | User | `docs/intent/f10.md`; `docs/roadmap.md` |
| 2026-09-29 | F10/F11 carry-overs to FA: unkeyed `wrap` through the operation (the CLI `--unkeyed` path stays; the operation drops the input), and the sender's watcher start for `handover_offer` through the operation (the CLI arm keeps starting it, as F7 did for `send`). `_send_profile` stays a facade definition through F11; its owner is decided by the Seat/Occupancy slice, whose scope includes profile/brief delivery per seat (AC4). This corrects the pm AST note in the order-change row, which listed `_send_profile` under send. Fabian's F11 rev-3 majors 1-4 and minors, and F10 majors/minors 2-8, are applied as spec edits; F11 needs no further BA round (Fabian: F11 OK). | Fabian F10/F11 re-review rev 3, F10-2..8, F11-1..8, pm questions 2-3; `anjir.py:134,2224-2225`. | PM technical decision | `docs/reviews/f10-ba-spec.md` |
| 2026-09-30 | Order after PX: F12 -> F13 -> Seat/Occupancy, replacing "Seat/Occupancy after F9" (user 2026-09-29 11:11). F12 and F13 are extraction slices of the same kind as F6-F11 and F9, so their phase durations compare directly with the F10/F11/F9 baseline; Seat/Occupancy is a new feature with no comparable baseline and edits the moved modules, so it benefits from the shared runtime guard (PX2) first. Seat/Occupancy stays before Rooms plan rev 3; both move back by two slices. | `docs/research/2026-09-30-phase-durations.md`. | User delegated the order: "2 saya kembalikan ke anda yang lebih tau urutan yang \"benar\" seperti apa" (07:03); pm decision | `docs/intent/px.md` |
| 2026-09-30 | FH (health and maintenance: `doctor` health report, `backup`, `gc` dry-run/`--apply` with auto backup, indexing) is a new slice after F13 and before Seat/Occupancy; configuration centralization is hybrid (one declarative `~/.anjir/config.toml`, synced by chezmoi, validated and imported into the DB with a version hash; runtime reads through the DB; runtime state stays DB-only) and belongs in the Seat/Occupancy spec. Order: PX1 -> PX2 -> PX3 -> F12 -> F13 -> FH -> Seat/Occupancy. FH spec waits for a further discussion with the user; F14 overlap decided at FH start. | User 07:33 and 07:40 WIB (`docs/intent/fh.md`); pm storage inventory 07:25; dual-Mac chezmoi sync | user (pm proposal) | `docs/intent/fh.md` |
| 2026-09-30 | FH order and config persistence revised (supersedes parts of the row "FH (health and maintenance ...)"): (1) the hybrid configuration design (declarative file imported into DB tables, runtime reads through the DB) is withdrawn; configuration is a product-level domain (public installable/updatable product; one authoritative configuration model plus one validated Config API) and its persistence is OPEN, with no storage decision yet; (2) the order "FH before Seat/Occupancy" is withdrawn; FH is split by capability (`doctor` read-only, `backup`/`restore` for two recovery goals, `gc` destructive) and each capability is placed by its dependencies: `doctor` and the operational-state snapshot may come early, `gc` waits for the related lifecycle states. The order PX1 -> PX2 -> PX3 -> F12 -> F13 is unchanged. | User 08:06 and 08:11 WIB (`docs/intent/fh-discussion.md` on `fh-intent`) | user | `docs/intent/fh-discussion.md` |
| 2026-09-30 | Roadmap after PX2: order PR1 -> PX3 -> F12 -> F13 unchanged; FH placed by the slice shape the user approved at 14:47 WIB (`docs/intent/fh-discussion.md` "FH slice shape", on `fh-intent` 202b8a0): FH1 (`doctor` health report plus state backup/restore, with F14 `--inventory` merged into it) after F13, so it edits modules the F12/F13 extractions have settled; FH2 (lifecycle states plus `gc`) after FH1, its occupancy part after Seat/Occupancy; FH3 (configuration backup/restore) after the slice that introduces `config.db`. Configuration storage is decided in row "Configuration storage decided" (10:08 WIB), recorded on branch `fh-intent` (202b8a0) and merged into branch `ps` on 2026-09-30. The FH placement above is the pm's 19:54 correction after the FH session cited the 14:47 slice shape; the user's 18:52 OK covered the earlier placement; the user confirmed this placement at 21:54 WIB ("question 1 ok"). Monitoring views 1-3 (live seat board, verdict/conversation flow, event stream; data already in `state.db`) are placed by the pm next to FH1; views 4-5, the model-tier-routing shadow pilot and persona A/B become backlog rows triggered by PX3 seat-run data. Quota measures: Copilot review is the first code-review pass from PR1 on (uses Copilot quota); PM fitness test runs after PX3 with its metrics as baseline (supersedes the trigger in row "Carry-over owners set by the user"); mutmut replaces hand-written mutation tables for Python modules from PR1 on (shell scripts keep manual mutations), because most PX2 plan-review rounds on Opus concerned mutation precision (session claude-63f60c4f, 14:18). The pm's earlier deferral of mutmut to PX3 data is withdrawn: that evidence already exists. Open check before first use: mutmut 3.x is pytest-only (PyPI 3.8.0); run it through pytest collecting the unittest suite, via `uvx`, without a project dependency. PR1 waits for the user's start signal. | User 18:47-18:52 WIB (`docs/intent/px.md` "User words on the roadmap proposal after PX2") | user | `docs/roadmap.md` |
| 2026-09-30 | Configuration storage decided (resolves the OPEN persistence in row "FH order and config persistence revised"): product defaults ship as versioned read-only files in the release; installation/user configuration (user-created agents/personas, overrides of defaults as full copies with base `id@version`, installation settings) lives in a separate SQLite `config.db`; project configuration lives in `.anjir/project.toml` (allow-listed keys, own `schema` field); locations resolve from `ANJIR_HOME` > `~/.config/anjir/bootstrap.toml` > `~/.anjir` with per-store overrides; `anjir config export|import` is the portable text form; precedence CLI > env > project file > `config.db` > product defaults; only user principals write configuration, agents read; `state.db` records the config hash, never a copy; `roster.toml` retires after a one-time import. Foundation amendments: AD2, `config.db` and `state.db` are two anjir-owned stores separated by recovery goal; AD8, agent/persona CRUD by a paired UI principal needs no terminal confirmation (UI CRUD after FA, CLI first), while `policy.toml` and the bootstrap file stay terminal-only files. Requirements R1-R10 and I1 are binding inputs for the Seat/Occupancy and FH specs. | User 10:08 WIB; requirements 08:06-10:06 WIB (`docs/intent/fh-discussion.md` on `fh-intent`); evaluation `docs/research/2026-09-30-config-storage-evaluation.md` rev 2.1 (Fable `OK` on rev 2) | user | `docs/research/2026-09-30-config-storage-evaluation.md` |
| 2026-09-30 | PS spec OQ1 (routing fallbacks) answered by the pm, who owns routing (user delegated spec and plan decisions at 22:46): dry run until 2026-10-01 23:59 WIB = DeepSeek V4.1 Flash (kenari); 2026-10-02..03 = no final code review (GLM first pass only; Opus final review from 2026-10-04); when a primary is unavailable the pm picks the next model in the same period that keeps writer and reviewer different and records the `scripts/capacity.sh` reading; no Fable on Claude Pro; no DeepSeek V4 Pro. Also: the eight slice branches (pr1, px3, f12, f13, fh1, mv, so, fh2) start from `ps` instead of master, because the approvals and the FH records exist only there; each rebases onto master after PS merges (documents only). Slice codes assigned: MV monitoring views 1-3, SO Seat/Occupancy. | Spec rev 1 OQ1; user 22:46-22:48 WIB | pm | `docs/specs/2026-09-30-anjir-ps-design.md` |
| 2026-09-30 | SO spec rev 1 BA (`blocking`) pm answers: (Q1) no split: `config.db` and the AD2/AD8 amendment stay in the Seat/Occupancy spec, as `docs/intent/fh-discussion.md` and the roadmap row record and the 2026-09-30 "Configuration storage decided" row binds; splitting them out would be a roadmap change the delegation does not cover; (Q2) no deferral: the spec specifies occupancies and provenance for headless runs, as the binding correction in `docs/intent/seat-occupancy.md` requires; the transitional flow ends with SO. | Fabian (Fable) `.devrun/so/ba-1.md` | pm design review under the 22:46 no-HITL scope (`docs/intent/px.md`, 22:46 and 22:48 entries) | `docs/specs/2026-09-30-anjir-so-design.md` |
| 2026-10-01 | SO spec rev 1.1 BA re-review pm answers: (Q3) R7 (price table, billing modes) leaves SO as an ordered FA backlog row in `docs/roadmap.md` (date 2026-10-01); SO has no cost function that needs it; (Q4) the binding correction in `docs/intent/seat-occupancy.md` wins: roster import creates persistent actors only for interactive seats; a headless seat has no persistent actor, and `run start` records the real source of the run instead of a `default_actor`; (Q5) no abort: an invalid legacy roster never blocks commands or hooks; the import is skipped with a warning, as `_roster_or_warn` does today, and doctor reports it. | Fabian (Fable) `.devrun/so/ba-2.md` | pm design review under the 22:46 no-HITL scope (`docs/intent/px.md`, 22:46 and 22:48 entries) | `docs/specs/2026-09-30-anjir-so-design.md` |
| 2026-10-11 | Parallel occupancy of one seat in one project is decided per kind of seat, as a seat attribute (single or pool), not by one global rule: coordinator `pm` single except the handover window; pool seats (`developer-*`, `helper`) several sessions with messages addressed to a session; reviewer seats several per run, verdict recorded per session and model, and the block rule names who may clear. Direction only; it answers the open question and AC6 of `docs/intent/seat-occupancy.md`. The attribute itself is SO2. | User 17:24 WIB "setuju" to the pm proposal of 17:22 | user (pm proposal) | `docs/intent/seat-occupancy.md` "User words (2026-10-11)" |
| 2026-10-11 | Actor definition: an Actor is the agent/persona entry of the configuration and is the character only; it is bound to one model (several actors may share a model); expertise belongs to the seat, not to the agent (changes the field list of R5 in `docs/intent/fh-discussion.md`; R6 search by expertise then searches seats); every headless run carries an Actor, for the later office view. This replaces the line "Headless or per-run work does not create a persistent Actor" of 2026-09-27 and pm answer Q4 of row "SO spec rev 1.1 BA re-review pm answers". The persistent context of an Actor is, in its first version, pointers to the harness history plus the per-seat handoff, without the memory spike M0. | User 17:47 and 18:32 WIB; recorded runs: 7 of 10 seats ran on 2 to 4 models, 453 of 877 sessions have no recorded model | user | `docs/intent/seat-occupancy.md` "User words (2026-10-11)" |
| 2026-10-11 | Seat/Occupancy is cut in two and started. SO (first cut, started 18:57 WIB, until the PR is ready, no merge): the occupancy part of spec rev 1.2 (§3.4-§3.13) with seats and actors read from `roster.toml`, the thin Actor, the ledger snapshot and restore before the migration, AC1-AC5 and AC2 with six projects plus the concurrency test. SO2 (second cut): `config.db`, bootstrap and store locations, product defaults, `anjir config`, roster import, AD2/AD8, UI CRUD, persona format, single/pool seat attribute, Rooms actor referent. Safeguards: the first cut is built so that SO2 adds and does not rebuild (one configuration read function); AC2 stays mandatory and Seat/Occupancy is done only with SO2; snapshot and restore are in the first cut. This withdraws answer Q1 ("no split") of row "SO spec rev 1 BA (`blocking`) pm answers". FH1 keeps the `doctor` health report and backup rotation and no longer precedes Seat/Occupancy. | User 17:39 (urgency: test anjir on other projects, rollout to another machine), 18:37 and 18:57 WIB | user (pm proposal) | `docs/intent/so.md` "Revision 2" |
| 2026-10-11 | SO design choices by the pm (design note revision 2, D1-D12): one configuration read function over `roster.toml` and the project file's selection; actors as `[actors.<id>]` with name, model, persona, and seats with `expertise` and an ordered `actors` list; the actor of a session or run is the seat's first listed actor whose model equals the runtime's model; a run without a matching actor is refused unless `--override`, a live session is never refused a seat for it; run occupancies are `seat_runs` rows, so `anjir run start/end` of rev 1.2 §3.7 is not built; project identity follows rev 1.2 §3.4 (tracked `.anjir/project.toml`, main-checkout rule, root-commit fallback), not the alias table the pm described at 17:31; a send without a project is refused; independence stays a comparison of models. | Replay on `~/.anjir/state.db`: 877 sessions, 14 project ids, 7 of them from scratch copies, 300 sessions without project, 0 conversations without project; 227 runs, 22 (seat, model) pairs | pm (delegated by the user 17:31 WIB: "ini sebenarnya tidak butuh keputusan saya, anda analisa dulu Pak") | `docs/intent/so.md` "Revision 2" |
| 2026-10-11 | In the slice SO, Atria takes no review. The design-note review of `docs/process.md` §2.12 check 3 runs on Sonnet 5.5 (`claude-sonnet-5-5`, headless, safe mode, seat key `helper`, phase `spec`); the BA review of the spec revision goes to a model that is not Opus, Terra or Atria. The text of §2.12 is not changed by this row: the instruction came during SO and its reach beyond SO was not asked. | The user, 2026-10-11 19:05 WIB: "Jangan pakai atria, lama". Recorded `spec` runs: Atria 5 runs, mean 55.0 minutes, longest 92.5; Opus 34 runs, mean 2.8; Terra 38 runs, mean 3.8; GLM 5.3 Flash 2 runs, mean 26.4. Opus wrote the note; Terra is excluded by §2.12 (row of 2026-10-04). Capacity reading 19:04 WIB: Claude 5 h 4%, 7 d 37%; Codex 5 h 16%, week 35%. Sonnet had no recorded run of this kind; its first run `r-e5eb24d7bd70` took 5.5 minutes and returned 3 blocking and 8 minor findings whose cited facts the pm confirmed. | user (no Atria); pm (the replacement model) | `docs/intent/seat-occupancy.md` "User words (2026-10-11)"; `docs/intent/so.md` check 3 |
| 2026-10-11 | SO design note revision 3 (D1-D14) answers the eleven findings of the note review round 1, all accepted: a seat without `actors` has one legacy actor without a model that matches every model, so an unchanged roster refuses nothing; model ids match after normalization (text after the last `/`, lowercase, `.` to `-`); a section, requirement and invariant map of spec rev 1.2 says what is kept, changed, dropped and new; the snapshot is taken before any schema change and `anjir restore` runs only from the user's terminal; an invalid roster defers the seat migration; the anjir repository adds no `project.toml`; a bind warns when one explicit project id is seen with another origin remote; the run pointer is a column filled from an option, with no capture; run rows gain `actor`, `seat_address`, `harness_ref`, old rows stay null. | Review `.devrun/so/design-review-1.md` (run `r-e5eb24d7bd70`, `blocking`); replay on the table exports of `~/.anjir/state.db`: 425 sessions with a model, 292 equal a run model exactly and 363 after normalization; 227 anjir runs, 112 or 42 refused with one model-bound actor per seat, 0 with the legacy actor; `agent-orchestrator` root commit `934d3f2`; facts `.devrun/so/facts/spec-author-facts-rev2.md`. | pm | `docs/intent/so.md` "Revision 3" |
| 2026-10-11 | SO design note revision 4 answers the ten findings of the note review round 2 (one blocking): `user_version` gets the values 0, 1, 2, so the safety copy and the schema change happen once (0 to 1) and an invalid roster only defers the seat migration (1 to 2); `anjir restore` writes through the SQLite backup API, never a file copy, holds no transaction of its own, and gets a time limit in the spec; a seat's shown `nickname` follows one display rule; a run under a name outside the roster records no actor and prints one stderr line; the origin warning compares normalized remotes, fires once per (id, origin) and its limits are in the plain words; the roster is read beside the served connection's file; the D4 correction fires only at a bind with a known model. Not accepted: asking the user about the `no-actor` refusal before the spec (shown 19:18 WIB, pm choice unless the user objects). | Review `.devrun/so/design-review-2.md` (run `r-d71ac9cdaf3d`, `blocking`); pm probe of the backup API on SQLite 3.53.1 (`.devrun/so/facts/restore-backup-probe.txt`); queries on `~/.anjir/state.db`: 224 of 227 anjir runs in a roster seat, 3 under `dry-run`; 1 of 300 project-less sessions in 4 cross-project conversations; 6 of 72 conversations cross-project; §2.2 design review of the snapshot and migration component in the note. | pm | `docs/intent/so.md` "Revision 4" |
| 2026-10-11 | In the slice SO no further run starts on Sonnet 5.5: the BA review of spec revision 2 and helper runs go to GLM on the Z.ai plan; this replaces the Sonnet candidate named in the handoff of 19:25 WIB and the sentence "chosen at launch" in `docs/intent/so.md` "Seats for this slice" is read with this row. Note review round 3 (`r-09edd0cabc3d`, Sonnet 5.5), already running when the user wrote, runs to its end, because only the same reviewer's `OK` clears its block. | User 2026-10-11 19:37 WIB: "seat PM model Opus di claude sendiri memakan banyak limit, jadi sebaiknya tidak ditambah beban penggunaan sonnet. masih ada glm di zai yang belum terpakai"; `scripts/capacity.sh` 19:35 WIB: Claude five-hour 39%, seven-day 41%; Z.ai 0/2000 and 0/10000. | user (routing), pm (application to the running run) | `docs/intent/seat-occupancy.md` "User words (2026-10-11)" |
| 2026-10-11 | SO design note revision 5 answers the twelve findings of note review round 3 (two blocking), all accepted: the safety copy is taken through a second connection while the first holds the lock; the D4 correction acts only on a null or non-matching actor, so `--actor` and a second actor on one model survive a bind; restore and the copies are bounded by a `progress` callback with a deadline, and restore ends with a WAL checkpoint; a read-only connect is not refused at `user_version` 1 while the roster is invalid; origin normalization never stores credentials; the `no-actor` refusal goes into §6 of the spec as pending the user. Second §2.2 design review of the snapshot and migration component (two blocking rounds): every mechanism sentence in note, spec or plan needs a run that shows it. | Review `.devrun/so/design-review-3.md` (run `r-09edd0cabc3d`, `blocking`); pm probe `.devrun/so/facts/backup-probe-2.txt` (SQLite 3.53.1): locking connection as backup source stays busy, second connection succeeds, deadline callback ends a blocked write after 2.1 s. | pm | `docs/intent/so.md` "Revision 5" |
| 2026-10-11 | Note review of the slice SO: the `OK` of the GLM reviewer (seat `helper`, `zai/glm-5.3`, the non-flash model) on a full review of the current revision replaces the `OK` of the Sonnet reviewer and clears the open block of round 3 (`r-09edd0cabc3d`); from round 4 the GLM reviewer is "the same reviewer". A waiver of the "same seat and same model" text of `docs/process.md` for this one review; the process text is not changed. | User 2026-10-11 19:44 WIB: "setuju, OK GLM menggantikan Sonnet, ada glm flash dan bukan, yang bukan flash harusnya lebih capable, tapi terserah anda", to the pm's question of 19:43; user 19:37 (no further Sonnet load). Z.ai lane: first seat run `r-9dd48a8b060d`, one-word probe answered. | user (waiver), pm (model: non-flash) | `docs/intent/seat-occupancy.md` "User words (2026-10-11)" |
| 2026-10-11 | SO design note revision 6 answers the five findings of note review round 4 (one blocking), all accepted: the §2.2 design review of the thin Actor component (two blocking rounds: round 1 findings 1-2, round 3 finding 2) with a walk of the rules over seven roster shapes; every caller of `_bind_session` triggers the D4 correction (Codex Stop hook, handover accept); the plain words say "in a team seat". pm disposition of the user's 17:31 point 1 ("opsional dulu di awal"): the combined view across projects is not in this cut and belongs to the office view after FA; one ledger keeps every project, so it stays possible. | Review `.devrun/so/design-review-4.md` (run `r-9dd48a8b060d`, `zai/glm-5.3`, `blocking`); `outbox.py:211`, `handover.py:417`. | pm | `docs/intent/so.md` "Revision 6" |
| 2026-10-11 | Note review of the slice SO ends with `OK`: round 5 (`r-f083c0a8c2d8`, `zai/glm-5.3`, delta on revision 6). Reviewed hash of `docs/intent/so.md` at `e457529`: `271827e3fd783863343ae85aafb021abdbce430edad39b36b51b6544d94fbd5b`. The two minor findings of round 5 are not written into the note, so the reviewed hash stays; they go into the spec-author brief as requirements: (1) an actor named with `--actor` while the model is unknown is replaced at the first bind that brings another model, and the spec has a criterion for that shape; (2) the plain words say that a refused run started with a stated reason runs in a team seat and records no character. | Report `.devrun/so/design-review-5.md` from line 306; user 19:44 WIB (the GLM `OK` replaces the Sonnet `OK`). | pm | `docs/intent/so.md` "Revision 6" |
| 2026-10-11 | Trial of `gpt-6.1-sol` (Codex) on one helper task, the line-by-line check of `.devrun/so/facts/spec-author-facts-rev2.md` and `ownership-rev2.txt`: run `r-589fa0f03f73`, 6.4 minutes, 85 facts checked, 67 hold, 13 wrong, 5 not checkable without git history; the pm checked 7 of the 13 corrections against the code and all 7 are right. Codex quota: five-hour 1% before, 12% after; week 0% to 2%. A first run (`r-4decdbf2f264`) was blocked after 1.0 minute by the pm's launch form (`-s read-only` lets the Codex shell create no temp file); the team's form is `-s workspace-write -C <copy>`. The spec-author brief hands over the corrected facts (`.devrun/so/facts-check-2.last.md`) with the fact file. The spec-author model is not decided by this row. | User 2026-10-11 20:01 WIB: "uji gpt-6.1-sol dulu satu run"; `.devrun/so/facts-check-2.rec`, `scripts/capacity.sh` 20:06 and 20:16 WIB. | user (trial), pm (task, reading) | `docs/intent/seat-occupancy.md` "User words (2026-10-11)" |
| 2026-10-11 | The spec author of SO spec revision 2 runs on `gpt-6.1-sol` (Codex), not on `gpt-5.6-terra`. Scope: this one run; plan and first pass stay on Terra until the quota of the spec run is measured. Run `r-9aea6b6672f7`, brief `.devrun/so/briefs/spec-rev2.md`, in a detached export of `efa2713` with the note hash guard `271827e3…4fbd5b`. The brief carries the fact file with its 13 corrections and the two minor findings of note review round 5 (the `--actor` shape under an unknown model gets a criterion; the plain words say that a run started with `--override` records no character), which stay out of the note so that its reviewed hash holds. | User 2026-10-11 20:16 WIB: "setuju, pakai gpt-6.1-sol"; trial row above; `scripts/capacity.sh` before the run: Codex five-hour 12%, week 2%. | user (model), pm (brief, placement of the two findings) | `docs/intent/seat-occupancy.md` "User words (2026-10-11)" |
| 2026-10-11 | The `no-actor` refusal of a seat run (D5 of `docs/intent/so.md`) is approved by the user: a run in a seat of the project's effective seats that resolves no actor is refused; started with `--override REASON` it runs and records no actor. Spec revision 2 (run `r-9aea6b6672f7`, started 20:16 WIB) was briefed to list the refusal in §6 as "pending the user"; the run is not stopped. The BA brief of round 1 states the approval, and the spec author moves the §6 entry to decided in the revision that answers BA round 1. | User 2026-10-11 20:17 WIB: "setuju juga penolakan no-actor" | user | `docs/intent/seat-occupancy.md` "User words (2026-10-11)" |
| 2026-10-11 | SO spec revision 2 (`49b0f76`, author `gpt-6.1-sol`, run `r-9aea6b6672f7`, 27.4 minutes; Codex five-hour 12% to 30%, week 2% to 5%): BA review round 1, full, seat `fabian` on `zai/glm-5.3`, run `r-4cbebb5c042e`, 13.0 minutes, verdict `OK`, no blocking finding, three non-blocking (R4 and AC67 still call the `no-actor` refusal pending; §3.10 cites `docs/process.md` §2.6 for a profile rule that stands in §2.21). The pm accepts all three. Revision 2.1 by the spec author on `gpt-5.6-terra` (the default spec-author model; the user's 20:16 words cover the revision 2 run only), run `r-e85e0cc672d3`, 1.2 minutes: the refusal is stated as approved by the user in the plain words, §6, R4, AC67 and the revision table, and §3.10 points to §2.21. The same mis-citation in `docs/intent/so.md` stays, so that the note's reviewed hash holds. Two author findings beyond the brief are kept in the spec: the legacy `hops_auto` backfill (`anjirlib/core/db.py:81`) runs in the transaction after the copy, and a restore with an active reader reports a pending checkpoint. | `.devrun/so/facts/ba-4.md`; `.devrun/so/facts/spec-author-rev2-report.md`; diff `49b0f76` to revision 2.1 read by the pm line by line; `scripts/traceability.py`: `OK: 24 requirements, 68 criteria`; containment files `containment-spec-rev2.txt`, `-ba-4.txt`, `-spec-rev2.1.txt` (brief tokens only). | pm | `docs/specs/2026-09-30-anjir-so-design.md` §7 |
| 2026-10-11 | SO spec revision 2.1 (`f6dd868`) is the reviewed spec: BA review round 2, delta, seat `fabian` on `zai/glm-5.3`, run `r-f30e4b3b0d56`, 3.9 minutes, verdict `OK`, all three round 1 findings resolved, no new finding. Reviewed SHA-256 of `docs/specs/2026-09-30-anjir-so-design.md`: `eabf6188d68f98ff784faeb6fcc08f8e508cdbfcf01e6d210f92931024e61714`; it is the hash guard of the plan-author launch (run `r-143bd0ee1938`, `gpt-5.6-terra`, brief `.devrun/so/briefs/plan-1.md`). Z.ai after both BA rounds: 1402 of 2000 in the five-hour unit. | `.devrun/so/facts/ba-5.md`; `.devrun/so/facts/containment-ba-5.txt` (brief tokens only); `scripts/capacity.sh` 21:05 WIB. | pm | `docs/specs/2026-09-30-anjir-so-design.md` §7 |
| 2026-10-14 | Slice SO only: (a) the developer of every task is `gpt-6.1-sol` in the user's interactive Pi session on this machine, not a headless Codex run and not DeepSeek; the developer writes tests and code from the spec and the plan, which is a contract per task without exact code. anjir cannot message a Pi session, so the user hands each brief over by hand and the exchange goes through files in the task copy (`BRIEF.md`, `QUESTIONS.md`, `ANSWERS.md`, `DONE.md`); these runs have no `seat_runs` row. (b) The plan review goes to the `plan-review` seat on `zai/glm-5.3`; the literal dry run is dropped, and the pm runs the full suite in a fresh clone after every task. (c) Both depart from `docs/process.md` §2.12 (exact code in the plan) and the §2.17 routing table (developer = DeepSeek); the process file is not changed. Not decided: a Pi adapter for anjir (the user asked for its size only). | User 2026-10-14 09:31 WIB: "coba manual ya, …"; 09:36 WIB: "di mesin ini, setuju butir 2 dan 3"; plan revision 1 (`eda4e86`) carries no exact code; `pi --list-models sol` lists `openai/gpt-6.1-sol`. | user | `docs/intent/seat-occupancy.md` "User words (2026-10-14)" |
| 2026-10-14 | SO plan design review after two blocking plan-review rounds on the same component, the plan's list of baseline tests that SO changes (`docs/process.md` §2.2): round 1 finding 1 on revision 1 (`eda4e86`, no list), round 2 findings 1, 2, 3 and 5 on revision 2 (`e89d3c6`, list "Baseline compatibility ownership" incomplete: `tests/test_verdicts.py:307`, `tests/test_seat_runs.py:326`, two `tests/test_cli.py` methods, the name-is-seat tests in `test_refresh.py`, `test_handoffs.py`, `test_outbox.py`, `test_context.py`, `test_api.py`, the API 422 pair). Shared invariant: a complete list of the tests a behavior change breaks cannot be produced by reading code before the code exists; each round finds more. Alternatives: (a) one more round adding the named tests, (b) the list stays as guidance and stops being exhaustive. Selected (b): the plan keeps the table and adds the round 2 tests, and its rule changes from "tests not listed retain their assertion" to "the developer may change a further baseline test only where a cited spec section changes the asserted behavior, keeps its identifier, and records each change with the spec section in `.devrun/so/facts/baseline-updates-task-N.md`". Verifiers: the pm's fresh-clone gate after each task checks that all 723 baseline identifiers are still discovered and the suite is `OK`; the code review reads every recorded change. Separate component, fixed by assignment: round 2 finding 4, `anjirlib/core/refresh.py` (its `roster.load_roster()` at `:312` and name-based seat checks at `:315-318`) is owned by no task; it goes to Task 10. | `.devrun/so/facts/pr-1.md`; `.devrun/so/pr-2.md` (run `r-63526cdeeaac`, 16.6 minutes, `blocking`); pm check of `tests/test_db.py:53-65`, `tests/test_verdicts.py:307-319`, `anjirlib/core/refresh.py:310-318`, no "refresh" in the plan. | pm | `docs/plans/2026-10-11-anjir-so.md` revision 3 |
| 2026-10-14 | SO plan design review after two blocking plan-review rounds on production code that SO must change but no task owns (`docs/process.md` §2.2): round 2 finding 4 (`anjirlib/core/refresh.py`, plan revision 2 `e89d3c6`) and round 3 finding 1 (`anjirlib/core/context.py` `pm_refresh_gate`, plan revision 3 `7ba5737`). Shared invariant: final code reads seats and actors only through `config.effective` (spec §3.2) and identifies callers through the party view (spec §3.4); a module that reads the roster directly or compares a session name with a seat name breaks it. Alternatives: (a) one more round, (b) a mechanical sweep that closes the class. Selected (b): the pm swept the production code at `7ba5737` for both patterns (`rg -n 'load_roster\(' anjirlib anjir.py`, `rg -n "[\"']pm[\"']" anjirlib anjir.py`); every hit lies in a module that a task owns, except `anjirlib/core/context.py:145,148,151`. That module goes to Task 10 together with `refresh.py`, both pm-seat rules; the plan carries the two sweep commands, and the pm reruns them in the gate after Task 12 (no hit outside `config.py`/`roster.py`/`occupancy.py`). | `.devrun/so/facts/pr-3.md` (run `r-e671b87fdc31`, 12.7 minutes, `blocking`, one finding; round 2 findings 1 to 6 resolved); the two sweeps run by the pm. | pm | `docs/plans/2026-10-11-anjir-so.md` revision 4 |
| 2026-10-14 | SO plan revision 4 (`ae1b040`) is the reviewed plan: plan review round 4, delta, seat `plan-review` on `zai/glm-5.3`, run `r-2c862e953495`, 9.8 minutes, verdict `OK`, round 3 finding resolved, two minor findings. Reviewed SHA-256 of `docs/plans/2026-10-11-anjir-so.md`: `2bf0551ad01c96d5355e99d853a058e13119a90bb060bb5ee619d0f490e05b91`. The pm accepts both minors and carries them in the Task 10 developer brief instead of the plan, so that the reviewed hash holds: (1) the party-view clause of the `context.py` contract (plan line 262) rests on spec §3.5, not only §3.2 and §3.4; (2) `tests/test_context.py:TestPmRefreshGate.test_pm_refresh_rule_only_measures_named_claude_pm` belongs to row 10, and the quiet check for no caller, a non-Claude or a non-pm caller comes before the effective-roster read. Rounds 1 to 4: 13.7, 16.6, 12.7 and 9.8 minutes on Z.ai; plan revisions 2 to 4 on Terra 3.8, 7.8 and 12.5 minutes. | `.devrun/so/facts/pr-4.md`; containment after each run: no write outside the run's copy. | pm | `docs/plans/2026-10-11-anjir-so.md` |
| 2026-10-14 | SO Task 2, test `test_b06_reader_restore` only: its outer subprocess deadline is 6.0 seconds instead of the plan's 3.0 (plan line 109), and the test asserts the measured `restore` time at 5.0 seconds or less; b03 and b05 keep 3.0 seconds. The spec text stays: the post-restore checkpoint is `wal_checkpoint(TRUNCATE)` with `busy_timeout=2000` (spec §3, restore clause), and production code follows it exactly. Same task: the replacement-copy counts in b03, b11 and b12 count ledger files only, not their `-wal`/`-shm` sidecars, which a WAL-mode copy leaves; no production change. The reviewed plan file is not edited, so its hash holds. | pm probe on SQLite 3.53.1 (`.devrun/so/facts/task-02-pm-checkpoint-probe.txt`): with a reader on an older snapshot, TRUNCATE at `busy_timeout=2000` blocks 3.2 s and returns busy=1 (the busy handler runs for more than one lock step), so the two literal values cannot both hold; developer evidence `.devrun/so/facts/task-02/task-02-reader-timeout.txt`; measured b06 restore 3.282 s. | pm (Task 2 developer question, round 1) | `.devrun/so/facts/task-02/ANSWERS.md` |
| 2026-10-14 | Slice SO, Tasks 4-13: the developer is `kenari/deepseek-v4-1-flash` in the same interactive Pi pane (file loop and `pi-send` unchanged), replacing `gpt-6.1-sol`. Each task also gets two shadow runs, `kenari/qwen3-8-flash` and `kenari/mimo-v2-6-flash`, through headless Pi (`pi -p`) in their own clones with the same brief; their output is never committed, only scored against the same pm gate (fresh-clone suite, plan deviations, questions, minutes, kenari cost) to build a per-seat model scoreboard. A review test bank with pm-seeded defects follows as its own small slice. Atria is not used (slow). The 2026-09-27 calibration brief is not rerun for cheap models (all scored 0-2/4, inside its noise). Until the scoreboard has data, first-pass stays a cheap execution-level screen and the Opus gate stays the main review. | User 2026-10-14 22:40: "quota model open ai sudah tipis, anda harus cari alternatif"; 22:52: "di kenari saldo paket studio masih banyak, bisa pakai model2 murah ini. untuk harness bisa pakai pi yang sama untuk developer atau pi headless untuk pekerjaan lain. review dan beri saya proposal pembagian lagi. abaikan dulu atria karena lambat. untuk pemilihan model mungkin bisa cek llmstats untuk rangking coding, reasoning, agentic, dll"; 23:04: "sebenarnya masih belum begitu puas, mengingat ada banyak model yang secara kualitas belum benar2 diketahui, sedangkan pekerjaan kedepan banyak, selain anjir cc sendiri anda juga harus membangun anjir-pi. ada saran?"; 23:06: "setuju, jalankan Task 4 dengan dua shadow run. tapi sebelumnya pastikan lagi muse spark dan nemotron benar2 bermasalah soal privacy, mengingat ini berbayar bukan yang free". Basis: llm-stats coding page 2026-10-14 (DeepSeek V4.1 Flash Terminal-Bench 2.1 90.6%, MiMo V2.6 Flash 87.6%, Qwen3.8 Flash SWE-Bench Pro 62.5%); `docs/research/2026-09-27-qa-judgment-calibration.md`. | user |
| 2026-10-15 | Slice SO, from Task 5: the developer `kenari/deepseek-v4-1-flash` also runs through headless Pi (`pi -p --mode json`, own `--session-dir`, round N via `-c`), the same mode as the shadows `kenari/qwen3-8-flash` and `kenari/mimo-v2-6-flash`, so the scoreboard compares like with like: no mid-run pm input, the same `QUESTIONS.md`/`ANSWERS.md` round protocol (cap 3 rounds per model per task), cost and minutes read from each run's JSONL. Only the developer's output is committed after the pm gate. `kenari/gpt-6-luna` was a Task 4 shadow only. Qwen drops out from Task 6 if Task 5 fails again on upstream provider errors. | User 2026-10-15 02:39: "pemanding sebelumnya jalan dengan pi headless ya? kalau iya, biar adil ketiganya jalan dengan mode yang sama, gmn?"; 02:41: "iya" to the pm proposal (all three headless for Task 5; Qwen out if it fails again on provider errors). Authority: user. |
| 2026-10-15 | SO Task 5 file-list extension accepted by the pm: `anjirlib/cli/main.py` `codex-stop` branch wraps `db.connect` in `handoffs._deferred_suppressed()` (3 lines), because spec §3.13 says "hooks suppress this warning" and §3.2 (line 261) names the Codex Stop hook as a bind path next to SessionStart. Plan-listed files `sessions.py`, `protocol.py`, `handover.py`, `notices.py` stay unchanged; the party/handoff/handover rewrites live in `occupancy.migrate_seats`. Both points go to the slice code review. Known flake: `test_b06_reader_restore` (Task 2, 5.0 s bound) measured 5.0-5.3 s in 1 of 6 runs at Task 4 HEAD with Task 5 reverted (`.devrun/so/facts/task-05/task-05-flake-b06.txt`); not changed in Task 5. | pm, from the developer's `DONE.md` and spec text; authority: pm (scope within the reviewed spec). |
| 2026-10-15 | Slice SO: `kenari/qwen3-8-flash` leaves the shadow pool from the next run (Task 4: no writes, 10 upstream errors; Task 5: no writes, 3 rounds each ended on a text-only reply without a tool call). Shadow pool is `kenari/mimo-v2-6-flash` only. Before Task 6, a pm-authorized fix task "b06" runs headless on the developer `kenari/deepseek-v4-1-flash`: `test_b06_reader_restore` (AC60, Task 2) failed 2/12 isolated runs at `3983211` and 5/12 at `579c000` (passing runs 4.43-4.94 s against the 5.0 s bound); measure where the time goes and fix code or test with a spec citation, the 5.0 s bound and the spec's `busy_timeout=2000`/`wal_checkpoint(TRUNCATE)` stay unless the developer asks with data; gate = 20 isolated b06 runs without a failure plus the fresh-clone suite. | User 2026-10-15 04:59: "keluarkan qwen, lanjut task perbaikan b06". Evidence `.devrun/so/facts/task-05/b06-isolated*.txt`, `scoreboard-task05.md`. Authority: user. |
| 2026-10-15 | SO fix task b06, option A: production `restore` unchanged (spec §3.13 literals `busy_timeout=2000` + `wal_checkpoint(TRUNCATE)` kept); in `tests/test_snapshot_so.py` the reader restore bound goes 5.0 -> 7.5 s and its outer subprocess deadline 6.0 -> 9.0 s (about 1.5x the worst measured 5.2 s). Cause measured by the developer (`.devrun/so/facts/b06-fix/b06-breakdown.txt`): the venv Python 3.12.14 bundles SQLite 3.53.1, whose blocking TRUNCATE checkpoint against an active reader waits 4.4-5.2 s at `busy_timeout=2000`; system libsqlite3 3.54.0 waits 2.01 s; every other restore step <= 5 ms. Option B (bounded retry with `busy_timeout=0`, 2.07 s) changes a spec literal and is parked as an SO2 spec-amendment candidate. Supersedes the 5.0/6.0 s values of the 2026-10-14 b06 row. | User 2026-10-15 06:35: "ya, opsi A." Authority: user. |
| 2026-10-15 | SO Task 6 file-list extension accepted by the pm: fixture-only edits in `tests/test_foundation.py` (1 line), `tests/test_handover.py` (3 lines) and `tests/test_send.py` (resend fixture moved to project `p`), because D12 now refuses every projectless send and these baseline methods opened projectless conversations. Plan rev 3 treats the baseline table as guidance with recorded per-task exceptions; recorded in `.devrun/so/facts/task-06/baseline-updates-task-6.md`. No baseline identifier renamed, removed or skipped. Commit `d2f8957`. |
| 2026-10-15 | SO Task 7 developer is `kenari/mimo-v2-6-flash` (user 11:38 WIB). `kenari/deepseek-v4-1-flash` left Task 7 after two runs ended on the same provider error `upstream_rejected` ("the model's provider rejected the request"), 16 then 118 messages, no file written; cause not verified. Fresh-clone gate as for Task 6 (expect 762). |
| 2026-10-15 | Rule for headless runs on kenari (user 12:19 WIB): a run ending on `400 upstream_rejected` resumes once with `-c` after at least 5 minutes; a second failure moves the task to another model. Basis: offline log investigation (the 400 arrived 33-303 s after the request, request content clean, not tied to context size, not deterministic; Pi does not auto-retry 400). Exact kenari cause not determined. |
| 2026-10-15 | SO Task 9 onward: developer back to the §2.17 primary `kenari/deepseek-v4-1-flash` (the MiMo choice of 11:38 WIB covered Task 7; in Task 8 DeepSeek as shadow reached 766 OK in 41 min for $0.018 vs MiMo 72 min $0.25); MiMo stays the shadow; kenari `upstream_rejected` rule applies. |
| 2026-10-15 | SO Task 10 file list extended by the developer: `anjirlib/cli/main.py` and `anjirlib/api/ops_handover.py` for `anjir handover accept --seat SEAT [--actor ID]` (spec `docs/specs/2026-09-30-anjir-so-design.md:514`), `anjirlib/core/db.py` for the `party_scope` ContextVar (import rule F10). The plan Files list omits them; the spec requires them. Authority: pm. |
| 2026-10-15 | SO Task 11 file list extended by the developer: `tests/test_cli.py`, `tests/test_handover.py`, `tests/test_support.py` (baseline updates recorded in `.devrun/so/facts/task-11/baseline-updates-task-11.md`); `anjirlib/core/handover.py` needed no edit (its callback seam is re-bound at facade startup). First run and its one `-c` resume: first run ended on kenari `400 upstream_rejected` with no file written. Authority: pm. |
| 2026-10-15 | SO Task 12 changes `anjirlib/core/roster.py` (mutation table class a) but its steps name only a manual mutation; the developer brief requires the roster mutmut stanza as well (Task 3 procedure, survivors killed by strengthening existing methods or justified, count stays 782). Developer kenari/deepseek-v4-1-flash, shadow kenari/mimo-v2-6-flash (score only). | plan mutation table row `roster.py` + §2.3 | pm | `docs/process.md` §2.3 |
| 2026-10-15 | SO Task 12 file list extended by the developer: `tests/support.py`, `tests/test_config.py` (the roster mutmut `tests_dir`, strengthened in place), and comment-only rewording in `anjirlib/core/context.py` and `anjirlib/core/refresh.py` so the post-Task-12 `load_roster(` sweep has no hit in comments (no behavior change). The nine F12 snapshots were re-checked and stayed byte-identical. Roster mutmut: 611 mutants, 591 killed, 20 survived and justified (`.devrun/so/facts/task-12/mutmut-roster-task-12.txt`); the code review reads them. Run history: first run 30 min ended on an empty response with no file written; one `-c` resume 13 min ended on kenari `400 upstream_rejected`; one more `-c` after 5 min, 58 min, `OK`; total $0.066. | `.devrun/so/facts/task-12/DONE.md` | pm | `docs/process.md` §2.4 |
| 2026-10-15 | SO Task 13 developer kenari/deepseek-v4-1-flash, no shadow run (MiMo Task 12: 131 min, no DONE, $0.530; kenari week remaining Rp110k). The plan's H1 step (real installed hooks) is left out of the developer brief and runs at QA. | Task 12 scoreboard, capacity.sh 21:48 WIB | pm | `docs/process.md` §2.4 |
| 2026-10-15 | SO AC68 gate (`scripts/gate.sh so <so-13 clone> cb66035 789`, report `.devrun/so/facts/gate-cb66035aeecd-3.txt`): `RESULT: pass` (suite Ran 789, frozen pass) with containment override `override-task13-containment.txt` (47 paths, each with owner). The `run-start` stamp was stale (2026-10-14 11:10) and was set to the Task 13 run start (21:50:03 WIB). The developer broke its brief by writing 9 scratch/backup files under `/private/tmp` (mutation scripts, suite outputs, `protocol.py.bak` identical to the committed file); no product effect; deletion waits for the user's OK. Future SO developer briefs repeat that `/tmp` is outside the writable root; pm touches `run-start` before every developer run. | gate reports -1 (bad SCRATCH), -2 (fail), -3 (pass) | pm | `docs/process.md` §2.6 |
| 2026-10-16 | SO Codex handle rule: new Codex handles keep `codex-<native_id[-12:]>` (`sessions.handle_for`, baseline `_auto_name`; the first 8 hex chars of a UUIDv7 are a timestamp) while the 1->2 migration keeps `<harness>-<native_id[:8]>` (spec §3.13); spec §3.6 line 416 `codex-<thread8>` is read as this pair. Code review round 1 (first pass GLM 5.3 Flash + Opus, both `blocking` on B1) accepted except minor 5 (pre-existing); one fix run FIX-1, suite stays 789. | `docs/evidence/so/cr-1-pm-answers.md` | pm | `docs/process.md` §2.15 |
| 2026-10-16 | SO FIX-1 developer moved from kenari/deepseek-v4-1-flash to `openai/gpt-6.1-sol` through Pi (ChatGPT subscription): DeepSeek returned `400 upstream_rejected` after 33 s and again on the one `-c` resume after 5 min (`r-65410796ccac`, `r-f73e7bcb95ba`), no change made. Sol already developed Tasks 1-3 and is neither the first-pass (GLM 5.3 Flash) nor the code-review (Opus) model; QA must use another model. | kenari upstream_rejected rule (2026-10-15) | pm | `docs/process.md` §2.15 |
| 2026-10-16 | SO code review closed: round 3 (delta FIX-2 `142108d..79804b1`) ran on `openai/gpt-5.6-terra` through Pi (`r-bb6445057d9c`, 2.3 min) after the recorder refused a third Opus run (rule `claude-after-ok`, Opus round 2 `OK` `r-369987163cdb`): `OK`, all four round 2 findings resolved and pinned. pm gate on `79804b1`: Ran 789, frozen pass (`gate-79804b1fb816-2.txt`, override `override-fix2-containment.txt`). Next: QA. | `docs/evidence/so/cr-3-terra.md` | Code Review seat (verdict), pm (record) | `docs/process.md` §2.15 |
| 2026-10-16 | SO QA closed except H1: QA round 2 (delta, Luna Maya seat on `openai/gpt-5.6-terra` through Pi, `r-7dd3356e576d`, 3.0 min): `OK`; AC43 and AC68 verified with the default temp directory; round 1 finding 1 resolved (pm brief error: TMPDIR inside the checkout). Open before Task 14: the H1 real-harness check (pm, plan Task 13). | `docs/evidence/so/qa-2-terra.md`, `qa-1-pm-answers.md` | QA seat (verdict), pm (record) | `docs/process.md` §2.15 |

## Plan ambiguities

Verbatim `.devrun/so/plan-ambiguities.md`; its task-local completion statements are historical developer reports, not independent acceptance. In particular the Task-13 H1-not-run statement is followed by the later partial operator evidence summarized above.

# Task 1 plan ambiguities

## First statement no-op
Question: plan line 94's relocation past the first schema statement cannot change a snapshot-eligible ledger because sessions already exists.
Answer: pm ANSWERS.md 2026-10-14 19:40 WIB authorizes option 1: interpret it as the first effective schema change; require comparison of copy schema/data/version, not an order spy.
Status: read and applied to the intended mutation.

## Second-source transaction isolation
New question: even after effective DDL, the second source sees the old committed schema, so simple relocation within BEGIN IMMEDIATE cannot make the copy differ. Reproduction output: facts/task-01-order-probe.txt. Follow-up QUESTIONS.md requests authorization either to commit the DDL before copying in the mutation, or to change its required failure assertion. Resolved by pm ANSWERS.md round 2, 2026-10-14 21:10 WIB: scratch mutant must commit the first effective DDL, begin another immediate transaction, then copy and finish the stage. This intentionally breaks atomicity and must fail b07's copy comparison; production ordering remains unchanged. Probe evidence remains facts/task-01-order-probe.txt. Authorized mutant completed: b07 failed on saved-copy comparison (plus rollback assertions), then passed after revert; see facts/task-01-mutation.txt.

## Whole-suite step
Three named methods green; both mutants killed and reverted. Full suite discovered 726 but failed (10 failures, 19 errors). QUESTIONS.md records the contained TMPDIR/enclosing-Git fixture issue, missing support import, and unnecessary version-1 lock/exit-code change, with proposed scoped corrections. Resolved by pm ANSWERS.md round 3, 2026-10-14 21:15 WIB: run suite with default tempfile environment (test-created temporary fixtures are exempt from developer-file containment); add module-level import support; in connect skip stage for nonzero user_version while retaining locked version reread at zero. All three corrections applied. facts/task-01-round-3-focused.txt has four one-method passing runs. facts/task-01-suite-round-3.txt reports 726 tests, OK, exit 0. b07 mutant rerun after the fast-path change was killed and reverted, then passed; appended to facts/task-01-mutation.txt. No unresolved questions.

## Round 4 fresh-clone fixture correction
Source: pm ANSWERS.md round 4, 2026-10-14 21:35 WIB. PM gate found the three new methods require ignored .devrun/so to exist. Authorized test-only fix applied: default TemporaryDirectory() in all three methods; remove SCRATCH constant. Focused commands each pass one test; full suite 726 tests OK (facts/task-01-round-4-focused.txt and facts/task-01-suite-round-4.txt). Earlier developer results are retained; DONE.md appends Round 4. Await PM fresh-clone gate, not developer acceptance.

## Task 2 checkpoint deadline and replacement sidecars
Plan line 109 requires b06 outer timeout=3.0; spec lines 671-675 require busy_timeout=2000 and active-reader pending success. First run timed out inside the checkpoint; bounded diagnostic in facts/task-02-reader-timeout.txt. QUESTIONS.md requests diagnostic/contract direction. Replacement copy counts also match WAL/SHM auxiliaries; proposed ledger-only counting pending direction. Stopped, no full-suite or mutation evidence yet.

### Task 2 resolution (pm ANSWERS.md round 1, 2026-10-14 21:58 WIB)
Q1: keep production busy_timeout=2000 and TRUNCATE exactly; b06 outer timeout alone becomes 6.0s, restore elapsed must be <=5.0s and printed. Applied; final measured b06 restore 3.282s, focused method OK. b03/b05 remain at 3.0s outer timeout.
Q2: count replacement ledger files excluding WAL/SHM auxiliaries; never unlink those files. Applied ledger-only counting to b03/b11/b12; same filter applied to b12 post-migration pre-so count after its remaining sidecar-only count failure. No production change for Q1/Q2.
Evidence: facts/task-02-focused-final.txt (seven one-method OK runs), facts/task-02-mutation.txt (both mutants killed, reverted, green reruns), facts/task-02-suite.txt (733 tests OK). No unresolved questions; original question retained by pm as QUESTIONS-round1.md.

## Task 3 AC5 profile split (pm ANSWERS.md round 1, 2026-10-14 22:12 WIB)
Authorized option 1: c05 tests effective seat expertise, actor persona and retained profile text as configuration data, plus all nickname fallbacks and example schema. Actual delivered-profile text belongs to Task 11 AC39/t28; no CLI profile, occupancy or binding changes in Task 3. Applied in tests/test_config.py. All five named methods fail before implementation (missing config import) and pass afterwards. Evidence: facts/task-03-before.txt and facts/task-03-focused-final.txt.

## Task 3 mutation setup failure
First exact config mutmut command exited 1 before tests because also_copy of tests/support.py had no mutants/tests parent directory. Output: facts/mutmut-config.txt. QUESTIONS.md requests authorization to copy the scratch tests directory instead and rerun the unchanged tool/version/command; stopped pending answer. Roster mutation/manual mutation/full suite remained pending at that stop.

### Task 3 resolution (pm ANSWERS.md round 2, 2026-10-14 22:22 WIB)
Authorized the established scratch form `also_copy = ["anjir.py", "anjirlib/", "tests/", "testdata/", "roster.example.toml"]`, retaining exact paths_to_mutate/tests_dir and tool/version/command. Applied to both scratch configs. Both commands succeeded. Tests strengthened within the same five methods; generated scratch mutants/ removed before fresh reruns to avoid stale cached results. Final config: 216 total, 212 killed, 4 individually justified equivalents. Final roster: 467 total, 440 killed, 27 individually justified equivalent/diagnostic-only survivors; zero uncovered mutants. Complete dispositions and raw-output pointers: facts/mutmut-config.txt and facts/mutmut-roster.txt.

### Task 3 compatibility and completion
Baseline TestRoster.test_valid_file retains identifier and legacy intent, adding only actors/expertise expected fields per spec §3.2; recorded in facts/baseline-updates-task-3.md. Initial whole suite (738 methods) exposed two team-only warning regressions because the old warning wrapper now validated team early. Preserved the legacy wrapper's separate team validation/display until Task 12 by omitting team only in that wrapper; strict load_roster/effective still validate the full schema. No extra baseline assertions or snapshots changed. Final suite: 738 tests OK (facts/task-03-suite-final.txt); five named focused commands each one test OK. Manual example missing-model mutant fails c05 with model field diagnostic, restored and c05 green (facts/task-03-mutation.txt). No unresolved questions. Separate review/PM acceptance remain pending.

## Task 4 project-error sites and origin pairs (pm ANSWERS.md round 1, 2026-10-15 00:33 WIB)
Q1 seat-run exit 2: authorized option 1 — `seat_recorder.run_seat` resolves the project before its `try`, catches `AnjirError`, prints `anjir: <ex>` to stderr and returns 2 with no run row; `cli/main.py` untouched. Applied; t14 asserts the CLI exit 2 and no `seat_runs` row. This file-list extension is recorded in DONE.md assumptions.
Q2 doctor origin pairs: authorized option 1 — `views.origin_pairs(conn)` added in Task 4; t13 asserts every recorded pair on every call; `anjir.py` untouched (doctor rendering joins Task 12).
Q3 confirmed: `sessions.resolve_project(conn, cwd)` updates the pointer best-effort and never writes on a read-only path; views/recorder pointer wiring moves to Tasks 9/12. The strict `project.toml` parser lives in `sessions.py` (frozen F6 import rule); no `config.py` edit. `timeout=10` accepted.
Applied to `anjirlib/core/sessions.py` (identity/normalization/pointer/origin), `protocol.py` (gate fail-open catch), `handoffs.py` (resolve_project at write/list), `views.py` (`origin_pairs`), `seat_recorder.py` (exit-2 project error). Four named methods fail before and pass after; both manual mutants (bypass index check, persist credentials) killed and reverted. Whole suite 742 OK (facts/task-04-suite-final.txt). No unresolved questions.

## Task 5 seat migration 1->2 and concurrent transition safety

No unresolved questions. Six named methods (`test_m01`..`test_m04`, `test_b08`, `test_b09`) and the
four Task-5 baseline methods are green (`facts/task-05-after.txt`); the whole suite is 748 `OK`
(`facts/task-05-suite.txt`). Three manual mutants killed and reverted (`facts/task-05-mutation.txt`).

Assumptions and decisions taken inside Task 5 (no plan/spec ambiguity required a QUESTION):

- **Migration scope is the installation roster (effective with no project), not per project.** §3.13
  step 1 says S = installation seats "at that moment"; the plan's interface is
  `occupancy.migrate_seats(conn, effective)`. The migration therefore reads `config.effective(conn, None)`
  for S, then resolves each seated session's project selection separately for the actor/hash and the
  selected-out diagnosis. The `test_m01` fixture deliberately selects out seat `excluded` so the
  distinction is exercised (S includes it; the project selection removes it; the occupancy is retained
  with a null actor and counted as `excluded`).
- **A new `db`-level hook-suppression flag.** D14 says hooks suppress the deferred warning. The only
  hook entry points that open the ledger are `handoffs.session_start_main` (SessionStart) and the CLI
  `codex-stop` branch; both now bracket `db.connect` in a `db.suppress_deferred_warning()` window.
  `handoffs.py` gained a small `_deferred_suppressed()` context manager (stdlib + its four existing
  collaborators only, so the F10 import scan still passes). `register` is not treated as a hook here:
  it is also the user-facing command and the spec's once-per-process warning is desirable there.
- **Version-1 normalization.** A version-1 ledger copied by an earlier build (or a minimal Task-1/2
  fixture) may lack SO schema. `migrate_seats` runs `db.normalize_v1_schema` (the same idempotent
  schema+column application as the 0->1 stage) inside its `BEGIN IMMEDIATE` before mapping. This is
  why the extra `conversations`/`sessions` columns appear in `db.MIGRATIONS`.
- **Empty/fresh installs record no `seat_migration` event.** A brand-new `:memory:`/empty ledger has
  nothing to map; writing a `seat_migration` event there broke three `tests/test_db.py` characterization
  methods (`test_tx_rolls_back_on_error`, `test_event_detail_is_json`, `test_readonly_falls_back_to_immutable`),
  which assert the exact first event/row. The event is now written only when some count is nonzero.
- **Read-only three-state lives in `occupancy.readonly_decision`, consulted by `db._readonly_guard`.**
  This keeps the D14 rule (version 1 with an invalid roster is not refused) in one place and makes the
  "skip deferral" mutant kill both `test_m02` and `test_m03`.
- **`test_b07`/`test_b12` version assertions moved from 1 to 2.** A writable connect now continues
  past 1 into the seat migration (§3.13). Their old-ledger/copy/rollback intent is unchanged; recorded
  in `facts/baseline-updates-task-5.md`.
- **Pre-existing flake, not Task 5.** `test_b06_reader_restore` (Task 2's 5.0s reader-restore bound)
  fails intermittently at HEAD too; recorded in `facts/task-05-flake-b06.txt`, not fixed here.

## Task 6 party addresses, centralized session lookup, and send scope

No unresolved questions. Five named methods (`test_t15_party_grammar`..`test_t19_party_view_centralization`)
and the Task-6 baseline methods are green (`facts/task-06-focused.txt`, `facts/task-06-baseline-focused*.txt`);
the whole suite is 753 `OK` (`facts/task-06-suite-final.txt`). Two manual mutants killed and reverted
(`facts/task-06-mutation.txt`). Baseline fixture updates recorded in `facts/baseline-updates-task-6.md`.

Assumptions and decisions taken inside Task 6 (no plan/spec ambiguity required a QUESTION):

- **Project ids in the new fixtures are ≥2 characters.** `test_t15` uses `pp`/`qq` because the §3.4/§3.2
  project-id grammar is `^[a-z][a-z0-9-]{1,31}$`, so a one-character id such as `q` is not a valid project
  and `config.effective` silently returns no selection for it. This is spec conformance, not a fixture quirk.
- **`outbox-write --to` is resolved at drain time (§3.5).** `_drain_outbox` now calls
  `occupancy.resolve(conn, t, sender["project_id"])` on each recipient before `send.send`, so a Codex
  outbox record naming a bare seat stores the recipient address. `F9_CORE_ALIASES`/`F9_COLLABORATORS`/
  `F9_DRAIN_PAIRS` in `tests/test_outbox.py` gained the `occupancy.resolve` collaborator pair (test-only).
- **`send.send` keeps taking party keys; the boundary callers resolve.** `send.send` still calls
  `sessions.get_session` per recipient (now party-key aware). The CLI send arm, the send API and the
  outbox drain call `occupancy.resolve` first, which is where the §3.5 CLI/API/drain resolution belongs.
- **`sessions._view` is a dict, not a sqlite3.Row.** `get_session`/`find_session`/`session_by_native`
  now return a dict of the sessions columns plus `handle`/`name`/`occupancy`/`seat`. sqlite3.Row supports
  `row["col"]` and `row.keys()`, so existing consumers keep working; the F6 import/identity proofs pass.
- **`views.py` and `roster.py` keep their direct `sessions WHERE name` reads.** The plan stages exactly
  `handover.py`, `roster.py`, `views.py`, `api/ops_handover.py`, `api/ops_handoffs.py` as the remaining
  direct-query sites for Task 12; t19 pins that allow-list.
- **`handover.py` is not touched in Task 6.** It is not in Task 6's Files list; Task 10 owns handover's
  `resolve_handle` wiring and name-is-seat replacement. Task 6 delivers `occupancy.resolve_handle` and
  pins it in t16.
- **`test_outbox.py:test_outbox_new_existing_conv_fails_without_opening` identifier.** The plan's Task-6
  row writes this method as `..._without_opening`; the actual baseline identifier is
  `test_outbox_new_existing_conv_fails_without_sending`. The identifier was kept unchanged (Global
  Constraints forbid renaming a baseline identifier); the plan's row is a naming slip.

## Task 7 actor selection and model-bound session occupancy

No unresolved questions; no QUESTIONS.md was written. Assumptions taken inside the task (plan/spec
interface named, detail left to the developer):

- **Handle storage lands in Task 7, handover's name-is-seat stays until Task 10.** The Task-7/8
  baseline row requires the six methods to assert handle storage + party/address lookup now, so
  `register --name <seat>`/`name ... <seat>` route through `occupancy.occupy` in one transaction
  with the row keeping the session handle (§3.6). `handover accept` keeps its `sessions.name` bind
  (Task 6/10 ownership: handover's name-is-seat replacement is Task 10's t24/t25) and receives the
  Task-7 correction only through `_bind_session -> on_bind`; `handover.py` and `anjir.py` therefore
  needed no edit.
- **A bare seat id in `get_session`/`find_session` resolves its active occupancy** when no row
  holds that name (legacy `sessions.name` rows keep the exact old lookup first; several projects ->
  the most recent active occupancy). §3.5 fixes this lookup only for seat addresses; the fallback
  keeps `_deliver_seat_handoff`/`_send_profile` (called with the bare requested NAME, their
  `_seat_of` gate is Task 10's contract) resolving the seated holder under handle storage.
- **Run coverage in t01-t08 is the shared pure selector plus the existing recorder validation.**
  `seat_runs.actor/seat_address`, the no-actor refusal/override and the gap lines are Task 9
  (r01-r03; Task 7's Files list excludes seat_runs/seat_recorder), and the doctor's emptied-list
  finding is t32 (Task 12); t06 pins the configuration fact behind it.
- **`sessions` reaches `occupancy` through `db.occupancy_module()`.** The frozen F6 scanner
  (`scripts/verify_frozen_items.py`, byte-identical to e0129c1, still `OK`) pins sessions' import
  allow-list, while spec §2/§3.6 require the call-time `occupancy.on_bind` seam; `db` already
  bridges occupancy at call time (`connect`, `_readonly_guard`), so the new bridge honors both.
  The register CLI passes `--actor` positionally to keep the frozen adapter-passthrough assertion.
- **`on_bind` scope:** Task 7 delivers the known-model correction; the /clear continuation and the
  `project_changed` release (§3.6) return early and are Task 8's t22.
- **t06's selection pointer id is `pp`** because §3.2 validates a pointer file id against the §3.4
  grammar, which the one-character fixture id `p` fails; the rest of the suite keeps `p`.
- **API `register` with a seat name takes the seat too** (shared `register_claude` seam); no
  baseline exercises it (the API fixture is projectless with no served roster, so its `name: "pm"`
  stays a non-seat bind), and API register still performs no profile/handoff side effect.

## Task 8 occupancy lifecycle, continuation and provenance-safe state

No unresolved questions; no QUESTIONS.md was written. Assumptions taken inside the task (plan/spec
interface named, detail left to the developer):

- **The start-command seat line is gated on the requested NAME and printed between the handle and
  the profile line.** §3.6 fixes "First stdout line = handle; a seat command also prints
  `seat <address> actor=<id or ->`, then the profile result line". A seat command is a command that
  was given `--name`/a NAME (`register` without `--name` prints only the handle, keeping
  test_cli's exact-stdout baseline); the actor comes from the active occupancy row of the party
  view through the new `occupancy.seat_line(conn, view)` helper (None -> `-`).
- **Start commands gate on installation-seat membership, not project-effective membership.**
  `register_claude` and the CLI `name` arm now route any NAME that is an installation seat through
  `occupy`, which refuses a seat outside the caller project's selection with the exact §3.5/AC28
  message (`ba is not a seat of project qq`); before, `is_seat(project, name)` fell into the
  non-seat branch and stored the seat id as a handle. `occupancy.is_seat` is kept (public seam) but
  is no longer the start-command gate. A missing/invalid roster still falls into the plain-name
  branch (§3.2 non-blocking plain-name operation), unchanged.
- **The non-seat release is `upsert_session(release=True)` and runs after `_bind_session` inside the
  same transaction.** After (not before) the bind, so a /clear-style bind that both reuses the
  socket and asks for a non-seat NAME releases the continuation successor the same bind started;
  the §3.6 named reason is `released`. `register` without `--name` and every hook bind pass
  `release=False` (default).
- **`on_bind` order is continuation -> project release -> known-model correction,** and the
  project check moved ahead of the unknown-model early return so a changed/null project always
  ends the occupancy (invariant 5, §3.4 ceiling (c)), even when the bind stores no model. The
  /clear successor copies actor/address, stores the new identity and the newly recorded model with
  `started_by continued:<old>`; the correction may then act on that successor in the same
  transaction. The stderr line uses §3.4 `project_key`: explicit id, first 12 characters of a
  40-hex sha, `none` for null.
- **t21's no-active-seat-UNIQUE metadata check permits exactly one unique index: the `id` primary
  key.** `id TEXT PRIMARY KEY` materializes `sqlite_autoindex_occupancies_1` as a UNIQUE index, so
  AC32's assertion is scoped to "no unique constraint whose columns are not exactly `id`" plus no
  table-level `UNIQUE` and no `CREATE UNIQUE INDEX` SQL on `occupancies`. The plan's mutation
  (adding `occupancies_active_seat ... WHERE state='active'`) is killed by it.
- **t21 and t23 include the §3.6 seat-line assertion for their CLI takes** (the plan's "expected
  before code" reason, `session name replacement behavior conflicts with seat occupancy lifecycle`,
  plus the start-command output this task adds); their remaining cases (liveness branches, schema
  metadata, OR IGNORE/notices rollback) were already reachable through Task 5-7 seams.
- **The notices-conflict rollback surfaces as CLI exit 1.** `main` maps `sqlite3.Error` to
  `anjir: <msg>`/1 (existing contract); t23 asserts that exit plus full rollback of the bind.
- **`db.py` and `views.py` (in Task 8's Files list) needed no change:** the schema already carries
  no active-seat unique index, and no Task-8 view/liveness site changed (liveness already resolves
  seat parties through `sessions`).
- **No baseline test changed** in Task 8 (only a new test class plus the Task-7 `ActorBase.register`
  test helper gained a `socket`/`--name`-optional form); no `baseline-updates-task-8.md` is needed.
  The Task-7/8 ownership-row methods were run focused and stay green
  (`facts/task-08-baseline-focused.txt`).

## Task 9 headless run actors, context pointers and recorder contract

No unresolved questions; no QUESTIONS.md was written. Assumptions taken inside the task (plan/spec
interface named, detail left to the developer):

- **The quoted no-actor and exemption lines are full stderr lines, not `anjir:`-prefixed lines.**
  §3.7 spells the refusal as `anjir: seat-run: refused: no-actor: <explanation>` and the existing
  `not started; --override REASON starts it` line keeps its `anjir: seat-run:` prefix, but the
  override no-character line is quoted bare as `seat <seat> model <model>: no actor recorded
  (--override)` and the three gap lines as `no project: ...`, `roster.toml invalid: ...: no actor
  recorded`, `seat <name> is not a roster seat of this project: no actor recorded`. The tests assert
  those three exact bare lines; if the intent were an `anjir: seat-run:` prefix they would change.
- **The no-actor rule is appended after the existing PX7 rules and shares their refusal/override
  path.** `rules` order is `no-project`, the PX7 guard rules, then `no-actor`; a refusal prints one
  line per rule and the existing final line; an override stores `<rules>: <reason>` (so a no-actor
  override stores `no-actor: <reason>`) and prints the overridden rule line plus the bare
  no-character line. This matches "append no-actor after existing guards" and keeps
  `tests/test_seat_runs_process.py`'s ordering assertions.
- **The suggested actor id is fresh per refusal** (`a-` + 12 hex, `seat_runs.suggested_actor_id`),
  and the suggested entry's `name` is the run's seat name, per "Use a valid new id ... so the
  suggested entry can be applied".
- **The recorder suppresses the process's general deferred-migration warning while it opens the
  ledger**, so the invalid-roster gap line is the only roster error printed ("do not print that
  error twice"). Only `run_seat`'s own connect is bracketed; other commands keep the warning.
- **`--harness-ref` is parsed as a repeatable append and a second occurrence is refused in the CLI
  arm** before `run_seat`, matching "single-occurrence"; `run_seat(..., harness_ref=...)` validates
  the value (non-empty one line, no NUL/CR/LF, <=4096 characters) as the plan's interface requires.
- **`runs=<n>`/stale/context read helpers live in `seat_runs`/`views` but are not yet wired into the
  CLI roster/doctor rendering.** §3.12 says roster seat lines append `runs=<n>` and doctor prints
  findings; the plan's Task 9 Files list adds `views.py` for the pointer read model, while
  `roster_data`/`whoami_data`/doctor rendering are Task 12's (§3.12 is Task 12's acceptance).
  Task 9 therefore delivers the non-mutating read helpers (`seat_runs.open_run_counts`,
  `seat_runs.stale_open_runs`, `views.stale_open_run_findings`, `views.seat_run_counts`,
  `views.context_pointers`, `views.context_pointer_warnings`) that Task 12 consumes; t10 asserts
  them directly through the module entry points. `views.context_pointers` reads `lineages`,
  `seat_runs` and `handoffs` only; no direct `sessions WHERE name` query is added.
- **`views.context_pointer_warnings` treats a non-absolute `harness_ref` as opaque** and never
  checks its existence; an absolute path that is gone is a warning. This is the §3.7 "existence is
  checked only when it is an absolute filesystem path, otherwise displayed as a harness id" rule.
- **No baseline identifier was renamed or removed.** Four baseline methods changed assertion text
  under the §3.7 start-line and nullable-column rules, recorded in
  `facts/baseline-updates-task-9.md`; the whole suite is 773 `OK`.

## Task 10 project-scoped handover and connection-scoped handoffs

No unresolved questions; no QUESTIONS.md was written. Assumptions taken inside the task (the plan/spec
name the interface, detail left to the developer):

- **The party-scope ContextVar lives in `db`, not `occupancy`.** Spec §3.9 says `occupancy.party_scope(conn)`
  establishes the call scope and `handoffs._seat_of` reads only it. The frozen F10 import rule permits
  `handoffs` to import only adapters/db/errors/roster/sessions, so the storage is `db.party_scope` (a
  `contextvars.ContextVar`) and `occupancy.party_scope(conn)` sets/resets it from
  `config.effective(conn, None)`. `handoffs._seat_of` reads `db.party_scope.get()` and returns None when the
  scope is absent or the name is not a `<seat>@<project>` address whose seat part is scoped.
- **`handovers.seat` stores the address; offer/accept/cancel take the caller-project address.** The CLI/API
  keep their bare `--seat SEAT` argument; the core derives `<seat>@<caller project>`. `--to`/`--backup` go
  through `occupancy.resolve_handle`; the offer refuses a `--to` handle that already holds an occupancy and
  a seated backup is permitted at offer time but refused at accept.
- **Accept binds the receiver under its own handle.** Spec §3.8: "No session rename". `_accept_run` ends the
  sender's occupancy `handover:<id>`, re-binds the receiver under `me["handle"]` (recording its model), and
  starts the receiver with `occupy(..., started_by=handover:<id>)`. The receiver's recorded/live model
  drives the D4 actor; an explicit `--actor` is threaded through `handover_accept`/`handover_accept_data`
  and the new CLI `handover accept --actor` and API `actor` field.
- **`_accept_refusal` gained `conn`.** It reads the caller-project effective roster (for the invalid-roster
  refusal) and the party-view occupancy (for "you hold seat"); the sender check is retained. The
  `TestHandoverAccept` baseline methods were updated accordingly (§3.2/§3.8).
- **Handover notices display the seat id, not the address.** Spec §3.5's display rule renders `<seat>@<p>`
  as `<seat>` in the viewer's project; the notices target the sender/backup in the offer's project, so
  `_display(offer)` strips the project. Status/attention (Task 12's render) currently show the raw address;
  the `TestHandoverStatus`/`TestHandoverStructural` baseline assertions were updated to `pm@p`.
- **`refresh_main` reads `config.effective(conn, caller_project)` and the party view.** It no longer calls
  `roster.load_roster()` or `sessions.name`. The held seat must be an effective seat of the caller's
  project; an effective roster error refuses with `refresh: roster invalid: ...`, a non-effective seat with
  `refresh: session <handle> holds no seat`, and a different seat with the existing code-4 refusal.
- **`pm_refresh_gate` reads the party view plus `config.effective`.** It requires `row["seat"] == "pm"`
  (an active occupancy), not `row["name"] == "pm"`; the malformed-roster and unavailable-measurement
  fail-open lines and the measured threshold refusal are unchanged.
- **`context.py` and `refresh.py` import `config` directly** (not `roster`) so the effective-only read rule
  holds; `config` is a core collaborator with no frozen import restriction on those modules.
- **`handover.py`'s last direct `sessions WHERE name` reads were routed through `sessions.find_session`**
  (AC30), so `PARTY_NAME_SITE_ALLOWLIST` in t19 drops `anjirlib/core/handover.py`. `api/ops_handover.py`
  and `api/ops_handoffs.py` keep their identity checks until Task 12.
- **`anjir.py` needed no change.** `_seat_of` and the handover names were already re-exported by identity;
  the `_send_profile` move is Task 11.

## Task 11 profile delivery and occupancy provenance

No unresolved questions; no QUESTIONS.md was written. Assumptions taken inside the task (the plan
and spec name the interface, detail left to the developer):

- **`send_profile` resolves the seat through the effective configuration of the session's project.**
  §3.10 says `occupancy.send_profile(conn, address, adapters=None)` "preserving its return/event/
  delivery contract". The old CLI function read the raw roster via `core_roster.load_roster().get(name)`
  (an installation-wide name lookup); the new owner must not read the roster directly (SO §2), so it
  reads `config.effective(conn, view["project_id"])` and takes the seat by the party view's `seat`.
  A party address resolves the active occupancy's session through `sessions.get_session`.
- **The delivered header uses the §3.2 display nickname and the address display.** The spec fixes the
  header `[anjir profile seat=<display address>]`; for the local delivery point the display address is
  the seat id (the address's project is the viewer's project), so the header is unchanged from C1.
- **The `character` line is the occupancy actor's persona, omitted when the actor is null.** The seat's
  own `character` is not used for the profile (the spec says "actor persona when present"). The
  `expertise` line is emitted only when the effective seat list is non-empty, comma-separated.
- **The invalid-roster path is unchanged in wording.** The old function caught `RosterError` from the
  roster and printed `profile for seat <name> not delivered: roster invalid: <e>; run anjir whoami`;
  the new function reads the non-blocking `roster_error` from `config.effective` and prints the same
  text, recording `profile_failed`.
- **Provenance is computed at write time, not stored by a second column on the session.** `messages.
  sender_occupancy` and `handoffs.author_occupancy` are nullable TEXT columns added through the
  checked `MIGRATIONS` list and the fresh-install `SCHEMA`; the value is `occupancy.occupancy_id_for`,
  a lookup of the party's active occupancy (an address by seat/project, a handle through its session).
  Notices use the reserved sender `anjir`, which has no session row, so their provenance is null.
- **No profile on correction/continuation/migration.** `on_bind` is unchanged; the new `send_profile`
  is only called from the CLI register/name arms and the handover accept step, exactly the §3.10
  delivery points. t28 asserts this directly and by AST.
- **`occupancy_id_for` tolerates a pre-SO ledger.** Like the other occupancy read helpers, it catches
  `sqlite3.OperationalError` (missing table) and returns None.
- **Baseline updates.** Three baseline methods changed assertions/support only, identifiers kept, per
  §3.10/R14: `test_cli.TestCliStructural.test_f13_cli_imports_layering_and_bindings`,
  `test_handover.TestHandoverStructural.test_f11_facade_identity_and_callback_bindings`,
  `test_support.TestFacadeGuardMap.test_each_map_owner_defines_and_facade_reexports`. Recorded in
  `facts/baseline-updates-task-11.md`. Whole suite 780 `OK`.

## Task 12 effective-project views, API wire data and doctor findings (pm, from DONE.md assumptions, 2026-10-15 21:55 WIB)

- `tests/test_config.py:test_c05_display_expertise` was updated in place (identifier kept, §3.12/R16 recorded in `baseline-updates-task-12.md`); it is the roster mutmut `tests_dir`.
- `roster.roster_data`/`whoami_data` still raise `RosterError` on an invalid roster; the API operations catch it and return the §3.12 non-blocking result.
- The F12 rich fixture has a served project/occupancy; all nine `testdata/f12_s*.txt` snapshots stayed byte-identical.
- `occupancy.doctor_findings` duplicates the small transcript/log/origin scans instead of importing `views` (F12 import-direction rule: no other core module imports `views`).

## Task 13 six-project proof, concurrency, frozen inventory and final test-count gate

No unresolved questions; no QUESTIONS.md was written. Assumptions taken inside the task (the plan and
spec name the interface, detail left to the developer):

- **The scenario builder pins the project resolver.** `tests/test_multiproject.py:ScenarioBase` patches
  `sessions.resolve_project` the way the Task 6–12 fixtures already pin a fixture project, because the
  §3.4 id grammar needs a tracked `.git`/`project.toml` that a disposable fixture need not carry. Every
  seat/route/isolation assertion is read through the real public seams (`anjir.main(["register", ...])`,
  `sessions.get_session`, `config.effective`, `anjir.send`, `protocol.gate`, `anjir.write_handoff`,
  `core_handover.*`).
- **"Same actor entry across projects" (AC48) is asserted structurally**: the same roster entry id, a
  byte-equal entry dict from both projects' `config.effective`, and byte-equal delivered profile text
  for both ba sessions — not merely equal free text.
- **s04's D10 assertion** is the absence of any `single`/`pool`/`cardinality` column on `occupancies`
  and `seat_runs`, no `seat_runs` rows in the scenario, and no live-refusal assertion inside the file;
  the live refusal stays in `test_t21` (AC51: the scenario neither requires nor forbids parallel
  occupancy of one address).
- **t33 instruments roster writes** with a `builtins.open` spy across register/bind/take/effective/
  doctor/migration and then structurally reviews that only `config.py`/`roster.py`/`occupancy.py` call
  `load_roster` (the Global Constraints post-Task-12 sweep). The frozen scanner prints `OK: 15 frozen
  items byte-identical to e0129c1`; the owner map needed no addition, so
  `scripts/verify_frozen_items.py` is unchanged.
- **t34 reads the same `occupancy.normalize_model` examples** for session/run/`--actor`, and proves the
  PX7 `seat_runs.guard_rules` comparison stays model-based (same actor/different model separates;
  different actors/same exact model separates) and project-scoped.
- **H1 was not run** (installed Claude/Codex hooks in a disposable project): the brief assigns it to QA
  outside this clone and forbids touching installed hooks, `~/.claude`, `~/.codex` or `~/.anjir`.
- The six worker subprocesses run with the harness marker names removed from the inherited environment
  (the suite's own shared isolation), so no live anjir session is touched.

## Fix cr-1-opus.md round 1 (FIX-1)
Ambiguities: none. Binding cr-1-pm-answers.md applied; minor 5 unchanged, N1 record-only. Scoped legacy bare lookup receives an optional recorded/conversation project; absent project is vacant. Profile/handoff callers now use their runtime/address or known native project instead of global bare fallback. Diagnostic compatibility names alias occupancy-owned implementations. Baseline updates recorded in facts/baseline-updates-fix-1.md. Suite 789 OK; mutmut roster 607 total / 589 killed / 18 individually justified survivors; manual B1/M1/M2/N3 mutants killed and restored. Independent PM/reviewer acceptance pending.


## H1 update (2026-10-16 05:57 WIB)

Codex side run after the user's OK (05:51 WIB): interactive Codex 0.162.1 in a private tmux, disposable `CODEX_HOME`, SessionStart and Stop hooks pointing at the SO code, private ledger. Seat `ba` (actors `a-terra`, `a-sol`) taken by a `gpt-6-sol` thread selected `a-sol`; one profile delivered into the Codex pane; later Stop-hook binds started no occupancy and sent no profile. Evidence `.devrun/so/facts/h1-real-harness.txt`. With the Claude side (registration, resume, mismatch refusal, live handover accept) H1 is closed; a known-model actor correction was not observable on either harness because both report the model at the first bind (pinned by `test_t08`). The disposable `auth.json` copies were removed after the run.
