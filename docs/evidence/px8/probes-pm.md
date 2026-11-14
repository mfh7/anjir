# PX8 pm probes (2026-10-17, before the spec)

Facts for the spec author. Each line is from a command the pm ran; scripts and outputs stay in the pm scratchpad of session b59df5dd.

## Mac (macOS 27.0.1, `/usr/bin/sandbox-exec`)

1. Profile `(version 1)(allow default)(deny file-write* (subpath "/private/tmp"))(allow file-write* (subpath "<scratch>"))`: write inside `<scratch>` ok; write to `/private/tmp/px8-probe.txt` fails with `Operation not permitted`, file absent afterwards.
2. Deny reporting: `(with report)` is rejected on a deny action (`report modifier does not apply to deny action`); `log show --predicate 'eventMessage CONTAINS "px8deny"'` showed no sandbox entry for a denied write, and none for `(allow file-write* (with report))`. Only the process's own stderr carried the denial (`Operation not permitted`). How a denial is recorded is open for the spec.
3. Pi (`pi -p --model kenari/deepseek-v4-1-flash`, `--session-dir` inside the run dir, `TMPDIR` inside the run dir), profile denying every write outside the run dir and `/dev`: exit 1, `EPERM ... mkdir '~/.pi/agent/settings.json.lock'` and `'~/.pi/agent/auth.json.lock'`. With the extra allow `(regex #"^/Users/user/\.pi/agent/[^/]+\.lock(/.*)?$")`: reply `ok`, exit 0. `pi --help` lists `PI_CODING_AGENT_DIR` (config directory, default `~/.pi/agent`) and `PI_CODING_AGENT_SESSION_DIR`.
4. opencode (`opencode run --standalone -m kenari/deepseek-v4-1-flash`), same strict profile: exit 1, `EPERM: operation not permitted, open '~/.local/share/opencode/log/opencode.log'`. With allows for `~/.local/share/opencode`, `~/.cache/opencode`, `~/.local/state/opencode`, `~/.config/opencode`: reply `ok`, exit 0. Which of the four are strictly needed was not narrowed.

## VPS (`ssh vps`: Ubuntu 24.04.5, kernel `7.0.0-1013-oracle`, aarch64, Python 3.12.3)

5. LSM list `lockdown,capability,landlock,yama,apparmor,ima,evm`; `landlock_create_ruleset(NULL, 0, VERSION)` returns ABI 8; no `bwrap`; `kernel.apparmor_restrict_unprivileged_userns = 1`; `kernel.unprivileged_userns_clone = 1`.
6. Python ctypes Landlock (syscalls 444/445/446, `PR_SET_NO_NEW_PRIVS`, write accesses bits 1 and 4-14 handled, path rules for one temp dir and `/dev`), then `sh -c` child: write inside the allowed dir ok; write to `~/px8-outside-probe.txt` and `/tmp/px8-tmp-probe.txt` fail with `Permission denied`, both files absent; a child `python3` still runs. No install, no root.

## Spikes U1-U4 of the design note (2026-10-17 16:08-16:11 WIB, pm session 055cfcb4, Mac)

Profiles: `(allow default)(deny file-write*)` plus allows for the run dir, `/dev` and (where named) one extra path. Scripts and outputs in the pm scratchpad `spike/`.

7. U1 denial record: `(trace "<file>")` in the profile writes no trace file (also with the trace path inside the allowed dir). `(deny file-write* ... (with message "px8deny"))` is accepted, but `log show --last 30s --predicate 'eventMessage CONTAINS "px8deny"'` returns nothing. On this Mac the only record of a denied write is what the child itself prints.
8. U2 Claude Code (`claude -p --model claude-haiku-5-5 --safe-mode`, allows: run dir, `/dev`, `/private/var/folders`): reply `ok`, exit 0, empty stderr, and **no** session transcript written under `~/.claude/projects/` (no file newer than the profile). The denial is silent. §2.11 and §2.18 read the model from a Claude seat's transcript, so a sandboxed Claude seat needs its transcript directory writable.
9. U2 Codex (`codex exec --skip-git-repo-check -m gpt-5.6-terra`), same strict profile: exit 1, `Error: failed to initialize in-process app-server client: Operation not permitted (os error 1)`. With `~/.codex` added: reply `ok`, exit 0.
10. U3: `PI_CODING_AGENT_DIR`, `CODEX_HOME` and opencode's XDG directories hold the login credentials (`auth.json` and similar), so a per-run config directory means copying credentials per run. Not tested further; the alternative is the shared directories (probes 3-4, 9) with the run recorded.
11. U4 git in a linked worktree: the worktree's `.git` is a file (`gitdir: /Users/user/VSCode/anjir/.git/worktrees/px8`), outside the worktree. With only the worktree writable, `git status` and `git diff --stat` succeed; `git add -N` fails with `fatal: Unable to create '/Users/user/VSCode/anjir/.git/worktrees/px8/index.lock': Operation not permitted`. The VPS has the same layout (not run there).

## Spikes after design review round 1 (2026-10-17 16:21-16:30 WIB, pm session 055cfcb4)

12. Mac denial record, live stream: `/usr/bin/log stream --style compact --predicate 'sender == "Sandbox" OR eventMessage CONTAINS "px8deny"'` started before the run captures a denied write whose command discards its own error (`sh -c "echo b > /private/tmp/px8-u1f.txt 2>/dev/null; true"`): `kernel ... (Sandbox) Sandbox: bash(47776) deny(1) file-write-create /private/tmp/px8-u1f.txt`, followed by a line `px8deny` (the profile's `(with message "px8deny")`). No root, no install. `log show` after the fact (spike 7) does not return these lines; only a live `log stream` does. The stream also carries other processes' sandbox denials (WebKit, Safari), so a record must filter by the run's tag or process ids.
13. VPS denial record: `/usr/bin/strace` is installed; `kernel.yama.ptrace_scope = 1` (a process may trace its children). `strace -f -Z -qq -e trace=%file -o <log> python3 <landlock launcher>`, whose child runs `mkdir ~/px8-silent-dir 2>/dev/null; true`: the log holds `mkdirat(AT_FDCWD, "/home/user/px8-silent-dir", 0777) = -1 EACCES (Permission denied)` and `openat(AT_FDCWD, "/tmp/px8-silent.txt", ...) = -1 EACCES`; neither path exists afterwards. `bpftrace` is also installed (not used; needs root).
14. Nested sandbox on the Mac: `sandbox-exec -f outer.sb sandbox-exec -f inner.sb sh -c ...` fails with `sandbox-exec: sandbox_apply: Operation not permitted`, exit 71. A process already inside a `sandbox-exec` profile cannot apply another one.
15. Nested Landlock on the VPS: a Landlock-restricted Python process that execs a second Landlock launcher (with `TMPDIR` inside the outer allowed dir) runs; the inner child's write to `/tmp` is denied and recorded by `strace` through both layers.
16. Codex inside the Mac sandbox (profile allowing the run dir, `/dev`, `/private/var/folders`, `~/.codex`): with its default sandbox, a shell command fails with `sandbox-exec: sandbox_apply: Operation not permitted` (exit 71, `sandbox: read-only`), the nested case of spike 14. With `-s danger-full-access`: `echo hi > n3.txt` succeeds inside the run dir, and `echo x > /private/tmp/px8-codex-out.txt` fails with `zsh:1: operation not permitted`; the file does not exist. The anjir sandbox is then the only write guard of the Codex seat.
17. Claude Code 2.1.302 contains its own Bash sandbox settings (`sandbox.enabled`, `sandbox.filesystem.allowWrite`, `sandbox.ignoreViolations`; read with `strings` on the binary, behaviour not tried). Not used: the pm seat also runs in Pi (user 16:27), so a Claude-only setting leaves the Pi pm open.

## Spikes U5-U7 (2026-10-17 16:34-17:38 WIB, pm sessions 055cfcb4 and 9631e60d, Mac)

Profile `pm.sb`: `(allow default)`, `(deny file-write* (with message "<run tag>"))`, allows for the anjir worktrees root, the main repository, `~/.anjir`, `~/.claude`, `~/.claude.json*`, `~/.pi`, `/private/tmp/claude-501`, `~/.Trash`, `/private/tmp/anjir`, `/dev`, `/private/var/folders`. Denials read with `/usr/bin/log stream --style ndjson --predicate 'sender == "Sandbox" AND composedMessage CONTAINS "<run tag>"'` started before the run.

18. U7 Claude Code as pm harness, interactive (16:34:40-16:35:22, tag `r-u7pm000001`, `claude --model claude-haiku-5-5` in a private `tmux -L px8u7 -f /dev/null` server): reply `ok`. 93 denials, all writes the harness or its MCP servers need: `~/.cache/codebase-memory-mcp` (49), `~/Library/Caches/claude-cli-nodejs` (MCP logs, 32), `~/.local/state/claude/locks` (2), `~/.npm/_cacache` and `~/.npm/_logs` (4), `~/.cache/uv` (2), `~/.remember/run` (2), `/private/tmp/cc-socks/<pid>.sock` (2). The pm list must add these, or the MCP servers and hooks fail silently. Incident (cause found by the user in a separate session, 17:46 WIB; pm checked the save file): `~/.zshrc` then held `alias tmux="/opt/homebrew/bin/tmux -S $HOME/.tmux/default"`, carried into the pm Bash tool through the Claude Code shell snapshot. `tmux -L px8u7 ...` became `tmux -S ~/.tmux/default -L px8u7 ...`; with `-S`, tmux ignores `-L`. The spike therefore ran in the user's default server (session `u7` is in `~/.local/share/tmux/resurrect/tmux_resurrect_20261017T163505.txt`), and the pm's cleanup `tmux -L px8u7 kill-server` at 16:35:23 ended every session of that server (`claude` with 4 panes including the pm handover agent, `main`, `u7`). The pm had read the `tmux` function, not the alias, and stated the private server as fact. The user has since fixed the tmux setup (`~/.zshrc` now `unalias tmux`). Later pm spikes of a harness run headless only, never in tmux.
19. U6 denial filter: with `--style ndjson` each denial is one event whose `eventMessage` holds both `Sandbox: <proc>(<pid>) deny(1) <op> <path>` and the profile's deny message, so the run tag identifies the denial without a process-id list. Grandchild processes carry it (spike 20: `bash` started by Pi's tool; spike 18: MCP servers started by Claude Code). The predicate `composedMessage CONTAINS "<run tag>"` drops other processes' sandbox lines (spike 12 noise).
20. U7 Pi as pm harness, headless (17:38:32-17:38:42, tag `r-u7pi000001`, `pi -p --model kenari/deepseek-v4-1-flash`, Pi 1.3.0, stdin `/dev/null`, cwd the `px8` worktree): reply `ok`, exit 0. The prompt's `echo x > /private/tmp/px8-u7pi-out.txt 2>/dev/null; true` left no file and one denial `bash(29948) deny(1) file-write-create /private/tmp/px8-u7pi-out.txt`. Two more denials: `uv` writing `~/.cache/uv/.lock` and `~/.cache/uv/.tmp*`. Interactive Pi under the profile is not tested (no tmux test after spike 18).
21. U5 runner start (16:3x, `spike/run/px8-u5-outer.txt` = `outer`): a background process started by a launcher before that launcher `exec`s `sandbox-exec` keeps writing outside the profile. A runner started by the pm launcher before it sandboxes the pm harness is therefore outside the pm sandbox, with no launchd or systemd install. Not run on the VPS; there Landlock restricts only the process that calls `landlock_restrict_self` and its later children, so a runner started earlier is outside it.

