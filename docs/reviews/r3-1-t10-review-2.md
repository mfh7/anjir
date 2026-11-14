OK

# R3.1 Task 10 review 2 (code-reviewer, strict)

Reviewed fix 1 `b73f43d..b7125da` (`e656945` code, `b7125da` PM gate) and Task 10 `55bcf73` again, at clone HEAD
`b7125da`. Checked against plan "Task 10", Global Constraints, Baseline and gates, spec R10/R12/R13/R15,
AC11/AC13/AC15, RF5, `DESIGN.md`, the decisions row "Task 10 review 1" (m2 and m3 dispositions), the fix 1 brief,
the PM "Fix 1 gate" and the "Task 10 fix 1" plan-ambiguity notes.

## Commands run

All from `/private/tmp/pm-t10r2/clone`.

- `pnpm --dir ui test`: `# tests 193`, `# pass 193`, `# fail 0`.
- `pnpm --dir ui exec tsc --noEmit`: exit 0.
- `pnpm --dir ui build`: `✓ built in 232ms` and `✓ built in 114ms`. I ran the first build before taking the
  "before" hashes. So the comparison uses the committed bytes (`git show HEAD:<path>`) as "before", checked with a
  script under TMPDIR after each build. Both times the file set matched HEAD and every file was `HEAD==built`:
  ```
  08949f728dc52d528e69b1667d15c89a5686a4ee9a296ff90983985f99c380f7 assets/ibm-plex-mono-latin-400-normal-DMJ8VG8y.woff2
  01d285447409c8a588692162439a038b8cbd7871309ee20267b0d2d91c6e8e22 assets/ibm-plex-mono-latin-500-normal-DSY6xOcd.woff2
  3b646991d30055a93a4ecc499713d4347953a74a947ecab435ab72070cbdab0e assets/ibm-plex-sans-latin-400-normal-CDDApCn2.woff2
  0717336fb31fcdcde4b8deb3675bb4a0f7f6d484864afcd6751ac29975962203 assets/ibm-plex-sans-latin-500-normal-6ng42L7E.woff2
  8960851d691c054ed38e259bdcf1a6190d157b4203ed5bb32c632a863fb8ec2f assets/ibm-plex-sans-latin-600-normal-CuJfVYMP.woff2
  bc8f81c9035814a28e7bdb050a2e067ed07552b76dc2361134e39504659566d1 assets/index-BQ1WAz_W.js
  c132f7845e65e923270632e7d95639ba871f685b9eee92e119d37b044f9e6e54 assets/index-CvknOloN.css
  2629f2ad3cb75a57d98de697127f5af7d777ef572bbcdfa6e3ce8f438cd4527e assets/rolldown-runtime-WkwZ5CU-.js
  f3af18c0549ff4b24153b7adfaf5a9d33d1cb0b58cd192696c07c7eef61f79e8 assets/vendor-Dg8cCk_F.js
  642c02fe6866be31fa75d5f3b91afd16bd814cd44ed99a0b7555e6825cac0d7b index.html
  ```
  `git status --short --untracked-files=all` was empty after the builds (no stale or new asset).
- `python3 scripts/ui_checks.py --root .`: `ok`.
- `python3 -m unittest discover -s tests -t tests -p test_ui.py`: `Ran 95 tests in 9.333s`, `OK`.
- Mutation probes. A Python script under TMPDIR handled each mutant in turn: it saved the target's bytes, applied
  one edit (asserting the old text occurs exactly once), ran `node --test --test-timeout=120000 'test/*.test.ts'`
  from `ui/` under `subprocess.run(..., timeout=600)`, wrote the original bytes back and asserted the sha256 matched
  (`runs.tsx` `ed456f958c65…`, `runs-view.ts` `a44e5b4b2c77…`, `app.css` `b201a3bcbdeb…`). `git status` was empty
  afterwards.

  | Mutant | Edit | Result |
  |---|---|---|
  | M-a | named actor `{a.name}` → `{a.id}` | killed (`not ok 159` B2 case) |
  | M-b | chip `{r.result.text}` → `{r.result.kind}` | killed (`not ok 148`, `159`, `160`) |
  | M-c | `<div className="runs">` → `<div>` | killed (`not ok 158` m1 case) |
  | M-d | `<table className="runs-table">` → `<table>` | killed (`not ok 158`) |
  | M-e | bare-id actor `{a.id}` → `-` | killed (`not ok 159`) |
  | N-1 | `verdictText` keeps `"none"` | killed (`not ok 148`) |
  | N-2 | executed-row `reason = null` (drop m3) | killed (`not ok 149`) |
  | N-3 | `.runs-table .nm` weight 500 → 400 | killed (`not ok 193`) |
  | N-4 | `.actor-id` weight 400 → 500 | SURVIVED (193 pass) |
  | N-5 | seat `<dd className="nm">{r.seat}</dd>` → `<dd>{r.seat}</dd>` | SURVIVED (193 pass) |
  | N-6 | executed-row reason falls back to `override_reason` | SURVIVED (193 pass) |

