# PX7 — `anjir seat-run` guards specification

Status: draft for BA review
Revision: 5
Design note: `docs/intent/px7.md`
Intent: FA backlog rows 14, 17, and 18; the user's decided choices 1–4 and approved P1–P3 in the design note.
superpowers: 6.4.2; pinned path `~/.codex/plugins/cache/openai-curated-remote/superpowers/6.4.2/skills/`; copied text `.devrun/px7/facts/superpowers-6.4.2/`.
Version class: minor (new CLI options, a new accepted phase, changed `metrics` table, and a nullable persisted field; current version is 0.21.1 in `pyproject.toml:3`).

Rules: `docs/process.md` §2.1, §2.7, §2.9, §2.12, §2.13, §2.14.

## Outcome and invariants

`anjir seat-run` prevents three recorded-run mistakes before it starts a child: first-pass/QA model reuse, an unrecorded first pass before QA, and repeated Claude review use after the recorded verdict history says to stop.  It also removes the eleven launcher variables from every child environment and permits an auditable override with a written reason.

The guard is for an honest PM mistake, not a security boundary.  It compares the exact declared `--model` and seat strings and cannot detect another spelling, a wrong seat/phase, or a run bypassing the recorder. It also does not detect a detached copy with its own git history: `sessions.project_id` assigns that copy its own root-commit project id, so it matches no earlier project row. A row is immutable; a wrong or permanently open row is recorded as a correction in the retro, never edited. `db.tx` already begins an immediate transaction (`anjirlib/core/db.py:91-99`); PX7 must make the guard decision and insertion one such transaction, so two simultaneous starts cannot both pass rule 1.

Facts verified in this copy: five phases currently exist (`anjirlib/core/seat_runs.py:9`); input validation is slice, phase, seat, model (`:17-27`); the recorder currently validates, checks the log, creates it, resolves a project, then inserts (`anjirlib/core/seat_recorder.py:24-60`); project identity is a git root commit or `None` (`anjirlib/core/sessions.py:9-29`); and the current schema lacks an override field (`anjirlib/core/db.py:43-47`). The PM gate report is evidence, not a local rerun: 715 tests passed on python3 at commit `50ae432`; later commits were docs-only (`.devrun/px7/facts/gate-50ae43274caf-2.txt`).

## Ownership and boundaries

Implementation owns `anjirlib/core/seat_runs.py`, `seat_recorder.py`, `sessions.py` only as needed for project lookup, CLI parsing in `anjirlib/cli/main.py`, and the `seat_runs` migration in `anjirlib/core/db.py`.  The slice owns the tests named below and the specified process text. It does not add a roster key, alter a child log, clear an open row, validate actual provider identity, alter external launchers, add a Read hook, or enforce PM behaviour that bypasses `seat-run`.

The existing only production reader of the phase list/table report is `anjirlib/cli/main.py:623`; the other readers are the listed seat-run tests (verified with `rg` over `anjirlib`, `tests`, `scripts`, and `anjir.py`; command and output: `.devrun/px7/facts/spec-author-rev3-r8-checks.md`). The process-test fixture is allowed to initialize a git repository in `ProcBase`; `tests/support.py:270-274` supplies the temporary directory and database only and does not change. It must not require an external user repository.

## Requirements

- **R1** Add `first-pass` between `develop` and `code-review` to the one canonical phase list. A `qa` run is guarded against every earlier `first-pass` row of the same project and slice with the same exact model, regardless of seat. A `first-pass` run is guarded against every earlier `qa` or `develop` row of that project and slice with the same exact model. Failed and open rows count for this rule. `code-review` is deliberately not compared. A `qa` fix, QA setup, or Co-PM call on the first-pass model is therefore refused unless overridden. At the start of every `qa` run, guard it also when the same project and slice has no earlier `first-pass` row. An open `first-pass` counts for this existence test.

