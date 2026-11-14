# PI1 PM step 0 (Sol)

## Scope and result

Reviewed plan revision 4, `docs/plans/2026-10-15-anjir-pi1.md`, against **this detached copy**, HEAD `fb96c99f9b8c18520b9c3e7ee8a12bd1f766618e`, including the merged SO result, version **0.23.0**. Plan SHA-256: `4642d8469671302a8eaec1b7cd925e2064c54585cfa03b08d5f85565385ee9b6`; spec SHA-256: `3d803c5412ad86d8c499c8ff588d51337f78952e321f4ba027458061485b2ecc`.

Boundary: code facts and the executable/creatable contract of Tasks 1–8, under `docs/process.md` §2.3(d), §2.6. No review of the reference-only code blocks, no implementation, no plan edits, no routing, no git writes, installation or network access. No plan-3 probe was run. The plan's named fixture assumptions remain assumptions, not new review requirements.

**Verdict: blocking.** The suite/count and existing gates are green, but Task 4 instructs appending to a `whoami` lookup chain that SO replaced. That requires a contract correction, not just line substitutions. One additional Task 3 assertion needs a projection/storage distinction (finding F2).

All written evidence is under `.devrun/pi1/step0/`. Commands used the requested venv Python with `-B` and closed stdin. The full suite was run **once**. Default system TMPDIR was retained for test fixtures; the plan-2 liveness test's temporary directories were tracked and cleaned. No live anjir command/database/roster was used.

### Evidence index

- `facts-rerun.txt`: current-tree `grep -n`, `rg -n`, `nl -ba`/range reads, mutmut-cache configuration reads, and historical-so-ref/current-tree comparisons; commands and exit statuses included.
- `so-tip-to-result.diff`: complete historical `3205dfd` → current-tree diffs for the fact-bearing production files and support/adapters tests. Historical source is read from git objects, **not** `.devrun/pi1/so-tip/`.
- `symbol-map.md`: per function/class/constant status and old → new spans, including every session definition and test/helper named in the facts. This is the authoritative span map where excerpt lines are ambiguous.
- `line-map.md`: individual numbered excerpt-line comparisons (blank lines omitted; duplicate line matches listed). `sessions-ranges.txt` numbers its concatenated extracts starting at 1, not original source lines; its actual mapping is in `symbol-map.md` and the table below.
- `commands.out`: every new focused selection, existing F4/default-name selections, liveness probe, plain-pytest selection re-checks, frozen/traceability commands and extension static commands, with output and exit status.
- `contract-check.out`: baseline signatures, path inventory and an isolated registration-projection check; `extension-evidence.txt`: recorded spike subscription/exec/message evidence.
- `suite.out`, `suite.err`: the one full suite run. `frozen.out`, `traceability.out`: separate direct gate outputs.

## 1. Fact-by-fact re-check

The commands in the stored fact files were re-run against root-relative current source. Where a fact file records only source output rather than its exact shell command, its numbered reads/search were reconstructed with `nl -ba FILE | sed -n 'A,Bp'` or the corresponding `rg`/`grep`; both the cited neighborhood and its SO-result destination were read. The read-only external mutmut cache was inspected at the same recorded path. The plan-2 pytest probe was reconstructed in disposable scratch here, using its already-cached pytest and dependencies rather than invoking uvx (which can write its global cache).

### Plan-1 facts

