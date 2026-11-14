# quota-lib release gate (pm, 2026-10-21 04:45 WIB)

Head `3708285` (all code review findings closed; Sol round 7 `OK`, `3e549d5`). Release 0.24.3, patch: tooling only (`scripts/`, `tests/`), no `anjir` CLI, API or schema change; precedent 0.15.1, 0.16.1, 0.20.1.

- **Mac**, fresh clone, TMPDIR `/private/tmp/quota-g1`, isolated `HOME`/`ANJIR_DB`, gate script started as a background job: `Ran 1118 tests in 185.487s`, `OK`; `sh scripts/capacity.sh --machine` (real `HOME`, read-only) exit 0, ten lines, every lane `state=ok`; `git status` clean after.
- **VPS** (`ssh vps-dev`, `/usr/bin/python3` 3.12.3, bundle clone in `~/tmp/quota-gate-1/`, TMPDIR `/tmp/quota-g1`, external `HOME`/`ANJIR_DB`): `Ran 1118 tests in 219.309s`, `FAILED (failures=24, skipped=1)`; `--machine` exit 3 (`chatgpt` ok; `claude` `reason=error`, `kenari` and `zai` `reason=config`: the `dev` account has no Claude token, kenari or Z.ai config), which is the contract's exit for an unusable reading and matches `t7-live-vps.txt`.
- **The 24 VPS failures are not from this branch.** The same three files at master `85266fe` on the VPS (`test_containment.py`, `test_gate.py`, `test_handover.py`, same env) fail with the identical set of 24 test ids (sorted `diff` empty). Causes: 23 are `scripts/containment.sh` reporting `rg failed (127)` (no `rg` binary on the VPS `dev` account's PATH), 1 is `test_handover.TestHandoverAccept.test_an_invalid_roster_is_a_refusal_not_a_crash` expecting the macOS `/private` prefix (`['roster invalid: /tmp'] != ['roster invalid: /pri']`). This branch changes none of those files or `scripts/containment.sh`. Recorded as a separate backlog item; not fixed here.

## VPS baseline suite fix (branch `vps-baseline-suite`, 2026-10-21)

Commit `afab42d`. The 24 pre-existing VPS failures (same set at master `85266fe`) are now
closed:

1. **23 × `rg failed (127)`** — `scripts/containment.sh` + the spec §3.2 normative block
   (byte-identical) now use `rg` when present and fall back to `perl` PCRE when `rg` is absent
   (VPS `dev` account has no `rg`). Perl output verified byte-identical to `rg` on the test
   fixtures. Failure messages stay `rg failed` / `perl failed` per branch; the injected-rg-error
   test is unchanged. The byte-identical interface test passes (18/18). The find.err filter
   uses `grep` (not `rg`).
2. **1 × `test_handover` `/private` literal** — assertion now uses the realpath of the actual
   TMPDIR (macOS `/private/var/folders/...` vs Linux `/tmp/...`).
3. **Bonus: `uv.lock` `anjir` version 0.24.2 → 0.24.3** — `test_packaging` was failing on
   master too (release 0.24.3 bumped `pyproject.toml` but not `uv.lock`); fixed here so the
   suite is green.

**Gates:**

| Check | Result |
|---|---|
| Mac, `PYTHONPATH=tests`, empty HOME, full suite | **1118 tests, OK** |
| VPS (`ssh vps-dev`, `/usr/bin/python3` 3.12.3), `TMPDIR` short, isolated `HOME`/`ANJIR_DB` | **1118 tests, OK (skipped=1)** |

`skipped=1` is pre-existing and unrelated to this fix.

## PM review fix on afab42d (branch `vps-baseline-suite`, 2026-10-23, commit `243ddb4`)

PM review finding 1 (blocking) and 2 closed:

1. **Perl fallback fail-open** — `xargs perl -ne` warns `Permission denied` and returns 0 when a
   brief cannot be opened, silently dropping its tokens (the `rg` path exits 2 on the same
   input). The perl path now checks `-r` on every brief before scanning and exits 2
   `perl failed (unreadable <file>)`, equivalent to the `rg` path. RED-watch: the new
   unreadable-brief test fails (exit 0, fail-open reproduced) on the pre-fix code and exits 2
   after the fix. Spec §3.2 block kept byte-identical to `scripts/containment.sh`.
2. **Forced perl-path tests (Mac has no rg-less PATH by default)** — two new tests build a
   symlink farm of the shell tools the script needs (`perl find xargs awk grep sh id printf cat
   dirname basename sort`) with no `rg`:
   - `test_perl_fallback_output_matches_rg_output`: token output byte-identical to the `rg`
     path on the same fixtures.
   - `test_perl_fallback_unreadable_brief_exits_2`: exit 2 `perl failed`, token not dropped.

**Gates after the fix:**

| Check | Result |
|---|---|
| `tests.test_containment` (Mac) | **20 tests, OK** (18 + 2 new perl-path) |
| Mac, full suite, `PYTHONPATH=tests`, empty HOME | **1120 tests, OK** |
| VPS (`ssh vps-dev`, `/usr/bin/python3` 3.12.3) | **1120 tests, OK (skipped=1)** |

Next per PM: small review pass (Sol) over the `containment.sh` + spec §3.2 + new-tests diff, then PR.

## Sol CR fix (branch `vps-baseline-suite`, 2026-10-23, commit `ed9497d`)

Sol CR `424a00a..6191aca` was `blocking` on F2 and `major` on F1. Both closed:

- **F1 (major)** — `for f in $(find ...)` word-splitting/globbing rejected readable briefs with
  whitespace in the name or parent directory. The perl path now walks the brief tree **in perl**
  (opendir/readdir), filename-safe; no shell word list touches filenames. New test
  `test_perl_fallback_whitespace_names_are_scanned` covers spaces in both a brief filename and a
  parent directory.
- **F2 (blocking)** — inaccessible brief **subtree** still failed open (initial
  `[ -n "$(find ...)" ]` swallowed `find`'s error; `xargs perl -ne` returned 0). Now the initial
  enumeration checks `find`'s status (exit 2 `brief enumeration failed`) and the perl walk
  opens every file itself, exiting 2 `perl failed (unreadable <path>)` on any unreadable
  directory or file, printing tokens only after a complete scan. The `rg` path treats the same
  input as a check error (unchanged). New test
  `test_perl_fallback_unreadable_brief_subtree_exits_2` asserts exit 2 on **both** branches and
  no dropped token.

Spec §3.2 mirror kept byte-identical. RED-watch: both new tests fail on the pre-fix code.

**Gates after `ed9497d`:**

| Check | Result |
|---|---|
| `tests.test_containment` (Mac) | **22 tests, OK** |
| Mac, full suite, `PYTHONPATH=tests`, empty HOME | **1122 tests, OK** |
| VPS (`ssh vps-dev`, `/usr/bin/python3` 3.12.3) | **1122 tests, OK (skipped=1)** |

## Sol pass 2 fix (branch `vps-baseline-suite`, 2026-10-23, commit `e3217c5`)

Sol pass 2 (`6191aca..1fe6ef7`) verdict `blocking`: F3 (major, FIFO hang) + F4 (blocking,
hidden/ignored briefs skipped by rg). Both closed:

- **F4** — the `rg` branch silently skipped hidden briefs and briefs covered by `.ignore`/
  `.gitignore` while the perl branch scanned them (branch divergence + fail-open). `rg` now
  uses `--hidden --no-ignore`; both branches scan the same set. Test
  `test_hidden_and_ignored_briefs_are_scanned_both_branches` (hidden file, hidden directory,
  ignore-listed brief) asserts identical output on both branches.
- **F3** — the perl walk opened every non-directory entry; a named pipe (FIFO) blocked on open
  with no completion condition. The walk now lstat-checks entries: symlinks skipped (same as
  `rg`'s default, documented), only regular files opened, non-regular entries (FIFO/socket/
  device) never opened. Test `test_fifo_brief_is_never_opened_both_branches` (SIGALRM-bounded)
  asserts prompt completion on both branches. Binary briefs are not token-scanned on either
  branch (text-brief domain assumption, noted in the spec comment).

Spec §3.2 mirror byte-identical. RED-watch: both new tests fail on the pre-fix code (F4 and F3
reproduced).

**Gates after `e3217c5`:**

| Check | Result |
|---|---|
| `tests.test_containment` (Mac) | **24 tests, OK** |
| Mac, full suite, `PYTHONPATH=tests`, empty HOME | **1124 tests, OK** |
| VPS (`ssh vps-dev`, `/usr/bin/python3` 3.12.3) | **1124 tests, OK (skipped=1)** |

## Sol pass 3 + pm decision (b) — one scanner (branch `vps-baseline-suite`, 2026-10-23, commit `0f2732d`)

Sol pass 3 (`1fe6ef7..6af3590`) verdict `blocking` (F5 blocking, F6 major, F7 minor) and the pm
design review decision **(b) one scanner**: the rg branch is dropped; the perl walk runs on every
host (the VPS has no rg, so perl was already the real path there).

- **F5 (blocking, new in the delta)** — the 8 KiB NUL sniff skipped a BOM-prefixed UTF-16 brief
  (rg decoded the token, perl skipped the file). The sniff is removed: a byte scan now sees the
  UTF-16 token (with interspersed NULs — `'/ p r i v a t e / t m p / x'`, not decoded) and the
  check fails closed. `test_utf16_brief_is_scanned`.
- **F7 (minor)** — the "neither branch scans binary briefs" claim is gone; a byte scan also covers
  early-NUL and late-NUL binary briefs. `test_binary_briefs_with_tokens_are_scanned`. rg's UTF-16
  decoding is lost by design (accepted cost, per pm decision).
- **F6 (major)** — the test helper runs each script call via `Popen` in its own session/process
  group with a bound and kills + reaps that group in `finally`; verified no lingering perl process
  after a forced-failure run.
- **F8 (major, pass 4)** — the `finally` block called `os.getpgid(proc.pid)` after `communicate()`
  had reaped the shell, so `ProcessLookupError` skipped the group kill and a background descendant
  (`perl -e 'sleep 60' &`) survived. The pgid is now captured at creation (`pgid = proc.pid`, valid
  under `start_new_session=True`) and `os.killpg(pgid, SIGKILL)` runs in `finally`. Regression
  `test_cleanup_kills_group_when_leader_is_reaped` drives the exact trigger and asserts the group
  is gone (`os.killpg(pgid, 0)` raises `ProcessLookupError`).
- **F9 (minor, pass 4)** — `finally` killed the group but did not wait on the direct child, so a
  non-TimeoutExpired exception left the shell as a zombie. `finally` now reaps with
  `proc.wait(timeout=5)` (ignoring only `ChildProcessError`/`TimeoutExpired`).
  Regression `test_cleanup_reaps_child_on_non_timeout_exception` patches `communicate` to raise
  `KeyboardInterrupt` once and asserts the child is reaped (`proc.returncode is not None`).

Single scanner policy stated in the header comment: every regular non-symlink file's bytes are
scanned (hidden, ignore-listed, any encoding); symlinks and non-regular entries (FIFO/socket/
device) are never opened; unreadable dir/file is a check error (exit 2); tokens printed only after
a complete scan. Branch-comparison tests are now single-path; `test_injected_rg_error` replaced by
`test_scanner_error_exits_2`. Spec §3.2 mirror byte-identical.

**Gates after `0f2732d`:**

| Check | Result |
|---|---|
| `tests.test_containment` (Mac) | **26 tests, OK** |
| Mac, full suite, `PYTHONPATH=tests`, empty HOME | **1128 tests, OK** |
| VPS (`ssh vps-dev`, `/usr/bin/python3` 3.12.3) | **1128 tests, OK (skipped=1)** |

**pm release gate at `0b892a2` (2026-10-23 17:01 WIB, release 0.24.4):** fresh clone
`/private/tmp/vbs-v6`. `review-4/cleanup_probe.py`: closed-pipe owned group empty, FIFO control
still red on the old script (intended). Mutation `proc.wait(timeout=5)` -> `pass`:
`test_cleanup_reaps_child_on_non_timeout_exception` FAILED; restored, `git status` clean.
`tests.test_containment` 28 tests OK. Mac full suite (`PYTHONPATH=tests`, empty HOME) 1128 tests
OK; no leftover `perl`. Diff `07a6253..0b892a2` read: matches the F9 requirement. No review pass
(route agreed with the user 2026-10-23 13:16 WIB).
