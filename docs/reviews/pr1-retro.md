# PR1 retro (developer seat report, 2026-10-01)

Written by the developer seat from the PR1 record set: the spec `docs/specs/2026-09-30-anjir-pr1-design.md` revision
1.3, the plan `docs/plans/2026-10-01-anjir-pr1.md` revision 5, `docs/intent/pr1.md`, the 2026-10-01 PR1 rows of
`docs/decisions.md`, the review and QA facts `.devrun/pr1/facts/fp-3.md`, `cr-1.md`, `cr-2.md`, `cr-3.md`,
`qa-1.md`..`qa-4.md`, `qa-suite-run.txt`, the spike and live records `.devrun/pr1/facts/spike-exit-clear.md` and
`live-acceptance.md`, the mutation records `.devrun/pr1/facts/mutmut-context.txt` and `mutmut-refresh.txt`, the
progress trail `.devrun/pr1/progress.md`, and the slice commits `22a2819..1856df0` (read-only `git log`). The pm
owns the release commit, the PR and the tag. Facts are cited to their source; anything the record does not settle
is marked uncertain. The pm corrected six statements after the developer run (S1 dialog answer, closure of N1-N5,
QA model, the closed S1 test session, plan review and dry run lists).

## Summary

- PR1 is the `anjir refresh` slice: one command lets the pm seat replace its own session (write the handoff, offer
  the pm seat, start a detached relay that ends the session in its own tmux pane, start the successor and wait for
  accept), refuses (exit 3) while a background job the session started is still running, and `--wait` waits for
  them. It also closes the 43 mutmut survivors of `anjirlib/core/context.py` and points the PX2 gate refusal at
  the command (spec `docs/specs/2026-09-30-anjir-pr1-design.md`; intent `docs/intent/pr1.md`).
- Version class: minor (a new CLI command). Expected `<VERSION>` 0.19.0, one minor step above the highest local tag
  `v0.18.1` (PS); plan Global Constraints.
- Branch `pr1`, worktree `~/work/worktrees/anjir/pr1`. Base master with PS (0.18.1); the development range is
  `22a2819..1856df0`. Test counts: 665 on the 647 base; rebased on the PS 670 base the suite grew 670 → 688
  (18 new test methods: 12 in `tests/test_refresh.py`, 6 in `tests/test_context.py`); `.devrun/pr1/progress.md`,
  `qa-suite-run.txt` (`Ran 688 tests`, `OK`).

## Spike S1

Source: `.devrun/pr1/facts/spike-exit-clear.md`; the slice-end re-run is the "Slice-end repeat" section of
`.devrun/pr1/facts/live-acceptance.md`.

- First run (2026-10-01 09:19-09:24 WIB, before the first development commit `22a2819`, interactive Claude Code,
  Haiku 4.5, tmux windows `s1exit`/`s1clear`): `/exit` with a running run_in_background job (`sleep 601`) shows the
  "Background work is running" dialog; the default choice ("Exit and stop tasks") kills the job (`pgrep` -> none,
  window closed). Boundary: variant A, set `{SessionStart:startup, SessionStart:resume}`.
- `/clear` with a running job (`sleep 602`) does **not** stop it (`pgrep` still finds it, the status line still
  shows "1 shell"): the spec §4.8 A6 accepted false-pass gap holds.
