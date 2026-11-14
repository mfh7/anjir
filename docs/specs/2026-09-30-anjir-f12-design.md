# ANJIR F12: views/render split

**Status:** proposed, **revision 1.3** (2026-10-01). Author: Spec Author seat (Claude Code, `claude-opus-5-5`). superpowers: 6.4.2, `brainstorming` spec rules read from the pm copy `.devrun/f12/facts/superpowers-6.4.2/brainstorming/SKILL.md` (pinned source `~/.codex/plugins/cache/openai-curated-remote/superpowers/6.4.2/skills/`). anjir exceptions: `docs/decisions.md` rows "Spec and plan writing uses superpowers", "Spec and plan review gaps closed in PR1" and "Tabletop simulation of PR1 under the new process"; `docs/process.md` §2.12 once PS merges.

Design note: `docs/intent/f12.md`. Spec decisions are delegated to the pm and the team: `docs/intent/px.md` 22:46 and 22:48 entries. BA review of revision 1.1: `.devrun/f12/facts/ba-1.md`; BA re-review of revision 1.2: `.devrun/f12/facts/ba-2.md`; pm answers (binding): `docs/decisions.md` rows "F12 spec rev 1.1 BA (`blocking`) pm answers" (2026-09-30) and "F12 spec rev 1.2 BA re-review pm answers" (2026-10-01). Code facts: `.devrun/f12/facts/spec-1-facts.md` (cited below as "fact N"). Ownership report: `.devrun/f12/facts/ownership.tsv`, stdout of `python3 scripts/ownership.py --root . <the 27 names>` run by the pm on tree 8bf2f3f, exit 0 (cited below as "OR <name>"). Line numbers in this spec are at 8bf2f3f. The plan is written ahead, before PS, PR1 and PX3 land; the pm re-runs the code facts and the ownership report before F12 development (row "Tabletop simulation ...", "Branches"), and the plan states every count and report expectation against that base report.

## 1. Goal

User intent: `docs/intent/f12.md` "In plain words" (code tidy-up, output-building code separated from data-reading code, no behavior change).

"No behavior change" means: every CLI output and every existing name stays as it is (R3), and F12 adds no operation, HTTP endpoint or other public surface (R8). The foundation assigns four read operations (`status`, `standup`, `log`, `inbox`) to F12 (§5 rule 1 step (b), §6 row F12); they leave F12 by the pm answers row of 2026-10-01, because the user's plain-words approval (`docs/intent/f12.md`, 22:46) is later than the foundation order and new HTTP operations are a behavior change. They become an FA backlog row in `docs/roadmap.md` (D7, §11).

Sources that shape this slice:

- foundation spec §4 (target layout: `anjirlib/core/views.py` "read models returning dicts", `anjirlib/cli/render.py` "text renderers for views"), §5 order item 9, §5 rules 1-3 and 5, §6 row F12 (its operations part superseded, D7), AD1 (text rendering is not core), AD3 (core takes explicit input);
- roadmap row F12: `reply_state` with `TestReplyState`; §2.7 disposition "F9 reads" (`docs/reviews/f9-retro.md` follow-up: `UNDELIVERED_EVENTS` views/query and the doctor facade read of `OUTBOX_TTL`); Terra fix-routing measurement;
- decisions: PX2 exemption row (2026-09-30: "F12/F13 remove entries when those callers move"); "Tabletop simulation of PR1 under the new process" item 5 ("every roadmap slice takes the full spec and plan path"); "F12 spec rev 1.1 BA (`blocking`) pm answers" (2026-09-30); "F12 spec rev 1.2 BA re-review pm answers" (2026-10-01);
- design choices are made in this spec from these sources and code facts (pm wording, `docs/intent/f12.md:11`);
- `docs/process.md` §2.1, §2.7, §2.8, §2.9.

## 2. Model boundary (process §2.1)

- **Component:** the view group of `anjir.py` (status, standup, log, inbox text and their helpers), the new modules `anjirlib/core/views.py` and `anjirlib/cli/render.py`, and their tests.
- **Failure model:** honest mistakes by the implementer: an output byte that changes, an ambient read (cwd, environment, `ADAPTERS`, roster path) that moves into core, a new public surface (operation or endpoint) added, a facade patch seam that stops reaching the code under test.
- **Source of the model:** foundation §5 rules 1-3 and 5; the user's plain words in `docs/intent/f12.md`; the PX2 map guard (`docs/process.md` §2.8).
- **In scope:** the requirements R1-R9 below. **Out of scope:** the read operations `status`, `inbox`, `log`, `standup` (FA backlog, D7), `doctor` restructuring and the `doctor_data` operation (FH1, D5), `roster_text`/`whoami` text, `main` dispatch, output redesign (§11). A finding outside this model is non-blocking unless a decision or the user makes it a requirement.

## 3. Current state (verified facts)