| Stored fact / property | Status on SO result | Affected plan sentence/task |
|---|---|---|
| `cli-facts.txt`: register/parser grep | **moved**: register arm `cli/main.py:689` → `:688`; parser `:427` → `:426`. Register stdin/Claude dispatch behavior retained. Post-registration tail is **changed**, detailed below. | Evidence paragraph l.38; Task 3 Files, Steps 1, 3–4; global stdin fact. |
| `cli-facts.txt`: whoami grep | **changed**: `cli/main.py:279–299` → `:285–312`; marker-first harness/id selection and `core_roster.whoami_data` replace the old OR-chain/installation-roster lookup. | Task 4 Files/Interfaces/Steps 1, 3; **F1**. |
| `core-code-facts.txt`: entire `identity.py` | **unchanged**, 23 lines, `from_env` actually `:6–18`; loop `:10–14`, marker fallback `:15–17`. | Task 4. Its `:5–17`, `:9–11`, `:14–16` descriptions are imprecise even before SO, corrected in F3. |
| Same: caller functions in `sessions.py` | **moved**, bodies unchanged: `caller_session :463–468` → `:468–473`; `_caller_row :471–477` → `:476–482`; `_caller_name :480–487` → `:485–492`. | Tasks 3–4, identity/order/manual mutation text. |
| Same: marker tuple and `by_user_allowed` | **unchanged**, `protocol.py:23–24`, `:28–31`. Tuple still has four entries; append makes five. | Task 4; global marker/isolation constraints. |
| Same: `_is_default_name` | **moved**, identical body: `views.py:19–22` → `:22–25`. | Task 5 one-line change and manual row. |
| Same: `reply_state` | **changed**: `views.py:92–116` → `:95–119`; old direct sessions-table lookup becomes project-scoped `sessions.find_session` at `:111`. Fresh `unacked`/late exception→`stale` behavior remains unchanged. | Task 1 `test_p15`; revision-4 correction remains valid. No PI1 view change needed here. |
| `wiring-facts.txt`: envelope head/default/header | **unchanged**: `envelope.py:10–29`, default `harness="codex" :11`, head `:12`, `envelope_header :55–57`. | Tasks 1–2, R9 no-envelope-edit rule. |
| Same: `delivery_state` and send path | **changed**: `send.py:22–39` → `:22–40` adds conversation project to recipient lookup (`:27–28`); send function `:42` → `:43`, sender/recipient resolution is now project-scoped. The offset/delivery/retry fragment itself is **moved**, same content, `:115–145` → `:116–146`. | Tasks 1–2 send fixtures and states; `send.py` still needs no PI1 edit. |
| Same: adapters imports/constants/helpers/parsers | **unchanged**, all 295 lines of `adapters.py`; `re :6`, `STALE_AFTER :14`, `_read_from :44–59`, parser dict `:91`, `_log_size :256–265`, `_socket_accepts :268–278`, `_alive_cached :281–292`, adapter dict `:295`. | Tasks 1–2, F4 boundary and manual rows. Plan's `:282` is the `_alive_cached` docstring, not the def. |
| Same: whoami/register/parser extracts | **changed/moved**, as above. Old profile tail `cli/main.py:706–711` checked a fresh lookup by `a.name` and called `_send_profile(conn, a.name)`; current `:705–708` checks `view is not None`, calls **`occupancy._send_profile(conn, view["name"])`** and delivers the handoff to that canonical party. | Task 3 explicitly says reuse the SO-result tail verbatim; that instruction is implementable. Update stale evidence wording, do not restore the old tail. |
| Same: facade imports `anjir.py:24–58` | **unchanged** adapters block `:24–28` and sessions block `:33–35`; **changed** remaining facade: occupancy module/`_send_profile` imports inserted `:48–49`, CLI import block moves and no longer imports `_send_profile`. | Task 5 additions still target the correct blocks; no alteration of SO profile ownership. |

`so-ref-vs-so-tip.txt` is historical evidence. Repeating its comparison with so-ref fixed at `cf1fc92` and the **current tree** on the right gives:

| File | Historical claim | Current comparison / impact |
|---|---|---|
| `sessions.py` | differs | **unchanged relation** (differs); new optional project scoping and handle validation in addition to drift; Tasks 3–4. |
| `identity.py` | identical | **unchanged** (identical); Task 4. |
| `occupancy.py` | differs | **unchanged relation** (differs); profile/provenance/doctor additions; Task 3 current bind/occupy template, Task 5 views. |
| `cli/main.py` | differs | **unchanged relation**, **changed content**: effective-project whoami/roster, profile tail, dispatch; Tasks 3–5; F1. |
| `protocol.py` | identical | **changed** (now differs): `_put_message`/`reserve` accept `sender_occupancy`; project-aware adopt/gate. Marker block remains byte-identical. Task 4 only appends marker. |
| `views.py` | differs | **unchanged relation**, **changed content**: effective-project/actor and party-display behavior; Tasks 1, 5. |
| `anjir.py` | identical | **changed** (now differs): occupancy profile re-export/doctor/seams; targeted Task 5 adapters/sessions blocks remain identical. |
| `adapters.py` | identical | **unchanged** (identical); Tasks 1–2. |
| `handover.py` | differs | **unchanged relation**, **changed content**: post-transfer profile uses canonical new-row party; Task 3 preserves SO flow, no PI1 edit here. |
| `db.py` | differs | **unchanged relation**, **changed content**: SO schema/provenance columns; `occupancy_module` seam unchanged; Tasks 1, 3 fixtures. |
| `handoffs.py` | differs | **unchanged relation**, **changed content**: occupancy provenance and scoped party lookup; Task 3 unchanged post-registration handoff. |