- Chosen variant: A (`boundary: startup+resume`), which is what `refresh.BOUNDARY_HOOKS` implements.
- Slice-end repeat (2026-10-01 19:31-19:34 WIB, user ran both probes by hand after the auto-mode classifier denied
  the pm's `tmux new-window`): same result. `/exit` (job `sleep 601`, `pgrep` -> none, window closed) confirms
  variant A; `/clear` (job `sleep 602`, `pgrep` unchanged, window open) confirms the A6 gap. The "Background work
  is running" dialog appeared and the user chose "Exit and stop tasks" (user 19:39 WIB), as in the first run.

## Review and QA

Sources: `.devrun/pr1/facts/fp-3.md` (independent first pass), `cr-1.md`, `cr-2.md`, `cr-3.md` (code review, Opus),
`qa-1.md`..`qa-4.md` and `qa-suite-run.txt` (QA, Terra). Copilot review is not available since 2026-10-01 and was
replaced by the independent first pass (decision rows "Copilot review is no longer available" and "First-pass review
slot", `docs/process.md` §2.15).

- **Independent first pass (GLM 5.3 Flash), `fp-3.md`:** verdict **blocking** on a tree between F1 and F2 (a pm
  sequencing mistake: the first pass should see a finished tree). One blocking finding B1 (fix task F2 missing:
  undecodable stdin guard and best-effort `refresh_started` not implemented), one major M-A (no post-F1 mutmut rerun
  or gate) and two minors m-A (missing spec-named subTests) and m-B (timeout-mutant cause). The pm disposition at the
  end of the file closes all four on the delivered head 1856df0; none is a product defect of that head and none counts
  toward the §2.2 round cap.
- **Code review (Opus), three rounds, each `OK`:**
  - `cr-1.md` (round 1, `OK`): two major findings, M1 (relay sends `/exit` for an offer cancelled during the idle
    wait) and M2 (an uncontained `note()` failure aborts the relay after `/exit`), plus four minors. Both majors
    routed through the pm design review and the fix tasks F1 (d53a9ea) and F2 (7511965).
  - `cr-2.md` (round 2, `OK` after F1-F2): M1, M2 and minors m1-m4 closed; five new minors N1-N5 (a spec C11
    sentence, an `OSError` gap on the stdin read, an invariant wording in the decisions row, missing `show` diffs, a
    wrap issue). N1 and N5 closed by the spec author (80d26b0), N2 by F4 (1856df0), N3 by the decisions row "PR1
    code review round 2", N4 by the `show` diffs in `mutmut-refresh.txt` (`cr-3.md`).
  - `cr-3.md` (round 3, `OK`): round-2 findings N1-N5 all closed; no new finding. Spec revision 1.3 (051cec2,
    80d26b0).
  - Fix commits: F1 d53a9ea, F2 7511965, F3 f80960c, F4 1856df0.
- **QA (Terra), four rounds, final `OK`:**
  - `qa-1.md` (`OK`): every AC due at that time verified; no product defect. The Codex sandbox blocked local
    suite runs, so the pm gate evidence was the fallback.
  - `qa-2.md` (blocking): the full suite in the QA copy was `FAILED (failures=16, errors=52, skipped=2)`, not `OK`.
    The observed cause was the sandbox (TCP bind denied, `uv` cache under `$HOME/.cache/uv` denied), not `refresh`;
    the record still could not accept AC12 from that run.
  - `qa-3.md` (`OK`): AC2 accepted from the pm's evidence (the exact command in a detached copy at
    `1856df076b…`, exit 0, cross-checked against `gate-1856df076b9b-1.txt`, `Ran 688 tests`, `OK`).
  - `qa-4.md` (`OK`): corrected evidence (stdout and stderr captured apart, no `tail`) confirmed `python3 -m
    unittest discover -s tests -t tests < /dev/null` at `1856df076b…`, Python exit 0, `Ran 688 tests`, `OK`, no
    `FAIL:`/`ERROR:`; AC12 pass, no new defect.
  - The final verdict covers AC1-AC12 and AC15 pass; AC13 and AC14 were not yet due at that time (`qa-4.md`); they
    are due at this task (retro repeats S1 and L4; release records).

## Live acceptance

Source: `.devrun/pr1/facts/live-acceptance.md`. All runs use `python3 ~/work/worktrees/anjir/pr1/anjir.py refresh
...` (the installed wrapper runs the main checkout), against the live database `~/.anjir/state.db`; the installed
`anjir` is 0.18.1, without `refresh`.

- **Attempt 1 (15:21 WIB):** L5 **FAIL** — the first call was denied before it ran by the Claude Code auto-mode
  classifier ("[Tmux Self Drive]"); `anjir refresh` was not named in the user-level `autoMode.allow` rule. The pm
  did not work around the denial; L1, L4, L6 and L2, L3 were not run, and nothing ran against the live database.
- **Attempt 2 (17:48-17:52 WIB), after the user approved and the pm appended one `autoMode.allow` sentence:**
  - **L1: PASS** (17:49:10) — one run_in_background `sleep 240` job (bqxtis609): exit 3, the refusal head, the job
    line (kind=bash, start time, log path) and the manual-path line; already-ended jobs were not listed.
  - **L5: PASS** — every later `refresh` call ran with no classifier denial.
  - **L4: PASS** — run A listed 4 live jobs (bqxtis609 bash, bsjprnfv0 monitor, bma236hmi monitor, bmrfsk05c bash);
    after bma236hmi was stopped with TaskStop and bsjprnfv0 expired, run B listed only bqxtis609 and bmrfsk05c; exit
    3 both times.
  - **L6: PASS with one limit** — with a fixture `CLAUDE_HOME` whose transcript is at 60%, `anjir.py gate` printed
    the R9 line and exit 10; without the fixture exit 0 and no line. Limit: the git pre-commit hook runs the
    installed `anjir gate` (0.18.1, old text), so a real `git commit` shows the R9 line only after 0.19.0 is
    installed.
  - **L2: PASS** (17:51:43-17:52:29) — one real `refresh --wait 120` with a job still running: exit 0, handoff
    `w-ac7e46940875`, offer `h-3d5c54cc20c7`, relay started; the handoff body ends with the waited-jobs section and
    `- job br08s81bm kind=bash end=completed log=...`.
  - **L3: PASS** — the relay log shows all steps and `handover accepted by 17e5f3d9…`; `anjir status` shows the seat
    on the new native id in the same pane (`%12`) with model `claude-opus-5-5`; `anjir context` in the new session
    reports the same window (1000000); the new session received the handoff.
  - Database after L1/L4: no open offer for seat pm, no new handoff, 0 `refresh%` events.
- **Slice-end repeat (17:54 WIB, HEAD 1856df0):**
  - **L4 repeat: PASS**, same result as the first run. Run A listed 3 jobs, run B (after a TaskStop) listed 2, run C
    (after the expiry notice) listed 1; exit 3 each time; the refused runs wrote no offer, handoff or `refresh%`
    event. A different detail from the first run: the repeat is on the successor session (claude-17e5f3d9) after L2
    replaced the session.
  - **S1 repeat: DONE** (19:31-19:34 WIB, run by the user by hand) — same result as the first run (variant A for
    `/exit`, the A6 gap for `/clear`); see the Spike S1 section.

## Mutation evidence

Sources: `.devrun/pr1/facts/mutmut-context.txt` (module `anjirlib/core/context.py`) and `mutmut-refresh.txt`
(module `anjirlib/core/refresh.py`); mutmut 3.8.0 through `uvx --python 3.12 --with pytest mutmut==3.8.0`.

- `context.py`: first run 213 mutants, 205 killed, 8 survived, 0 timeout; last run identical. All 8 survivors are
  equivalent mutants with stated proofs (encoding `utf-8` -> `None`/removed/`"UTF-8"`; upper-case `sqlite3.Row` keys;
  `//` -> `/` bounded to the one `CONTEXT_WINDOWS` value 1000000); code review accepted every justification
  (`cr-1.md`, "Mutmut judgment"). The genuine gaps of the plan's Task 8 table (the two `env is None` survivors, the
  `_usage_record` filter `continue` -> `break`, the fail-open `XX` texts) are killed and absent.
