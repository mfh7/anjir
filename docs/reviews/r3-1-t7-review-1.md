blocking: Retry loses its loading state as soon as the retried read starts (B1); the polite live region re-announces a ticking read age every second (B2); gutters are painted as a seam-coloured band inside the surface (B3); rail fit is measured only on mount and resize (B4)

# R3.1 Task 7 review 1 (code-reviewer, strict)

Reviewed `32ec7c9..5ed0266` against plan Task 7, its Global Constraints, "Baseline and gates" and RF3, spec R9/R12/R15
and AC10/AC15, `DESIGN.md`, the 2026-11-04/05 decision rows (light gate: no mutation rows per task) and the "Task 7"
notes in `.devrun/r3-1/plan-ambiguities.md` (dispositions 1-9).

## Commands run

All from `/private/tmp/pm-t7r1/clone`.

1. Static set sha256 before the build (`find anjirlib/ui/static -type f | sort | xargs shasum -a 256`):
   ```
   08949f728dc52d528e69b1667d15c89a5686a4ee9a296ff90983985f99c380f7  assets/ibm-plex-mono-latin-400-normal-DMJ8VG8y.woff2
   01d285447409c8a588692162439a038b8cbd7871309ee20267b0d2d91c6e8e22  assets/ibm-plex-mono-latin-500-normal-DSY6xOcd.woff2
   3b646991d30055a93a4ecc499713d4347953a74a947ecab435ab72070cbdab0e  assets/ibm-plex-sans-latin-400-normal-CDDApCn2.woff2
   0717336fb31fcdcde4b8deb3675bb4a0f7f6d484864afcd6751ac29975962203  assets/ibm-plex-sans-latin-500-normal-6ng42L7E.woff2
   8960851d691c054ed38e259bdcf1a6190d157b4203ed5bb32c632a863fb8ec2f  assets/ibm-plex-sans-latin-600-normal-CuJfVYMP.woff2
   dd55d1c257bccc4bfb775a6ffba5ed5a39aed80b779c64a8c5f7b6ab17ba90fc  assets/index-3phPatdJ.css
   213b7b683638b0970efe7ba54cf74d768debce55a4860a24a19f77f898b7f3a8  assets/index-DbnNOy-S.js
   2629f2ad3cb75a57d98de697127f5af7d777ef572bbcdfa6e3ce8f438cd4527e  assets/rolldown-runtime-WkwZ5CU-.js
   f3af18c0549ff4b24153b7adfaf5a9d33d1cb0b58cd192696c07c7eef61f79e8  assets/vendor-Dg8cCk_F.js
   805905a8346c45bb1a04d10ddde52d25014e690b1db37fd671e69c712ce12ebc  index.html
   ```
2. `pnpm --dir ui install --frozen-lockfile --offline`, run three times: each run ended
   `ERR_PNPM_NO_OFFLINE_TARBALL` (react-separator 1.2.0, then ibm-plex-sans 5.3.0, then react-toggle-group 1.2.1); the
   store path is the empty clone-local `.pnpm-store/v11`. The subsequent `pnpm --dir ui test`/`build` populated
   `ui/node_modules` themselves (pnpm 11.20.0 dependency check before run). `.pnpm-store/` removed afterwards;
   `git status --short` is clean apart from this report.
3. `pnpm --dir ui test`: `# tests 112 # pass 112 # fail 0`.
4. `pnpm --dir ui build`: `✓ built in 236ms`, exit 0. sha256 of all ten files under `anjirlib/ui/static/` after the
   build is identical to the list above (same names, same hashes, no extra file).
5. `python3 scripts/ui_checks.py --root .`: `ok`.
6. `python3 -m unittest discover -s tests -t tests -p test_ui.py`: `Ran 95 tests in 8.732s OK`.
7. Probe (a temporary node test `ui/test/zz-probe-r1.test.ts`, run with
   `node --test --test-timeout=120000 test/zz-probe-r1.test.ts` from `ui/`, then deleted; no product file edited):
   ```
   PROBE retry-in-flight kind= error failed= true count= 1
   PROBE t+1 "Live at event 5, read 1 s ago"
   PROBE t+2 "Live at event 5, read 2 s ago"
   PROBE all-failed "Live at event 5, read 12 s ago; 6 of 6 panels failed to read"
   ```
   No mutation run (light gate).

