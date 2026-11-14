blocking: B1 seat and actor names in Runs render without DESIGN.md typography (`.nm` has no CSS rule, the runs `actor-id` is unstyled), against R13/DESIGN.md Names; B2 the actor branches and the result chip text of `components/runs.tsx` are unpinned, so a page that shows the actor id instead of the configured name, drops the bare id, or drops the result word passes every test (mutants M-a, M-e, M-b survive)

# R3.1 Task 10 review 1 (code-reviewer, strict)

Reviewed `22a32a7..55bcf73` (Task 10) at clone HEAD `18b6444`, against plan "Task 10", Global Constraints, Baseline and
gates, spec R10/R12/R13/R15, AC11/AC13/AC15, RF5, `DESIGN.md`, the developer brief's binding additions, the PM gate and
the Task 10 plan-ambiguity notes.

## Commands run

All from `/private/tmp/pm-t10r1/clone`.

- `pnpm --dir ui test`: `# tests 188`, `# pass 188`, `# fail 0`.
- `pnpm --dir ui exec tsc --noEmit`: exit 0.
- sha256 of every file under `anjirlib/ui/static/` before `pnpm --dir ui build`:
  ```
  08949f728dc52d528e69b1667d15c89a5686a4ee9a296ff90983985f99c380f7  assets/ibm-plex-mono-latin-400-normal-DMJ8VG8y.woff2
  01d285447409c8a588692162439a038b8cbd7871309ee20267b0d2d91c6e8e22  assets/ibm-plex-mono-latin-500-normal-DSY6xOcd.woff2
  3b646991d30055a93a4ecc499713d4347953a74a947ecab435ab72070cbdab0e  assets/ibm-plex-sans-latin-400-normal-CDDApCn2.woff2
  0717336fb31fcdcde4b8deb3675bb4a0f7f6d484864afcd6751ac29975962203  assets/ibm-plex-sans-latin-500-normal-6ng42L7E.woff2
  8960851d691c054ed38e259bdcf1a6190d157b4203ed5bb32c632a863fb8ec2f  assets/ibm-plex-sans-latin-600-normal-CuJfVYMP.woff2
  f9496934101d0cb6ac614939e49f0f3d3691e072112decb7625dc18ad8919028  assets/index-CItzhpGR.css
  83a1f1e6eeb732b0970c8b35d17f38e0955e5c73790e74d28fac3a5224181911  assets/index-IU9BoGFH.js
  2629f2ad3cb75a57d98de697127f5af7d777ef572bbcdfa6e3ce8f438cd4527e  assets/rolldown-runtime-WkwZ5CU-.js
  f3af18c0549ff4b24153b7adfaf5a9d33d1cb0b58cd192696c07c7eef61f79e8  assets/vendor-Dg8cCk_F.js
  c2f847ede3990452a6188578240b73d5a0021787a3a41f8edff20492486b2093  index.html
  ```
- `pnpm --dir ui build`: `✓ built in 195ms`; the same ten files, every sha256 identical to the list above;
  `git status --short` empty afterwards (no stale or new asset).
- `python3 scripts/ui_checks.py --root .`: `ok`.
- `python3 -m unittest discover -s tests -t tests -p test_ui.py`: `Ran 95 tests in 8.690s`, `OK`.
- `git diff --stat 22a32a7 55bcf73 -- ui/src/components/controls.tsx ui/package.json ui/pnpm-lock.yaml ui/src/api.ts`:
  empty (the developer's `controls.tsx` edits and `git checkout` left no net change; package files and `api.ts`
  byte-identical).
- Mutation probes (gap tests only, not the M10 row): a Python script under TMPDIR saved each target's bytes, applied
  one edit, ran `node --test --test-timeout=120000 'test/*.test.ts'` from `ui/` under `subprocess.run(..., timeout=600)`,
  wrote the original bytes back and asserted the sha256 matched (`runs.tsx`
  `e9442c59de15a1f4b4f91878a59499de5124bc55bae03854d8456363793b5330`, `runs-view.ts`
  `3e3af8448e99fbf303d37be0ca6bb9aa1b3c21413cb18eb388aac4aa3099c80c`, `readability.ts`
  `d2b6861cb8556f5994149488f0c63e752d7949759a390843a3e6274c2b0f8f46`); `git status --short` empty afterwards.

  | Mutant | Edit | Result |
  |---|---|---|
  | M-a | `runs.tsx` named actor: `{a.name}` → `{a.id}` | SURVIVED (188 pass) |
  | M-b | `runs.tsx` chip: `{r.result.text}` → `{r.result.kind}` | SURVIVED (188 pass) |
  | M-c | `runs.tsx` `<div className="runs">` → `<div>` (no size container, no restack) | SURVIVED (188 pass) |
  | M-d | `runs.tsx` `<table className="runs-table">` → `<table>` (no restack, no tint) | SURVIVED (188 pass) |
  | M-e | `runs.tsx` bare-id actor: `{a.id}` → `-` | SURVIVED (188 pass) |
  | M-f | `runs-view.ts` drop the `override_reason` fallback | killed (`not ok 148`) |
  | M-g | `readability.ts` drop the n3 `not_migrated` → null pending rule | killed (`not ok 121`, `not ok 144`) |

