# PI1 — Pi day-0: a Pi session talks with anjir both ways: design note

Revision 4 (2026-10-15 12:55 WIB, pm on Opus). It answers note review round 3 (`docs/evidence/pi1/note-review-r3-mimo.md`); revision 3 (`8ef40ce`, `f63e62d`) answered round 2 (`blocking`, `docs/evidence/pi1/note-review-r2-mimo.md`); revision 2 (`868579a`) answered round 1 (`docs/evidence/pi1/note-review-r1-mimo.md`). The table is in "Review rounds".

## In plain words

Pi becomes an anjir harness next to Claude Code and Codex. A Pi session registers itself with anjir when it starts. It receives anjir messages as new turns and answers with `anjir send`, with no human passing text along. anjir reached this goal for Claude Code and Codex on its own day 0.

The Python core of anjir stays the source of truth. Pi gets one small extension written with its SDK. Nothing else from anjir is rebuilt in TypeScript in this slice.

PI1 builds on the Seat/Occupancy slice (branch `so`), which is rebuilding session registration and caller identity right now. PI1's spec and plan are written once this note passes its review; its code starts from the `so` result.

## Sources

User words, pm session e7d54267, 2026-10-15:

- **11:09 WIB, background:**
  - The pm seat only fits Claude Code today; the Codex trial failed.
  - The CC pm cost is high: an expensive model, large startup overhead (system prompt, plugins) and wasteful cache. The subscription dropped from Max 20x to Pro.
  - The user chose Pi over OpenCode v2 because it is light and plain, has an SDK, and builds everything as extensions and MCP.
  - The harness spike (`docs/evidence/spike-harness-pm/DECISION.md`) decided no primary harness (NO-PRIMARY, `:111`). It left the harness choice to the user. It recorded Pi's lower token overhead (OpenCode about 3.1x Pi), the only valid behaviour split (S5: Pi 2/3, OpenCode 0/3), and that Pi has no built-in containment.
  - The goal: "bukan mentah-mentah membangun ulang apa yang sudah ada di anjir cc ke pi, tapi melakukan optimisasi dari apa yang sudah berjalan di anjir untuk diimplementasikan di pi melalui sdk", without making Pi "gemuk".
  - With the pm on Pi, Opus as co-pm in CC for gate judgement gets closer.
  - "awal membangun anjir jauh lebih mudah karena target awalnya hanya sesi antar harness bisa \"ngobrol\" 2 arah tanpa ada hitl".
- **11:22 WIB, option 2:**
  - The pm owns anjir-pi in parallel with anjir CC. The VPS Pi session becomes passive (QA/BA/probes on pm briefs).
  - The pm picks the model in Pi by grading (OpenAI Luna, Terra, Sol, Astra, or non-OpenAI).
  - anjir messaging focus shifts from Codex (and opencode) to Pi without dropping them.
  - The VPS is the target host.
  - The user authorized upgrading the Mac Pi from 1.1.0 to 1.2.0.
- **11:22 WIB, audit agreed:** the audit is `docs/evidence/pi1/anjir-pi-audit-2026-10-15.md`. Its four points, all agreed:
  - (A) Author specs the anjir way: cheap model headless in an isolated copy with read access, a different cheap first pass, Opus only as a short gate.
  - (B) Pi keeps minimal docs.
  - (C) anjir-pi lives on a branch with a roadmap row.
  - (D) Close the earlier D0 design in one pass against the SO spec.

  The earlier anjir-pi design (G0-G6, D0) is frozen in `docs/anjir-pi-reference/` as reference, not as gates.
- **11:38 WIB:** "setuju PI1" (the scope shown at 11:2x WIB, refined below by review round 1).

## Components