The exact changed content for these file-level comparisons is retained in `so-tip-to-result.diff`; `so-ref-numstat.txt` records the repeated so-ref/current-tree comparison sizes. A relation marked unchanged is not a claim that its entire file stayed unchanged.

### Plan-2 facts

| Stored fact / property | Status / current evidence | Plan impact |
|---|---|---|
| `sessions-code-facts.txt`: every `rg -n '^(def|class) '` definition | **unchanged** through `_view :246`, `_bare_seat_holder` **changed** at `:260` (project arg and scoped query); `_row_for_key :277` → `:276`, `get_session :293` → `:292`, `find_session :305` → `:304` also **changed** (optional project argument). `party_view :311` → `:310`, `session_by_native :316` → `:315` **moved**. Full per-definition mapping in `symbol-map.md`. | Task 0 line map; Tasks 1, 3–5 retain optional-argument compatibility. |
| Same: upsert/free/handle/bind | **moved**, bodies/signatures identical: `upsert_session :322–348` → `:321–347`; `_free_handle :351–357` → `:350–356` (last blank line excluded by AST); `handle_for :359–371` → `:358–370`, base `:370` → `:369`; `_bind_session :374–400` → `:373–399`, occupancy comment/seam/call `:397–400` → `:396–399`. | Task 3 Files/Interfaces/Steps 1, 3; on-bind spy still valid. |
| Same: `_session_dead` | **changed**, `:403` → `:402`, optional `project_id=None`, scoped `_row_for_key` rather than only special-casing addresses. Claude-only socket special case remains `:418–419`. | Task 3 socket=None rationale remains valid; no PI1 `_session_dead` change. |
| Same: `register_claude` | **changed**, `:434–460` → `:438–465`. New `validate_new_handle :432–435`, called at `:457` in non-seat-name branch. Existing signature retained. `is_installation_seat` call `:447` → `:451`; model `:457` → `:462`; bind `:458–459` → `:463–464`. | Task 3 must mirror the **current** template as it already instructs, including validation; not just translate old body lines. |
| Same: caller functions, session_rows, register operation | Caller functions **moved** as above; `session_rows :494–504` → `:499–509`; `register_operation_data :507–525` → `:512–530`, bodies/signatures unchanged. Codex refusal `:517–518` → `:522–523`. | Tasks 3–4; seven-field projection is still seven fields (**F2**). |
| `sessions-ranges.txt`: concatenated reads | **moved/changed** exactly as preceding four rows. Its printed `1–197` are concatenated excerpt numbers, not session source citations. Every named function's complete current body was read in `facts-rerun.txt`, and old/current source segments compared in `symbol-map.md`. | Task 3 uses current register template, Tasks 3–4 use new spans. |
| `cli-facts.txt`: whoami/parser/register ranges | **changed/moved**, as Plan-1 rows. Marker guard `:283` → `:291`; marker read `:282` → `:290`; old chain `:285–286` no longer exists (current selection `:293–294`). Register starts `:688`, hook read `:690–694`; error/Claude call `:696–698`; tail `:700–710`. | Task 3 current tail; Task 4 **F1**. `main` AnjirError handler now `:792–794`, OSError handler `:795–797`, still returns codes rather than raising. |
| `adapters-support-facts.txt` | **unchanged**: F4 identity `test_adapters.py:324`, boundary `:329`; `Fake support.py:306–330` still lacks `log_path`; `FakeLog :353–360`, method `:359`. | Tasks 1, 3, 5; AC22 substitute still correct. |
| `adapters-facts.txt` | **unchanged**: imports, all key defs, `_read_from`, `_log_size`, `_socket_accepts`, dicts match current source exactly. | Tasks 1–2. |
| `probe-liveness.py` / `.txt` | **unchanged observations**, re-run original plan-2 script with only a wrapper tracking/cleaning temporary directories: uid 501; mode-000 `exists=False`, `stat=PermissionError`; `kill(1,0)=PermissionError`; `listen(0)` no accept **4/4 connects succeeded**, exit 0. | Task 1 `test_p03` determinism/classification rationale remains valid. Not a plan-3 probe. |
| `isidle-evidence.txt` | **unchanged**: grep of all three recorded spike probes/reports still gives no `isIdle` call on stored `extCtx`; `spike3-probe.ts:14` stores it. | Task 6 stored-context behavior remains the named live assumption. |
| `gate-facts.txt` | **unchanged**, `gate.sh:83–84`, `:95–96` still execute `env -i HOME="$HOME" PATH="$PATH" python3 ...`; inherited PATH chooses interpreter. | Tasks 7–8 venv PATH prefix remains necessary. |
| `mutmut-config-facts.txt` | **unchanged**: cached distribution is 3.8.0; configuration `:141–145` accepts deprecated `paths_to_mutate`, `:150–155` appends deprecated tests_dir to `pytest_add_cli_args_test_selection`, `:184` reads list-form `also_copy`, `:202`, `:238` carry selection. | Mutation table and Tasks 1–4 stanzas remain accepted keys. |
| `pytest-k-probe.txt` | **unchanged plain-pytest observation**: three unittest methods collect/run; each recorded exclusion expression leaves **1 passed, 2 deselected**, including nonexistent-name clause; exit 0. Same cached pytest location, version 9.1.1; direct venv invocation, plugin autoload and cacheprovider disabled to avoid outside writes. | Tasks 1–4; actual mutmut stats behavior remains the plan's named implementation-time assumption, not claimed proved. |
| `DONE.md` | Historical report, not a new binding fact/probe. Its embedded traceability command was repeated: `OK: 14 requirements, 24 criteria, 8 tasks`, exit 0. All fact sources it names are covered above. Its superseded revision-2 method allocation is not used in place of revision 4. | Task 0/Task 5/Task 7 traceability. |

