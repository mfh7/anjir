# ANJIR FV: versioning Implementation Plan

Plan revision 5 (rev 5: Opus whole-branch review fixes 1-11 applied on `fv` — CHANGELOG accuracy against cited commits, the redundant local `tomllib` import in `version()` removed, the release-rule wording in docs/reference.md corrected). Rev 4 (rev 4: Luna Maya `m-e4ea28639fab` blocking 1, Task 2 Step 1 checks each target against an exact expected subject prefix; pm ran the check: 15 ok). Rev 3 ( FU merged as `2f0b947` with 473 tests after its Opus review fixes; counts and `2f0b947` filled in). Rev 2 ( Fabian `m-d21a45623554` blocking 1 uv.lock carries the version, 2 FR target, note 5). Rev 1: pm `claude-opus-5-5`, 2026-09-26.

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give anjir a visible SemVer version (`anjir --version`), a `CHANGELOG.md` covering every slice since v1, annotated git tags on each past slice, and a written release rule so every later merge bumps, logs and tags.

**Architecture:** `pyproject.toml` (from FU) is the single source of the version. `anjir --version` reads it with `tomllib`; a test ties it to the newest `CHANGELOG.md` heading. Past slices get retroactive annotated tags on their merge commit, or on their last commit where the merge was pruned (C4, C5) or never existed.

**Tech Stack:** Python stdlib (`tomllib`, `argparse`), git.

**Spec:** `docs/specs/2026-09-25-anjir-foundation-design.md` §6 FV row (added by FU Task 5). User rule 2026-09-25 22:03 (memory `feedback_semver_changelog_per_merge`): every merge bumps SemVer, adds a CHANGELOG entry, tags; feature slice = minor, fix/refactor/docs = patch; 0.x until the CLI/API contract is declared stable.

