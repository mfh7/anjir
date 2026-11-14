# PF capacity integration evidence (AC16)

Recorded by the pm on 2026-10-28. Spec `docs/specs/2026-10-18-anjir-pf-design.md` R5, R10, AC16; plan `docs/plans/2026-10-18-anjir-pf.md` Task 8. Raw facts live under `.devrun/pf/facts/qa/` (not in git): `ac16-reader.md` and `ac16-step1/{mac,vps}/` for step 1, `ac16-{mac,vps}/` for the step 2 pair, `ac16-marks/` for case markers, the launcher and the manual containment record.

Hosts: Mac (pm's own account) and VPS as `dev`. Each host used a disposable auth home `PF_ACCOUNT_HOME` built from copies of the credential files (`/private/tmp/pf-ac16a/home` on the Mac, `/tmp/pf-ac16a/home` on the VPS). No live harness session tree was copied. The per-lane step 1 calls and the step 2 reads ran with `CLAUDE_CONFIG_DIR` unset, `HOME` set to the disposable home and one lane in `CAPACITY_SECTIONS`. The step 1 all-lanes call ran with the disposable home and no `CAPACITY_SECTIONS`. Two diagnostic claude calls ran under the real home (named below).

## Step 1: real reader, per lane (2026-10-27 22:12 UTC)

Reader = the pf tree's own `scripts/capacity.sh --machine`. Mac pf was at `6772362`, VPS pf at `7b1d3e6`; `scripts/` is identical between them.

| Host | Lane | Rows (verbatim fields) | State | rc |
|---|---|---|---|---|
| Mac | claude | account=a 5h, `-` values | unknown reason=error | 3 |
| Mac | codex | `lane=chatgpt` 5h used_pct=40.0, 1wk used_pct=54.0, source=api | ok | 0 |
| Mac | kenari | 1mo used_pct=0.1 remaining_rp=1198953, 1wk used_pct=0.3 remaining_rp=298953 | ok | 0 |
| Mac | zai | 5h used=0 limit=2000 resets=-, 1wk used=102 limit=10000 | ok | 0 |
| VPS | claude | account=a 5h, `-` values | unknown reason=error | 3 |
| VPS | codex | `lane=chatgpt` 5h 40.0, 1wk 54.0 | ok | 0 |
| VPS | kenari | 5h, `-` values | unknown reason=config | 3 |
| VPS | zai | 5h, `-` values | unknown reason=config | 3 |

The all-lanes call gave rc 3 on both hosts, with the same window values and states (read times advance). `test_preflight.py` (4) and `test_pf_recorder.py` were OK on both hosts. The secret scan's only hits are the command lines' long paths.

Verified causes of the non-ok lanes:
- Mac claude: the credential sits in the macOS login keychain, not in a file. Under the disposable home, `security find-generic-password -s "Claude Code-credentials"` exits 44; under the real home it exits 0. The same reader under the real home (diagnostic call) gives account a 5h 19.0 / 1wk 51.0 `state=ok` and account b `unknown reason=error`. This copied-file disposable home did not expose the keychain credential; other provisioning was not tested.
- VPS claude: the token is present. The reader gives `unknown reason=error` under both the disposable home and the real home (diagnostic call). One endpoint diagnostic observed `RateLimited claude usage HTTP 429`; the HTTP cause per home is not separately captured.
- VPS kenari and zai: no key on the VPS (`reason=config`).

Contract check against R5: the rows carry the decided fields (lane, account, window, used_pct, or used/limit, or remaining_rp, resets, read_at, source, state, reason). A non-ok lane is a row with `-` values and `state=unknown`, which PF refuses as unreadable capacity; it is never converted to zero. The Z.ai `used`/`limit` integer assumption holds against real Mac data (0 ≤ used ≤ limit, limit > 0). The reader prints `lane=chatgpt`; PF stores the canonical lane `codex` (step 2 rows below). No contract integration failure was found.

Not covered: a separate `CLAUDE_CONFIG_DIR=$PF_ACCOUNT_HOME/.claude-b` call. Account b appears as `unknown reason=error` in the Mac real-home claude call. Free-reader behaviour was not exercised beyond these rows.

## Step 2: real-reader accept/refuse seat-run pair (2026-10-28 04:30-04:32 UTC)

Driver `.devrun/pf/facts/qa/ac16_pair.py` (+ `ac16_pair_wrapper.py`), authored by the QA seat (Sol `openai/gpt-6.1-sol`) over three rounds. Cloud Opus delta review of round 3: `OK`, no new findings (`.devrun/pf/facts/qa/cr-a16fix-opus.md`); decision row "PF AC16 driver §2.2 design review after two blocking rounds". The driver starts its own pf-tree runner at `<run>/s` with `--anjir-home PF_ACCOUNT_HOME`. The wrapper routes the only runner connection there, so the live uid-wide runner never served the pair. It also builds an isolated Git fixture with a stored brief and a fake `pi` (no paid model execution), and uses an empty `ANJIR_DB` inside the disposable home.

Inputs on both hosts: PF_ROOT = fresh clone of pf at `f4137f8`; PF_PY = `~/.anjir/venv/bin/python`; PF_QA_MODEL `openai/gpt-6.1-sol` (lane codex); PF_ESTIMATE_FIT `5pct`; PF_ESTIMATE_OVER `100pct`. Mac only: the Seatbelt helper was compiled from PF_ROOT into `PF_ACCOUNT_HOME/.anjir/lib/seat_sandbox_check.dylib`, a real directory, not a symlink. The VPS needs no helper.

| Host | Case | Run id | Row kind | Exit | P2 | Selected windows (codex, read_at) |
|---|---|---|---|---|---|---|
| Mac | accept | r-7c6f587eb7aa | seat | 0 (verdict ok) | pass, estimate 5 | 5h 4.0, 1wk 58.0 (04:30:44Z) |
| Mac | refuse | r-230f54ef2fd3 | refusal | 2 | fail: `P2: estimate 100pct does not fit codex/-/1wk`, `.../5h` | 5h 4.0, 1wk 58.0 (04:32:20Z) |
| VPS | accept | r-c9e2ff9c0cd6 | seat | 0 | pass, estimate 5 | 5h 4.0, 1wk 58.0 (04:30:42Z) |
| VPS | refuse | r-f5b643f7d40b | refusal | 2 | fail: same two fit reasons | 5h 4.0, 1wk 58.0 (04:32:20Z) |

Driver result on each host: `PASS accept`, then `PASS refuse`. Checks behind each PASS (driver facts): `pf_json` carries `estimate`, `unit`, `basis` (`first-of-kind`, then the accept id), `capacity_windows`, `checks`; `runner_pid` equals the owned runner; accept: the fake `pi` capture shows the fixture cwd, empty stdin, argv `-p --model <PF_QA_MODEL>` and the product session env name; refuse: stderr carries the P2 fit refusal and the accept's capture file is unchanged (same bytes, inode, mtime), so no child was launched; P4 `inactive`; no token-shaped string in any durable record. Report warnings on the Mac accept (`marker-missing`, `stream-missing` for the disposable home's stream file) are informational, not enforcement verdicts.

Manual containment between runs (§2.6, P4 inactive): `.devrun/pf/facts/qa/ac16-marks/containment-owners.md`. Every hit has an owner: the pair's own product run area, the shared ctl directory and the pair's ctl sentinel, the Claude Code harness, macOS services, another project's remember-plugin cache, a VPS tmux plugin, and pm markers. On the Mac, the live runner's log-stream recorder logged the system-wide Sandbox deny of the pair's ctl marker. There was no foreign-owner write by the pair on either host. This record is process evidence, not containment=pass.

## Status

AC16: the real reader has been read on both hosts, and one real-reader accept/refuse pair passed on each host, with durable selected-window metadata and no secrets. Open limits: the claude lane was not readable from the disposable home on the Mac (keychain credential not exposed by this setup) or on the VPS (`reason=error`; one HTTP 429 observed), and the VPS has no kenari or zai key. Both are recorded above as non-ok readings that PF refuses. AC15 stays pending: PX8 integration is not done in this slice.