- The view group lives in `anjir.py`: definitions at `anjir.py:68` (`_seat_state`), 349-375 (`UNDELIVERED_EVENTS`, `_is_default_name`, `_resent`), 455-821 (`inbox_text` through `log_text`), 824-953 (`_hook_commands`, `_probe_host`, `doctor`) (fact 1).
- Each text function mixes SQL reads, live adapter probes and string formatting in one body; ambient reads are `project_id(cwd or os.getcwd())` (`anjir.py:590,754`), `adapters or ADAPTERS` (`anjir.py:589,751,802`), `time.time()` (`anjir.py:457,624,632,752,804`) and the roster path from `ANJIR_DB` (`anjir.py:591,755-761`) (fact 1).
- Every one of the 27 view-group names has its definition site in `anjir.py`; no product module outside `anjir.py` references one; tests reach them only as `anjir.<name>` attributes; no test patches any of them (OR, all rows: `patch_targets` is `-`). One exception to "defined only in `anjir.py`": `whoami` has a second, independent definition, the F3 operation `anjirlib/api/ops_roster.py:47`, which delegates to `core_roster.whoami_data` and neither calls nor re-exports the facade `whoami` (`anjir.py:130`) (OR `whoami`). All 27 view-group names are locked by `testdata/import_surface.txt` (fact 3). The report is AST-only: it does not see string references (import surface, `MOVED_NAME_OWNERS` keys, frozen inventories) and does not count `from ... import` as a definition (`scripts/ownership.py:47-72`).
- Tests patch `anjir.project_id` for status and standup (`tests/test_roster.py:236,245,265,313,343`, `tests/test_verdicts.py:288`) and `anjir.ADAPTERS` for the standup CLI (`tests/test_roster.py:344`) (fact 5). The frozen F6 scanner requires these facade patches to stay facade patches (`tests/test_sessions.py:43-50,291-319,320-331`) (fact 7). `FACADE_RESOLVED_EXEMPTIONS` keeps `project_id` because `anjir.py` functions read it as a bare global (`tests/support.py:160`, `tests/test_support.py:242-251`) (fact 8).
- The F11 integration test spies `core_handover._handover_recipient` while `anjir.status_text` runs (`tests/test_handover.py:1102-1107`) (fact 6).
- The F1 snapshot test pins status, standup and log for one small fixture (`tests/test_foundation.py:191-204`); inbox has no snapshot (fact 11).
- Existing tests already cover the §4.2 fallbacks and empty states: unmigrated read-only databases for status, log and inbox (`tests/test_verdicts.py:307-318`, `tests/test_db.py:113-119`), an empty inbox (`tests/test_protocol.py:290`, inside `TestReplyState`) and an empty standup window (`tests/test_roster.py:328-333`) (read at 8bf2f3f).
- Evidence for the field list handed to the FA backlog (D7), not an F12 requirement: event `detail` is the JSON of every keyword argument of `db.event` (`anjirlib/core/db.py:97-99`). Undelivered events carry native ids, paths and reply text there: `detail_path=path` under `<cwd>/.anjir/outbox` (`anjirlib/core/outbox.py:162,172`), `thread=` (the Codex native id; `outbox.py:172,216,235,242`), `text=` (`outbox.py:163,173,227`). The CLI prints `detail[:160]` (`anjir.py:647`).
- Same purpose: `messages.error`, shown in NEEDS ATTENTION (`anjir.py:525`), is free text written by `protocol.finish` (`anjirlib/core/protocol.py:128`) from `send`: `not_alive`, `is_alive: <exception>` and `str(e)` of a delivery `AnjirError` or `OSError` (`anjirlib/core/send.py:130-143`); a Codex delivery error carries up to 300 characters of `codex queue` stderr (`anjirlib/core/adapters.py:253`). Whether that stderr can contain a thread id or a path is not verified; its content is not bounded by anjir.
- The facade reads the clock at `anjir.py:457` (`inbox_text`), 624 and 632 (`status_text`), 752 (`standup_text`, only when `now` is not given) and 804 (`log_text`).
- Baseline: 647 tests OK on `ps` at 9b85e6c (pm fresh clone; not rerun here). F12 development starts after PS, PR1 and PX3 (row "Tabletop simulation ...", order), and PS alone ends at 670 tests (`.devrun/f12/facts/ps-spec-rev1.2.md` R18). This spec calls the suite count at the F12 development base **B**; the pm gate records it together with the base ownership report (pm answers row 2026-09-30, finding 3).

## 4. Design

### 4.1 Units and data flow

```
CLI arm (anjir.py main, unchanged)
  -> facade composition in anjir.py (e.g. status_text): the only place that reads cwd, ANJIR_DB roster, ADAPTERS,
     and standup's default now
       -> anjirlib/core/views.py  X_data(conn, explicit inputs, adapters) -> dict   (SQL + probes via passed adapters;
                                  reads time.time() only where anjir.py:457,624,632,804 read it today, D4)
       -> anjirlib/cli/render.py  X(data) -> str                                   (pure formatting, no I/O)
(no HTTP or registry path in F12, D7)
```

| Unit | Does | Used by | Depends on |
| --- | --- | --- | --- |
| `anjirlib/core/views.py` | Reads the ledger and returns plain dicts, lists, strings, numbers, booleans and `None` (JSON-serialisable). Probes liveness only through the `adapters` mapping passed in. | facade compositions | `db`, `protocol`, `roster`, `adapters` (`STALE_AFTER`, `_alive_cached` through `handover`), `send`, `handover`, `errors`; stdlib `re`, `time`, `sqlite3`, `datetime` |
| `anjirlib/cli/render.py` (new package `anjirlib/cli/`) | Turns a views dict into the exact current text. No I/O, no clock, no SQL. | facade compositions | stdlib `datetime` only |
| facade compositions in `anjir.py` | Keep every current name and signature; resolve ambient inputs exactly as today, then call views and render. F13 moves them into `anjirlib/cli/`. | `main`, tests | `views`, `render`, facade globals |

Decisions:

- **D1. Ambient reads stay in the facade.** `project_id(...)`, `ADAPTERS`, `_roster_or_warn()`, `team_name()` and standup's default `now` (`anjir.py:752`) are read in the facade compositions, in the same order as today. The clock is not an ambient input in this sense: `views` reads `time.time()` at exactly the points where today's code reads it (D4), so no clock read moves, and tests that patch `anjir.time.time` (the global `time` module) still reach it. Reason: AD3 (core takes explicit input); the frozen F6 scanner and `FACADE_RESOLVED_EXEMPTIONS` require facade `project_id`/`ADAPTERS` patches to keep reaching the code (fact 7, 8), so neither the scanner nor the exemption set changes.
- **D2. Names and signatures do not change.** All 27 import-surface names stay on the facade. Names whose body moves unchanged are identity re-exports (§5). The line helpers and text entry points stay facade definitions with their current signatures and return values, rebuilt as compositions. Reason: foundation §4 "Names and behaviour do not change during extraction"; direct test callers (fact 4).
- **D3. Views data is plain and takes adapters as input.** Every `views` result is JSON-serialisable and every probe goes through the `adapters` argument. Reason: foundation §4 defines `views` as "read models returning dicts" and AD3 requires explicit input; no F12 code path depends on this beyond the facade (D7).
- **D4. Timestamps stay raw in the data; render computes minutes and dates.** The data carries each `now` value the current code reads, so render reproduces minute counts exactly. `status_data` keeps the two clock reads of today: `handover.now` (read where `anjir.py:624` reads it) and top-level `now` (read where `anjir.py:632` reads it). `inbox_data` and `log_data` read `now` once, where `anjir.py:457` and `anjir.py:804` read it. `standup_data` takes `now` as input and reads no clock.
- **D5. `doctor` stays in the facade in F12, and no `doctor_data` operation is registered.** Decided by the pm answers row "F12 spec rev 1.1 BA (`blocking`) pm answers" (finding 1): `doctor_data` moves from F12 to FH1, because every `doctor` check runs a live probe and FH1 rewrites doctor's checks; FH1 owns `doctor_data`. This removes from F12 an item that foundation AD3 (`:109`), foundation §6 row F12 (`:308`), `docs/reviews/f9-retro.md:197` and roadmap `:75` assign to it. Authority: the pm answers row of 2026-10-01 rests the move on the user's plain words ("code tidy-up with no behavior change", `docs/intent/f12.md`, 22:46), not only on the pm delegation; this settles the BA's authority point (`.devrun/f12/facts/ba-1.md` finding 1). Code fact behind the reason: every `doctor` check probes a file, process, socket, subprocess or environment value (`anjir.py:859-952`). F12 only re-points two `doctor` reads (R7).
- **D6. `roster_text` and `whoami` stay facade text.** Their operations already exist (F3, `anjirlib/api/ops_roster.py`); their text is CLI layer and moves with F13. `roster_text` reads `_seat_state` through `views._seat_state` after the move.
- **D7. F12 adds no operation.** Decided by the pm answers row "F12 spec rev 1.2 BA re-review pm answers" (2026-10-01): the read operations `status`, `inbox`, `log`, `standup` and their field list leave F12 and become an FA backlog row in `docs/roadmap.md`, because new HTTP operations are a behavior change and the user's plain-words approval (22:46) is later than the foundation order. F12 adds no `anjirlib/api/` module, registry entry or HTTP route. The field list worked out in revision 1.2 (drop offer `from_native_short`, attention-item `error` and undelivered-event `detail`; keep message bodies) and its evidence (§3) are handed to that backlog row as input, not decided here (§11).
- **D8. Characterization first.** A test-only commit pins byte-exact outputs of a rich fixture from the unchanged code before any product change (R5).

