OK

# Code review 1: driver-seats (`master...driver-seats`, commit 5b4d813)

Scope: `scripts/pi_n1_live_driver.py`, `tests/test_pi_n1_live_driver.py`. I checked them against spec
`docs/specs/2026-10-26-anjir-pi-n1-design.md` §7 (the AC3/AC5/AC6/AC10 live cases), `anjirlib/core/seat_names.py`,
and the production code paths that the driver's expectations mirror (`refresh.py`, `handover.py`,
`occupancy.py`, `sessions.register_pi`).

## Verification

- `cd tests && TMPDIR=/tmp/drvcr python3 -m unittest test_pi_n1_live_driver` ran 160 tests, result `OK` (4.8 s).
  The `--evidence` argparse line on stderr comes from a test that does this on purpose. It is not a failure.
- Production agreement. These points support the change, and they also show that master was out of step with
  the core:
  - `refresh.pi_refresh` offers the PM seat as the literal `"project-manager"` (`refresh.py:442`).
    `handover._offer_launch` puts that canonical seat into the accept prompt (`handover.py:154`). So the
    driver's `expected_prompts[PM_SEAT]` / `expected_pm_launch` (driver 2253, 2303) must be
    `--seat project-manager`. Master's `--seat pm` would not have matched the live carrier line.
  - The PM/non-PM branch in `pi-refresh` is keyed on `canonical_seat(seat) == "project-manager"`
    (`refresh.py:595,633,696`), so registering the drill sender as `project-manager` still takes the
    carrier/clean-env path.
  - `register --harness pi --name project-manager|code-writer` is accepted, because
    `occupancy.is_installation_seat` canonicalises (`occupancy.py:293`) and both ids are in
    `anjirlib/defaults/seats.toml`.
  - `handover accept|cancel --seat project-manager` is canonical input, so no compatibility-window notice
    appears in the relay/cancel output that the judges read.
- Mutation check. I removed each new `canonical_seat` use in turn and re-ran the module:
  - `judge_refresh` (689/692): caught. `test_observe_relay_proofs_uses_the_successor_not_a_stale_branch_receiver` fails.
  - `preserves_unrelated_rows` (745/751): **not caught**. All 160 tests still pass.
  - recovery successor/occupancy count (2574–2585): **not caught**. All 160 tests still pass.

## Findings

1. `tests/test_pi_n1_live_driver.py` (no test exists; the code is at `scripts/pi_n1_live_driver.py:745,751` and
   `:2574-2585`). **Severity: low (test coverage).** No test pins the new stored-name canonicalisation in
   `preserves_unrelated_rows` or in the recovery `successor` / `occupancy_after` counts. Every existing fixture
   uses one spelling on both sides (`"pm@p"` offer with a `"pm"` row), so reverting either hunk leaves the
   suite green. Live, both sides are canonical today: `handover._address` stores `project-manager@<p>`, and
   the occupancy row comes from the registered name. That makes these hunks defensive, and a regression would
   go unseen. **Fix:** add two vectors.
   - An offer `project-manager@p` with an occupancy row stored as `pm`/`p`. The row must be excluded from the
     unrelated-row comparison.
   - A recovery snapshot whose successor row is stored as `pm`. It must count in `successor_occupancy_after`,
     and a second row under the other spelling must make `occupancy_after == 2`. This proves that double
     occupancy across spellings is detected.

2. `tests/test_pi_n1_live_driver.py:5700` (also the fixtures at 63–65, 333, 435, 462, 587–604, 3204–3298,
   3394–3424, 4145–4207). **Severity: nit.** The commit moves some receiver fixtures to `d.PM_SEAT`
   (lines 710, 3120) but leaves `seat="pm"` here and `"pm@p"`/`"pm"` throughout. This happens to be the only
   test that covers the legacy branch of `judge_refresh`, but nothing says that is the intent. **Fix:** do one
   of these.
   - Name the test or comment it as the legacy-spelling vector, and add a canonical-spelling twin.
   - Or move the fixtures to `d.PM_SEAT` and keep one explicit legacy vector per canonicalising judge
     (this pairs with finding 1).

3. `scripts/pi_n1_live_driver.py:64-66`. **Severity: nit (comment accuracy).** The comment says the old
   spellings `pm`/`dev` "resolve through `seat_names` only while the compatibility window is open". That is
   true for explicit operands (`resolve_operand`: `handover --seat`, `seat-run --seat`). It is not true for
   `register --name`, which goes through `is_installation_seat` → `canonical()` and resolves permanently. It
   is also not true for stored rows, which `canonical()` always resolves; the driver's own new read-back
   canonicalisation depends on exactly that. **Fix:** reword as: "explicit operands accept the old spellings
   `pm`/`dev` only while the compatibility window is open; stored rows may carry them forever and are read
   through `seat_names.canonical`."

4. `scripts/pi_n1_live_driver.py:689,692`. **Severity: nit (description accuracy).** The change is described
   as canonicalising "seat values read back from the database". The `receivers[].seat` values in
   `judge_refresh` come from the probe's identity JSON (`PI_N1_SEAT` env, driver 1806), not from the DB. The
   driver now always sets that env canonically. Canonicalising there is harmless, but it is not DB read-back.
   No code change is needed. Correct the description in the PR or commit body if one is written.

5. `scripts/pi_n1_live_driver.py:2015` (outside the diff, informational). **Severity: info.** `seat_run_argv`
   still passes `--seat=developer` for the AC10 `verdict`/`seat-result` cases. `seat_runs.validate` only
   checks the seat against `SEAT_NAME_RE`, and `developer` is neither an alias nor a canonical seat, so the
   live case is unaffected. If the slice's goal is canonical seat ids end to end, the `seat_runs` row will
   still record `developer`. **Fix (optional, separate change):** decide whether managed AC10 runs should
   record `code-writer`. If so, update the argv and the matching test together.

No blocking issues. The rename is complete: no `"pm"`/`"dev"` seat literal is left in the driver (the only
remaining `"dev"` is the host user at 1029/3079). Every `--seat`, `PI_N1_SEAT`, `register --name` and
expected-prompt site uses `PM_SEAT`/`NON_PM_SEAT`. The canonicalised comparisons follow the `seat_names`
stored-name contract.
