# ANJIR FR: move anjir into its own repository — Implementation Plan

Plan revision 2, approved (Fabian OK `m-e253fc39dcc0`, Luna Maya OK `m-ce959d5e205b`). Rev 2: Fabian dry run `m-65be86933de8`: directory-name test, manual settings step, .gitignore, project identity, file lists, single branch, office doc).

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans. Most steps change live state (the `anjir` symlink, repos, memory), so **pm runs them, not a subagent**. Steps use checkbox (`- [ ]`) syntax.

**Goal:** Create `~/VSCode/anjir`, a repository holding anjir's code, tests and design history (43 commits touching `anjir/`, the anjir specs and plans), laid out at the repository root. Then switch the live `anjir` to it, and leave a pointer in `agent-orchestrator`. The CLI's behaviour does not change.

**Architecture:** `git filter-repo` runs on a **fresh clone**; the original repository is never touched by it. It keeps only anjir's paths, renames `anjir/` to the root and `docs/superpowers/{specs,plans}/` to `docs/{specs,plans}/`, and rewrites history accordingly. The live cutover is one symlink change (`~/.local/bin/anjir`); every hook calls that symlink.

**Tech Stack:** git 2.x, `git-filter-repo` (installed: `/opt/homebrew/bin/git-filter-repo`), Python 3.12/3.14.

**Context:** user request 2026-09-25 22:06 ("kalau buat repo khusus anjirnya aja bisa?"), approved 22:09 ("ya, tulis plan FR"). The order is FR, then FV (SemVer, CHANGELOG, tags, which start in the new repo), then F3 and on.

**Approval scope:** this plan and its review only. **Execution needs a separate approval**, and Task 4 onwards needs its own explicit go, because it changes the live tool, adds a project config file, and deletes files from `agent-orchestrator`.

## Global Constraints

- Never run `git filter-repo` inside `/Users/user/VSCode/agent-orchestrator`, only in a fresh clone.
- Nothing is deleted from `agent-orchestrator` until Task 6, and only after the user's explicit go on that task.
- Tests in the new repo, from its root: `python3.12 -m unittest discover -s tests -t tests > /tmp/r.log 2>&1; grep -E "^(Ran|OK|FAILED)" /tmp/r.log`, and the same with `python3`. Expected: 449 OK on both.
- No GitHub remote in this plan. A remote is an outward action and a separate decision for the user.

## Review Focus

1. The history filter keeps every commit that touched a kept path. Commit count check: `git log --oneline` in the new repo against `git log --oneline -- <kept paths>` in the old one (Task 1 Step 4).
2. After the rename to the root, every path that runs still resolves: `tests/support.py` puts the parent of `tests/` on `sys.path`, `HERE = dirname(anjir.__file__)` finds `testdata/`, and `install_hooks` writes the `anjir` binary path (Task 2).
3. The project identity changes (Fabian rev 1, blocking 4). anjir scopes by the root commit of the cwd's repo, and the new repo's root commit differs (dry run: `73883338` against `934d3f25`). So:
   - every conversation, block, notice and pane handoff in `~/.anjir/state.db` stays with the old project;
   - `status`, `standup` and `gate` in `~/VSCode/anjir` start empty;
   - an open block on pm in the old project does not gate commits in the new repo.

   This is accepted, and it is written in the Task 8 report. Before cutover, Task 5 resolves or waives every open block in the old project, so no block is left without an owner.
4. `.claude/settings.json` with the ui5 plugin workaround must exist in the new repo before any agent commits there. Without it the `ui5-fiori-workflow` hook blocks git (global CLAUDE.md workaround section).

---

### Task 1: build the filtered repository (scratch only)

- [ ] **Step 1: paths file.** Write `$S/paths.txt` (`S` = a scratch dir outside both repos):

