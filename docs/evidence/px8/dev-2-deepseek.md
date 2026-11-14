# PX8 Task 2 — developer seat report

Plan: `docs/plans/2026-10-18-anjir-px8.md` **revision 5**, Task 2 ("Compile one policy into canonical grants
and backend arguments"). Spec: `docs/specs/2026-10-17-anjir-px8-design.md` revision 4. Start HEAD `8c11751`
(branch `px8`, the brief's copy). Task 1 closed (`docs/evidence/px8/cr-1-pm-answers.md`).

Environment, measured in this run, not extrapolated: brief interpreter `/Users/user/.anjir/venv/bin/python`
**3.12.14**; `python3` on PATH **3.15.0**; `TMPDIR=/private/tmp/…/scratchpad/dev-px8-2-tmp`, and
`git -C "$TMPDIR" rev-parse --show-toplevel` fails (outside every git tree, process rule 52). Every command and
its output is under `.devrun/px8/dev/` as a `<UTC ts>-<label>.{cmd,out,err,rc}` quadruple (driver
`.devrun/px8/dev/run.sh`); mutation scratch under `.devrun/px8/facts/task-2/mutations/`.

---

## 1. Commits

| sha | subject | content |
| --- | --- | --- |
| `4617dfc` | `test(px8): reuse the full historical v2 ledger fixture in the installed-v2 carrier` | brief step 0 (`cr-1-pm-answers.md` item 2) |
| `22482f8` | `feat(px8): compile repository write policy` | the plan's Task 2 expected subject: policy JSON, `seat_sandbox.py`, `test_seat_sandbox.py`, the two carrier files |
| `f38897c` | `docs(px8): Task 2 mutation evidence and survivor dispositions` | `docs/evidence/px8/dev-2-mutation/` |

No push and no other remote action. `git status --short` excluding `.devrun/`: `?? BRIEF.md`, `?? DONE.md`
(both seat artefacts, not committed; `.devrun/` is in `.gitignore`).

## 2. Step-by-step

### 2.1 Plan anchors re-recorded from this tree before use

`docs/evidence/px8/dev-2-mutation/plan-anchors.txt` (`nl -ba` snapshots taken at `4617dfc`):

| Plan anchor | State at `8c11751` | Choice |
| --- | --- | --- |
| `anjirlib/core/context.py:30-45` | matches (`_encode_cwd` at 33, `transcript_path` at 43-45) | used as written |
| `anjirlib/core/refresh.py:136-137` | matches (`_derived_log` at 136-137) | used as written |
| `tests/test_context.py:218-227` | matches (`test_encode_cwd_and_transcript_path_are_exact`) | used as written |
| `tests/test_refresh.py:172` | matches (the `derived` lambda in `test_c1_…`) | used as written |
| `tests/test_seat_runs.py:50-57` (step 0) | **drifted**: those lines are the `old_ddl` string; the `installed-v2` branch begins at 55 | edited the `installed-v2` branch itself and recorded the drift in `.devrun/px8/plan-ambiguities.md` |

### 2.2 Brief step 0 — test-only commit, suite stays 820

`tests/test_seat_runs.py` now imports `old_ledger` from `tests/test_seat_reports.py` and builds the
`installed-v2` fixture from the full historical v2 shape (18-column `seat_runs` **plus** the historical
`projects`/`sessions`), asserting `{"projects","sessions","seat_runs"} ⊆ tables` and no `seat_write_reports`.
`U test_seat_runs.py` → `Ran 12 tests`, `OK`; full suite → `Ran 820 tests`, `OK`.

### 2.3 Brief step 1 — full suite first, before any change

`.devrun/px8/dev/20261018T231601Z-01-baseline-full-suite.*`:
`Ran 820 tests in 184.900s`, `OK`, exit 0 — the expected `Ran 820`, `OK`.

### 2.4 Brief step 2 — Task 2 as the plan says

**Failing tests first.** `U test_seat_sandbox.py` before the module existed:
`ModuleNotFoundError: No module named 'anjirlib.core.seat_sandbox'`, `Ran 1 test`, `FAILED (errors=1)`, rc 1
(`…-04-U-test_seat_sandbox-red.*`). That is the plan's "expect import failure".

Then the code, in the plan's own order (policy JSON → module → carrier extensions), with the focused commands
re-run at each step; the intermediate red/green rounds are all retained (`…-05-` … `…-40-`).

**Plan step list, as executed:**

| Plan step | State | Evidence |
| --- | --- | --- |
| Five failing methods + subtests for every §5 entry/rejection (decimal-only pid pattern, null VPS grants, absent-dir ownership/mode, no chmod of existing dirs, escaping, symlink cwd with `.`/`_`/space, clone vs linked worktree `.git`, deterministic hash; no shell/env expansion, no home bind, no file bind, no private tmpfs; Claude permission mode, Codex danger-full-access/conflicting, Pi options before the prompt separator, alternate-home diagnostics, all forbidden Pi equals/combined resume forms) | **done as written** | `tests/test_seat_sandbox.py`, 5 methods, ~120 subtests; red run above |
| `load_policy`, `expand_policy`, `policy_hash`, `validate_harness`, `provision_grants`, `mac_profile`, `vps_argv` with the stated expanded-dict keys, canonical sorted compact UTF-8 JSON hash, `AnjirError(code=2)` | **done as written** | `anjirlib/core/seat_sandbox.py` |
| `RuntimeRoots` / `runtime_roots(platform)` with exactly the spec §6/§14 defaults and no env/config override; tests patch it below TMPDIR; unit text assertions verify the production defaults without touching them; absence of writes at production roots; M9 bypasses each seam | **done as written** | `runtime_roots`, `area_path`, `control_path`, `write_profile`; subtests "production defaults are spec §6/§14", "patched roots and no production writes"; M9g/M9h/M9i/M9j/M9k/M9l |
| JSON with all and only §5/§13 entries, literal `{id,kind,path,shared,vps_grant}` and top keys `version,harnesses,shared_cache,pm`; Mac-only PM path selection and VPS Trash replacement by reserved entry id (no JSON platform key); cwd/area/dev/control/resume and exclusions generated separately; absent dirs 0700; ownership/symlink rejection; shared mkdir report candidates; exact §6 profile and §7 argv/trace flags; final git/anjir-home/control denies override broader rules; null grants never widened | **done as written** | `anjir/lib/core/seat-write-list.json`, `expand_policy`, `provision_grants`, `mac_profile`, `vps_argv`; M5*/M7*/M8* |
| `deployment_policy_hash(policy)` = SHA-256 of canonical JSON of the validated **unexpanded** policy, run-independent; status `write_list_hash` carries it, ledger `write_list_hash` stays `policy_hash(expanded)` and is never compared with status; key-order stability, changed-policy invalidation, two run areas → identical deployment hash and distinct ledger hashes | **done as written** | `deployment_policy_hash`, `policy_hash`; subtests "key order stability", "changed policy invalidation", "deployment hash is run independent", "hash covers platform, exclusions and version" |
| Rename `_encode_cwd` → `encode_cwd` (no alias), `os.path.realpath` at `transcript_path`, `refresh._derived_log` and the compiler; extend the existing context method with both callers and a symlink realpath; add the same symlink `_derived_log` subtest beside `tests/test_refresh.py:172`; update literal refresh expectations only where realpath changes them | **done as written** (no literal expectation changed — `/work/a.b` has no symlink, so realpath is idempotent) | `context.encode_cwd`, `context.transcript_path`, `refresh._derived_log`, `expand_policy`; M4a-M4e |
| `U test_seat_sandbox.py`, `U test_context.py`, `U test_refresh.py`, mutations, S (825), frozen checks | **done** | §3 and §4 below |

### 2.5 Recorded choices where the plan left a detail open

All are listed in `.devrun/px8/plan-ambiguities.md`; the two that matter most:

* **Decimal-only pid pattern without a new JSON key.** Spec §5 constrains the star of `{tmp}/claude-*-cwd` to
  decimal digits but §5 also forbids inventing an unapproved JSON platform/type key. Chosen: select that entry
  structurally by its final component (`DECIMAL_PID_PATTERNS = {"claude-*-cwd"}`) in the compiler. M7f kills it.
* **Ownership refusal needs a seam.** A foreign-owned directory cannot be created as uid 501, so M9's
  "skip owner check" would be unobservable. Chosen: one private seam `_owner_uid(path)` patched by the carrier;
  no production behaviour is added for tests. M9b kills it.

## 3. Focused commands, suite and frozen items

| Command | Result | Evidence |
| --- | --- | --- |
| `U test_seat_sandbox.py` | `Ran 5 tests`, `OK` | `…-40-U-test_seat_sandbox.*` |
| `U test_context.py` | `Ran 31 tests`, `OK` | `…-28-U-test_context.*` |
| `U test_refresh.py` | `Ran 12 tests`, `OK` | `…-29-U-test_refresh.*` |
| `U test_seat_runs.py` | `Ran 12 tests`, `OK` | `…-30-U-test_seat_runs.*` |
| `U test_seat_reports.py` | `Ran 2 tests`, `OK` | `…-31-U-test_seat_reports.*` |
| `U test_outbox.py` (frozen F9 whole-suite patch-target scanner reads every test file) | `Ran 45 tests`, `OK` | `…-13-U-test_outbox.*` |
| S, brief interpreter 3.12.14 | **`Ran 825 tests in 187.140s`, `OK`, exit 0** | `…-41-FINAL-suite.*` |
| S, `python3` 3.15.0 | **`Ran 825 tests in 190.724s`, `OK`, exit 0** | `…-35-python3-suite.*` |
| S after both commits | **`Ran 825 tests in 186.734s`, `OK`, exit 0** | `…-43-postcommit-suite.*` |
| `scripts/verify_frozen_items.py` | `OK: 15 frozen items byte-identical to e0129c1`, exit 0 | `…-42-FINAL-frozen.*`, `…-44-postcommit-frozen.*` |
| `scripts/traceability.py SPEC PLAN` | `OK: 20 requirements, 20 criteria, 20 tasks`, exit 0 | `…-34-traceability.*` |

`825 = 818 + 7`, exactly the plan's cumulative figure (+5 this task). Discovery check: `test_seat_sandbox`
**5** methods (`test_harness_options`, `test_mac_profile`, `test_policy_expansion`, `test_policy_schema`,
`test_vps_argv`); `test_context` stayed **31**, `test_refresh` stayed **12**, `test_seat_runs` stayed **12**,
`test_seat_reports` stayed **2** — no method added to or removed from an existing carrier.
`git status --porcelain -- testdata docs` is empty for fixture/snapshot edits.

## 4. Mutations

Full table and dispositions: `docs/evidence/px8/dev-2-mutation/DISPOSITIONS.md` (committed at `f38897c`), with
the per-edit JSONL records, the edit lists, the driver and the mutmut survivor sets.

### 4.1 Manual rows (class (b): `seat_sandbox.py`, `seat-write-list.json`, the carrier test files)

**105 independent edits, 105 killed, 0 survived; 105/105 restores byte-identical; 105/105 post-restore reruns
exit 0.** Procedure per §2.3: save bytes → one edit (anchor asserted to occur exactly once) → focused `U` →
restore by file write (never `git checkout`) → identical rerun.

| Plan row | Edits | Killed |
| --- | --- | --- |
| M4 | 9 | 9 |
| M5 | 21 | 21 |
| M6 | 16 | 16 |
| M7 | 19 | 19 |
| M8 | 26 | 26 |
| M9 | 17 | 17 |
| M28 | 3 | 3 |

### 4.2 Class-(a) mutmut (`context.py`, `refresh.py`)

Scratch copies under `$TMPDIR/mutmut/task-2/{context,refresh}/` with the plan's exact four-line
`[tool.mutmut]` block; `uvx --offline --python 3.12 --with pytest mutmut==3.8.0 run` then `… results` (both
exit 0; `--offline` proves the local cache, no network). The unchanged base `8c11751` was run with the same
blocks for comparison.

| Module | mutants | killed | survived | timeout |
| --- | --- | --- | --- | --- |
| `context.py` (task) | 248 | 243 | 5 | 0 |
| `context.py` (base) | 247 | 242 | 5 | 0 |
| `refresh.py` (task) | 1122 | 1080 | 41 | 1 |
| `refresh.py` (base) | 1121 | 1079 | 41 | 1 |

Survivor sets are **identical** to the base (`diff` empty) and **no survivor is in a function PX8 changed**:
`_derived_log` is mapped with 4 tests, `context.encode_cwd`/`transcript_path` with 24 each, and every mutant of
those three is killed. Disposition of all 46 survivors:
`pre-existing carry-over: exercised, unchanged property` (each with its base result and diff). **No new-code
carry, and no use of the `new-code carry: unreachable from every production caller` class.**

Two superseded mutation rounds are retained under `.devrun/px8/facts/task-2/mutations/` and **not** counted: a
`tmpfs`-substring test flake in `M8c`'s rerun, and a pre-`assert_refused` round whose failures were
`KeyError`/`IndexError`. Both are described in `DISPOSITIONS.md` §1.

## 5. VPS dev gate for the pm (not run by me)

The plan's Task 2 is `Host: both`. I ran only the Mac steps. The pm's VPS dev gate, as the plan names it
(Global Constraints + PM transport prerequisite + §2.16), is:

1. Transfer, by the pm only, over authorized `vps-dev`: `git bundle create "$TRANSFER/px8.bundle" HEAD < /dev/null`
   from the source, then `scp "$TRANSFER/px8.bundle" "vps-dev:$REMOTE_TRANSFER/" < /dev/null`; on the idle dev
   clone `git -C "$VPS_ROOT" fetch "$REMOTE_TRANSFER/px8.bundle" HEAD < /dev/null` and
   `git -C "$VPS_ROOT" merge --ff-only FETCH_HEAD < /dev/null`. Expected: matching HEAD, no merge commit.
2. Confirm prerequisites and the pinned master gate pair still apply (unchanged by this task, which touches no
   shell script): `sh .devrun/px8/pm-master-gate/gate.sh px8 "$PX8_SCRATCH" HEAD 825 < /dev/null` from the
   task worktree root, with `PX8_SCRATCH` an existing pm-owned directory. Expected `RESULT: pass`, exit 0,
   `Ran 825`, `OK`.
3. The suite on the VPS as **dev**, no sudo, `TMPDIR` outside every git tree (process rules 20/29/52/53):
   `/Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests < /dev/null` — on the VPS
   the brief interpreter is that host's own venv python; record both `-V` results. Expected `Ran 825`, `OK`,
   exit 0.
4. Frozen items: `"$PY" -B scripts/verify_frozen_items.py < /dev/null` → exit 0, `OK: 15 frozen items`.
5. No VPS-native backend is exercised by Task 2 (Tasks 3/4 own `sandbox-exec`/`bwrap`/`strace`), so the VPS
   gate here is the portable suite + frozen items + the master containment gate, exactly as the plan states
   for a task whose host is "both".

## 6. Mistakes I made in this run

1. **I wrote a stray file to `/tmp`.** While inspecting mutmut output I ran `… > /tmp/x 2>/dev/null`; that is
   `/private/tmp/x`, against the brief's "never write to `/tmp` or `/private/tmp` directly". I moved it to
   `~/.Trash/px8-dev2-stray-x-20261018T235657Z` in the same minute (never `rm`) and `/private/tmp/x` no longer
   exists (`ls` → `No such file or directory`).
2. **I did it a second time.** I redirected a generated mutation table to `/tmp/table.md` and then moved it to
   `$TMPDIR/mutation-table-20261019T002034Z.md`; `/private/tmp/table.md` no longer exists. Both strays were
   scratch output only, no repository or other owner's data was touched. I have no third occurrence.
3. **My first per-edit test carriers produced non-assertion failures for three edits.** `M6a`/`M6o`/`M9p` died
   with `KeyError` and `M6d` with `IndexError`; `M9e` died with `PermissionError: /dev`. A kill must name the
   property, so I changed the carriers (a shared `assert_refused` helper asserting type+code first; a recorded
   `os.chmod` seam) and also fixed a real ordering bug the mutation exposed in `_validate_codex` (the
   missing-option branch read `values[0]` before the conflicting-option branch). All five are killed now.
4. **A test asserted `"tmpfs"` as a substring of the whole profile text**, so the random TMPDIR name
   (`…/tmpfs1x69jp/…`) failed the rerun of `M8c`. I replaced it with an assertion on the actual rule
   (`(allow file-write* (subpath "/private/tmp"))`), and the whole round was re-run. The superseded round is
   retained, not counted.
5. **`M5c`'s anchor took three attempts** because the entry is the last in its array (no trailing comma). The
   driver refuses an anchor that does not occur exactly once, so no partial edit was ever applied; only the
   final round is counted.
6. **One `bash` heredoc with `< /dev/null` silently did nothing** (the redirect replaced stdin, so the script
   body never reached Python). I noticed the anchor still failed and used the `edit` tool instead; recorded here
   because the empty output could have been misread as success.
7. **I ran `python3 -m py_compile`**, which writes `__pycache__/` under `anjirlib/` and `tests/`. Those paths
   are gitignored and inside the writable root, but they are not evidence files; no `git add` included them.

## 7. Verdict

Task 2 Mac steps done: the five AC4 methods red-then-green, the one policy file and the compiler implemented as
the plan and spec §5-§7 say, the two existing carriers extended with symlink-realpath subtests (no new
methods), 105/105 manual edits killed with byte-identical restores, class-(a) mutmut re-measured with zero
new-code survivors and every survivor an identical base carry-over, frozen items unchanged, suite `Ran 825` /
`OK` on both interpreters including after the commits, and Task 3 not started. The plan's VPS dev gate is the
pm's step and is listed above.

OK
