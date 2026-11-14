OK

# PI-N2 code review, round 2

- Seat: code-reviewer (cloud). Phase: `code-review`.
- Diff reviewed: `41b3aba..14e4580` (one commit: `protocol.py`, spec rev 2, `tests/test_verdicts.py`, plus
  `cr-1.md` itself), against `docs/evidence/pi-n2/cr-1.md` findings 1-4 and
  `docs/specs/2026-11-03-anjir-pi-n2-design.md` rev 2.
- Also read: `anjirlib/cli/main.py` `gate` branch (unchanged), `docs/plans/2026-11-03-anjir-pi-n2.md`
  (unchanged, rev 1), `sessions.resolve_project`.

## Test run

```
cd tests && TMPDIR=/tmp/claude-0/pin2r2 python3 -m unittest test_verdicts test_pf_cli
Ran 47 tests in 21.479s
OK
```

`TMPDIR` is a real directory (`readlink -f` gives the same path), outside every git tree. Linux, Python 3.13.18.
`TestPiGate` alone: 12 tests OK (7 inherited plus 5 Pi tests).

## Mutations (by hand, on `protocol.gate`'s caller expression, restored after each run; tree clean afterwards)

| Mutation | `TestPiGate` |
| --- | --- |
| round-1 presence semantics (`if tid or sid: codex/claude else: pi`) | killed (1 failure: the new AC8 asserts) |
| drop the Pi term | killed (4 failures) |
| Pi first (swap order) | killed (1 failure: "Claude wins" / "Codex wins") |

## Round-1 findings

### 1. Pi lookup keyed on marker presence (was blocking) — resolved

`protocol.py:260-263` (`me = ...`) is now the three-term `or` chain, the same shape as `sessions._caller_row`, so `gate` and
`send` agree on the caller. I5 holds: without `PI_SESSION_ID` the third term is `None` and the expression reduces to
the pre-PI-N2 two-term chain. The fix is the one proposed in round 1. Tests: `test_pi_is_last_...` now asserts rc 1
for `{"CLAUDE_CODE_SESSION_ID": "unreg", "PI_SESSION_ID": "p1"}` and `{"CODEX_THREAD_ID": "unreg", ...}`, and keeps
the registered "Claude wins" / "Codex wins" asserts. Spec rev 2 adds AC8 for it.

### 2. AC2/AC3 through the CLI (minor) — mostly resolved

`test_pi_cli_exit_codes` runs `anjir.main(["gate"])` with only `PI_SESSION_ID`: open block -> 10, missing
`ANJIR_DB` -> 0, identity-free -> 0, after `OK` -> 0. `test_pi_orphan_gates` covers the orphan with a Pi caller at
the `protocol.gate` level. Remaining, not blocking: pending-only and orphan -> 10 are not asserted through the CLI
(the protocol-level tests cover the behaviour and the CLI maps rc 1 to 10 for every caller), and the identity-free
case runs with an existing database, so "without opening the database" (AC3) is still shown only by reading
`main.py:805-807` (the shortcut returns before `os.path.exists`/`db.connect`). Optional: patch `db.connect` to
raise in the identity-free case.

### 3. AC6 wording (minor) — resolved

AC6 now reads "`anjir seat-run ... -- pi ...` without `--head` exits 2 with `pf: input: --head is required` and
spawns no child", which matches `tests/test_pf_cli.py:136-144`.

### 4. Presence mutation not distinguished (minor) — resolved in tests

Killed (table above). Not done: the plan's "Mutations" list and the mutmut facts under `.devrun/pi-n2/facts/` do
not record it (no facts in this clone); see new finding B.

## New findings

### A. Spec I2 text contradicts AC8 (minor)

- Where: `docs/specs/2026-11-03-anjir-pi-n2-design.md:20-21` (I2), `:39-40` (R3).
- What: I2 still says "an inherited `PI_SESSION_ID` never overrides a Codex or Claude marker". Under AC8 and the
  fixed code, an *unregistered* Codex/Claude marker is passed over and the Pi row is used, so the invariant as
  written is false of the shipped behaviour. R3 ("after the Codex and Claude lookups") is compatible but does not
  say "by lookup result". The rev-2 change log lists finding 1 but changes only the ACs.
- Fix: next spec revision, I2 -> "an inherited `PI_SESSION_ID` never overrides a *registered* Codex or Claude
  session (lookup result, as `sessions._caller_row`)". No code change.

### B. Plan and AC numbering not carried to rev 2 (minor)

- Where: `docs/plans/2026-11-03-anjir-pi-n2.md:60-67`; spec AC list.
- What: the plan's cross-check still says "AC1-AC7" and its mutation list lacks the presence mutation; AC8 is
  listed before AC7 in the spec. The new tests' comments cite AC2/AC3 but none cites AC8.
- Fix: bump the plan (AC8 in the cross-check, presence mutation in "Mutations"), and record the mutation result in
  the facts file when mutmut runs. Cosmetic: move AC8 after AC7.

### C. Test nit (no finding)

`test_pi_cli_exit_codes` binds `cli = lambda env: self.cli_gate(env)`, an alias of `self.cli_gate`; `q` is unused.
`cli_gate` clears all three markers and patches `sessions.project_id`, which `resolve_project` calls
(`sessions.py:209`), so the CLI path resolves to project `p` as intended.

## Counting (§2.2)

Round 2 for PI-N2. The one round-1 blocking finding (`protocol.gate`) is resolved. No new blocking finding; A and B
are minor (spec/plan text), C is a note. Verdict OK.