1. **`Pi` adapter** in `anjirlib/core/adapters.py`, registered in `ADAPTERS` (`:295`) next to `Claude` and `Codex`. It reads facts that the extension publishes (see Data flow), not the Pi session file, because the session file has no turn markers (`spike-report.md` finding 7) and may not exist yet (`spike-report.md` finding 1).
   - `log_path`: the extension's own anjir event log (JSONL, one file per Pi session, created at `session_start`). For each delivered anjir message it records three transitions, each with the message id: accepted while Pi is busy (the `followUp` wait), injected into a turn, and the end of the turn that took it. It is not the Pi session file: that file has no turn markers (`spike-report.md` finding 7) and may not exist yet (finding 1).
   - `current_model`: the model the extension reported (`ctx.model`, updated on `model_select`).
   - `is_mid_turn`: the idle state the extension reported (`ctx.isIdle()`).
   - `is_alive`: the reported pid is alive and its endpoint answers, so alive. A dead pid or a closed endpoint means dead. No published facts, or facts that cannot be read, means unknown (`None`, shown as `?`), as for the existing adapters (`adapters.py:268-278`, `views.py:81`).
   - `deliver`: send the text to the extension's endpoint.
   - A delivery parser in `DELIVERY_PARSERS` (`adapters.py:62-91`, used by `send.delivery_state`, `send.py:22-32`). It reads the extension's event log from `log_path` and the recorded offset (`send.py:119-122`), with anjir's existing meaning (`docs/specs/2026-09-24-anjir-b2a-waiting-for-answers-design.md:87`):
     - accepted but not yet injected is `queued`;
     - injected, with its turn still running, is `busy`;
     - the turn that took it has ended is `seen`.

     The log exists from `session_start`, so `_log_size` always has a number.
2. **Pi extension `anjir`** (TypeScript, Pi SDK, as small as possible). On `session_start` it:
   - opens one local endpoint;
   - publishes its facts (session id, session file, pid, model, idle state, endpoint);
   - registers the session with anjir through `pi.exec` (`spike-report.md` finding 5).

   It republishes on `model_select` and on idle changes, injects delivered messages (decided choices 2), and closes the endpoint on `session_shutdown`.
3. **anjir-side recognition of the Pi harness**: registration, caller identity for `anjir send`, and `status`/`whoami`. Today every path is Claude/Codex-only:
   - `cli/main.py:685` and `:710`;
   - `sessions.py:107-147` and `:178-179`;
   - `identity.py:5-15`;
   - `cli/main.py:278-283`.

   This is the FA backlog item "non-Claude register" (`docs/roadmap.md:94`). PI1 takes the Pi part of it, on top of the `so` registration and identity code.
4. **Install notes** for the Mac and the VPS: how Pi loads the extension, and how the user installs anything per action.

## Data flow

1. The Pi session starts. The extension opens its endpoint and runs `anjir register` with the Pi harness and its facts. The anjir session row stores the harness `pi` and the native id (the Pi session id).
2. A peer runs `anjir send --to <pi session>`. The adapter's `deliver` writes to the endpoint. The extension acknowledges and injects the text as a user turn.
3. The Pi model answers with `anjir send` through `bash`. Caller identity comes from an environment value the extension sets for its process, the counterpart of `CLAUDE_CODE_SESSION_ID`. The spike found that `pi.exec` takes no env option and children inherit Pi's environment (`spike-report.md` finding 5). The exact variable is a spec choice inside this constraint.
4. `anjir status` reads alive, model and mid-turn through the adapter.

## Error handling

- The endpoint is down or the pid is dead: `deliver` fails. The message stays undelivered with the existing statuses. No silent success.
- Pi is busy when a message arrives: the message is queued, never dropped (decided choices 2).
- The extension crashes: the session counts as dead until it re-registers on the next `session_start` (reason `reload`/`resume`).
- No Pi session file yet: not an error. The adapter reads the extension's event log, which exists from `session_start`.

## Decided choices

1. **Base:** PI1 code starts from the `so` branch result (SO first, user 2026-10-15 11:22 option 2; SO is rebuilding `sessions.py`, `identity.py` and `cli/main.py`, which component 3 touches). The SO plan is `docs/plans/2026-10-11-anjir-so.md` on branch `so`. The PI1 spec and plan are written after this note passes its review, before SO merges.
2. **Delivery:**
   - Idle: `pi.sendUserMessage(text)`.
   - Not idle (running, starting or compacting): `pi.sendUserMessage(text, { deliverAs: "followUp" })`. The message waits until the current work ends and does not interrupt it.
   - The text appears as a user turn, not a custom message. Then `before_agent_start` handlers see a normal user prompt.
   - Evidence: `spike-report.md` finding 3; Pi package lines `dist/core/extensions/types.d.ts:1257-1270` and `CHANGELOG.md:11-17`, quoted in `docs/evidence/pi1/pi-1.2.0-checked-lines.md` (checked by the pm).
