OK

# LANE-PRUNE part A — code review 2 (code-reviewer, strict)

Range `d06c3d9..578b3fc` (fix 1) on branch `lane-prune`, clone `/private/tmp/pm-lp-cr1/clone` at `578b3fc`.
I checked it against spec revision 2 (`docs/specs/2026-11-07-anjir-lane-prune-design.md`) and plan revision 2
(`docs/plans/2026-11-08-anjir-lane-prune.md`). I also checked whether each round-1 finding is closed
(`docs/reviews/lane-prune-partA-review-1.md`: B1, B2, m1-m5).

Verdict: both blocking findings are closed. My round-1 mutations B1 and B2 are now killed, and so are two
sibling mutants of each. Fix 1 adds no defect against the spec or the plan. Two minor points remain (n1, n2).

## Commands run (cwd = clone, stdin `/dev/null`)

```
python3 -m unittest discover -s tests -t tests -p test_lane_liveness.py     Ran 21 tests in 0.241s   OK
python3 -m unittest discover -s tests -t tests -p test_quota_lib.py         Ran 224 tests in 0.298s  OK
python3 -m unittest discover -s tests -t tests -p test_capacity_machine.py  Ran 73 tests in 1.345s   OK
python3 -m unittest discover -s tests -t tests -p test_quota.py             Ran 41 tests in 1.827s   OK
python3 -m unittest discover -s tests -t tests -p test_pm_launcher.py       Ran 22 tests in 19.316s  OK
python3 -m unittest discover -s tests -t tests -p test_refresh.py           Ran 25 tests in 6.801s   OK
```

### Mutations

The mutations ran through a helper script, `$TMPDIR/cr2/mutate.py`, kept outside the clone. For each one, the
script saved the original bytes, applied a single exact-string edit (it asserted the target occurs exactly once),
ran the focused file with stdin `/dev/null`, wrote the original bytes back, and compared sha256:

```
B1   account_guard.guard_launch: refuse_unusable(account, "pm-launch", ...) -> refuse_unusable("b", ...)
     test_pm_launcher.py  Ran 22  FAILED (failures=1)  KILLED  by test_plain_claude_refuses_account_a
B1b  account_guard.guard_launch: `if account is None:` -> `if account in (None, "a"):`  (skip account a)
     test_pm_launcher.py  Ran 22  FAILED (failures=1)  KILLED  by test_plain_claude_refuses_account_a
     restored account_guard.py 96e38fbdbfed8e778c2deb5e0cbf23756a6d7ebabf76302d8554dbb94c937bb9 (match)
B2   scripts/quota fetch_claude: claude_liveness("b" if config_dir else "a", ...) -> claude_liveness("a", ...)
     test_quota.py        Ran 41  FAILED (failures=1)  KILLED  by test_each_lane_passes_its_own_account_key
B2b  same line -> claude_liveness("b", config_dir)
     test_quota.py        Ran 41  FAILED (failures=1)  KILLED  by test_each_lane_passes_its_own_account_key
     restored scripts/quota 286fa23a8b68c91d91add1b1e75e24e73f8d63090e007aad3d904cece98bee52 (match)
M1   quota_lib.write_liveness_entry: `fcntl.flock(lock, fcntl.LOCK_EX)` -> `pass`
     test_lane_liveness.py Ran 21 FAILED (failures=1) KILLED by test_concurrent_writers_serialize_on_a_sibling_lock_file
M2   quota_lib.claude_liveness: drop `isinstance(cached.get("reason"), str)`
     test_lane_liveness.py Ran 21 FAILED (failures=1) KILLED by test_entry_with_non_string_reason_is_not_valid
M2b  quota_lib.claude_liveness: drop `not isinstance(cached.get("checked_at"), bool)`
     test_lane_liveness.py Ran 21 OK                  SURVIVES (see n1)
M2c  quota_lib.read_liveness: `except (OSError, ValueError, RecursionError)` -> `except (OSError, ValueError)`
     test_lane_liveness.py Ran 21 FAILED (errors=1)   KILLED by test_deeply_nested_file_reads_as_empty
     restored quota_lib.py 6b76424f2a2692bf20fb59686a8ca43515372d12e5f8896a81b8501cd57aff04 (match)
M3   account_guard.account_of: `env.get("HOME") or os.path.expanduser("~")` -> `os.path.expanduser("~")`
     test_refresh.py      Ran 25  FAILED (failures=1)  KILLED  by test_config_dir_matches_the_environment_home
     restored account_guard.py 96e38fbdbfed8e778c2deb5e0cbf23756a6d7ebabf76302d8554dbb94c937bb9 (match)
```

The B1 and B2 results match the developer's record in `.devrun/lane-prune/facts/fix-1-mutations.md`, including
the same sha256 for `scripts/quota` and for `account_guard.py` at `578b3fc`.

## Round-1 findings