### Plan-3 code fact (only)

`sessions-arms-facts.txt`:

- **unchanged** `tests/test_adapters.py:60–90`: short socket path, bind catches/skips **only PermissionError**, then actual deliver; no change to fixture assumption.
- **moved**, identical `WBase.run_main` body, `tests/support.py:589–596` → `:596–603`. It patches stdin to `StringIO`, captures stdout/stderr and returns `(rc, out, err)`. The surrounding helper neighborhood moved by seven lines after SO added `RBase.take_seat`.
- **moved**, identical caller functions: `sessions.py:463–487` → `:468–492`; following recorded-read delimiter `:490` → `:495`.
- **moved**, identical `register_operation_data :507–525` → `:512–530`.

Impacts: Global Constraints' stdin citation; Tasks 3–4 test plumbing/identity arms. The original `sed`/numbered neighborhoods and current destinations are covered by `facts-rerun.txt`; complete symbol bodies compared in `symbol-map.md`. **No other plan-3 file was executed.** Socket-path/process/stdin/send-state/P15 fixture properties stay named assumptions, as requested.

## 2. One whole-suite observation

Exact requested command:

```sh
~/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests > .devrun/pi1/step0/suite.out 2> .devrun/pi1/step0/suite.err < /dev/null
```

Exit **0**, `suite.err:322–324`:

```text
Ran 789 tests in 132.020s

OK
```

Thus the observed SO-result base is **789**, not merely expected. No numeric substitutions required: Task 1 **799**, Task 2 **800**, Task 3 **803**, Task 4 **804**, Task 5/final **805** remain the correct arithmetic targets. These future totals are not observations of implemented PI1.

## 3. Literal task-by-task dry run

Command abbreviation below: `PY=~/.anjir/venv/bin/python -B`; each focused selection is exactly `PY -m unittest discover -s tests -t tests -p FILE -k METHOD < /dev/null`. `commands.out` expands every invocation and preserves output. Future tests were not written to manufacture a RED/GREEN claim.

### Task 1 — adapter facts/liveness/parser/send states

Checked existing files `adapters.py` and `tests/test_send.py`; new `tests/test_pi_adapter.py` has no collision and is creatable. `TestB2aStates :292` and setup `:293–310`, `Base`, `Fake` and `FakeLog` exist. `_home(var, default)`, `_read_from(path, offset)`, `_log_size(adapter, s)`, socket helper, error class/import boundary, parser and adapter dicts exist with the signatures/locations above. `AnjirError` is in `anjirlib/core/errors.py`. Pi/PiUnknownLiveness/private helpers/parser are intentionally absent and can be added at the stated boundary after Codex. `Pi.deliver(s, text)` can land in Task 2 without a Task 1 call reaching it.