3. **No RPC mode in PI1.** `pi --mode rpc` cannot attach to an interactive session (`spike-report.md` finding 6). It stays the candidate for an anjir-owned headless Pi later.
4. **Containment out of scope.** It matters for the pm seat on Pi, not for message delivery.
5. **Seat routing deviations** (recorded as decision rows on this branch):
   - Spec and plan author `zai/glm-5.3` instead of Terra. The user routes work away from OpenAI quota and to GLM on Z.ai (2026-10-11 19:37 WIB, "masih ada glm di zai yang belum terpakai").
   - In Z.ai peak hours (Mon-Fri 13:00-17:00 WIB) the GLM run goes to kenari GLM (user 2026-10-15 07:49 WIB).
   - Note review by `kenari/mimo-v2-6-flash` instead of Atria. Atria is slow; the user left it out of SO reviews (2026-10-11 19:05 WIB) and its OpenAI-family quota is held.
   - BA, plan review and code review stay on Opus as short gates. First-pass code review goes to a cheap model other than the developer. QA runs inside Pi on the passive VPS Pi session.

## Open unknowns needing a spike

No unknown needs another spike. Choices the spec author settles from the spike facts:
- the endpoint kind (unix socket or watched file; both work in-process, `spike-report.md` finding 4);
- where the extension's published facts and event log live, and the exact record names and fields of the three delivery transitions;
- where the extension source lives in the repo.

## Seats for this slice

| seat | model |
| --- | --- |
| note review | `kenari/mimo-v2-6-flash` (rounds 1-3 `blocking`, round 4 pending) |
| spec author, plan author | `zai/glm-5.3`; kenari GLM in Z.ai peak |
| BA, plan review, code review | Opus, short gates |
| dry run, developer | §2.17 rows "dry run" and "developer" (DeepSeek V4.1 Flash); fallback `kenari/mimo-v2-6-flash` under the fallback rule and the kenari `upstream_rejected` rule (decision rows 2026-10-15) |
| first-pass code review | a cheap non-OpenAI model that did not develop (deviation from Terra, decision row 2026-10-15) |
| QA | the passive VPS Pi session, model picked per brief |

## User approval

2026-10-15 11:38 WIB "setuju PI1", after option 2 and the audit points A-D (11:22 WIB). This approval covers the slice start and this note's scope. It does not cover the plan, development, a merge, or any install. Each install needs its own OK.

## Pre-spec spike

Brief `PM-PI1-SPIKE-20261015-01`, run on the VPS Pi session (Pi 1.2.0). The pm set that session to `openai/gpt-6-luna` before sending the brief (statusline read 11:43 WIB). The probe child it started ran on `agentrouter/deepseek-v4-flash` by its own `--model` (finding 6 below). Report: `docs/evidence/pi1/spike-report.md` (sha256 `958fb6eb24a9814f95d325432d9f4b1c9697209f69cf19853cdc0c4df35a6232`); probe: `docs/evidence/pi1/probe.ts`, `probe.log`. The pm checked `types.d.ts:1257-1270` and `CHANGELOG.md:11-17` in the installed package.

1. `session_start` (reasons `startup`, `reload`, `new`, `resume`, `fork`) gives:
   - `ctx.sessionManager.getSessionId()`;
   - `getSessionFile()`, undefined until the session persists;
   - `ctx.model` (`provider`, `id`).

   The pid is `process.pid`. `model_select` fires on a model change. `session_shutdown` closes resources.