- **B1 closed.** `tests/test_pm_launcher.py:1961-1976` launches plain `claude` against a reader that answers not
  usable for `None` only. It asserts code 2, the `pm-launch: Claude account a is not usable:` prefix,
  `seen == [None]` and that no runner started. `:1984` pins `seen == ["~/.claude-b"]` for a `claude-b` launch.
  B1 and B1b are killed.
- **B2 closed.** `tests/test_quota.py:803-810` and `:825-831`: the fake records `(account, config_dir)`, and
  the test asserts `[("a", None), ("b", "~/.claude-b")]`. B2 and B2b are killed.
- **m1 closed.** `scripts/quota_lib.py:413-442`: an exclusive `flock` on `<path>.lock` now covers the re-read,
  the temp write and the `os.replace`. M1 is killed. I checked the lock for regressions:
  - The lock is opened inside the existing `OSError` boundary, and a failure there returns, so an unwritable
    directory still skips the write without raising (R2).
  - An `OSError` from `flock` itself is caught in the inner block.
  - The temp-file cleanup is unchanged.
  - The fd closes through `with lock`, which releases the lock.
  - Python fds are not inheritable, so no child holds the lock.
  - Readers take no lock. That is safe because `os.replace` is atomic.
  - The new thread test is deterministic. Without the lock the second writer always finishes first and the
    first writer's stale re-read overwrites it. With the lock the second writer blocks on `flock`; per-open-file
    `flock` conflicts between two `open()`s in one process on Darwin and Linux. The `time.sleep(0.1)` is not
    needed for correctness. The two updated `os.listdir` assertions follow from the lock file
    (plan-ambiguities "Part A fix 1" item 1, accepted).
- **m2 closed in code; one check is untested (n1).** `scripts/quota_lib.py:408` and `:453-455`. M2 and M2c are
  killed; M2b survives.
- **m3 closed** (`account_guard.py:53`, test `tests/test_refresh.py:2299`, M3 killed). One loose end remains,
  see n2.
- **m4 closed.** `tests/test_refresh.py:2244-2246` now uses the strict ISO pattern, the same as
  `test_pm_launcher.py`.
- **m5 closed.** A note was appended to `.devrun/lane-prune/facts/task-4-mutations.md`, as the developer
  reports.

## Findings

### n1 — minor (test strength, R2): the "bool `checked_at` is not valid" test does not detect its own check

Evidence: mutant M2b survives (above). `tests/test_lane_liveness.py:313-316` writes `checked_at: True` with
`NOW` as the clock. `NOW - True` is far past the 6 h TTL, so the entry is stale and a fresh read happens even
when the bool check is missing. The test cannot tell the two apart.

When does the check matter? Only when the fresh read gives no definite answer. Then
`claude_liveness` falls back on `cached if valid` (`quota_lib.py:463`). Without the check, a `{"usable": false,
"checked_at": true}` entry would be returned, and the refusal would be dated 1970. It would not crash: m2's
`KeyError` came from `reason`, and that case is covered. Only this code writes the file, so this is not
blocking.

Fix: in the test, use a reader that gives no answer (raises), with `{"usable": False, "reason": "x",
"checked_at": True}` cached. Assert the result is `{"usable": True, "reason": "", "checked_at": None}`.

### n2 — minor (R13, follow-on to m3): account resolution and the profile read now use different HOMEs

Evidence: `account_guard.py:53` resolves account b against `env["HOME"]/.claude-b`. `refuse_unusable`
(`account_guard.py:97`) still passes the literal `"~/.claude-b"`, and the reader expands it with the process HOME
(`quota_lib.py:139`, `:144`). The cache path also uses the process HOME (`quota_lib.py:369`).

If the launch environment's HOME ever differed from the process HOME, the guard would classify the launch as b
from one directory but read b's token from the other. Today `_env_for_pm` copies `os.environ`
(`pm_launcher.py:111`) and refresh receives the process env, so the two are the same and nothing is wrong
against the spec.

Fix (optional): pass the resolved config dir (`os.path.join(<env HOME>, ".claude-b")`) to the reader. Or revert
to the process HOME and note that R13's `<HOME>` means the process HOME. Either way, use one HOME for both
steps.

### Other checks, no finding

- R2's "one JSON file" holds: the sibling `.lock` file is empty, holds no entry and no secret (R18), and lives in
  the same `.anjir` directory under the call-time HOME. Tests create it only under the temporary HOME.
- AC15 is not affected: fix 1 adds no print, log, key, token or Atria string to `scripts/quota_lib.py` or
  `anjirlib/core/account_guard.py` (diff inspected).
- No production change outside `account_guard.py:53` and `quota_lib.py:10,408,413-442,453-455`.
- `test_deeply_nested_file_reads_as_empty` writes 400 KB under the temporary HOME and runs in well under a second.

## Developer plan-ambiguity readings (fix 1)

I accept items 1-3 in `.devrun/lane-prune/plan-ambiguities.md` "Part A fix 1": the lock file in the listing
assertions, the m3 test's placement in `test_refresh.py`, and the 200000-deep nesting input.
