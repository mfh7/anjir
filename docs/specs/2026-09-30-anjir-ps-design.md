# PS — spec and plan process

Status: proposed
Revision: 1.2
Design note: `docs/intent/ps.md` (user-approved 2026-09-30 22:38 WIB; it is the user review gate for this spec).
Intent: `docs/intent/px.md` "User words on the roadmap proposal after PX2" and "User words on spec and plan writing".
Decisions: `docs/decisions.md` rows "mutmut pilot result", "Review order with mutmut", "Spec and plan writing uses
superpowers", "superpowers install result", "Spec and plan review gaps closed in PR1", "New slice PS (spec and plan
process) before PR1", "Tabletop simulation of PR1 under the new process", "PS spec OQ1 (routing fallbacks) answered
by the pm", "PS spec rev 1 BA (`blocking`, 3 blocking, 11 non-blocking) pm answers", "PS spec rev 1.1 BA re-review
(findings 1-14 resolved; N1 blocking, N2-N6 non-blocking) pm answers". Where they differ, the later row wins.
Method: superpowers v6.4.2 `brainstorming` "After the Design", with the anjir exceptions in those rows (path
`docs/specs/`, headless, no user review gate, no commit).
superpowers: 6.4.2, skill text from `~/.codex/plugins/cache/openai-curated-remote/superpowers/6.4.2/skills/`, read
through the PM copy `.devrun/ps/facts/superpowers-6.4.2/`
Version class: patch, 0.18.1.
Fact record: `.devrun/ps/facts/spec-author-facts.md` (facts F1-F20 below cite it); baseline
`.devrun/ps/facts/baseline-suite.txt` (9b85e6c, `Ran 647 tests`, `OK`); spike A1
`.devrun/ps/facts/spike-a1-clone.txt` (F21); spike A2 `.devrun/ps/facts/spike-a2-mutmut-scripts.txt` (F22); N1
static facts `.devrun/ps/facts/n1-static-evidence.txt` (F23); N1 probe `.devrun/ps/facts/n1-probe.sh`, output
`.devrun/ps/facts/n1-probe.txt` (not yet run, §4.3 A3).

## 1. Outcome and invariants

PS writes the spec and plan process into `docs/process.md` once, adapts the templates and roster profiles to point
at it, and ships two small tools: a requirement traceability check and one PM gate command. Every later slice,
starting with PR1, is written under these rules. The user's use of anjir does not change.

Invariants:

1. No product behavior change: `anjir.py`, `anjirlib/`, `hooks/` and `tests/support.py` have zero diff.
2. Each rule text exists once, in `docs/process.md`. Templates, roster profiles and briefs carry section pointers
   (`Rules: docs/process.md §…`) and placeholders only (process.md §2.6; PX1 pointer decisions).
3. `scripts/containment.sh` stays byte-identical (F9: `tests/test_containment.py:86-90` pins it to the PX2 spec
   block). `scripts/release.sh`, `scripts/ownership.py` and `scripts/verify_frozen_items.py` have zero diff.
4. The frozen scanner functions and inventories stay unchanged: `python3 scripts/verify_frozen_items.py` prints `OK`.
5. Both new tools fail closed: missing, unreadable or empty input exits 2, never 0.
6. In every routing-table row the model that writes an artifact never reviews it.
7. Nothing is deleted: no rule, file, seat or section is removed. Changed text is reworded or extended in place.

## 2. Ownership and boundaries

PS owns: `docs/process.md` (§2.3 rewrite, new §2.12-§2.17), `docs/templates/design-note.md` (new),
`docs/templates/spec.md`, `docs/templates/plan.md`, `docs/templates/seat-brief.md`, `roster.example.toml`,
`tests/test_roster.py` (seat-set assertion and the name of its test method only), `scripts/traceability.py`,
`scripts/__init__.py` (new, empty; makes `scripts` a package for in-process imports, row "PS spec rev 1.1 BA
re-review" N1), `tests/test_traceability.py` and `tests/test_traceability_cli.py` (new),
`scripts/gate.sh` and `tests/test_gate.py` (new), `.gitignore`, the release records written by `scripts/release.sh`
(`pyproject.toml`, `uv.lock`, `CHANGELOG.md`, `docs/roadmap.md` PS row), and the PS retro and roadmap docs commit.

PS does not own: the live roster `~/.anjir/roster.toml`, superpowers installs and harness configs (done, row
"superpowers install result"), the PR1 carry-over of 43 mutmut survivors, `anjir refresh`, the PM fitness test, and
the list of specs written ahead (roadmap). The `fh-intent` records are already on the `ps` branch (F20: c9e3534), so
the PS roadmap row's "first commit brings fh-intent" is satisfied by that merge.

No §2.9 ownership report applies: PS moves no public name.

## 3. Requirements

### 3.1 `docs/process.md`

- **R1** §2.3 becomes "Mutation evidence and risk-targeted dry run" and splits by code kind. (a) A changed Python
  module gets mutmut evidence: the developer runs `uvx --python 3.12 --with pytest mutmut==3.8.0 run` in a scratch
  copy under `.devrun/<slice>/mutmut/`, with the `[tool.mutmut]` lines from the brief (`paths_to_mutate` = the
  module, `tests_dir` = its in-process test file), and kills or justifies every survivor before review; a module
  checked by mutmut is imported by its test as a package module (for `scripts/`, `from scripts import <name>` with
  `scripts/__init__.py`), never loaded by file path (F22); the code-review seat judges each justification; the run's result is stored under `.devrun/<slice>/facts/` (rows
  "mutmut pilot result", "Review order with mutmut", tabletop item 4).
  (b) Shell scripts and code that spawns subprocesses, drives tmux, or packages or releases keep the plan author's
  manual mutation table; the existing §2.3 text stays as the rule for (b). The plan author classifies each changed
  module as (a) or (b) in the plan; the criterion is whether the test file named as `tests_dir` runs the module
  in-process only, without spawning a subprocess, committing Git fixtures, driving tmux, packaging or releasing
  (row "mutmut pilot result": such tests break the stats step inside `mutants/`). (c) The risk-targeted dry run applies to
  tasks that change behavior; the author's own fact and baseline runs do not replace it (tabletop item 1).
  (d) A plan written ahead of its development gets its code facts re-run and one dry run against current code
  before its first task (tabletop "Branches").
