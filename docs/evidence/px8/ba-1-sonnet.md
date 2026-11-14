## BA review, PX8 spec revision 1, round 1

Two findings block: the Claude path key in §5 and the test-isolation scope in R17/AC14/AC20. Neither blocks the design, and both fixes are small. The spec otherwise follows the design note and the A+ decision. Details are below.

### Findings

**1. BLOCKING — §5 `{cwd_key}` is defined as "every slash replaced by `-`", which is wrong.**
- **Evidence:**
  - The repo's own encoder replaces every character outside `[A-Za-z0-9]` with `-` (`anjirlib/core/context.py:30-35`).
  - It builds the Claude transcript path at `context.py:45` and the Claude task-output path at `refresh.py:137`.
  - The note's "every `/` as `-`" came from dash-only sample paths (`probes-pm.md:412`). It is not authority for the rule.
- **Failure:**
  - Take a seat cwd containing `.`, `_` or a space, such as `/home/dev/work/my.proj` or `/Users/x/foo_bar`.
  - The spec derives `~/.claude/projects/<wrong key>` and `/tmp/claude-<uid>/<wrong key>`.
  - Claude then writes its real transcript and scratch directories outside the grants, and both are denied.
  - The §2.11 transcript model check breaks.
  - On the VPS the runner creates and binds a directory Claude never uses.
- **After the fix:**
  - `cwd_key` is defined as `context._encode_cwd(canonical cwd)`, with one shared function.
  - The spec says which cwd form Claude uses (realpath or as given).
  - AC4 `test_policy_expansion` includes a cwd with `.`, `_` and a space.
  - AC16 and the Mac Claude hands-on check confirm the real directory names.

**2. BLOCKING — R17, §14, §12, AC14 and AC20 tie acceptance to a baseline failure whose cause the spec misattributes.**
- **Evidence:**
  - `spec-1/commands.md` shows the author ran with `TMPDIR=$PWD/.devrun/px8/tmp`, inside the git checkout.
  - The `baseline.txt` tracebacks show fixtures at `.../spec-px8-1/.devrun/px8/tmp/tmpqfq7450p`.
  - `test_db.test_project_id` returned the checkout's root commit `73883338…` instead of None. That is git discovery climbing out of the fixture into the repo.
  - The spec (§1, line 22) says only "unexpectedly inherited by some fixture paths under the checkout". It never names the TMPDIR choice as the cause.
  - §12 then makes the gate fall back to `<root>/.devrun/<slice>/tmp`, also inside the repo. That reproduces the same 11 failures at every VPS gate, where TMPDIR is normally unset.
  - The seat run area (`/private/tmp/anjir/<p>/<run>/`) is outside any repo and would not show them.
- **Failure:**
  - The developer rewrites fixture isolation (`GIT_CEILING_DIRECTORIES` in `tests/support.py`, plus non-Base fixtures in CLI, foundation and views) to cure an artifact of one TMPDIR choice.
  - AC14 ("none of the baseline's failures may remain") and AC20 ("no baseline failure waiver") cannot be judged. The baseline was never run in the intended environment.
- **After the fix:**
  - The spec states the root cause: TMPDIR was inside the checkout.
  - The gate's fallback TMPDIR is outside any git tree, for example under `/tmp/anjir/<p>/gate-<slice>/`, which the PM list already covers. Or the spec says why an in-repo fallback is necessary.
  - If the git-ceiling change stays, it is justified against an in-repo TMPDIR as a stated scope item.
  - AC14 and AC20 are re-based on a fresh-clone `env -i` run with the real PX8 TMPDIR, taken after the master merge.

**3. Minor — §17 hard-codes 811 existing and 851 final tests and quotes line numbers from the 0.24.1 tree.**
- **Evidence:**
  - Master `85266fe` (0.24.2) changes `tests/test_pi_adapter.py` (+144 lines), `test_handover`, `test_notices`, `test_handoffs`, `test_occupancy` and `docs/process.md` (+44 lines).
  - The spec cites `test_pi_adapter.py:137` and relies on process rules by number.
  - O1 says the PM merges master first.
- **After the fix:**
  - The expected count is "post-merge measured baseline + 40".
  - Hard-coded `/tmp` test sites are cited by test name and call pattern, not line number.
  - The spec says which existing methods carry the AC1 and AC10 case matrices as subtests. Otherwise "exactly 40 new methods" is unverifiable.

**4. Minor — §5 widens the VPS grant for `known_marketplaces.json.lock` to the whole `{home}/.claude/plugins` directory.**
- **Evidence:**
  - The note names a VPS parent only for the Pi lock files (component 3, `~/.pi/agent/*.lock`). It lists four Claude entries as not grantable, and this lock is not among them.
  - The spec's parent choice is wider than the Mac literal and makes plugin code and config writable on the VPS.
- **After the fix:** either mark the lock `null` (`expected-denied`), or record the widening in L11 and §18 as a PM decision, with evidence the lock cannot work without it.