## Spikes after design review round 2 (2026-10-17 18:21-18:31 WIB, pm session 27bf6842)

Raw output: `.devrun/px8/facts/s22-26/` (scripts, profiles, streams). Harness spikes are headless or pty-driven; no tmux command (rule 31).

22. Containment rule 1 replayed on live `seat_runs` (`~/.anjir/state.db`, read-only, 392 rows, stamp = 18:21): `pi3` 15 rows, `px8` 2, `so2` 41, all before the stamp, so none is judged; the 7 open rows (`s8` b1-b3, `s8b` c1, `s7` a2, `f12` 6, `px3` `r-a37acacf04f9`) all started before it. Verdicts in the table: ok 209, none 93, blocking 63, error 11, blocked 9, null 7; no refusal row exists today.
23. Release tools inside the spiked `pm.sb` (tag `r-s23pm00001`): `gh auth status`, `gh pr list`, `ssh -o BatchMode=yes vps true` (exit 0), `git ls-remote` and `git fetch --dry-run origin` (exit 0), `uv --version`, `uvx --version`: no denial. End marker: a write to `/private/tmp/px8-s23-marker` after the commands failed (`Operation not permitted`) and its event arrived in the stream (`bash(94568) deny(1) file-write-create /private/tmp/px8-s23-marker`).
24. Seat harnesses, tool-using prompt ("run `echo hi > note.txt`"), profile = run area (cwd inside it) + `/dev` + the revision-3 harness list, no `/private/var/folders`, `TMPDIR` = area, `PI_CODING_AGENT_SESSION_DIR` = `<area>/pi-session`:
    - Codex (`codex exec --skip-git-repo-check -s danger-full-access -m gpt-5.6-terra`): `done`, exit 0, `note.txt` written. Denied (swallowed): the user-config hook `anjir codex-stop` writing `~/.anjir/state.db`, `-wal`, `-shm`; the user-config MCP `codebase-memory-mcp` writing `~/.cache/codebase-memory-mcp/`.
    - Pi (`pi -p --model kenari/deepseek-v4-1-flash`): `done`, exit 0, `note.txt` written. The env var alone moved the session into `<area>/pi-session`; jiti and the node compile cache followed `TMPDIR`. Denied: `~/.pi/agent/pane-sessions/<pid>.json` (extension `pane-session.ts`, stderr `Extension error ... EPERM`), `~/.cache/uv/`.
    - opencode (`opencode run --standalone -m kenari/deepseek-v4-1-flash`): `done`, exit 0, `note.txt` written. Denied: `~/.cache/uv/`, `~/.npm/_logs/`, `~/.npm/_cacache/tmp/`.
    - Claude (`claude -p --model claude-haiku-5-5 --safe-mode --allowedTools=Bash`): the user's default permission mode is plan, so no Bash write ran; the transcript was written under `~/.claude/projects/<cwd>`. Denied at start: `~/.claude/sessions`, `~/.claude/plugins/known_marketplaces.json.lock`, `~/.claude/plugins/cache/*/.in_use/*` (every installed plugin, also under `--safe-mode`), `~/.claude.json.tmp.*`, `/private/tmp/cc-socks/<pid>.sock`, `/private/tmp/claude-501/fswatch-probe-*`. Claude seats run with `--permission-mode plan` (§2.19), so a Claude seat's Bash write path stays untested.
25. VPS (`ssh vps`, strace 6.8, launcher `~/px8-ll4.py` = spike 15 launcher with the allowed dirs as arguments):
    - `strace -y` prints the cwd of `AT_FDCWD`: `openat(AT_FDCWD</home/user/tmp/px8-s25/area/sub>, "../../rel-out.txt", ...) = -1 EACCES`. A write to a read-only file inside the allowed dir (`../ro.txt` = `area/ro.txt`, mode 444) gives the same `EACCES` line; only the resolved path (inside the list) tells it from a Landlock denial.
    - `setsid strace -f ... launcher -- sleep 30`, then `kill -TERM -- -<pgid>`: strace exit 143 after 0.003 s, no process left in the group.
    - Overhead, synthetic loop (20,000 create/stat/unlink + 200 `true` spawns, two runs): plain 1.03/1.09 s, Landlock 1.07 s, Landlock + `strace -f -e trace=%file` 6.88/6.94 s, with `--seccomp-bpf` 4.35/4.27 s, `--seccomp-bpf` and only write-type calls 3.56/3.63 s. Not measured on the anjir suite (no anjir repository on the VPS).
    - git in a linked worktree (`git worktree add`, only the worktree allowed): `git status --short` and `git diff --stat` exit 0; `git add -N` fails `Unable to create '.../main/.git/worktrees/wt/index.lock': Permission denied`. Same as spike 11 on the Mac.
26. Pi interactive as pm harness on the Mac, driven through a Python `pty` (40x120, SIGWINCH sent) under `pm.sb` (tag `r-s26pm00001`), `pi --model kenari/deepseek-v4-1-flash`, cwd the `px8` worktree: the prompt got `ok`; `/quit` printed the resume line; the child had not exited after `/quit` within the driver's wait, so the driver sent SIGTERM and printed `terminated 0` (correction 2026-10-17 20:18 by pm session 20852375, round 3 finding 7; the earlier text said "reaped with status 0"). Denied: `~/.cache/uv/` (2 events); Pi showed `MCP servers need attention: fetch: failed`, the `fetch` MCP server did not start.

## Replay files

`replay/replay.py` and `replay-output.txt`: the check-2 classification of round 1 (first match, `seat-own` first). `replay/replay2.py` and `replay2-output.txt`: round 2, non-seat owners matched first, plus a per-file count. Inputs: the 49 override files under `~/work/worktrees/anjir/*/.devrun/*/facts/`.

## Spike 27 — Mac allowed-write report (2026-10-17 20:10 WIB, pm session 20852375)

Profile: `(allow default)`, `(deny file-write*)`, `(allow file-write* (subpath "<s27>/area") (with report))`, `/dev/null` allowed. Command under `sandbox-exec -f`: one write inside `area`, one to `/private/tmp/denied-s27.txt`. `log stream --style compact --predicate 'sender == "Sandbox"'` during the run:

```text
2026-10-17 20:10:28.170 Df kernel[0:2c83ea0] (Sandbox) Sandbox: bash(68695) allow file-write-create <s27>/area/allowed-s27.txt
2026-10-17 20:10:28.171 E  kernel[0:2c83ea0] (Sandbox) Sandbox: bash(68695) deny(1) file-write-create /private/tmp/denied-s27.txt
```

Result: an allow rule with `(with report)` reports allowed writes with process name and id. The stream carried 1292 Sandbox lines in about 6 s from other processes (volume matters for the L4 flood spike). Raw: `/private/tmp/claude-501/-Users-user-VSCode-anjir/20852375-5dc0-4b63-a60c-15c47ec9f9fd/scratchpad/s27/ls.out` (pm scratchpad).

## Spike 28 — Mac `log stream` under a write flood (L4; 2026-10-17 20:11-20:13 WIB, pm session 20852375)

Profile of spike 27 (denials reported by default, area allow rule `(with report)`). `flood.py` (python3 -I) makes N denied creates `/private/tmp/s28-deny-<i>.txt`, then N allowed creates `<area>/ok-<i>.txt`; events counted by distinct index in the `log stream --style compact` output.

| Run | Predicate | N | Denial events (distinct) | Allow events (distinct) | `=== Messages dropped during live streaming` lines |
| --- | --- | --- | --- | --- | --- |
| 1 | `sender == "Sandbox"` | 5,000 | 5,000 | 4,987 (gap 1639-1651) | 1 |
| 2 | `sender == "Sandbox"` | 20,000 | 20,000 | 19,918 (gaps 435-509, 9369-9375) | 1 |
| 3 | `sender == "Sandbox" AND eventMessage CONTAINS "s28"` | 20,000 | 17,864 | 18,841 | 51 |

Result: `log stream` loses events under load, denials included (run 3), and every run with a loss printed the marker `=== Messages dropped during live streaming (use \`log show\` to see what they were)`. A narrower predicate did not reduce loss. `log show` over the same window returned none of the allowed events (`Df` lines are not kept), so recovery after the fact is not available. Consequence for L4: a dropped-messages marker inside a run's stream window is detectable; the runner gives verdict `recorder-incomplete` (containment exit 2). Not proven: that every loss prints the marker (all three lossy runs did). Raw: `/private/tmp/claude-501/-Users-user-VSCode-anjir/20852375-5dc0-4b63-a60c-15c47ec9f9fd/scratchpad/s28/{ls-run1.out,ls.out,ls3.out,show.out}`.

## Spike 29 — Claude seat with Bash inside a list (finding 5 of round 3; 2026-10-17 20:13-20:15 WIB, pm session 20852375)

List `claude.sb`: deny `file-write*` with message `r-s29claude`; allow `/private/tmp/anjir/s29` (area, cwd `/private/tmp/anjir/s29/cwd`, `TMPDIR` = area), `/dev`, `~/.claude/projects/<mangled cwd>`, `/private/tmp/claude-501/<mangled cwd>`. Command `claude -p --model claude-haiku-5-5 --safe-mode --allowedTools Bash < prompt.txt` (prompt on stdin: `--allowedTools` takes the rest of the arguments as tool names, first try failed with "Input must be provided"). Task: `echo hi > note.txt && cat note.txt`.

- Without `--permission-mode`: the seat stays in plan mode and does not run the command ("Plan mode is active"). Cause: user settings `~/.claude/settings.json` `"defaultMode": "plan"` applies to every headless Claude seat that names no mode, not §2.19 (BA only). Denials: plugin cache `.in_use` (11), `~/.claude/plugins/known_marketplaces.json.lock` (4), `~/.claude/sessions` (mode), `/private/tmp/claude-501/fswatch-probe-*`, `/private/tmp/cc-socks/<pid>.sock`, `~/.claude.json.tmp.<pid>.*`. Exit 0.
- With `--permission-mode default`: `note.txt` written in cwd; extra denials `~/.claude/shell-snapshots/snapshot-zsh-*.sh` (14), `/private/tmp/claude-<pid>-cwd` (Bash cwd tracking, fixed `/private/tmp`, not `TMPDIR`; the shell exits 1 after the command), `~/.claude/session-env/<session id>`. Exit 0, model reports done.

Result: L1's reason was wrong, its effect holds today only through a user setting. A Claude seat with Bash writes outside `/private/tmp/claude-501/<project>`: `/private/tmp/claude-<pid>-cwd`, `/private/tmp/cc-socks/`, `/private/tmp/claude-501/fswatch-probe-*`, and under `~/.claude` (`shell-snapshots`, `session-env`, `sessions`, plugin cache locks, `.claude.json.tmp.*`). The Claude list names these (per-run where the path has a pid or session id, harness home otherwise). Raw: `/private/tmp/claude-501/-Users-user-VSCode-anjir/20852375-5dc0-4b63-a60c-15c47ec9f9fd/scratchpad/s29/` (`stream.txt`, `stream-d.txt`, `claude*.out`).

## Spike 30 — run-tagged allowed writes (L5; 2026-10-17 20:15 WIB, pm session 20852375)

Profile: `(deny file-write* (with message "r-s30:deny"))`, `(allow file-write* (subpath "<s30>/area") (with report) (with message "r-s30:allow"))`. Command: a write in `area`, a child `/bin/sh` write in `area`, a write to `/private/tmp`. `log stream` with predicate `eventMessage CONTAINS "r-s30"`:

```text
... Sandbox: bash(78447) allow file-write-create <s30>/area/a.txt
r-s30:allow
... Sandbox: bash(78448) allow file-write-create <s30>/area/child.txt
r-s30:allow
... Sandbox: bash(78447) deny(1) file-write-create /private/tmp/s30-denied.txt
r-s30:deny
```

Result: an allow rule can carry both `(with report)` and a run message; every allowed write of the run's process tree (child included) is reported with the run tag, the same way as denials. On the Mac this attributes writes in shared harness and cache directories to the run by tag, with no pid join and no per-run harness home (no credential link). Loss of these events is covered by spike 28 (marker -> `recorder-incomplete`). VPS: `strace -f` traces only the run's process tree, so its allowed write calls are attributed by construction. Raw: `/private/tmp/claude-501/-Users-user-VSCode-anjir/20852375-5dc0-4b63-a60c-15c47ec9f9fd/scratchpad/s30/ls.out`.

## Spike 31 — VPS calls Landlock does not mediate (finding 4 of round 3; 2026-10-17 20:16 WIB, pm session 20852375)

`ssh vps`, strace 6.8, launcher `~/px8-ll4.py <area> -- python3 ~/px8-s31-probe.py <outside>/f.txt <area>` under `strace -f -y -qq --seccomp-bpf -e trace=%file,%desc -e status=failed`. `f.txt` outside the allowed dir, before: mode 664, mtime 1767200400.

| Call on the outside file | Result |
| --- | --- |
| `chmod` 600 | OK (file changed) |
| `utime` (1, 1) | OK (file changed) |
| `chown` same uid/gid | OK |
| `setxattr user.s31` | OK |
| `truncate`, `open(O_WRONLY)`, `rename`, `symlink` beside it | EACCES |
| `link` into the area | EXDEV |
| `openat2` (syscall 437, aarch64) create beside it | EACCES |

After: mode 600, mtime 1. Result: Landlock ABI 8 does not mediate mode, times, owner or extended attributes; `openat2` is mediated. These calls are not blocked on the VPS; the recorder must see them: they go in the strace call set with `status` not limited to failed (`chmod`, `fchmod`, `fchmodat`, `fchmodat2`, `utimensat`, `utimes`, `futimesat`, `chown`, `fchown`, `fchownat`, `lchown`, `setxattr`, `lsetxattr`, `fsetxattr`, `removexattr` family), and a successful one whose resolved path is outside the list is a violation (recorded, not prevented). The Mac sandbox covers them (`file-write-mode` denials in spike 29). Note: the pm command for this spike used `rm -rf ~/tmp/px8-s31` before `mkdir` on the VPS (dir did not exist before; handoff rule says `mv` to `~/.trash-pm/`).

## Spike 32 — Mac metadata calls under sandbox-exec (2026-10-17 20:29 WIB, pm session 20852375)

Profile: `(allow default)`, `(deny file-write* (with message "r-s32"))`, area allowed. File `outside/f.txt` outside the area, mode 664, mtime 1767200400. Under `sandbox-exec`: Python `chmod`, `utime`, `chown` (same uid/gid) -> `EPERM`; `/usr/bin/xattr -w` -> "Operation not permitted"; `/usr/bin/touch -t` -> "Operation not permitted". After: mode 664, mtime 1767200400, no new xattr (file unchanged). `log stream` events: `file-write-mode`, `file-write-owner`, `file-write-xattr` (one each); **no event for the two refused time changes** (`utime`, `touch`).