Ran all ten Task 1 focused commands: p01, p02, p03, p05, p06, p07, p08, p14, p15 in `test_pi_adapter.py`, plus `test_pi_delivery_through_send` in `test_send.py`. Each currently reports **`Ran 0 tests ... NO TESTS RAN`, exit 5**. This is absent future tests, **not** the implementation RED assertion (which requires Step 1 to have created them).

Repeated plan-2 liveness observations as above. Parser/rotation/offset interfaces exist; current send has conversation-scoped lookups but unchanged offset/retry contract. P15's source-based fresh/late fallback correction still holds (`views.py:107–119`). Its socket/process/stdin fixture behavior was not re-probed.

Mutation stanza keys verified in cached 3.8.0. Ran the adapter exclusion selection via cached pytest: `PY -m pytest -p no:cacheprovider -q tests/test_pi_adapter.py -k "not test_p03_liveness and not test_p04_deliver"` → **file not found**, `no tests ran`, exit **4**, as expected before the new file. Synthetic historical-probe reconstruction → **1 passed, 2 deselected**, exit 0. Scratch-copy `mkdir/cp`, stanza editing, mutmut `run/results` and survivor rerun are implementation steps, not executable mutation evidence on nonexistent Pi functions. They were inspected, not run; no mutation or scratch-copy path outside this seat's writable root was created.

### Task 2 — deliver and ack

Checked existing `socket`, `json`, `re` imports, `Claude.deliver(s, text) :137–142`, envelope header/head and unchanged adapter call signature. Current send offset is `:120–123`, alive check `:128–133`, single retry `:135–144`, delivery call `:137`, finish/result `:145–146`. It still retries OSError exactly once and does not retry AnjirError. No send signature change is needed.

`test_p04_deliver` selection → **Ran 0 / NO TESTS RAN**, exit 5. Real reader/child/short-root mechanics remain named assumptions; no plan-3 probe run. Ack/manual mutations are future operations requiring Task 1/2 implementation, not run on absent names. Same adapter pytest selection is recorded once in `commands.out` and applies to both tasks.

### Task 3 — register/bind/CLI operation

Checked current `upsert_session` signature including `adapters=None, take=None, release=False`, `handle_for(conn, harness, native_id, socket_path=None)`, `_free_handle`, `_bind_session` and `db.occupancy_module()` call-time seam. `occupancy.is_installation_seat(conn, token) :281`, `occupy(conn, session, seat, actor=None, started_by="register", adapters=None) :579`, `on_bind(conn, replaced_rows, new_row) :646` exist. Current `register_claude` remains the template and now includes new-handle validation at `:457`; the plan's instruction to mirror the SO result covers it. `register_pi(conn, session_id, cwd, name=None, actor=None, adapters=None)` and new `tests/test_pi_register.py` are absent/creatable. Registration parser has no harness flag yet; adding choices `["pi"]` is possible at `cli/main.py:426`.

Seat fixture template exists: `tests/test_occupancy.py:704–785` ActorBase, served roster/project seam, `take` transaction, occupancy query and snapshots; bind-caller test at `:1044`, re-take test `:1191`. These can supply the plan's seat/refused-actor tests. Base supplies a disposable DB; self.ad can be created with the stated Fake subclass/log_path (Base itself does not create self.ad). Current post-register tail `cli/main.py:700–710` can be retained verbatim, including canonical-party profile/handoff calls; no dispatch by harness there.

Ran p09, p10, p11 focused selections → each **Ran 0 / NO TESTS RAN**, exit 5. Sessions/identity pytest selection `... tests/test_pi_register.py -k "not test_p12_marker_and_default_name and not test_p13_views"` → **file not found / no tests ran**, exit 4. Plain-pytest deselection machinery independently rechecked as above; mutmut stats itself still depends on future tests.

Checked `anjirlib/api/ops_sessions.py`: register schema has string `harness` in output, no harness enum; `socket` input permits null, default is None; helper delegates directly. No API schema addition is forced by SO. `register_operation_data` returns the fixed seven-field recorded projection, **not** the DB row with socket/native_id; see F2. An isolated current-Claude registration confirmed:

