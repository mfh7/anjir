# F5 plan review: plan-review seat, literal dry run (kenari/deepseek-v4-1-flash via opencode), plan revision 2

Run 2026-09-28 10:43-11:05 WIB in the disposable copy ~/work/worktrees/anjir/f5-dry (commits: b721a6f 8b4c841 0112c99 ). Full log: pm scratchpad f5-pr2-dry.txt (F5 log size   151144 bytes). Final part of the log verbatim:

```
re not in this base. So `docs/decisions.md` is staged unchanged (no diff). That's a plan assumption mismatch worth recording, but adding an unchanged file is harmless.

Now execute the literal `git add` line from the plan. It will fail on missing paths if any named file doesn't exist. Named: `docs/decisions.md docs/intent/f5.md docs/plans/2026-09-28-anjir-f5.md docs/specs/2026-09-28-anjir-f5-design.md docs/reviews/f5-ba-spec.md docs/reviews/f5-plan-review-opus.md docs/reviews/f5-*.md docs/roadmap.md CHANGELOG.md pyproject.toml uv.lock`. All now exist. Let's run it.
$ git add docs/decisions.md docs/intent/f5.md docs/plans/2026-09-28-anjir-f5.md docs/specs/2026-09-28-anjir-f5-design.md docs/reviews/f5-ba-spec.md docs/reviews/f5-plan-review-opus.md docs/reviews/f5-*.md docs/roadmap.md CHANGELOG.md pyproject.toml uv.lock 2>&1; echo "ADD_EXIT=$?"; echo "---staged---"; git diff --cached --name-only
ADD_EXIT=0
---staged---
CHANGELOG.md
docs/intent/f5.md
docs/plans/2026-09-28-anjir-f5.md
docs/reviews/f5-ba-spec.md
docs/reviews/f5-code-review.md
docs/reviews/f5-plan-dryrun-deepseek.md
docs/reviews/f5-plan-review-opus.md
docs/reviews/f5-qa.md
docs/reviews/f5-retro.md
docs/roadmap.md
docs/specs/2026-09-28-anjir-f5-design.md
pyproject.toml
uv.lock
> build · deepseek-v4-1-flash
`docs/decisions.md` is not staged because it's unchanged (no diff) — as expected. Now commit 3:
$ git commit -m 'docs(anjir): record F5 protocol release 0.13.1-or-0.13.2' 2>&1 | tail -5; echo "COMMIT_EXIT=$?"; git log --oneline -4; echo "---status---"; git status --short
create mode 100644 docs/reviews/f5-plan-dryrun-deepseek.md
 create mode 100644 docs/reviews/f5-plan-review-opus.md
 create mode 100644 docs/reviews/f5-qa.md
 create mode 100644 docs/reviews/f5-retro.md
 create mode 100644 docs/specs/2026-09-28-anjir-f5-design.md
COMMIT_EXIT=0
b721a6f docs(anjir): record F5 protocol release 0.13.1-or-0.13.2
8b4c841 test(anjir): lock protocol extraction boundary
0112c99 refactor(anjir): extract protocol ledger rules
ef3786a Merge pull request #4 from mfh7/roadmap-f3
---status---
> build · deepseek-v4-1-flash
> build · deepseek-v4-1-flash
Commit 3 done, tree clean. Now **Task 4** — conditional. The plan says: "If F4 releases after Task 3 but before F5 merges, rebase..." — not applicable. But Task 4 also says: "On all required states—F5-only, F4-then-F5, and F5-then-F4—run the two full clean-environment suite commands ... and the existing import-surface test. On the two combined states, assert both stale constants and no cross-import."

For the F5-only state, I can run the checks. The combined states require F4's branch content, which exists as dangling commits (9ee39b5, 70e360a). Let me attempt the F5-only assertions and record that combined states need F4 merged (PM step, not available).
$ env -i HOME="$HOME" PATH="$PATH" UV_CACHE_DIR="$PWD/.uv-cache" python3 tests/test_foundation.py TestFoundationNet.test_import_surface_is_kept -v 2>&1 | grep -E "^(Ran|OK|FAILED|ERROR)"; echo "P3=$?"
env -i HOME="$HOME" PATH="$PATH" UV_CACHE_DIR="$PWD/.uv-cache" python3.12 tests/test_foundation.py TestFoundationNet.test_import_surface_is_kept -v 2>&1 | grep -E "^(Ran|OK|FAILED|ERROR)"
echo "--- stale asserts (F5-only) ---"
env -i HOME="$HOME" PATH="$PATH" UV_CACHE_DIR="$PWD/.uv-cache" python3 -c 'import anjir; from anjirlib.core import protocol; assert anjir.STALE_RESERVED is protocol.STALE_RESERVED; print("STALE_RESERVED identity OK")'; echo "EXIT=$?"
env -i HOME="$HOME" PATH="$PATH" UV_CACHE_DIR="$PWD/.uv-cache" python3.12 -c 'import anjir; from anjirlib.core import protocol; assert anjir.STALE_RESERVED is protocol.STALE_RESERVED; print("STALE_RESERVED identity OK")'; echo "EXIT=$?"
Ran 1 test in 0.004s
OK
P3=0
Ran 1 test in 0.004s
OK
--- stale asserts (F5-only) ---
STALE_RESERVED identity OK
EXIT=0
STALE_RESERVED identity OK
EXIT=0
> build · deepseek-v4-1-flash
The combined-state checks (F4-then-F5, F5-then-F4) can't be produced without F4 being merged/branched in. Let me try to see whether the dangling F4 commits can be combined for the F4-then-F5 state. The F4 commits modify `anjir.py` and `tests/`, so a rebase would be needed. That's a PM/rebase step. I'll record it as not executable in this dry run.

Let me do the F5-only full suite runs per Task 4 (already effectively done, but Task 4 explicitly requires it on the release tree):
$ env -i HOME="$HOME" PATH="$PATH" UV_CACHE_DIR="$PWD/.uv-cache" python3 -m unittest discover -s tests -t tests > /tmp/t4full3.log 2>&1; echo "F5ONLY3_EXIT=$?"; grep -E "^(Ran|OK|FAILED|ERROR)" /tmp/t4full3.log
env -i HOME="$HOME" PATH="$PATH" UV_CACHE_DIR="$PWD/.uv-cache" python3.12 -m unittest discover -s tests -t tests > /tmp/t4full312.log 2>&1; echo "F5ONLY312_EXIT=$?"; grep -E "^(Ran|OK|FAILED|ERROR)" /tmp/t4full312.log
F5ONLY3_EXIT=0
Ran 489 tests in 49.251s
OK
F5ONLY312_EXIT=0
Ran 489 tests in 48.477s
OK
> build · deepseek-v4-1-flash
Now let me verify the three structural tests actually fail when they should (mutation sanity check), which is part of "whether the tests prove what they claim". Let me do a quick mutation test in a scratch copy without committing.
! permission requested: external_directory (/tmp/*, /tmp/f5mut/*); auto-rejecting
✗ cd /tmp && rm -rf f5mut && cp -R /Users/user/work/worktrees/anjir/f5-dry f5mut 2>/dev/null; cd f5mut && python3 - <<'EOF'
# Mutation 1: add a facade definition of a moved name -> test 2 must fail
src=open('anjir.py').read()
src=src.replace('# ---------- envelope and replies', 'def open_blocks(*a, **k):\n    raise RuntimeError("dup")\n\n\n# ---------- envelope and replies',1)
open('anjir.py','w').write(src)
EOF
cd /tmp/f5mut && (cd tests && env -i HOME="$HOME" PATH="$PATH" UV_CACHE_DIR="$PWD/../.uv-cache" python3 -m unittest test_protocol.TestProtocolExtraction -v) 2>&1 | grep -E "test_|Ran|OK|FAILED" failed
Error: The user declined this tool call
Error: Step interrupted
```

pm note (2026-09-28 11:08 WIB): the F5 dry run applied Tasks 1-4 and ran 489 tests OK on python3 and python3.12 after each product commit; it then started an unrequested mutation experiment in /tmp, which opencode auto-rejected (external_directory), so the run ended with exit 1 and no final verdict line. The pm accepts the recorded gate evidence as the dry-run result; it flagged one real inconsistency: spec §5.2 check 7 still names 0.14.0/0.15.0 against the newest decision row.