## What holds

- Derivation (`ui/src/runs-view.ts`): actor from `competence.actors` (named / id-only / "no actor recorded"), never
  from the seat; refusal precedence (refused, then running, then verdict, then exit); reason from `verdict_line` then
  `override_reason` only; real id kept on refusals; every allow-listed field carried; shared `projectLabel`. Pure and
  node-tested (`ui/test/runs.test.ts:66-220`), matching spec m10.
- Wiring: `App.tsx:288-295` hands `panels.runs`, `panels.status.data` and `panels.competence.data?.actors ?? null`;
  the strip still reads `panels.projectRuns.data` only (pinned `runs.test.ts:247-254`). The slice-clear request log is
  pinned at the request level (`filters.test.ts:1052-1080`: runs re-sent as `{limit: 50}`, projectRuns/status/inbox/
  competence not re-sent).
- Reuse: `ExpandableText` and `expandableIds` (no second disclosure), shell `SliceControl` unchanged, Clear disabled on
  empty and focus to input pinned (`runs.test.ts:306-324`). No `dangerouslySetInnerHTML`/`innerHTML`/`DOMParser`, no
  `@radix-ui/*`; package files unchanged.
- Restack: `.runs` is an `inline-size` container, one `@container runs (max-width: 39.99rem)` block, two-column grid,
  `td::before { content: attr(data-label) }`, identity cell spans both columns (`app.css:1036-1164`,
  `styles.test.ts:285-320`). Every cell has a `data-label`.
- Task 9 review 2 n1: whole gate and literal copy pinned (`inbox.test.ts:391-395`). n3: `readability.ts:180`, with
  cases in `readability.test.ts:485-506` and `panel.test.ts:1127-1185`; mutant M-g killed.
- Plan finding 10: Runs replaced, Competence keeps its interim body; no fixture rows.
- PM-gate items: the `inbox.test.ts` edit outside the literal list is what the n1 carry needs (accepted); the
  `git checkout -- ui/src/components/controls.tsx` containment deviation has nil net effect (diff above). Both are
  process records, not code findings.

## Findings

### B1 (blocking): Runs seat and actor names carry no DESIGN.md typography

Evidence: `ui/src/components/runs.tsx:41,45,57,58` put seat and actor names in `className="nm"`, but no CSS rule
for `.nm` exists anywhere under `ui/src` (`grep '\.nm\b' ui/src` matches only `.tsx` uses). `.region td`
(`app.css:972-979`) sets no weight, so seat and actor names render Sans 400. The configured actor's id
(`runs.tsx:42`, `actor-id mono`) is styled only under `.desk .actor-id` (`app.css:684-688`), so in Runs it renders at
the full 14px in ink — the same look as the model name beside it. DESIGN.md:122-123 "One look per kind, everywhere on
the page: … seat and actor names Sans 500 in ink" and DESIGN.md:131 "its small actor id"; spec R13 "Every
seat/session/actor/model has its kind label and DESIGN.md typography". The Floor gets the rule through
`.named > span:not(.lbl)` (`app.css:676-678`), so Runs is the one place it is missing.

Fix: add a runs rule, e.g. `.runs-table .nm { font-weight: 500; }` (keep `.runs-table .nm.mono`/the bare-id `mono`
span at 400, as `.named > span.mono` does), and make the small id rule shared (`.desk .actor-id, .runs .actor-id`
or an unscoped `.actor-id`: 12px, `--muted-foreground`, `overflow-wrap: anywhere`, weight 400). Pin both in
`styles.test.ts` (weight 500 on the runs name selector; the actor-id rule reaches `.runs`).