- **R2** A model whose identifier begins `claude-` is guarded only when its seat is not `co-pm`. Scope is same project, slice, phase, and seat, over earlier rows on any `claude-` model ordered by `(started_at, id)`. Fire `claude-after-ok` when the latest such row has verdict `ok`. Fire `claude-two-blocks` when at least two `blocking` or `blocked` rows occur since the latest `ok`; if there is no earlier `ok`, count all prior blocking Claude rows. `ok` resets this count; `error`, `none`, and an open row neither count nor reset it; an error/none/open latest row does not fire `claude-after-ok`. Two or more blocks remain guarded after an overridden blocked round. This is a verdict-history rule, not a count limit, and P3 changes process text only, not this calculation.

- **R3** Resolve a run's project as `sessions.project_id(cwd)`; if absent, use `sessions.project_id(dirname(abs(log)))`. If both are absent, fire `no-project`. The absence cases include outside a repository, no root commit, unavailable `git`, and a `git` call that exceeds its existing 10-second timeout. When `no-project` fires, with or without `--override`, evaluate every other applicable guard against the same slice's `project_id IS NULL` rows; the refusal or overridden lines list every fired rule in the fixed order. Without an override this refuses. With one, it starts and stores `NULL` and the exact prefix `no-project[,<rule>...]: <REASON>` for all fired rules. The existing-log check remains before guard evaluation. After project resolution, read candidates, calculate all guards, and insert the open row in one immediate transaction. A guard refusal removes the just-created log and leaves no row or child. A database error remains `anjir: seat-run: database: <error>` on stderr, exit 2.