2. `pi.sendUserMessage(text, { deliverAs: "steer" | "followUp" })` always starts or queues a user turn. Since 1.2.0 the session counts as busy while a run starts, and `before_agent_start` also fires for `triggerTurn` custom runs.
3. Extensions run in-process with normal OS permissions, so a Node unix socket or `fs.watch` works. `pi.exec(cmd, args, { cwd, timeout })` has no env option.
4. Turn markers are runtime events only. They are not in the session JSONL.
5. RPC mode cannot attach to a running interactive session.
6. Probe: one extension logged id, pid and model at start. It saw an external trigger file and started one turn ("Reply exactly OK." -> "OK"). The model was `agentrouter/deepseek-v4-flash`, chosen by the seat, and it was sent no repo content.

## Design-note checks (docs/process.md §2.12)

1. **pm re-read (revision 4, 12:55 WIB; first done for revision 2 at 12:20 WIB).** Every component traces to a user source above. Against `docs/process.md`:
   - The full spec and plan path, one branch `pi`, no git writes by seats.
   - Routing deviations are recorded (decided choice 5).
   - The template sections are present.
   - The ordering against SO is explicit (decided choice 1).
2. **Rule replay on recorded runs:** not applicable. PI1 adds no rule over `seat_runs`.
3. **Headless note review:** rounds 1-3 `blocking` (below); round 4 pending, same reviewer. Each round ran on an open brief in a plain `git archive` export of the note's commit. Round 1's export also carried a copy of the git-ignored `.devrun/pi1/facts/spike/`, before the evidence was committed to `docs/evidence/pi1/`. The recorded-runs fact file does not apply because there is no rule replay (check 2). The runs were launched with `pi -p` directly and are not recorded in `seat_runs`; recording headless Pi runs is part of the shift to Pi and is noted as a gap.

## PM design review (docs/process.md §2.2)

Component: the `Pi` adapter (Components 1), with two blocking rounds: round 1 B1 (revision 1, `13d5ad6`) and round 2 N1 (revision 2, `868579a`). The pm wrote revision 3 (`8ef40ce`) before recording this review. That order breaks §2.2; this section records the review after the fact, and round 3 runs only on this text.

- **Shared invariant:** the adapter must read only state that a Pi session reliably writes. The Pi session file is not reliable: it has no turn markers and may not exist yet (`spike-report.md` findings 1 and 7).
- **Alternatives:**
  - (a) Read the Pi session file. Rejected for that reason.
  - (b) Ask the extension's endpoint live for each state. Without a `log_path` and a `DELIVERY_PARSERS` entry, `send.delivery_state` returns `None` for every message (`send.py:24-33`). `reply_state` then falls back to `unacked`/`stale` (`views.py:101-116`), so there is no delivery state at all.
  - (c) The extension publishes a facts file and writes its own anjir event log; the adapter reads both. Selected.
- **Reason for (c):** it reuses the existing `log_path` plus offset parsing unchanged. It keeps the Python core as the source of truth, and it keeps the extension small (append-only writes).
- **Required change:** revision 3, Components 1 and Error handling.
- **Verifier:** round 3 of the note review (same reviewer). In the spec, one acceptance criterion per delivery state (`queued`, `busy`, `seen`). In the plan, a mutation that points `log_path` at the Pi session file must fail those tests.

### Second PM design review (round 3 block, recorded before its patch)

Component: the `Pi` adapter again, round 3 block on revision 3 (`f63e62d`): the record-to-state mapping inverted anjir's delivery states.
- **Shared invariant (anjir, `docs/specs/2026-09-24-anjir-b2a-waiting-for-answers-design.md:87`, `adapters.py:62-88`):**
  - `queued`: accepted but not yet inside a turn.
  - `busy`: delivered into a running turn.
  - `seen`: the turn that took the message has ended (Claude `end_turn`, Codex `task_complete`).
- **Alternatives:**
  - (a) The note fixes exact record names and the mapping. Rejected: the note got it wrong once, and record design is spec work.
  - (b) The note states only the invariant and that the extension log must carry the three transitions. Selected.
- **Required change:**
  - Components 1 states the invariant and the three transitions (accepted while busy, injected into a turn, the turn that took it ended).
  - The record names and fields go to the spec author (Open).