- **R2** New §2.12 "Spec and plan authoring" states: spec and plan seats follow the superpowers v6.4.2
  `brainstorming` spec rules and `writing-plans` as the skill text read from the pinned path
  `~/.codex/plugins/cache/openai-curated-remote/superpowers/6.4.2/skills/`, whatever plugin version the seat's
  harness loads; at slice start the PM copies the `brainstorming/` and `writing-plans/` texts from that path to
  `<root>/.devrun/<slice>/facts/superpowers-6.4.2/`, and the brief names that copy, so no brief carries a path
  outside the worktree (§2.6 containment); the spec and plan headers record the version, the pinned path and the
  copy; plugin updates are an accepted risk. The BA checks the spec against the design note. anjir exceptions: paths `docs/specs/` and `docs/plans/`; headless seats never
  ask (unresolved points go to Open questions, a blocker ends in `blocked: <reason>`); seats make no git writes and
  the PM commits every spec and plan revision before review; brainstorming stays a PM session with the user and
  ends in a design note in `docs/intent/<slice>.md` whose first section is a plain-words explanation without
  internal codes, approved together with the start signal (no extra approval step); open unknowns get a PM spike
  before the spec; every roadmap slice takes the full spec and plan path; the design-note approval plus the BA `OK`
  replace the superpowers user review gate; the superpowers spec-document-reviewer subagent is not dispatched; the
  brief names the execution method (developer seat per §2.4, not subagent-driven-development or executing-plans);
  plan Global Constraints copy only spec values verbatim; each Review Focus line becomes a test or mutation row;
  a task's last step is "stop; the pm commits"; a scope change during development becomes a new sub-slice, not a
  spec amendment; one branch and one PR per slice, spec and plan commits on the slice branch; each slice names its
  intent file. Sources: rows "Spec and plan writing uses superpowers", "Spec and plan review gaps closed in PR1"
  items 3-4 and the superpowers conflicts, tabletop items 2, 5, 6, 9 and "Branches", "PS spec rev 1 BA pm answers"
  (B1), "PS spec rev 1.1 BA re-review" (N2); design note items 1, 2, 9.
- **R3** New §2.13 "Author self-check" states: code facts in a spec or plan come from a command output
  (`scripts/ownership.py` or `rg`/`grep` with line numbers, or a named file:line read), each cited with its
  command or file:line; the outputs are stored under `.devrun/<slice>/facts/`; reviewers verify citations and
  recompute only on doubt. The author runs its fact commands and the baseline suite in its own worktree before
  handoff and records exit codes; an author whose seat cannot run the suite (Codex sandbox) runs its fact commands
  only and receives the suite result from the PM gate (§2.16) under `.devrun/<slice>/facts/`. Requirement IDs and traceability: the formats of §4.1 below; the spec author runs
  `python3 scripts/traceability.py SPEC` and the plan author `python3 scripts/traceability.py SPEC PLAN`, both
  exit 0 before handoff. A reviewer's required change is a hypothesis: the author verifies it with command
  evidence before applying it, and the revision table (columns revision, finding, section changed, evidence)
  records it, including each refuted change with its evidence. Re-review of a revision is targeted: the reviewer
  checks the sections the revision table names and the findings it lists. Sources: design note items 2-4; row
  "Spec and plan review gaps closed in PR1" items 1, 2, 5 as amended by tabletop items 1-2; row "Spec and plan
  writing uses superpowers" (revision table with targeted re-review).
- **R4** New §2.14 "Reviewer calibration and refuted findings" states: a reviewer blocks only for a problem that
  would lead to wrong implementation; every other point is a non-blocking recommendation. When the author refutes
  a required change with evidence, the author sends the evidence to the same reviewer; a block that the same
  reviewer keeps goes to the user. A block clears only with the same reviewer's `OK`; the §2.2 cap applies.
  Dated exception: under the user's delegation of 2026-09-30 22:46 WIB, spec and plan disputes of the eight slices
  PR1, PX3, F12, F13, FH1, MV, SO and FH2 are settled by the PM's design review and recorded, not sent to the user
  (row "PS spec rev 1 BA pm answers", item 4). Sources: design note items 5-6; tabletop item 8; row "Review order
  with mutmut"; `docs/intent/px.md` 22:46 entry.
- **R5** New §2.15 "Code review order" states the order: developer code and tests; developer mutmut per §2.3(a);
  the slice PR is open as a draft; after all tasks are committed and mutmut is clean, the PM triggers one Copilot
  review per PR by hand; the
  code-review seat reviews logic against the spec and receives the mutmut result; after every fix mutmut runs again
  on the changed Python modules before the next review round; QA; merge by the user. Copilot comments are input to
  the PM and the code-review seat, not verdicts: only the PM or the code-review seat turns one into a blocking
  finding, and only such findings count toward the §2.2 cap; a rejected code-review block goes to the user.
  Sources: row "Review order with mutmut"; tabletop item 11; design note item 7; `docs/intent/px.md` 21:32 entry
  (the slice PR opens earlier as a draft).
- **R6** New §2.16 "PM gate command" states when the PM runs `sh scripts/gate.sh SLICE SCRATCH REF EXPECTED_TESTS
  [OVERRIDE]` (§4.2): after storing the spec author's brief and touching `.devrun/<slice>/run-start`, and before
  starting that run, only when the spec author's seat cannot run the suite (baseline; containment needs a stored
  brief and the `run-start` stamp, and the author reads the report from `.devrun/<slice>/facts/`), after each spec or plan revision commit written by a seat that cannot run the
  suite (Codex sandbox), after the last task commit before the Copilot trigger, after every review or QA fix commit,
  and before asking the user to merge. The gate result is suite evidence for §2.5 records. The §2.4 host gate before
  each task commit and the §2.6 containment runs stay. §2.6 override path: on containment exit 1 the gate stops and
  lists the offending paths; the PM reruns the gate without OVERRIDE until two consecutive runs list the same
  paths, records each listed path and its owner in a file under `.devrun/<slice>/facts/`, then reruns the gate
  with that file name as OVERRIDE, and the gate report states the override. Override lines are exact paths, never
  prefixes. Sources: tabletop "suite runs for Codex authors" and "mechanical pm steps fold into one gate command";
  row "PS spec rev 1 BA pm answers" (B2); row "PS spec rev 1.1 BA re-review" (N3, N6).
