# Seat brief template

## Scope and writable root
writable-root: <absolute cwd of the run: the developer worktree, or the PM-created reviewer/QA/dry-run clone>
Rules: docs/process.md §2.6.

Temporary files go under the TMPDIR of your environment.
Operator paths (references, not writable grants):
operator .devrun/<slice>/: <slice-worktree>/.devrun/<slice>/
operator facts: <slice-worktree>/.devrun/<slice>/facts/
stored brief: <slice-worktree>/.devrun/<slice>/briefs/<name>.md
For a developer seat these operator paths lie inside writable-root and stay writable by path; operator ownership there is procedural, not a sandbox guarantee.

## Self-contained task and launch inputs
State this run's complete task, scope, constraints, required outputs and verdict. Do not refer back to another brief or round for operative instructions. Quote evidence only when it passes PF's bounded text policy; the policy has no quotation or code-block exemption.
The pm stores this brief under the slice's briefs directory and launches with --brief FILE --head COMMIT --estimate Npct|Nrp --basis RUN_ID|first-of-kind before the command delimiter. The pm derives the estimate from a comparable recorded run and checks account/lane fit; the basis flag proves compatibility, not comparison quality. Reviewed-artifact hash guards remain separately required. The recorder owns harness input; do not pipe an additional prompt or use a wrapper command.

## Required checks
Developer: Rules: docs/process.md §2.4, §2.6, §2.18.
QA: Rules: docs/process.md §2.5, §2.6.
code review: Rules: docs/process.md §2.1, §2.2, §2.6, §2.14, §2.15.
dry run: Rules: docs/process.md §2.3, §2.6, §2.14.
spec author: Rules: docs/process.md §2.12, §2.13.
plan author: Rules: docs/process.md §2.3, §2.12, §2.13.
BA: Rules: docs/process.md §2.1, §2.2, §2.12, §2.13, §2.14.

## Per-seat fields
spec author, plan author: intent file, design note, target path, superpowers version, superpowers skill path (<slice-worktree>/.devrun/<slice>/facts/superpowers-6.4.2/), baseline report path
BA: design note, spec path and revision, fact record path
dry run: plan path and revision, clone path (= writable-root), tasks in scope
code review: diff range, spec path, mutmut result path, independent first-pass review path
developer: task number, [tool.mutmut] lines per changed Python module

## Reporting

## Verdict

## Code-review brief