### 4.2 Error handling

- Every `sqlite3.OperationalError` fallback of today moves with its query unchanged: `_resent` returns `False`; handover offers become empty; inbox skips the block list; open verdicts keep the lines produced before the error and set `not_migrated` (render appends `  (database not migrated for B2b)`).
- Adapter exceptions keep today's fallbacks (`?` liveness, recorded model, `None` busy).
- `get_conv` and `_parse_since` keep raising `AnjirError` with today's messages; the CLI exits 2 as today.
- A broken roster never fails status or standup: the facade uses `_roster_or_warn()` as today.

## 5. Ownership

`MOVED_NAME_OWNERS` (`tests/support.py`) gains the moved names; `OWNER_MODULES` (`tests/test_support.py:29-37`) gains `"views": "anjirlib.core.views"` and `"render": "anjirlib.cli.render"`. The facade re-exports every moved name by identity, in the existing facade style `import anjirlib.core.views as views` / `import anjirlib.cli.render as render` plus `from anjirlib.core.views import (...)` / `from anjirlib.cli.render import (...)` (as `anjir.py:343-344` for `outbox`); never by assignment (`X = views.X`), which would stay a facade definition site.

| Owner | Moved names (identity re-export on the facade) |
| --- | --- |
| `views` | `UNDELIVERED_EVENTS`, `_is_default_name`, `_resent`, `reply_state`, `_scope`, `SINCE_RE`, `SINCE_ERR`, `_parse_since`, `_seat_state` |
| `render` | `_fmt_full`, `_fmt_time` |

| Stays in `anjir.py` as a composition (same signature and return) | Owner after F12 |
| --- | --- |
| `status_text`, `standup_text`, `log_text`, `inbox_text`, `_needs_attention_lines`, `_open_verdicts_lines`, `_unanswered_lines`, `_handover_status`, `_team_lines`, `_team_line`, `_conversation_lines` | F13 (CLI) |
| `doctor`, `_hook_commands`, `_probe_host` (unchanged except R7) | FH1 |
| `roster_text`, `whoami` (unchanged except `views._seat_state`) | F13 |

### 5.1 Reconciliation with the ownership report

Every definition site, caller and patch target of `.devrun/f12/facts/ownership.tsv` (tree 8bf2f3f), and what F12 does with it. The line numbers below are those of 8bf2f3f and will shift when PS, PR1 and PX3 land; the names and dispositions are the binding part. The pm re-runs the same command before F12 development ("base report"); the plan states its expectations against the base report. "Test callers" are `anjir.<name>` attribute references; they keep resolving through the identity re-export or the unchanged facade definition, so no test file changes for them except the `TestReplyState` move. Patch targets: `-` for all 27 names, so no patch seam of these names exists to preserve or break.

Moved names:

| Name | Definition site (OR) | Disposition | `anjir.py` callers (OR) -> after F12 | Test callers (OR) |
| --- | --- | --- | --- | --- |
| `UNDELIVERED_EVENTS` | `anjir.py:349` | moved to `views`, re-exported | 642, 646 (`status_text`) -> inside `views.status_data` | `tests/test_notices.py:344`, stays |
| `_is_default_name` | `anjir.py:354` | moved to `views`, re-exported | 604 (`status_text`) -> inside `views.status_data`; 919 (`doctor`) -> `views._is_default_name` (R7) | none |
| `_resent` | `anjir.py:360` | moved to `views`, re-exported | 518 (`_needs_attention_lines`) -> inside `views.needs_attention_data` | none |
| `reply_state` | `anjir.py:480` | moved to `views`, re-exported | 544 (`_open_verdicts_lines`), 557 (`_unanswered_lines`), 808 (`log_text`) -> inside `views.open_verdicts_data`, `views.unanswered_data`, `views.log_data` | `tests/test_protocol.py:242,244,246,251,257,286` are all inside `TestReplyState` (`tests/test_protocol.py:225-326`) and move with it to `tests/test_views.py`, text unchanged (`tests/test_views.py` starts with the same `support` imports as `tests/test_protocol.py:2-3`); `tests/test_send.py:303,309,317` stay |
| `_scope` | `anjir.py:506` | moved to `views`, re-exported | 513, 531, 552 (line helpers), 641 (`status_text`), 730 (`_conversation_lines`), 768 (`standup_text`) -> inside the matching `views` data functions | none |
| `SINCE_RE` | `anjir.py:652` | moved to `views`, re-exported | 659 (`_parse_since`) -> moves with it | none |
| `SINCE_ERR` | `anjir.py:653` | moved to `views`, re-exported | 663, 669, 671, 674 (`_parse_since`) -> move with it | none |
| `_parse_since` | `anjir.py:656` | moved to `views`, re-exported | 753 (`standup_text`) -> `views._parse_since` | none |
| `_seat_state` | `anjir.py:68` | moved to `views`, re-exported | 100 (`roster_text`) -> `views._seat_state` (R7); 721 (`_team_line`) -> inside `views.member_data` | none |
| `_fmt_full` | `anjir.py:678` | moved to `render`, re-exported | 763 (twice), 782 (`standup_text`) -> inside `render.standup` | none |
| `_fmt_time` | `anjir.py:682` | moved to `render`, re-exported | 745 (`_conversation_lines`) -> inside `render.conversation_lines` | none |

Names that stay facade definitions (same signature and return value). Test callers keep their text; the `tests/test_protocol.py` ones move with `TestReplyState` (above):