```
anjir/
docs/superpowers/specs/2026-09-22-anjir-wrapper-v1-design.md
docs/superpowers/specs/2026-09-23-anjir-b1-observability-design.md
docs/superpowers/specs/2026-09-24-anjir-b2-task-lease-design.md
docs/superpowers/specs/2026-09-24-anjir-b2a-waiting-for-answers-design.md
docs/superpowers/specs/2026-09-24-anjir-b2b-verdict-tracking-design.md
docs/superpowers/specs/2026-09-25-anjir-c1-roster-standup-design.md
docs/superpowers/specs/2026-09-25-anjir-c3-seat-handover-design.md
docs/superpowers/specs/2026-09-25-anjir-c4-wrap-design.md
docs/superpowers/specs/2026-09-25-anjir-foundation-design.md
docs/superpowers/specs/2026-09-25-memory-spike-tencentdb-design.md
docs/superpowers/plans/2026-09-22-anjir-wrapper-v1.md
docs/superpowers/plans/2026-09-23-anjir-b1-observability.md
docs/superpowers/plans/2026-09-24-anjir-b2a-waiting-for-answers.md
docs/superpowers/plans/2026-09-24-anjir-b2b-verdict-tracking.md
docs/superpowers/plans/2026-09-25-anjir-c1-roster-standup.md
docs/superpowers/plans/2026-09-25-anjir-c3-seat-handover.md
docs/superpowers/plans/2026-09-25-anjir-c4-wrap.md
docs/superpowers/plans/2026-09-25-anjir-c5-send-fixes.md
docs/superpowers/plans/2026-09-25-anjir-foundation-f0-f2.md
docs/superpowers/plans/2026-09-25-anjir-ft-test-split.md
docs/superpowers/plans/2026-09-25-anjir-fr-repo-split.md
research/2026-09-24-agent-office-concepts.md
evidence/anjir-ffp-1.md
handoff-anjir-wrapper-v1-execution.md
```

Before running, list the anjir files with `git ls-files | grep -i anjir`, and add any spec or plan committed after this plan was written: the FV plan, or a later revision of this one.

Deliberately left in agent-orchestrator (Fabian rev 1, 7):
- `research/2026-09-22-harness-native-orchestration-comparison.md` (harness track);
- `docs/atria-usage-notes.md` (executor notes, not anjir-specific);
- `harness/memory-inject/` (the A2 pilot record);
- `docs/research/2026-09-25-memory-recall-alternatives.md` (memory-research track).

`research/2026-09-24-agent-office-concepts.md` moves: it is the concept research for anjir's virtual office.

- [ ] **Step 2: clone and filter.**

```bash
git clone --no-local /Users/user/VSCode/agent-orchestrator "$S/anjir" && cd "$S/anjir" && \
git filter-repo --paths-from-file "$S/paths.txt" \
  --path-rename anjir/: \
  --path-rename docs/superpowers/specs/:docs/specs/ \
  --path-rename docs/superpowers/plans/:docs/plans/ \
  --path-rename evidence/:docs/evidence/ \
  --path-rename research/:docs/research/ \
  --path-rename handoff-anjir-wrapper-v1-execution.md:docs/handoffs/handoff-anjir-wrapper-v1-execution.md
```

