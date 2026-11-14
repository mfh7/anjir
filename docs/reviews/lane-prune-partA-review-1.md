blocking: two test gaps let a wrong account choice pass — `guard_launch` (R11/R13) and `fetch_claude` (R4/R2) can read or store the wrong Claude account and every test stays green (mutations B1, B2 survive)

# LANE-PRUNE part A — code review 1 (code-reviewer, strict)

Range `3b550c3..4225ee9` (Tasks 1-4) on branch `lane-prune`, clone `/private/tmp/pm-lp-cr1/clone` at `4225ee9`.
Checked against spec revision 2 (`docs/specs/2026-11-07-anjir-lane-prune-design.md`) and plan revision 2
(`docs/plans/2026-11-08-anjir-lane-prune.md`). Requirements in scope: R1-R4, R11-R13, R18, R19.

## Commands run (cwd = clone, stdin `/dev/null`)

```
python3 -m unittest discover -s tests -t tests -p test_lane_liveness.py     Ran 17 tests in 0.055s   OK
python3 -m unittest discover -s tests -t tests -p test_quota_lib.py         Ran 224 tests in 0.312s  OK
python3 -m unittest discover -s tests -t tests -p test_capacity_machine.py  Ran 73 tests in 1.315s   OK
python3 -m unittest discover -s tests -t tests -p test_preflight.py         Ran 5 tests in 0.615s    OK
python3 -m unittest discover -s tests -t tests -p test_quota.py             Ran 40 tests in 1.972s   OK
python3 -m unittest discover -s tests -t tests -p test_pm_launcher.py       Ran 21 tests in 20.174s  OK
python3 -m unittest discover -s tests -t tests -p test_refresh.py           Ran 24 tests in 6.290s   OK
python3 -m unittest discover -s tests -t tests -p test_seat_runner.py       Ran 34 tests in 89.766s  OK
python3 -m unittest discover -s tests -t tests -p test_pm_start.py          Ran 41 tests in 8.839s   OK
```