- **R7** New §2.17 "Seat routing" holds one table with columns period, seat, primary model, fallback model, for the
  three periods of the tabletop row:
  until 2026-10-01 23:59 WIB: spec author Opus, BA Fable, plan author Sonnet, plan review Opus, dry run DeepSeek V4.1
  Flash, developer DeepSeek V4.1 Flash, code review Opus, QA GLM;
  2026-10-02 to 2026-10-03: no spec or plan writing; dry run DeepSeek V4.1 Flash, developer DeepSeek V4.1 Flash,
  first-pass code review GLM, QA GLM, no final code review; PM Sonnet if the 2026-10-01 PM fitness test passes,
  otherwise Opus with short sessions and refresh at 40%;
  from 2026-10-04: spec author and plan author Terra, spec review (BA) and plan review Opus short gates, dry run
  DeepSeek V4.1 Flash, developer DeepSeek V4.1 Flash, code review Opus short gate (also the final review of slices
  developed 2026-10-02 to 2026-10-03), QA GLM; PM as in the period before.
  The PM seat until 2026-10-01 23:59 WIB is outside the table. Every fallback cell reads "fallback rule". Fixed rules
  in the same section: fallback rule, when a primary model is unavailable or is the model that wrote the artifact
  under review (for example an Opus-written spec re-reviewed from 2026-10-04, when the BA primary is Opus), the PM
  picks the next available model in the same period that keeps the writer and the reviewer of the artifact
  different, and records the
  `scripts/capacity.sh` reading; a slice developed 2026-10-02 to 2026-10-03 may run GLM first-pass review and QA,
  and its merge request waits for the Opus final review from 2026-10-04; no Fable on Claude Pro; DeepSeek V4 Pro is
  not used; the code-review fix route to Terra follows row "Code-review fix routing"; the writer and the reviewer of
  an artifact are never the same model. Sources: design note item 8; tabletop routing table and "pm seat from
  2026-10-02"; rows "PS spec OQ1 (routing fallbacks) answered by the pm", "PS spec rev 1 BA pm answers" (B3) and
  "PS spec rev 1.1 BA re-review" (N5).

### 3.2 Single source

- **R8** No template, roster profile or brief copies rule text from `docs/process.md`. Each carries a
  `Rules: docs/process.md §…` pointer line, placeholders and field names only. The process sections named in
  R1-R7 are the only place their rules appear in the repository outside `docs/decisions.md`, `docs/intent/` and
  this spec. Allowed fixed lines: the plan template's execution header and last task step of R11 ("one task per
  run; stop; the pm commits"), decided in row "Spec and plan review gaps closed in PR1" (superpowers conflicts).

### 3.3 Templates and roster

- **R9** New `docs/templates/design-note.md` with, in order: title line, `## In plain words` (first section), `##
  Components`, `## Data flow`, `## Error handling`, `## Decided choices`, `## Open unknowns needing a spike`,
  `## Seats for this slice`, `## User approval`, and the pointer line `Rules: docs/process.md §2.12, §2.17.`
- **R10** `docs/templates/spec.md` gains header placeholder lines `Status:`, `Revision:`, `Design note:
  docs/intent/<slice>.md`, `Intent:`, `superpowers: <version>`, `Version class:`; a `## Requirements` section with
  the placeholder `- **R<n>** <requirement>`; the placeholder `- **AC<n>** (R<n>) <criterion; command or file>`
  under `## Acceptance criteria`; and a revision table header `| Revision | Finding | Section changed | Evidence |`
  under the existing `## Change log`. Its pointer line becomes `Rules: docs/process.md §2.1, §2.7, §2.9, §2.12,
  §2.13, §2.14.` Existing sections stay.
- **R11** `docs/templates/plan.md` gains an execution header line `Execution: anjir developer seat, one task per
  run; stop; the pm commits (docs/process.md §2.4).`; a `## Global Constraints` section (spec values only); and
  under `## Task <n> — <title>` the lines `Requirements: R<n>`, `**Interfaces:**`, `**Review Focus:**` and a last
  step `Stop; the pm commits.` Its pointer line becomes `Rules: docs/process.md §2.2, §2.3, §2.4, §2.5, §2.6, §2.8,
  §2.10, §2.11, §2.12, §2.13, §2.15, §2.16.` Existing sections stay.
- **R12** `docs/templates/seat-brief.md` gains the value line `facts: <worktree-root>/.devrun/<slice>/facts/` in
  `## Scope and writable root`; `## Required checks` lines for `spec author` (§2.12, §2.13), `plan author` (§2.3,
  §2.12, §2.13), `BA` (§2.1, §2.2, §2.12, §2.13, §2.14) and the existing dry-run and code-review lines extended with §2.14 and,
  for code review, §2.15; and a `## Per-seat fields` section listing field names only: author (intent file, design
  note, target path, superpowers version, baseline report path), BA (design note, spec path and revision, fact
  record path), dry run (plan path and revision, detached copy, tasks in scope), code review (diff range, spec path,
  mutmut result path, Copilot comments path), developer (task number, `[tool.mutmut]` lines per changed Python
  module). The author fields also include the superpowers skill path, which is the PM copy under
  `<worktree-root>/.devrun/<slice>/facts/superpowers-6.4.2/` (R2).
