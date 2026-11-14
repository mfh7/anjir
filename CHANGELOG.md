# Changelog

All notable changes to anjir. Versions follow [SemVer](https://semver.org/): a feature slice bumps the minor
version, a fix, refactor or docs change bumps the patch; 0.x until the CLI/API contract is declared stable.
Versions before 0.12.0 were tagged retroactively on 2026-09-26 (FV). The first release, called "v1 wrapper" in older docs, is 0.1.0.

## [0.39.0] - 2026-11-08
### Changed
- LANE-PRUNE part A: a Claude subscription account that is no longer usable (its `/api/oauth/profile` reports a subscription status other than active) disappears from `capacity.sh --machine` and from the aiquota dashboard, with no row and no heading, instead of showing an unknown or `HTTP 429` row. Answers are cached per account in `~/.anjir/lane-liveness.json`. `anjir pm start` / `pm-launch` and `anjir refresh` refuse with exit 2 to start a PM or successor on such an account (account b is `CLAUDE_CONFIG_DIR=~/.claude-b` or the `claude-b` executable), and "nothing was started". PF is unchanged: a removed account leaves PF its existing "missing required window" refusal.
## [0.38.0] - 2026-11-08
### Added
- R3.1: the read-only web view (`anjir ui`) becomes a readable monitoring console in the approved look (`DESIGN.md`, mockup `docs/design/r3-1-final.html`). Six regions: Projects, Floor, Needs you, Unanswered, Recent seat runs, Competence. Every region and strip figure shows a truthful loading, empty, error or not-read state, and a source that failed or is not migrated never yields an empty or zero claim. Seven-day default filters with visible hidden counts and show-all toggles; long messages and run results expand in place; project strip cells and room controls are buttons that focus the target room; light, dark and system schemes; every target at least 44 px; reduced motion honoured. Five self-hosted IBM Plex woff2 faces, no remote request.
- API (read only, no schema change): `status` takes optional `dead_older_than_days` and returns `projects` (one human label per project id); `inbox` takes optional `older_than_days`; both reject values below 1 with HTTP 400. `competence` returns the configured `actors` list and the ledger `sync` state (`hub`, `synced_at`, `skew`). The UI reads `status` and `inbox` by POST JSON.
- The server serves `.woff2` assets as `font/woff2` and the UI CSP adds only `font-src 'self'`.

## [0.37.1] - 2026-11-08
### Fixed
- ORPHAN-CLOSE-LEADER: `anjir seat-run-close` now closes a run whose recorded `leader_pid` is gone, without waiting 24 h and without being held by the shared `seat_runner --serve` daemon. When a row records a leader, a live leader whose start matches `leader_started_at` still refuses `process-alive` at any age; a recorded `process_group` that still has a live member also refuses it and the explanation names the group, so a tree that is still ending is never closed; otherwise a dead or reused leader makes the run closable once `started_at` is strictly older than `LEADER_GRACE` (60 s) before now, else `too-recent` names the 60 s bound, and `runner_pid` is not consulted. A spawn whose leader start cannot be read stores `leader_started_at` NULL, so a live leader with no stored start is judged alive. A normal end now updates conditional on `ended_at IS NULL`, so it never overwrites an orphan close or adds a second competence event. A row with no `leader_pid` keeps the 24 h `RUN_WINDOW` and `runner_pid` rules unchanged, and the refusal order, the four written columns, the stdout line and containment are unchanged.

## [0.37.0] - 2026-11-07
### Added
- ORPHAN-CLOSE: `anjir seat-run-close RUN_ID --reason TEXT` closes one seat run whose process died without an end row, instead of a hand-written ledger edit. `--reason` is required, stripped, 1-200 characters and one line; success prints `seat-run <id> closed orphan started=<UTC ISO> reason=<reason>` and exits 0. Refusals exit 2 with one stderr line naming the rule (`unknown-run`, `already-ended`, `refused-row`, `too-recent`, `process-alive`) and write nothing. On success one transaction sets `ended_at`, clears `exit_code`, sets `verdict` `error` and `verdict_line` `orphan closed: <reason>`, leaves every other column unchanged, and appends the normal run-close competence event where a normal end writes one. Containment needs no change: the closed row is ended and follows its existing precedence.

## [0.36.0] - 2026-11-06
### Added
- VERDICT-GUARD: `anjir seat-run --task ID` (optional, at most once, `[A-Za-z0-9._-]{1,64}`, stored in the new nullable `seat_runs.task` column). When a run names a task, the Claude rules `claude-after-ok` and `claude-two-blocks` count only the runs of the same project, slice, phase, canonical seat and task, and the refusal names the task, so a task's first review round is no longer refused for an earlier task's `OK` or two blocks. A run without `--task` keeps today's whole-slice count, `model-separation`/`no-first-pass`/`no-project` and the `senior-advisor` exemption are unchanged, and rounds on other models stay counted by the pm's rounds ledger.
- VERDICT-GUARD: `--result-root ROOT --result-file RELPATH` now work without `--pi-json`. A review brief names its report as the result file and puts the verdict on its first line: the verdict is `parse_verdict` of the first nonempty line of the fresh, contained file, the final chat text is never read, and a missing, stale or outside-root file (or a first line with no verdict) records `none` with one diagnostic line on stderr. A nonzero exit still records `error`, and a launch without the pair keeps the whole-log scan.

### Upgrade
- Restart idle runners after installing: a runner started before this release refuses a request that carries `task`, and judges only the final chat text of a non-Pi-JSON run.

## [0.35.1] - 2026-11-04
### Changed
- QUOTA-SEAT: the quota dashboard (`aiquota`) names a Team or Enterprise seat before the metered plan, from the live profile's `seat_tier` (and `seatTier` in `.claude.json`): account b now reads `Team Premium (Max 5x)` instead of `Max 5x`. Without a seat tier, or outside a Team/Enterprise organization, the label is unchanged.

## [0.35.0] - 2026-11-03
### Added
- R3: four read operations on the local API. `status` (`{all_sessions?: boolean}`) returns every session of every project with `name, seat, actor, nickname, position, harness, alive, model, model_source, project_id, last_seen` plus `hidden_dead_auto`. `inbox` (`{}`) returns open verdict blocks, pending verdict requests and stale unanswered messages of every project, each with its conversation's `project_id`. `runs` (`{slice?, limit?}`, limit 1-200, default 50) returns the newest executed and refusal `seat_runs` rows. `competence` (`{actor?}`) returns the rows `anjir competence show` prints. All four are `read`, appear in `anjir serve --schema`, and return only the R1-R4 field allow-lists.
- R3: `anjir serve` answers `GET /ui` and `GET /ui/assets/NAME` without a bearer token, after the unchanged `Host` check: the committed Vite build (`index.html` plus hashed `.js`/`.css` assets), byte for byte, with `Cache-Control: no-store`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer` and a restrictive `Content-Security-Policy`. Any other path under `/ui/` is 404, a POST is 405, and no `/ui` response reads the token.
- R3: `anjir ui [--host HOST] [--port PORT] [--open]` prints one line `http://HOST:PORT/ui#token=TOKEN` for the running server (defaults `127.0.0.1:7788`); a missing or refused token file exits 2, a stopped server prints one stderr line and exits 0, `--open` calls `webbrowser.open` and exits 1 when it fails. The command writes nothing.
- R3: the page, React + TypeScript under `ui/` built with Vite into the committed `anjirlib/ui/static/`: four panels (Sessions, Inbox, Runs with an optional slice filter, Competence), live refresh from `/v1/events` as a signal only, a reconnect with the last id under a 1-30 s backoff, a 20 s timeout per panel request, and panel-local errors. Ledger text reaches the DOM only as React text.
- R3: `scripts/ui_types.py` generates the committed `ui/src/api-types.ts` from `registry.schema()`; `scripts/ui_checks.py --root .` checks the package/script sets, the locked versions, the tsconfig options, the built file set, the forbidden-token scans and the built `index.html` references. `pnpm --dir ui test` runs the TypeScript unit tests under Node's built-in runner; no new package was added.

### Security notes
- R3: the read token reaches the page only in the URL fragment (`/ui#token=...`), which the browser never sends, and the page immediately replaces the history entry with `/ui`. The page sends the token only as `Authorization: Bearer` on `/v1/*`, never in a query string or a cookie, and keeps it only in memory (no storage). The served `/ui` files contain no token and no ledger data.
- R3: the `/ui` responses carry a strict `Content-Security-Policy` (`default-src 'none'; script-src 'self'; connect-src 'self'; style-src 'self' 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'`), `nosniff`, `no-referrer` and `no-store`; the server stays bound to `LOCAL_HOSTS` and the asset route serves only real files inside `anjirlib/ui/static/assets/`.
- R3: read-only. The page sends no request to a write operation, HTTP writes still answer 403, and Pi's allow-list is unchanged. No write operation was added and no write became reachable over HTTP.
- R3: accepted local exposure (spec D13): the printed `anjir ui` URL is itself a secret, and `--open` may expose its token in the browser launcher's process argv to other local users while the launcher runs.

### Notes
- R3: the probe cost of `status` and `inbox` stays as it was. On a live ledger `status` took 6281 ms and `inbox` 2541-3039 ms (above the 2 s trigger of spec open question 2), so probe cost and caching are a later slice (roadmap backlog row 38).
- R3: the built `anjirlib/ui/static/` is committed and the build runs only on the authoring Mac (Node 22.18 or later, pnpm, `pnpm --dir ui install --frozen-lockfile`, `pnpm --dir ui build`); runtime stays Python stdlib plus a browser, with no Node, pnpm or `node_modules` on the VPS, in the Python tests or in `anjir serve`.

## [0.34.1] - 2026-11-03
### Fixed
- PI-N1 follow-up: `scripts/pi_n1_live_driver.py` uses the canonical seat ids `project-manager` and `code-writer` instead of `pm` and `dev`, so its live cases keep working after the seat-name compatibility window closes. Seat values read back from stored rows go through `seat_names.canonical`. Test tool only, no product change; live `--case refresh` on the VPS: 18 of 18 assertions OK.

## [0.34.0] - 2026-11-03
### Changed
- PI-N2: verdict blocks now hold for Pi sessions. The generated git hooks (`pre-commit`, `pre-merge-commit`, `pre-push`, `pre-rebase`), the `anjir gate` CLI and `protocol.gate` treat `PI_SESSION_ID` as an agent identity. The caller order stays Codex, then Claude, then Pi: an inherited `PI_SESSION_ID` never overrides a Codex or Claude marker. An unregistered Pi caller gets the existing "not registered ... not gating" line. Claude, Codex and the user's own terminal are unchanged.

### Upgrade note
- Hooks installed by an older release keep their old text, so a Pi session is not gated in that repository until `anjir gate --install-hooks` runs there again.

## [0.33.0] - 2026-11-03
### Added
- PI-N1: `anjir operation --request -` reads exactly one JSON request on stdin and writes exactly one JSON response plus LF. Caller identity comes from `identity.from_env`, never from the request. Failures are the closed codes `INVALID_REQUEST` (exit 2), `DOMAIN_REFUSED` (exit 3) and `CORE_UNAVAILABLE` (exit 4). It never creates or migrates a database: a missing or unreadable one is `CORE_UNAVAILABLE`. Allow-list: reads `health`, `roster`, `sessions`, `whoami`, `handoffs_list`; writes `wrap`, `claim`, `handover_offer`, `handover_accept`, `handover_cancel` (registered Pi identity only). `register` and `send` are not operations.
- PI-N1: the Pi extension (`pi-extension/anjir.ts`) reads `anjir serve --schema` once at start and registers the allow-list as deferred `anjir_<operation>` tools generated from that schema. The project file `.pi/settings.json` sets `"defaultTools": ["+tool_search"]`; Pi applies it only in a trusted project. If the schema is unsupported or unreadable, no anjir tool is registered and one notice `anjir tools unavailable: <reason>` is shown; Pi stays usable.
- PI-N1: a Pi PM started by `anjir pm start` / `pm-launch` gets a per-session carrier script exported as `ANJIR_PI_REFRESH_COMMAND` (parallel to Claude's `ANJIR_CLAUDE_COMMAND`); it keeps the session's sandbox profile and the profile's own `pi-<suffix>` executable.
- PI-N1: Pi refresh. The extension command `/anjir-refresh {"title":"...","body":"..."}` (or `{"file":"..."}`) runs exactly one `anjir pi-refresh`. Python makes every check before any write, creates the ordinary core offer and starts the detached `anjir pi-refresh-relay`, which opens the successor in a new tmux window and sends `/quit` to the sender only after core accept, the accepted-notice outcome (each wait at most 120 s) and sender idle (at most 120 s). Failures leave the offer and the sender alive and print the manual `anjir wrap`, then `anjir handover` path.
- PI-N1: facts schema 2 for Pi (session id, pid, `pid_ns`, cwd, `{provider,id}` model, context `{used,window}`, idle, endpoint, observed-at). `anjir context` for Pi prints `context: <percent>% (<used>/<window>) model=<provider>/<id>`, or `context: unavailable (Pi did not supply context usage) model=<provider>/<id>` (exit 0); invalid, missing, dead or mismatched facts give `context: unavailable (<reason>)` (exit 2). Schema 1 facts stay readable. There is no `sessions.last_model` fallback.
- PI-N1: `anjir seat-run` accepts `--pi-json`, `--result-root ROOT` and `--result-file RELPATH`. A child argv with executable basename `pi` and `--mode json` (or `--mode=json`) is judged only by the fail-closed terminal-result rule (`anjirlib/core/pi_results.py`): no end or a nonzero exit, empty or unevaluable output, and an aborted, error or tool-call stop never give `ok`, `blocking` or `blocked`. A fresh result file (absent then created, or changed hash, beneath ROOT) is consulted last. The child's stderr goes to `<log-path>.stderr` and is never merged into the evaluated log.
- PI-N1: `scripts/pi_n1_live_driver.py`, the isolated PTY acceptance driver (cases `tools`, `context`, `verdict`, `seat-result`, `refresh`, and the `--cost` runs). It is a test tool, not a product command.
- PI-N1: `docs/evidence/pi-n1/` holds the PI4 disposition matrix with its generator, validator and byte-equal PI4 source inputs. Every PI4 requirement, rule and hook is kept, moved or marked needs a decision; PI-N1 decides none of the later ones.

### Changed
- PI-N1: the five identity-bound registry writes (`wrap`, `claim`, `handover_offer`, `handover_accept`, `handover_cancel`) accept a registered Pi session as well as a registered Claude session; every other caller is still refused before any write.
- PI-N1: the `anjir refresh` relay and `pi-refresh` resolve tmux at call time (`handoffs.TMUX_BIN` if executable, then `shutil.which`, then `/usr/local/bin/tmux`, `/usr/bin/tmux`). Without a tmux binary `pi-refresh` refuses with `tmux not found` before any write. `handoffs.TMUX_BIN` and the C4 pane lineage are unchanged.
- PI-N1: the facts validator, `Pi.is_alive` and the refresh idle gate share one pid-namespace rule. When the facts `pid_ns` and the reader's own differ, the pid liveness test is skipped and the endpoint connect alone decides.

### Fixed
- PI-N1: the `accepted` handover notice no longer tells a backup recipient "you no longer hold <seat>". The body now follows the selected recipient: a backup that is the receiver reads `you are the backup recipient and now hold <seat>.`, a backup that is not the receiver reads `you are the backup recipient and do not hold <seat>.`, and the sender keeps the old wording. Routing, the `(as backup for <seat>) ` prefix and the tail are unchanged (backlog row 28).
- PI-N1: a Pi killed inside the VPS PM sandbox kept its seat. Its facts carried a pid from the sandbox pid namespace, and on the host `os.kill` reached another process (`PermissionError`), so liveness stayed unknown. The shared pid-namespace rule above ends it; facts gain the additive `pid_ns` field.

### Upgrade
- A Pi PM session started before this release has no `ANJIR_PI_REFRESH_COMMAND` carrier, so `pi-refresh` refuses for the `project-manager` seat there. Restart it with `anjir pm start`.
- Load the extension with Pi and trust the project for `.pi/settings.json` to take effect; `anjir` must be on PATH for the Pi process.

## [0.32.2] - 2026-11-02
### Changed
- MUT-PMD: mutation-killing tests for `pm_done.py`, `pm_start.py` and the occupancy release helpers (cloud mutmut: 44 -> 10, 73 -> 6, 8 -> 6 survivors, all remaining equivalent). Tests only.

## [0.32.1] - 2026-11-02
### Fixed
- SANDBOX-CODEX: the PM sandbox write list (`pm` group of `seat-write-list.json`) now grants `{home}/.codex`, `{tmp}/codex-daemon-{uid}` and the four opencode directories (`pm-codex-home`, `pm-codex-daemon`, `pm-opencode-data|cache|state|config`). A PM session can run `codex exec` and `opencode run` directly; before, codex failed with "could not create PATH aliases: Operation not permitted".

## [0.32.0] - 2026-11-02
### Added
- PM-DONE: `anjir pm done --title TITLE` (body on stdin) writes the handoff keyed to the project-manager seat and releases the seat; only the holder in this project may run it.
- `anjir pm start` passes the initial prompt `Run: anjir register --name project-manager` (pi: `--harness pi`) so the started session takes the seat.

### Changed
- Mutation-killing tests for competence and sync (cloud mutmut run: competence 220 -> 58 survivors, sync 305 -> 46, all remaining equivalent).

## [0.31.1] - 2026-11-02
### Fixed
- TMPDIR-GATE: `scripts/gate.sh` no longer needs the caller to set a safe `TMPDIR`. A caller `TMPDIR` that passes through a symlink (the default macOS `/var/folders/...` is one) or is longer than the 43 bytes the suite's unix sockets leave is replaced by the unset-`TMPDIR` fallback, now `<platform tmp>/anjir/<p>/g-<slice>` (was `gate-<slice>`, 3 bytes too long for a slice such as `tmpdir-gate`; SLICE is limited to 12 characters instead of 18). A safe caller `TMPDIR` is still kept unchanged. The ledger guard is not relaxed.

## [0.31.0] - 2026-11-02
### Added
- SYNC: `anjir sync`, `anjir sync hub TARGET:PATH|--clear`, `anjir sync status` and `anjir sync seats-export DIR`. Competence events merge across machines through one JSONL hub file on a VPS, reached over `ssh` with `flock`; no service. Merge is `INSERT OR IGNORE` in one transaction; push appends only events the hub lacks.
- Seat definitions are exchanged as one snapshot per machine and only compared; adoption stays `anjir config import` from the user's terminal. `config.db` is never written by sync.
- `competence fit` and `show` end with the event age line; a labelled or `develop` run gets a notice when the last sync is older than 24 hours.

## [0.30.0] - 2026-11-02
### Added
- COMPETENCE: `seat-run --stack S --tier low|mid|high`, append-only `competence_events` written at run close, computed standing (unproven, proven, probation, stale, retired) and `anjir competence fit|show|declare|calibration|defect|retire|reinstate`.
- Host admission for phase `develop`: labels are required; an actor above its ceiling, on probation or retired is refused before any model call, with no override. Unproven actors are capped at `mid`.
- `scripts/competence_replay.py` reads a ledger copy for threshold evidence.

### Upgrade
- Restart idle runners after installing. An older runner refuses a labelled request and runs an unlabelled `develop` unchecked.

## [0.29.0] - 2026-11-02
### Added
- `anjir pm start [--harness claude|pi] [--model M] [-- argv]`: starts a PM from inside any repo. Root and worktrees root are derived; harness and model are remembered per project; the harness follows the model id and a mismatched pair is refused.
- `openai/gpt-6.1-sol` (actor `sol`) may fill seat `project-manager`.

### Notes
- A Pi PM has no context gate and no automatic refresh yet. `anjir pm done` is not built yet.

## [0.28.0] - 2026-11-02
### Added
- ROSTER: 21 generic canonical seats with divisions and `reports_to`, ten shipped actors, five `code-writer` placements.
- Host policy admission: a seat-run outside the seat's allowed models is refused before any model call, with no override.
- `anjir config acknowledge KIND ID` records that a changed default was seen.

### Changed
- Old seat names work as aliases with a notice until PI-N1 closes; `reviewer` is retired and refused. Guards compare canonical seats across old and new runs.
- An unedited legacy roster record no longer overrides the shipped seat; its body stays stored.

### Upgrade
- Restart idle runners after installing: a runner started before 0.28.0 skips the new admission check and may refuse config it cannot read.

## [0.27.3] - 2026-11-02
### Added
- MP2: a runner publishes the digest of the build it loaded as `code_digest` in `runner.json`. An installed client
  whose build differs prints `anjir: a newer build is installed; restart the runner when idle`; `anjir pm-launch`
  prints the same line and `anjir status` shows it as a `RUNNER` line. The request still goes through unchanged. An
  install never touches a running runner, and the operator restarts it when idle (F-V2-6).
### Changed
- MP2: `scripts/install.sh` publishes the wrappers from private staging.
### Fixed
- MP2: events carry their project, so a project's default status no longer shows another project's undelivered
  event text (F-V2-3). Unstamped and dangling events follow the orphan rule.

## [0.27.2] - 2026-11-01
### Fixed
- MP1: a sandboxed PM can do PM work. `expand_policy` builds the `anjir-home` and `.git` read-only exclusions for
  seats only, and `vps_argv` takes `pm` so the PM argv prefix adds neither read-only bind: a PM profile writes its
  anjir home and commits in the main repository and in worktrees (F-V2-2, F-V2-5). Seat limits are unchanged, and
  the final deny on the control directory stays in a PM profile.
- MP1: the `pm` write list gains `{tmp}/claude-*-cwd` and `{tmp}/zsh*` (F-V2-4). The `claude-*-cwd` star compiles to
  `[0-9a-f]+` for seats too, because the observed names are hexadecimal. The Mac regex match ignores case.
- MP1: `seat_reports` classifies a `claude-*-cwd` name with the profile's star, so a write refused under a non-hex
  name is reported `denied`, not `expected-denied`.

The two-PM check runs after the merge and install on the installed build (spec, Post-merge check). The
choice-8 denials stay denied.

## [0.27.1] - 2026-10-31
### Fixed
- QK: `scripts/quota_lib.py` reads `~/.config/opencode/kenari-oc.key`. Plugin kenari v0.2.2 renamed
  `kenari.key` to `kenari.key.disabled` and moved the opencode lane to that per-lane key, so `fetch_kenari()`
  raised `FileNotFoundError` and the Kenari quota lane went stale. The old path was a symlink to the same file,
  so the key in use does not change.

## [0.27.0] - 2026-10-28
### Added
- SO2a: installation configuration is an anjir-managed store. `config.db` sits beside the served `state.db`
  (the main filename of the connection, never an ambient `ANJIR_DB` or the cwd), holds the user's full
  replacements of seats, actors and the team name, and is created and migrated once by the first writable
  open under `BEGIN IMMEDIATE`; a read-only open never creates it and exits 2 with `config.db missing or not
  migrated; run any anjir command outside the sandbox once`. Configuration follows three layers: shipped
  defaults, user replacements, project ID selection; the effective hash, display and selection rules are
  unchanged.
- SO2a: `anjir config show [--json]`, `export DIR`, `import DIR [--replace]`, `rm`, `diff`, `reset` and
  `import-roster [PATH] [--force]`. Writes (`import`, `rm`, `reset`, `import-roster`) need the user's
  terminal and are refused for harness sessions and PI1 markers before any input is read; `show`, `export`
  and `diff` are reads for every caller. The export holds only the user's rows (no paths) and moves
  configuration to a second host; personas are opaque text kept byte for byte. The API gains the READ
  operation `config_show` only; no configuration write is registered. `anjir doctor` reports a skipped
  import, a present retired roster, a changed or dropped override base, ignored IDs, stale project pointers
  and a bootstrap error.
- SO2a: `~/.config/anjir/bootstrap.toml` (`schema = 1`, optional `home`, `[stores]` `state`, `memory`,
  `backups`, `cache`, `[integrations]` `venv`, `claude_home`, `codex_home`) and a path service,
  `anjirlib/core/paths.py`, with the precedence environment, bootstrap, default; paths must be absolute,
  `stores.config` and every unknown key are rejected, and a writable open records a `bootstrap_read` event
  (path and SHA-256 only). The installer and wrapper take the home, the managed venv and the state file from
  `python3 anjirlib/core/paths.py home|state|venv`, so a system `python3` 3.11+ is now an install
  prerequisite (checked before any write) next to the product's Python 3.12+. The Pi facts root is
  unchanged: the process `HOME/.anjir` unless `ANJIR_PI_HOME` is set, independent of `ANJIR_HOME` and the
  bootstrap file.
- SO2a: shipped defaults under `anjirlib/defaults/` (`manifest.toml`, `seats.toml`, `settings.toml`): the
  ten seats of the former sample roster, with no actors and no team name, so a fresh installation has
  session seats and profiles at once and a model-bound headless run keeps its no-actor refusal until the
  user adds an actor. A release changes only unreplaced defaults; a replacement records its base and
  `diff`/`reset` compare and return to the current default.

### Changed
- SO2a: an existing `roster.toml` beside the served `state.db` is imported once, at the first writable
  open. Seats keep their ID, order and fields; a seat without an `actors` list gets a legacy actor with
  the seat's exact ID and a null model, also for a headless position; no nickname slug, deduplication or
  guessed model. A roster that does not parse or validate is skipped: no user rows, the defaults apply,
  and one line `anjir: roster.toml not imported: <error>; fix it, then run anjir config import-roster` is
  printed per process. `anjir config import-roster` repairs it (`--force` after a successful import); the
  file is never read at runtime afterwards, nor written or deleted by anjir. A ledger that still needs the
  old seat-handle migration migrates only the seats the import validated.
- SO2a: read-only fix: a sandboxed or `mode=ro` open of an unmigrated store reports the one-line fix above
  and writes nothing; the recorder's no-actor refusal now names `anjir config export DIR; edit DIR; anjir
  config import DIR` instead of a roster edit.
- SO2a: unchanged on purpose: the occupancy contracts, the PI1 contracts (identity order, markers,
  public aliases) and the wire fields of `roster` and `whoami`. `config.db` and `state.db` are separate
  recovery goals, no atomic two-store backup is claimed, and no old state, config or external file is moved
  automatically. SO2b (single or pool seats) is not part of this change.
- SO2 master integration: the PX8 and PF runner, recorder, PM-monitor and containment loops that keep
  running around a `db.connect` or `config_store` call now also catch the configuration error (`AnjirError`)
  and handle it like a SQLite error (skip with a diagnostic, refuse the one request); `containment` exits 2
  on it. `anjir pm-launch` resolves the served ledger through the path service (`ANJIR_DB`, bootstrap
  `stores.state`, home) before it ensures the runner. PX8's own artefacts (the `anjir-pm-*` wrappers and the
  Seatbelt helper) stay at the fixed `~/.anjir`; with a relocated home or `stores.state` a sandboxed PM
  cannot write the served ledger until the operator repairs the PX8 write list.
- SO2 master integration: the `config_store.ensure` fast path now runs a non-waiting writable probe, so a
  read-only `state.db` is refused with exit 2 `state.db: not writable: <error>` instead of a raw SQLite
  error, while a writable ledger held by another writer still connects without waiting.
  `scripts/release.sh` also writes the version into `anjirlib/defaults/manifest.toml`, a fifth record.

### Removed
- SO2a: `roster.example.toml` and the instruction to copy it. README and `docs/reference.md` point to the
  shipped defaults and `anjir config`; the foundation spec (AD2, AD8, user config), `docs/process.md`
  §2.21 and §2.10 follow.

## [0.26.0] - 2026-10-28
### Added
- PF: seat launch preflight inside `anjir seat-run`, with no override (`--override` lifts none of it). Every
  launch carries `--brief FILE`, `--head COMMIT`, `--estimate Npct|Nrp` and `--basis RUN_ID|first-of-kind`;
  the runner refuses a request without these inputs before any spawn. After the existing guards the runner
  evaluates, in order: input grammar; P1 the child's final TMPDIR (absolute, writable, outside every git
  tree) and a literal brief lint (forbidden temp-root tokens and back-references to earlier briefs); P2 quota
  fit from `scripts/capacity.sh --machine` for the model's lane (`claude-*`, `openai/*` stored as `codex`,
  `kenari/*`, `zai/*`), every selected window `state=ok`, `source=api`, read at most 1800 s ago, usage plus
  estimate at most 95 % (Kenari: remaining_rp at least the estimate), compared exactly, plus an existing
  ended executed basis run of the same model and project; P3 a byte-equal stored brief under
  `.devrun/<slice>/briefs/`, the cwd HEAD equal to `--head`, a closed headless argv grammar for `claude`,
  `pi` and `codex` with the model given once and equal to the seat-run model, both re-read right before
  spawn. The runner owns the harness input: Claude gets the checked brief bytes on stdin, Pi and Codex get
  `/dev/null` and one fixed prompt argument naming the brief and cwd.
- PF: a refused launch writes one ended row `kind=refusal` (exit 2, verdict `blocked`, first reason as the
  verdict line) with `pf_json` (checks, reasons, selected capacity windows with read_at, no secrets) and a
  log holding every reason (`anjir: seat-run: pf: input|P1|P2|P3|P4: ...`); an authorized row stores the
  same `pf_json` before spawn. Refusal rows stay out of guards, basis checks, open counts and verdict
  totals; `anjir metrics` lists them apart. A refusal that cannot be stored prints `pf: record error` and
  starts nothing.
- PF: `anjir seat-run-check RUN_ID` and the P4 interface (computed containment of every ended run since a
  stored cutoff) ship inactive: `PX8_PF_CONTAINMENT_V1 = False`. Every authorized launch prints
  `anjir: seat-run: pf: P4 inactive; manual containment check required`, and the manual containment check
  between runs of `docs/process.md` §2.6 stays mandatory.

### Changed
- PF on PX8: a Claude seat run on account `b` stays refused (PX8 §5 grants no `~/.claude-b`); PF R2/R5's
  account `b` path is superseded for seat runs (decision row "PF master integration"). The `claude-b` pm
  wrapper is not affected.
- `docs/process.md` §2.6, §2.18, §2.21, §2.22 and `docs/templates/seat-brief.md` describe the PF contract
  (required inputs, the allowed temporary-files sentence, no override, the P4 activation boundary).

### Notes
- AC16 passed on Mac and VPS: real reader rows plus one real-reader accept/refuse seat-run pair per host
  (`docs/evidence/pf/capacity-integration.md`). Open: the claude lane is not readable from a disposable
  copied-file home (Mac keychain; VPS `reason=error`, one HTTP 429 observed) and the VPS has no kenari or
  zai key; PF refuses these readings as unreadable capacity.
- AC15 (enabling P4 on the merged PX8 runner and selector) is not done; it is roadmap backlog row 31.

## [0.25.0] - 2026-10-27
### Added
- PX8: process containment for seats on both hosts (decision A+). `anjir seat-run` hands each seat to one
  same-user runner, which starts it inside an OS sandbox built from one write list: Mac `sandbox-exec` with a
  per-run profile and a native helper, VPS (user `dev`, unprivileged) bubblewrap 0.12.0 whole-directory binds
  plus strace. A seat may write only its cwd, its own run area under `/tmp/anjir` and the listed shared
  paths; a self-test runs before every launch, and a failed self-test or wrong backend refuses the run
  without starting the harness. `--brief` stores the brief byte-equal with the row; `--resume-run`
  continues a Pi session in the same area. A refused launch with valid slice, phase, seat and model gets
  one ended `kind=refusal` row; argument errors (invalid metadata, malformed `--resume-run` or
  `--harness-ref`, duplicate options) stay local, and a refusal the runner could not store prints
  `refusal not recorded:`. A runner lost before it accepts a launch exits 2 with
  `runner connection lost:`; nothing is spawned and an existing log file is left unchanged.
- PX8: `anjir containment --root ROOT --slice SLICE --stamp FILE` judges the slice's seat rows started at
  or after the stamp from the ledger alone: the exit depends only on enforcement and the self-test; report
  rows (denials, expected denials, allowed-shared writes, late events) are printed but never set the exit.
  `sh scripts/gate.sh SLICE SCRATCH REF EXPECTED_TESTS` takes exactly four arguments and calls it; the PX2
  path/brief scan and the owner override are gone.
- PX8: `anjir pm-launch` and the installed wrappers `anjir-pm-claude` and `anjir-pm-pi` start a PM
  session under the same sandbox with its own row; hooks inside a seat are no-ops, so a seat never writes
  anjir state or claims a PM handoff.
- PX8: Mac denial reports come from one detached `log stream` recorder that survives runner restarts and is
  ingested by byte offset; VPS reports come from the strace output of each run.
### Measured
- VPS overhead of bwrap + strace on the full suite (Task 17, 881 tests, user `dev`): python3 3.12.3
  486.1 s plain vs 521.2 s traced (x1.07), venv 3.12.15 486.5 s vs 517.0 s (x1.06); both runs pass.
  No latency ceiling is approved (O2 stays open for the PM).
### Known limits
- L9: the Mac record is best effort; a denial or allowed-shared row can be lost under load, at a recorder
  restart or a reboot. Enforcement is not affected.
- L10: shared-path tags are reports only; a VPS path can be wrong or `unresolved` after a `CLONE_FS` thread
  or an unknown cwd.
- L11: VPS grants are whole directories; file or pattern entries go through a named parent or are
  `expected-denied`.
- L3: interactive Claude Code as PM on the VPS was not run; Pi PM was verified on the VPS and Claude and
  Pi PM on the Mac. Headless Claude seats on the VPS run after the deployment capability check
  (`ready: true`); a failed check refuses them as `claude-vps-unavailable`.
- Developer seats can write `.devrun/<slice>/` (inside their cwd), so their log and its verdict are not
  protected against the seat.
- Open after the Task 18 cutover: fixture ledgers of an earlier QA run listed in the live runner's
  `databases.json` are unreadable and logged at runner start (D3); a VPS write through `/proc/self/fd/N`
  is reported outside every grant (diagnostic only, D4); a PM row closed by `/exit` or `/quit` keeps
  exit_code NULL because the runner is not the PM's parent (D6); `anjirlib/core/handoffs.py` hard-codes
  `/opt/homebrew/bin/tmux`, so the `anjir refresh` relay fails on the VPS (PI-N1 fixes it).

## [0.24.5] - 2026-10-25
### Fixed
- `scripts/quota` (aiquota) shows the live Claude plan from `/api/oauth/profile` instead of the stale
  `~/.claude.json` value. Each Claude account keeps one profile state and requests the profile only when
  it is due: one hour after a success, ten minutes after a failure, and after a 429 no sooner than its
  `Retry-After` (seconds or HTTP-date, never capped). A healthy plan older than 3600 s + the lane interval +
  60 s (after a failed refresh: older than 3600 s) is marked `(live HH:MM)`, a file fallback is always marked, and a profile failure shows as its own dim note
  without hiding valid usage rows. Only Claude lanes read the profile; other lanes show their own plan.
- The TUI no longer crashes at start on a datetime/epoch clock mix in the plan heading.
- The generic `default_claude_ai` tier no longer overrides a usable Pro plan.
  Tooling only: no `anjir` CLI, API or database schema change; `capacity.sh --machine` output unchanged.

## [0.24.4] - 2026-10-23
### Fixed
- The full suite is green on the VPS `dev` account (it had 24 failures identical to master). The
  containment check (`scripts/containment.sh`, spec PX2 §3.2 mirror kept byte-identical) now uses one
  perl byte scanner on every host instead of `rg`, which the VPS lacks: every regular non-symlink brief
  file is scanned (hidden, ignore-listed, any encoding, binary), FIFOs, sockets, devices and symlinks
  are never opened, an unreadable file or directory exits 2 (`perl failed`), and tokens are printed only
  after a complete scan.
- Test helper `run_check` runs each containment call in its own process group with a time bound and,
  on every path, kills that group and reaps the direct child, so no scanner descendant or zombie
  outlives a test.
- `test_handover.py` compares the realpath of the actual TMPDIR instead of a macOS `/private` literal;
  `uv.lock` now carries the package version, so `test_packaging` passes.
  Tests and tooling only: no `anjir` CLI, API or database schema change.

## [0.24.3] - 2026-10-21
### Added
- `scripts/quota_lib.py`: one stdlib-only, stateless library that fetches and parses every quota lane
  (Claude accounts a and b, ChatGPT/Codex usage API with the local rollout as a marked stale fallback,
  kenari, Z.ai). `scripts/quota` (aiquota) and `scripts/capacity.sh` both read through it, so the two can
  no longer show different numbers. It never prints a token or key, and the capacity path never calls a
  paid probe.
- `sh scripts/capacity.sh --machine`: one `key=value` line per window with fixed key order, canonical lane
  names (`claude`, `chatgpt`, `kenari`, `zai`), UTC `Z` times, `read_at`, `source` and `state` (with a
  quoted `reason` when a lane cannot be read), for the pm preflight on Mac and VPS.
### Changed
- `scripts/capacity.sh` human mode keeps its exact output and always exits 0; `jq` is no longer used.
  Tooling only: no `anjir` CLI, API or database schema change.

## [0.24.2] - 2026-10-17
### Fixed
- PI3: handover notices reach a Pi session. A handover notice (for example "sender of the offer is
  dead" to the backup) to a Pi session was refused because it had no anjir head; for a Pi recipient only,
  the text now goes out under a `[anjir notice msg_id=… to=…]` head with a fresh id per attempt, and the
  text itself is unchanged. Claude and Codex recipients get the same bytes as before. The head is built
  inside the delivery attempt, so a failed attempt leaves the notice to the existing retry.
- PI3: one strict side-head grammar. The notice, profile and seat-handoff producers and `Pi.deliver`
  share one builder and one pattern; ids and seats may not contain `]` or whitespace, and the head ends at
  the first `]`, so a later `]` in the text no longer extends it. Boundary tests pin both.
- No change to the Pi extension, the wire protocol or the database schema.

## [0.24.1] - 2026-10-17
### Fixed
- PI2: anjir's own texts reach a Pi session. `Pi.deliver` refused every text without the
  `[anjir conv=… msg_id=…]` envelope head, so a notice from `anjir` (for example "seen, no reply") was
  recorded `failed` ("pi deliver needs an anjir envelope head"). It now also accepts the anjir system
  heads `[anjir notice msg_id=…]`, `[anjir profile seat=…]` and `[anjir handoff seat=…]`; a notice uses
  its own message id, a profile or handoff gets a fresh `head:<seat>#m-<hex>` id. Any other text is still
  refused. Tests reproduce the failed notice and cover the profile and seat-handoff callers over the Pi
  socket.
- Handover notices (texts without an anjir head) to a Pi session are still refused; roadmap backlog row 26.

## [0.24.0] - 2026-10-16
### Added
- PI1: Pi as an anjir harness. A `Pi` adapter serves liveness, model, idle state, delivery and the event
  log from facts the extension publishes under `$ANJIR_PI_HOME` (default `~/.anjir`) `/pi/<session-id>/`
  (`facts.json`, `events.jsonl`, `anjir.sock`); `anjir send` to a Pi session writes one JSON line to that
  socket and records `sent` only on the extension's acknowledgement, else `failed`.
- PI1: one Pi extension, `pi-extension/anjir.ts`. At `session_start` in TUI mode only (never under
  `pi -p`, json or rpc) it opens the socket, publishes the facts, sets `PI_SESSION_ID` and runs
  `anjir register --harness pi`; it republishes on `model_select`, `turn_start` and `agent_settled`, and
  removes its socket at `session_shutdown`. A delivery while idle is injected at once; while Pi is busy it
  is queued with `deliverAs: "followUp"`; a repeated message id is acknowledged again but not injected.
- PI1: delivery records in `events.jsonl`: `accepted` (queued while busy), `injected` (the user message
  started), `turn_done` (that turn ended), and `unmatched` (still pending when the run settled). `anjir log`
  and `anjir status` read them as `queued`, `busy`, `seen`; an `unmatched` delivery reads `unacked`, then
  `stale` after 600 s. `seen` means the turn ended, not that the model answered.
- PI1: `PI_SESSION_ID` resolves the caller for `whoami`, `send` and the other identity paths (checked after
  Codex and Claude), and is a harness marker; default Pi names are `pi-<id8>`.

### Install notes (Mac and VPS)
- Pi 1.2.0 or newer is required (follow-up delivery while a run starts); tested on Pi 1.3.0.
- Load the extension per run with `pi -e <anjir repo>/pi-extension/anjir.ts`, or reference that file from
  the user's Pi settings. No npm package and no build step: Pi runs the TypeScript file directly.
- `anjir` must be on PATH for the Pi process (the extension calls `anjir register`).
- Each install on a machine needs its own user OK.
- macOS limits a Unix socket path to 104 bytes: a long `ANJIR_PI_HOME` makes the endpoint uncheckable and
  `anjir status` shows the Pi session as `?`. The default `~/.anjir/pi/<id>/anjir.sock` fits.

## [0.23.0] - 2026-10-16
### Added
- SO: project-scoped seat addresses (`<seat>@<project>`), session occupancies and actor provenance keep
  messages, verdicts, blocks and handoffs with the seat across session handover, without crossing projects.
- SO: `roster.toml` gains `[actors.<id>]` with required name/model and optional persona, and seats gain
  expertise and an ordered actors list; several actors may share a model. A seat without `actors` gets
  its seat-id legacy actor (nickname, character persona, no model, matches every model); an explicit
  list, including `actors=[]`, gets no legacy fallback. The roster and `roster.example.toml` remain in use.
- SO: `register --name NAME`, `name --codex-thread T NAME` and `handover accept --seat SEAT` accept
  `--actor ID`; a known mismatching model is refused without changing the session or occupancy.
  `seat-run --harness-ref TEXT` records an optional opaque one-line pointer verbatim, with no automatic
  capture; historical run actor/address/harness_ref fields remain null.
- SO: a team-seat `seat-run` with no matching actor refuses before spawning a child, exits 2 and inserts
  no run row; `--override REASON` starts it in that team seat with no actor and records the rules/reason.
  Missing, invalid or unreadable roster, an unknown or selected-out seat, and no project are exempt from
  no-actor only and print a no-actor warning with null actor/address; other guards still apply, including
  the independent no-project refusal unless overridden.
- SO: `anjir restore PATH` replaces an existing ledger through SQLite backup, only from the user's
  terminal without harness markers, saving the current ledger as `state.db.replaced-<UTC time>-<pid>`
  first. Safety-copy, replacement-copy and restore backup calls each have a 2.0-second progress deadline;
  an initial writer lock or a later writer/timeout refuses restore, retaining any completed replacement.

### Changed
- SO: one operational migration has two schema/seat stages: version 0→1 makes an integrity-checked
  `state.db.pre-so-<UTC time>-<pid>` safety copy before the first schema, column or backfill change of an
  existing ledger with sessions, then adds the schema; version 1→2 atomically maps seat names to handles
  and project seat addresses. Fresh/empty installs need no copy; completed stages do not repeat.
- SO: invalid/unreadable roster defers only version 1→2, retaining the new schema and safety copy;
  commands keep plain-name operation with one warning per process, hooks suppress it, and a later valid
  read completes migration without another copy. Missing roster completes with no seats.
- SO: tracked `.anjir/project.toml` supplies project identity and optional seat/actor selections, with
  linked-worktree main-checkout fallback and then root-commit fallback; outside Git only the cwd's file
  counts. A bind warns once per (explicit id, differing normalized origin), without credentials or
  re-keying; root-commit ids and absent remotes get no warning, so this is not automatic fork detection.
- SO: project identity ceiling (a): a fork retains the upstream project until it sets its own id.
- SO: project identity ceiling (b): a worktree with a different file id, or with a file while the main
  checkout's branch has none, is a different project.
- SO: project identity ceiling (c): adding, changing or removing `project.toml` changes later binds;
  the next bind ends a seated session's old occupancy, but old blocks, verdict requests, handoffs and
  provenance stay at the old address and are not re-keyed. Add the file only while no project seat has
  open blocks, verdict requests or handoffs (`status --inbox` and `wrap list` empty).
- SO: project identity ceiling (d): two checkouts sharing one id but different seat/actor selections
  use the selection of the latest resolved project file.
- SO: roster `runs=<n>` counts only this project's open address rows started in the last 24 hours
  (including exactly now−86400); doctor reports older open runs as stale without ending them.
- SO: accepted persona lag: an unknown-model session may receive the first actor's persona, then a
  known-model bind corrects a null/mismatching actor without redelivering the profile; an unknown model
  keeps the first actor indefinitely, and no match leaves the session seated with no actor.
- SO: accepted restore loss/checkpoint windows: writes between the replacement copy and restore write
  are in neither file (warned before writing). Existing readers may keep old content; a busy post-restore
  `wal_checkpoint(TRUNCATE)` with `busy_timeout=2000` is exit-0 success with a pending warning, retried
  at the next writable connect; immutable readers may see pre-checkpoint content until it completes.
- SO: `_send_profile` moves by identity to `occupancy.send_profile`; configuration still reads the served
  roster through `config.effective`. SO2 remains unshipped: configuration DB/bootstrap/defaults/import,
  configuration CLI/UI, AD2/AD8, persona format/redelivery, single/pool and Rooms actor referent.

## [0.22.0] - 2026-10-09
### Added
- PX7: `anjir seat-run` refuses a run, before it starts a child, when the recorded runs of the same project
  and slice show one of five mistakes. `model-separation`: a `qa` run on the model of an earlier
  `first-pass` run, or a `first-pass` run on the model of an earlier `develop` or `qa` run (the
  code-review model is not compared). `no-first-pass`: a `qa` run while the slice has no `first-pass` run.
  `claude-after-ok`: a run on a `claude-` model whose seat's latest Claude run in that phase ended `ok`.
  `claude-two-blocks`: a run on a `claude-` model whose seat has two blocking Claude runs in that phase
  since its last `ok`. `no-project`: git gives no root commit for the working directory or the log
  directory. The two Claude rules do not apply to the seat `co-pm`. A refusal prints one
  `anjir: seat-run: refused: <rule>: ...` line per rule on stderr, exits 2 and leaves no log, row or child.
  The guard decision and the row insertion are one database transaction.
- PX7: `anjir seat-run --override REASON` (also `--override=REASON`; one line, 1 to 200 characters) starts a
  refused run; the rule names and the reason are stored in the new nullable `seat_runs.override_reason` and
  shown in a new last column `Override` of the `Runs` table of `anjir metrics`.
- PX7: the phase `first-pass` (between `develop` and `code-review`) for the independent first-pass review.
- PX7: `anjir seat-run --env NAME=VALUE` (repeatable, before `--`) gives the child a value for one of the
  eleven launcher variables; the start line then carries `env=<NAME>[,<NAME>...]`, never a value.

### Changed
- PX7: `anjir seat-run` removes the eleven launcher variables of `docs/process.md` §2.11 (`ANTHROPIC_API_KEY`,
  `ANTHROPIC_AUTH_TOKEN`, `ANTHROPIC_BASE_URL`, the three `ANTHROPIC_DEFAULT_*_MODEL`, `ANTHROPIC_MODEL`,
  `CLAUDE_CODE_SUBAGENT_MODEL`, `CLAUDE_CODE_MAX_CONTEXT_TOKENS`, `DISABLE_AUTO_COMPACT`,
  `ANJIR_CLAUDE_COMMAND`) from the environment of every child, whatever the pm's model and the seat's
  harness. The four identity variables are not removed.
- PX7: a run's project is the git root commit of the working directory, else of the log directory.
- PX7: `docs/process.md` §2.5, §2.6, §2.11, §2.14, §2.15, §2.17, §2.18, §2.19 and §2.21 state the rules above
  in plain words. Tests: 723 (was 715).

## [0.21.1] - 2026-10-04
### Changed
- PX6 (docs only): `docs/process.md` §2.21 gives the procedure for the Co-PM seat while a model other than
  Opus holds the pm seat: nine triggers, the headless Opus call through `anjir seat-run` with the eleven
  launcher variables cleared, validation of a queued pm decision before the first run or commit that depends
  on it, one call for everything queued at that moment, the merge retro before the pull request, the report
  and answer files. §2.17 has a Co-PM row; §2.6 states that the containment block binds the seat, not the
  pm's launch; the §2.17 PM row says that the user places the pm. `roster.example.toml` gains the `co-pm`
  seat (ten seats; `tests/test_roster.py` expects ten). No production code change. The call has not been run
  from an Atria session yet.
- Four research notes added under `docs/research/` (SDD tool comparison, Claude Code mods, two navigator
  studies); `.gitignore` lists `HANDOFF-PM-LOBBY.md`.

## [0.21.0] - 2026-10-04
### Added
- PX5: the pm context limits are per model. `anjirlib/core/context.py` holds one mapping with the context
  window, the refresh threshold and the gate threshold: `claude-opus-5-5` 1,000,000 / 20% / 50%,
  `Atria-Dawn-Preview` 256,000 / 70% / 80%. `anjir context` shows the Atria denominator 256000; `anjir gate`
  refuses an Atria pm session at 80% or more (Opus unchanged: 50%).
- PX5: `anjir refresh` starts the successor with the launcher named in `ANJIR_CLAUDE_COMMAND` (passed on as
  `refresh-relay --launch-command`); without it the command stays `claude`. With a launcher declared, the
  successor keeps the current model: `anjir refresh` is refused with exit 2, before any side effect, when the
  current model is unknown or when `--model X` differs from it.

### Changed
- PX5: the context measurement skips assistant records that are API error messages or carry a synthetic
  model name (`<...>`), and reads the last remaining main-chain usage record.
- PX5 (process): `docs/process.md` §2.11 states the refresh and gate thresholds per model, the pm delegation
  rule and the Atria pm rules; §2.19 makes BA review delta only from round 2 on and launches BA runs with
  `--safe-mode`; §2.20 starts private tmux servers with `-f /dev/null`. `roster.example.toml` carries the
  delegation sentence in the pm profile.

## [0.20.4] - 2026-10-03
### Fixed
- PX4: a test suite run from inside a live Claude Code or Codex session no longer reads that session's identity.
  `tests/support.py` wraps `unittest.TestCase.run`: before every test it removes the names in
  `protocol.HARNESS_ENV_MARKERS` plus `TMUX` and `TMUX_PANE`, and restores them afterwards. No product code changes.

### Changed
- PX4 (process): `docs/process.md` §2.3 states which suite runs still need the `env -u` workaround (a tree
  without the isolation, or a mutation of the isolation itself); §2.4 has the pm run `anjir context` before
  each task commit.

## [0.20.3] - 2026-10-03
### Changed
- F13: argument parsing, the entry point and the text commands moved from `anjir.py` into `anjirlib/cli/main.py`; `anjir.py` keeps the facade, the `doctor` group and two bound callbacks. `handover_offer` now requires `file` (no default; the operation schema already did). No command, output or exit code changes.

## [0.20.2] - 2026-10-02
### Changed
- F12: the data side of `status`, `standup`, `log` and `inbox` moved into `anjirlib/core/views.py` and their
  text into `anjirlib/cli/render.py`; `anjir.py` keeps every name and composes them. No CLI output, operation
  or HTTP route changes. `TestReplyState` moved to `tests/test_views.py`.

## [0.20.1] - 2026-10-02
### Fixed
- `scripts/atria-usage.py` counts Claude Code traffic sent through `claude-atria` (transcripts under
  `~/.claude/projects`, charged to the key in `~/Backups/omniroute/keys/atria-claude.key`), once per message
  id. Before, that key showed 0 and the `aiquota` Atria lane hid it.

## [0.20.0] - 2026-10-02
### Added
- PX3: `anjir seat-run --slice S --phase P --seat T --model M --log PATH -- COMMAND` runs a headless seat
  command and records it (slice, phase, seat, model, project, start, end, exit code, verdict) in the new
  `seat_runs` table of `state.db`; it prints a start and an end line and exits with the child's status
  (`128 + signal` when a signal ended the run). The verdict comes from the last `OK`, `blocking:` or
  `blocked:` line of the log.
- PX3: `anjir metrics SLICE` prints a markdown report of the slice's seat runs: per-phase active and wall
  minutes, per seat and model, and every run.
- PX3: `docs/process.md` section on seat-run recording and the data retro; `docs/templates/retro.md`.

## [0.19.0] - 2026-10-01
### Added
- PR1: `anjir refresh` (pm seat only): one command writes the handoff, offers the pm seat with the caller's current
  model and starts a detached relay that ends the session in its own tmux pane, starts the successor and waits for
  accept. It refuses (exit 3) while a background job the session started is running and lists it; `--wait`
  waits (up to 540 s) and adds the waited jobs to the handoff. Exit 4 for any seat other than `pm`.
### Changed
- The PX2 gate refusal now reads `... refused until the pm seat is handed over; run anjir refresh`.
- `docs/process.md` §2.11 and `docs/reference.md` describe `anjir refresh`.
- Tests: the 43 mutmut survivors of `anjirlib/core/context.py` are killed or justified as equivalent mutants (the
  equivalent ones are listed in the mutmut record).

## [0.18.1] - 2026-10-01
### Added
- PS: `scripts/traceability.py SPEC [PLAN]` checks that every requirement has an acceptance criterion and a
  task; `scripts/gate.sh SLICE SCRATCH REF EXPECTED_TESTS [OVERRIDE]` runs the containment check, the whole
  suite and the frozen-item check on a clone of the committed tree and stores a report under
  `.devrun/<slice>/facts/`; `scripts/__init__.py` makes `scripts` an importable package; new template
  `docs/templates/design-note.md`; `mutants/` in `.gitignore`.
### Changed
- `docs/process.md` §2.3 splits mutation evidence by code kind (mutmut for Python modules, manual mutation
  tables for shell and subprocess code) and gains §§2.12-2.17: spec and plan authoring, author self-check,
  reviewer calibration, code review order, the PM gate command and seat routing. The spec, plan and
  seat-brief templates and five new `roster.example.toml` seats (spec-author, plan-author, ba, dry-run,
  code-review) point to them. No product, CLI or hook change.

## [0.18.0] - 2026-09-30
### Added
- PX2: `anjir context` prints the calling session's context percentage from its recorded transcript
  (`context: 62% (624466/1000000) model=claude-opus-5-5`, or `context: unavailable (<reason>)` with
  exit 2). The `anjir gate` hooks now also refuse commits, pushes and rebases by the pm seat holder at
  50% or more until handover (courtesy check, fails open when the percentage or roster is unavailable);
  `anjirlib/core/protocol.py` is unchanged.
- PX2 test and tool infrastructure: the map-driven facade guard (`tests/support.py:MOVED_NAME_OWNERS`),
  the read-only ownership report `scripts/ownership.py`, the containment check `scripts/containment.sh`,
  the release script `scripts/release.sh VERSION SLICE-CODE`, and `.devrun/` in `.gitignore`.
### Changed
- `scripts/capacity.sh` gains `CAPACITY_SECTIONS` and an offline `ZAI_QUOTA_JSON` seam; a null Z.ai
  reset prints `resets=-` and a Z.ai failure is one line. SessionStart tests no longer depend on the
  ambient `CLAUDE_CODE_SESSION_ATTENDED`; the F8 test import moved to module scope.
- `docs/process.md` gains §§2.8-2.11, including the pm refresh rule (refresh unprompted at 40% or more
  at the next boundary, never with an active background job; the gate refuses at 50%).

## [0.17.2] - 2026-09-30
### Changed
- PX1 (process rules, documents and configuration only): the process rules for the structural-test
  threat model, the review-round cap and design review, risk-targeted dry runs, developer checkpoints
  and resume, the verification-skip policy, brief containment and the carry-over ledger now live once
  in `docs/process.md`. New pointer-only templates `docs/templates/spec.md`, `plan.md` and
  `seat-brief.md`; the `roster.example.toml` profiles drop embedded rule prose and point to
  `docs/process.md`. The roadmap carries every PX1 carry-over owner and an ordered FA backlog; the
  foundation design corrects the AD1 roster/envelope wording. No product, CLI, hook or test change.

## [0.17.1] - 2026-09-30
### Changed
- F9: the Codex outbox transport moved from `anjir.py` to `anjirlib/core/outbox.py` (`OUTBOX_TTL`,
  `REPORT_VERSION`, `UUID_RE`, `outbox_write`, `_result`, `write_delivery_report`, `_drain_outbox`,
  `_has_own_outbox`, `_group_replies`, `codex_stop`, `_thread_may_use`); the facade re-exports every
  moved name by identity, and the `codex-stop` arm passes `adapters=ADAPTERS`. Core calls notices,
  handoffs and handover through module attributes. `UNDELIVERED_EVENTS`, `wrap_main` and CLI dispatch
  stay in the facade (F12/F13). The spool and delivery report files are unchanged. No CLI, hook or
  output change.
- Tests: `tests/support.py` guards the `anjir` facade module at runtime, so any test that rebinds or
  deletes one of the eleven F9 names on the facade fails loudly instead of silently missing the moved
  code; the static F9 patch scanner stays as the proof for literal and loop forms.

## [0.17.0] - 2026-09-29
### Added
- Handover operations on the local API: `handover_offer` (`seat`, `file` absolute path or `null`/`""`
  for the open seat handoff, optional `model`, `to`, `backup`, `permission_mode` from the seven CLI
  choices; returns the offer id, seat, file and the launch command), `handover_accept` (`seat`;
  runs the core side effects of a CLI accept, suppresses the profile print, returns the accept text)
  and `handover_cancel` (`seat`). All three are `paired` writes that accept only a registered
  Claude session. The sender's watcher start stays with the CLI arm (FA carry-over).
### Changed
- F11: offers, accept, cancel and checks moved from `anjir.py` to `anjirlib/core/handover.py`; the
  facade re-exports every moved name by identity. `handover` binds the F10 SessionStart callback in
  core; the facade binds the notices callback and `_send_profile`. No CLI, hook or output change.

## [0.16.1] - 2026-09-29
### Added
- `scripts/quota` Atria lane: token usage per Atria key against its 100M quota, only keys already
  used, from `scripts/atria-usage.py` (moved from agent-orchestrator `harness/setup`; maps each key
  to its `atria.txt` line by SHA-256 fingerprint, never prints keys; reads Codex/OpenCode logs and
  OmniRoute over SSH). The lane has no reset window; amounts under 1M show in K. `atria-usage.py` is
  split into pure functions tested with fixture logs, rows and ssh output (`tests/test_atria_usage.py`,
  fake keys) and skips corrupt log lines, rows and files instead of failing the lane; its output is
  unchanged on live data. The lane refreshes on its own `--atria-every` interval (default 3600 s, minimum 60).

### Fixed
- `scripts/quota` (PR #10 review follow-up, all 1 major + 9 minor script findings): a window whose
  reset time has passed shows as `reset` instead of its stale percent, and Codex rows show the time
  of the rollout the numbers come from. `r` refreshes every lane except Claude; `c` refreshes
  Claude, at most once per 60 s after the last Claude check. `--every` must be >= 10 and
  `--claude-every` >= 60 (finite). SIGTERM, SIGHUP and SIGQUIT restore the terminal; Ctrl-C exits cleanly without a
  traceback; Ctrl-Z is ignored. A Codex rollout with malformed rate-limit fields is skipped. The
  Claude check runs with `--no-session-persistence` from the temp dir, reports the exit code and
  stderr, and its child is killed on exit. Every child (Claude check, Atria counter and its ssh) runs
  in its own process group, killed as a group on quit or timeout; once quitting starts no new
  child can spawn. Non-finite percents (`NaN`,
  `Infinity`) are rejected by the parsers instead of crashing the render. Server strings are stripped of control characters.
  `tests/test_quota.py` runs the self-test in the unittest suite. Tooling only: no API, schema or
  CLI change.

### Changed
- `scripts/quota` labels: every lane uses one window format (`5hr`, `1wk`, `1mo`; Codex from
  `window_minutes`), and each header names the subscription after the provider (`Claude - Max 20x`
  from `oauthAccount` rate-limit tier in `~/.claude.json`, `Codex - Plus`, `Kenari - Studio`,
  `GLM - Lite`); the plan no longer repeats on every row.

## [0.16.0] - 2026-09-29
### Added
- Handoff operations on the local API: `handoffs_list` (read; open handoffs of the caller's project
  with `id`, `age_seconds`, `key_label`, `author_name` and `title` only, optional `days` and `limit`),
  `wrap` and `claim` (write, `paired`). Writes accept only a registered Claude session; Codex,
  unregistered and terminal callers keep their CLI paths. `claim` returns `state`
  (`claimed`, `already_claimed_by_self`, `claimed_by_other`, `superseded`), `claimed` and the
  injected text, from the same `claim_data` that `anjir wrap claim` uses.
### Changed
- F10: the handoff rules (wrap, claims, lineage, tail, SessionStart) moved from `anjir.py` to
  `anjirlib/core/handoffs.py`; the facade re-exports every moved name by identity. The SessionStart
  handover check is reached through a bound callback until F11 moves `handover`. No CLI, hook or
  output change.

## [0.15.1] - 2026-09-29
### Added
- `scripts/quota`: live terminal dashboard for the paid lanes that `scripts/capacity.sh` checks
  (Claude, Codex, kenari, Z.ai GLM). One bar per window in the provider's brand color, percent
  turns yellow at 70% and red at 90%, time until reset. Each lane refreshes in its own thread
  (Claude every 600 s because each check spends one Haiku call, others every 120 s; `--claude-every`,
  `--every`); `r` refreshes now, `q` quits; a failing lane keeps its last rows marked stale.
  Python stdlib only; `scripts/quota --self-test` checks the parsers and renderer offline.
  Tooling only: no API, schema or CLI change.

## [0.15.0] - 2026-09-29
### Added
- `send` operation on the local API (`/v1/send`): a `paired` write that sends into an existing
  conversation (`conv`, `recipients`, `text`, optional `reply_to`, `fyi`, `deadline`, `verdict`),
  including replies and verdicts, and returns `{"msg_id": ..., "results": ...}`. It accepts only a
  registered Claude `session` identity; Codex, unregistered and `terminal` identities are refused
  with `ValueError` before any write. It does not create conversations, resolve resends, or start a
  watcher (CLI-only); HTTP writes stay `403` until FA (foundation AD3, "send").

### Changed
- F7 extraction: `delivery_state`, `send` and `resolve_resend` moved to
  `anjirlib/core/send.py`; `anjir.py` remains the compatibility facade and re-exports every moved
  name by identity. Pure move: no API, schema, CLI-text or exit-code change; 509 -> 513 tests on the
  combined F8-first tree.

## [0.14.1] - 2026-09-29
### Changed
- F8 extraction: notice tracking/delivery and watcher code moved to
  `anjirlib/core/notices.py` (`NOTICE_SENDER`, `NOTICE_RATE`, `BUSY_NOTICE_AFTER`,
  `open_messages`, `conditions`, `record_notices`, `_pending_rows`, `pending_notices`,
  `_deliver_from_anjir`, `waive`, `flush_notices`, `_safe`, `_wait_for_logs`, `watch`,
  `notify_codex_seen`, `start_watcher`); `anjir.py` remains the compatibility facade and
  re-exports every moved name by identity. Pure move: no API, schema, CLI-text or
  exit-code change; 502 -> 506 tests.

## [0.14.0] - 2026-09-29
### Added
- `sessions` and `register` operations on the local API: `/v1/sessions` is an `any` read returning the
  recorded session rows ordered by name ascending (`name`, `harness`, `last_model`, `model_source`,
  `tier`, `project_id`, `last_seen` — no `socket`, `native_id` or `cwd`, no live probe), and `register`
  is a `paired` write that binds a Claude identity in-process and returns its post-registration row.
  Codex callers are refused with `ValueError` pointing at `name`/`codex-stop`; HTTP writes stay `403`
  until FA.

### Changed
- F6 extraction: session-ledger, registration and caller-identity code moved to
  `anjirlib/core/sessions.py`, and the adoption/gate rules completed in `anjirlib/core/protocol.py`;
  `anjir.py` remains the compatibility facade and re-exports every moved name unchanged. Facade paths
  reaching a moved adapters-taking function pass the facade adapter map. 492 -> 496 -> 502 tests.

## [0.13.2] - 2026-09-28
### Changed
- F5 extraction: pure protocol code moved to `anjirlib/core/protocol.py`; `anjir.py` remains the
  compatibility facade and re-exports the moved names unchanged; DB collaborators are late-bound
  (`db.tx`, `db.event`, `db._col`). 489 -> 492 tests on the combined tree.

## [0.13.1] - 2026-09-28
### Changed
- F4 extraction: pure adapter code moved to `anjirlib/core/adapters.py` (`STALE_AFTER`, the JSONL/log
  readers, the `Claude`/`Codex` adapters and `ADAPTERS`); `anjir.py` remains the compatibility facade
  and re-exports the moved names unchanged. 486 -> 489 tests.

## [0.13.0] - 2026-09-28
### Added
- `roster` and `whoami` read operations on the local API (`/v1/roster`, `/v1/whoami`): recorded-state
  reads from the roster beside the served database and recorded `sessions` rows, with `422` for an
  invalid roster. No live probe, no write.

### Changed
- F3 extraction: pure roster helpers moved to `anjirlib/core/roster.py` and pure envelope/reply/verdict
  helpers to `anjirlib/core/envelope.py`; `anjir.py` remains the compatibility facade.

## [0.12.1] - 2026-09-26
### Added
- docs/roadmap.md: ledger of every slice code (v1, A, B, C, F, R, P, M) with status,
  origin, requirement/start/done dates, branch, commits, PR and version.

## [0.12.0] - 2026-09-26
### Added
- `anjir --version`; `CHANGELOG.md`; git tags for every earlier slice; the release rule in docs/reference.md.

## [0.11.0] - 2026-09-26
FU: uv packaging.
### Added
- uv-managed venv; `scripts/install.sh` installer; wrapper runs `anjir.py` with the venv Python. A broken venv fails open: `session-start`, `codex-stop` and a bare `gate` exit 0 with one warning line; every other command exits 2.
- `venv_was_broken` event, doctor venv check, standup line.
- Gate hooks exec the wrapper; reinstall updates older hooks.
### Fixed
- Opus review: wrapper exports venv, installer fix hint, atomic marker claim, old hook warning.

## [0.10.3] - 2026-09-26
README rewrite, docs/reference.md.
### Changed
- Project README rewritten; added `docs/reference.md` operational reference.

## [0.10.2] - 2026-09-25
FR: repo split.
### Changed
- Repo paths updated after the move out of agent-orchestrator; `.anjir/` and `.scratch/` ignored in the repo.

## [0.10.1] - 2026-09-25
FT: test split.
### Changed
- `test_anjir.py` split into `anjir/tests/` (pure move).

## [0.10.0] - 2026-09-25
F0-F2: foundation (Python 3.12 floor, test net, API skeleton).
### Added
- `anjir serve`: localhost API, read token, lock, events; operation registry, health, identity resolver.
- `anjirlib` package and `db` module (pure move/refactor).
### Changed
- Requires Python 3.12; hook subcommands still never fail a session.
### Fixed
- Doctor recognises session-start hooks. Opus review: token validity, hooks survive missing anjirlib, HTTP 500s instead of a crash on an unhandled operation error, event streams capped (503 past the limit).

## [0.9.1] - 2026-09-25
C5: send fixes.
### Fixed
- Atomic cross-project start and clear scope errors.
- Accept a mid-turn Codex reply whose id and full body the model saw in a tool output this turn (for example `anjir status --inbox`).
- Roll back an empty new conversation when its first send fails.
- Per-line rollout parse, left edge, count 400.
- Opus review: reply proof needs the full body.

## [0.9.0] - 2026-09-25
C4: wrap handoffs.
### Added
- Handoffs table, wrap, wrap list, wrap claim; Codex wrap via outbox.
- Session-start hook with handoff, tail and list rules; seat bindings pass the seat handoff.
- Tail of the previous session, pane key and lineage swap (A2).
### Fixed
- Headless `claude -p` never takes a pane's lineage.

## [0.8.0] - 2026-09-25
C3: seat handover with ownership.
### Added
- Seat handover with ownership.

## [0.7.0] - 2026-09-25
C2: team name, neutral roster.
### Added
- Team name and neutral roster template.
### Changed
- Renamed QA seat key `luna` to `luna-maya`.

## [0.6.0] - 2026-09-25
C1: roster and standup.
### Added
- Roster and standup.

## [0.5.0] - 2026-09-25
B2b: verdict tracking.
### Added
- Verdict tracking: `OK`/`blocking:` replies, open blocks, `anjir waive`/`anjir adopt`; a git-hook gate refuses an agent session's commits and pushes while it has an open block.

## [0.4.0] - 2026-09-24
B2a: waiting for answers.
### Added
- Waiting for answers: seen/busy/queued, `--deadline`.
- `--fyi`, `status --inbox`, quieter status after live use.
- Notices and a watcher.
### Fixed
- NEEDS ATTENTION follows resend chains (A -> B -> C).
- Doctor reports a sandbox-denied socket check as warn, not fail.

## [0.3.0] - 2026-09-24
B1: observability, hop budget.
### Added
- Delivery observability and participant-scaled hop budget.

## [0.2.0] - 2026-09-23
A2/A4: peer discovery for Codex.
### Added
- Peer discovery for Codex sessions (A2, A4).

## [0.1.0] - 2026-09-22
v1 wrapper.
### Added
- Db layer, schema, events, envelope/reply handling, conversations and hop reservation.
- Harness adapters (claude, codex); sessions, scope, send; outbox and codex-stop.
- CLI and README.
### Fixed
- Final review fixes (review findings C1, I1-I3, M1-M7).