```text
register_operation_data keys: ['name', 'harness', 'last_model', 'model_source', 'tier', 'project_id', 'last_seen']
socket returned: False
stored socket: None
Ran 1 test ... OK
```

This is a baseline code-fact check, not an implementation of Pi registration. Marker-order/stdin unread tests and register-arm mutations require Task 3 and remain future checks.

### Task 4 — identity and marker

Checked `identity.from_env(conn, env)`, both caller helpers, `caller_session`, marker tuple, isolation derivation `support.py:233`, and tuple-driven support test. Pi appends are creatable. Existing `from_env` and caller helper orders remain Codex then Claude (caller_session currently Claude-only as the plan states).

**Exception: whoami is changed, not merely moved.** Current `cli/main.py:293–297` selects `harness,nid`, looks up `me`, then passes that same pair to `core_roster.whoami_data`; there is no OR-chain to append to. Simply adding a Pi fallback to `me` would leave the downstream identity pair wrong. F1 gives the required contract correction. Current rendering uses `me['handle']`, effective project seat/address and actor; retain that SO behavior.

Ran p11 and p12 focused selections (one invocation each; shared with other tasks) → **Ran 0 / NO TESTS RAN**, exit 5. `PY scripts/verify_frozen_items.py < /dev/null` → **`OK: 15 frozen items byte-identical to e0129c1`**, exit 0. Script inventory still lists the seven scanners and eight inventories, not the marker tuple value, so appending the marker does not itself invalidate frozen source. Current main still returns `ex.code` for AnjirError and 1 for OSError/sqlite errors (`:792–797`). No probe of patched-stdin fixtures under pytest was added.

### Task 5 — default name/facade/map/views

Checked `_is_default_name :22–25`, current view exception paths `_seat_state :78–84` and status `:326–332`, and unchanged F4 MOVED tuple `test_adapters.py:291–293`. Unknown harness remains `?`, exceptions remain `?`, not definite dead. Current facade adapters block `:24–28`, sessions block `:33–35` accept the four named exports; support owner map `:22` still uses `adapters_module`/`sessions`, including register_claude `:172`. Frozen constants/scanners need not be edited. Current facade exports `status_text`, **`roster_text(conn, adapters=None, cwd=None)`**, `log_text`; the roster test must use a seat/project fixture, as the existing SO views do, not assume all no-name handles appear in a roster. Existing fixture `RBase.take_seat :463–466` / occupancy ActorBase are available.

Commands/results:

- p13 and p12 focused selections: **Ran 0 / NO TESTS RAN**, exit 5 (future methods).
- `test_adapters.py -k test_f4_facade_reexports_are_identical`: **Ran 1 test ... OK**, exit 0.
- `test_adapters.py -k test_f4_move_has_no_facade_definition_or_backedge`: **Ran 1 test ... OK**, exit 0.
- `test_views.py -k test_default_name_is_derived_not_pattern`: **Ran 1 test ... OK**, exit 0; existing method at `:502`.
- `PY scripts/verify_frozen_items.py`: **OK: 15 frozen items byte-identical to e0129c1**, exit 0.
- `PY scripts/traceability.py docs/specs/2026-10-15-anjir-pi1-design.md docs/plans/2026-10-15-anjir-pi1.md`: **OK: 14 requirements, 24 criteria, 8 tasks**, exit 0.

AC22's old spec method remains absent; the plan's corrected F4 command really selects one method. `docs/decisions.md` does not yet contain the specifically requested AC22 substitution row (F4 below); this seat records the fact, does not write decisions outside its allowed root.

### Task 6 — extension

`pi-extension/anjir.ts` is absent and creatable; no conflicting path. All three spike probe sources/reports/logs named by this task exist under `docs/evidence/pi1/`. Their `pi.on`, `sendUserMessage`, `pi.exec` and lifecycle evidence was searched and saved in `extension-evidence.txt`. Record/facts paths, socket ack signature and Python consumers are internally available/creatable as listed in Tasks 1–5. Reference-only TypeScript/Python bodies were not judged.

Ran both named static commands literally:

```text
rg -n "anjir send|anjir status|anjir extend|verdict|occupancy" pi-extension/anjir.ts
rg -n "anjir" pi-extension/anjir.ts
```