AC15 part A, re-run at `4225ee9` (the developer's record was taken at `ce6e10d` with Task 4 still uncommitted):

```
rg 'print\(.*(key|token)|log.*(Authorization|x-api-key)|insufficient_quota|x-api-key|quota_exhausted_at|atria-keys'
   scripts/quota_lib.py scripts/quota anjirlib/core/account_guard.py                       -> no matches
git diff --stat 3b550c3 4225ee9 -- scripts/atria-usage.py tests/test_atria_usage.py         -> empty
git cat-file -t c07cdc5                                                                      -> commit
```

Mutations I ran to check test gaps. For each one I edited the file, ran the focused file, then wrote the original
bytes back and checked sha256:

```
B1  anjirlib/core/account_guard.py guard_launch:
    refuse_unusable(account, "pm-launch", ...)  ->  refuse_unusable("b", "pm-launch", ...)
    python3 -m unittest discover -s tests -t tests -p test_pm_launcher.py   Ran 21 tests in 20.136s  OK   (SURVIVES)
    restored: c485bb6733f2d27995dbb07d68e3592af0700a926fe81f24e9d257cb61b6c48e (= HEAD blob)

B2  scripts/quota fetch_claude:
    claude_liveness("b" if config_dir else "a", config_dir)  ->  claude_liveness("a", config_dir)
    python3 -m unittest discover -s tests -t tests -p test_quota.py         Ran 40 tests in 1.873s   OK   (SURVIVES)
    restored: 286fa23a8b68c91d91add1b1e75e24e73f8d63090e007aad3d904cece98bee52 (= HEAD blob)

git status --short after both restores: clean (before this report was written)
```

## Findings

### B1 — blocking (test gap, R11, R13): no launch test pins which account `guard_launch` checks

Evidence: `anjirlib/core/account_guard.py:105-110`; `tests/test_pm_launcher.py:1874-1990`. Every refusal case in
`PmAccountGuardTest` resolves to account b: `claude-b`, or `claude` with `CLAUDE_CONFIG_DIR=<HOME>/.claude-b`. No
test launches plain `claude` against a reader that answers not usable for `None`. No test checks which config dir
the reader receives on a launch: `test_reader_called_once_and_no_token_in_refusal` counts `seen` but never looks at
what is in it. Mutation B1 makes every guarded launch read account b. A `claude` (account a) PM would then be
refused because of b's dead subscription, or started on a dead a. All 21 tests still pass. The same holds for a
`guard_launch` that returns early for account a. The plan's mutation design leaves this function open: the task-4
globs exclude `x_guard_launch` (17 mutants never run, `task-4-mutations.md` "out of the selected set"), and manual
row M4a only deletes the call. The refresh tests do pin `account_of("claude") == "a"`, but only through
`guard_refresh`, not `guard_launch`.

Fix: in `PmAccountGuardTest`, add these checks:
- `launch(("claude", "--permission-mode", "acceptEdits"))` with a recording reader that returns `B` for `None` and
  `A` otherwise. It must raise code 2, the text must start with `pm-launch: Claude account a is not usable:`, the
  reader must have seen `[None]`, and nothing may run.
- In `test_reader_called_once_and_no_token_in_refusal`, assert `seen == ["~/.claude-b"]`.

Either check kills B1.

### B2 — blocking (test gap, R4, R2, I1): no aiquota test pins the account key `fetch_claude` hands to the liveness check

Evidence: `scripts/quota:263`; `tests/test_quota.py:786-875`. Every fake `claude_liveness` in
`TestClaudeLaneLiveness` decides by `config_dir` and ignores `account` (`:803`, `:812-816`, `:825`, `:854`). Mutation
B2 passes `"a"` for both lanes and all 40 tests still pass. With the real cache, the Claude B lane then stores b's
not-usable verdict under `claude:a`. The `Claude` lane, which reads that same key, disappears for up to 6 h.
`capacity.sh --machine` shares the cache file (`default_fetchers` reads `claude:a`), so it drops account a too, and
PF then refuses account a with "missing required window". A usable account is removed with no definite answer about
it: that breaks I1 and R4 ("a not-usable account makes *the* lane absent").

Fix: make the `TestClaudeLaneLiveness` fake record `(account, config_dir)`. Assert `("a", None)` for a `Claude`
tick and `("b", "~/.claude-b")` for a `Claude B` tick. Another way: one tick per lane with the real
`claude_liveness`, a stub `claude_profile_data` and a temporary `HOME`, then assert that b's verdict is stored under
`claude:b` and `claude:a` is untouched. Either kills B2.

### m1 — minor (R2): the cache's read-modify-write is not serialized

Evidence: `scripts/quota_lib.py:412-431` (`write_liveness_entry` re-reads the file, then calls `os.replace`). The
aiquota `Claude` and `Claude B` workers start together (`scripts/quota:524-525`), and `capacity.sh` can run at the
same moment. Two writers that both read before either replaces lose one entry. The effect is one extra profile GET
inside 6 h, never a wrong removal, so I1 holds. But R2's "writing one entry keeps every other entry" can fail under
concurrency. Fix: hold an `fcntl.flock` on a sibling lock file around the read and the replace. Otherwise, document
the limit in the docstring.

### m2 — minor (R2, R11): a malformed cache entry can raise instead of degrading

Evidence: `scripts/quota_lib.py:440-441` (an entry is valid when `usable` is a bool and `checked_at` is a number).
`reason` is not checked, and `True`/`False` count as numbers. The entry `{"usable": false, "checked_at": 1}` makes
`refuse_unusable` raise `KeyError` (`account_guard.py:101`, `entry['reason']`), a traceback instead of the R11
`AnjirError`. In aiquota the same `KeyError` goes to the generic `Exception` branch, so the lane shows an error
instead of being removed. `read_liveness` also lets `RecursionError` from deeply nested JSON escape
(`quota_lib.py:405-408`), against R2's "a corrupt file never fails a caller". Only this code writes the file, so the
risk is low. Fix: also require `isinstance(cached.get("reason"), str)` and `not isinstance(checked_at, bool)`, and
catch `RecursionError` in `read_liveness`.

### m3 — minor (R13): `account_of` compares against the process HOME, not the launch environment's HOME

Evidence: `account_guard.py:52` uses `os.path.expanduser("~")`. R13 says `<HOME>/.claude-b`. `pm_launcher.launch`
and `refresh_main` both carry an explicit environment. Today the two HOMEs are the same. Fix (optional): use
`env.get("HOME") or os.path.expanduser("~")`.

### m4 — minor (test strength, R12): the refresh refusal regex is looser than the launch one

Evidence: `tests/test_refresh.py:2244` `\(checked .*Z\)` against `tests/test_pm_launcher.py:1878`
`\(checked \d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ\)`. Fix: use the strict ISO pattern in both.

### m5 — minor (mutation evidence): one equivalence claim depends on the environment

`x_refresh_executable__mutmut_9/11` (`encoding=None` or omitted) is equivalent only while the locale encoding is
UTF-8. Python 3.12 coerces the C locale (PEP 538), so the claim holds in practice, but it is not equivalent for
every input. The other claims hold:
- `x_write_liveness_entry__mutmut_41`: a dead store after `os.replace`.
- `x_account_of__mutmut_22`: `"XXXX"` matches no account name.
- `x_refresh_executable__mutmut_13`: `"UTF-8"` is the same codec.
- `x_refresh_executable__mutmut_14`: `"--" not in ""` refuses just as `None` does.

Manual rows M2a-M2b, M3a-M3c and M4a-M4d match the plan's table, with sha256 revert evidence. They cannot reveal B1
or B2, because no plan row mutates the account argument.

### Correctness against the spec

These match the spec:
- R1: `classify_claude_profile`, `quota_lib.py:371-390`. Types, field locations and the reason format all match.
- R2: TTL `<`, atomic `mkstemp` then `os.replace`, other entries kept, no answer leaves the file unchanged, no entry
  counts as usable.
- R3: the skip comes before `claude_rows` and outside the `state=unknown` boundary; `machine_exit` runs over the
  printed lines; human output untouched.
- R4: `_NotUsable` pops the lane under the lock; the `_Waiting` and error branches skip a lane that is absent;
  `render` and the self-test are unchanged.
- R11: the guard sits after `validate_pm_harness` and the Pi branch and before `ensure_runner`
  (`pm_launcher.py:156-157`); there is one fresh read, with the cache as fallback.
- R12: the guard sits after model resolution and before `_check_handoff` (`refresh.py:421-422`).
- R13: the config dir is checked first, then the basename, then the session-script `exec` word through `shlex`;
  an unreadable script refuses with code 2.
- R18: no token in reasons or texts, and every new test uses fakes or the support-wide temporary `HOME`
  (`tests/support.py:397-423`).
- R19: covered by `tests/test_preflight.py:853`.

The only defects I found are the test gaps B1 and B2.

### Developer plan-ambiguity readings

All accepted:
- Task 1: scratch `pythonpath`, UTF-8, the mutmut_41 equivalent.
- Task 2: manual rows instead of a glob; extra failures; the failing-usage test now shows the skip suppressing the
  `state=unknown` line.
- Task 3: the "as today" comparison against a direct `fetch_claude_b()` call; the `if name in state` guard; the
  handler order.
- Task 4: the unselected globs (but see B1: one consequence of leaving them out is a live gap); the shifted Atria
  line numbers; the scratch `pyproject.toml`; relying on the support-wide `HOME` instead of a per-class swap. The
  plan's "each new test sets `HOME`" is met by `tests/support.py:408`, which runs for every `TestCase`.