- **R4** For every started child, remove exactly these eleven variables from the environment inherited by `subprocess.Popen`: `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, `ANTHROPIC_BASE_URL`, `ANTHROPIC_DEFAULT_HAIKU_MODEL`, `ANTHROPIC_DEFAULT_OPUS_MODEL`, `ANTHROPIC_DEFAULT_SONNET_MODEL`, `ANTHROPIC_MODEL`, `CLAUDE_CODE_SUBAGENT_MODEL`, `CLAUDE_CODE_MAX_CONTEXT_TOKENS`, `DISABLE_AUTO_COMPACT`, and `ANJIR_CLAUDE_COMMAND`. Remove them regardless of PM model or harness, and remove no other variable. The identity variables `CLAUDE_CODE_MESSAGING_SOCKET`, `CLAUDE_CODE_SESSION_ID`, `TMUX`, and `TMUX_PANE` remain untouched.

  Add repeatable `--env NAME=VALUE` before `--`. Split at the first `=`; a value may be empty and contain later `=`. `NAME` must be one of those eleven exact names and may occur once. Process existing validation in order (slice, phase, seat, model, command, log directory), then `--env` in command-line order, then `--override`; the first input error prints exactly one `anjir: seat-run: <text>` on stderr, exits 2, and creates no log. Missing `=`, empty name, or a name not matching `[A-Za-z_][A-Za-z0-9_]*` prints exactly `--env needs NAME=VALUE`; a valid-form name outside the eleven prints exactly `--env name not allowed: <NAME>`; a duplicate prints exactly `--env name given twice: <NAME>`. No value may appear in a tool message, row, or start line. Valid values are set only in the child environment after removal. A valid run with one or more names prints on stdout exactly `seat-run <id> start slice=<slice> phase=<phase> seat=<seat> model=<model> env=<NAME>[,<NAME>...] log=<path>`; names retain command-line order. A run without `--env` retains the existing start line exactly.

- **R5** Add `--override REASON` and `--override=REASON`, with argparse's existing last-occurrence behaviour. The reason is untrimmed, one line, 1–200 Unicode code points, and contains at least one non-whitespace code point. Invalid input prints exactly `anjir: seat-run: --override needs a one-line reason of at most 200 characters` on stderr and exits 2; a reason beginning `-` requires `=` form. If no rule fires, start normally, store no override, and print exactly `anjir: seat-run: --override not needed: no rule fired` on stderr.

  Rules have these fixed names and evaluation/message order: `no-project`, `model-separation`, `no-first-pass`, `claude-after-ok`, `claude-two-blocks`. Evaluate all applicable rules; `claude-after-ok` and `claude-two-blocks` exclude each other, as do `model-separation` and `no-first-pass` on a `qa` run. Without a valid override, print one stderr line per fired rule, then exactly `anjir: seat-run: not started; --override REASON starts it`, and exit 2. Each rule line is exactly `anjir: seat-run: refused: <rule>: <explanation>`. With an override, start and print the same rule lines on stderr with `overridden:` instead of `refused:`, without the final line. Store an override only when at least one rule fires, as `<rule>[,<rule>...]: <REASON>` using the above order, each rule once, comma/no spaces, colon/one space, and the reason unchanged.

  The literal explanations are:

  | Rule | Literal explanation |
  | --- | --- |
  | `no-project` | `git gives no root commit for the working directory or the log directory` |
  | `model-separation` | `model <model> also ran <phase> (<id>)`; for first-pass conflicting with both: `model <model> also ran develop (<id>), qa (<id>)` |
  | `no-first-pass` | `slice <slice> has no first-pass run` |
  | `claude-after-ok` | `seat <seat> has an ok of a Claude run in phase <phase> (<id>); the next run of this seat in this phase runs on a model that is not Claude` |
  | `claude-two-blocks` | `seat <seat> has two blocking Claude runs in phase <phase> since its last ok (<id>, <id>)` |

  For `model-separation`, select the oldest conflicting row per phase by `(started_at, id)`; for `claude-after-ok`, name the triggering `ok`; for `claude-two-blocks`, name the two latest blocking rows since the last `ok`, older first. No explanation is stored.

- **R6** Add nullable `override_reason` to `seat_runs`, via `SCHEMA` and `MIGRATIONS`, so writable old databases acquire it and historical rows read as null. A read-only old database without this column must still support `anjir metrics <slice>`: treat the missing field as empty, following the existing `_col` compatibility pattern (`anjirlib/core/db.py:107-109`). The first two `anjir metrics` tables keep their columns unchanged; its `Runs` table gains final column `Override` after `Verdict line`, with eleven header/separator cells. Render the stored text in full, escaping `|` as `\|`, and render null as empty. It must not apply the existing 80-character verdict-line truncation to Override. The phase table gains one zero-run `first-pass` row; phase order is `spec`, `plan`, `develop`, `first-pass`, `code-review`, `qa`.

- **R7** Preserve every non-refused run's child exit status, end line, signal forwarding, log contents, row completion, and existing start line when no `--env` is supplied. The child log is out of the no-secret-value guarantee: this tool neither filters it nor promises anything about it. A child launcher may set its own endpoint after `seat-run` has stripped the inherited variables. Rows remain immutable and an indefinitely open row has no clearing path: it counts under R1, and under R2 only has the stated non-count/non-reset/latest behaviour.

- **R8** `docs/process.md` is updated in the nine sections §2.5, §2.6, §2.11, §2.14, §2.15, §2.17, §2.18, §2.19 and §2.21, so that each section states what the quoted text of the design note below states for it.

  Design note, decided choice 9 (`docs/intent/px7.md:101`):

  > 9. **Records.** `docs/process.md`: §2.18 gains the phase `first-pass`, the rules in plain words and "first pass = `first-pass` Active min" in the retro derivation; §2.15(4) and §2.17 point to rule 1 and say which part the tool does not check; §2.14 carries the outcome of P3; §2.5 row 4 and §2.17 say that the seat stays and the model changes; §2.17 says that a re-review after a Claude `OK` runs on another model and that a third Claude round after two blocks needs an override naming the §2.2 design review; §2.19 limits the `claude -p` launch sentence to BA runs on a Claude model; §2.11 and §2.21 say that the tool removes the variables (the §2.21 command stays valid) and carry the outcome of proposals P1 and P2.

  Design note, decided choice 9, added in revision 3 (`docs/intent/px7.md:102`):

  > Added in revision 3. §2.21: the command keeps all fifteen `-u` names; the text says that the first eleven are now removed by the tool as well and that the last four (identity: `CLAUDE_CODE_MESSAGING_SOCKET`, `CLAUDE_CODE_SESSION_ID`, `TMUX`, `TMUX_PANE`) are not, so they stay required; in the "Not covered" list the clause "and `anjir seat-run` does not clear the variables itself (FA backlog row 18)" (`docs/process.md:264`) is removed, the rest of that bullet stays. §2.18: the command form gains `[--override REASON]` and `[--env NAME=VALUE]...`; the section holds rule `no-project` in plain words and the sentence that a run started outside a repository gives `--log` as an absolute path under the worktree's `.devrun/<slice>/`. §2.6: one pointer to that sentence where it describes the detached copy of a reviewer, QA or dry-run seat (`docs/process.md:52-54`). `docs/roadmap.md`: the PX7 slice row and backlog row 14 carry the rule of choice 3 (corrected by the pm in the commit of revision 3, not left to the spec).

  Design note, decided choice 9, added in revision 4 (`docs/intent/px7.md:103`):

  > Added in revision 4. §2.21, the paragraph on the phase of a call (`docs/process.md:256`): a Co-PM call recorded in phase `qa` (a merge retro or a milestone challenge, triggers 5 and 6, and a call on a QA dispute) is a `qa`-phase run like any other for rule 1 and for P2, so it is refused when its model ran the slice's first pass or when the slice has no `first-pass` row yet, and `--override` is the way on; P1 takes the seat `co-pm` out of rule 3 only. §2.18, the command form: the start line of a run with `--env` carries the `env=` field of choice 2.

  Design note, Outcome paragraph of the proposals (`docs/intent/px7.md:107`):

  > Outcome: the user approved all three as the pm recommended (dated section at the end of this file). They are decided and the spec author writes them as such: rule 3 does not apply to a run whose seat key is `co-pm` (P1); a `qa`-phase run is refused when the slice has no earlier `first-pass` row, rule name `no-first-pass` (P2); "the same reviewer" of §2.14 is the same seat and the same model (P3). P3 is written into the process text only (§2.14, §2.17, choice 9) and adds no behaviour to the tool: rule 3 keeps the scope of choice 3, per seat over all rows on a `claude-` model, and is not narrowed to one model. The text of the three proposals below is kept as it was put to the user; it is history, and this Outcome paragraph with the decided choices is the operative text. One reading note, added in revision 3: in the P3 bullet "another model" means a model that is not Claude; an `ok` of another Claude model in the same seat does reset rule 3 (b), as choice 3 says.

  (a) The quoted text states the content of each section, not its wording. This specification composes no sentence for `docs/process.md`; the developer writes the sentences during development.

  (b) The codes in the quoted text have this key: rule 1 is `model-separation` (R1); rule 3 is `claude-after-ok` and `claude-two-blocks` (R2); choice 2 is R4; choice 3 is R2; P1 is the `co-pm` exemption of R2; P2 is `no-first-pass` (R1); and "another model" after a Claude `OK` is a model that is not Claude.

  (c) The process text uses plain words: no R, AC or P code of this slice, no "rule 1", "rule 2", "rule 3" and no "choice" number. It names a rule by its rule name of R5 (`no-project`, `model-separation`, `no-first-pass`, `claude-after-ok`, `claude-two-blocks`) or describes it.

  (d) Where the quoted text and R1 to R7 of this specification differ on what the tool does, R1 to R7 hold.

  (e) Two points that the quoted text does not carry are required as content: in §2.19 the launch sentence limited to BA runs on a Claude model replaces the existing launch sentence and does not stand beside it; in §2.14 the meaning of "the same reviewer" as the same seat and the same model is stated for clearing a block only, and §2.12 is not changed.

  (f) Two further points that the quoted text does not carry are required as content: §2.18 says that a `qa` fix run, a QA setup run or a Co-PM run on the first-pass model starts only with `--override`; §2.15(4) and §2.17 say that the comparison with the code-review model stays the PM's duty.

  (g) The 21 section headings of `docs/process.md` (`### 2.1` to `### 2.21`) stay as they are.

