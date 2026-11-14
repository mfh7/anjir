# ANJIR foundation: current state, architecture decisions, modularization plan

Status: rev 13, 2026-10-28 (rev 13: SO2a amends AD2, AD8, the User config paragraph and the §2 user-config snapshot note, see §8 and `docs/specs/2026-10-16-anjir-so2a-design.md` §3.7; rev 12, 2026-09-25: product features P1 role-scoped review briefs and P2 personas, R2 lowered; rev 11.2: Luna Maya gate fail-open safeguards; rev 11.1: Fabian review notes 2-5; rev 11: uv-managed packaging (AD9), user-editable policy file (AD8), AD7 rewritten as a knowledge pipeline with a TencentDB-vs-DIY spike; rev 10: F0-F2 shipped `f1e7bb2`; test split slice FT; review notes on ~/.anjir mode and browser event auth; rev 9: SSE polling only, from the F0-F2 plan review; rev 8: user decision, Python 3.12 floor; rev 7 approved (Fabian OK `m-bf3abc0faf38`, Luna Maya OK `m-bd3945349121`) (rev 5: user decisions 16:57-17:02, API-first; rev 6: Fabian `m-0d6d47652eac`; rev 7: Luna Maya `m-d55e7953553f`; see §8). Earlier: (rev 2: Fabian `m-b702e2546349`; rev 3-4: Luna Maya `m-8c372df200fc`, `m-921acc8c53c7`; Fabian OK on rev 3 `m-498552595704`; see §8). Author: Claude Code (`claude-opus-5-5`, seat `pm`). Inputs:
- the user's direction (2026-09-25 16:37);
- a read-only audit (`.scratch/anjir-audit-2026-09-25.md`, verified with commands);
- independent input from Fabian (`m-0df22cec60dc`, correction `m-d217541db2ce`) and Luna Maya (`m-14a9baec7c24`) in the anjir conversation `anjir-foundation`.

No code changes are part of this document. It is the basis for small, reviewable slices.

## 1. Direction (from the user)

ANJIR is a product for daily work, not only a router or middleware. It manages orchestration, sessions, context and memory, and connects the place where the user talks to the agents and tools that do the work.

Principle: **where you talk ≠ where work runs ≠ harness ≠ model.** Example: the user talks from ChatGPT; ANJIR carries context and work to Codex CLI, Claude Code or another executor.

The virtual 2D/3D office is a far goal, not now.

Roadmap order:
1. Document the real current state.
2. Modularize `anjir.py` step by step, keeping CLI behaviour.
3. Separate the core from surfaces and executors.
4. Clean up how session, context and memory travel, with clear sources.
5. Build the UI.

## 2. Current state (verified 2026-09-25, master `722f707`)

**Code**
- `anjir/anjir.py`: 3503 lines, one stdlib-only Python file, 164 top-level functions and classes, 19 subcommands.
- `anjir/test_anjir.py`: 4388 lines, 48 test classes, 408 tests. Both `python3` (3.14) and `/usr/bin/python3` (3.9.6, `skipped=28`) pass.
- Other files: `README.md` (28 lines), `roster.example.toml` (67; historical, retired by SO2a in favour of the shipped defaults).
- Installed as the symlink `~/.local/bin/anjir` → `anjir/anjir.py` (shebang `/usr/bin/env python3`).

**State**
- `~/.anjir/state.db`: SQLite WAL, 754 KB, 9 tables. Row counts: sessions 186, conversations 42, messages 356, events 1420, notices 12, handovers 2, handover_notices 4, handoffs 2, lineages 3.
- `~/.anjir/roster.toml`: user-owned; anjir never writes it. Historical (audit of 2026-09-25): at that time the roster was the user-config source read at runtime. Since SO2a it is a one-time import source, and the configuration store is `config.db` (AD2).
- Harness transcripts and rollouts are read only, never written.
- `~/.anjir/watch-*.lock`/`.log`: watcher lock and log files.

**Live integrations**
- Claude SessionStart runs `anjir session-start claude`.
- Codex SessionStart runs `anjir session-start codex`; Codex Stop runs `anjir codex-stop`.
- Four git hooks per repo run `anjir gate`.
- `/wrap` (Claude command) and a Codex `wrap` skill.
- External binaries: `git`, `/usr/sbin/lsof`, `codex queue`, `/opt/homebrew/bin/tmux`, and a detached `anjir watch`.

**Features by slice**

| Slice | Feature | State |
|---|---|---|
| v1, A2/A4, B1 | messaging, hop caps, envelopes, Codex outbox and Stop drain | live |
| B2a | delivery notices, deadlines, watcher | live |
| B2b | `OK`/`blocking:` verdicts, blocks, git gate, waive, adopt | live |
| C1/C2 | roster, seats, standup | live |
| C3 | seat handover with ownership | live |
| C4 | `anjir wrap` handoffs, SessionStart injection, A2 tail, pane lineage | live |
| C5 | cross-project start fixes, mid-turn Codex reply proof | live |
| B2 task lease | spec `docs/superpowers/specs/2026-09-24-anjir-b2-task-lease-design.md` | **not implemented** (no `task` command, no table) |

**Known defects found by the audit**
- `anjir doctor` reports `fail: anjir register not found under SessionStart`. Its check (`anjir.py:3153`) still looks for the pre-C4 hook text; the hook itself is fine. This was a C4 regression by `pm`.
- `lineages` and parts of `doctor` are live but not in the README.

**Structural pain points**

Structure:
- One file with 15 responsibility groups (audit §3).
- `main()` mixes dispatch and business rules, and `send` and `outbox-write` validation are duplicated there.
- `wrap_main` is a second dispatcher.
- `gate()` mixes DB logic with git plumbing. `doctor()` mixes checks, subprocess probes and rendering.
- `status_text`/`standup_text` are the widest fan-in and return text, not data.

Globals and ambient reads:
- Module global `ADAPTERS`.
- 17 scattered `os.environ` reads, 12 `os.getcwd()`, 38 `time.time()`.
- A process-global `SIGALRM` deadline.
- 38 broad `except Exception` sites. This is intended fail-open, but the only trace is the events table.

Tests:
- Tests depend on patching module globals: `anjir.ADAPTERS` 20×, `anjir.project_id` 8×, `anjir.load_roster` 6×, `anjir._tmux_pane` 5×, and `anjir.start_watcher` in every `setUp`.
- Thin direct coverage: `install_hooks`, the copied tail helpers, and the `status`/`standup` renderers.

## 3. Architecture decisions

**AD1. Core.** The core is a Python library with three parts:
- the durable ledger in SQLite: sessions, conversations, messages, notices, handovers, handoffs, lineages, events;
- the protocol rules: hops, scope, verdicts and blocks, seats, offers, claims;
- the harness adapters: delivery, liveness, model, transcript, permission mode.

Not core: argparse and text rendering, hook entry points, the watcher process. Roster TOML parsing and envelope text are external-source/presentation-adjacent helpers (`anjirlib/core/roster.py`, `anjirlib/core/envelope.py`, §4), not ledger core. (Fabian 1, Luna 5.)

**AD2. Two owned stores, split by recovery goal; everything else is classified.** Every operational decision and state anjir records (sessions, conversations, messages, verdicts, offers, handoffs, lineage, events) lives in `state.db` (default `~/.anjir/state.db`), the canonical ledger. Installation configuration (seats, actors, the team name) lives in the second owned store, `config.db`, the sibling of the served `state.db` (SO2a). The two have different recovery goals: `state.db` is operational history, `config.db` is configuration that can be exported as text and imported on another host. Neither holds the other's bodies, and no atomic two-store backup is claimed. `roster.toml` is retired after a one-time import into `config.db`: it is no longer a runtime source and anjir never writes or deletes it. Harness transcripts remain external sources of fact, read but not owned. There is no daemon memory and no third authoritative store. Every writer is a short, independent process (Claude Bash, Codex Stop hook, detached watcher, git hook), and SQLite WAL with `BEGIN IMMEDIATE` is the coordination mechanism already proven by claims and partial unique indexes.

The other files anjir touches, by class (Luna review 1):
- **Installation configuration:** `config.db` beside the served `state.db`, owned by anjir and edited by the user through the terminal CLI (`anjir config`), with shipped product defaults under `anjirlib/defaults/` (release-owned, never copied into `config.db`). `roster.toml` is read once, at the first writable open or by `anjir config import-roster`, and then retired. Paired user UI create/read/update/delete of this store comes only after FA (AD8); it does not exist yet.
- **User plain files:** `~/.config/anjir/bootstrap.toml` (store and integration locations) and `~/.anjir/policy.toml` (AD8). Owned by the user; anjir only reads them. A writable open records the bootstrap file's path and SHA-256 (never its content) as a `bootstrap_read` event, once per distinct hash.
- **Harness logs:** Claude transcripts and Codex rollouts. Owned by the harness; anjir only reads them.
- **Pending-intent spool (authoritative until drained):** `<cwd>/.anjir/outbox/*.json`. The Codex sandbox cannot write the DB, so until the Stop-hook drain processes a file, that file is the only durable record of the pending send, extend or wrap. Once the drain records the outcome in the ledger (a message row, or an `outbox_failed`/`outbox_expired` event), it deletes the file, and the ledger is authoritative again. Losing a spool file before the drain loses the intent. (Luna review 1)
- **Projection:** `<cwd>/.anjir/delivery/<thread>.json` is the last delivery report shown back to a Codex session. It is rebuilt from ledger outcomes and is not authoritative.

Both survive between processes and are part of send and recovery. They stay owned by the `outbox` module, move with it unchanged, and are never replaced by DB rows in a pure move.
- **Process coordination:** `~/.anjir/watch-*.lock` (one watcher per sender) and `watch-*.log`.

Principle: anjir owns no state outside the DB except these listed transport and coordination files. Known gap (Opus F2 review 9): `~/.anjir` is 0755 and `state.db` 0644 today (umask), so other local OS users can read the ledger, and the 0600 API token protects no more than that. A later slice creates `~/.anjir` with mode 0700 in `connect()`. A new file of anjir's own must be added to this list with its class.

**AD3. API-first core: one operation contract, two ways in.** (User decision 2026-09-25 17:02: "daripada pecahannya cuma jadi library kenapa ngga sekalian jadi api". This replaces the earlier "library first, server later".)

Every *public use case* extracted from `anjir.py` becomes an *operation*. An operation is a named function with defined input and a JSON-serialisable result (a dict). It does no printing, uses no `argparse`, and reads no `os.getcwd()` or environment (the caller passes cwd and identity). Internal helpers are not operations and are never registered: `tx`, `event`, `connect`, adapters, parsers, renderers (Luna review rev 5, 1).

The operations, by kind:
- **read**: `whoami`, `roster`, `sessions`, `status`, `inbox`, `log`, `standup`, `handoffs_list`, `doctor_data`;
- **write**: `send` (includes replies and verdicts), `extend`, `waive`, `adopt`, `register`, `wrap`, `claim`, `handover_offer`, `handover_accept`, `handover_cancel`.

Hook entry points (`session-start`, `codex-stop`, `gate`) and `watch` stay in the CLI/hook layer and are not operations.

The registry lists each operation's name, kind, input schema, output schema and allowed principals. There are two ways in, to the same registry:
- **In-process**: the CLI and the hooks call operations directly. A hook must never depend on a server being up. Session start and the Codex turn keep working when the server is down, not installed, or hung.
- **HTTP**: `anjir serve` runs a small local server (`http.server.ThreadingHTTPServer`, one SQLite connection per thread, bound to `127.0.0.1` only). It maps `GET`/`POST /v1/<operation>` onto the registry and streams `/v1/events` (server-sent events from the `events` table). The UI, and later ChatGPT and other channels, use this.
- **The token on disk grants read only.** `~/.anjir/api-token` (mode 0600) allows reads and the event stream, nothing else. Mode 0600 protects against other OS users, not against the user's own processes: Claude's Bash tool, the Codex sandbox, the watcher and runner scripts can all read `$HOME`. A file-based token therefore can never prove "the user" (Fabian review 1).
- **Server lifecycle.** The user starts `anjir serve` (by hand or from a launchd agent they install), never a hook. One server per machine is enforced by a lock file like the watcher's (`~/.anjir/serve.lock` plus a pid). A second `serve` exits with a message naming the running pid. `anjir doctor` reports the server as running or not running (`warn`, not `fail`: nothing depends on it). The UI shows a clear "server not running: start `anjir serve`" state. (Fabian review 4)
- **Identity.** Operations never read the environment, cwd or tty. The first operation built is the identity resolver: it maps the session env (or an HTTP principal) to a caller row, and it runs in the CLI/hook layer or the HTTP layer. Every other operation takes that identity and cwd as input. (Fabian review 5)

The server starts in the first foundation slice. Each extraction step then adds its module's operations, so the API grows as `anjir.py` shrinks. **Route rule before FA:** write operations are registered (so the schema and the UI types exist) and callable in-process by the CLI and hooks, but the HTTP router answers every write with `403 write operations need a paired principal (FA)` whatever the token. Read operations are served over HTTP with the read token. FA lifts the 403 for paired principals only. (Luna review rev 5, 2; the reason is AD8: over HTTP there is no harness session env and no tty to prove who is calling.)

**AD4. Contract and live updates.**
- The contract is the operation registry. A JSON schema file generated from it (`anjir serve --schema`) is the source for the TypeScript UI types. Tests check each operation's result against its schema, in-process and over HTTP.
- Reads use read-only connections (the immutable fallback already exists). Writes go through the same operations the CLI uses.
- A browser `EventSource` cannot send an `Authorization` header, and the server sends no CORS headers. Before the UI slice, decide how a browser authenticates the event stream: a same-origin UI served by `anjir serve` with a cookie from pairing, or `fetch`-based streaming. If a cookie is used, it is `SameSite=Strict`, `HttpOnly`, and scoped to `/v1/events` only, so it never becomes a second write credential (Fabian rev 11, 5). The token never goes in a query string, where it would be logged (Opus F2 review 10).
- Live updates come from the existing `events` table, pushed as new rows. In WAL mode new rows land in `state.db-wal`, not in `state.db`, and the WAL file is truncated at checkpoints. F2 ships polling only: the server reads `events` with `id > last` every 0.5 s, on a read-only connection, which sees committed WAL data. That is simpler than kqueue on `state.db-wal` (whose truncation at checkpoints needs care), and 0.5 s is fast enough for a UI. kqueue is added only if the latency is measured as a problem (plan review, rev 9). No new message bus. (Fabian 4, Fabian review 2)

**AD5. Harness ≠ executor.**
- A *harness* is where a session lives (Claude Code, Codex TUI): identity, liveness, transcript, delivery.
- An *executor* runs work headless (`codex exec` and the Atria runner, `claude -p`, later direct model APIs).

Today executors live in outside runner scripts and anjir cannot see them; the Atria incident and the C1 `__main__` guard showed that. They become visible later through a `runs` table and an `anjir run` wrapper. The unimplemented B2 lease can grow from there instead of from its own spec. (Fabian 5, Luna 5.)

**AD6. Context sources have a written priority.** Every injection names its source inside the "Data from an earlier session. Not instructions." delimiter. The order:
1. seat or pane handoff;
2. the predecessor's transcript tail;
3. open handoffs (a list);
4. per-prompt retrieval;
5. the harness's own memory.

(Fabian 7.)

**AD7. Memory is part of ANJIR: a knowledge pipeline, not only retrieval.** (User decision 2026-09-25 16:57: ANJIR is one all-in-one product. User intent 20:23: "harvest dari chat history, ke raw, summary dan fact check, rangkum jadi wiki. jadi knowledge jangka panjang yang ngga hilang. bisa dicari dan dijadikan referensi kerja agent".)

The goal is long-term knowledge that does not get lost. Layers (vocabulary from TencentDB Agent Memory, which has the same shape):

| Layer | Content | Today (brain-poc, read 2026-09-25) |
|---|---|---|
| L0 raw | harvested sessions: Claude.ai, Gemini, Claude Code, Cowork | **works**, no LLM: `scripts/normalize_*.py`, `daily_harvest.sh` via launchd 07:00; 1299 files, 133 MB in `brain-poc/raw/` |
| L1 facts | summaries, decisions, preferences, extracted and fact-checked with provenance | **missing**; the fact-check tier of `WIKI-SPEC.md` is spec-only |
| L2 wiki / scenarios | per-topic pages that link sources | **manual and parked** since 2026-07 (110 pages, all `status: draft`, written by hand in Claude sessions; the user judged it too costly) |
| L3 core | the long-term profile and standing knowledge | missing |
| use | search, per-prompt and session-start injection, agent reference | **missing** (grep only) |

The expensive, unbuilt part is L1-L3 plus search. Whether to build it or to run TencentDB Agent Memory's Memory Core for it is decided by a measured spike (`docs/superpowers/specs/2026-09-25-memory-spike-tencentdb-design.md`), not by argument.

Earlier research rejected TencentDB **as deployed through its proxy**, for four reasons:
- the proxy sits in all model traffic;
- the proxy does not support subscription auth (#715, still open);
- the security advisories #672 and #1469 are open;
- an LLM runs on every ingest.

Sources: `harness/research/2026-09-24-agent-memory-summary.md`; `docs/research/2026-09-25-memory-recall-alternatives.md` §1b.4. On 2026-09-25 pm verified that Memory Core runs alone, with no proxy:
- SQLite, BM25 by default, Node >= 22.16, bound to 127.0.0.1:8420;
- ingest via `POST /v3/conversation/add`, which triggers the L1 pipeline; search via `/v3/conversation/search` and `/v3/atomic/search`;
- the LLM goes through any OpenAI-compatible base URL;
- the license file is MIT.

Used that way, #715 and #672 do not apply, and #1469 (a cross-team leak) does not matter for one user. An LLM on ingest is not a differentiator either: L1 and wiki need an LLM in a self-built pipeline too.

Split by where it runs, whatever the spike decides:
- **Laptop (ANJIR):**
  - harvest (the brain-poc normalizers move into ANJIR);
  - the per-prompt client, a thin `UserPromptSubmit` hook for Claude and Codex;
  - the context rules of AD6: skip rules, dedup, token budget, delimiter, provenance.
- **VPS:**
  - the knowledge engine: L1-L3 and search;
  - reached by one ANJIR operation contract with its own authentication, never the local API token;
  - its results are data, injected inside the AD6 delimiter with their source, never as instructions (Fabian review 6).

Conditions carried over from the reviews:
- hard timeout 2.5 s on the per-prompt path;
- the result schema is an ANJIR operation schema;
- can be turned off per project;
- per-prompt injection stays off by default until an A/B run with the pilot harness shows a gain over A2, timeout rate included (A3 had 49/130 timeouts and no gain);
- privacy: personal domains (`health`, `personal`) are excluded from any LLM-backed layer until the user decides otherwise. (Fabian 7, Luna 6.)

**AD8. Principals come before any HTTP write, including the UI's.** Every gate today trusts "who runs the command", read from the harness session env and the tty. An HTTP caller (the UI, a chat channel) is neither a harness session nor the user's terminal.

Decisions needed first:
- a principal per surface ("user via UI", "user via channel X"). A write-capable credential is never proven by a file anjir writes to disk. It is minted from the user's terminal: `anjir serve --pair` prints a one-time pairing code to the tty, the client (browser, channel bridge) keeps the resulting token, and anjir stores only a hash. A pairing can be revoked from the terminal;
- a principal "agent via HTTP" for local agents that use the API: **read only**, through the disk read token. An agent that needs to write uses the CLI in-process with its harness session identity, where today's gates (verdicts, blocks, seats) apply. There is no agent write credential over HTTP, and an agent can never act as "user" (Luna review rev 6, 2);
- every HTTP write records its principal in `events`;
- an allow-list of actions: send, read status, start a run;
- a deny-list of actions that need terminal confirmation: waive, force, delete, config changes. SO2a applies this to configuration now: every `anjir config` write (`import`, `rm`, `reset`, `import-roster`) needs the user's terminal and is refused for harness sessions, and the API registers only the read operation `config_show`. User create/read/update/delete of configuration through a paired UI is possible only after FA delivers the principals above; it is not implemented;
- the allow-list and deny-list live in a user-editable file, `~/.anjir/policy.toml`, that anjir only reads. Like the git gate, it protects against mistakes, not against a local agent that deliberately edits it (any user process can write the file). To make edits visible, anjir records the file's hash in `events` at every `serve` start and whenever it changes, so an edit shows in `standup` (Fabian rev 11, 4). It lists per principal which operations are allowed, and which need a terminal confirmation. Octop's `~/.octop/security/tool_guard/` is the precedent (rev 11). anjir ships a default that equals the rules above; a missing or invalid file means that default, never "allow all";
- channel context is treated as an unkeyed handoff inside the delimiter, never as instructions.

(Fabian 8, Luna 6.)

**AD9. Stack and packaging (rev 11: uv-managed venv, user question 2026-09-25 20:17).**
- Python stays the core language, with a **Python 3.12 floor** (user decision 17:49). The earlier 3.9 floor was only partly real: `anjir roster` and every seat feature already fail under 3.9 (`roster needs Python 3.11+ (tomllib)`). Config files are TOML (`tomllib`).
- **Packaging: a uv project, not "stdlib only".** Octop, a comparable self-hosted Python agent product, is the precedent: it provisions Python 3.12 with `uv` into an isolated venv under `~/.octop/venv`, puts a `~/.octop/bin/octop` wrapper on PATH, and never touches system Python (Octop README, lines 167, 326, 436-439). anjir does the same:
  - `pyproject.toml` and `uv.lock` in `anjir/`;
  - a uv-managed Python 3.12, so a Homebrew Python upgrade cannot break it;
  - the venv at `~/.anjir/venv`;
  - a small wrapper `~/.anjir/bin/anjir`, which `~/.local/bin/anjir` points to.

  The wrapper runs the venv's Python. If the venv is missing or broken, it applies the existing hook rule: exit 0 for `session-start`, `codex-stop` and `gate`, exit 2 otherwise, with one stderr line naming the fix (`uv sync`). A session is never blocked.
- **Dependencies stay minimal and each one needs a reason.**
  - The hook hot path (`session-start`, `codex-stop`, `gate`, `send`) imports stdlib only, so hook latency does not grow.
  - Libraries are allowed where a surface needs them. For example a web framework when the UI slice arrives, or pydantic if the hand-written schema validator stops being enough.
  - Each addition is named in its slice's spec together with the reason.
  - Tests may use pytest, but the suite stays runnable with `unittest` until slice FT decides.
- The reasons for Python still hold: the adapters rely on `lsof`, unix sockets, `SIGALRM`, kqueue and git hooks, and the 449 characterization tests are the safety net.
- The HTTP server stays `http.server.ThreadingHTTPServer` until a measured need or the UI slice justifies a framework.
- TypeScript only for the UI, as a client of the API. Its types come from the generated JSON schema (AD4).
- **The hands-on pattern survives FU** (Fabian rev 11, 2):
  - `uv sync` installs the repo editable from the master checkout;
  - hands-on tests of a worktree use `uv run --project <worktree>` or a separate venv, instead of re-pointing the global symlink;
  - FU must not silently change the test method proven in B2a, C3 and C4.
- **Fail-open for `gate` is an explicit decision, with safeguards** (Fabian rev 11, 3; Luna Maya rev 11, 2):
  - When the venv is broken, the wrapper lets `gate` pass. This is the same rule B2b already chose for "anjir missing" (B2b review #1: a broken tool must never block work, and the user's own terminal is never gated).
  - It joins the B2b list of known gate limits (B2b spec §2/§6).
  - Safeguards, so it is not silent:
    - every gated commit prints `anjir gate: venv broken (run uv sync); NOT gating` to stderr;
    - `anjir doctor` reports `fail` for a broken venv;
    - the next working `anjir` run records an event `venv_was_broken`, taken from a marker file the wrapper touches, so `standup` shows the gap.
- **Migration: slice FU (uv packaging)**, after FT. It needs the user's explicit approval, because it installs a Python and packages (`uv python install 3.12`, `uv sync`), changes the `~/.local/bin/anjir` symlink target, and must be repeated on the MacBook. (Fabian 6, Luna 5, rev 11.)
- **Rev 13 (FU implementation, `pyproject.toml` `[tool.uv] package = false`):** the venv supplies Python only; the wrapper runs `anjir.py` from the checkout with that interpreter, exactly as before FU. So `sys.path[0]` is still the repo root and §4's reasoning about it holds unchanged; there is no build backend and no installed package to keep in sync with the checkout.

## 4. Target module layout

After FR (2026-09-25) this repository's root is the former `agent-orchestrator/anjir/`; the layout below uses root-relative paths. The reasoning about `sys.path[0]` still holds: the script's directory is the repo root.

The package is `anjirlib`, next to the script, not `anjir/core/...`. The script `anjir/anjir.py` stays the symlink target. When it runs, `sys.path[0]` is `anjir/`, so the name `anjir` resolves to the script module itself: `import anjir.core` fails, and `import anjir.x` would re-execute the script body. Fabian verified this. A uniquely named package imported as `anjirlib.core.db` avoids that. Generic top-level names such as `core`/`cli` could collide with other packages on `sys.path`.

```
anjir.py                       CLI entry + compatibility facade (the symlink target; stays executable)
anjirlib/__init__.py
anjirlib/core/db.py          connect, tx, SCHEMA, migrations, event, _try_event, _checkpoint
anjirlib/core/roster.py      roster load/validate, seats, whoami data
anjirlib/core/envelope.py    envelope build/parse, reply header, verdict parse (pure)
anjirlib/core/adapters.py    Claude, Codex adapters, ADAPTERS registry, transcript helpers
anjirlib/core/protocol.py    hops, scope, claim_replies, open_blocks, gate rules
anjirlib/core/sessions.py    upsert/bind sessions, register, caller identity
anjirlib/core/send.py        send, resend, delivery state
anjirlib/core/notices.py     notices, watcher logic (process spawn stays in cli)
anjirlib/core/outbox.py      outbox_write, drain, codex_stop
anjirlib/core/handover.py    offers, accept, cancel, checks
anjirlib/core/handoffs.py    wrap, claims, lineage, tail, session_start rules
anjirlib/core/views.py       read models returning dicts (status, standup, log, inbox, doctor data)
anjirlib/api/registry.py     operation registry: name, input/output schema, allowed principals
anjirlib/api/http.py         `anjir serve`: localhost HTTP, token auth, /v1/<operation>, /v1/events (SSE)
anjirlib/cli/render.py       text renderers for views
anjirlib/cli/main.py         argparse + dispatch (one dispatcher; wrap_main folded in)
```

Names and behaviour do not change during extraction.

## 5. Extraction rules and order

**Rules for every step**
1. Each step has two commits:
   - (a) a pure move with no semantic change; the full suites on both interpreters stay identical;
   - (b) the module's operations, if it has public use cases in the AD3 list. They are new functions that wrap the moved code, take explicit input (cwd, and the identity from the AD3 resolver built in F2) and return dicts.

   What is tested for each operation:
   - read operations: schema tests in-process and over HTTP;
   - write operations: schema tests in-process, and over HTTP only the 403 of the route rule.

   Modules with only internal helpers (`db`, `envelope`, `adapters`, `protocol`) get no step (b). Old functions stay as they are until F13, so the CLI output cannot change by accident.
2. The dependency order is forced. A module may only be extracted after the modules it imports, otherwise it would import back from `anjir.py` and create a cycle. This settles the ordering question between Fabian (leaves first: `db`, `roster`) and Luna (pure functions first, schema/`tx` late): the order is bottom-up, the pure modules sit near the bottom anyway, and a pure move of `db.py` changes no semantics. The migration-from-old-DB tests guard it.
3. A patched name must be patched where it is used, and it must be looked up at call time. Modules refer to patchable names through the module attribute (`adapters.ADAPTERS`, `roster.load_roster`, `sessions.project_id`, `handoffs._tmux_pane`, `notices.start_watcher`), never through `from .x import NAME`: a from-import binds the name at import time, and a patch of the defining module would no longer reach it (Fabian review 2). `mock.patch.object(anjir, "ADAPTERS")` does not affect a function that now lives in `anjirlib.core.send`. When a group moves, its tests' patch targets move to the defining module in the same step. The facade keeps `from anjir import X` working for callers (only tests import anjir; hooks call the CLI). Heaviest seams: `ADAPTERS` 20×, `project_id` 8×, `load_roster` 6×, `_tmux_pane` 5×, `start_watcher` in every test.
4. One import-surface test locks the public names of `anjir.py` (Fabian 9). One subprocess test runs `~/.local/bin/anjir` (and the script path) from another cwd, because only that proves how the path resolves (Fabian review 1).
5. Gates. The unit suite (408+) on both interpreters gates every step. The F1 black-box matrix is slower (a subprocess per case) and gates F12 and F13, the slices that change output; it is run per class, not after every move (Fabian review 4).
6. Out of scope for pure moves: the process-global `SIGALRM` deadline and the 38 broad `except Exception` sites stay as they are until F13, because changing them is not a pure code move (Fabian review 5).

**Tests move with the code (slice FT, user 2026-09-25 19:50: "test_anjir.py ini luput").** `test_anjir.py` is 4899 lines after F2, larger than `anjir.py`. Right after F2, slice FT creates `anjir/tests/` and does three things:
- shared fixtures (`Base`, `Fake`, `WBase`, `HBase`, and similar) move to `tests/support.py`;
- the foundation and API classes (`TestFoundationNet`, `TestApiRegistry`, `TestApiServer`) move to their own files;
- the test command becomes `python3 -m unittest discover -s tests -t tests` from the repo root (after FR; in agent-orchestrator it was `cd anjir && …`), and the total test count must be identical before and after the move.

From F3 on, each extraction step also moves that module's test classes to `tests/test_<module>.py` in commit (a).

**Order**
1. `db`
2. `roster`, `envelope`
3. `adapters`
4. `protocol`
5. `sessions`, `send`
6. `notices`
7. `outbox`
8. `handoffs`, then `handover`. The audit found a cycle between session binding and handoff delivery. It is broken by the call site: `_deliver_seat_handoff` is called by the CLI after `register`/`name` (the `cli` layer), not by `sessions`, so `handoffs` depends on `sessions` and not the other way round. `handover` imports `handoffs` (accept prints the seat handoff); `handoffs` does not import `handover`.
9. `views` and `render`: split data from text
10. `cli`

## 6. Slices (each one reviewable on its own)

| # | Slice | Scope | Done when |
|---|---|---|---|
| F0 | hygiene | fix the `doctor` SessionStart check (accept `anjir session-start`); README "current state" section | `anjir doctor` has no false fail; tests |
| F1 | characterization net (Luna 2-4, Luna review 2) | only the gaps the existing 408 tests do not cover (baseline = the existing suite): (1) the executable and the script path run through a subprocess from another cwd; (2) the import-surface list of `anjir.py`; (3) read-only DB and guard order for every writing command (`send`, `wrap`, `handover`, `extend`, `waive`, `adopt`, `register`); (4) `install_hooks` beyond what `TestGate.test_install_hooks` already covers (that test covers idempotence, `.local` chaining and `core.hooksPath`): the written hook must name the entry script (`anjir.py` or the `anjir` binary), not a module path, once `install_hooks` moves into `anjirlib` (its default `os.path.abspath(__file__)` would silently change); plus the generated script's fallback (missing binary or python means exit 0); (5) `status`/`standup`/`log` output snapshots for one fixed DB (`doctor` probes live binaries and is covered by `TestDoctor` instead); (6) direct unit tests for the tail helpers (`_tail`, `_fit`, `_cc_chain`, `codex_messages`); (7) migration from a pre-C4 schema DB | each of (1)-(7) has at least one test, and all pass on both interpreters; the list is closed (new gaps go to the slice that finds them) |
| F2 | package, `db`, API skeleton | `anjirlib/__init__.py`, `core/db.py`; `api/registry.py`, `api/http.py`, `anjir serve` (127.0.0.1, `ThreadingHTTPServer`, read-only token file 0600, `serve.lock`), the identity resolver, `/v1/health`, `/v1/events` (SSE from `events`: 0.5 s poll, AD4), `anjir serve --schema`, `doctor` server check; facade re-exports | suites identical; the subprocess path test passes from another cwd; HTTP tests: refused without a token, a write refused with the read token, health, one event streamed after a write from a separate connection, a second `serve` refused |
| F3-F11 | one extraction step each, in §5 order | (a) code move + patch-target move; (b) that module's operations from the AD3 list, if any | suites identical after (a); after (b) read operations pass schema tests in-process and over HTTP, and write operations pass in-process and get 403 over HTTP |
| FA | principals (AD8) | `anjir serve --pair` (tty-only pairing, hashed tokens, revoke), principals per surface plus "agent via HTTP", the allow-list and deny-list, an audit event per HTTP write | tests: a paired UI token can call allowed writes and not denied ones; the disk read token can never write; pairing refused without a tty; no write op reachable over HTTP before FA |
| F12 | views/render split | `status`, `standup`, `log`, `inbox`, `doctor` return dicts as operations (the office view reads these); renderers print | CLI output byte-identical (F1 matrix) |
| F13 | CLI | `main` becomes dispatch only; `wrap_main` folded in; shared send/outbox validation | F1 matrix unchanged |
| F14 | inventory | `anjir doctor --inventory` prints commands, tables, hooks and their live state (Fabian 10) | used by the README |
| FV | versioning | SemVer for `pyproject.toml`'s `version` field (`0.0.0` since FU), a `CHANGELOG.md`, and the first git tags — starting with tagging FU's merge commit retroactively and writing its CHANGELOG entry | `pyproject.toml` carries a real version; `CHANGELOG.md` exists with an entry per tagged merge; FU's merge is tagged |

Product slices come after F14, each with its own spec. The order follows the user's answer to §7:
- R1 `runs` + `anjir run` (AD5); the B2 task lease grows from it (pm decision: the separate B2 spec is superseded);
- R2 chat channel (ChatGPT) on the API with its principal (AD8);
- R3 UI in TypeScript on the API, later the virtual office;
- memory (AD7): the per-prompt client and the VPS service, after the brain-poc code is read.

## 6b. Product features requested 2026-09-25 (after the foundation; each needs its own spec)

**P1. Role-scoped review briefs** (user 22:28 and 22:34: "harusnya masing2 punya scope sendiri sesuai keahliannya ... jadikan fitur anjir juga").
- A review request to several seats becomes one brief per seat, built from each seat's roster `duties` (and later a `review_focus` field). It works like choosing a subagent type, not only a model.
- Example: Fabian (Senior BA) gets intent, requirements, trade-offs and user risk; Luna Maya (QA) gets the literal dry run, tests and regressions. Each brief stays open-ended within its role.
- It ships as an anjir operation (for example `review_request`) used by `anjir send --verdict --review`. Until then pm does it by hand (memory `feedback-role-scoped-review-briefs`).

**P2. Personas** (user 22:34; precedent: Octop's "16 MBTI persona templates + custom system prompt").
- Each seat gets a character next to its expertise: a personality template (MBTI-style), a way of speaking, and humour.
- The goal is ANJIR's original one: talking in a harness should feel like a relaxed ChatGPT conversation, not like talking to a CLI machine.
- User decisions:
  - (a) the persona applies when a seat talks to the user too, not only between seats;
  - (b) seat sessions are exempt from the global "Strict Professional Tone" rule and from caveman mode, while ordinary sessions stay formal;
  - (c) **"lu/gw"-style pronouns stay forbidden** (lu, gw, elu, gue, loe, lo, gua) in every persona. Casual, yes; those pronouns, never.
- Changing `~/.claude/CLAUDE.md` for (b) is a global config change. It is a step in P2's plan and needs the user's go at execution.
- Stored in the roster as a new optional field, for example `persona = "ENFP; playful, warm, quick jokes; Indonesian casual without lu/gw"`, delivered with the profile.

**Priority change:** if P2 makes harness chat comfortable enough, R2 (talking from ChatGPT/claude.ai, and capturing those chats) drops in priority (user 22:34).

## 7. Decisions

Decided by the user (2026-09-25): ANJIR is one product, and memory is part of it (AD7); API-first, where the extracted pieces become API operations right away (AD3).

Decided by the user: Python 3.12 floor (AD9). Decided by pm, with reasons in the ADs: Python stays the core language; the B2 lease grows from R1; the CLI and hooks stay in-process.

Open for the user: which comes first after the foundation — (a) watching agents that work in the background (R1), (b) talking to ANJIR from ChatGPT (R2), or (c) the web UI (R3). pm recommends (a).

## 8. Review log

- Rev 13, SO2a, 2026-10-28 (`docs/specs/2026-10-16-anjir-so2a-design.md` §3.7, `docs/intent/so2.md`): AD2 now names two owned stores split by recovery goal (`state.db`, `config.db`) and retires the roster after its one-time import; the User config paragraph describes `config.db`, the shipped defaults and the plain files `bootstrap.toml` and `policy.toml`; AD8 records terminal-only `anjir config` writes and a read-only API, with paired user UI CRUD only after FA and no claim that it exists; the §2 snapshot lines about the roster are kept and marked historical. External harness transcript ownership and the absence of daemon memory are unchanged. Not changed: SO2b (single/pool seat attribute), FA, FH1, FH3, P2 stay with their roadmap owners.
- Rev 11, user questions and decisions 2026-09-25 20:17-20:34: Octop and TencentDB Agent Memory were read (READMEs, INSTALL.md, the Memory Core API doc, LICENSE, issues). AD9 becomes a uv-managed venv (the Octop pattern, slice FU, which needs install approval). AD8 gets `~/.anjir/policy.toml`. AD7 is rewritten as the L0-L3 knowledge pipeline, with the TencentDB-vs-DIY decision moved to a spike spec.
- Rev 8, user decision 2026-09-25 17:49: the floor is Python 3.12, tested on `python3.12` and `python3` (3.14). The 3.9 compatibility code and the `/usr/bin/python3` gate go. Config is TOML. "Both interpreters" in §5 and §6 means 3.12 and 3.14 from here on.
- Rev 7 also answers Luna Maya `m-3ac67508f897` (review of rev 6): point 1 is the same as rev 5's and is covered above; point 2 is taken: "agent via HTTP" is read-only, and agents write only through the CLI with their session identity (AD8).
- Rev 7, Luna Maya `m-d55e7953553f` (review of rev 5, blocking 1-2): an operation is a public use case from a closed AD3 list, not every moved function, and internal helpers are never registered. Write operations are registered but refused with 403 over HTTP until FA, with read-schema and write-403 tests per layer (AD3, §5.1, F3-F11).
- Rev 6, Fabian `m-0d6d47652eac` (blocking 1): the token on disk is read-only; write credentials are only minted by tty pairing and stored hashed; a principal "agent via HTTP" is added; every HTTP write logs its principal (AD3, AD8, F2, FA). Non-blocking 2-6 taken: SSE watches `state.db-wal` with a 1 s poll fallback (AD4); `ThreadingHTTPServer` (AD3); the server lifecycle, lock and doctor check (AD3); the identity resolver comes first and operations take identity as input (AD3, §5.1); the VPS memory service has its own auth and returns delimited data (AD7).
- Rev 5, user decisions 2026-09-25 16:57-17:02: ANJIR is all-in-one (AD7 rewritten: memory is an ANJIR component); API-first (AD3 rewritten: operation registry, two ways in, `anjir serve` from F2, HTTP writes only after FA); AD4, AD8, AD9, §4, §5.1, §6 and §7 were updated to match. Fabian's (AD3, library first) and Luna Maya's (no server before a second surface) earlier positions are superseded by the user's decision; the safety part of both is kept, because hooks never depend on the server.
- Rev 4, Luna Maya `m-921acc8c53c7` (blocking 1): the outbox spool is authoritative for pending intent until drained; the delivery report is a projection; AD2's first sentence is limited to recorded operational state. Note 2 taken: F1 item 4 now names only uncovered behaviour, including the `__file__` path risk an extraction would introduce.
- Rev 3, Luna Maya `m-8c372df200fc` (blocking 1): AD2 now separates the canonical ledger from classified files, and names the Codex outbox spool and delivery report as persistent transport artifacts owned by `outbox`. Note 2 taken: F1 is a closed list of seven gaps, with the existing suite as the baseline.
- Rev 2, Fabian `m-b702e2546349` (blocking 1): the package is `anjir/anjirlib` (§4), because `anjir.core` cannot be imported while `anjir/anjir.py` is the entry. Non-blocking notes 2-5 were taken: patchable names are looked up through the module attribute (§5.3); the config file is JSON (AD7); the F1 matrix gates F12/F13 (§5.5); `SIGALRM` and the broad excepts stay until F13 (§5.6).