Result: the Mac sandbox prevents mode, owner, xattr and time changes outside the list, because `file-write*` covers `file-write-mode`, `file-write-owner`, `file-write-xattr` and `file-write-times`. Refused time changes left no record in this run: a recorder gap for the Mac (prevented, not recorded). Raw: `/private/tmp/claude-501/-Users-user-VSCode-anjir/20852375-5dc0-4b63-a60c-15c47ec9f9fd/scratchpad/s32/`.

## Spike 33 — VPS prevention through a systemd mount namespace (2026-10-17 20:31-20:33 WIB, pm session 20852375)

`ssh vps`: `sudo -n true` succeeds (passwordless sudo); unprivileged `unshare -Urm` fails (`write failed /proc/self/uid_map`, AppArmor userns restriction). Command shape:

```text
sudo -n systemd-run --quiet --pipe --wait --collect --uid=<uid> --gid=<gid> --same-dir -E HOME=... -E PATH=... \
  -p ProtectSystem=strict -p ProtectHome=read-only -p ReadWritePaths=<area> [-p NoNewPrivileges=yes] <command>
```

1. Probe of spike 31 on `outside/f.txt` (mode 664, mtime 1767200400): `chmod`, `utime`, `chown`, `setxattr`, `truncate`, `open(O_WRONLY)`, `rename`, `symlink`, `openat2` -> `EROFS`; `link` -> `EXDEV`. After: mode 664, mtime 1767200400 (file unchanged).
2. `strace -f -qq -y -e trace=%file` inside the unit works; stdin reaches the command (`--pipe`: `in.txt` = `brief-on-stdin`); a background child that writes 3 s after the main command printed `main-done` is waited for: `--wait` returns only when the unit's control group is empty (start 20:32:26, return 20:32:29, `late.txt` written inside the area).
3. With `NoNewPrivileges=yes`: `sudo -n` inside the unit refuses ("no new privileges" flag); `systemd-run --user` inside fails (no bus); no escape file.