**5. Minor — developer seats can write operator files, which contradicts the note.**
- **Evidence:**
  - The note (component 1) says operator paths are "never in the seat's write list".
  - For a developer seat the cwd is the slice worktree, so `.devrun/<slice>/` (log, `briefs/`, `run-start`, facts) sits inside the cwd grant.
  - Spec §4 admits this for the log only. It also carves `.git`, which the note does not ask for.
- **After the fix:**
  - The spec states that these operator files are seat-writable for developer seats, or carves them.
  - The limit is listed in §15 and §18.
  - The `.git` carve-out is flagged as a spec addition beyond D9, with its AC6 evidence.

**6. Minor — the VPS PM list has no Trash target.**
- **Evidence:** §14 moves areas to `~/.local/share/Trash/files/` on the VPS, but §13's PM entries list only `{home}/.Trash`. The PM list is not extended on the VPS.
- **After the fix:** add the VPS Trash directory to the PM list, and check the move across `/tmp` to `$HOME` (`EXDEV`).

**7. Minor — the VPS control directory and marker mechanics are undefined.**
- **Evidence:**
  - §6 defines `/private/tmp/anjir-ctl` for the Mac only.
  - §8's VPS self-test uses "the host control directory" and a second `strace -A` marker probe. Neither is defined or spiked.
  - §7 adds `execve` and `-s 4096` to the trace set, which differs from the spiked family (note component 4, spike 41).
- **After the fix:** name the VPS control path and its bind state, and mark these additions as plan hands-on items with a verifier (AC6 partly covers them).

**8. Minor — §16 requires "new sandboxed verification runs for PX8 and PI3 final gates" with no definition.**
- **Evidence:**
  - The note says only that the final gates run on the new containment with a fresh stamp.
  - `seats=0` passes vacuously (§12).
  - No seat, model, task or brief is given for the extra runs.
- **After the fix:** define the runs as a PM step (kind, seat and who approves the cost), or drop them and state that a vacuous pass is accepted.

**9. Minor — AC11 is ambiguous on which VPS PM harnesses must work.**
- **Evidence:** the note says the VPS PM runs Pi (component 7) and leaves interactive Claude as L3. R14 and AC11 require both on both hosts, and a failing VPS Claude path is "reported, never counted as verified".
- **After the fix:** state which VPS PM harnesses gate acceptance (Pi per the note). Also state that a refused VPS Claude seat (AC16) is an acceptable release state, with the user-visible gap named. The spec does not say this today.

**10. Minor — one citation is wrong, and §18 overclaims.**
- `scripts/install.sh:1-34` (§16) is wrong. The file has 24 lines.
- §18 says "No implementation mechanism is left for the plan author to design", which findings 7 and 8 contradict.

### Verified in the copy
- **Design note hash:** `docs/intent/px8.md` sha256 matches `086c439a…`. The decision row 2026-10-18 "design note review ends with `OK`" and the A+ row are present. Rows 18:53, 22:17, 04:20 and 09:37 are marked superseded.
- **Header and rules:** the branch is 0.24.1 and master is 0.24.2, which matches O1. Process rule 42 supports the byte-equal brief check.
- **Spec coverage:**
  - Components 1-12 and D1-D9 all appear in the spec.
  - R1-R20 each map to at least one AC, and `scripts/traceability.py` exits 0.
  - The 40-method inventory sums correctly (13+9+12+6).
  - Exit rules follow A+: records never set the exit.
- **Code citations that hold:**
  - `_start` at `seat_runs.py:105-112` and its call site in `seat_recorder.py`.
  - The eleven removed env names (`seat_recorder.py:16`) and the four identity variables (process §2.11).
  - `sessions.project_id` at `sessions.py:139-176`.
  - The hook code at `main.py:483-500`, `handoffs.py:511-523` and `outbox.py:206-231`.
  - The MIGRATIONS shape in `db.py`.
  - The three hard-coded `/tmp` test sites.
  - The Mac area length (43 bytes with slash).
  - `scripts/gate.sh:83,95` use `env -i` without TMPDIR.
- **Baseline:** 811 tests, 4 failures and 7 errors, in `baseline.txt`. All 11 trace to in-checkout fixtures (finding 2). I did not re-run the suite.

### Could not verify
- I did not execute anything, per scope: no sandbox, VPS, strace, bwrap or Claude-on-VPS behavior.
- Spike claims were read from the evidence files only. That includes spikes 35, 41, 46, 54, 60 and 61, and replay 44.
- I could not read the real Claude directory-name encoding on disk. Finding 1 rests on the repo's own function and should be confirmed with a real Claude run.
- I could not check whether the 0.24.2 changes (`test_pi_adapter`, process.md) interact with the spec's edits. That waits for the master merge.

blocking: finding 1 (§5 `cwd_key` contradicts the repo's `context._encode_cwd`, so Claude's own transcript and scratch directories would be denied) and finding 2 (R17, AC14 and AC20 are built on a baseline failure caused by TMPDIR inside the checkout, and the gate's in-repo TMPDIR fallback reproduces it)