(`--no-local` makes a real copy, so filter-repo's safety check passes. filter-repo also removes the `origin` remote.)

Only `master` is carried over (Fabian rev 1, 6). The clone turns every branch into a local ref, and filter-repo rewrites them all: the slice branches and the reviewers' `*-luna-dryrun` branches. After the filter, run `git for-each-ref --format='%(refname:short)' refs/heads | grep -vx master | xargs -r git branch -D`, inside the scratch clone only. The dropped branches are the merged slice branches and the reviewers' dry-run branches; `f0f2-rev4-luna-dryrun` holds 7 dry-run commits that are not on master and are not anjir history. Task 3 clones with `--single-branch --branch master`.

- [ ] **Step 3: layout check.** `git ls-files | sed 's|/.*||' | sort -u` shows `.gitignore`, `README.md`, `anjir.py`, `anjirlib`, `docs`, `roster.example.toml`, `testdata`, `tests`, and nothing from other tracks (`harness`, `research`, …).
- [ ] **Step 4: history check** (pm dry run: 110 = 110; Fabian's, which already included this plan's own commit: 111 = 111; the number grows with every later anjir commit, and only the diff matters). Every non-merge commit that touched a kept path is in the new repo:

```bash
( cd /Users/user/VSCode/agent-orchestrator && git log --no-merges --full-history --format=%s -- $(cat "$S/paths.txt") | sort ) > /tmp/old_s.txt
( cd "$S/anjir" && git log --no-merges --format=%s | sort ) > /tmp/new_s.txt
diff /tmp/old_s.txt /tmp/new_s.txt && echo SAME && wc -l < /tmp/new_s.txt
```

`--full-history` matters: without it, git's history simplification hides one commit on the old side (109 against 110). Merge commits:
- filter-repo prunes merges that become degenerate once the other tracks' commits are gone. In the pm dry run, the `c4` and `c5` merges disappeared and six anjir merges remained.
- Record `git log --merges --oneline` and, for every slice, the commit FV tags: the merge commit when one is left, otherwise the slice's last commit.

### Task 2: prove it works where it is

- [ ] **Step 1:** in `$S/anjir`, run the Global Constraints test command with both interpreters: 449 OK. Then run it once more with `CODEX_THREAD_ID=x`: 449 OK.
- [ ] **Step 2:** a temp symlink to `$S/anjir/anjir.py`, called from `/tmp`, runs `--help`, `serve --schema`, and `echo '{}' | … session-start claude; echo rc=$?` (rc 0). Use a temp `ANJIR_DB` and do not touch `~/.anjir`.
- [ ] **Step 2b: tests must not depend on the checkout's directory name** (Fabian rev 1, blocking 1). `tests/test_foundation.py` (around line 140) asserts that `abspath(anjir.__file__)` ends with `anjir/anjir.py`. That holds only when the repo directory is named `anjir`, so it fails in every `~/work/worktrees/anjir/<branch>` worktree. Change it to `self.assertEqual(os.path.basename(anjir.__file__), "anjir.py")`. Prove it by copying `$S/anjir` to `$S/placed` and running the suite there: 449 OK on both interpreters. Commit: `test: install_hooks entry-script check no longer depends on the checkout directory name (FR)`.
- [ ] **Step 2c: .gitignore** (Fabian rev 1, blocking 3). In agent-orchestrator, `.scratch/` is ignored only through `.git/info/exclude`, which a clone does not carry, and `.anjir/` only through `~/.gitignore_global`, which the MacBook may not have. Append `.anjir/` and `.scratch/` to `.gitignore`. Commit: `chore: ignore .anjir/ and .scratch/ in the repo (FR)`.
- [ ] **Step 3: living-doc paths.** Only the current documents move to the new layout: `README.md`, plus §4 and §5 of `docs/specs/2026-09-25-anjir-foundation-design.md`.
  - `anjir/anjir.py` becomes `anjir.py`, `anjir/anjirlib/` becomes `anjirlib/`, `anjir/tests/` becomes `tests/`, and `docs/superpowers/specs/` / `docs/superpowers/plans/` become `docs/specs/` / `docs/plans/`.
  - The exact files (Fabian rev 1, 5):
    - `README.md`: the 4 spec links, the test command, and a new "Worktrees" line;
    - `docs/specs/2026-09-25-anjir-foundation-design.md`: §4, §5 and the FT/FU paragraphs;
    - the docstrings or comments at `anjir.py:3`, `anjir.py:2007`, `anjirlib/__init__.py:1`, `tests/test_foundation.py:6` and `tests/support.py:7`.
  - `cd anjir && python3 -m unittest discover -s tests -t tests` becomes `python3 -m unittest discover -s tests -t tests` from the repo root.
  - The worktree convention becomes `~/work/worktrees/anjir/<branch>`.
  - Historical specs and plans stay as written. README gets one line: "Docs before 2026-09-25 name paths as they were in agent-orchestrator (`anjir/…`, `docs/superpowers/…`)."
  - Commit: `docs: paths after the move out of agent-orchestrator (FR)`.
- [ ] **Step 4 (manual, pm or the user; not an executor step):** add `.claude/settings.json` with the same content as agent-orchestrator's (`{"enabledPlugins": {"ui5-fiori-workflow@kahf-plugins": false}}`). Fabian's dry run shows that auto mode refuses this write from a subagent as self-modification, and without the file the `ui5-fiori-workflow` hook blocks git in the new repo. pm writes it. If auto mode refuses pm as well, the user runs one command that pm gives. Commit: `chore: disable ui5-fiori-workflow git blocker for this repo (global CLAUDE.md workaround)`.

### Task 3: place the repository

- [ ] `git clone --no-local --single-branch --branch master "$S/anjir" /Users/user/VSCode/anjir`, then `git -C /Users/user/VSCode/anjir remote remove origin`, so it does not point at the scratch copy. Re-run Task 2 Step 1 there: 449 OK on both interpreters.
- [ ] `cd /Users/user/VSCode/anjir && anjir gate --install-hooks`: the git gate for the new repo. The hook calls `~/.local/bin/anjir`.

**— stop: Tasks 4-7 need the user's explicit go (separate from approving this plan) —**

### Task 4: cutover of the live tool

- [ ] Record the rollback first. The old target is `readlink ~/.local/bin/anjir` = `/Users/user/VSCode/agent-orchestrator/anjir/anjir.py`.
- [ ] `ln -sfn /Users/user/VSCode/anjir/anjir.py ~/.local/bin/anjir`.
- [ ] Smoke from `/tmp` with the real `~/.anjir`:
  - `anjir --help`;
  - `anjir whoami`;
  - `anjir doctor`: SessionStart hooks `ok`, no new `fail`;
  - `echo '{}' | anjir session-start claude; echo rc=$?` (0);
  - `echo '{}' | anjir codex-stop; echo rc=$?` (0);
  - `anjir status | head`.
- [ ] If anything fails, restore at once with `ln -sfn /Users/user/VSCode/agent-orchestrator/anjir/anjir.py ~/.local/bin/anjir`, and report.

### Task 5: move the team (user-assisted; only when no review is open)

- [ ] First (Fabian rev 1, blocking 4 and note 9): `anjir status` in agent-orchestrator shows no OPEN VERDICTS and no BLOCKED for pm. Any open block is answered (OK) or waived by the user. No review conversation is waiting on Fabian or Luna Maya, because restarting their sessions ends the reviews in flight. Checked with `anjir status --inbox` run in each of Fabian's and Luna Maya's sessions: both empty (Luna Maya rev 2 note).

- [ ] **pm:** C3 handover of seat `pm` to a new Claude session launched in `/Users/user/VSCode/anjir`: `anjir handover --seat pm --file <handoff> --model opus`, with the launch line run in a new pane (cwd `~/VSCode/anjir`).
- [ ] **fabian and luna-maya:**
  - The user restarts them in `~/VSCode/anjir`, or starts new sessions there.
  - Each binds with `anjir register --name fabian` (Claude) or `anjir name --codex-thread <id> luna-maya` (Codex, run by pm or the user).
  - The seat roster is global (`~/.anjir/roster.toml`) and does not change.
- [ ] `anjir roster` shows the three seats alive in the new project.

### Task 6: agent-orchestrator cleanup (explicit go; deletions)

- [ ] In `agent-orchestrator`, on a branch:
  - `git rm -r anjir/` plus the moved docs listed in `paths.txt`;
  - add `ANJIR-MOVED.md`: "anjir lives in ~/VSCode/anjir since 2026-09-25 (FR); its history before that is in this repo's git log";
  - commit, then merge.
- [ ] Remove the merged worktrees `c5` and `ft` and the branches `c4`… that belong to anjir slices. They were created by pm; the list is shown to the user before deletion. Luna Maya's `.scratch/f0f2-*-luna` copies are hers; ask her to remove them.

### Task 7: memory

- [ ] Copy these memories from the agent-orchestrator project memory dir into `~/.claude/projects/-Users-user-VSCode-anjir/memory/`, with a new `MEMORY.md` index: `project_anjir_*`, `project_hook_ownership_anjir_brain`, `project_session_handover_via_tmux`, `feedback_semver_changelog_per_merge`, `feedback_approval_scope_explicit`, `feedback_codex_reviewer_permissions`, `feedback_plan_review_needs_dry_run`, `feedback_no_decision_offloading`, `reference_openmemory`.
  - Global feedback rules stay in both places: they are about working style, not the repo.
- [ ] In agent-orchestrator's memory, mark the moved `project_anjir_*` entries as "moved to ~/VSCode/anjir (FR)".

### Task 8: report

- [ ] Report the new repo path, the commit count, the test results, the cutover smoke output, the new project id and what stayed with the old project (conversations, blocks, handoffs), and what is left for the user:
  - an optional GitHub remote;
  - the MacBook setup: clone, symlink, and `.gitignore_global` no longer needed for `.anjir/`.
- [ ] Note for FV: the tag targets for C4 and C5 are their last commits, because their merges were pruned (Fabian's dry run: `ee54cf2`, `6f4135d`; take the hashes from the real run). Note for FU: the gate hook still pins `PY=/opt/homebrew/opt/python@3.14/bin/python3.14` (Fabian rev 1, 8).
