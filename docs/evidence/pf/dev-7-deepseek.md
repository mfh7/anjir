# DONE — PF Task 7 (migrate the brief template and covered process clauses literally)

Plan: `docs/plans/2026-10-18-anjir-pf.md` revision 1, **Task 7**, against spec
`docs/specs/2026-10-18-anjir-pf-design.md` revision 2.2. Governing pm answers: `docs/evidence/pf/pr-1-pm-answers.md`
(F8 — every anchor was re-recorded from this tree) and `docs/evidence/pf/cr-1-pm-answers.md` (no Task 7 item; its
minor 2 and minor 4 land in Tasks 5–6, already committed).
Tree: local branch `pf` of the writable root, start HEAD `ab6086b`. No push, no other git remote action, no network,
no installs, no live-session read, no `~/work`/`~/.anjir`/`~/.pi`/`~/.claude`/`~/.codex`/`~/.cache` read (only
`/Users/user/.anjir/venv/bin/python` executed). Every command ran with `< /dev/null` and stdout/stderr are
separate files under `.devrun/pf/dev/` with a UTC timestamp and a `.cmd` sidecar (cwd, argv, exit). Facts:
`.devrun/pf/facts/task-7/`. Documentation-only task: no code or test change, test count unchanged at **835**.
Task 8 was not started.

## 1. Commit

| sha | subject | files |
| --- | --- | --- |
| `b6d7028` | `docs(pf): document owned inputs and containment activation boundary` | `docs/process.md` (+24/−12), `docs/templates/seat-brief.md` (+6) |