**Approval scope:** the user said 2026-09-26 00:25 "lanjutkan semua, tanpa hitl": this covers writing this plan, its reviews, execution, the Opus review and the local merge. It does NOT cover pushing tags or branches to GitHub (`git push --tags` is refused from agent sessions anyway and is the user's call).

**Precondition:** FU is merged into master (FU's merge commit is `2f0b947` below; take its hash from `git log --merges --grep "Merge branch 'fu'" -1 --format=%h`).

## Global Constraints

- Stdlib only; Python 3.12 floor. Hot path unchanged: `--version` is parsed by argparse and exits before any database access.
- Tags are annotated (`git tag -a vX.Y.Z <commit> -m "..."`), local only.
- Version mapping (fixed here, reviewers check it against `git log`):

| Version | Slice | Tag target | Why that commit |
| --- | --- | --- | --- |
| 0.1.0 | v1 wrapper | `62ecbc2` | last v1 commit (final review fixes) |
| 0.2.0 | A2/A4 peer discovery for Codex | `f4e13b8` | single commit |
| 0.3.0 | B1 observability, hop budget | `e8eda19` | single feature commit |
| 0.4.0 | B2a waiting for answers | `86a709d` | merge |
| 0.5.0 | B2b verdict tracking | `b6d53c6` | merge |
| 0.6.0 | C1 roster and standup | `e71083b` | merge |
| 0.7.0 | C2 team name, neutral roster | `3e5ed1b` | single commit (after the `luna-maya` rename `31f4d2c`) |
| 0.8.0 | C3 seat handover | `94ebc70` | merge |
| 0.9.0 | C4 wrap handoffs | `d580a4a` | last C4 commit (merge pruned by FR) |
| 0.9.1 | C5 send fixes | `622c93e` | last C5 commit (merge pruned by FR) |
| 0.10.0 | F0-F2 foundation (3.12 floor, test net, API skeleton) | `bc398a8` | merge |
| 0.10.1 | FT test split | `231833e` | merge |
| 0.10.2 | FR repo split | `ab9fd2e` | last commit named for FR (Fabian 2) |
| 0.10.3 | README rewrite, docs/reference.md | `b8638e2` | merge |
| 0.11.0 | FU uv packaging | `2f0b947` | merge |
| 0.12.0 | FV versioning (`anjir --version`) | FV's merge | this plan, Task 3 |

- Gate after every task from the worktree root: `python3.12 -m unittest discover -s tests -t tests > /tmp/fv12.log 2>&1; grep -E "^(Ran|OK|FAILED)" /tmp/fv12.log; python3 -m unittest discover -s tests -t tests > /tmp/fv3.log 2>&1; grep -E "^(Ran|OK|FAILED)" /tmp/fv3.log`. Baseline = FU's final count (473); Task 1 adds 3.
- Worktree `~/work/worktrees/anjir/fv`, branch `fv` from master after the FU merge.
- Commit messages end with the attribution lines given by the session running the task.

## Review Focus

1. **`--version` run outside the checkout** (through the wrapper, cwd in another repo): must still find `pyproject.toml` next to `anjir.py`, not in cwd. Test in Task 1.
2. **CHANGELOG, pyproject and uv.lock drift** (someone bumps one, forgets another; `uv.lock` records the project version, Fabian 1): tests compare all three. Task 1.
3. **Tag on the wrong commit** (a hash typo in the table): Task 2 verifies each target's subject line before tagging.
4. **Re-running Task 2** (tags exist): must not move or duplicate a tag; `git tag -a` refuses an existing name, and the step checks first.

---

### Task 1: `anjir --version` and CHANGELOG

**Files:**
- Modify: `anjir.py` (argparse setup in `main`), `pyproject.toml` (`version`)
- Create: `CHANGELOG.md`
- Test: `tests/test_packaging.py`

- [ ] **Step 1: failing tests** (append to `tests/test_packaging.py`)

```python
class TestVersion(unittest.TestCase):
    def test_version_flag_matches_pyproject_from_any_cwd(self):  # review focus 1
        import tomllib
        with open(os.path.join(REPO, "pyproject.toml"), "rb") as f:
            want = tomllib.load(f)["project"]["version"]
        with tempfile.TemporaryDirectory() as cwd:
            r = subprocess.run([sys.executable, os.path.join(REPO, "anjir.py"), "--version"], cwd=cwd,
                               capture_output=True, text=True, timeout=30)
        self.assertEqual((r.returncode, r.stdout.strip()), (0, f"anjir {want}"))

    def test_changelog_top_entry_is_the_version(self):  # review focus 2
        import tomllib
        with open(os.path.join(REPO, "pyproject.toml"), "rb") as f:
            want = tomllib.load(f)["project"]["version"]
        with open(os.path.join(REPO, "CHANGELOG.md")) as f:
            top = next(l for l in f if l.startswith("## ["))
        self.assertTrue(top.startswith(f"## [{want}]"), top)

    def test_uv_lock_records_the_version(self):  # Fabian rev 1, 1
        import tomllib
        with open(os.path.join(REPO, "pyproject.toml"), "rb") as f:
            want = tomllib.load(f)["project"]["version"]
        with open(os.path.join(REPO, "uv.lock"), "rb") as f:
            pkg = next(p for p in tomllib.load(f)["package"] if p["name"] == "anjir")
        self.assertEqual(pkg["version"], want)
```

- [ ] **Step 2:** run `python3.12 -m unittest discover -s tests -t tests -p test_packaging.py`. Expected: 2 failures (`--version` unknown; no `CHANGELOG.md`; `uv.lock` already says 0.0.0, matching `pyproject.toml`, so that test passes).
- [ ] **Step 3: implement.** In `anjir.py`, next to `venv_dir`:

```python
def version():
    """FV: the version lives in pyproject.toml next to this file (the checkout the wrapper runs).
    tomllib is imported at module level; the hot path never calls this function."""
    with open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "pyproject.toml"), "rb") as f:
        return tomllib.load(f)["project"]["version"]
```

In `main`, right after `p = argparse.ArgumentParser(prog="anjir")` and before `sub = p.add_subparsers(...)`, add a lazy action, so the file is read only when `--version` is given (argparse runs it while parsing, before the required-subcommand check):

```python
    class _Version(argparse.Action):  # FV: lazy, the hot path never reads pyproject.toml
        def __init__(self, option_strings, dest, **kw):
            super().__init__(option_strings, dest, nargs=0, **kw)

        def __call__(self, parser, ns, values, option_string=None):
            print(f"anjir {version()}")
            parser.exit()

    p.add_argument("--version", action=_Version)
```

`pyproject.toml`: `version = "0.12.0"` and drop the `# FV owns the real version` comment. Then `uv lock` (updates the `anjir` entry in `uv.lock`; `uv lock --check` exits 0).

`CHANGELOG.md` (Keep a Changelog layout, newest first). One entry per row of the mapping table, each with the date of its tag target (`git log -1 --format=%cs <commit>`) and 1-4 bullets taken from that slice's spec/plan goal line and commit subjects. Header:

```markdown
# Changelog

All notable changes to anjir. Versions follow [SemVer](https://semver.org/): a feature slice bumps the minor
version, a fix, refactor or docs change bumps the patch; 0.x until the CLI/API contract is declared stable.
Versions before 0.12.0 were tagged retroactively on 2026-09-26 (FV). The first release, called "v1 wrapper" in older docs, is 0.1.0.

## [0.12.0] - 2026-09-26
### Added
- `anjir --version`; `CHANGELOG.md`; git tags for every earlier slice; the release rule in docs/reference.md.
```

followed by `## [0.11.0] - <date>` down to `## [0.1.0] - <date>`.

- [ ] **Step 4:** rerun. Expected: OK.
- [ ] **Step 5: gate** (476 on both).
- [ ] **Step 6: commit** (include `uv.lock`) `feat(anjir): FV anjir --version and CHANGELOG from v1 to 0.12.0`.

### Task 2: retroactive tags

**Files:** none (git refs only).

- [ ] **Step 1: verify targets** (review focus 3). Each target's subject must start with the exact prefix below; any mismatch or unknown hash stops before any tag is made:

```sh
fail=0
while IFS='|' read -r v c want; do
  got=$(git log -1 --format=%s "$c" 2>/dev/null) || { echo "v$v $c: unknown commit"; fail=1; continue; }
  case "$got" in "$want"*) echo "ok   v$v $c" ;; *) echo "FAIL v$v $c: '$got'"; fail=1 ;; esac
done <<'EOF'
0.1.0|62ecbc2|fix(anjir): final review fixes (C1, I1-I3, M1-M7)
0.2.0|f4e13b8|feat(anjir): peer discovery for Codex sessions (A2, A4)
0.3.0|e8eda19|feat(anjir): B1 delivery observability
0.4.0|86a709d|Merge branch 'b2a'
0.5.0|b6d53c6|Merge branch 'b2b'
0.6.0|e71083b|Merge branch 'c1'
0.7.0|3e5ed1b|feat(anjir): C2 team name
0.8.0|94ebc70|Merge branch 'c3'
0.9.0|d580a4a|fix(anjir): C4 headless claude -p
0.9.1|622c93e|fix(anjir): C5 Opus review
0.10.0|bc398a8|Merge branch 'f0f2'
0.10.1|231833e|Merge branch 'ft'
0.10.2|ab9fd2e|docs: paths after the move out of agent-orchestrator (FR)
0.10.3|b8638e2|Merge readme
0.11.0|2f0b947|Merge branch 'fu'
EOF
[ "$fail" -eq 0 ] || { echo "STOP: fix the table, do not tag"; exit 1; }
```

0.1.0's target is the last v1 commit (the final review fixes); its subject does not say "v1", so the prefix names it exactly (Luna Maya rev 3, 1). Expected: 15 `ok` lines, exit 0.
- [ ] **Step 2: tag, skipping existing names** (review focus 4):

```sh
while read v c s; do
  git rev-parse -q --verify "refs/tags/v$v" >/dev/null && { echo "v$v exists, skipped"; continue; }
  git tag -a "v$v" "$c" -m "anjir $v: $s (tagged retroactively, FV)"
done <<'EOF'
0.1.0 62ecbc2 v1 wrapper
0.2.0 f4e13b8 A2/A4 peer discovery for Codex
0.3.0 e8eda19 B1 observability and hop budget
0.4.0 86a709d B2a waiting for answers
0.5.0 b6d53c6 B2b verdict tracking
0.6.0 e71083b C1 roster and standup
0.7.0 3e5ed1b C2 team name and neutral roster
0.8.0 94ebc70 C3 seat handover
0.9.0 d580a4a C4 wrap handoffs
0.9.1 622c93e C5 send fixes
0.10.0 bc398a8 F0-F2 foundation
0.10.1 231833e FT test split
0.10.2 ab9fd2e FR repo split
0.10.3 b8638e2 README rewrite
0.11.0 2f0b947 FU uv packaging
EOF
```

- [ ] **Step 3:** `git tag -l 'v*' --sort=v:refname` lists 15 tags, `git describe --tags 2f0b947` = `v0.11.0`.

### Task 3: release rule, review, merge, tag

- [ ] **Step 1:** `docs/reference.md`, new section "Releasing": every merge to master bumps `version` in `pyproject.toml` (feature = minor, fix/refactor/docs = patch, 0.x until declared stable), runs `uv lock`, adds the CHANGELOG entry in the same branch, and tags the merge commit `vX.Y.Z` (annotated). `test_changelog_top_entry_is_the_version` and `test_uv_lock_records_the_version` enforce the first three. Every slice plan ends with this release step. Commit `docs(anjir): FV release rule`.
- [ ] **Step 2:** gate (476 on both). Opus whole-branch review; fixes committed on `fv`.
- [ ] **Step 3:** merge `fv` into master `--no-ff` (`Merge branch 'fv': anjir FV versioning (0.12.0)`), then `git tag -a v0.12.0 <merge> -m "anjir 0.12.0: FV versioning"`.
- [ ] **Step 4: report:** tag list, test counts, and for the user: `git push origin master --tags` from their own terminal (agent sessions are gated, and pushing is the user's call).