## Acceptance criteria

- **AC1** (R1) `tests/test_seat_runs.py` adds pure guard cases for `qa` versus first-pass, first-pass versus both develop and qa, oldest-id selection, failed/open rows, permitted code-review reuse, P2 missing/present/open first pass, and the `qa` fix/Co-PM consequence; it also changes `PureTest.test_s02_validate` to accept `first-pass` and list it in invalid-phase output.

- **AC2** (R2) `tests/test_seat_runs.py` adds rule-history cases: latest `ok`, latest error/none/open, blocks reset by `ok`, at least two blocks after an `ok`, at least two blocks with no earlier `ok`, third overridden block, different phase/project/seat, any `claude-` model, and `co-pm` exemption.

- **AC3** (R3) `tests/test_seat_runs_process.py` changes `ProcBase` to initialize its temporary directory as a git repository with one empty commit and explicit user name/e-mail; `tests/support.py` does not change. `ProcBase.test_s09_success_row_and_lines` changes its project assertion to cwd project else fixture-log-directory project. `ProcBase.test_s13_args_stdin_passthrough` keeps relative-log assertion but expects the fixture project id. Add a case whose cwd and log path are both in a second non-git temporary directory and assert `no-project`, exit 2, no row, no log. Add a refusal case where `no-project` and one other applicable guard fire and assert both refusal lines in fixed order. Add an overridden no-project case that starts its child, stores a null project id, and stores the exact prefix `no-project[,<rule>...]: <REASON>`. Add process coverage that one refusal removes its created log, starts no child, and inserts no row. For the transaction case, first insert a `first-pass` row on a model other than M; then start a `first-pass` and a `qa` on model M concurrently. Assert exactly one refusal with `model-separation`, one new row, and one new child log.