Both → **No such file or directory**, exit **2**, expected before implementation; not a clean static check. No live `pi -e`, `pi -p`, anjir status/send/log, endpoint injection, `sleep 20`, process kill, Mac/VPS exchange or seat-run operation was run: each requires implemented extension/registration and authorized disposable live sessions, and live anjir state/network access is forbidden in this brief. These are explicitly future hands-on obligations, not missing code-fact evidence. Stored-ctx isIdle, FIFO pairing and restart/fixture assumptions remain named assumptions.

### Task 7 — pm full gate

`scripts/gate.sh` exists. Inspected exact inherited-PATH suite invocation at `:83`; venv PATH prefix is correct. Traceability and frozen checks both run now and succeed as above. **Do not run the full gate now**: `<scratch>/<ref>` refer to future committed PI1 code, 805 is not the current expected suite count, gate clones/writes outside this seat's restricted subdirectory unless specially staged, and the brief asks for the full current suite only once. That once-run result is 789 OK. Future 805 target is arithmetically correct (+16), not a current gate pass.

### Task 8 — docs/release/retro

`CHANGELOG.md`, `docs/roadmap.md`, `pyproject.toml`, `uv.lock`, `scripts/release.sh` and `docs/templates/retro.md` exist. Retro destination is absent/creatable. Current version and highest local tag both **0.23.0 / v0.23.0**; if merge order stays unchanged, a minor step would be 0.24.0, but the plan correctly leaves VERSION to release-time PM selection. Current changelog has no `## [Unreleased]`; adding that heading/body is explicitly Task 8's first step, not an existence error. PI1 roadmap row is **:91**, not :90; FA paired-write backlog reference is now :95, not :94.

Read release script: `sh scripts/release.sh VERSION PI1` validates one SemVer step above highest local tag, one PI1 row, populated Unreleased body, writes only declared records, then checks lock/packaging. Not run: it intentionally modifies production release files, VERSION and future docs body are not supplied, and those writes are outside this seat's scope. No `anjir metrics pi1` was run against live state; metrics parser exists at `cli/main.py:452`, retro template has the named sections and Plan ambiguities. Those are release/PM operations, not preimplementation read-only commands. Final gate/push/PR/commit are similarly not executed. Frozen check for the docs mutation row ran successfully; AC19's future entry cannot be read before it is written.

## 4. Findings / plan edits forced by the re-check

### F1 — blocking — Task 4 whoami append targets a removed algorithm

**Component:** Task 4 caller identity contract. **Plan:** l.502, l.548, also mutation/survivor wording l.121. **Evidence:** current `anjirlib/cli/main.py:285–312` vs old `3205dfd:279–299` (`so-tip-to-result.diff`); `contract-check.out`.

Old content used `me = (codex lookup) or (claude lookup)`. SO now first chooses `harness,nid` at `:293`, then looks up `me :294`, then calls `core_roster.whoami_data` with that selected identity at `:297`. Plan l.548 still says “the lookup chain gains `or (sessions.session_by_native(... "pi", pid) ...)`, last.” There is no such chain. A literal Pi-only fallback added to `me` while retaining current harness/nid selection passes a Claude/None identity to the downstream roster helper, so the command does not correctly resolve the Pi caller's effective seat. Restoring the old whole whoami would instead discard SO's effective-project/address/actor rendering.

**Required contract correction:** identify the current marker-selection and downstream-identity sites, and require Pi-last selection to supply a consistent Pi harness/native id to **both** the session lookup and `whoami_data`, preserving the SO rendering/seat behavior. Replace the obsolete append instruction, not just its line numbers. Existing AC12 precedence/Pi-only tests remain the verifier; no new method/count is required. This finding concerns binding prose, not a reference code block.

### F2 — major — Task 3 socket assertion conflates a public projection and stored row

**Component:** Task 3 `test_p09_register_binding` contract. **Plan:** l.426. **Evidence:** `sessions.py:496–509`, `:512–530`, `ops_sessions.py` output schema and isolated projection output in `contract-check.out`.

The plan says `register_operation_data` returns a `session_rows` row with harness pi “(and `socket` None)”. That projection contains **no socket key** (nor native_id/cwd), unchanged from the old facts. The Pi acceptance must not expand the public seven-field response just to satisfy this assertion.