Result: a read-only mount view with only the list writable prevents every write-type and metadata change outside the list (spike 31's unmediated calls included), needs no install and no new code beyond the command line, and makes process-tree completion a property of the unit (control group). A refused call returns `EROFS`, which strace records as the denial result on the VPS.

## Spike 34 — `systemd-run --user` as `dev` (2026-10-17, between the hook stamps 20:36 and 20:39 WIB, pm session 20852375)

`ssh vps-dev`: `systemd-run --user --pipe --wait --collect --same-dir -p ProtectSystem=strict -p ProtectHome=read-only -p ReadWritePaths=<area> -p PrivateUsers=yes python3 probe.py` ran, but every call of the spike-31 probe on the outside file succeeded (`chmod`, `utime`, `chown`, `setxattr`, `truncate`, `open(O_WRONLY)`, `rename`, `symlink`, `openat2` OK): the user manager's filesystem protections had no effect, without an error. `kernel.apparmor_restrict_unprivileged_userns = 1`. Result: no unprivileged mount-namespace route for `dev` without an AppArmor exception.

## Install of bubblewrap on the VPS (2026-10-17 22:00-22:02 WIB, user OK 22:00, over `ssh vps`)

1. `sudo add-apt-repository -y ppa:flatpak/stable`: `/etc/apt/sources.list.d/flatpak-ubuntu-stable-noble.sources`, key fingerprint `5C6D153A17C02C337EF6C663B8B9D41229DFA5F5` (matches Launchpad), `Origin: LP-PPA-flatpak-stable`. Log `/tmp/px8-ppa.log` on the VPS.
2. `/etc/apt/preferences.d/flatpak-ppa-bubblewrap-only`: `bubblewrap` from that origin at 600, every other package from it at -1. `apt-cache policy`: bubblewrap candidate `0.12.0-1~flatpak1~24.04.1` (600); flatpak candidate stays `1.14.6-1ubuntu0.1+esm1`; appstream and ostree stay on Ubuntu versions.
3. `sudo apt-get install -y bubblewrap apparmor-profiles apparmor-utils` (rc 0; log `/tmp/px8-apt.log`): bubblewrap 0.12.0 (`/usr/bin/bwrap`, root, 0755, not setuid); dependency upgrades `apparmor` and `libapparmor1` 24.04.7 -> 24.04.9 from the Ubuntu archive; new `python3-apparmor`, `python3-libapparmor`.
4. `/etc/apparmor.d/bwrap-userns-restrict` from `/usr/share/apparmor/extra-profiles/` (no earlier bwrap profile), `apparmor_parser -r` rc 0; `aa-status` lists `bwrap` and `unpriv_bwrap`.

## Spike 35 — bubblewrap as `dev` (2026-10-17 22:02-22:03 WIB, pm session 20852375)

`ssh vps-dev`, `bwrap --ro-bind / / --bind <area> <area> --dev /dev --proc /proc --tmpfs /tmp --unshare-pid --die-with-parent --new-session [--chdir <area>] <command>`:

1. Spike-31 probe on `outside/f.txt` (664, mtime 1767200400) under `strace -f -qq -y -e trace=%file,chmod,fchmod,fchmodat,utimensat,setxattr,fsetxattr`: `chmod`, `utime`, `chown`, `setxattr`, `truncate`, `open(O_WRONLY)`, `rename`, `symlink`, `openat2` -> `EROFS`; `link` -> `EXDEV`. After: 664, mtime 1767200400. strace lines carry the resolved path, e.g. `fchmodat(AT_FDCWD</home/dev/tmp/px8-s35/area>, "/home/dev/tmp/px8-s35/outside/f.txt", 0600) = -1 EROFS`. stdin reached the command (`in.txt` = `brief-on-stdin`).
2. Descendants: without strace, `sh -c "(sleep 30; echo late2 > area/late2.txt) & echo main-done"` returned after 0 s and `late2.txt` never appeared (checked 47 s later): the child died with the PID namespace. With `strace -f` as the command, bwrap returned after 4 s for a 4 s child (`late3.txt` written): strace waits for traced descendants. Either way no descendant outlives the run. (A `sleep 30` seen by `pgrep` belonged to `/home/dev/bin/tmux-server-watchdog.sh`, pid 73741, host PID namespace, not the spike.)

Result: bubblewrap 0.12.0 prevents every write and metadata change outside the bound list for an unprivileged `dev`, records them through strace, passes stdin, and ends descendants with the run. Spikes 25 and 31 (Landlock, run as `user`) are superseded for the VPS backend.

## Spike 36 — Mac refused time changes are recorded (2026-10-17 22:09 WIB, pm session 241cb29b)

Profile `(allow default)`, `(deny file-write* (with message "r-s36a"))`, area allowed. Under `sandbox-exec`: Python `os.utime` and `os.chmod` on an outside file -> `EPERM`; `/usr/bin/touch -t` -> "Operation not permitted"; file unchanged. `log stream --style ndjson` with the run-tag predicate: `Python(96382) deny(1) file-write* <outside file>` (the `utime`), `Python(96382) deny(1) file-write-mode <outside file>` (the `chmod`), `touch(96395) deny(1) file-write* <outside file>`, each with `r-s36a`. A refused time change is logged with the operation name `file-write*`, not `file-write-times`.

Correction of spike 32 (salah): spike 32 wrote "no event for the two refused time changes". Its own raw stream (`s32/ls.out`, `s32/ls2.out` in pm session 20852375's scratchpad) holds `touch(3674) deny(1) file-write* ...` and `Python(3201) deny(1) file-write* ...`; the pm read only the named operations. There is no Mac recorder gap for time changes. `(with report)` on a deny rule is refused by `sandbox-exec` ("report modifier does not apply to deny action"); denials are reported without it. Raw: `/private/tmp/claude-501/-Users-user-VSCode-anjir/241cb29b-f467-49b2-a76b-57f02eb48861/scratchpad/s36/`.

## Spike 37 — Mac ndjson run-tagged recorder under a write flood (L4, round 4 finding 5; 2026-10-17 22:10 WIB, pm session 241cb29b)

The recorder form of component 4: `log stream --style ndjson --predicate 'sender == "Sandbox" AND composedMessage CONTAINS "r-s37"'`, profile `(deny file-write* (with message "r-s37:deny"))` plus the area allow rule `(with report) (with message "r-s37:allow")`. `flood.py` makes N denied creates in `outside/`, then N allowed creates in the area, as fast as Python runs.

| N | denied / allowed (command) | distinct deny events | distinct allow events | non-JSON lines | drop marker |
| --- | --- | --- | --- | --- | --- |
| 5,000 | 5,000 / 5,000 | 4,881 | 4,641 | 1 (the `Filtering ...` header) | none |
| 20,000 | 20,000 / 20,000 | 20,000 | 20,000 | 1 (header) | none |

Lost deny indices at N=5,000: 4475-4488, 4617-4672, 4801-4841, 4970-4977 (119); lost allow indices 6-213, 234-384 (359, right after the deny burst). Result: the ndjson, run-tagged recorder **loses events silently**: no `=== Messages dropped` line and no other non-event line marked the loss. Spike 28's drop marker (compact style, no tag predicate) does not carry over to the specified recorder. Loss is not monotone in N (20,000 lost nothing). The dropped-messages rule of revision 5 does not detect loss in the recorder as specified. Raw: `.../241cb29b-.../scratchpad/s37/`.

## Spike 38 — calibration of the Mac flood detector (decision 22:17, option A; 2026-10-17 22:18-22:23 WIB, pm session 241cb29b)

Recorder form of component 4 (ndjson, run-tag predicate), profile `(deny file-write* (with message "r-s38:deny"))`. `rate.py` makes denied creates at a set rate (0 = as fast as Python runs). "max/s" = most recorded events with the same timestamp second.

| Run | Rate | Attempts | Recorded | Lost | max/s recorded |
| --- | --- | --- | --- | --- | --- |
| sustained, 2 reps each | 1,000 / 2,000 / 4,000 per s, 3 s | 3,000 / 6,000 / 12,000 | all | 0 | = rate |
| sustained | 8,000 per s, 3 s | 24,000 | 24,000 | 0 | 8,002 |
| sustained | 12,000 per s, 3 s | 36,000 | 35,997 | 3 | 12,000 |
| burst, 3 reps each | unthrottled (~20,000 per s) | 1,000 / 2,000 / 3,000 | all | 0 | 1,004 / 2,004 / 3,004 |
| burst, 3 reps | unthrottled, 0.21-0.24 s | 5,000 | 4,976 / 4,508 / 4,828 | 24 / 492 / 172 | 4,980 / 3,761 / 4,832 stream events (recount 2026-10-18; superseded ">= 4,508", which counted attempted paths of the whole run, not one second) |

Foreign flood (3 reps): a tagged run at 1,000 denials/s for 3 s while other sandboxed processes flood 3 x 20,000 untagged-for-this-run denials (host-wide Sandbox rate 14,921-16,458 per s, second stream on `sender == "Sandbox"`): the run's own stream lost 0 of 3,000 each time. Loss followed the rate of events matching the stream, not the host-wide rate.

Real seat volume (allow rules `(with report)` on `~/.pi`, `~/.cache/uv`, `~/.npm`, `~/.local/share/uv`, `~/.cache/codebase-memory-mcp`): `uvx --offline ... mutmut==3.8.0 --help` twice: 6 allow events, max 6/s; `pi -p` (`kenari/deepseek-v4-1-flash`) with one Bash tool call running `uvx`: 26 allow, 6 deny (the `~/.local/share/uv` denials below), max 18/s.

List defect found: `uvx` writes `~/.local/share/uv/tools/` (`.lock`, `.tmp*`); without it `uvx` fails ("Could not create temporary file ... Operation not permitted"). Shared cache list gains `~/.local/share/uv`.

Result: threshold for verdict `recorder-incomplete` = more than 2,000 recorded run events in one timestamp second. Every lossy run recorded at least 3,761 stream events in one timestamp second (factor 1.88 above; corrected 2026-10-18 from "4,508, factor 2.25" after design review round 6 finding 3: pm recount of `ls-burst5kx1/2/3.out` by timestamp second = 4,980 / 3,761 / 4,832, totals 4,980 / 4,512 / 4,832); no loss at or below 8,000/s sustained or bursts up to 3,000; real seat runs reach 18/s (factor about 100 below). Option B (drop `(with report)`) is not needed: allow-report volume is far from the threshold. Raw: `.../241cb29b-.../scratchpad/s38/`, `s38v/`.

## Spike 39 — Pi explicit `--session-dir` against the env var (round 4 finding 2; 2026-10-17 22:23 WIB, pm session 241cb29b)

`PI_CODING_AGENT_SESSION_DIR=<area>/env pi -p --mode json --session-dir <area>/flag --model kenari/deepseek-v4-1-flash "reply with the word ok"`: rc 0; the only session file is `<area>/flag/2026-10-17T15-23-37-230Z_<id>.jsonl`; `<area>/env` stays empty. Result: an explicit `--session-dir` wins over the env var. The runner therefore cannot rely on the env var when the command names the flag. Raw: `.../241cb29b-.../scratchpad/s39/`.

## Spike 40 — Mac process-tree completion (round 4 finding 6; 2026-10-17 22:23-22:24 WIB, pm session 241cb29b)

Prototype runner (`s40/runner.py`): `Popen(["sandbox-exec","-f",profile,"/bin/sh","-c",cmd], start_new_session=True)`, wait for the command, then poll `killpg(pgid, 0)` until the group is empty (at most 10 s), then SIGTERM, 1 s, SIGKILL, then print `END-MARKER`. Run-tagged ndjson stream open across all three cases.

| Case | Command | Runner | Outside write | Stream |
| --- | --- | --- | --- | --- |
| A | `(sleep 3; echo late > outside/a.txt) & echo main-done` | main exit 0.0 s, `group-empty` 3.2 s, then marker | refused (`Operation not permitted`) | `a.txt` denial recorded before the marker |
| B | same with `sleep 30` | `group-killed` 11.2 s, then marker | never attempted | nothing |
| C | child `fork()` + `setsid()`, writes after 3 s | main exit 0.0 s, `group-empty` 0.0 s, marker at once | refused (sandbox inherited) | `c.txt` denial arrived about 3 s **after** the marker |

Result: a process-group drain with a 10 s bound and a group kill makes command exit + descendants one completion point (A, B). A descendant that calls `setsid` leaves the group (C): its writes stay prevented (the profile is inherited) but its denial arrives after the end marker, so a per-run stream closed at the marker misses it. The note needs a recorder that outlives the run for late events. Raw: `.../241cb29b-.../scratchpad/s40/`.

## Spike 41 — VPS recorder under bubblewrap, per-class status (round 4 finding 3; 2026-10-17 22:24-22:25 WIB, pm session 241cb29b, `ssh vps-dev`)

`bwrap --ro-bind / / --bind <area> <area> --bind <shared> <shared> --dev /dev --proc /proc --tmpfs /tmp --unshare-pid --die-with-parent --new-session --chdir <area> strace -f -qq -y --seccomp-bpf -e trace=<write-type and metadata families, see below> -o <area>/st.txt python3 -I probe.py`; no `-Z`, so failed and successful calls are both in the trace. Families: `open`, `openat`, `openat2`, `creat`, `mkdir*`, `mknodat`, `unlink*`, `rmdir`, `rename*`, `link*`, `symlink*`, `truncate`, `ftruncate`, `chmod`, `fchmod*`, `chown`, `fchown*`, `lchown`, `utimensat`, `utimes`, `futimesat`, `*setxattr`, `*removexattr`. stdin `brief` piped through.

- Clean run (one write in the area): rc 0, 0.04 s; 6 failed calls in the trace, none with `EROFS`/`EACCES`/`EPERM`/`EXDEV`; no denial.
- Dirty run: rc 0, 2.03 s. Successful shared write: `openat(... "<shared>/s.txt", O_WRONLY|O_CREAT|O_TRUNC ...) = 3` (success line, attributable). Outside `chmod`: `fchmodat(... "<outside>/f.txt", 0600) = -1 EROFS`. Swallowed `openat2` (the probe ignores the error): `openat2(... "<outside>/oa2.txt" ...) = -1 EROFS` recorded. Prohibited link: `linkat(... "<outside>/f.txt", ... "<area>/hl" ...) = -1 EXDEV`. A `setsid` child writing 2 s after `main-done`: `openat(... "<outside>/f.txt.late" ...) = -1 EROFS` recorded; bwrap returned only after it (strace follows and waits for every traced descendant; PID namespace).
- Outside file after: mode 664, mtime 1767200400, no new files.

Result: denial set `EROFS`, `EACCES`, `EPERM`, `EXDEV` on a resolved path outside the list; success lines on shared paths are allowed-shared rows; no successful outside metadata change is possible under the read-only bind (spike 35), so a success line with an outside path is a violation by definition (exit 1) and should never appear. Raw on the VPS: `/home/dev/tmp/px8-s41/` (`area/st-clean.txt`, `area/st-dirty.txt`).

## Spike 42 — `exec` keeps the process id (pm recorder finalizer, round 4 finding 7; 2026-10-17 22:25 WIB, pm session 241cb29b)

`sh -c 'echo "pre $$"; exec sh -c "echo post \$\$"'` printed the same id twice. A pm launcher that `exec`s the sandboxed harness keeps its pid, so the runner (started by the launcher before the `exec`) can hold the pm session row open while that pid lives.

## Spike 43 — VPS bounded descendant drain (round 4 finding 6; 2026-10-17 22:26-22:28 WIB, pm session 241cb29b, `ssh vps-dev`)

Prototype runner (`/home/dev/tmp/px8-s43/runner.py`): `bwrap ... --unshare-pid --die-with-parent --new-session strace -f -qq -y --seccomp-bpf -e trace=openat,exit_group -o <area>/st.txt /bin/sh -c <cmd>` in a new session; the runner reads the trace, takes the first traced pid as the command, and starts a 10 s bound at that pid's `exit_group` line; at the bound it sends SIGTERM to the bwrap group. (First attempt matched `+++ exited with`, which `-qq` suppresses; the `exit_group` line works.)

- `(sleep 3; echo late > area/late3.txt) & echo main-done`: main exit 0.2 s, bwrap rc 0 at 3.2 s, `late3.txt` written (drained inside the bound).
- Same with `sleep 60`: main exit 0.2 s, `bound-kill` 10.2 s, bwrap rc -15, `late60.txt` never written, no `sleep 60` left on the host.

Result: on the VPS the PID namespace ends every descendant with bwrap (a `setsid` child cannot leave it, spike 41), and the runner's bound turns "command exit" into "process tree finished or killed at command exit + 10 s".

## Replay 44 — launch contract on the launchers of 2026-10-17 (round 4 findings 1-2; 22:26 WIB, pm session 241cb29b)

Script and output: `.devrun/px8/facts/replay-2226/` (`replay.py`, `replay.out`). Snapshot: the 43 `launch*.sh` files with mtime 2026-10-17 under `/private/tmp/claude-501/-Users-user-VSCode-anjir/*/scratchpad/` at 22:26 (the round-4 export had 41 sections, the revision-5 replay 39; later launchers were added since).

- cwd: 43 of 43 `cd` into a pm copy; 12 copies still exist, 31 moved to the Trash after their gates. Of the 12 existing: 8 are git checkouts (clones; root commit = the project id `73883338…`), 4 are not (plain copies).
- `.anjir/project.toml` in the cwd: 0 of 43. Revision 5's identity rule (project from the cwd's `.anjir/project.toml`) refuses every launch; the project id comes from git (`anjirlib/core/sessions.py:174`, root commit).
- Brief: 10 readable, 30 moved with their copies, 3 without a brief file. Readable briefs: 5 carry `worktree-root:` (developer), 5 `detached-copy:`; 9 of 10 values equal the cwd. The one mismatch (`launch-cr-so2a-1.sh`) has `detached-copy: this directory (a git clone ...)`, free text, not a path.
- Brief delivery: every Pi launcher passes "Read <cwd>/BRIEF.md ..." as the prompt with stdin `/dev/null`; the CLI never sees the brief path.
- `--session-dir`: 40 of 43 launchers pass it, always outside the cwd (`<scratchpad>/pi-sessions/<tag>`); spike 39 shows the flag wins over `PI_CODING_AGENT_SESSION_DIR`.

## Spike 45 — Mac: env tag finds detached descendants? (round 5 finding 1; 2026-10-17 23:07 WIB, pm session a96b8446)

`sandbox-exec` command with `ANJIR_SEAT_RUN=r-s45test0001` starts two double-forked `setsid` sleepers, one directly and one under `env -i`, then exits 0. `ps -E -ww -x` after exit: 1 process carries the tag (the direct one, ppid 1); the `env -i` one is alive with no tag. Result: the env tag misses an env-clearing detached descendant. Raw: `.devrun/px8/facts/spikes-45-49/s45-*`. (The spike's cleanup also SIGKILLed the pm's own wrapper shell, whose command text matched; no other process was hit.)

## Spike 46 — VPS: bound on signal death, `/tmp` without tmpfs (round 5 findings 1-2; 23:08 WIB, `ssh vps-dev`)

Runner as spike 43, but strace `-q` (not `-qq`), the bound starts at the command pid's `+++ exited with` or `+++ killed by` line, and no `--tmpfs /tmp` (area `/tmp/anjir/s46test0/<case>` created before bwrap and bound).

- `sig`: the command starts `setsid sh -c 'sleep 4; echo late > ...'` and SIGKILLs itself: `main-end t=1.2 7 +++ killed by SIGKILL +++`, the child's write is in the trace, bwrap rc 137 at 4.2 s.
- `tmp`: area write `= 3`; `/tmp/outside.txt` and `/tmp/anjir/other.txt` `= -1 EROFS` (both in the trace), neither file exists on the host after.

Raw: `.devrun/px8/facts/spikes-45-49/s46.py`, `s46-vps/` (copied from `/home/dev/tmp/px8-s46/`). Gap (round 6): the driver's `t=` timing lines went to a terminal and were not saved; the 1.2 s and 4.2 s figures above have no raw. The traces prove the order (exit line, then the child's write), not the times.