### B2 (blocking): the actor branches and the result word of the Runs markup are unpinned

Evidence: mutants M-a (named actor renders its id instead of the configured name), M-e (bare-id actor renders `-`) and
M-b (the chip prints `refused`/`running`/`result` kind instead of `exit 0`/`blocking`/…) all pass 188/188. The
derivation tests (`runs.test.ts:66-120`) pin `RunRecord.actor` and `RunRecord.result`, but `runs.test.ts:269-304` only
checks `"no actor recorded"`, `<dt>Actor</dt>` and the chip class, and its field list (`runs.test.ts:278-281`)
omits the actor and the result text. R13/AC13 name exactly these cases ("Runs use configured name/id from
competence.actors; unconfigured or failed competence shows id only"; AC13 "Actor none/null/unknown/known cases …
no guessed name"), and Tasks 8-9 pinned their equivalent markup by source text; the Task 12 browser list in the
brief does not cover actor wording, so nothing would catch a wrong render before release.

Fix: in `runs.test.ts` pin the three `ActorValue` branches by source text — the named branch renders `{a.name}` and
`` `actor id ${a.id}` ``, the `id` branch renders `{a.id}`, the none branch the literal words — and the chip renders
`{r.result.text}`. Re-run M-a, M-b, M-e and record them killed.

### m1 (minor): the restack hooks are unpinned on the markup side

Evidence: M-c (drop `className="runs"`) and M-d (drop `className="runs-table"`) survive; `styles.test.ts` pins the CSS
selectors but nothing pins that `runs.tsx` emits the classes, so plan M10's "disable local-table reflow" passes T.
The geometry itself is a Task 12 row, hence minor.

Fix: assert `<div className="runs">`, `<table className="runs-table">` and the `run run--${…}` row class in
`runs.test.ts`.

### m2 (minor): a `none` verdict prints "none" in a green or red chip; the exit code is hidden whenever a verdict exists

Evidence: `seat_runs._VERDICTS` includes `"none"` (`anjirlib/core/seat_runs.py:15,166`). `resultTone` treats it as
"no verdict" and colours by the exit code (`runs.test.ts:149-151`), but `runResult` (`runs-view.ts:82-83`) uses it as
the chip text, so a clean run without a verdict line reads a green "none" — the word contradicts the colour, and
DESIGN.md's chip vocabulary is "exit 0". More generally the chip shows only the verdict when one exists, so
`blocking` with exit 3 loses the exit code that the Task 7 body and `anjir seat-runs show` both print.

Fix: treat `"none"` as absent in `runResult` as `resultTone` already does (text `exit N`), and consider
`blocking · exit 3` (or the exit code as a `.sub` under the chip) so the result field keeps both existing values.

### m3 (minor): an executed run's `verdict_line` is no longer shown

Evidence: the Task 7 body rendered `r.verdict_line` for every run (`git diff 22a32a7 55bcf73 -- ui/src/panels.tsx`,
removed `<Body text={r.verdict_line} />`); Task 10 renders a reason only for refusals (`runs.tsx:61`), so a
`blocking` run's own one-line reason disappears from the page. R13's "refusal reasons only from verdict_line/
override_reason" limits where a refusal reason comes from; it does not ask to hide a run's verdict line, and the
plan says "Runs retain … all existing … result … fields". Not blocking because the plan's enumerated list does not
name `verdict_line`.

Fix: render `verdict_line` through the same `ExpandableText` for executed rows too (pm decision; record it in the
Task 10 ambiguities either way).

### m4 (minor): the refusal reason sits in the identity cell, not under the result

Evidence: `runs.tsx:61` places `ExpandableText` inside `td[data-label="Seat, actor, model"]`; the approved mockup puts
the reason under the `refused` chip in the Result cell (`docs/design/r3-1-final.html:568`, `<td data-label="Result">…
<span class="sub ink-2">no actor for model</span>`). In the narrow record the reason therefore reads as part of the
identity block. Fix: move it into the Result cell and update the pin at `runs.test.ts:294,347`.

### m5 (minor): one strip-independence assertion is tautological

Evidence: `runs.test.ts:242-244` calls `buildProjects(status, inboxData(), projectRuns)` twice with the same arguments
and compares them; no slice is involved, so it cannot fail. The real independence is pinned by the App wiring
regexes (`runs.test.ts:247-254`) and the request log (`filters.test.ts:1052-1080`). Fix: drop the two lines or replace
them with a comment pointing at the filters case.
