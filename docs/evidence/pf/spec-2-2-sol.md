# PF spec revision 2.2

Updated `docs/specs/2026-10-18-anjir-pf-design.md` to revision 2.2, status proposed, applying only pm finding P1:

- R7 permits Claude `--safe-mode` as a no-value, single-occurrence switch.
- AC11 adds separate passing BA and Co-PM launch forms with matching seat-run models, and refusal of duplicate `--safe-mode`.
- Added one revision-table row citing the pm answer, blocking report and process evidence. The Co-PM launcher is located in §2.21 in this copy, referencing the §2.11 launcher-variable contract.
- No other specification content changed.

## Verification

Command:

```sh
/Users/user/.anjir/venv/bin/python -B scripts/traceability.py docs/specs/2026-10-18-anjir-pf-design.md < /dev/null
```

Output:

```text
OK: 10 requirements, 20 criteria
```

Exit: 0. `git diff --check` also exited 0. No test suite was run; no implementation or acceptance-test pass is claimed. No git writes were performed.

OK