Verified and correct: six regions in source order with Needs you/Unanswered in the left rail; owners and the m1 region
arithmetic (`failedRegions`, 32-combination case; inbox → 2 of 6, all five → 6 of 6); consumer annotations never join
the count; no-token in every region with no Retry; error copy (operation, elapsed or `TIMEOUT_MS`, next step); HTTP
errors stay local; banner uses live `retryInS`; one `aria-live="polite"` and no `role="alert"`; hidden-only emptiness
keeps toggles enabled; `…` for unavailable counts; scheme precedence URL > saved > System, only `anjir.scheme`
persisted, System follows OS via `matchMedia` change; scheme applied in `main.tsx` before `createRoot`; skip button →
`main tabindex=-1`; Projects focus target is its `nav` in every state; native `label htmlFor`, only listed Radix
packages; package files, `api.ts`, `scripts/`, `tests/` unchanged; no literal colour outside the token block (69
colour literals, all in the three token blocks); built static reproducible.

## Findings

### B1 (blocking) Retry's loading state ends when the retried read starts; the region shows its old error and Retry, and is counted failed again, for the whole read

Evidence:
- `ui/src/App.tsx:98-111` drops a retry mark as soon as `panels[panel]` is a new object. The first such object is
  `fetchPanel`'s `setPanel(panel, { loading: true })` (`ui/src/api.ts:309`), which keeps `error`.
- `ui/src/region-state.ts:184-197` never reads `PanelState.loading`: with the mark gone and `error !== null` the region
  is `error`/`cached`, `failed: true`.
- Probe row 1: a status source in `{ error, loading: true }` (the state while the retried request is in flight) gives
  Floor `kind=error failed=true`, failure count 1. So the sequence is: click → loading (≤ 2 s spacing, often 0 ms) →
  error + Retry + "1 of 6 panels failed to read" for the entire request (up to the 20 s timeout) → result. R9 ("Retry …
  puts it in loading and restores controls/counts on completion") and DESIGN.md States ("shows its loading state, then
  restores it") are not met. Ambiguity note 3 says the region reads loading while marked and assumes the first
  publication ends the need for the mark; that assumption is false because the model ignores `loading`.
- Test gap: `ui/test/panel.test.ts:502-519` only checks the overlay with the mark present. No case drives the
  post-click lifecycle (mark set → `loading: true` publication → answer), so this wrong implementation passes RF3/AC10.

Fix: keep the mark until an outcome lands, not until any publication: clear it when the source's `error` or
`completedAt` differs from the marked snapshot's (a timeout's new error object, an HTTP error, a success), or when
`loading` returns to false. Put the clearing rule in a pure `.ts` helper (e.g. `retryMarkDone(mark, next)`) and add a
lifecycle test: failed state → mark → `{...s, loading: true}` still loading and not counted → new error counted again /
success full.

### B2 (blocking) The one polite live region changes its text every second

Evidence: `ui/src/region-state.ts:351-363` builds the announcement from `topLine` with
`readAt: latestReadAt(a.panels)` and `now`; `ui/src/App.tsx:84-87` ticks `now` every second and `App.tsx:145,242`
renders it into `role="status" aria-live="polite"`. Probe rows 2-3: the text goes "read 1 s ago" → "read 2 s ago"
with no state change, so a screen reader re-announces the page every second (every minute after 60 s). DESIGN.md
States: "One polite live region announces state changes"; R9 "One polite live region announces changes". The
announcement also skips App's own all-failed rule (`App.tsx:133`): probe row 4 announces "read 12 s ago; 6 of 6 panels
failed to read" while the visible line drops the age, against DESIGN.md "With all six failed … 'read 12 s ago' goes".
Test gap: `panel.test.ts:484-500` never varies `now`.

Fix: announce state only: connection/held event, failure count, waiting count, banner; no read age (or compute it once
per state change, not from the clock). Apply the all-failed rule inside `topLine`/`announcement` rather than in App
so both consumers share it. Test: `announcement` with the same panels at two `now` values is identical; all-six-failed
announcement has no `read … ago`.

### B3 (blocking) Gutters are drawn as a 16/24/40 px band of seam colour inside the one surface

Evidence: `ui/src/app.css:177-188` makes `.console` the surface (`border`, `border-radius`, `overflow: clip`) with
`background: var(--border)` and `padding: 16px`; `app.css:661-663` and `:678-680` raise that padding to 24/40 px. The
children (`.top`, `.region`, …, `app.css:202-208`) are `--card`, so the padding area is painted `--border`: a
16-40 px grey frame around every panel instead of 1px seams, and no gutter at all between the surface and the viewport
(`body { margin: 0 }`, `app.css:102`). DESIGN.md Spacing: "Container 1440px centred; gutter 16/24/40px … The page is
one `--card` surface with a 1px `--border` edge, cut into panels by 1px seams"; R12 "One seam-cut Card surface … 16/24/40px
gutters". Plan Task 7 "Build seam surface/palette/type/gutters".

