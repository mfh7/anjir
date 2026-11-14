# Phase durations per slice and recurring process problems (baseline for PX)

Written by the pm (session claude-056ffe1d), 2026-09-30, after F9 (0.17.1, PR #14). Intent: `docs/intent/px.md`.

## Method

- Active run time of headless seats (`codex exec`, `codex-p`, `claude -p`, `opencode run`), start to end, extracted
  from the Claude Code transcripts of the pm sessions with `docs/evidence/2026-09-30-phase-times/phase_times.py`
  and `phase_times2.py` (usage: `python3 phase_times2.py phase_times.py`; reads `~/.claude/projects/-Users-user-VSCode-anjir/*.jsonl`).
  Runs are classified by their output file name; parallel runs are counted as a union per phase.
- Gaps filled from the `Run hh:mm-hh:mm WIB` headers in `docs/reviews/*.md` and from Monitor timelines in the
  transcripts (F4/F5 and F7 developers were started with `nohup` and watched by Monitor). Values marked `~`
  come from headers written as `08:xx` or `2x`.
- F4-F8 reviewers were headless too (every review header says so). F4+F5 and F7+F8 shared spec/BA (and for
  F4+F5 plan and dry-run) runs with generic `s-*` names, so those are shown per pair.
- Idle time waiting for the user is excluded; the wall column includes pm coordination gaps.

## Active minutes per phase

| Slice | Spec+BA | Plan+review+dry run | Dev (initial) | Code review: rounds / review / fix / wall | QA | Wall start-end |
| --- | --- | --- | --- | --- | --- | --- |
| F3 | >=4 | 131 (5 plan revisions, 5 dry runs) | 17 | 1 / 1 / 0 / 1 | 9 | 00:20-03:16 |
| F4+F5 (pair) | 23 | 53 (plan 13, Opus ~18, dry 22) | 21 (parallel) | 1-2 / 4 / - / ~4 | 20 | F4 09:39-11:45; F5 to 14:19 (rebase) |
| F6 | 19 | 227 (dry 161 + 46) | 98 | 3 / ? / 10 / ? | 16 | 14:42-01:14 incl. an unexplained ~4 h gap |
| F7+F8 shared spec+BA | 49 | - | - | - | - | 05:13-06:05 |
| F8 | shared | ~43 (plan 4, Opus ~22, dry 19) | 14 | 1 / ~8 / 7 / ~12 | 11 | 05:13-07:08 |
| F7 | shared | ~49 (plan 10, Opus ~21, dry 28) | ~29 | 4 / ~48 / 18 + rebase 23 / ~180 | ~40 | 05:13-10:26 |
| F10 | 37 | 57 | 93 | 3 / 16 / 7 / 39 | 15 | 10:48-15:37 (PR #11 interleaved) |
| F11 | shared with F10 | 54 | 50 | 2 / 21 / 23 / 49 | 28 | 16:10-18:55 |
| F9 | 29 (incl. rev 4-5 amendment) | 55 | 25 | 7 / 67 / 158 / 260 | 16 | 23:31-05:52 |

F9 code-review detail: seven Opus rounds (~67 min), six developer fix runs (~158 min; one 68 min, one 39 min),
spec amendment + BA (~9 min), pm commits and host gates (~16 min). Rounds 1-5 were blocking on the static
patch scanner only; the product move was correct from `64990cc` (QA OK round 1).

## Findings

1. The bottleneck moved from plan to code review. F3/F6 spent the most on plan dry runs (131, 227 min); from F7 on
   plans took 43-57 min and code review grew (F7 four rounds ~3 h incl. rebase; F9 seven rounds 4 h 20 m).
2. Code-review cost is driven by rounds, and within rounds by fixes (F9: review 67 min, fixes 158 min).
3. Extra rounds in F6, F7, F10, F11 and F9 were almost all about patch scanners / structural tests, not product code.
4. Initial development was never the bottleneck (14-98 min) and got faster (F10 93, F11 50, F9 25).
5. Paired slices were efficient until a rebase (F4+F5 about 2 h for two slices; F7 lost ~23 min to the rebase on F8 plus later rounds).

Causes of the expensive slices:
- F3: five plan-review rounds, each finding issues introduced by the previous fix (F3 retro); every revision got a full literal dry run (17-34 min each). Lessons (author self-check, targeted re-review) cut later plans to 2-3 rounds.
- F6: the largest slice (first step (b) operation `register`, first whole-suite scanner); dry run rev 1 executed three commits with 20 mutations, each running the full suite on two interpreters (161 min); the developer stopped twice on kenari HTTP 502 and once on a rejected `cd tests`/`..` command, each recovered from tree state (F6 retro).
- F9: unbounded static-scanner requirement in spec §4; each Opus round found new Python forms; resolved by the runtime facade guard (decision 2026-09-30).

## Recurring process problems (all retros, decisions, roadmap changelog)

Collected by a read-only subagent and spot-checked by the pm. Citations: `fN` = `docs/reviews/fN-retro.md` line, `D` = `docs/decisions.md` line at 2026-09-30 06:46.

1. Release/version/rebase steps keep breaking: f3:24-25, f5:18, f4:19, f7:15-18, f8:14-15, D61/D63 (PR #11 0.15.2 -> 0.16.1), f11:157, f9 (bump + CHANGELOG atomic), f10:76 and f11:142-145 (Commit C rebase blocks). -> PX point 7.
2. Spec/plan revision 1 blocked in F7, F10, F11, F9; boundary ownership decided late (D21, D36, D39, D57, D68). -> point 8.
3. Developer-written retros carry copied or wrong facts corrected by the pm (f10:38-40, f11:42, f9 "only AF_UNIX" although the F9 plan line 7 allowed TCP-bind skips). -> point 9.
4. Skip of re-review / re-QA / new dry run decided ad hoc (D30, D32, D44, D59-60, D66, D70, D74). -> point 10.
5. Runs write outside the allowed tree (f4:23, f5:19, f6:66-72, f7:131-139, f11:42), recurring after D47/D48. -> point 11.
6. `CLAUDE_CODE_SESSION_ATTENDED` leak: 3 tests fail without `env -i` since F4 (f4:29, D22). -> point 12.
7. Carry-overs without owner or date (f6:97-98, D35, D53, D57, f6:89-92, f7:119-122, f8:88-91). -> point 13.
8. Green gates did not prove a guard; mutations needed stronger assertions (f5:24, f6:78-85, f7:104-107, f10:149-151, f11:166-167, f9). -> points 1, 2, 5.
9. Provider/quota exhaustion forced reviewer rerouting (f4:14,25, f5:20, f6:35-36, D61); handled by rerouting and `scripts/capacity.sh`. Unverified: whether the F3 `capacity.sh` jq bug on the Z.ai lane (f3:21) was fixed.
10. Already solved, no action: pm seat context loss and self-relay (D12, D15); docs in a follow-up PR (binding rule in the roadmap).