`git show --stat HEAD`: `2 files changed, 24 insertions(+), 12 deletions(-)`. Working tree after the commit:
`?? BRIEF.md` only (the launcher's brief, untracked as before); `.devrun/` stays git-ignored.

## 2. Per plan step

### Step 1 — red document gate: **done**

- `rg -n -F 'Temporary files go under the TMPDIR of your environment.' docs/templates/seat-brief.md` →
  **exit 1, no output** (`.devrun/pf/dev/20261019T124506Z-red-template-rg.*`; copy in `facts/task-7/`). The same
  command against the `HEAD` blob is also exit 1 (`…T124833Z-red-old-sentences.out`, `rc=1`).
- Pre-edit source inspection saved as
  `.devrun/pf/facts/task-7/contradictory-old-sentences.md`, with byte copies `process-at-head.md` and
  `seat-brief-at-head.md` (from `git show HEAD:`). It records each old sentence with its HEAD line number and a
  literal-match table for every fragment the plan quotes.
- §2.6, §2.18, §2.21 and covered §2.22 rules (1, 20, 21, 26, 29) were read against R10 before editing
  (`…T124549Z-red-source-phrases.*`, `…T124946Z-verify-process.*`).

Literal match of the plan's quoted source fragments (from `contradictory-old-sentences.md`):

| plan fragment | result |
| --- | --- |
| `with TMPDIR set under the copy's .devrun/<slice>/ for full-suite runs` (no backticks) | **not** verbatim |
| `with \`TMPDIR\` set under the copy's \`.devrun/<slice>/\` for full-suite runs` (source backticks) | found verbatim |
| `Every developer brief names /tmp, /private/tmp and the parent $TMPDIR as forbidden` (no backticks) | **not** verbatim |
| ``Every developer brief names `/tmp`, `/private/tmp` and the parent `$TMPDIR` as forbidden`` | found verbatim |
| rule 20 final Rule sentence | found verbatim |
| rule 21 summary ``Rule unchanged (every file under `.devrun/<slice>/`)`` | found verbatim |
| rule 26 final sentence | found verbatim |
| rule 29 final Rule sentence | found verbatim |
| §2.18 `` `--env` takes only the eleven variable names of §2.11, each at most once. `` | found verbatim |
| §2.18 example argv `… --log .devrun/<slice>/<file> [--override REASON] …` | found verbatim |
| §2.21 `and the brief is the command's standard input, as §2.6 states for every seat launch.` | found verbatim |
| §2.21 `< <worktree-root>/.devrun/<slice>/briefs/co-pm-<n>.md > …co-pm-<n>.rec 2>&1` | found verbatim |

Recorded choices (also in `contradictory-old-sentences.md` and `.devrun/pf/plan-ambiguities.md`):

1. **Rule 1's two fragments.** The plan quotes them without backticks and notes the source has them. I matched the
   backticked source and replaced it with the plan's replacement string exactly as written (no backticks added);
   nothing else on those two lines changed.
2. **Rule 26 "its final sentence".** At HEAD the final sentence is the whole clause pair
   `Rule unchanged (write only inside the copy); review briefs also say that probe scripts pass `dir=` inside
   `devrun-review/` to every tempfile call.` The plan's replacement has the same two-clause shape, so the whole
   sentence was replaced: the old in-copy summary is superseded by "Review briefs state the complete writable
   scope". Historical breach, date and ownership evidence before it are byte-identical.
3. **§2.6 fifth block is three paragraphs** while the old text to replace is one paragraph. All three paragraphs
   were inserted in its place; the PX1/PX2 implementation-history paragraph that follows was left untouched, as
   the plan says.
4. **"Add this final paragraph"** for §2.22: appended as the last paragraph of §2.22, after rule 34. No rules
   42/51/52/53 were created — `rg -c '^[0-9]+\. 2026' docs/process.md` = **34**, and the numbering is 1..34 in
   order (checked by `review_r10.py`).

### Step 2 — apply every replacement/insertion: **done as written**

Every one of the plan's six `text` blocks is present **verbatim** in its target file, verified by
`…T125029Z-verify-blocks.out` (block 1 → template; blocks 2–6 → `docs/process.md`) and again as 45/45 checks in
`…T125658Z-review-r10-4.out`.

- Template: the permitted sentence is its own entire physical line, two lines after `Rules: docs/process.md §2.6.`
  (blank line between), followed by `## Self-contained task and launch inputs` with the plan's two paragraphs.
- §2.6: paragraph 1, containment block, "block binds" paragraph, and the three-paragraph PM-stores replacement.
- §2.18: the four arguments added immediately before `[--override REASON]`; only the `--env` sentence replaced.
- §2.21: stdin-ownership sentence replaced; `--brief/--head/--estimate/--basis` added before `--log`; brief
  redirection replaced with `< /dev/null`. All fifteen `-u` names, `--safe-mode`, `--permission-mode plan`, the
  `.rec` redirection and the review/hash requirements are unchanged.
- §2.22: rule 1 (both fragments), rule 20 final Rule sentence, rule 21 summary qualified with the plan's exact
  clause, rule 26 final sentence, rule 29 final Rule sentence, and the PF migration boundary paragraph.
- Precise replacements only: `git diff -U0 HEAD~1 HEAD` has **14 hunks**, **12 removed / 24 added lines**, and no
  whole-file rewrite (`review_r10.py` checks). History, dates, mistake texts and the other 29 rules are untouched.

### Step 3 — green checks: **done, all pass**

| check | command | result |
| --- | --- | --- |
| template `rg` | `rg -n -F 'Temporary files go under the TMPDIR of your environment.' docs/templates/seat-brief.md` | exit 0, **one** match (`10:…`) — `…T125707Z-committed-template-rg.*` |
| T | `"$PF_PY" -B scripts/traceability.py SPEC PLAN` | exit 0, `OK: 10 requirements, 20 criteria, 9 tasks` — `…T125707Z-committed-T.*` |
| whitespace | `git diff --check HEAD~1 HEAD` | exit 0, no output — `…T125707Z-committed-diff-check.*` |
| focused suite | `"$PF_PY" -B -m unittest discover -s tests -p test_preflight.py` | exit 0, `Ran 4 tests … OK` — `…T125707Z-committed-F.*` |
| `lint_brief` | rendered task-brief excerpt | `reasons=()` — permitted line passes; both space variants fail |
| M30 | `.devrun/pf/dev/m30.py` | 6/6 mutations detected, every restore byte-equal, green read after each |

`lint_brief` detail (`…T125708Z-committed-M30.out`): the rendered excerpt is the template's Scope and writable
root + Self-contained sections with concrete paths plus Task/Reporting/Verdict lines, and lints clean (`()`).
`Temporary files go under the TMPDIR of your environment.` on its own line passes; changing the spaces inside it
(`Temporary  files …` and `… your  environment.`) both fail with
`P1: brief line 10 contains forbidden token TMPDIR`. I do **not** claim every complete template line is a
launchable filled brief: the template still holds placeholders and prose sections, as the plan states.

M30 (manual document mutation, `…T125708Z-committed-M30.out`; the pre-commit run is
`…T124909Z-M30-mutations.*`, the post-rule-26-fix rerun `…T125023Z-M30-mutations-rerun.*`):

| mutation | applied sha256 | detected by | restored |
| --- | --- | --- | --- |
| M30-a permitted sentence + trailing space | `03cb453e…` → `f87a9ce1…` | `lint_brief` line 10 + "not its own entire line" | bytes equal, sha back to `03cb453e…` |
| M30-b caller-owned stdin clause restored | `2caf9526…` → `78210a0e…` | "caller-owned stdin clause is back" | bytes equal |
| M30-c in-tree `TMPDIR` rule restored | `2caf9526…` → `357fdc8d…` | "in-tree temporary-root rule is back" | bytes equal |
| M30-d manual record described as a pass | `2caf9526…` → `35f4924a…` | "manual record is not marked as non-pass" | bytes equal |
| M30-e account-a unset removed | `2caf9526…` → `8b22f476…` | "account-a unset requirement missing" | bytes equal |
| M30-f hash-preservation sentence removed | `2caf9526…` → `9a239395…` | "2.6 hash-guard sentence missing" | bytes equal |

Final file hashes: `docs/process.md` `2caf95261d8567f1…`, `docs/templates/seat-brief.md`
`03cb453e7c1ccbd8…`; `git show HEAD:docs/process.md | shasum -a 256` gives the same `2caf9526…`, so the restored
working tree equals the commit.

### Step 4 — diff read against R10/AC17: **done, 45/45 checks pass**

`…T125658Z-review-r10-4.out` (`review_r10.py`) asserts, and all pass: all six plan blocks verbatim; the permitted
sentence once and as its own line; every §2.18/§2.21/§2.22 replacement in its exact wording with the old wording
gone; rules numbered 1..34 with no 42/51/52/53; and these R10/AC17 preservation points — §2.12 reviewed-hash
record and the launch hash test, §2.18 guard refusals, `model-separation`, `no-first-pass`, `claude-after-ok`,
`claude-two-blocks`, `no-project`, the metrics `Override` column, background launching, the §2.6 hash-guard
pointer, the P4-inactive boundary, "no manual mark/owner pass/force/override", account-a `CLAUDE_CONFIG_DIR`
unset, and the manual record explicitly not `containment=pass`. AC17's two document reads therefore hold: the
template has the exact permitted line plus self-contained guidance and no in-tree temporary-root instruction;
`docs/process.md` distinguishes the pre-PX8 manual check from active P4, transfers stdin ownership, keeps hash
guards and unrelated rules, and does not treat the B/C proposal as scope.

### Step 5 — commit: **done** (`b6d7028`, subject exactly as the plan expects); Task 8 **not started**.

## 3. Focused-run test count

`test_preflight.py`: **4 tests, OK** (`Ran 4 tests in 0.451s`). Discovery IDs on this tree: **835**
(`.devrun/pf/facts/task-7/discovery-835.txt`, counted by `…T124934Z-discovery-count.*`), matching the plan's
B+17 = 835; this task adds and removes none.

## 4. Writes outside the copy/TMPDIR

**None from this run.** Check (`…T125400Z-outside-writes.*`, `outside-writes.sh`): files newer than the run-start
stamp at `/private/tmp` depth ≤ 3 and at `$HOME` top level, excluding the writable root and the named TMPDIR.
Hits, each attributed and none written by me:

- `/private/tmp/px8-d7/**` (incl. `tmphf1awf_a/state.db*`, `mut7/round-1/*`) — the parallel `px8` slice's track
  on this host; `ps` shows its live `seat-run` (slice `px8`) and a running `S-845` suite from that track.
- `/private/tmp/claude-501/bash-edit-diff/…`, `/private/tmp/cc-socks` — the harness's own files (mtime 19:42 and
  19:49, before/independent of my commands); `/private/tmp/claude-501` itself is the harness scratchpad parent.