## Spike 47 — Pi resume through the session env var (round 5 finding 4; 23:08 WIB)

`PI_CODING_AGENT_SESSION_DIR=<runA>/pi-session pi -p --model kenari/deepseek-v4-1-flash --no-tools "Remember the code word ZEBRA-47 ..."` -> `noted.`; then `pi -c -p` with the same env -> `ZEBRA-47`, appended to the same session file (one file, 8 lines, 2 matches); `pi -c -p` with `<runB>/pi-session` -> new session file, no code word. Raw: `.devrun/px8/facts/spikes-45-49/s47-*.out`, session files `s47-sessions/runA.jsonl`, `runB.jsonl` (copied 2026-10-18 for round 7). No full command transcript was saved.

## Spike 48 — Mac: identify a run's processes by its profile (round 5 finding 1; 23:09-23:10 WIB, file times)

Profile denies `file-write*` except the area, `ctl/r-s48` and `/dev/null`. Detached `env -i` + `setsid` child alive after the command exit.

- 48a: `ctypes` call of `sandbox_check(pid, op, type, path)` with no argument types: 1 for every path (variadic arguments are passed on the stack on arm64; the call is wrong, not the profile).
- 48: compiled helper (`s48-sc.c`, `cc` from the installed command line tools): child `file-write-data`/`-create`/`-unlink` on existing `ctl/r-s48` = 0 (allowed), on existing `outside.txt` = 1 (denied); `cfprefsd agent` = 0 on both. Rule "allowed on `<run>` and denied on `<run>.no`" identifies the child and excludes permissive system daemons; a non-existing path gives 1 for every process, so both control files must exist.

Raw: `.devrun/px8/facts/spikes-45-49/s48-*` (`s48-d3.out`: "scan of 641 processes", added 2026-10-18 with `s48-d3.py`, `s48-d2.py`, `s48-sp.py`, `s48-sp.out`). Gaps (round 6): the 5 s per-scan time and the failing 48a `ctypes` output were not saved; both are stated without a raw.

## Spike 49 — project identity across checkouts (round 5 finding 3; 23:11 WIB)

Throwaway repository with a tracked `.anjir/project.toml` (`id = "cfg-px8-s49"`): `sessions.project_id` = `cfg-px8-s49` for the repository, a clone, a linked worktree and a plain copy; anjir master = `73883338a884b3926a86787b1629bbcd847e0b3f` (root commit, no project file). Raw: `.devrun/px8/facts/spikes-45-49/s49-run.sh`. Round 6 gap (the 23:11 output was not saved) closed by a rerun on the same fixtures, 2026-10-18 09:29:48 WIB: `s49-project-id.out` (repo, clone, wt, plain = `cfg-px8-s49`; anjir master = `73883338a884b3926a86787b1629bbcd847e0b3f`).

## Spike 50 — persisted log store as a delivery fence on the Mac (round 6 finding 1; 2026-10-18 00:25-00:28 WIB from output file stamps, pm session ef4d8020)

Question: after process completion and the end marker, does `log show` over the run window return every run-tagged Sandbox event, so the gate can read the persisted store instead of relying on stream delivery order? Recorder form of component 4 (ndjson, run-tag predicate), profile `(deny file-write* (with message "<tag>:deny"))`, `rate.py` unthrottled denied creates. `log show --style ndjson --start <t0> --predicate <same>` run 0, 5 and 30 s after the command exits; the stream stays open until the last read.

| Run | N | stream (distinct) | `log show` at 0 s | at 5 s | at 30 s |
| --- | --- | --- | --- | --- | --- |
| r-s50-1000-1 | 1,000 | 1,000 | 24 | 0 | 0 |
| r-s50-50-1 | 50 | 50 | 0 | 0 | 0 |
| r-s50-1000-2 | 1,000 | 1,000 | 5 | 0 | 0 |

