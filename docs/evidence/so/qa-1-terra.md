blocking: AC43 and AC68 failed under the mandated private `TMPDIR` run.

Evidence commands used `ANJIR_DB=$PWD/devrun-tmp/<name>.db` (echoed before every `anjir.py` run) and `TMPDIR=$PWD/devrun-tmp`.

- AC1 — verified (exercised): `test_config.py` suite; `Ran 5 tests`, `OK`.
- AC2 — verified (exercised): `test_c02_selection`; config suite `OK`.
- AC3 — verified (exercised): `test_c03_hash`; config suite `OK`.
- AC4 — verified (exercised): `test_c04_roster_schema`; config suite `OK`.
- AC5 — verified (exercised): `test_c05_display_expertise`; config suite `OK`.
- AC6 — verified (exercised): `test_t01_shape_legacy`; `OK`.
- AC7 — verified (exercised): `test_t02_shape_one_match`; `OK`.
- AC8 — verified (exercised): `test_t03_shape_one_mismatch`; `OK`.
- AC9 — verified (exercised): `test_t04_shape_two_same_model`; `OK`.
- AC10 — verified (exercised): `test_t05_shape_two_models`; `OK`.
- AC11 — verified (exercised): `test_t06_shape_empty_selection`; `OK`.
- AC12 — verified (exercised): `test_t07_shape_unknown_model`; `OK`.
- AC13 — verified (exercised): `test_t08_shape_explicit_unknown_then_contradiction`; `OK`.
- AC14 — verified (exercised): `test_t09_every_bind_caller`; `OK`.
- AC15 — verified (exercised): `test_seat_actor.py`; `Ran 6 tests`, `OK`.
- AC16 — verified (exercised): `test_seat_actor.py`; `OK`.
- AC17 — verified (exercised): `test_seat_actor.py`; `OK`.
- AC18 — verified (exercised): `test_seat_actor.py`; `OK`.
- AC19 — verified (exercised): `test_seat_actor.py`; `OK`.
- AC20 — verified (exercised): `test_seat_actor.py`; `OK`.
- AC21 — verified (exercised): `test_t10_context_pointers`; `OK`.
- AC22 — verified (exercised): `test_t11_project_git_matrix`; `OK`.
- AC23 — verified (exercised): `test_t12_origin_normalization`; `OK`.
- AC24 — verified (exercised): `test_t13_origin_warning`; `OK`.
- AC25 — verified (exercised): `test_t14_project_error_sites`; `OK`.
- AC26 — verified (exercised): `test_t15_party_grammar`; `OK`.
- AC27 — verified (exercised): `test_t16_handle_normalization`; `OK`.
- AC28 — verified (exercised): `test_t17_foreign_selection_vacant`; `OK`.
- AC29 — verified (exercised): `test_t18_projectless_scope`; `OK`.
- AC30 — verified (exercised): `test_t19_party_view_centralization`; `OK`.
- AC31 — verified (exercised): `test_t20_start_retake`; `OK`.
- AC32 — verified (exercised): `test_t21_live_rebound`; `OK`.
- AC33 — verified (exercised): `test_t22_clear_project_change`; `OK`.
- AC34 — verified (exercised): `test_t23_handle_history`; `OK`.
- AC35 — verified (exercised): `test_t24_handover_transfer`; `OK`.
- AC36 — verified (exercised): `test_t25_handover_scope_targets`; `OK`.
- AC37 — verified (exercised): `test_t26_lifecycle`; `OK`.
- AC38 — verified (exercised): `test_t27_handoff_scope`; `OK`.
- AC39 — verified (exercised): `test_t28_profile_points`; `OK`.
- AC40 — verified (exercised): `test_t29_profile_ownership`; `OK`.
- AC41 — verified (exercised): `test_t30_provenance`; `OK`.
- AC42 — verified (exercised): `test_t31_views_api`; `OK`.
- AC43 — **failed**: `test_t32_doctor_findings` errored for `dev`, `dev@qq`, and `claude-doctor-s`. Its temp project file was below this Git checkout, so `project_id()` rejected it as untracked: `.../.anjir/project.toml is not in the git index`.
- AC44 — verified (exercised): `test_migration_so.py`; `Ran 4 tests`, `OK`.
- AC45 — verified (exercised): `test_migration_so.py`; `OK`.
- AC46 — verified (exercised): `test_migration_so.py`; `OK`.
- AC47 — verified (exercised): `test_migration_so.py`; `OK`.
- AC48 — verified (exercised): `test_multiproject.py`; `Ran 5 tests`, `OK`.
- AC49 — verified (exercised): `test_multiproject.py`; `OK`.
- AC50 — verified (exercised): `test_multiproject.py`; `OK`.
- AC51 — verified (exercised): `test_multiproject.py`; `OK`.
- AC52 — verified (exercised): `test_multiproject.py`; `OK`.
- AC53 — verified (exercised): `~/.anjir/venv/bin/python -B scripts/verify_frozen_items.py`; `OK: 15 frozen items byte-identical to e0129c1`.
- AC54 — verified (exercised): `test_t34_normalization_independence`; `OK`.
- AC55 — verified (exercised): `test_snapshot_so.py`; `Ran 12 tests`, `OK`.
- AC56 — verified (exercised): `test_snapshot_so.py`; `OK`.
- AC57 — verified (exercised): `test_snapshot_so.py`; `OK`.
- AC58 — verified (exercised): `test_snapshot_so.py`; `OK`.
- AC59 — verified (exercised): `test_snapshot_so.py`; `OK`.
- AC60 — verified (exercised): `test_snapshot_so.py`; `OK`.
- AC61 — verified (exercised): `test_snapshot_so.py`; `OK`.
- AC62 — verified (exercised): `test_snapshot_so.py`; `OK`.
- AC63 — verified (exercised): `test_snapshot_so.py`; `OK`.
- AC64 — verified (exercised): `test_snapshot_so.py`; `OK`.
- AC65 — verified (exercised): `test_snapshot_so.py`; `OK`.
- AC66 — verified (exercised): `test_snapshot_so.py`; `OK`.
- AC67 — not verified: explicitly Task-14/release-doc scope, excluded by this QA brief.
- AC68 — **failed**: required full command ran exactly 789 tests but exited 1: `FAILED (failures=4, errors=7)`.

Independent CLI exercise used a private roster and DB. `register --name pm/ba` created distinct handles and `pm@<project>`/`ba@<project>` with actor `alex`; `whoami`, roster, status, standup, doctor, and log rendered. `seat-run` for explicit-empty `empty.actors=[]` refused before spawn with the required no-actor line; `--override qa-proof` ran harmless `python -c "print('OK')"` and recorded `actor=- seat_address=empty@<project>`, exit 0. A PM→BA send created/logged the correctly addressed message; delivery was `failed` only because the deliberately fake local sessions were dead.

Findings:

1. **blocking — AC43/AC68 test isolation regression.** With the required `TMPDIR=$PWD/devrun-tmp`, temporary fixtures reside under the checkout’s Git root. Baseline status tests then receive a root-commit project instead of `None`, producing four errors/failures; the doctor-finding fixture’s generated project file is treated as an untracked Git project file, producing the three AC43 errors. Evidence: `devrun-tmp/suite.err`, lines 322–442. Fix the affected test fixture/environment isolation so its intended non-Git cases remain non-Git under the mandated private TMPDIR, without weakening the specified tracked-project-file identity rule.

No tracked files changed; only `devrun-tmp/` QA artifacts were created.

blocking: AC43 and AC68 failed under the mandated private `TMPDIR` run.