## Round-1 findings

- **B1 closed.** `app.css:1098-1104` adds `.runs-table .nm { font-weight: 500 }` and `.runs-table .nm.mono
  { font-weight: 400 }`. The id rule is now one unscoped `.actor-id` (`app.css:686-691`: 12px,
  `--muted-foreground`, `overflow-wrap: anywhere`, 400). The fix lowers its specificity from (0,2,0) to (0,1,0),
  and that loses nothing: `.mono` (`app.css:149-153`) sets only the family and numeric variant, and the desk's
  actor-id span sits in a `<p>` rather than under `.named`, so `.named > span:not(.lbl)` does not reach it. In Runs,
  the seat `dd` and the named actor's name span carry `nm`. The bare id is `nm mono` at 400, matching the desk's
  `Named look="mono"`. The model is `mono` without `nm`. The CSS side is pinned in `styles.test.ts:323-347`.
  (N-3 was killed. N-4 and N-5 are below as n1.)
- **B2 closed.** `runs.test.ts` "each actor branch and the chip text…" pins the named, bare-id and none branches and
  `{r.result.text}`, and checks that the chip prints no discriminant. M-a, M-b and M-e are killed.
- **m1 closed.** `<div className="runs">`, `<table className="runs-table">` and the full `run run--…` row class
  template are pinned. M-c and M-d are killed.
- **m2 closed, as disposed.** `verdictText` treats `"none"` as absent (`runs-view.ts:85-88`), so the chip reads
  `exit N`. A real verdict keeps the exit as `exit` → `<span className="sub">` under the chip (`runs.tsx:87`).
  Refused and running rows get `exit: null`. Every case is pinned, including the markup (N-1 killed).
- **m3 closed, as disposed.** Executed rows carry `verdict_line` as `reason` and render it through the same
  `ExpandableText`, with no second `<details>`/`<summary>` (N-2 killed). A running row still has no reason.
- **m4 closed.** The disclosure is in the Result cell after the chip and the exit line, matching the mockup's
  placement (`r3-1-final.html:568`). The test asserts that the identity cell holds no `ExpandableText`.
- **m5 closed.** The tautological assertion is replaced by a pointer to the request-level pin in
  `filters.test.ts`.

## Open review of fix 1 and Task 10

The rest of the Task 10 checks in review 1's "What holds" section still hold: derivation, App wiring, slice request
log, reuse, restack, Task 9 carries, no HTML parsing and unchanged package files. The PM gate shows that fix 1
touched only listed files, and the build is reproducible. I found nothing new that blocks.

### n1 (minor): the seat's `nm` class and the `.actor-id` weight are unpinned

Evidence: N-5 (the seat `dd` loses `nm`, so the seat name renders at the `td`'s Sans 400, the model's weight
class) and N-4 (`.actor-id` weight 500) both pass 193/193. The B2 test pins the actor's `nm` spans and the
model's `dd`, but not `<div><dt>Seat</dt><dd className="nm">{r.seat}</dd></div>`. `styles.test.ts:340-345` checks
the `.actor-id` size, colour and wrap but not `font-weight`. The PM gate lists "computed weight 500 for Runs
seat/actor names, actor id … 400" as a Task 12 browser row, which would catch both, so this is not blocking under
the brief.

Fix: in `runs.test.ts` add `assert.match(markup, /<div><dt>Seat<\/dt><dd className="nm">\{r\.seat\}<\/dd><\/div>/)`,
and in `styles.test.ts` add `assert.equal(decl(actorId[0], "font-weight"), "400")`.

### n2 (minor): an executed row's reason excluding `override_reason` is unpinned

Evidence: N-6 (executed rows use `verdict_line ?? override_reason`) passes 193/193. Executed rows can carry an
`override_reason` (`anjirlib/core/seat_runs.py:169-180`, every `start` takes one). The "Task 10 fix 1"
plan-ambiguity note 1 says an executed row reads `verdict_line` alone, so that an override sentence is never shown
as the run's own line. Nothing tests this. It is not a named-requirement defect (R13 restricts refusal reasons, and
the Task 7 body never showed `override_reason`), so it is minor.

Fix: in the m3 test add
`assert.equal(row({ verdict: "ok", exit_code: 0, verdict_line: null, override_reason: "two blocks" }).reason, null)`.