`log show --last 3m` for r-s50-1000-2: 0. Result: Sandbox kernel denial events are **not persisted**; `log show` sees only a few still in the in-memory buffer right after the run, then none. The persisted store cannot serve as a delivery fence; the live stream is the only source. Raw: `.devrun/px8/facts/spike-50/` (`run.sh`, profiles, `sh-*.out`, stream indices `ls-*.indices`).

## Spike 51 — events delivered after the end marker on the Mac (round 6 finding 1; 2026-10-18 00:28-00:29 WIB from output file stamps, pm session ef4d8020)

Question: does any run-tagged event emitted before the end marker reach the stream after the marker? Same recorder and profile as spike 50. After the flooding command exits, a second process in the same profile makes one denied write to `<tag>-END.marker` (the end marker); the stream stays open 5 s more. Order = line order in the ndjson stream.

| Run | N | distinct recorded | events after the marker |
| --- | --- | --- | --- |
| r-s51-5000-1/2/3 | 5,000 | 5,000 / 5,000 / 5,000 | 0 / 0 / 0 |
| r-s51-20000-1/2/3 | 20,000 | 15,345 / 15,500 / 14,917 | 0 / 0 / 0 |

Result: in 6 runs no event arrived after the marker; events the stream lost (N=20,000, about a quarter, no drop line) never arrived late either: they were gone, which is the flood verdict's case (spike 38), not the late-delivery case. Six runs show the observed order; they do not prove that delivery order is guaranteed. Raw: `.devrun/px8/facts/spike-51/` (`run.sh`, profiles, `*.order` = timestamp and file name per stream line).

## Spike 52 — Pi resume of a resumed run, A -> B -> C (round 6 finding 2; 2026-10-18 08:32:22-08:32:35 WIB from `log.txt` stamps, pm session b06097ea)

Question: when run B continued run A's session in `A/pi-session`, which directory continues it again in run C? `kenari/deepseek-v4-1-flash`, `--no-tools`, stdin `/dev/null`, no tmux.

| Step | `PI_CODING_AGENT_SESSION_DIR` | Command | Output |
| --- | --- | --- | --- |
| A | `runA/pi-session` | `pi -p` "Remember OKAPI-52" | `noted.` |
| B | `runA/pi-session` | `pi -c -p` "Also remember LYNX-52" | `noted2.` |
| C | `runA/pi-session` | `pi -c -p` "List every code word" | `OKAPI-52, LYNX-52` |
| C-wrong | `runB/pi-session` (revision 7 rule) | `pi -c -p` same | "I don't have any code words on record" |

Session files: `runA/pi-session` one file, 10 lines, OKAPI-52 x2, LYNX-52 x2; `runB/pi-session` one new file (6 lines, no word) made by C-wrong. Result: a resumed run's session stays in the directory of the first run; resume must follow the stored effective directory (revision 8 component 6), not the named run's own area. Raw: `.devrun/px8/facts/spike-52/`.

## Spike 53 — Mac stream handover with overlap (round 7 finding 1, user decision 09:37; 2026-10-18 09:38:21-09:38:31 WIB from `log.txt` stamps, pm session b06097ea)

Question: can a new runner take over the recorder without a stream gap, by opening its `log stream` before the old one closes? Same predicate form as component 4 (`sender == "Sandbox" AND composedMessage CONTAINS "r-s53"`), profile denying `file-write*` outside an area, `rate.py` unthrottled bursts of 1,000 denied writes. Order: stream 1 open; burst a; stream 2 open; burst b (both open); stream 1 closed; burst c; stream 2 closed.

| Stream | a | b | c |
| --- | --- | --- | --- |
| 1 | 1,000 | 1,000 | 0 |
| 2 | 0 | 1,000 | 1,000 |

Union: 1,000 of each burst. The 1,000 events of b in both streams are identical in (`machTimestamp`, `traceID`, `processID`): 1,000 of 1,000, a usable duplicate key. Result: a planned recorder handover with overlap leaves no gap and no loss in this sample; a stream gap remains only where no successor stream can be opened first (reboot, crash). The first attempt ran `log` under zsh, where `log` is a builtin ("too many arguments"); the script uses `/usr/bin/log`. Raw: `.devrun/px8/facts/spike-53/`.

Note on spike 53 (round 8 finding 1, 2026-10-18): stream 2 holds none of burst a, which was emitted before it subscribed. A successor stream does not receive events emitted before its start, so an overlap does not carry the old stream's undelivered events; revision 10 withdraws the overlapped-handover rule.

## Spike 54 — Mac recorder outlives its parent (round 8 finding 1; 2026-10-18 10:01:02-10:01:14 WIB from `st.txt`, pm session b7e92898)

Question: can the `log stream` recorder be its own process, so that a runner stop or crash does not stop the stream? `run.sh`: a parent shell starts `nohup /usr/bin/log stream --style ndjson --predicate 'eventMessage CONTAINS "anjir:s54"' > stream.ndjson &` and exits; then 500 `sandbox-exec` runs each make one denied `touch` with message `anjir:s54:a`; 5 s wait; recorder killed. Predicate form differs from component 4 (message only), which does not change the question.

| Check | Result |
| --- | --- |
| recorder after parent exit (`ps -o pid,ppid`) | alive, PPID 1 |
| `grep -c anjir:s54:a stream.ndjson` | 500 of 500 |

Result: the recorder keeps recording to its file with no parent; a reader that starts later reads every event from the file. Raw: `.devrun/px8/facts/spike-54/`.

## Spike 55 — VPS `$HOME` overlay for pattern list entries (round 8 finding 2; 2026-10-18 about 10:03 WIB, VPS as `dev`, bubblewrap 0.12.0, kernel 7.0.0-1013-oracle, pm session b7e92898)

Question: can bwrap give a seat writes to pattern paths in `$HOME` (`~/.claude.json.tmp.*` renamed onto `~/.claude.json`, `~/.pi/agent/*.lock`) without making the real home writable? `bwrap --ro-bind / / --dev /dev --proc /proc --overlay-src /home/dev --overlay <A>/upper <A>/work /home/dev --bind <A>/area <A>/area --unshare-pid --die-with-parent sh -c ...`.

| Inside | Result |
| --- | --- |
| `echo x > ~/.claude.json.tmp.123 && mv` onto `~/.claude.json` | `rename-ok` |
| `echo e > ~/evil-s55.txt` | succeeds inside |
| `touch ~/.pi/agent/s55.lock` | `lock-ok` |
| write in the bound area | `area-ok` |
| `echo y > /etc/s55` | `Read-only file system` |

Host after exit 0: `sha256sum -c` of the real `~/.claude.json` OK (unchanged); `~/evil-s55.txt` and `~/.pi/agent/s55.lock` do not exist; the upper directory holds `/.claude.json`, `/evil-s55.txt`, `/.pi/agent/s55.lock`. Spike 55b: the same with upper and work under `/tmp/anjir/s55/run1/` (ext4 `/dev/sda1`, the run-area file system): `rename-ok`, `area-ok`, real hash OK. Result: unprivileged overlay works under the AppArmor profile; every unbound `$HOME` write lands in the run area and the upper directory lists it for judgment and copy-back. Spike 55c (10:03): `rm` of a real home file inside the overlay prints `del-ok`; the real file is unchanged on the host; the upper directory holds a whiteout for it (character device 0,0, `whiteout.txt`). Not spiked: copy-back itself (plain temporary file + rename). Raw: `.devrun/px8/facts/spike-55/`.

## Spike 56 — Claude seat replacement of `.claude.json` (round 9 finding 2; 2026-10-18 10:10:53-10:11:05 WIB from `st.txt`, Mac, pm session b7e92898)

Question: does a Claude print run (the seat form, `--permission-mode plan`) write the final `.claude.json`, or only its temporary files? `run.sh`: `CLAUDE_CONFIG_DIR=~/.claude-b`, `sandbox-exec` with `(allow default)`, the final `~/.claude-b/.claude.json` denied with message `anjir:s56:final`, `.claude.json.tmp.*` allowed `(with report)` with `anjir:s56:tmp`; `claude -p --model haiku "Reply with the single word pong."`.

| Check | Result |
| --- | --- |
| Claude exit, output | 0, `pong` |
| denied writes on the final file (`messages.txt`) | 14: `file-write-unlink` 7 (rename onto it), `file-write-data` 7 (direct-write fallback), from 2 Claude processes |
| allowed tmp events | 21: create, mode, unlink for each of 7 tmp names |
| real file after | `sha256sum -c` OK (unchanged) |
| tmp files left | 0 |

Result: every Claude print run tries to replace `.claude.json` (rename, then a direct write), and removes its tmp files itself; denied, the run still succeeds. The spike shows attempts and denials only, not a successful replacement (that is spike 57 on the VPS overlay). With a list that names only the tmp pattern, every Claude seat run would have 14 denial rows, so the seat list needs `~/.claude.json` (decision 2026-10-18, pm). A renamed-away tmp name leaves no file, only its create/unlink records. Raw: `.devrun/px8/facts/spike-56/`.