- **R13** `roster.example.toml` gains five seats: `spec-author`, `plan-author`, `ba`, `dry-run`, `code-review`,
  each with nickname, position, character, duties and a profile over 200 characters that describes the role and
  ends in a `Rules: docs/process.md §…` pointer (spec-author §2.12, §2.13; plan-author §2.3, §2.12, §2.13; ba §2.1,
  §2.2, §2.12, §2.13, §2.14; dry-run §2.3, §2.14; code-review §2.14, §2.15). No profile names a model, harness or
  person (the banned list of F6). Existing seats stay: `reviewer` duties read "design review, plan review,
  requirements, handovers" and its profile's "spec and design review" reads "design and plan review" (spec review
  moves to `ba`), and its pointer adds §2.14; `qa` duties read "slice QA, test checks, regression checks" (dry run
  moves to `dry-run`). `tests/test_roster.py` changes only its expected seat set to the nine keys and may rename
  `test_example_roster_has_four_seats_with_profiles` to `test_example_roster_has_nine_seats_with_profiles`.

### 3.4 Tools

- **R14** New `scripts/traceability.py` (stdlib only), interface in §4.1, with `tests/test_traceability.py`
  covering cases T1-T10, T12 and T13 of §4.1, one test method each, importing the script in-process as the package
  module `from scripts import traceability` (new empty `scripts/__init__.py`, R1(a), F22), and
  `tests/test_traceability_cli.py` covering T11 as a subprocess run (kept out of the mutmut `tests_dir` file so that
  file meets the R1(b) in-process criterion; F22 shows a subprocess test there would not break the stats step).
- **R15** New `scripts/gate.sh` (POSIX `sh`), interface in §4.2, with `tests/test_gate.py` covering cases G1-G10 of
  §4.2, one test method each, running the script as a subprocess against fixture repositories.
- **R16** `.gitignore` gains the line `mutants/`.

### 3.5 Release

- **R17** PS releases as 0.18.1 through `sh scripts/release.sh 0.18.1 PS` (§2.10) with a CHANGELOG entry under
  `## [Unreleased]` written first; the PS roadmap row gets its requirement pointer extended with rows "mutmut pilot
  result" and "Tabletop simulation of PR1 under the new process", dates, branch, commits and PR; the retro and
  roadmap docs are the last commit in the slice PR.
- **R18** After all tasks the suite reports `Ran 670 tests` and `OK`: baseline 647 (F16) plus 13 traceability
  tests plus 10 gate tests; the roster test changes an assertion and possibly its method name, not the count.
- **R19** Invariants 1 and 3 hold at the final PS commit: `anjir.py`, `anjirlib/`, `hooks/`, `tests/support.py`,
  `scripts/containment.sh`, `scripts/release.sh`, `scripts/ownership.py` and `scripts/verify_frozen_items.py` have
  zero diff against `master`.

## 4. Tool design

### 4.1 `scripts/traceability.py`

Usage: `python3 scripts/traceability.py SPEC [PLAN]`. It reads UTF-8 Markdown. Lines inside fenced code blocks (a
line whose stripped text starts with three backticks toggles the fence) are ignored, so format examples in a spec do
not count. Formats, matched at line start:

```text
requirement:  - **R<n>** <text>                        regex ^- \*\*R([0-9]+)\*\*(\s|$)
criterion:    - **AC<n>** (R<a>, R<b>) <text>          regex ^- \*\*AC([0-9]+)\*\* \(([^)]*)\)
task (plan):  ## Task <n> ...                          regex ^## Task ([0-9]+)\b
task trace:   Requirements: R<a>, R<b>                  first line matching ^Requirements: (.*)$ after the
                                                        task heading and before the next line starting "## "
```

Requirements and criteria are read from SPEC only; tasks from PLAN only. The criterion list and the
`Requirements:` value split on commas; each stripped item must match `^R[0-9]+$` and name a defined requirement. A
SPEC line outside a fence that matches `^- \*\*(R|AC)[0-9]+` but not the full requirement or criterion regex (for
example `- **R3**: text` or `- **AC5** text`) defines nothing and gives the gap `R<n>: malformed` or
`AC<n>: malformed`.

Gaps (exit 1), one line each on stdout, sorted by kind (R, AC, Task), then number, then the message text:

```text
R<n>: defined twice
R<n>: malformed
R<n>: no acceptance criterion
R<n>: no task                           (only when PLAN is given)
AC<n>: defined twice
AC<n>: malformed
AC<n>: unknown requirement <item>       (also for an empty or malformed item)
Task <n>: defined twice
Task <n>: no Requirements line
Task <n>: unknown requirement <item>
```

Clean (exit 0): stdout `OK: <r> requirements, <c> criteria` without PLAN, or `OK: <r> requirements, <c> criteria,
<t> tasks` with PLAN.

Input error (exit 2, message on stderr, nothing on stdout): argument count not 1 or 2 (`usage: traceability.py
SPEC [PLAN]`); a file that cannot be opened or decoded (`traceability: <path>: <reason>`); a SPEC with zero
requirements (`traceability: <path>: no requirements`); a PLAN with zero tasks (`traceability: <path>: no tasks`).

Structure: `main(argv) -> int` does all work and returns the exit code; `if __name__ == "__main__":
sys.exit(main(sys.argv[1:]))`. The script uses no relative import, so `python3 scripts/traceability.py` runs it
directly. `tests/test_traceability.py` imports it with `from scripts import traceability` (the package marker is the
new empty `scripts/__init__.py`; the repository root is on `sys.path` because the suite and mutmut run from it, A3),
never with `importlib.util.spec_from_file_location` (F22: with file-path loading `mutmut run` exits 1 and checks no
mutant), writes fixture Markdown to a temporary directory, and calls `traceability.main` with stdout and stderr
captured. T11 alone runs the script as a subprocess and lives in `tests/test_traceability_cli.py`, so the mutmut
`tests_dir` file stays in-process (§2.3(a)).

Cases:

- T1 clean spec and plan: exit 0, stdout `OK: 2 requirements, 2 criteria, 2 tasks`.
- T2 a requirement with no criterion: exit 1, `R<n>: no acceptance criterion`.
- T3 a requirement with no task (PLAN given): exit 1, `R<n>: no task`; the same spec without PLAN exits 0.
- T4 a criterion naming an undefined requirement: exit 1, `AC<n>: unknown requirement R<m>`.
- T5 a task naming an undefined requirement: exit 1, `Task <n>: unknown requirement R<m>`.
- T6 a task without a `Requirements:` line, including one whose only `Requirements:` line follows the next `## `
  heading: exit 1, `Task <n>: no Requirements line`.