- `$HOME` top level: `~/.claude`, `~/.claude-b`, `~/.tmux` — harness/CLI state, not written by my commands (my
  only writes are under the copy and `$TMPDIR`; no `cp`/redirect in any recorded `.cmd` targets them).

My own writes: the copy (`docs/process.md`, `docs/templates/seat-brief.md`, `.devrun/pf/{dev,facts,progress.md,
plan-ambiguities.md}`) and `$TMPDIR` (`verify_blocks.py`, `count_ids.py`, `discovery-task7.txt`, `old-process.md`,
`run-stamp`). Every recorded command's stdout/stderr/`.cmd` goes under `.devrun/pf/dev/`. `BRIEF.md` remains
untracked and unmodified.

## 5. Mistakes I made in this run

1. **Rule 26 edited twice, wrong final state.** I first replaced only the trailing clause, then "restored" the
   summary with a stray capital letter, then removed it — leaving the old `Rule unchanged (write only inside the
   copy);` summary gone, which contradicted my own recorded choice. I caught it while comparing the committed
   `HEAD:docs/process.md` with the diff, and re-applied the intended single replacement (whole final sentence,
   both clauses) with a byte check; the committed file is correct. The intermediate M30 runs (`…T124909Z`,
   `…T125023Z`) were taken on the earlier text; `…T125708Z-committed-M30.*` is the run on the committed bytes.
