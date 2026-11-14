# V2: two PM sessions, two projects, one Mac

Run 2026-11-01, 09:23 to 09:31 WIB, on the installed build `anjir 0.27.2` (`master-install` at `ae91a6b`), by the pm. This is the post-merge check of MP1 (`docs/specs/2026-10-31-anjir-mp1-design.md`, Post-merge check).

Project A is `73883338a8`, the live anjir project; its PM session did not restart. Project B is a disposable repository, `69b89fb303`. B ran `claude-sonnet-5-5` in a private tmux server through `anjir-pm-claude`.

Before the run the user stopped runner 8948, which dated from 2026-10-29 and still held code older than MP1. The checks ran on its replacement, runner 67396, started by B's `pm-launch`. No other seat run was active on the Mac during the checks.

## Result

Nine of ten checks pass. C5 passes for sessions and seats, and fails on one known defect, F-V2-3. By the spec that failure goes to backlog row 35, not to a new slice.

| Check | What | Result | Evidence |
|---|---|---|---|
| C1 | B launches through pm-launch | PASS | `c1.txt` |
| C2 | B registered as a session of project B | PASS. F-V2-1 is resolved: `claude-b305096b` alive under `69b89fb303` | `c2.txt` |
| C3 | B claims `pm` for project B | PASS through `anjir register --name pm`; address `pm@69b89fb303bb...` | `c3-c6-b.txt` |
| C4 | A keeps its `pm` | PASS: A still `seat=pm`, `73883338a8`; A's status names no B row | `c4.txt`, `c6-a-*.txt` |
| C5 | Status is per project | PARTIAL: sessions and seats are separate; B's status lists undelivered events of A (F-V2-3) | `c3.txt`, `c4.txt` |
| C6 | Handover in B leaves A untouched | PASS: offer `h-7201ab81c894` opened and cancelled; A's `whoami` identical before and after | `c3-c6-b.txt`, `c6-a-*.txt` |
| C7 | Seat-run areas are separate | PASS: `r-948d4be001d3` exit 0, area `/private/tmp/anjir/69b89fb3/`; A's area count stayed 467 | `c7-b.txt` |
| C8 | No message leak | PASS: send refused, `crosses projects and conversation v2-leak is project-scoped`; no `v2-leak` in A | `c7-c8-b.txt` |
| C9 | Refresh per project | PASS: new session `claude-d3d4680f` holds `pm` of B, per-session script `anjir-pm-claude-r-58253f16b307.sh` names B; A's `whoami` unchanged | `c9-1.txt`, `c9-all.txt` |
| C10 | B's row closes on exit | PASS: `r-58253f16b307` closed, B no longer listed, A alive | `c10.txt` |

## Commands adjusted from the checklist

The checklist allows an adjustment when the pass condition stays.

- C1 needed `--permission-mode auto`. The first launch was refused: `claude needs an explicit --permission-mode value`.
- The tmux server was started without the live session's harness variables, so B could not inherit A's identity.
- C3 has no offer to accept on a fresh project: `handover accept: no open offer for seat pm`. `anjir register --name pm` is the claim path.
- C6 used a file of 8,763 bytes.
- C7 cannot run `true`: `unknown harness 'true'`, and the brief needs `writable-root:` and a stored copy. It ran a real `pi -p` on `kenari/deepseek-v4-1-flash`, seat `developer-standard`, which replied `OK`. An earlier try on seat `dev` was refused `no-actor`.

## Findings

- **F-V2-3, known.** `anjir status` in B lists undelivered events of A, message text included. Backlog row 35.
- **F-V2-6, new, major for several projects.** An install leaves the running runner on the old code, and `ensure_runner` reuses any live runner of the same protocol (`anjirlib/core/seat_runner.py:2368`). The runner compiles the PM sandbox, so a new PM gets the old profile with no warning. The runner stopped here had already outlived the 0.27.2 install. The same fact was recorded in the 2026-10-29 run as an operations note. Backlog row 36.
- **Minor.** `ponytail band: could not write the task ledger` shows in a contained PM's status bar. The ponytail path is a choice-8 denial of MP1, so this is expected.

## Open points

- V2 does not prove load. No seat run of A overlapped one of B. Two projects sharing one runner under load is untested.
- The VPS PM (V1) is not covered; it waits on PI-N1.
- Per-session scripts stay under `~/.anjir/bin`: `anjir-pm-claude-r-dd753d19ee05.sh`, `anjir-pm-claude-r-58253f16b307.sh`. Removal needs the user's OK.

## MP2 addendum: overlap of two projects

Run 2026-11-02 on the Mac, on the installed `mp2-lean` tree, by the pm. This is MP2 AC16 under spec revision 4. The user installed the tree and stopped runner 67396; `anjir-pm-claude` then started runner 48746, `code_digest` `81a7715b3c97`.

| Run | Project | Start (epoch) | End (epoch) | Exit |
|---|---|---|---|---|
| `r-93185ea2c362` | `2fba9b0c48` | 1793566453.09 | 1793566465.61 | 0 |
| `r-27aecac1aa45` | `32f1407126` | 1793566453.17 | 1793566466.26 | 0 |

Both runs used `kenari/deepseek-v4-1-flash` on `mac-seatbelt` with a passing self-test, runner pid 48746 and separate run areas. They overlapped for about 12 seconds. A scan of the fixture files found no `database is locked`. Both projects were disposable repositories.

The build notice did not appear at this restart, and that is correct: runner 67396 published no `code_digest`, so its identity was unknown. It is confirmed at the 0.27.3 install, when runner 48746 is on the older build.

## Evidence hashes

Full evidence is kept outside the repository at `.devrun/v2-multipm-2026-11-01/evidence/`, because the status captures quote old messages. SHA-256 prefixes:

| File | Prefix |
|---|---|
| `c1.txt` | 7222d77985a4 |
| `c2.txt` | abfbd5f23922 |
| `c3.txt` | 005b8a7efd3e |
| `c3-c6-b.txt` | b49c9d8d95db |
| `c4.txt` | a099d68bb3c2 |
| `c6-a-before.txt`, `c6-a-after.txt` | 3cff74eae882 |
| `c7-b.txt` | 827a015d741a |
| `c7-c8-b.txt` | 42982d5630ef |
| `c9-1.txt` | 0e1edc1c1a7e |
| `c9-all.txt` | cd3ce8b49848 |
| `c10.txt` | d5081d14a1a7 |