**Required clarification:** the returned projection asserts `harness == "pi"`; socket=None is checked on the stored session row/session lookup, as the preceding AC10 row-shape bullets already do. No API schema expansion, extra test method or count change. This is a literal test-contract ambiguity, not a request to implement anything in this review.

### F3 — minor — substitute current spans and replace stale descriptive facts

**Component:** plan's SO-result citations. **Plan:** Code-fact evidence ll.38–50/69, Tasks 1–5 Files/Interfaces and repeated citations, Task 8 l.717, ambiguity 4 l.744. Authoritative full maps are `symbol-map.md` and §1 above. Minimum frequently-used substitutions:

| File/fact | Old → SO-result |
|---|---|
| sessions upsert/free/handle/base | 322–348 → 321–347; 351–357 → 350–356; 359–371 → 358–370; 370 → 369 |
| sessions bind / occupancy comment-call | 374–400 → 373–399; 397–400 → 396–399 |
| sessions register_claude / seat seam / model | 434–460 → 438–465; old `db.occupancy_module :446` → :450; is_installation_seat :447 → :451; model :457 → :462; **include new :457 validation when mirroring** |
| sessions caller/_caller_row/_caller_name/comment | 463–468 → 468–473; 471–477 → 476–482; 480–487 → 485–492; 482 → 487 |
| sessions operation / Codex refusal | 507–525 → 512–530; 517–518 → 522–523 |
| cli whoami / marker / guard | 279–297 → 285–312; 282 → 290; 283 → 291; lookup content corrected under F1, not line substitution |
| cli parser/register/hook read | 427 → 426; 689–712 → 688–710; 691–695 → 690–694 |
| cli main returned errors | 796–798 citation → 792–797 (AnjirError branch 792–794; OSError/sqlite 795–797) |
| views default name / reply state / fresh/late fallback | 19–22 → 22–25; 92–116 → 95–119; fresh 104–105 → 107–108; late 106–116 → 109–119 |
| views exception / status unknown guard | _seat_state fallback 81 → 84; old status arm 363–364 → 326–332 neighborhood |
| send offset/alive/retry/deliver/finish | 119–122 → 120–123; 127–132 → 128–133; 134–142 → 135–143 (OSError handler through 144); 136 → 137; 144–145 → 145–146 |
| support run_main | 589–596 → 596–603; method def at 596 |
| identity precise spans (file unchanged) | from_env 5–17 → 6–18; registered loop 9–11 → 10–14; marker fallback 14–16 → 15–17 |
| adapters precise def spans (file unchanged) | `_alive_cached` def 281 (docstring 282), body through 292; Claude.deliver 137–142; `_log_size` body ends 265; envelope_header body 55–57 |
| roadmap PI1 / FA backlog | 90 → 91; 94 → 95 |

Also describe **changed** facts as changed, not merely moved: register_claude validation, project-scoped send/reply recipient lookup, whoami effective seat/actor behavior, canonical-party occupancy profile tail, and facade `_send_profile` ownership. Most are already accommodated by the instruction to use the current SO template/tail; none justifies reverting SO behavior.

**Counts:** observed 789 base; **no count edit**. Keep +10/+1/+3/+1/+1 and 805 final expectation. Mark the base as observed in the PM record rather than presenting this run as an 805 observation.

### F4 — minor — required AC22 decision record is not yet present

**Component:** PM step 0 record. **Plan:** l.84 PM checkbox, Task 5 l.607, ambiguity 2 l.740. Existing method and command verified at `tests/test_adapters.py:324`, **Ran 1 test OK**. The exact spec name `test_f4_move_returns_facade_identity` is absent; the required substitute remains `test_f4_facade_reexports_are_identical`.

The specifically required AC22-command substitution decision row was not found in `docs/decisions.md`; related review/approval rows do not state that substitution. This report records the validated substitution. Adding the durable decision row is outside this seat's writable scope and was not performed. No production change/new method/count is needed.

## Final assessment

Baseline **789 OK**, frozen **15 OK**, traceability **14 requirements / 24 criteria / 8 tasks OK**, existing named F4/default-name tests each select **one** and pass. Future named tests/files are absent as expected, not falsely reported green. Literal Task 4 instructions need a semantic SO-result update, and Task 3 needs the projection assertion clarified; line substitutions alone do not discharge this dry run.

blocking: Task 4 whoami contract still appends to SO's removed lookup chain and does not update the harness/native-id identity passed to whoami_data
