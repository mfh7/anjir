blocking: Tests allow the not_migrated Projects annotation to disappear whenever project cells exist.

# R3.1 Task 13 code review 7

Reviewed delta `git diff c8acafe bbe0bf6` in `/private/tmp/pm-t13r7/clone`, HEAD `bbe0bf6e097c65349c4495ef088b17927f8d66a4`. Read the QA finding, fix-15 progress/ambiguities/mutation evidence, spec R9/AC10, approved mockup state handling, and the affected state/derivation/rendering paths.

## Commands and output

All commands ran inside the clone, without installation or network access. Temporary logs and the mutation backup were stored under the environment's existing TMPDIR.

- `git status --short` initially: empty.
- `git diff c8acafe bbe0bf6 --stat`: five files, 53 insertions, 10 deletions (state rule, panel tests, rebuilt app asset and HTML).
- `git diff c8acafe bbe0bf6 -- ui/src/region-state.ts ui/test/panel.test.ts`: inspected the two new rules and changed/new tests. Used `rg` and file reads to inspect the references and consumers; an exploratory search for `ui/src/components/projects.tsx` reported no such file; the actual strip is in `ui/src/components/floor.tsx`.

### Required checks on the original implementation

`pnpm --dir ui test` — exit 0:

```text
1..292
# tests 292
# suites 0
# pass 292
# fail 0
# cancelled 0
# skipped 0
# todo 0
```

`pnpm --dir ui exec tsc --noEmit` — exit 0, no diagnostics.

`pnpm --dir ui build` — exit 0:

```text
$ tsc --noEmit && vite build
vite v8.3.5 building client environment for production...
✓ 61 modules transformed.
✓ built in 238ms
```

Immediately compared the rebuilt static file set against `git ls-tree -r --name-only HEAD anjirlib/ui/static/`, then compared every file's bytes against `git show HEAD:<path>` using Python assertions. Output:

```text
PASS: rebuilt static file set and all bytes identical to HEAD; no restoration needed
```

All ten files matched, including app JS, CSS, vendor/runtime JS, five fonts, and HTML. Selected SHA-256 values:

```text
ae3e93a866850736b6bb3f2b264263727cb36694a8a5087b9a6fc40f01e87c20  assets/index-D0Y1fqsM.js
57517a642143d36460e89ec3739583a25ce41e76ef587d121cbf68dd1728f7c7  assets/index-DtBsofIk.css
6df857a31357db14386034078c9bb09c575b48076f8c7e161d33505ec4254fa5  index.html
```

`python3 scripts/ui_checks.py --root .` — exit 0, output `ok`.

### Test-gap mutation

A Python driver saved the original bytes of `ui/src/region-state.ts` to TMPDIR before modifying anything. It replaced the unique return at line 178:

```ts
return panels[panel].data?.open_verdicts.not_migrated === true;
```

with this deliberately wrong, narrower rule:

```ts
return panels[panel].data?.open_verdicts.not_migrated === true && isEmpty(region, panels);
```

The mutant still closes the QA fixture's no-project case, but suppresses the annotation on populated Projects regions, including cached populated regions. The driver ran:

```text
(cd ui && node --test --test-name-pattern='not-migrated verdict read' test/panel.test.ts)
exit 0
# tests 2
# pass 2
# fail 0

pnpm --dir ui test
exit 0
# tests 292
# pass 292
# fail 0
```

The driver's `finally` block wrote back the saved original bytes and asserted SHA-256 equality:

```text
Original sha256: 14092bba6eade9dd1750c147979d38e5f6b53b350df77c877ea804518814d06e
RESTORED sha256: 14092bba6eade9dd1750c147979d38e5f6b53b350df77c877ea804518814d06e
```

After restoration, `pnpm --dir ui test` again passed 292/292 with zero failures. `git diff --exit-code -- ui/src/region-state.ts anjirlib/ui/static` exited 0. `git status --short` before writing this report was empty; HEAD remained `bbe0bf6e097c65349c4495ef088b17927f8d66a4`. No Python suite was run, and no commit or push was made.

## Findings

### B1 — blocking: populated and cached Projects annotations are not protected by tests

**Evidence:** `ui/test/panel.test.ts:1182-1194` constructs populated full and cached Projects states with `not_migrated: true`, but asserts only their kind and derived figures, not their inbox annotation. The annotation assertions added at `:1206` and `:1528` cover only the no-project case. The new markup assertion at `:1533` also covers only that case. The mutation above passes both focused tests and the entire 292-test suite while removing the required annotation whenever project cells exist.

**Why this blocks:** Spec R9 (`docs/specs/2026-11-04-anjir-r3-1-design.md:96`) requires consumers to identify the failed shared source, and AC10 (`:129`) requires unread states not to hide failures. Fix 15 appropriately applies that rule to a not-migrated verdict read in Projects. Its implementation at `ui/src/region-state.ts:177-179` is correct, but the suite accepts an implementation that only repairs the exact QA empty fixture and silently loses the source annotation in other consuming states. The pending ellipsis from `buildProjects` is not the explicit source annotation. This is a demonstrated test gap, not a claim that the shipped rule currently behaves incorrectly.

**Proposed fix:** In the existing matrix test, assert the inbox annotation on both `fullRead` and `cachedRead`, preferably also render the Region wrapper and check that the annotation remains visible alongside the populated strip/cached error. Add a migrated populated control asserting that the inbox annotation is absent. Re-run the narrower-rule mutant above and require it to fail, restore the original bytes with a hash check, then run the required checks.

## QA closure and regression assessment

The original QA product finding is closed by the current implementation: `emptyBlocker` at `ui/src/region-state.ts:253` prevents the empty claim, and `notRead` at `:177-179` supplies `blocks and pending: not read`. The new test at `ui/test/panel.test.ts:1508-1539` checks full/nonfailed state, the annotation, absence of `No projects.`, and the migrated empty control. The rebuilt committed assets match the source build byte-for-byte.

The added annotation branch is scoped to Projects/inbox and follows the existing error check. The Floor's not-migrated behavior, Needs you notice, independent Unanswered half, owner failure counting, halted/no-token handling, and pending derivation are not changed by this delta. The original implementation passes all required checks; no additional product regression was found. Browser QA was not rerun in this review. Acceptance remains blocked solely by B1's demonstrated test gap.
