blocking: `protocol.gate` resolves a Pi caller by env-marker presence, not by lookup result, so it disagrees with `_caller_row`/`identity.from_env`; a block recorded against a Pi session is not enforced when an unregistered Claude/Codex marker is also set (finding 1)

# PI-N2 code review, round 1

- Seat: code-reviewer (cloud). Phase: `code-review`.
- Diff reviewed: `master...pi-n2`, base `13641d2`, head `41b3aba` (one commit, 9 files).
- Inputs read: `docs/process.md` (§2.1, §2.2, §2.15, §2.22 rules 141 and 198), `docs/intent/pi-n2.md`,
  `docs/specs/2026-11-03-anjir-pi-n2-design.md` rev 1, `docs/plans/2026-11-03-anjir-pi-n2.md` rev 1,
  `docs/specs/2026-10-15-anjir-pi1-design.md` §3.4 and its rows, `docs/decisions.md:322` (PI1 harness order),
  `anjirlib/core/identity.py`, `anjirlib/core/sessions.py` (`_caller_row`, `caller_session`, `_caller_name`),
  `anjirlib/cli/main.py` (`_caller_ident`, `whoami`, `install_hooks`, the `gate` CLI branch), `docs/reference.md`
  "Verdicts, blocks, and adoption".
- Model boundary (§2.1): B2b §6 gate, not a security boundary (spec "Ownership and boundaries"). In scope: a wrong
  gate result (pass or refuse) for a registered caller on a real environment, the I1-I5 invariants, and agreement of
  the gate's caller with the caller that `send` records as the block's requester. Out of scope: `--no-verify`, hooks
  not installed, hostile edits to the database.
- Not received: mutmut result under `.devrun/pi-n2/facts/` (§2.3(a), §2.15(5)); not in this clone. The plan's three
  mutations (drop `pid`, swap order, drop hook variable) were checked by reading: each is killed by `TestPiGate`
  (see finding 4 for the one that survives).

## Test run

```
cd tests && TMPDIR=/tmp/claude-0/pin2t python3 -m unittest test_verdicts test_pf_cli
Ran 45 tests in 18.701s
OK
```

`TMPDIR` is a real directory (`readlink -f` gives the same path), outside every git tree. Linux, Python 3 from
the container. `TestPiGate` alone: 10 tests OK (the 7 inherited `TestGate` cases plus the 3 new ones).

## Findings

### 1. Pi lookup keyed on marker presence, not lookup result (blocking, major)

- Where: `anjirlib/core/protocol.py:260-265` (component: production module `protocol.gate`, spec R3 / I2).
- What: `gate` does the Pi lookup only when neither `CODEX_THREAD_ID` nor `CLAUDE_CODE_SESSION_ID` is *set*
  (`if tid or sid: ... else: pi`). Every other caller resolver in the codebase falls through on the lookup
  *result*: `sessions._caller_row` (`sessions.py:514-522`), `identity.from_env` (`identity.py:11-16`),
  `sessions.caller_session`, `sessions._caller_name`. `anjir send` takes the sender from `_caller_ident` ->
  `_caller_row` (`cli/main.py:216-221`), so it can record a block against the Pi session that `gate` will then
  refuse to find. The pre-PI-N2 gate also fell through on result (Codex unregistered -> Claude lookup), so this
  change also breaks the gate's own existing shape for the third harness.
- Basis: the intent names the mechanism as "through the existing `identity.from_env` / `sessions.session_by_native`
  order (Pi last, PI1 §3.4)" (`docs/intent/pi-n2.md`, Components); spec R3 says "after the Codex and Claude
  lookups"; `docs/decisions.md:322` keeps "the existing order Codex, then Claude ... and checks Pi last". In PI1
  and in `_caller_row`'s docstring, "an inherited `PI_SESSION_ID` never overrides an inner harness" means a
  *registered* inner harness wins; it does not mean an unregistered inner marker hides the Pi row.
- Reproduction (scratch test subclassing `TestPiGate`, not committed):

  ```
  env = {"CLAUDE_CODE_SESSION_ID": "unreg", "PI_SESSION_ID": "p1"}   # p1 = registered Pi session "pip"
  _caller_row:  pip
  from_env:     {'principal': 'session', 'harness': 'pi', 'native_id': 'p1', 'name': 'pip'}
  (pip requests a review, terra answers "blocking: broken")
  gate(env):    (0, ['anjir gate: this session is not registered, so its blocks cannot be found; not gating'])
  gate({"PI_SESSION_ID": "p1"}): 1
  ```

  So the same process that `send` identifies as `pip` (and whose block is open) commits through the hook. Real
  input: a Claude Code or Codex child started from a Pi bash tool (PI1 §3.1 item 5: Pi's children inherit
  `PI_SESSION_ID`) that is not itself registered, for example a Codex child (Codex has no automatic register path,
  `docs/decisions.md:322`) or a Claude Code without the SessionStart hook.
