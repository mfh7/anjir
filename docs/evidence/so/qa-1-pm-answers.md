# SO QA round 1 — pm answers (2026-10-16 01:40 WIB)

QA `qa-1-terra.md` (Luna Maya seat on `openai/gpt-5.6-terra` through Pi, `r-dd18a34adf9e`, 7.4 min, copy at `caa2646`): `blocking` on AC43/AC68; 65 criteria verified, AC67 out of scope (Task 14).

Finding 1 (blocking, AC43/AC68 "test isolation regression"): not accepted as a product regression. Cause: the pm's QA brief mandated `TMPDIR=$PWD/devrun-tmp`, a directory inside the QA copy's Git checkout. The suite's fixtures use the default system temp directory, outside any Git repository (carried rule since SO Task 1: `tempfile` without `dir=`); under a TMPDIR inside a checkout, non-Git fixtures become Git paths. The failing set includes baseline tests that predate SO (`test_db.TestDb.test_project_id`, four `test_cli.TestCli` status tests), so it is an environment property, not an SO change. pm evidence in the same copy with the default temp directory (`devrun-facts/pm-suite-default-tmp.err`): `Ran 789 tests`, `OK`, exit 0. The pm gate on `79804b1` agrees (`gate-79804b1fb816-2.txt`).

QA round 2 (delta, same seat and model): re-verify AC43 and AC68 with the default system temp directory for the suite and `test_t32` (keep the private `ANJIR_DB` and rosters for every `anjir.py` run).