- **AC4** (R4) `tests/test_seat_runs_process.py` adds child-environment tests proving all eleven variables absent, the four identity variables retained, selected repeatable `--env` values reach the child, and values occur in neither stderr, stdout start line, nor row. Assert the exact with-env start line and unchanged without-env line. Add exact input-error cases for malformed/no-equals/empty/invalid-form/outside-list/duplicate names, command-order first failure, and no log/row.

- **AC5** (R5) Process and pure tests cover each exact refusal/override line, stderr stream, exit 2, order of multi-rule messages, no child/log/row when refused, and an overridden run's child start plus exact stored prefix. Cover no-rule override notice on stderr and null storage; invalid blank/newline/over-200 reasons; `=` form for a leading hyphen; and last override wins.

- **AC6** (R6) `SchemaTest.test_s16_connect_adds_table`, `RowTest.test_s04_start_then_finish`, and `add_run` in `tests/test_seat_runs.py` change for nullable `override_reason`. `ReportTest.test_s05_report_text`, `test_s07_cell_rules`, `test_s08_only_open_runs`, and `test_s15_metrics_command` change for `first-pass` and 11-column Runs rendering. Add a readonly pre-column database test showing metrics succeeds with empty Override; assert full pipe-escaped override text is not truncated.

- **AC7** (R7) Existing `test_s09_success_row_and_lines`, `test_s10_verdicts_and_exit_codes`, `test_s11_spawn_errors`, and `test_s14_signal_forwarding` remain and pass unchanged except the project-id assertion named in AC3; their existing assertions prove status, logs, end rows, spawn error, and signal behaviour remain intact.