- Fix: resolve the caller the same way as `_caller_row`, e.g. replace lines 260-265 with
  `me = sessions._caller_row(conn, env)` (or append `or (sessions.session_by_native(conn, "pi", pid) if pid else
  None)` to the original two-term expression). I5 holds: for Claude/Codex callers without `PI_SESSION_ID` the
  expression is unchanged. Add a test: `{"CLAUDE_CODE_SESSION_ID": "unreg", "PI_SESSION_ID": "p1"}` with `pip`
  blocked -> rc 1, and the same with `CODEX_THREAD_ID` unregistered. Keep the existing "Claude wins" / "Codex wins"
  asserts (registered inner harness still wins). If the PM instead wants the presence semantics, that is a spec
  change: R3 and the intent must say so and `_caller_row`/`send` must be aligned, otherwise requester and gate
  disagree.

### 2. AC2/AC3 not fully covered through the CLI (minor)

- Where: `tests/test_verdicts.py:282-336` (component: test module `TestPiGate`).
- What: AC2 asks for `anjir gate` exit codes with only `PI_SESSION_ID` (open block -> 10, no block -> 0, pending ->
  0, orphaned project block -> 10); AC3 asks for "identity-free -> 0 without opening the database" and "missing
  database -> 0". The new tests call `protocol.gate` (rc 1, not the CLI's 10), the orphan case runs only with a
  Claude caller (inherited `test_orphan_gates_everyone_until_adopt`), and neither the CLI shortcut at
  `anjirlib/cli/main.py:805-807` nor the missing-database path is exercised with `PI_SESSION_ID`. The CLI shortcut
  is covered indirectly by the hook test (the hook exits 1 only on rc 10), so the mutation "drop
  `PI_SESSION_ID` from the CLI shortcut" is killed; the orphan and missing-database rows have no Pi test. By my
  scratch run, an orphan with a Pi caller does gate (rc 1), so this is coverage, not behaviour.
- Fix: add `anjir.main(["gate"])` cases under `mock.patch.dict(os.environ, {"PI_SESSION_ID": "p1", "ANJIR_DB":
  ...})` for exit 10 / 0 and a nonexistent `ANJIR_DB` -> 0, and one orphan case with `{"PI_SESSION_ID": "p1"}`.

### 3. AC6 wording does not match the command or the test (minor)

- Where: `docs/specs/2026-11-03-anjir-pi-n2-design.md:57`; `tests/test_pf_cli.py:136-144`.
- What: `anjir seat-run` has no `--harness` flag (`--harness` exists only on `register` and `pm`,
  `anjirlib/cli/main.py:448`, `:556`); the harness is the child command. The test passes `--brief` and omits only
  `--head/--estimate/--basis`, and asserts the first refusal (`--head is required`) and that no child spawned. The
  test proves R5 adequately; the AC text overstates it.
- Fix: correct AC6 in the next spec revision to "`anjir seat-run ... -- pi ...` without `--head` exits 2 with
  `pf: input: --head is required` and spawns no child" (or add a case with `--brief` omitted too). No code change.

### 4. One plan mutation is not distinguished by the tests (minor)

- Where: `tests/test_verdicts.py:308-314`; plan "Mutations".
- What: the "swap order" mutation is killed, but a mutation that turns the Pi branch into presence-gated
  fall-through, or (after the fix of finding 1) back into presence-gated, survives: `test_pi_is_last_...` uses
  only *registered* Claude/Codex ids, so both semantics pass it. This is why finding 1 passed the plan's mutation
  set.
- Fix: the test added under finding 1 kills it; record it in the mutmut facts.

### 5. CHANGELOG, roadmap, docs (no finding; notes)

- `CHANGELOG.md:7-13`: `[Unreleased]` with Changed and an Upgrade note for re-running `anjir gate
  --install-hooks`; matches spec version class minor and §2.10 (release tool fills the version later). The sentence
  "The caller order stays Codex, then Claude, then Pi" stays true after the fix of finding 1.
- `docs/roadmap.md`: new open row, `PR: — · not yet released`; consistent with the slice state.
- `install_hooks` rewrites a marked hook whose text differs (`cli/main.py:171-177`), so re-install upgrades the
  hook as the upgrade note says; the existing `test_install_hooks` covers "already installed" only, not "updated"
  (pre-existing gap, not raised).
- `anjir waive --by-user` already refuses inside a Pi session (`PI_SESSION_ID` is in
  `protocol.HARNESS_ENV_MARKERS`, `protocol.py:23-24`), so a Pi session cannot self-waive.
- `docs/reference.md:399-418` is harness-neutral; no change needed.
- The test seam in `tests/support.py` clears every `HARNESS_ENV_MARKERS` entry before each test, so the inherited
  `TestGate.test_hook_refuses_real_commit` stays valid when the suite runs inside a real Pi session (the planned
  VPS behaviour check).

## Counting (§2.2)

One blocking finding, component `protocol.gate` (production module), round 1 for PI-N2. Findings 2-4 are minor
and do not count toward the cap.
