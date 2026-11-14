OK

# R3.1 Task 13 code review 8

Reviewed `git diff bbe0bf6 90b11f0` at HEAD `90b11f03f6f729b11de945b5ecec6496e0ea69d6`. B1 from review 7 is closed. No new blocking or minor findings.

## Commands and output

All commands ran in `/private/tmp/pm-t13r7/clone`, with no installation or network access. Logs and the mutation backup used the environment's TMPDIR. No Python suite, git commit or push was run.

- `pwd`: `/private/tmp/pm-t13r7/clone`.
- `git status --short`: empty initially and after all checks, before writing this report.
- `git rev-parse HEAD`: `90b11f03f6f729b11de945b5ecec6496e0ea69d6`.
- `git diff bbe0bf6 90b11f0 --stat`: two files, 143 insertions, two deletions; the prior review report and `ui/test/panel.test.ts`.
- `git diff bbe0bf6 90b11f0 -- ui/test/panel.test.ts`: inspected the new import, populated full/cached annotation and markup assertions, and migrated populated control. Read review 7, process §2.6, fix-16 brief/progress/ambiguities/mutation table, spec R9/AC10, the surrounding matrix and the Region implementation. Used `rg` to locate those references.

### Required checks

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
✓ built in 227ms
```

Immediately after the build, a Python check compared the complete recursive static file set against `git ls-tree -r --name-only HEAD anjirlib/ui/static/`, then compared each file's bytes against `git show HEAD:<path>`:

```text
PASS: all 10 rebuilt static files byte-identical to HEAD; no restoration needed
```

`python3 scripts/ui_checks.py --root .` — exit 0:

```text
ok
```

### Independent review-7 B1 mutation rerun

A Python driver saved the original bytes of `ui/src/region-state.ts` to a file in an environment-TMPDIR temporary directory before editing. It applied the exact review-7 mutation to the unique matching return:

```ts
return panels[panel].data?.open_verdicts.not_migrated === true && isEmpty(region, panels);
```

The driver ran the focused command with a 600-second timeout and stdin closed:

```text
(cd ui && node --test --test-name-pattern="not-migrated verdict read" test/panel.test.ts)
exit 1
not ok 1 - a not-migrated verdict read makes the strip's pending figure unknown and never an empty claim
  actual: []
  expected: [{ panel: 'inbox', text: 'blocks and pending: not read' }]
  at ui/test/panel.test.ts:1189:10
ok 2 - a not-migrated verdict read holds Projects' empty claim back and annotates the inbox (fix 15)
# tests 2
# pass 1
# fail 1
```

Its `finally` block restored the saved original bytes and asserted SHA-256 equality:

```text
RESTORED sha256: 14092bba6eade9dd1750c147979d38e5f6b53b350df77c877ea804518814d06e
```

After restoration, `pnpm --dir ui test` again exited 0 with 292 tests, 292 passes and zero failures. `git diff --exit-code -- ui/src/region-state.ts anjirlib/ui/static/` exited 0; `git status --short` was empty. Only this report is intentionally changed by this review.

## Findings and closure

### B1 — closed (previously blocking)

**Evidence:** `ui/test/panel.test.ts:1184-1197` now checks the populated full state's exact inbox annotation and renders it with a strip frame marker. `:1203-1218` checks the cached state's exact annotation and renders it alongside the cached error. `:1234-1242` checks that a migrated populated read has no annotations in state or rendered markup. The previously surviving review-7 mutant now fails at the first populated annotation assertion, while the empty fixture still passes, demonstrating that the added assertions specifically close the reported gap.

**Fix:** No further change required.

### Open delta assessment

No new blocking or minor defect found. The strip frame marker is a suitable isolated fixture for the Region wrapper: actual populated derivation is checked separately immediately before rendering, and the production wrapper renders `frame` before its body and annotations (`ui/src/components/region.tsx:89-115`). The full/cached assertions exercise the real `regionState` result rather than constructing an annotation themselves. The migrated control prevents an unconditional annotation from satisfying the tests. Production source and committed static assets are unchanged by fix 16, and the rebuilt assets match HEAD byte-for-byte.