- **AC8** (R8) The code-review seat compares each of the nine sections of the changed `docs/process.md` with the quoted text of R8, with R1 to R7 where the quoted text differs from them, and with every lettered content point of R8 (a) through (g); its report carries one line per section: the section, and `matches` or the difference.

  `rg -n 'rule [123]\b|\bP[123]\b|choice [0-9]' docs/process.md` exits 1 on the changed file (it exits 1 on the unchanged file).

  `rg -nF 'does not clear the variables itself' docs/process.md` exits 1 on the changed file (it exits 0 on the unchanged file).

  `grep -c '^### 2\.' docs/process.md` prints 21 on the changed file, and the list of those heading lines is the same as on the unchanged file.

  `python3 scripts/traceability.py docs/specs/2026-10-04-anjir-px7-design.md` exits 0.

## Open questions

- How does §2.12's instruction to return an artifact changed after an `OK` to "the same reviewer" apply beside `claude-after-ok`, which sends a re-review to a non-Claude model? The note decides neither reading; this slice changes no §2.12 text.

The environment compatibility of current kenari/GLM/DeepSeek/Codex/opencode launchers with stripped variables is unverified evidence, not an open product decision; R7 preserves a launcher that sets its own values after child start.

## Change log

| Revision | Finding | Section changed | Evidence |
| --- | --- | --- | --- |
| 1 | Initial PX7 normative specification from design-note revision 4 plus all accepted review-4 answers. | All | `docs/intent/px7.md`; `.devrun/px7/facts/design-review-4.md`; `.devrun/px7/facts/design-review-4-answers.md` |
| 2 | 1 blocking: evaluate all guards on `project_id IS NULL` rows whenever `no-project` fires; name all refusals and the overridden stored prefix. | R3; AC3 | `.devrun/px7/facts/spec-ba-round-1.md`; `.devrun/px7/facts/spec-ba-round-1-answers.md`; `docs/intent/px7.md:64,95` |
| 2 | 2 minor: make every R8 check section-scoped and conjunctive, so it fails on unchanged process text and requires every stated sentence. | R8 | `.devrun/px7/facts/spec-author-rev2-checks.md`; `.devrun/px7/facts/spec-ba-round-1-answers.md` |
| 2 | 3 minor: express R8 process changes in plain words, without PX7 requirement or proposal codes. | R8 | `.devrun/px7/facts/spec-ba-round-1.md`; `docs/intent/px7.md:362` |
| 2 | 4 minor: retain unchanged metrics-table columns and add one zero-run `first-pass` phase row. | R6 | `.devrun/px7/facts/spec-ba-round-1.md`; `docs/intent/px7.md:83` |
| 2 | 5 minor: order Claude history by `(started_at, id)`. | R2 | `.devrun/px7/facts/spec-ba-round-1.md`; `anjirlib/core/seat_runs.py:90-93` |
| 2 | 6 minor: state the detached-copy-with-own-history project-id limit. | Outcome and invariants | `.devrun/px7/facts/spec-ba-round-1-answers.md`; `anjirlib/core/sessions.py:21-29` |
| 2 | 7 minor: state the two concurrent starts and their exact one-refusal/one-row/one-log outcome. | AC3 | `.devrun/px7/facts/spec-ba-round-1.md`; `.devrun/px7/facts/spec-ba-round-1-answers.md` |
| 2 | 8 minor: establish that `ProcBase`, not `tests/support.py`, changes the fixture. | Ownership and boundaries; AC3 | `tests/support.py:270-274`; `tests/test_seat_runs_process.py:13-33` |
| 2 | 9 minor: name the pinned path and store/cite command output and traceability exit code. | Header; Ownership and boundaries | `docs/process.md:86,107-111`; `.devrun/px7/facts/spec-author-rev2-checks.md` |
| 3 | Round 2 finding 1 (blocking): replace the reversed Co-PM rule with the note's literal, limited exception. | R8 §2.21 | `.devrun/px7/facts/spec-ba-round-2.md`; `docs/intent/px7.md:103,107,109` |
| 3 | Round 2 finding 2 (minor): quote the removable clause literally and make its negative check fail on the unchanged process text. | R8 §2.21 | `.devrun/px7/facts/spec-ba-round-2.md`; `docs/intent/px7.md:102` |
| 3 | Round 2 finding 3 (minor): make the concurrency scenario exercise the transaction. | AC3 | `.devrun/px7/facts/spec-ba-round-2.md`; `.devrun/px7/facts/spec-ba-round-2-answers.md` |
| 3 | Round 2 finding 4 (minor): give every checked string as note-form required text and keep runnable checks outside the table. | R8 | `.devrun/px7/facts/spec-ba-round-2.md`; `.devrun/px7/facts/spec-author-rev3-r8-checks.md` |
| 3 | Round 2 finding 5 (minor): record both required superpowers paths and the reader-search command/output. | Header; Ownership and boundaries | `docs/process.md:86,107-111`; `.devrun/px7/facts/spec-author-rev3-r8-checks.md` |
| 3 | Round 2 finding 6 (minor): retain the design-review reason in §2.17 and replace, rather than coexist with, the §2.19 launch sentence. | R8 §2.17; R8 §2.19 | `.devrun/px7/facts/spec-ba-round-2.md`; `docs/intent/px7.md:93,101` |
| 3 | Round 2 finding 7 (minor): scope the same-seat-and-model text to clearing a block and record the unresolved §2.12 interaction. | R8 §2.14; Open questions | `.devrun/px7/facts/spec-ba-round-2-answers.md`; `docs/intent/px7.md:107` |
| 3 | Round 1 finding 2: changed through the R8 replacement; every check is section-scoped, conjunctive, runnable, and baseline-failing. | R8 | `.devrun/px7/facts/spec-ba-round-2.md`; `.devrun/px7/facts/spec-author-rev3-r8-checks.md` |
| 3 | Round 1 finding 3: changed through the R8 replacement; required process text has no R, AC, or P code. | R8 | `.devrun/px7/facts/spec-ba-round-2.md`; `docs/intent/px7.md:101-103` |
| 3 | Round 1 finding 7: changed through the transaction-exercising concurrency case. | AC3 | `.devrun/px7/facts/spec-ba-round-2.md`; `.devrun/px7/facts/spec-ba-round-2-answers.md` |
| 3 | Round 1 finding 9: changed through the complete pinned-path header and recorded reader search. | Header; Ownership and boundaries | `.devrun/px7/facts/spec-ba-round-2.md`; `.devrun/px7/facts/spec-author-rev3-r8-checks.md` |
| 4 | the pm's decision on the form of R8 (2026-10-07): R8 carries the design note's text as one quoted block and composes no process sentence; the per-section string checks are withdrawn | R8 and AC8 | `.devrun/px7/facts/r8-form-decision.md` and `.devrun/px7/facts/spec-author-rev4-checks.md` |
| 5 | Round 3 finding 1 (minor): add the two choice-1 process-content points outside the quoted block. | R8(f) | `.devrun/px7/facts/spec-ba-round-3.md`; `.devrun/px7/facts/spec-ba-round-3-answers.md` |
| 5 | Round 3 finding 2 (minor): give the quoted codes their verified key. | R8(b) | `.devrun/px7/facts/spec-ba-round-3.md`; `.devrun/px7/facts/spec-ba-round-3-answers.md`; `docs/intent/px7.md:58` |
| 5 | Round 3 finding 3 (minor): make AC8 check the no-code rule and R1–R7 precedence. | AC8 | `.devrun/px7/facts/spec-ba-round-3.md`; `.devrun/px7/facts/spec-ba-round-3-answers.md` |
| 5 | Round 3 finding 4 (minor): letter R8's own statements and cite the letters from AC8. | R8(a)–(g); AC8 | `.devrun/px7/facts/spec-ba-round-3.md`; `.devrun/px7/facts/spec-ba-round-3-answers.md` |
| 5 | Round 3 finding 5 (minor): separate the last quotation from R8's own text. | R8 | `.devrun/px7/facts/spec-ba-round-3.md`; `.devrun/px7/facts/spec-ba-round-3-answers.md` |