- `refresh.py`: first run 1039 mutants, 989 killed, 49 survived, 1 timeout; the extra survivor
  `x__start_relay__mutmut_55` was a genuine gap killed by extending C9's exact reasons (no new method); the named
  rerun then 48 survivors + 1 timeout. After the review fixes a fresh full run at F4 (1856df0) gives 1071 mutants,
  1018 killed, 52 survived, 1 timeout (`x_relay_main__mutmut_69`); the 52 are the 48 older equivalents plus 4 new
  equivalents in the F1 offer re-read. The timeout is detected by reading (the C10 "facade arm" runs the real relay
  and the idle loop burns the runner timeout). Code review accepted the counts and each equivalence (`cr-1.md`,
  `cr-2.md`, `cr-3.md`).
- Ten R11 manual mutation rows (MT21, MT8, MT9, MT10, MT11, MT22, MT16, MT23, MT17, MT24) each `FAILED` when
  mutated and `OK` after revert; `refresh.py` restored byte-identical (`mutmut-refresh.txt`).

## Accepted gaps A1-A9

Source: spec §4.8 and `.devrun/pr1/facts/live-acceptance.md` (L3 and L6, which the spec names as the live checks for
A1, A4, A7 and A9).

- **A1** (socket removed on exit): held — L3's gone step turned false and the relay typed the launch in the same
  pane.