| Name | Definition site (OR) | `anjir.py` callers (OR) | Test callers (OR) |
| --- | --- | --- | --- |
| `status_text` | `anjir.py:588` | 1174 (`main`) | `test_cli` 37-77, `test_db` 63, 116, `test_foundation` 198, `test_handover` 596, 1104, `test_protocol` 261-314, `test_roster` 237, 247, `test_send` 192-319, `test_verdicts` 289, 316 |
| `standup_text` | `anjir.py:749` | 1172 (`main`) | `test_foundation` 199, `test_packaging` 157, `test_roster` 266, 338 |
| `log_text` | `anjir.py:801` | 1175 (`main`) | `test_cli` 22, `test_db` 64, 117, `test_foundation` 201, `test_protocol` 277, `test_send` 144-326, `test_verdicts` 303, 317 |
| `inbox_text` | `anjir.py:455` | 1162 (`main`) | `test_db` 118, `test_handover` 362, `test_notices` 56, `test_protocol` 287-322, `test_send` 248, `test_verdicts` 297-318 |
| `_needs_attention_lines`, `_open_verdicts_lines`, `_unanswered_lines` | `anjir.py:511`, `529`, `550` | 634-639 (`status_text`), 776-778 (`standup_text`) | `tests/test_roster.py:314-316` (compared with standup output under a patched `anjir.project_id`) |
| `_handover_status` | `anjir.py:571` | 624 (`status_text`) | none |
| `_team_lines` | `anjir.py:687` | 767 (`standup_text`) | none |
| `_team_line` | `anjir.py:720` | 716 (`_team_lines`) | none |
| `_conversation_lines` | `anjir.py:729` | 774 (`standup_text`) | none |
| `doctor` | `anjir.py:854` | 1108 (`main`) | `test_cli` 223-343, `test_packaging` 137 |
| `_hook_commands` | `anjir.py:824` | 870, 875, 879 (`doctor`), unchanged | none |
| `_probe_host` | `anjir.py:833` | 899 (`doctor`), unchanged | none |
| `roster_text` | `anjir.py:88` | 1164 (`main`) | `test_roster` 50-116 |
| `whoami` | `anjir.py:130` (facade, stays); `anjirlib/api/ops_roster.py:47` (F3 operation, independent, unchanged, not in `MOVED_NAME_OWNERS`) | 1166 (`main`) | `test_roster` 202-224, all `anjir.whoami` |

The internal call edges to the stay-helpers (`anjir.py:624, 634-639, 716, 767, 774, 776-778`) may be replaced by direct `views`/`render` calls in the rebuilt compositions; the names themselves stay defined because the import surface locks them (fact 3). Output equality is enforced by R3, not by these edges.

Expected report at HEAD (the same command, rerun after commit 2), compared with the base report: each moved name has exactly one definition site, in its owner module, and none in `anjir.py`; `anjir.py` references a moved name only as `views.<name>`/`render.<name>` attributes (none bare); each stay-name keeps its `anjir.py` definition site; `whoami` keeps both definition sites; outside `tests/test_views.py`, test caller files and counts equal the base report's minus every base-report reference that lies inside `TestReplyState` (at 8bf2f3f: all `tests/test_protocol.py` references, `reply_state` 242-286, `status_text` 261-314, `log_text` 277, `inbox_text` 287-322), which reappear in `tests/test_views.py` (whose other references come from the new F12 tests); `patch_targets` equal the base report's (`-` for all 27 names at 8bf2f3f). Line numbers are compared only within one report, never across trees.

Module-attribute rule (foundation §5 rule 3): `views` calls `protocol.open_blocks`, `protocol.get_conv`, `core_send.delivery_state`, `handover._handover_recipient`, `adapters_module.STALE_AFTER` and `protocol.STALE_RESERVED` through module attributes. Facade code that stays calls every moved name through `views.`/`render.` (for example `views._parse_since` in `standup_text`, `views._is_default_name` in `doctor`, `views._seat_state` in `roster_text`) and reads `outbox.OUTBOX_TTL`, never the bare aliases. The facade keeps reading `project_id` and `ADAPTERS` as bare globals (D1). `FACADE_RESOLVED_EXEMPTIONS` stays `{"project_id", "register_claude", "send"}`: `project_id` keeps bare-global readers in `status_text`, `standup_text` and `doctor`.

Import direction: `views` imports no `anjir`, no `anjirlib.api`, no `anjirlib.cli`. `render` imports no `anjir`, no `anjirlib`, no `sqlite3`. No `anjirlib/core` module imports `views`.

## 6. Data contracts

Field order is the order listed. Types: `str`, `int`, `num` (int or float), `bool`, `?` = may be `null`. Rows from `sqlite3` never appear in results.

### 6.1 Shared parts

- `attention_item`: `conv_id` str, `msg_id` str, `sender` str, `recipient` str, `status` str (the displayed status, including `unknown (stale)`), `error` str?, `body` str.
- `open_verdicts`: `items` list, `not_migrated` bool. An item is either `{kind: "block", conv_id, msg_id, sender, requester, created_at num, body}` or `{kind: "pending", conv_id, msg_id, sender, recipient, reply_state str, updated_at num}`, in today's order (blocks, then pending).
- `unanswered`: `items` list of `{conv_id, msg_id, sender, recipient, state str, updated_at num, body}` (at most 20), `more` int.

### 6.2 Functions in `views`