- T7 duplicate R, AC and Task definitions: exit 1, one `defined twice` line each.
- T8 requirement, criterion and task lines inside a code fence are ignored.
- T9 a missing file and an undecodable file: exit 2, stderr names the path, stdout empty.
- T10 a spec with zero requirements and a plan with zero tasks: exit 2.
- T11 subprocess run: exit codes 0, 1 and 2 match `main` for three fixtures, and a wrong argument count exits 2 with
  the usage line.
- T12 several gaps at once: stdout lines appear in the stated sort order.
- T13 malformed lines `- **R3**: text` and `- **AC5** text` in SPEC: exit 1, `R3: malformed` and `AC5: malformed`;
  neither defines R3 or AC5.

### 4.2 `scripts/gate.sh`

Usage: `sh scripts/gate.sh SLICE SCRATCH REF EXPECTED_TESTS [OVERRIDE]`, run by the PM with the slice worktree root
as the current directory. The containment check reads `<root>/.devrun/SLICE/run-start` as STAMP and
`<root>/.devrun/SLICE/briefs` as BRIEFS_DIR; SCRATCH is the PM-owned directory passed to containment unchanged.
OVERRIDE is the §2.6 override record: a file name without `/` in `<root>/.devrun/SLICE/facts/`; each non-empty line
reads `<path> | <owner>` (split at the last ` | `, both parts non-empty after stripping).

Steps, in order:

1. Validate (exit 2 on failure, reason on stderr, no report): four or five arguments; SLICE matches
   `^[a-z0-9][a-z0-9-]*$`; EXPECTED_TESTS matches `^[1-9][0-9]*$`; `pwd -P` equals
   `git rev-parse --show-toplevel`; `<root>/.devrun/SLICE` is a directory; `git rev-parse --verify --quiet
   "REF^{commit}"` gives SHA; when OVERRIDE is given, it contains no `/`, names a regular non-empty file in
   `<root>/.devrun/SLICE/facts/`, and every non-empty line has the form above. Let SHA12 be the first 12 characters
   of SHA and N the smallest positive integer for which neither `<root>/.devrun/SLICE/gate/SHA12-N` nor
   `<root>/.devrun/SLICE/facts/gate-SHA12-N.txt` exists.
2. Report: create `<root>/.devrun/SLICE/facts/` if missing, then `<root>/.devrun/SLICE/facts/gate-SHA12-N.txt`. Its
   first line is `gate SLICE=<slice> REF=<ref> SHA=<sha> EXPECTED=<n> DATE=<UTC ISO 8601>`; each step appends
   `== <step>: <command>`, the full output with stderr merged into stdout (`2>&1`), and `== exit <rc>`; the last
   line is `RESULT: pass`, `RESULT: fail` or `RESULT: error`.
3. Containment: `sh <dir of gate.sh>/containment.sh <root> SCRATCH <root>/.devrun/SLICE/run-start
   <root>/.devrun/SLICE/briefs < /dev/null`. Exit 0: stdout `containment: pass`. Exit 1 without OVERRIDE: stdout
   shows the offender lines and `containment: fail`; the gate stops with exit 1. Exit 1 with OVERRIDE: when every
   offender line equals the path of an OVERRIDE line, stdout `containment: override <OVERRIDE> (<k> listed)` with k the number of offender lines, the
   report records the OVERRIDE content under `== override`, and the gate continues; otherwise stdout shows the
   offender lines not listed and `containment: fail`, and the gate stops with exit 1. Exit 2 or other:
   `containment: error (exit <rc>)`; the gate stops with exit 2.
4. Clone: `git clone --quiet --no-local --no-checkout <common-dir> <root>/.devrun/SLICE/gate/SHA12-N`, where
   `<common-dir>` is `git rev-parse --path-format=absolute --git-common-dir`, then `git -C <clone> checkout --quiet
   --detach SHA`. Failure: `clone: error`, exit 2. The clone holds the committed tree at REF only; uncommitted
   worktree changes never reach the suite.
5. Suite, in the clone: `env -i HOME="$HOME" PATH="$PATH" python3 -m unittest discover -s tests -t tests <
   /dev/null 2>&1` (F13; unittest writes `Ran N tests` and `OK` to stderr). Pass means exit 0, a line matching `^Ran EXPECTED_TESTS tests? in ` and a line matching
   `^OK( \(.*\))?$`. Stdout: `suite: pass (Ran <n>)`, or `suite: fail (Ran <n>, expected <m>)`, or `suite: fail
   (exit <rc>)`.
6. Frozen items, in the clone: `env -i HOME="$HOME" PATH="$PATH" python3 scripts/verify_frozen_items.py <
   /dev/null` (F12). Exit 0: `frozen: pass`; exit 1: `frozen: fail`; other: `frozen: error (exit <rc>)`. Step 6
   runs even when step 5 failed.
7. Result: exit 2 if any step reported error, else 1 if any reported fail, else 0. Stdout ends with `report:
   <report path>` and `RESULT: pass|fail|error`, matching the report's last line.

The gate never deletes, commits, tags, pushes or reaches the network; clones accumulate under
`.devrun/SLICE/gate/` and the PM removes them at slice end. The gate is a new script, not an extension:
`containment.sh` is byte-locked (F9) and `release.sh` has a release-only contract (§2.10, F11).

Test fixtures (`tests/test_gate.py`): each test creates a temporary Git repository under
`<repo-root>/.devrun/ps/` (like F9), with `.gitignore` containing `.devrun/`, a `tests/` directory with small
passing tests, a stub `scripts/verify_frozen_items.py` whose exit code the test sets, `.devrun/<slice>/briefs/` with
one brief naming only paths under the fixture root, a `run-start` stamp, a SCRATCH directory, and
`CONTAINMENT_TMP` pointing inside the fixture. The test runs the real `scripts/gate.sh` by absolute path with the
fixture root as the current directory.

Cases:

- G1 clean committed fixture with 2 tests and EXPECTED_TESTS 2: exit 0; stdout lines `containment: pass`,
  `suite: pass (Ran 2)`, `frozen: pass`, `report: …`, `RESULT: pass`; the report exists and its first line names
  the SHA.