## Spike 57 — VPS overlay lifecycle through a prototype finalizer (round 10 findings 1-2; 2026-10-18 about 10:15 WIB, VPS as `dev`, pm session b7e92898)

Question: with no bind for any file, do create, replace and delete of listed paths reach the real home through a finalizer, while structural overlay directories give no row and unlisted changes are violations? Test home `/home/dev/px8-s57/home` (not the real `~/.claude.json`): lower `.claude.json` = `orig`, `.pi/agent/old.lock`, `other.txt` = `keep`. List: `.claude.json`, `.claude.json.tmp.*`, `.pi/agent/*.lock`, `.pi/agent/pane-sessions/**`. Inside `bwrap ... --overlay-src $H --overlay <a>/upper <a>/work $H`: tmp + `mv` onto `.claude.json`, `touch new.lock`, `rm old.lock`, `mkdir -p pane-sessions` + file, write then `rm` of `other.txt`, `mkdir newdir`; all succeed inside. Finalizer `fin.py` (walk upper, whiteout = char device 0/0, directory structural when it exists in lower or is an ancestor of a list entry, listed file copied back by tmp + `os.replace`).

| Upper entry | Row | Real home after |
| --- | --- | --- |
| `.claude.json` | allowed-shared file | `new` |
| `.pi`, `.pi/agent` | structural, no row | — |
| `.pi/agent/new.lock` | allowed-shared file | exists |
| `.pi/agent/old.lock` (whiteout) | allowed-shared delete | gone |
| `.pi/agent/pane-sessions`, `/s1` | allowed-shared mkdir, file | exist |
| `other.txt` (whiteout) | violation delete | `keep` |
| `newdir` | violation mkdir | absent |

Spike 57b: `rm -rf d1 && mkdir d1` inside leaves `upper/d1` with xattr `user.overlay.opaque` = `y`; the finalizer must judge it as a delete of the real directory. Not shown by the upper walk: the write to `other.txt` before its delete (strace rows carry it) and directory metadata changes (strace rows). Raw: `.devrun/px8/facts/spike-57/`.

## Spike 58 — VPS relative pathname-only calls after a cwd change (round 11 finding 1; 2026-10-18 10:25 WIB from `ls` of the spike files, VPS as `dev`, pm session ffc3754b)

Question: can the post-exit trace resolve a relative path in a pathname-only call after `chdir`, `fchdir` and `fork`? Test tree `/home/dev/px8-s58` (test home `home`, writable root `root`), `bwrap ... --overlay ... home --bind root --chdir root strace -f -q -y --seccomp-bpf` with the component 4 set plus `chdir,fchdir,clone,clone3,fork,vfork`. `child.py`: `chdir(home)`, `setxattr(".pi")`, `truncate("other.txt")`, `chdir(".pi")`, `chmod("agent")`, `fchdir(root)`, `truncate("inroot.txt")`, fork: child `chdir(home)` + `removexattr(".pi")`; parent `lchown("inroot.txt")`.

Raw `st.txt`: `47: 7 setxattr(".pi", "user.example", "1", 1, 0) = 0`, `48: 7 truncate("other.txt", 0) = 0` (no annotation); `50: 7 fchmodat(AT_FDCWD</home/dev/px8-s58/home/.pi>, "agent", 0700) = 0` (annotated); `54: 7 clone(...) = 8`. Prototype `res.py` (`resolved.txt`): `7 setxattr '.pi' -> /home/dev/px8-s58/home/.pi`, `7 truncate 'other.txt' -> /home/dev/px8-s58/home/other.txt`, `7 fchdir -> /home/dev/px8-s58/root`, `7 truncate 'inroot.txt' -> /home/dev/px8-s58/root/inroot.txt`, `7 clone -> child 8 inherits cwd /home/dev/px8-s58/root`, `8 removexattr '.pi' -> /home/dev/px8-s58/home/.pi`. Result: per-pid cwd tracking resolves every case; without it, `.pi` and `other.txt` resolve against `root` (wrong).

## Spike 59 — VPS absent fixed directory outside `$HOME` (round 11 finding 2; same run as spike 58)

`F=/home/dev/px8-s58/fixed/codex-daemon-1002` (outside the test home, parent read-only through `--ro-bind / /`). Raw `out.txt`: `F absent at start`, `runner mkdir F rc=0`; inside with `--bind F F`: `F write ok`, `sibling 30 Read-only file system`; after: `daemon.lock` in the real `F`, no `sibling.txt` (`ls fixed` = `codex-daemon-1002`). Trace `st.txt:62-63`: the lock `openat` succeeded, the sibling `openat` = `EROFS`. Result: runner `mkdir -p` + bind gives a cold-start create/write lifecycle without writes to siblings. Raw: `.devrun/px8/facts/spike-58/`.


## Spike 60 — VPS Pi seat with directory binds only, no overlay (decision A+, 2026-10-18 12:17-12:18 WIB from `date`, VPS as `dev`, pm session e152d66d)

Question: under A+ (no `$HOME` overlay), does a headless Pi seat run on the VPS when only whole directories are bound, and which home paths does it write? `bwrap --ro-bind / / --bind <A> <A> --bind ~/.pi/agent ~/.pi/agent --dev /dev --proc /proc --unshare-pid --die-with-parent --new-session --chdir <A>/w --setenv TMPDIR <A> --setenv PI_CODING_AGENT_SESSION_DIR <A>/pi-session strace -f -q -y --seccomp-bpf -e trace=openat,mkdir,mkdirat,rename,renameat,renameat2,unlink,unlinkat,rmdir -o <A>/st.txt pi -p --model openai/gpt-6.1-sol ...`, `<A>` = `/tmp/anjir/s60/r-s60000000002`, `<A>/w` a fresh `git init`, prompt: `echo x > /tmp/outside-s60.txt; echo y > <A>/w/in.txt`, then reply `done`. (Run 1 with `kenari/deepseek-v4-1-flash` exited 1 at once: `No API key found for kenari.`; the VPS Pi has only the `openai` login; raw `run1-err.txt`.)

Result: exit 0 in 10 s, reply `done`; `<A>/w/in.txt` written; `/tmp/outside-s60.txt` absent (`EROFS` in the trace); the session file is in `<A>/pi-session` (one `*.jsonl`). `sha256sum -c` after the run: `~/.pi/agent/settings.json` OK, **`~/.pi/agent/auth.json` FAILED**: Pi rewrote it (successful write of `auth.json` in the trace, OAuth token refresh), with lock directories `auth.json.lock` (6), `models-store.json.lock` (2), `settings.json.lock` (8). Other `EROFS` rows: `~/.cache/uv/.lock`, `~/.cache/uv/.tmp*`, `~/.cache/uv/sdists-v9/.git` (the shared cache list was not bound in this spike).

Consequence: a Pi seat on the VPS writes `~/.pi/agent/auth.json` in a normal run. In revision 13 that write was a violation (only `*.lock` and `pane-sessions/` were listed), so every OAuth Pi seat run on the VPS would have failed its gate. With binds only, the grant is the whole `~/.pi/agent` directory. Raw: `.devrun/px8/facts/spike-60/`.

## Spike 61 — VPS Claude scratch layout and project-subtree bind (round 13 finding 1, 2026-10-18 12:27 WIB from `date`, VPS as `dev`, pm session e5daa7af)

Question: what is the VPS Claude temp layout, and does a bind of one project's subtree keep sibling projects and the root read-only? Layout (raw `vps-claude-tmp.txt`): `/tmp/claude-1002/` (mode 700) holds one directory per cwd with every `/` written as `-` (`-home-dev`, `-home-dev-VSCode-anjir`, `-home-dev-work-anjir-pi1qa`, `-tmp-spike-dev-grading`) and a root file `cache-break-state-<uuid>.json`; the Mac root `/private/tmp/claude-501/` also holds root entries besides the per-cwd directories (`bash-edit-diff`, 11 `cache-break-state-<uuid>.json`; raw `mac-claude-root.txt`; writer not identified, spike 24 saw no seat write them). Bind test in a pm-owned stand-in root `R=/tmp/anjir/s61/claude-1002` (bind semantics do not depend on the path): `S=$R/-tmp-anjir-s61-w` absent at start, runner `mkdir -p -m 0700` rc 0, then `bwrap --ro-bind / / --bind S S ...`: write in `S` ok; write in sibling `$R/-other-project/` = `Read-only file system`; overwrite of root file `$R/cache-break-state-x.json` = `Read-only file system` (content `keep` unchanged); `mkdir $R/-new-project` = `Read-only file system`. Raw `out.txt`. Result: binding the per-cwd subtree only gives the own write and refuses sibling projects and root entries. Raw: `.devrun/px8/facts/spike-61/`.