2. **Red-gate wrapper failed once.** My first `record.sh` call with a `sh -c` quoting error exited 2 with
   `unexpected EOF while looking for matching '"'` (`…T124816Z-red-old-sentences.*`). It wrote nothing; I replaced
   it with the `red-old-sentences.sh` script and re-ran (`…T124833Z-…`, exit 0). The evidence file from the failed
   attempt is kept rather than deleted.
3. **`save_old_sentences.py` was referenced before it existed** (first `…T125219Z-save-old-sentences.*` exited 2
   with `can't open file`), because I wrote the record call before writing the script. Re-ran after writing it
   (`…T125236Z-…`, exit 0).
4. **`review_r10.py` had two wrong assertions at first**: I guessed 6 diff hunks (actual 14) and later ran it after
   the commit, when `git diff` is empty (0 hunks). Both were my check-script bugs, not document defects; the final
   script diffs `HEAD~1..HEAD` and asserts the 14 observed hunks. Both failing outputs are kept
   (`…T125046Z-review-r10.*` 44/45, `…T125615Z-review-r10-3.*` 43/45) next to the passing
   `…T125658Z-review-r10-4.*` (45/45).
5. **Plan-ambiguity note 2 was stale** after fixing mistake 1; I rewrote both the note in
   `contradictory-old-sentences.md` (regenerated by `…T125615Z-regenerate-old-sentences.*`) and the matching
   `review_r10.py` assertion so they state the final choice.
6. Not a mistake but worth naming: the brief's `DONE.md` lives in the writable root and is deliberately not
   committed (it is the report file, and the plan expects the pm to commit its own task records).

OK