- **A2** (a resumed session's hook is named `SessionStart:resume`): no live contradiction observed; a wrong name only
  produces a false refusal, never a false pass.
- **A3** (a resumed background Agent writes no new start record): not exercised live; accepted gap under the
  honest-mistake model.
- **A4** (`-e` on `tmux new-window` supported by the host tmux): held — L2/L3's relay window started.
- **A5** (detached processes and unprobed background kinds are not detected): not exercised live; accepted gap.
- **A6** (`/clear` starts a new transcript under a new native id; jobs before it are not read): held — the S1 first
  run and the slice-end repeat both show `/clear` does not stop jobs, so the accepted false-pass gap stands.
- **A7** (the PM pane runs Claude Code under a shell that stays after `/exit`): held — L3's launch text reached the
  pane and the successor started.
- **A8** (a failed TaskStop's `message` does not start with `Successfully stopped task`): A8 itself was not probed
  live; the success-prefix path is covered by L4 (TaskStop-stopped jobs leave the list).
- **A9** (`claude --model <transcript model>` starts the same model with the same window): held — L3's `anjir context`
  in the new session reports window 1000000.
- Uncertain: A2, A3, A5 and A8's own premise are not settled by a live run in this record; they are marked as not
  exercised rather than confirmed.

## Carry-overs

- **BA note N6** (a non-empty `socket` whose file is missing reads dead before `/exit`; the stronger
  `adapters["claude"].is_alive(row)` check needs a spec change): the pm left it open as a pm choice
  (plan "Assumptions and risks"; `docs/decisions.md`). It stays open for a future slice.
- The L6 limit — the git pre-commit hook runs the installed `/Users/user/.local/bin/anjir` (0.18.1), so the R9
  line shows only after 0.19.0 is installed — is a release-install follow-up recorded in `live-acceptance.md`.
- The auto-mode `autoMode.allow` rule for `anjir refresh` is a user-level configuration change, not owned by PR1
  (spec §2; decisions row on the autoMode rule if present).

## Process lessons

Exactly the pm's five lessons for this slice.

1. Each review runs as one background command; the first pass runs only on a finished tree. In this slice `fp-3` ran
   between F1 and F2 and reviewed an intermediate tree, so its blocking finding described a tree that was already
   superseded — the pm records it as a sequencing mistake (pm disposition in `fp-3.md`).
2. Codex QA cannot run the full suite in its sandbox (`qa-2.md`: TCP bind denied, `uv` cache denied). The pm runs it
   in the QA copy, with stdout and stderr apart, never through `tail` (`qa-suite-run.txt` corrects exactly that: an
   earlier version piped through `tail` reported tail's exit code and test stdout as the summary).
3. `scripts/gate.sh`: `SCRATCH` is the session scratchpad and `OVERRIDE` is a bare file name in `facts/`
   (`docs/process.md` §2.16; the gate reports in `.devrun/pr1/facts/`).
4. The pm wrote `/private/tmp/x` by a stray redirect (removed with the user's OK) and printed the opencode service
   password from `~/.config/opencode/service.json` into its transcript (the user was told). Both are pm-lane slips,
   not product facts.
5. The auto mode classifier denied `anjir refresh` and later the S1 repeat (`[Tmux Self Drive]`): a user-level
   `autoMode.allow` rule was needed for `refresh`, and the user ran the S1 repeat by hand (`live-acceptance.md`
   attempt 1 and the slice-end repeat).

## Deviations

- Task 14's first mutmut run gave 49 survivors, not the plan's 48; the extra `x__start_relay__mutmut_55` was killed
  by extending C9's exact reasons per the plan's generic kill rule, no new method (`.devrun/pr1/progress.md`, Task 14;
  `mutmut-refresh.txt`). Code review accepted it.
- The Task 14 note first said "upper-case `sqlite3.Row` key 21"; the correct count is 23 (`cr-1.md` m3;
  `mutmut-refresh.txt`). The pm corrected the progress record.
- The plan's `-k test_c1` gives `Ran 4 tests` (the substring also matches c10-c12), not `Ran 1 test`
  (`.devrun/pr1/progress.md`, Task 14).
- Task 13's brief flow: an intermediate edit merged the C7 def line into C5 (Ran 11) before Task 13's recorded run
  (Ran 12) (`.devrun/pr1/progress.md`, Task 13).

## What the pm's own gates missed

- The first pass was started on an unfinished tree (between F1 and F2), which produced the `fp-3` blocking finding
  (pm disposition in `fp-3.md`; process lesson 1).
- The QA round-2 suite failure was a sandbox limit, not a defect; the pm gate evidence outside the sandbox settled
  AC12 (`qa-3.md`, `qa-4.md`, `qa-suite-run.txt`).
- The first version of `qa-suite-run.txt` piped the run through `tail`, hiding the real exit code and summary; it was
  corrected (the same file's trailing note; process lesson 2).

## Cost notes

- Seats and models (from the review/QA headers and `.devrun/pr1/progress.md`): plan author `claude-sonnet-5-5`
  (plan revision 5); plan review Opus (pr-1, pr-3, pr-4, pr-5); dry run DeepSeek V4.1 Flash (dry-1, dry-3, dry-4,
  dry-5);
  developer DeepSeek V4.1 Flash via opencode (Tasks 1-15, F1-F4); independent first pass GLM 5.3 Flash (`fp-3`);
  code review Opus (`cr-1`..`cr-3`); QA Terra (`qa-1`..`qa-4`).
- Uncertain: the record gives per-run files and commit times, not per-run token or duration metrics; exact run counts
  are inferred from the stored facts and briefs.

## Follow-ups

- Install 0.19.0 so the git pre-commit hook runs the new `anjir gate` text, then repeat one `git commit` with the
  fixture home (the L6 limit).
- BA note N6 (stronger liveness check) stays a pm choice for a future slice.

Never claimed: merge, tag or push. OK