| Function | Returns |
| --- | --- |
| `needs_attention_data(conn, conv, all_projects, proj, now)` | list of `attention_item` |
| `open_verdicts_data(conn, conv, all_projects, proj, adapters, now)` | `open_verdicts` |
| `unanswered_data(conn, conv, all_projects, proj, adapters, now)` | `unanswered` |
| `handover_status_data(conn, adapters, now)` | `{now num, offers: [{seat, from_name, from_harness, from_native_short str, created_at num, model str?, permission_mode str, to_name str?, backup str?, unowned bool}]}` |
| `status_data(conn, *, proj, conv, all_projects, all_sessions, adapters, roster, roster_warning)` | `{roster_warning str?, sessions: [{name, nickname str?, position str?, harness, alive ("alive"/"dead"/"?"), model str?, model_source str?, project_id str?}], hidden_dead_auto int, handover: <handover_status_data>, conversations: [{id, state, hops_used int, max_hops int, batches_granted int, peer_extensions_used int, peer_extensions int}], now num, needs_attention, open_verdicts, unanswered, undelivered_events: [{kind, conv_id str?, detail str}]}` |
| `member_data(conn, s, adapters, start, end)` | `{name, harness, alive, model str, sent int, received int}` (`model` is `_seat_state`'s value, never null) |
| `team_data(conn, roster, all_projects, proj, adapters, start, end)` | list of `{name, nickname str?, position str?, vacant bool, member: <member_data>?}`: seats first in roster order, then other sessions of the scope that are alive or were active (today's filter and probe order) |
| `conversations_data(conn, all_projects, proj, start, end)` | list of `{id, participants [str], count int, hops_used int, max_hops int, batches_granted int, last num, state}` |
| `standup_data(conn, *, start, now, proj, all_projects, adapters, roster, roster_warning, team)` | `{team str?, start num, now num, all_projects bool, project str?, roster_warning str?, members: <team_data>, messages int, conversations: <conversations_data> (empty and not queried when messages is 0), needs_attention, open_verdicts, unanswered, venv_broken_at num?, totals: {notices int, verdicts_ok int, verdicts_blocking int}? (null and not queried when messages is 0)}` |
| `log_data(conn, conv, adapters)` | `{conv_id, messages: [{created_at num, msg_id, sender, recipient, sender_model str?, status, reply_state str? (only for status "sent"), answered_by str?, late bool, hop int?, reply_to str?, resend_of str?, asks_verdict bool, verdict str?, superseded_by str?, waived bool, adopted_by str?, body}]}`; unknown `conv` raises `AnjirError` as today |
| `inbox_data(conn, name)` | `{name, now num, blocks: [{conv_id, msg_id, sender, body}], messages: [{conv_id, msg_id, sender, late bool, asks_verdict bool, updated_at num, body}], more int}`; the cap rule is today's (`anjir.py:468`: a message is kept while header plus block lines plus kept messages is at most 20) |

Values that the text truncates (`body[:80]`, `body[:100]`, `body[:120]`, `detail[:160]`, `project_id[:10]`) are carried whole; render truncates. Booleans from nullable columns (`late`, `asks_verdict`, `waived`) are `bool(_col(...))`.

### 6.3 Render

`render.status(data)`, `render.standup(data)`, `render.log(data)`, `render.inbox(data)` and the line helpers `needs_attention_lines(items)`, `open_verdicts_lines(data, now)`, `unanswered_lines(data, now)`, `handover_section(data)`, `handover_attention(data)`, `team_lines(members)`, `member_line(label, member, width)`, `conversation_lines(conversations, end)`, `_fmt_full`, `_fmt_time` return exactly the strings or line lists the current code returns for the same database, clock and adapters. The seat-label and column widths of `_team_lines` (`anjir.py:691,694,710`) are computed in render.

## 7. Operations

None in F12 (D7). `anjirlib/api/` and the registry stay as at the F12 base (R8). The revision 1.2 operation design (inputs, no-probe semantics, `ValueError` mapping, field filter) is recorded in revision 1.2 of this file (commit 7ad3e41, §7, D7, D8) as input for the FA backlog row.

## 8. Commits and test counts

| Commit | Content | Test count |
| --- | --- | --- |
| 1 (test only) | `tests/test_views.py` with `TestViewsCharacterization.test_f12_rich_fixture_snapshots`; snapshot files under `testdata/` generated by the unchanged code | **B + 1** |
| 2 (split) | `views.py`, `anjirlib/cli/__init__.py`, `render.py`, facade compositions and re-exports, R7 re-points, map and `OWNER_MODULES` entries, `TestReplyState` moved verbatim from `tests/test_protocol.py` to `tests/test_views.py`, three structural tests in `tests/test_views.py`: `test_f12_import_direction`, `test_f12_data_is_json_and_render_needs_no_db`, `test_f12_facade_compositions_route_through_views_and_render` | **B + 4** |
| release | `scripts/release.sh VERSION F12` (process §2.10), roadmap row and dispositions (§11), retro, decisions | B + 4 |

B is the suite count at the F12 development base, recorded by the pm gate before commit 1 (§3). Moving `TestReplyState` changes no count (same test methods, new file).

Version class: **patch** (internal restructuring, no new operation or CLI change, D7; as F9 0.17.1), one SemVer step over the latest tag at release time, chosen by the pm.

Rich fixture coverage (commit 1), each at least once: a seat with nickname, a vacant seat, a non-seat session, a hidden dead auto-named session, a live model and a recorded model, an unknown harness, an open handover offer with a live sender and one unowned, a conversation line, NEEDS ATTENTION with a failed message, a resent-handled message and a stale reserved row, an open block and a pending verdict, an UNANSWERED list over 20 with its `(more: ...)` line, an undelivered event, a standup with team name, a `venv_was_broken` event and totals with `ok` and `blocking`, a log with `late`, `resend_of`, `asks_verdict`, `verdict`, `superseded_by`, `waived` and `adopted_by`, an inbox with a `BLOCKED` line, `LATE`, `VERDICT REQUESTED` and the `(more: ...)` line, and a standup with an invalid `[team]` table. Time pinned and `TZ=UTC` as in `tests/test_foundation.py:152-167`.

Snapshot calls (commit 1; `FAKE` is the fixture's adapter map passed as `adapters=`, `NG` a non-git temporary directory passed as `cwd=`, `T` the pinned time):

| Snapshot | Call |
| --- | --- |
| S1 status, project scope | `status_text(conn, cwd=NG, adapters=FAKE)` |
| S2 status, all projects | `status_text(conn, all_projects=True, adapters=FAKE)` |
| S3 status, all sessions | `status_text(conn, all_projects=True, all_sessions=True, adapters=FAKE)` |
| S4 status, one conversation | `status_text(conn, conv=<fixture conversation>, cwd=NG, adapters=FAKE)` |
| S5 inbox | `inbox_text(conn, <recipient with blocks and over 20 waiting>)` |
| S6 log | `log_text(conn, <fixture conversation>, adapters=FAKE)` |
| S7 standup, all projects, team name | `standup_text(conn, since="24h", all_projects=True, adapters=FAKE, now=T)` |
| S8 standup, project scope | `standup_text(conn, cwd=NG, adapters=FAKE, now=T)` |
| S9 standup, invalid `[team]` table | S7's call after the fixture rewrites `roster.toml` with an invalid `[team]` table |

`project_id(NG)` returns `None` outside a Git repository (`anjirlib/core/sessions.py:21-29`), so S1, S4 and S8 exercise the project filter against fixture sessions and conversations whose `project_id` is `NULL` and others that have one. The characterization test asserts, besides byte equality, one marker substring per coverage item above, each in the snapshot where that item appears; the plan lists the markers, each a substring that only that item's code path prints.

Constraint on every new F12 test: it patches neither `anjir.project_id` nor `anjir.ADAPTERS` nor any mapped name on the facade (it passes `adapters=` and `all_projects=True` or a non-git `cwd` instead), and patches no `<module>.adapters_module.ADAPTERS` outside the module set of the frozen F6 check 5 (`tests/test_sessions.py:320-331`). Reason: those checks classify every such patch by enclosing test and must keep a zero diff (R4).

Suite commands (both interpreters, repo root): `python3 -m unittest discover -s tests -t tests` and `python3.12 -m unittest discover -s tests -t tests`. F1 matrix gate (foundation §5 rule 5): `python3 -m unittest discover -s tests -t tests -p test_foundation.py`.

## 9. Requirements

- **R1** `anjirlib/core/views.py` holds the data side of status, standup, log and inbox (§6.2); results are JSON-serialisable and contain no rendered text lines; views reads no cwd, environment, facade global or default adapter map.
- **R2** `anjirlib/cli/render.py` turns views data into the exact current text (§6.3) with no SQL, clock or I/O and imports no `anjirlib`, `anjir` or `sqlite3`.
- **R3** Every CLI output of `status` (the S1-S4 calls of §8 and the existing tests), `status --inbox`, `standup`, `log`, `roster`, `whoami` and `doctor` is byte-identical to the pre-F12 output for the same database, clock and adapters; all 27 import-surface names keep their signatures and return values (D2); every test caller of the ownership report (§5.1) keeps its text and passes; the F3 operation `anjirlib/api/ops_roster.py` `whoami` is unchanged.
- **R4** Ambient inputs (cwd, environment, `ADAPTERS`, the roster path, standup's default `now`) are read only by the facade compositions, in today's order (D1); `views` reads the clock only at today's read points (D4); `project_id` and `ADAPTERS` stay facade bare globals; frozen scanner functions, frozen inventories, `PROJECT_FACADE_TESTS`, `FACADE_ADAPTER_TESTS` and `FACADE_RESOLVED_EXEMPTIONS` have zero diff.
- **R5** Commit 1 pins byte-exact snapshots of the rich fixture (§8) from the unchanged code, and they stay green after commit 2.
- **R6** Ownership (§5): map and `OWNER_MODULES` entries; identity re-exports by `from ... import`; module-attribute calls; import direction; `TestReplyState` lives in `tests/test_views.py`; every definition site, caller and patch target of the base ownership report is moved, re-exported or kept as §5.1 states for its name, and the report rerun at HEAD matches the §5.1 expected report.
- **R7** `doctor` reads `outbox.OUTBOX_TTL` and `views._is_default_name`, and `roster_text` reads `views._seat_state`, through module attributes; otherwise `doctor`, `roster_text` and `whoami` are unchanged (resolves the §2.7 disposition "F9 reads").
- **R8** F12 adds no operation, registry entry, HTTP route or CLI command (D7): `anjirlib/api/` is unchanged from the F12 base.
- **R9** Test counts B + 1 / B + 4 on both interpreters (§8); release as a patch version; roadmap dispositions of §11 recorded in the release docs commit.

## 10. Acceptance criteria

- **AC1** (R1) Read `anjirlib/core/views.py` against §6.2: every function listed exists with the listed signature and result fields; no `os.getcwd`, `os.environ`, `ADAPTERS` default or `import anjir`. `test_f12_data_is_json_and_render_needs_no_db` passes (`json.dumps` of every top-level data result for the rich fixture).
- **AC2** (R2) `test_f12_import_direction` passes; it fails when `render.py` imports `anjirlib` or `sqlite3`, or `views.py` imports `anjir`, `anjirlib.api` or `anjirlib.cli`. `test_f12_data_is_json_and_render_needs_no_db` renders all snapshots after `conn.close()`.
- **AC3** (R3) On python3 and python3.12: `python3 -m unittest discover -s tests -t tests -p test_foundation.py` passes (F1 snapshots and import surface); `test_f12_rich_fixture_snapshots` passes for S1-S9 of §8; the existing fallback and empty-state tests of §3 pass unchanged (`tests/test_verdicts.py` `test_readonly_unmigrated`, `tests/test_db.py` `test_readonly_unmigrated_reader_copes`, the empty-inbox assertion of `TestReplyState` in its new file `tests/test_views.py`, `tests/test_roster.py` `test_empty_window`); `tests/test_roster.py` roster and whoami tests pass unchanged.
- **AC4** (R4) `git diff <F12 base>..HEAD -- tests/test_sessions.py tests/test_protocol.py tests/test_notices.py tests/test_outbox.py tests/test_handoffs.py tests/test_handover.py tests/support.py` shows no change inside the frozen scanner functions, the frozen inventories, `PROJECT_FACADE_TESTS`, `FACADE_ADAPTER_TESTS` or `FACADE_RESOLVED_EXEMPTIONS` (the only `tests/support.py` change is new `MOVED_NAME_OWNERS` keys; the only `tests/test_protocol.py` changes are the removed `TestReplyState` class, as found at the F12 base, and its name in the module docstring). `tests/test_support.py` tests pass. Read `anjirlib/core/views.py`: `time.time()` appears only inside `status_data` (twice), `inbox_data` and `log_data`.
- **AC5** (R5) Commit 1 alone passes the suite with B + 1 tests; the snapshot files it adds are byte-identical at HEAD (`git diff <commit 1>..HEAD -- testdata/` is empty); `test_f12_rich_fixture_snapshots` asserts one marker substring per §8 coverage item.
- **AC6** (R6) `test_each_map_owner_defines_and_facade_reexports` passes with the §5 entries; `test_f12_facade_compositions_route_through_views_and_render` passes (AST: the eleven compositions contain no `.execute(` call; spies on `views.X_data` and `render.X` are hit by the four text entry points); `tests/test_handover.py` F11 integration test passes; `python3 -m unittest discover -s tests -t tests -p test_views.py` runs `TestReplyState`. The command in `.devrun/f12/facts/ownership.tsv` line 1, rerun at HEAD after commit 2 with exit 0, matches the §5.1 expected report against the base report: same 27 names, same dispositions, definition sites in the owner modules, `anjir.py` references to moved names only as `views.`/`render.` attributes, test callers as §5.1 states, `patch_targets` equal to the base report's.
- **AC7** (R7) Read `anjir.py` `doctor` and `roster_text`: the three reads use `outbox.OUTBOX_TTL`, `views._is_default_name`, `views._seat_state`; `tests/test_cli.py` `TestDoctor` passes unchanged.
- **AC8** (R8) `git diff <F12 base>..HEAD -- anjirlib/api/` is empty, `anjirlib/api/ops_views.py` does not exist at HEAD, and `git diff <F12 base>..HEAD -- anjir.py` changes no line inside `main`.
- **AC9** (R9) Both suite commands of §8 report `Ran B+1` at commit 1 and `Ran B+4` at commit 2, each with `OK` (B from the pm gate record); `pyproject.toml` patch step; roadmap F12 row and the rows named in §11 carry the dispositions.

## 11. Out of scope and dispositions

- `doctor` data/text split and the `doctor_data` operation: owner FH1 (D5, pm answers rows 2026-09-30 and 2026-10-01). Roadmap FH1 row gains the note in the F12 release docs commit.
- Read operations `status`, `inbox`, `log`, `standup`: FA backlog row in `docs/roadmap.md` dated 2026-10-01, written by the pm (D7, pm answers row 2026-10-01). Input handed to that row: the `views` data functions of §6.2 as the data source; the revision 1.2 field list (drop offer `from_native_short`, attention-item `error`, undelivered-event `detail`; keep message bodies) with the §3 evidence; the revision 1.2 no-probe semantics and `ValueError` mapping (7ad3e41 §7, D8); the BA's note that a native-id test needs an offer sender with a chosen name, because `_auto_name` embeds the same 8-character prefix (`.devrun/f12/facts/ba-2.md` N1). Live-probe variants and any native-id field stay a principals/field decision of that row.
- Roadmap F12 row: gains "views/render split only; the foundation §6 F12 operations moved to the FA backlog row (2026-10-01)" in the F12 release docs commit. Whether the foundation spec §6 row F12 text is amended is the pm's record, not this spec's.
- `roster_text`, `whoami` text and the eleven facade compositions: owner F13 (D2, D6). Roadmap F13 row gains the note.
- `FACADE_RESOLVED_EXEMPTIONS` entry `project_id`: removed by the slice that moves its last bare-global reader (F13 for `status_text`/`standup_text`, FH1 for `doctor`).
- Terra fix-routing measurement (roadmap row F12, decision "Carry-over owners set by the user"): a process measurement by PX3 seat-run metrics during this slice, not a product requirement of this spec.
- Output redesign, new CLI flags, facade import pruning, `SIGALRM`/broad `except` changes (foundation §5 rule 6).

## 12. Traceability (manual)

| R | AC |
| --- | --- |
| R1 | AC1 |
| R2 | AC2 |
| R3 | AC3 |
| R4 | AC4 |
| R5 | AC5 |
| R6 | AC6 |
| R7 | AC7 |
| R8 | AC8 |
| R9 | AC9 |

## 13. Spec self-review

- Placeholder scan: no TBD/TODO; every function, field, operation, test name and count is stated. B is a defined value (§3, §8), not a placeholder; the §8 marker substrings are delegated to the plan by name, with the rule they must meet.
- Internal consistency (1.3): §1, §2, D3, D7, §7, R8, AC8 and §11 agree that F12 adds no operation; no `ops_views`, `served_roster_or_warn`, `served_team`, HTTP test or `ValueError` conversion remains in a requirement or criterion. §8, R9, AC5 and AC9 use B + 1 / B + 4 (1 + 3 = 4) and a patch version. D5, §11 and §14 agree on `doctor_data` (FH1, both pm rows). The diagram, D1, D4, R4 and AC4 agree on the clock (unchanged from 1.2). The header and §5.1 say the pm re-runs the base report before development and the plan states expectations against it.
- Scope: one plan, two product commits plus release; operations, `doctor` and CLI dispatch are excluded.
- Ambiguity: "byte-identical" is fixed to same database, clock and adapters and to the S1-S9 calls; "no behavior change" is fixed to unchanged CLI output and names plus no new public surface (§1, R3, R8, pm row 2026-10-01); the two clock reads of `status` are kept (D4).
- Traceability: every R has an AC (§12). Criteria use the PS format `- **AC<n>** (R<n>) ...` (`.devrun/f12/facts/ps-spec-rev1.2.md` §4.1) so `python3 scripts/traceability.py docs/specs/2026-09-30-anjir-f12-design.md` can check it once PS lands; not run here (script not on this tree; this seat runs no python3; assumption to verify by the pm gate). Manual check: R1-R9 each defined once; AC1-AC9 each defined once, each naming exactly one defined R; no R without an AC; no reference to R10 or AC10 remains.
- Ownership (1.1, unchanged since): all 27 report rows appear in §5.1; the report found no patch target of any of the 27 names, so D1, R4 and the §8 test constraint need no change. Removing the operations touches none of the 27 names.

## 14. Open questions

None open for this spec.

Answered since revision 1.2 (pm answers row 2026-10-01): (1) the plain-words approval does not cover the four read operations; they leave F12 (D7). (2) The `doctor_data` move to FH1 rests on the user's plain words, not only on the pm delegation (D5). The pm row states that the user is told both scope moves in the next report; that is the pm's action, not a spec condition.

Settled, not open: the `project_id`/`ADAPTERS` patch facts of §3 (fact 5) are outside the report's name list and stay grep-based; they concern names F12 does not move. No live test patches `anjir.OUTBOX_TTL`: its only facade references in tests are the frozen mutation strings fed to the F9 scanner (`tests/test_outbox.py:1589-1599`) and an identity assertion (`tests/test_outbox.py:1605`), so the R7 re-point to `outbox.OUTBOX_TTL` breaks no patch seam (`grep -rn OUTBOX_TTL tests anjir.py` in this worktree at af61aef).

## 15. Revision table

| Revision | Finding | Section changed | Evidence |
| --- | --- | --- | --- |
| 1.1 | Ownership input supplied by the pm (revision 1 was blocked on running `scripts/ownership.py`); reconciled §5 against it; one contradiction fixed: `whoami` also defined in `anjirlib/api/ops_roster.py:47`; `TestReplyState` bounds and moving callers made explicit; re-export form fixed to `from ... import` so the rerun report is checkable | header, §3, §5, §5.1 (new), R3, R6, AC4, AC6, §13, §14 | `.devrun/f12/facts/ownership.tsv` (tree 8bf2f3f, exit 0); `tests/test_protocol.py:1,225,327`; `anjirlib/api/ops_roster.py:47-53`; `anjir.py:343-344`; `scripts/ownership.py:47-72` |
| 1.2 | BA 1 (blocking): `doctor_data` deferred without a decision. Applied the pm answers row: D5 now cites it as the authority and lists the foundation, retro and roadmap assignments it overrides; §2 and §11 cite it; §14 "None for the user" replaced by open question 2 (BA's authority point, not answered by this seat) | D5, §2, §11, §14 | decisions row "F12 spec rev 1.1 BA (`blocking`) pm answers"; foundation `:109`, `:308`; `docs/intent/px.md` 22:46, 22:48 |
| 1.2 | BA 2 (blocking): excluded fields reach HTTP through event `detail`. Verified: `detail` holds `thread` and `detail_path` (and reply `text`); attention `error` holds adapter free text including `codex queue` stderr, content unbounded. Decided (the BA's question is a field choice under the 2026-09-27 JSON-fields delegation): operations drop offer `from_native_short`, attention `error` and event `detail`; events keep `kind`, `conv_id`. AC9 asserts it with a fixture carrying all four values, and asserts the CLI still prints them | §3, §4.1 table, D7, §7, §8 fixture, R9, AC9 | `anjirlib/core/db.py:97-99`; `anjirlib/core/outbox.py:162-163,172-173,216,227,235,242`; `anjirlib/core/send.py:130-144`; `anjirlib/core/protocol.py:128`; `anjirlib/core/adapters.py:242,251,253`; decisions rows F6 `sessions` fields (2026-09-28) |
| 1.2 | BA 3 (blocking): literal counts and line-exact report cannot pass after PS, PR1, PX3. Applied the pm answers row: counts B + 1 / B + 4 / B + 12 with B recorded by the pm gate; §5.1 line numbers marked as 8bf2f3f; AC6 compares with the base report; AC4 no longer names 8bf2f3f lines | header, §3, §5.1, §8, R6, R10, AC4, AC5, AC6, AC10 | decisions row "F12 spec rev 1.1 BA (`blocking`) pm answers" (finding 3); `.devrun/f12/facts/ps-spec-rev1.2.md` R18 (670 after PS) |
| 1.2 | BA 4: "no behavior change" vs four new operations. Applied the §1 rewording; the spec's reading is marked as an assumption and the approval question is open question 1 (user intent, not this seat's to decide); roadmap F12 row wording added to §11 | §1, §11, §13, §14 | foundation §5 rule 1, `:308`; decisions row "F10 and F11 each keep foundation §5 rule 1 step (b)"; `docs/intent/f12.md:5,9` |
| 1.2 | BA 5: message bodies over the read token. Decided, not open: bodies stay, because they are not in the F6 excluded classes and the CLI prints them to any local caller (the F10 `handoffs_list` criterion); the pm records the D7 list at release | D7, §11, §14 | `anjir.py:461,472,525,820`; decisions row F10 `handoffs_list` fields (2026-09-29); foundation `:193`, `:308`; 2026-09-27 JSON-fields delegation row |
| 1.2 | BA 6: clock ownership contradiction. Applied: diagram, D1, D4 and R4 now say the facade supplies standup's default `now` and views reads the clock at today's four points; AC4 checks the read sites | §3, §4.1, D1, D4, R4, AC4 | `anjir.py:457,624,632,752,804` |
| 1.2 | BA 7: "all flag combinations" not verifiable. Applied: S1-S9 snapshot calls in §8; R3 and AC3 name them and the existing fallback and empty-state tests (the BA's `tests/test_protocol.py:290` is inside `TestReplyState`, so AC3 names it in its new file) | §3, §8, R3, AC3 | `tests/test_verdicts.py:307-318`; `tests/test_db.py:113-119`; `tests/test_protocol.py:290`; `tests/test_roster.py:328-333`; `anjirlib/core/sessions.py:21-29` |
| 1.2 | BA 8: no-probe semantics for `standup` incomplete. Applied: member `alive` `?`, non-seat sessions only when active, `since` in the server's local zone | §7 | `anjir.py:68-85,699-708,667-672` |
| 1.2 | BA 9: AC5 manual check. Applied: the characterization test asserts one marker substring per coverage item; the plan lists the markers | §8, AC5 | — |
| 1.2 | BA 10: header copies rule text. Applied: header points to decisions rows and `docs/process.md` §2.12, and records the superpowers version, pinned path and copy as PS R2 requires | header | `.devrun/f12/facts/ps-spec-rev1.2.md` R2; decisions rows "Spec and plan writing uses superpowers", "Spec and plan review gaps closed in PR1" |
| 1.2 | BA 11: citation wording. Applied: row 139 cited as item 5 text; "design choices in the spec" cited as pm wording at `docs/intent/f12.md:11`. The BA's note on `docs/intent/f12.md:17` ("section below") concerns a pm file this seat does not write | §1 | `docs/intent/f12.md:11,17`; decisions row "Tabletop simulation of PR1 under the new process" item 5 |
| 1.2 | BA 12: `OUTBOX_TTL` not in §14. Applied after grep: no live test patches `anjir.OUTBOX_TTL` | §14 | `grep -rn OUTBOX_TTL tests anjir.py`: `tests/test_outbox.py:1589-1599,1605`; `anjir.py:944,946` |
| 1.2 | Author: acceptance criteria moved from a table to the PS list format so the PS traceability script can check the spec | §10, §13 | `.devrun/f12/facts/ps-spec-rev1.2.md` §4.1 |
| 1.3 | BA-2 N3 / open question 1, pm answer "no": the four read operations leave F12. Removed `ops_views`, the operation table and semantics, D7 field filter, D8 `ValueError` mapping, `served_roster_or_warn`/`served_team`, commit 3 and its eight tests, old R8/R9 and AC8/AC9, the HTTP and `delivery_state` facts that only served them. New D7 and R8/AC8: no operation, `anjirlib/api/` unchanged. §1 reads "no behavior change" as no new public surface, citing the row. D3 reworded to what F12 still needs (plain data, adapters as input). Version minor -> patch; counts end at B + 4; old R10/AC10 renumbered R9/AC9; D9 renumbered D8. The field list and operation design are handed to the FA backlog row (§11), not decided here | header, §1, §2, §3, §4.1, §4.2, §6.2, §7, §8, §9, §10, §11, §12, §13, §14 | decisions row "F12 spec rev 1.2 BA re-review pm answers" (2026-10-01); `docs/intent/f12.md` (22:46); `.devrun/f12/facts/ba-2.md` N3 |
| 1.3 | BA-2 N1 (AC9 native-id assertion vs `_auto_name`): moot, the assertion left with old AC9; recorded in §11 as input for the FA backlog row only through the 1.2 field list (the backlog row's test must give the offer sender a chosen name, `anjirlib/core/handoffs.py:26`) | none beyond the 1.3 removal | `.devrun/f12/facts/ba-2.md` N1; `anjirlib/core/handoffs.py:26` (cited by the BA, not re-read here) |
| 1.3 | BA-2 N2 (who re-runs the facts): applied the BA's wording: the pm re-runs the code facts and the ownership report before development; the plan states expectations against that base report | header, §3, §5.1 | row "Tabletop simulation ...", "Branches"; pm answers row 2026-09-30 (finding 3) |
| 1.3 | BA-2 N4 (D7 row only at release): moot per pm answer, D7 left with the operations; §11 no longer schedules a D7 decisions row | §11, §14 | decisions row 2026-10-01 (N4) |
| 1.3 | Open question 2 (authority of the `doctor_data` move): answered by the pm row 2026-10-01 (user plain words); D5 cites it; §14 has no open question | D5, §11, §14 | decisions row 2026-10-01; `docs/intent/f12.md` (22:46) |
