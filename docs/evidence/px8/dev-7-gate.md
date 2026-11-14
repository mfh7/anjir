# PX8 Task 7 gate (pm, 2026-10-20 04:30 WIB)

Developer round 1: DeepSeek V4.1 Flash (`dsf-dev-px8-7`, run `r-cec0ae934d4d`, exit 0). Commits `a277aa0` (feat: same-user runner transport), `095906e` (mutation evidence and survivor dispositions), `08c28e8` (report and final checks); report `dev-7-deepseek.md`, verdict `OK`.

- **Mac**, fresh clone of `08c28e8`, external TMPDIR: `Ran 845 tests`, `OK`.
- **VPS** (`~/tmp/px8-gate-7`): **failed**, two Linux-only `test_seat_runner` tests, deterministic 3/3: a peer refusal surfacing as `ConnectionResetError` (Linux resets on close with unread data), and the inode-reuse takeover check (Linux reuses the unlinked socket inode). Record: `dev-7-vps/gate-7-vps-fail.txt`.

Fix round 1: Terra (`openai/gpt-5.6-terra` via Pi, `terra-dev-px8-7b`, run `r-799102876d91`, exit 0) from `08c28e8`. Commits `484e5b9 test(px8): accept reset peer refusal`, `fe9d039 test(px8): prove runner takeover by service`; pm read both diffs: no assertion weakened. Report `dev-7b-terra.md` (first part).

- **Mac**, fresh clone of `fe9d039`: `Ran 845 tests`, `OK`.
- **VPS** (`~/tmp/px8-gate-7b`): suite `Ran 845 tests`, `OK (skipped=2)`, but `test_seat_runner` 19/20: run 12 `CancelTest.test_cancel`, aspect "a cancel after the run ended is acknowledged", `EOFError`. Record: `dev-7-vps/gate-7b-vps-sr12-fail.txt`.

Fix round 2: Terra, same Pi session resumed (run `r-bd3165fc6f66`, 31.6 min, exit 0). Product defect: `_read_cancels` set the cancel event before writing the `cancelled` reply, so a handler waiting after `finished` could return and close the socket before the acknowledgement reached the wire. Commit `3b68d94 fix(px8): acknowledge accepted late cancels first` (reply first, event after; on `OSError` the event is still set). Red test first on Mac (fixture delays only the `cancelled` reply), then 50/50 focused runs and `Ran 845 tests`, `OK`. Report `dev-7b-terra.md`, section "VPS round 2", verdict `OK`. pm note for code review: an exception other than `OSError` from `_reply` now leaves the cancel event unset for that frame.

- **Mac**, fresh clone of `3b68d94`, TMPDIR `/private/tmp/px8-g7c`, isolated `HOME`/`ANJIR_DB`: `Ran 845 tests`, `OK`; `test_seat_runner` 20/20 OK.
- **VPS** (`ssh vps-dev`, `/usr/bin/python3`, clone of a bundle of `3b68d94` in `~/tmp/px8-gate-7c/`, external `TMPDIR`/`HOME`/`ANJIR_DB`, `~/.cache/opencode/bin` first on PATH): `test_seat_runner` **50/50** OK; then `Ran 845 tests`, `OK (skipped=2)`.