- G2 EXPECTED_TESTS 3 for 2 tests: exit 1, `suite: fail (Ran 2, expected 3)`.
- G3 a failing committed test: exit 1, `suite: fail (exit 1)`; `frozen: pass` still printed.
- G4 frozen stub exit 1: exit 1 with `frozen: fail`; frozen stub exit 2: exit 2 with `frozen: error (exit 2)`.
- G5 a brief naming a path outside the fixture root: exit 1, `containment: fail`, and no clone directory created.
- G6 bad input: wrong argument count, SLICE `Bad_Slice`, EXPECTED_TESTS `0` and `x`, unknown REF, missing
  `.devrun/SLICE`, a run from a subdirectory, an OVERRIDE naming a missing file, an OVERRIDE containing `/`, and an
  OVERRIDE file with a line lacking ` | <owner>` each exit 2 with no report file.
- G7 an uncommitted edit that breaks a test in the fixture worktree: the gate on the committed REF exits 0.
- G8 the fixture root is a linked worktree (`git worktree add`) and REF is a commit on its branch: exit 0.
- G9 two runs on the same REF: the second writes `gate-SHA12-2.txt` and `gate/SHA12-2`, and the first report is
  unchanged.
- G10 the G5 fixture with OVERRIDE: a file in `.devrun/<slice>/facts/` listing the offending path with an owner
  gives exit 0, stdout `containment: override <file> (1 listed)` and `RESULT: pass`, and the report contains the
  override line; a file listing only another path gives exit 1, `containment: fail`, and no clone directory.

Mutation evidence for `gate.sh` is a manual mutation table in the plan (§2.3(b)); at minimum it removes the count
check, removes the `OK` check, lets step 3 exit 1 continue without OVERRIDE, accepts an OVERRIDE that misses an
offender, lets a validation failure exit 0, and checks out the worktree instead of SHA. `scripts/traceability.py`
gets mutmut evidence (§2.3(a)) with `tests_dir = tests/test_traceability.py`.

### 4.3 Assumptions

- A1 (verified, F21) `git clone --no-local` from the common Git directory of a linked worktree reaches the commits
  on the worktree's branch, and the host Git supports `rev-parse --path-format=absolute`: PM spike 2026-09-30 22:58
  WIB in the `ps` worktree, Git 2.56.0, clone then checkout gave the `ps` tip 09e73e3
  (`.devrun/ps/facts/spike-a1-clone.txt`). G8 and G1 keep it under test.
- A2 (verified, F22) mutmut 3.8.0 checks mutants of a module under `scripts/` only when the test imports it as a
  package module: PM spike 2026-09-30 23:06 WIB (`.devrun/ps/facts/spike-a2-mutmut-scripts.txt`), file-path loading
  gave `mutmut run` exit 1 with no mutant checked, `scripts/__init__.py` with `from scripts import trace` gave exit 0
  with all mutants checked, and a subprocess test in the same `tests_dir` file did not break the stats step. The
  developer's mutmut run (AC14) repeats it on `scripts/traceability.py`; if its stats step still fails, the
  developer reports `blocked:`.
- A3 (open, PM command run before PS plan approval) an empty `scripts/__init__.py` changes neither the suite nor
  direct script runs: `env -i HOME="$HOME" PATH="$PATH" python3 -m unittest discover -s tests -t tests` still
  reports `Ran 647 tests` and `OK`, a test under `tests/` can run `from scripts import <name>` under that command,
  and `python3 scripts/ownership.py --help` and `python3 scripts/verify_frozen_items.py` keep their exit codes.
  Static facts (F23, `.devrun/ps/facts/n1-static-evidence.txt`): no test under `tests/` lists or globs `scripts/`;
  `pyproject.toml` sets `[tool.uv] package = false` and declares no packages; `scripts/ownership.py` and
  `scripts/verify_frozen_items.py` guard `main` with `if __name__ == "__main__":`. The command evidence required by
  row "PS spec rev 1.1 BA re-review" (N1) is not yet recorded: this seat's harness denied every `python3` run
  (F23). `sh .devrun/ps/facts/n1-probe.sh` creates the two temporary files, runs the four checks, removes the files,
  reruns the suite and writes `.devrun/ps/facts/n1-probe.txt`. If A3 fails, the PM decides under §2.2 before plan
  approval.

## 5. Acceptance criteria

- **AC1** (R1) Reading `docs/process.md` §2.3 shows parts (a)-(d) of R1, with the pre-PS §2.3 text kept as part (b).
- **AC2** (R2) Reading `docs/process.md` §2.12 shows every item listed in R2.
- **AC3** (R3) Reading `docs/process.md` §2.13 shows every item listed in R3, including both traceability commands.
- **AC4** (R4) Reading `docs/process.md` §2.14 shows the blocking threshold, the refuted-finding path to the same
  reviewer, the escalation of a kept block to the user, and the dated 22:46 exception for the eight slices.
- **AC5** (R5) Reading `docs/process.md` §2.15 shows the order of R5 with the draft PR, the one manual Copilot
  trigger per PR, and that only PM- or code-review-raised blocks count toward §2.2.
- **AC6** (R6) Reading `docs/process.md` §2.16 shows the gate command line with OVERRIDE, its five run points (the
  first limited to seats that cannot run the suite), and the §2.6 override procedure.
- **AC7** (R7) Reading `docs/process.md` §2.17 shows the three periods with the seats and primary models of R7, the
  PM rows from 2026-10-02, "fallback rule" in every fallback cell, and the fixed rules including the fallback rule
  and the period-2 merge wait; no cell reads open; no row has the same model as writer and reviewer of one artifact.
- **AC8** (R8) `grep -n "Rules: docs/process.md" docs/templates/*.md roster.example.toml` lists at least one
  pointer line per template and per profile; reading each template and profile against `docs/process.md`
  §2.12-§2.17 finds no rule sentence copied other than the allowed fixed lines of R8.
