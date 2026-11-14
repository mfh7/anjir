# PF rule review: which pm rules a script can check (pm, 2026-10-18)

Owed to the user since 16:57 WIB ("review semua aturan mana yang bisa dicover oleh script untuk masuk ke pm-preflight"); first
item named by the user at 17:31 (context threshold). Sources read in this session: `docs/process.md` §2.22 rules 1-53 (branch
`px8`, the newest copy) and the pm's feedback memory index (`MEMORY.md`, feedback rows). Rule numbers below are §2.22 numbers;
memory rules are named by file.

Classes:
- **A — already in the approved PF checks** (P1-P4, `docs/intent/pf.md` "Checks").
- **B — new `seat-run` check** (same place as P1-P4: refuse the launch, record the refusal).
- **C — pm-side guard outside `seat-run`** (Claude Code hook on the pm's own commands, git hook, or `anjir` command). The pm makes
  these mistakes in its own shell or chat, so `seat-run` never sees them.
- **D — not script-checkable** (judgement, chat wording, order of work). Stays a written rule.

## A — covered by P1-P4

| Rule | Mistake | Check |
| --- | --- | --- |
| 20, 29, 52, 53 (TMPDIR part) | seat TMPDIR inside a git tree, in launcher or brief prose | P1 |
| 51; memory `feedback_fit_check_every_lane`, `feedback_zai_fit_check_before_run` | launch without quota fit | P2 |
| 15, 42; memory `feedback_no_run_on_changed_reviewed_input` | brief not stored, wrong head, changed input | P3 |
| 1, 7, 10, 21, 26, 53 (stamp part) | no containment between runs, shared stamp, noisy containment input | P4 (after PX8) |

## B — new `seat-run` checks (candidates)

| # | Rule(s) | Check | Effort (unmeasured) |
| --- | --- | --- | --- |
| B1 | 8, 24 | After the child ends, the brief's named report file (DONE.md, REVIEW.md, ...) or QUESTIONS.md exists in the copy; else the row gets `noresult`. Today only in launchers. | small |
| B2 | memory `feedback_pi_headless_explicit_model`, `feedback_opencode_stdin_devnull`, `feedback_opencode_standalone` | argv check: `pi -p` carries `--model` equal to `--model` of `seat-run`; `opencode run` carries `--standalone`; stdin of the child is `/dev/null`. | small |
| B3 | memory `feedback_glm_out_of_reviewer`, `feedback_plan_author_sol`, `feedback_no_sonnet_load_use_zai_glm`, `project_qwen_free_pilot`, `feedback_zai_peak_route_kenari`; PF intent 16:18 (no Claude seats) | model policy table per seat and lane: refuse GLM in reviewer seats, `:free` models on kenari, `zai/*` Mon-Fri 13:00-17:00 WIB, Claude seats where the slice forbids them. Table in `config.db`, changed only by the pm with a decision row. | medium |
| B4 | memory `feedback_reviewer_isolated_copy` | review, QA and dry-run seats refuse a cwd inside a slice worktree (`git worktree list`). | small |
| B5 | 16, 17, 28, 45 (b), 48 (b), 50 (a) | brief lint: every `path:line` anchor exists and the line is not blank or a comment; every hex hash of 7-40 chars resolves in the copy (`git cat-file -e`); the head named in the brief equals `--head`; `--slice` names a known slice. Catches stale hashes and dead anchors, not wrong facts. | medium |
| B6 | 2, 23, 1 (brief clause), 26 | brief lint: the brief contains the template's fixed clauses (no git undo, `progress.md` append-only, write only inside the copy). P1 already does this for the TMPDIR line. | small |
| B7 | 35 | for a developer seat whose task names a class-(a) module: the brief carries a `[tool.mutmut]` line. The commit-side half (no task commit without the mutmut result) is C5. | small |

## C — pm-side guards outside `seat-run`

| # | Rule(s) | Guard | Effort (unmeasured) |
| --- | --- | --- | --- |
| C1 | memory `feedback_measure_context_every_boundary`; user 17:31 | Claude Code `PostToolUse` hook on Bash commands containing `git commit`: runs `anjir context`, prints the %, and at >=20% blocks the next tool call with "refresh now". Hook blocking behaviour is unprobed (rule 32): a spike decides block vs. message. Also `seat-run` refuses when the launching pm's context is >=20% (needs the pm session id passed by the launcher). | small (hook) / medium (seat-run half) |
| C2 | 6, 22, 27, 43, 44 (a), 46 | `PreToolUse` hook on Bash: refuse a command containing `rm ` / `rm -` (as a word), `pkill -f`, `killall`, or a path under `/dev` in a cleanup; message: "mv to the Trash folder". | small |
| C3 | 39 | same hook: refuse a redirect or `tee` to `/tmp/` or `/private/tmp/` outside `/private/tmp/claude-501/`. | small |
| C4 | 33 | same hook: refuse `tmux kill-server` and any `tmux` command without `-f /dev/null -L` in a spike. | small |
| C5 | 35, 41, 50 (b) | git `pre-commit` on anjir branches: refuse staged paths under `.devrun/`; refuse a `docs/decisions.md` row without five cells; refuse a task commit (message `feat(<slice>): Task N`) without `.devrun/<slice>/facts/task-N*/mutmut*`. | small |
| C6 | 37 | Bash hook: warn on `ssh vps ` (not `vps-dev`) unless the command line carries `# elevated:`. | small |
| C7 | 45 (c) | `anjir refresh` refuses when the session's `CLAUDE_CONFIG_DIR` differs from the profile the `ANJIR_CLAUDE_COMMAND` launcher sets. | small |
| C8 | 14, 19, 25, 30 (gate part), 44 (b, c), 48 (a) | `scripts/gate.sh` itself: compare helper count to `Ran`; fresh clone; create SCRATCH; refuse while another seat-run suite is running; run both interpreters; print `python3 -V`; scan the default TMPDIR. Gate work, not pre-launch. | medium |
| C9 | 18, 32, 45 (b), 48 (c) (times in records) | `commit-msg` and pre-commit check on `docs/`: refuse placeholder times (`\d\d:\dx`, `~\d\d:\d\d`). Chat times stay D. | small |
| C10 | memory `feedback_no_decision_offloading` (7 repeats, last 2026-10-18 18:23-19:42: "OK Kimi?" after a guard refusal, chain idle ~80 min), `feedback_pm_keep_chain_running` | Claude Code `Stop` hook on the pm seat: when the turn's last message asks the user for approval or a choice (`setuju`, `mohon jawab`, `OK ...?`, `pilih`) and no seat run is active, block the stop with "act: user choice exists / guard remedy / plain retry". Fires every turn: spike first on a copy of the settings (rule: no hook straight into production). | small, spike first |
| C11 | §2.22 rule 55 (user 19:51) | `PreToolUse` hook on Bash: refuse a command that writes a file through heredoc (`<<`), `cat >`, `tee`, or Python `write_text`/`open(...,'w')`, with "use Write/Edit". Runs, reads and git pass. | small |

## D — not script-checkable

3, 4 (now handled by `run_in_background` + launcher stamps), 5, 9, 11 (seat behaviour; PX8 sandbox denies the writes), 12, 13,
31, 32 (mechanism claims), 34, 36, 38, 40, 47, 49; memory rules on reply language, plain words, options with effort and
pros/cons, staying on the asked scope, question is not approval, apologize and stop, no decision offloading, author not typist,
source check before send, replay design on data, verify peer model identity, pm owns cleanup, pm keeps the chain running.
Partial help only: rule 30 and 28 facts (B5 catches dead anchors, not wrong sentences).

## pm proposal

1. **C1 and C10 first** (context hook on commit; stop hook against routing questions), as one small separate change before the PF
   spec, because the user named both and both mistakes recur in the pm's own session, which `seat-run` never sees.
2. **PF v1 spec scope = P1-P4 + B1, B2, B4, B6** (small, mechanical, same refusal path). B3, B5, B7 are medium or need a policy
   table: PF v2.
3. **C2-C6, C9** as one "pm guard hooks" slice after PF (one hook script, many patterns); **C7** with backlog row 30; **C8** goes
   to the gate owner's next gate change.