Fix: put the gutter outside the surface (e.g. `body`/wrapper `padding-inline: var(--gutter)` and block margin, using the
existing `--gutter` variable which is currently unused), keep `.console` at `padding: 0`, `gap: 1px` over `--border`.

### B4 (blocking) The rail's fit is measured only on mount and window resize, not when its content changes

Evidence: `ui/src/App.tsx:42-55`: `useEffect(..., [ref])` measures once after the first render (the rail then holds two
loading skeletons, so it fits and `data-fits="true"`) and again only on `resize`. When the inbox answers with many
verdicts/messages the rail grows past the viewport and stays `position: sticky` (`app.css:696-699`), so its lower part
is out of reach while the main column scrolls. DESIGN.md Spacing: "the page measures the rail and the viewport after
render and sets `data-fits`, so no part of it is ever out of reach"; R12 "rail sticky only when measured to fit
viewport". `railFits` (pure) is tested; the measurement trigger is not.

Fix: measure with a `ResizeObserver` on `.rail-in` (plus `resize`), or re-measure in an effect keyed on `panels`.
Expose the trigger so the PM browser row (rail grows after load) can check it.

### m1 (minor) Projects' empty/full state depends on a non-owner source

`ui/src/region-state.ts:158-160`: Projects is `empty` when `status.data.projects` is empty and `projectRuns` has no
runs. With `projectRuns` answered empty and `status` still loading, Projects says "No projects. A session or a run
places one here." before the labels are read; with `status` failed it says the same next to "labels: not read".
Fix: Projects is `empty` only when status has a successful read too; otherwise loading (status pending) or the
annotation without the empty claim. Add a case to the matrix.

### m2 (minor) The room helper does not open the room

Plan Task 7: "room-button helper opens/scrolls/focuses summary"; R15 "open target room, scrollIntoView and focus its
summary". `focusRoomOrFloor` (`region-state.ts:417-420`) only scrolls/focuses an id; nothing sets `details.open`.
No consumer exists until Task 8, so nothing ships wrong yet. Fix: have the helper take the room's `details` id, set
`open = true`, then focus its `summary`; record it for Task 8.

### m3 (minor) Retry waits out the scheduler backoff after a network or timeout failure

`markDirty` (`api.ts:341`) does not clear `retryAt`, and a timed-out request keeps its slot until the 20 s floor
(`api.ts:261-275`), so a Retry after a timeout/network failure starts only after the backoff while the region shows
loading. Acceptable under R8's backoff floors; record the behaviour, or route Retry through a scheduler call that keeps
the floor but drops the extra backoff (an `api.ts` change, outside this task's file list).

### m4 (minor) Interim bodies hide figures that Task 6 still showed

`ui/src/panels.tsx` `SessionsPanel` returns null for an `empty` Floor, so `hidden dead auto sessions: N` disappears in
a hidden-only Floor (R11: auto count always a separate visible figure). `InboxPanel` returns null when there is no open
verdict, so unanswered rows are shown nowhere while the Unanswered region reads `full` with an empty body. Both are
interim (plan finding 10, Tasks 8/9 replace them); Fix: render the auto count in the Floor controls row now, and have
Tasks 8/9 pin both.

### m5 (minor) A refetch after a filter toggle keeps showing the previous filter's hidden count

`regionState` reports `full` while `loading: true` with old data (`panel.test.ts:322-324` pins this), so after pressing
"Show dead over 7 d" the toggle shows the old count and old rows until the answer. R9 "While loading … counts are `…`".
Fix: `hiddenCount` shows `…` while the owning source is loading after a view change (generation bumped), and the test
covers it.

### m6 (minor) Reduced motion leaves the 1px press

`app.css:702-706` sets only `transition: none` on `*`; `button:active { transform: translateY(1px) }` (`app.css:392`)
and pseudo-element transitions remain. DESIGN.md Motion: "the 1px press … Under `prefers-reduced-motion: reduce` all of
it stops". Fix: include `*::before, *::after` and `transform: none` on `:active` in the reduced-motion block.

### m7 (minor) No-token copy says "No token" for a rejected token

`NO_TOKEN_COPY` (`region-state.ts:23`) is used for both a missing fragment and a 401. DESIGN.md: "Token missing or
rejected: every region says why nothing loaded". Fix: "No valid token: reopen the console with anjir ui." or two copies
selected by cause.