- **AC9** (R9) Reading `docs/templates/design-note.md` shows the sections of R9 in order, `## In plain words` first.
- **AC10** (R10, R11, R12) Reading `docs/templates/spec.md`, `plan.md` and `seat-brief.md` shows every line and
  section named in R10-R12, and `git diff master -- docs/templates/` removes no line other than the changed
  pointer lines of `spec.md` and `plan.md` and the changed dry-run and code-review lines of `seat-brief.md`.
- **AC11** (R13) `env -i HOME="$HOME" PATH="$PATH" python3 -m unittest discover -s tests -t tests -p
  'test_roster.py' < /dev/null` exits 0 with the nine-seat assertion; reading `roster.example.toml` shows the
  pointers, the `reviewer`/`ba` split and the `qa` duties of R13.
- **AC12** (R14) `env -i HOME="$HOME" PATH="$PATH" python3 -m unittest discover -s tests -t tests -p
  'test_traceability*.py' < /dev/null` prints `Ran 13 tests` and `OK`; `tests/test_traceability.py` runs no
  subprocess, contains `from scripts import traceability` and no `spec_from_file_location`; `scripts/__init__.py`
  exists and is empty.
- **AC13** (R14, R3) `python3 scripts/traceability.py docs/specs/2026-09-30-anjir-ps-design.md` exits 0, and with
  the approved PS plan as PLAN exits 0.
- **AC14** (R14, R1) The developer's mutmut record `.devrun/ps/facts/mutmut-traceability.txt` shows 0 survivors or
  a justification per survivor, accepted by the code-review seat.
- **AC15** (R15) `env -i HOME="$HOME" PATH="$PATH" python3 -m unittest discover -s tests -t tests -p
  'test_gate.py' < /dev/null` prints `Ran 10 tests` and `OK`; the plan's manual mutation table for `gate.sh` shows
  each mutation failing its named test.
- **AC16** (R15, R6, R18) `sh scripts/gate.sh ps SCRATCH HEAD 670`, with SCRATCH the PM's detached-copy
  directory (plus an OVERRIDE file when containment lists paths of other sessions), on the final PS commit exits 0
  and prints `suite: pass (Ran 670)`, `frozen: pass` and `RESULT: pass`.
- **AC17** (R16) `grep -n '^mutants/$' .gitignore` prints one line.
- **AC18** (R17) After `sh scripts/release.sh 0.18.1 PS`: `grep -n '^version' pyproject.toml` shows `0.18.1`,
  `CHANGELOG.md` top heading is `## [0.18.1] - <date>`, and the PS roadmap row ends in `0.18.1` and names the rows
  of R17.
- **AC19** (R18) The gate report of AC16 contains `Ran 670 tests` and `OK`.
- **AC20** (R19) `git diff --stat master...HEAD -- anjir.py anjirlib hooks tests/support.py
  scripts/containment.sh scripts/release.sh scripts/ownership.py scripts/verify_frozen_items.py` prints nothing
  (invariants 1 and 3).

## 6. Open questions

None. OQ1 (routing fallbacks and empty cells) is closed by rows "PS spec OQ1 (routing fallbacks) answered by the
pm" and "PS spec rev 1 BA pm answers" (B3); R7 carries the answer. A2 is verified (F22). A3 is a PM command run,
not a user question.

## 7. Self-review and traceability (revision 1.2)

- Placeholders: none; every tool argument, exit code and output line is fixed in §4, including the OVERRIDE line
  format and the `malformed` gap.
- Consistency: §2.12-§2.17 numbering matches R2-R7, the templates' pointers (R9-R12), the roster pointers (R13) and
  ACs; test counts 13 + 10 match T1-T13, G1-G10, AC12, AC15 and R18 (647 + 23 = 670), and AC16 and AC19 use 670.
  The gate usage with `[OVERRIDE]` is the same in R6, §4.2, G6, G10 and AC6. The package import (R1(a), R14,
  §4.1 Structure, §4.3 A2, AC12) and `scripts/__init__.py` (§2 ownership, AC12) agree, and no text still loads the
  script by file path. The superpowers copy path is the same in the header, R2 and R12. The BA pointer sections in
  R12 equal the `ba` roster pointer in R13 (§2.1, §2.2, §2.12, §2.13, §2.14).
- Invariants: `scripts/__init__.py` is a new file, so invariant 3 and R19 (named scripts have zero diff) still hold;
  the test count stays 670 because the package marker adds no test.
- Scope: one plan; no product code; the PR1 carry-over, live roster and harness configs stay outside.
- Ambiguity: requirement, criterion and task formats are regexes, and near-miss lines are gaps; the gate pass
  condition is three explicit checks on merged output; the override passes only when every offender line is listed.
- Traceability by hand: R1 AC1, AC14; R2 AC2; R3 AC3, AC13; R4 AC4; R5 AC5; R6 AC6, AC16; R7 AC7; R8 AC8;
  R9 AC9; R10-R12 AC10; R13 AC11; R14 AC12-AC14; R15 AC15, AC16; R16 AC17; R17 AC18; R18 AC16, AC19; R19 AC20.
  Every R1-R19 has at least one criterion, and every criterion names only R1-R19. The script check (AC13) runs once
  `scripts/traceability.py` exists.

## Change log