- **Verifier:** round 4 of the note review. Spec acceptance criteria per state. Plan mutation: report `seen` at injection, which must fail.

## Review rounds

| Round | Finding | Disposition | Section changed |
| --- | --- | --- | --- |
| 1 | B1 `is_mid_turn` from JSONL contradicts spike | accepted: from the extension | Components 1 |
| 1 | B2 no anjir-side register/identity scope | accepted: component 3, built on `so` | Components 3, Decided 1 |
| 1 | M1 model source unverified | accepted: extension-reported `ctx.model` | Components 1 |
| 1 | M2 no delivery parser | accepted: Pi delivery parser | Components 1 |
| 1 | M3 RPC still open | accepted: removed, Decided 3 | Open, Decided 3 |
| 1 | M4 spike citation misread | accepted: user's choice, spike facts only | Sources |
| 1 | M5 audit not in the branch | accepted: committed copy, A-D inline | Sources |
| 1 | M6 no busy delivery rule | accepted: `followUp` rule | Decided 2 |
| 1 | M7 template sections missing | accepted | whole note |
| 1 | M8 Atria deviation unrecorded | accepted: decision rows | Decided 5 |
| 1 | m1 routing paraphrase loose | accepted | Decided 5, Seats |
| 1 | m2 `is_alive` semantics | accepted: pid + endpoint | Components 1 |
| 1 | m3 SO not locatable | accepted: plan path and branch named | Decided 1 |
| 2 | N1 delivery parser cannot read ack/queue from the Pi session file | accepted: the extension writes its own event log; `log_path` points to it | Components 1, Error handling, Open |
| 2 | N2 "spec and plan written now" before note OK | accepted: written after the note passes | In plain words |
| 2 | N3 finding numbers ambiguous | accepted: `spike-report.md` finding N at each reference | Components, Decided |
| 2 | N4 `gpt-6-luna` unsourced | accepted: session model vs probe model stated | Pre-spec spike |
| 2 | N5 package citations not in branch | accepted: quoted in `pi-1.2.0-checked-lines.md` | Decided 2 |
| 2 | M8 rest (brief, fact file, recording) | accepted: stated in check 3, `seat_runs` gap noted | Design-note checks |
| 2 | m1 rest (first-pass Terra deviation) | accepted: Seats row + decision row | Seats |
| 2 | m2 rest (unknown state) | accepted: `None` / `?` | Components 1 |
| 3 | N1' mapping inverts queued/busy/seen | accepted: invariant stated, record names to spec; second design review | Components 1, PM design review |
| 3 | check 1 recorded for revision 2 | accepted: re-read for revision 4 | Design-note checks |
| 3 | design review recorded after its patch | accepted as a fact: process deviation row in `docs/decisions.md`; the second review came before its patch | PM design review |
| 3 | alternative (b) mis-stated | accepted | PM design review |
| 3 | Seats row stale | accepted | Seats |
| 3 | round 1 export claim | accepted | Design-note checks |
| 3 | N2/N3/m1 rests | accepted: Decided 1, bare findings, dry run/developer §2.17 rows | Decided 1, Components, Seats |

## QA hands-on approvals (2026-10-16)

- 13:18 WIB, answer to the pm's Mac AC15 proposal (one `pi -e` session, isolated anjir home): "di tmux ini ada satu pane kosong, bisa dijalankan di situ biar saya lihat langsung"
- answer to the pm's VPS proposal: "cek dulu kesiapan vps untuk anjir, intsalasi masih versi lama sepertinya. akun yang digunakan untuk menjalankan pi adalah akun dev"; then 13:31 WIB "sudah ditambahkan vps-dev di ssh config"
- answer to the revised VPS proposal: "kalau cara ini ngga bisa sekalian test distribusi anjir ke mesin lain lewat jalur resmi ya?"; to the pm's two-step answer (isolated QA now, official install path on the VPS `dev` account as a release step after merge), 13:35 WIB: "setuju"
- 13:48 WIB, correction of a pm claim: "Hasil cek (semua read-only): provider kenari di pi VPS dev ada dan aktif, bukan belum dipasang." ("asumsi waktu UTC")