| Revision | Finding | Section changed | Evidence |
| --- | --- | --- | --- |
| 1.1 | BA 1 (blocking) superpowers 6.4.2 not loadable by a Claude Code plan author: applied per pm B1 | Header; R2; R12 | `ls ~/.codex/plugins/cache/openai-curated-remote/superpowers/6.4.2/skills/` lists `brainstorming/` and `writing-plans/`; `docs/decisions.md` row "superpowers install result" (Claude Code at 6.4.1); row "PS spec rev 1 BA pm answers" B1 |
| 1.1 | BA 2 (blocking) no gate path for the §2.6 override: applied per pm B2 (stop, record paths and owners, rerun with OVERRIDE) | R6; §4.2 usage, steps 1-3, G6, G10, mutation list; AC6, AC16 | `scripts/containment.sh:11` scans `$(dirname "$root")`; `ls ~/work/worktrees/anjir/` shows sibling slice worktrees (f12, f13, fh1, fh2, mv, pr1, px3, so), so parallel writes give exit 1; `docs/process.md:42` override after recording paths and owners; row "PS spec rev 1 BA pm answers" B2 |
| 1.1 | BA 3 (blocking) R7/AC7/OQ1 contradict the pm's OQ1 answer: applied; "same column" defined as same period; period-2 merge waits for Opus final review; PM rows added | R7; AC7; §6 | Rows "PS spec OQ1 (routing fallbacks) answered by the pm" and "PS spec rev 1 BA pm answers" B3; `scripts/capacity.sh` exists (`ls scripts/`); period-2 dry run DeepSeek from tabletop row "Branches" ("one DeepSeek dry run checks the plan") |
| 1.1 | BA 4 R4 lacks the 22:46 exception: applied | R4; AC4 | `docs/intent/px.md:289` (22:46 scope: spec and plan disputes settled by pm design review); row "PS spec rev 1 BA pm answers" item 4 |
| 1.1 | BA 5 A1/A2 not spiked; T11 in `tests_dir` file: applied (A1 verified by spike, A2 PM spike before plan approval, T11 moved to its own file) | §4.3; R14; §4.1 structure; §2 ownership; AC12 | `.devrun/ps/facts/spike-a1-clone.txt`; `docs/decisions.md` row "mutmut pilot result" (subprocess tests break the stats step); row "PS spec rev 1 BA pm answers" item 5 |
| 1.1 | BA 6 incomplete mutmut invocation: applied | R1(a) | Row "mutmut pilot result": `uvx --python 3.12 --with pytest mutmut run`; tabletop item 4: `mutmut==3.8.0` |
| 1.1 | BA 7 R1(a)/(b) boundary: applied (plan author classifies; criterion in-process test file) | R1(b) | Row "mutmut pilot result" (subprocess, git-fixture tests break inside `mutants/`) |
| 1.1 | BA 8 baseline gate for every author: applied (limited to seats that cannot run the suite) | R3; R6; AC6 | Tabletop row: "suite runs for Codex authors are done by the pm's clone gate" |
| 1.1 | BA 9 near-miss lines silently ignored: applied (`malformed` gap, T13) | §4.1 formats and gaps; T13; R14; R18 | Regexes of §4.1 rev 1: `- **R3**: text` fails the requirement regex (colon after `**`) and `- **AC5** text` fails the criterion regex, and rev 1 had no gap for them |
| 1.1 | BA 10 §4.2 gaps: applied (`containment: pass` defined, stderr merged, `facts/` created, `pwd -P`) | §4.2 steps 1, 2, 3, 5 | G1 rev 1 used `containment: pass` undefined in step 3; Python docs: `unittest.TextTestRunner` with `stream=None` writes to `sys.stderr`; `ls -ld /tmp` gives `/tmp -> private/tmp` (containment.sh:6 default `/private/tmp`) |
| 1.1 | BA 11 AC8 "one pointer line per template" false: applied ("at least one") | AC8 | `grep -n "Rules:" docs/templates/seat-brief.md` gives five lines (7, 10-13) |
| 1.1 | BA 12 plan template fixed lines restate §2.4: applied (named as allowed fixed lines) | R8; AC8 | `docs/process.md:17` (§2.4 one task, stop, PM commits); row "Spec and plan review gaps closed in PR1" superpowers conflicts decide the header and last step |
| 1.1 | BA 13 omissions: applied (BA checks against design note; targeted re-review; draft PR; PM seat from 2026-10-02 in R7) | R2; R3; R5; R7; AC5 | Row "Spec and plan review gaps closed in PR1" item 3; row "Spec and plan writing uses superpowers" (targeted re-review); `docs/intent/px.md:225`; tabletop row "pm seat from 2026-10-02" |
| 1.1 | BA 14 roster details: applied (method rename allowed, reviewer/ba split, ba pointer §2.12, §2.13) | R13; §2 ownership; AC11 | `tests/test_roster.py:391` `test_example_roster_has_four_seats_with_profiles`, `:394` four-key set; `roster.example.toml:36-37` reviewer "spec and design review" |
| 1.2 | BA N1 (blocking) file-path loading makes mutmut check no mutant: applied (package import, `scripts/__init__.py` owned, A2 verified); the command evidence for the package marker is not yet recorded (A3) | Header; §2 ownership; R1(a); R14; §4.1 Structure; §4.3 A2, A3; AC12; §6 | `.devrun/ps/facts/spike-a2-mutmut-scripts.txt` (F22); pm row "PS spec rev 1.1 BA re-review" N1; static facts F23 (`grep -rnE "spec_from_file_location\|from scripts\|listdir\|glob" tests` shows no scan of `scripts/`; `pyproject.toml:8-9` `package = false`; `scripts/ownership.py:181`, `scripts/verify_frozen_items.py:97` main guards); command probe `.devrun/ps/facts/n1-probe.sh` not run: harness denied `python3` |
| 1.2 | BA N2 pinned path outside the worktree in every brief trips containment: applied per pm (PM copy under `.devrun/<slice>/facts/superpowers-6.4.2/`, brief names the copy) | Header; R2; R12 | `scripts/containment.sh:9` token regex takes every `~/` or `/` path in a brief, `:13` keeps only paths under root or scratch; `ls .devrun/ps/facts/superpowers-6.4.2/` lists `brainstorming/` and `writing-plans/`; pm row N2 |
| 1.2 | BA N3 offender list can change between stop and rerun: applied per pm (rerun until two runs list the same paths; exact paths, no prefixes) | R6 | `scripts/containment.sh:11` scans every file newer than STAMP in `$(dirname "$root")`; §4.2 step 3 matches by equality; pm row N3 |
| 1.2 | BA N4 R12 BA line missing §2.12, §2.13: applied | R12 | R13 `ba` pointer §2.1, §2.2, §2.12, §2.13, §2.14; pm row N4 |
| 1.2 | BA N5 fallback misses writer = primary reviewer: applied (fallback also when the primary wrote the artifact) | R7 | R7 period 1 spec author Opus, from 2026-10-04 BA Opus; invariant 6; pm row N5 |
| 1.2 | BA N6 baseline gate before `run-start` exists: applied (PM touches `run-start` first) | R6 | `scripts/containment.sh:7` exits 2 when STAMP is not a file; pm row N6 |
