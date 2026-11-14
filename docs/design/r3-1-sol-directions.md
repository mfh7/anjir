# anjir R3.1: three directions for the read-only ledger

These are app-screen studies, not a reskin of the supplied HTML and not a runtime implementation. All three keep the project strip, Floor, seated sessions, right rail (Needs you, Unanswered, Competence), recent runs, seven-day filters and read-only boundary required by `docs/intent/r3-1.md`, choices 3 through 8a.

## Open the studies

| Direction | HTML | Light screenshot | Dark screenshot |
| --- | --- | --- | --- |
| A: Project register | [Open A](r3-1-sol-direction-a.html) | [Light](../../.hallmark/review/screen-docs-design-r3-1-sol-direction-a-html-scheme-light-desktop.png) | [Dark](.hallmark/shots/r3-1-sol-direction-a-1440-full.png) |
| B: Room roster | [Open B](r3-1-sol-direction-b.html) | [Light](../../.hallmark/review/screen-docs-design-r3-1-sol-direction-b-html-scheme-light-desktop.png) | [Dark](.hallmark/shots/r3-1-sol-direction-b-1440-full.png) |
| C: Handoff watch | [Open C](r3-1-sol-direction-c.html) | [Light](../../.hallmark/review-c-final/screen-home-desktop.png) | [Dark](.hallmark/shots/r3-1-sol-direction-c-1440-full.png) |

Each HTML is independent: inline styles, inline behavior, its own data and no sibling-file dependencies. The only external resources are the requested Tailwind CDN and Google Fonts for IBM Plex. The CSS remains usable if the CDN is unavailable. No packages were installed and nothing under `ui/` was changed.

The header switch toggles light/dark. The footer's **Study controls** also offers System, Full/Loading/Empty/Error, a target region, and connection scenarios. URL parameters make a state directly reviewable:

- [B, all loading in light](r3-1-sol-direction-b.html?scheme=light&state=loading)
- [B, all empty in dark](r3-1-sol-direction-b.html?scheme=dark&state=empty)
- [B, Floor error with other regions intact](r3-1-sol-direction-b.html?scheme=light&state=error&target=floor)
- [C, disconnected with retained snapshot](r3-1-sol-direction-c.html?scheme=dark&connection=disconnected)

Other parameters are `dead=1`, `old=1`, `slice=r3`, and `connection=no-token|wrong-token|timeout`. Region targets are `projects`, `floor`, `needs`, `messages`, `runs`, `competence`, or `all`. Retry restores the local example, not a fabricated server response. There are no API requests or ledger writes.

## Source and shared decisions

The data source is `r3-1-mockup.html`, explicitly described there as example data shaped after the live page of 4 November 2026. The header and footer identify it as an example. The displayed event and elapsed times are frozen source values, not a simulated live clock.

All directions contain the same regional data, checked by normalized content comparison in the browser verifier:

- The four named projects and the supplied five-project aggregate, all with live, seated, blocks and pending fields. Zero blocks follows the supplied global zero; pending is assigned to agent-orchestrator from its supplied request.
- Seven named live-session examples, including the project-manager seat, with the supplied identifiers, models and last-seen values. The overall count remains 11 because four aggregate sessions have no supplied records.
- The pending verdict, its 39-day wait, both unanswered message bodies, all five supplied run rows including refusal, and the three supplied competence actors and scores.
- The source's 14 dead-session filter count, 31 older unanswered-message count and separate 1,345 old-auto-session omission. Those populations are not silently combined.

The source does **not** provide the old message bodies, dead-session identities, all nine actors, all fifty runs, or all individual project records. Showing older records therefore reveals clearly labeled count-level notices, never invented rows. “5 more projects” stays an honest aggregate, not five fictional cards. Missing latest-run phases/results say they were not supplied.

IBM Plex Sans carries reading, headings, labels and controls; Plex Mono is restricted to identifiers, model names and numeric evidence. The type scale is 14/16/18/20/24 px in A, with a 28 px masthead in B and C; code is 13 px. Body copy is 16 px at 1.5 leading. Values use tabular numerals. This is a ledger, so no display-font theater, office illustration, chart without a question, or marketing hero.

Spacing uses 4/8/12/16/24/40/64 px steps. The container caps at 1,440 px including its gutters. All directions have phone, intermediate and wide layouts: one-column project summaries below 640 px, two columns at intermediate widths, five only at 1,152 px and above. Tables become labeled records below 720 px. Phone summary metrics become wrapping value-label pairs; they are not squeezed desktop columns. Controls retain 44 px targets.

The mockup loads Tailwind from `cdn.tailwindcss.com`, with `background`, `foreground`, `card`, `popover`, `primary`, `secondary`, `muted`, `accent`, `destructive`, `border`, `input`, `ring`, their foreground pairs and radius mapped to the shadcn/ui naming convention. Color and font literals live only in token blocks. All three use System as the initial scheme, unless an explicit or saved scheme is present.

## A: Project register

### Idea and structure

Reading this as an operator's project register: **Energy 1 / Rhythm 1 / Motion 1**. The point is fast comparison and traceability. Square summaries form a continuous register across the top; named rooms sit on rules; desk records carry a quiet blue ground. The seated record gets a stronger ground and an explicit seat label, rather than another icon.

```text
Masthead and scheme
Five-project register
Age filters and persistent hidden counts
Floor, two-column desks       Needs you
                             Unanswered
Recent runs                  Competence
```

Hallmark theme: **Blueprint, dealt 3/3**. The light scheme takes its whiteprint sheet; dark takes a deep cyanotype ground. The app branch borrows palette and square geometry, not the theme picture's poster, capitals, dimension ornaments or drafting grid. IBM Plex replaces Chakra Petch because the brief fixes the fonts. The signature is the assigned-seat register entry.

Core light values, shown here as sRGB equivalents of the actual OKLCH tokens: sheet `#f3f7fa`, ink `#17273c`, secondary `#e0e9f1`, muted `#4c5c71`, signal `#194276`. Dark uses sheet `#0c1f39`, ink `#ebf3f9`, secondary `#162c49`, muted `#a2bbd0`, signal `#cadeed`.

The rules encode project boundaries; the tinted desk ground identifies a session record. No shadows or ornament are needed. This direction has the lowest visual ceremony, at the cost of feeling more like an operations register than a shared room.

**shadcn/ui build components:** Accordion for rooms; Collapsible for message/verdict text; Button and Toggle for local controls; Input and Label for slice filtering; Table for runs and competence; Badge for textual results; Alert for connection/errors; Skeleton for loading; Select for scheme and preview choices. Project summaries should be semantic links, not nested clickable Cards. Desk records need no Card component.

### Gate result and fixes

Hallmark: **0 FAIL, 0 open REFLEX, 0 WARN**, one waived gate 72, one answered F1 and one dismissed 41. Anti Slop Delivery Gate: **PASS**, including the shared evidence below.

Fixed the CDN reset overriding headings/button padding, mobile table-caption wrapping, phone metric wrapping, verdict age hidden inside the ellipsis, and misleading full-state hidden counts in the empty preview. Added numeric figure declarations after the static finish check requested them. The theme button uses an action label rather than combining a changing label with toggle-state ARIA; the age filters remain true pressed-state toggles.

Gate 72 is a measurement false positive on the required clipped verdict line: its text range extends beyond the rendered ellipsis. The padded queue and expanded text were checked at narrow widths. The waiver is in the CSS stamp. The gate 41 warning was a token-name heuristic: the warning surface is a neutral sheet paired with foreground, not accent ink. F1 preserves quotation marks in the supplied message body.

### Contrast, light and dark

Ratios are normal-text ratios unless marked as non-text. Every text row clears 4.5:1; field edges and focus clear 3:1.

| Pair | Light | Dark |
| --- | ---: | ---: |
| Main ink / canvas | 14.01:1 | 14.73:1 |
| Muted / canvas | 6.34:1 | 8.31:1 |
| Muted / desk | 5.56:1 | 7.08:1 |
| Seat signal / selected desk | 7.50:1 | 8.48:1 |
| Filled control text / fill | 9.53:1 | 10.88:1 |
| Waiting text / waiting ground | 12.28:1 | 12.56:1 |
| Field edge / field ground, non-text | 5.12:1 | 6.20:1 |
| Focus / canvas, non-text | 9.36:1 | 11.95:1 |

Open: validate the register's density with the complete project population, and confirm whether long project names should expose their full path on disclosure in the production build. The short-hash fallback still needs the spec's real label resolver; these names are supplied examples.

## B: Room roster

### Idea and structure

Reading this as a room roster for the operator: **Energy 2 / Rhythm 2 / Motion 1**. Project membership should be evident before reading hashes. Warm paper supports green-tinted rooms; inside a room, the seat column and identity column form a single roster. The project-manager assignment is underlined as text, not given a decorative stripe or avatar.

```text
Masthead and scheme
Five project compartments
Age filters and persistent hidden counts
Filled project room          Needs you
  Seat | Session             Unanswered
  Seat | Session             Competence
Next room
Recent runs
```

Hallmark theme: **Dose, dealt 2/3**, white/night grounds. It contributes warm paper, green-black ink, a single green signal and 14 px room corners. Its theme's plastic, grain, window-light motion and photographs are omitted under app scope. The brief's Plex pair replaces the theme faces. The signature is the room roster's seat-to-session alignment.

Core light values: paper `#faf7ef`, ink `#13231d`, room `#daeee2`, muted `#495a52`, signal `#005734`. Dark: paper `#0d1311`, ink `#ecf4ef`, room `#19251e`, muted `#a4b6ad`, signal `#9dd3b5`.

Room surfaces group records that belong together; they are not generic KPI cards. Desks have no inner card border or shadow. Six-pixel control corners distinguish controls from 14 px room surfaces. The wider rail leaves more room for a handoff, while the roster remains the page's dominant object. Waiting/refusal remain explicit words, not red/green-only signals.

**shadcn/ui build components:** Card for independently linked project summaries; Accordion with a filled room content surface; Separator for desk rows; Collapsible for long text; Toggle, Button, Input, Label, Table, Badge, Alert, Skeleton and Select. Do not wrap each desk in another Card. The preview selectors are study scaffolding, not new product navigation.

### Gate result and fixes

Hallmark: **0 FAIL, 0 open REFLEX, 0 WARN**, one waived 72, one answered F1 and one dismissed 41. Anti Slop Delivery Gate: **PASS**.

The shared reset, caption, phone metrics, verdict-age and state-count fixes apply here. The pre-build plan originally gave every session a separate filled box. Replaced that with horizontal records on one room surface so the design does not become a card grid inside a card.

The gate 72 waiver concerns native closed `<details>`: the range probe counts suppressed descendants as though they extend below the closed room. Open/closed room screenshots and expansion tests confirm the real 16 px inset. The neutral warning token heuristic and verbatim message-quote answer are the same as A. No Floor rule was waived.

### Contrast, light and dark

| Pair | Light | Dark |
| --- | ---: | ---: |
| Main ink / canvas | 15.25:1 | 16.77:1 |
| Muted / canvas | 6.84:1 | 8.83:1 |
| Muted / room | 6.04:1 | 7.45:1 |
| Seat signal / selected ground | 5.98:1 | 7.65:1 |
| Filled control text / fill | 8.25:1 | 9.93:1 |
| Waiting text / waiting ground | 13.46:1 | 14.16:1 |
| Field edge / field ground, non-text | 5.52:1 | 6.88:1 |
| Focus / canvas, non-text | 8.13:1 | 11.10:1 |

Open: the full ledger may need a denser roster setting once the seven-day filters reduce the actual population. Do not introduce another density control until that is measured. The shared old-record and name-resolution gaps still apply. Green marks availability/selection; it must not imply that a stale message is healthy or a request has been approved.

## C: Handoff watch

### Idea and structure

Reading this as a handoff watch: **Energy 2 / Rhythm 2 / Motion 1**. The outstanding request deserves the first color emphasis, not another global warning strip. The Floor is mostly open rows; a selected desk has periwinkle fill, and an apricot Needs you region carries the unresolved handoff. Competence remains in the required right rail. Recent runs span the full container below both columns, making their evidence easier to compare.

```text
Masthead and scheme
Five quiet project wells
Age filters and persistent hidden counts
Open Floor rows              Apricot Needs you
                             Unanswered
                             Competence
Full-width recent-run ledger
```

Hallmark theme: **Dusk, dealt 1/3**, periwinkle/apricot signals and well surfaces. Light uses bone; dark uses slate. No glass, landscape photograph, ambient dot or motion is carried into a work screen. Plex replaces Wix Madefor. The signature is the unresolved handoff followed by its run evidence.

Core light values: bone `#f3efea`, ink `#1e212a`, secondary `#e5e0da`, muted `#51555e`, periwinkle `#3e4999`, waiting ink `#523212`. Dark: slate `#0e1017`, ink `#f4f1ed`, secondary `#1e212a`, muted `#a8aeb8`, periwinkle `#a0b0f4`, apricot `#f4ba87`.

Apricot belongs only to waiting/disconnected states. The rest stays quiet, so one legacy request does not turn the entire ledger into an alarm. Room boundaries are rules rather than filled enclosures. The wide run ledger is a real structural difference from A and B, not just another palette.

**shadcn/ui build components:** Card for project summaries and the single Needs you surface; Accordion for rooms; Collapsible for long text; Table for the full-width runs and competence rail; Badge, Toggle, Button, Input, Label, Alert, Skeleton and Select. The queue inside Needs you stays unboxed. No dialog or action menu is justified on this read-only page.

### Gate result and fixes

Hallmark: **0 FAIL, 0 open REFLEX, 0 WARN**, no Reflex waivers, one answered F1. Anti Slop Delivery Gate: **PASS**.

Applied the shared control/caption/text-resize/state fixes. Removed an extra queue enclosure and glass from the initial material plan. Kept Competence in the right rail when checking the final structure against choice 8; only recent runs move to the full-width lower band. Waiting age now remains visible even with the verdict collapsed.

### Contrast, light and dark

| Pair | Light | Dark |
| --- | ---: | ---: |
| Main ink / canvas | 14.05:1 | 16.88:1 |
| Muted / canvas | 6.53:1 | 8.52:1 |
| Muted / secondary ground | 5.69:1 | 7.21:1 |
| Seat signal / selected desk | 5.92:1 | 6.54:1 |
| Filled control text / fill | 7.58:1 | 8.85:1 |
| Waiting text / waiting ground | 8.78:1 | 9.36:1 |
| Field edge / field ground, non-text | 5.67:1 | 6.14:1 |
| Focus / canvas, non-text | 7.01:1 | 9.06:1 |

Open: evaluate whether an old but still pending request warrants this much visual priority in daily use. The wide run table reads well, but starts below the taller of Floor and rail. Keep that tradeoff explicit rather than shrinking the rail's text to lift the table.

## Verification and Hallmark sweep

Used the installed Hallmark scripts with Node by absolute skill path: `theme.mjs deal`, `scaffold --scope app` for each theme, `log`, and `sloplint.mjs ... --scope app --genre modern-minimal --render`. There was one three-theme deal, not a reroll until a preferred palette appeared. The app branch skips marketing shape draws, hero/fold budgets and photographs. Scaffold tokens/base files are retained under `.hallmark/direction-*`; the delivered HTML inlines its adapted tokens and styles.

Final aggregate sloplint result: **0 FAIL, 0 open REFLEX, 0 WARN, 2 WAIVED, 3 ANSWERED, 2 DISMISSED**. [Exact output](../../.hallmark/sloplint-final.txt). The two Reflex exceptions are the documented gate 72 measurement cases, not accessibility exceptions. All judged gates were walked: no imitation product screenshot, ornamental chart, template navigation, accented heading word, decorative status dot, fake send, toast, illustration, or invented proof. App-specific content repetition is ledger data, not marketing filler.

Finish review ran **in-thread**, because no fresh-context subagent tool was available. Initial verdict: **fix**. Four shared findings were resolved: Tailwind reset interference; mobile caption layout; verdict wait age buried in clipped text; and source counts misleadingly retained in an all-empty state. The empty state now shows zero hidden records; loading/error states say counts are unavailable. Final visual verdict: **ship for design comparison**, not production deployment. Preserve the explicit seat, project identity and read-only boundary during implementation.

Evidence:

- [Browser verification](../../.hallmark/verification.json): PASS, no assertion failures, no console errors and no failed external requests in the recorded run. Each direction includes a per-control interaction list.
- [Verifier source](../../.hallmark/verify.mjs): uses the already-installed Puppeteer Core and Microsoft Edge, with no installation.
- [Sloplint screenshots](.hallmark/shots/): 15 final images, including desktop folds, full-width pages and 375 px full pages. Its responsive sweep also includes 320 px, below the requested 360 px floor.
- [Light and state captures](../../.hallmark/review/) and [final C capture](../../.hallmark/review-c-final/): inspected alongside the dark renders.
- Contrast evidence: `.hallmark/contrast-{a,b,c}-{light,dark}.json` at the repository root. Nineteen role pairings per scheme were converted from computed OKLCH tokens to sRGB by the browser and passed through Anti Slop's installed `contrast-check.py`. Smallest tested text ratio: **5.56:1**. Smallest tested field/focus ratio: **5.12:1**. Disabled controls are visibly disabled and excluded from normal-text contrast requirements.

### Recorded control-by-control results, all three directions in both schemes

| Control | Observed behavior |
| --- | --- |
| Header scheme button | Light to dark and back; its action label names the destination scheme, without contradictory pressed-state ARIA |
| Scheme selector | Explicit Light/Dark and System work; OS light/dark media changes update System |
| Both age toggles | Reveal/hide the supplied archive notices; pressed state and hidden counts update |
| Five project summary links | Navigate to the corresponding room and open it; a failed Floor remains an error, not silently restored |
| Five room summaries | Open/close by click; native keyboard disclosure works |
| Two messages, verdict, refusal detail | Expand/collapse; one-line ellipsis becomes wrapped text |
| Slice input | Typing `r3` retains all five rows; unmatched slice produces a specific empty result |
| Clear filter | Restores five rows and focuses the input |
| Data-state selector | All four states work on all six regions and every isolated target |
| Region selector | Leaves unselected regions intact |
| Retry panel | Restores only that region's local example; all six retries also work from all-error |
| Connection selector | Disconnected retains snapshot; missing/rejected token and timeout show named errors; Live restores examples |
| Study controls summary | Closes and reopens |
| Skip to ledger | Keyboard activation reaches `main` |

The automated layout matrix covers **360, 390, 640, 768, 1024, 1152, 1280, 1440 and 1920 px**, both schemes and all four global data states: 216 combinations across the three directions. Expanded disclosures, 200% text resizing at 360 px, 44 px targets, Enter/Space operation, focus rings, System mode, reduced motion and JavaScript-disabled content were also checked. Native controls supply keyboard behavior; this is not a screen-reader certification or a real-device test.

The only console warning is Tailwind's expected CDN-not-for-production warning. Lighthouse and field Web Vitals were **not measured**. No performance score is claimed.

## Anti Slop Delivery Gate

The following report applies to **A, B and C individually**. Each direction passes all four blocks. Evidence codes: **V** = the browser verifier/results above; **L** = the final Hallmark sweep and inspected screenshots; **S** = direct source review; **C** = the six contrast-checker result files.

### Hard Gate

| Item | Status and evidence |
| --- | --- |
| R-02, em dashes | PASS: source scan found no em/en dash in authored UI text; copied message text remains verbatim |
| R-03, responsive layout | PASS: V checks all 216 scheme/state/width combinations, expanded text, minimum targets and text resize without page overflow |
| R-17, sourced numbers | PASS: S traces displayed full-state values to the supplied mockup; missing rows are labeled rather than invented |
| R-18, testimonials | PASS: S contains no testimonials or fictional people |
| R-23, visual assets | PASS: S uses the supplied product name as text; no logo, avatar, photo or invented asset |
| R-24, navigation | PASS: V activates every project link and the skip link; all have real destinations |
| R-25, contrast | PASS: C verifies 19 role pairs per scheme; every normal text pair exceeds 4.5:1 |
| R-26, working controls | PASS: V records the control-by-control results above; no decorative action buttons |
| R-27, data states | PASS: V exercises full/loading/empty/error for all six data regions, together and separately |
| R-28, FAQ | PASS: S has no FAQ or filler section |
| R-32, keyboard | PASS: V tests focus-visible rings, Enter disclosures and Space activation; native semantic controls retain tab order |
| R-33, source changes | PASS: features live directly in each HTML; verification scripts read/operate the UI and never patch source/CSS |
| R-34, theme parity | PASS: V exercises both schemes, System preference changes, all states and widths; C checks both palettes |
| R-35, run and click-through | PASS: real Edge render, zero console errors, and the recorded interaction list is in V |
| R-36, claims | PASS: S contains no customer, security, compliance or unmeasured performance claim |
| R-37, direction | PASS: Design Reads/dials were declared before generation; the brief plus the recorded deal supplies direction |
| R-38, honest content | PASS: example provenance is visible in header/footer; unavailable identities/bodies are explicitly absent |
| R-39, semantics and affordance | PASS: S/V show native named controls, pointer cursors, hover/active/disabled states, labels, lang/title/landmarks, one h1, instant focus and no blocked zoom |
| R-40, performance mechanisms | PASS: no unsized media; named data regions reserve state space; the CDN script is deferred; fonts use swap; no invented performance measurement |

### Purpose-Gate

| Item | Status and reason |
| --- | --- |
| R-01, palette/gradient | PASS: theme palettes identify sheets, rooms or waiting state; no gradient/glow |
| R-04, icons | PASS: no icon library or generic feature icons; text supplies the meaning |
| R-06, typography | PASS: required Plex Sans supports reading; Mono distinguishes code/identifiers/numeric evidence, not labels |
| R-07, background | PASS: no wallpaper grid, graph paper or ambient pattern |
| R-08, arrows | PASS: no decorative button arrows |
| R-09, badges | PASS: badges name actual supplied status/result; no eyebrow, fake Beta or capsule stack |
| R-10, glass | PASS: no backdrop blur or glass surfaces |
| R-12, shadow | PASS: no floating-card shadows; hierarchy comes from type, grouping and surface steps |
| R-13, glow | PASS: no glow; keyboard outline is the focus signal |
| R-14, repeated cards | PASS: project summaries compare the same fields by requirement; session treatments differ by room/seat hierarchy |
| R-19, motion | PASS: Motion 1, state changes only, no animation loops or entrance template; reduced-motion fallback present |
| R-22, illustration | PASS: no illustration or virtual-office image |

### Liveliness

| Item | Status and evidence |
| --- | --- |
| Explicit dials | PASS: A 1/1/1, B 2/2/1, C 2/2/1, recorded before build and above |
| Consistent dials | PASS: L shows predictable A register, room/rail variation in B, handoff/run-band hierarchy in C, no ambient movement |
| Focal point | PASS: the assigned seat leads A/B; waiting request leads C; subordinate tables remain quiet |
| Structural whitespace | PASS: 8/12 px within records, 16/24 px grouping, 40 px between regions; capped measure avoids expanding gutters into data gaps |
| Deliberate accent | PASS: selection/seat in A/B; selection plus semantic waiting role in C; neither adds decorative accent fills |
| Identity motif | PASS: square register, room roster, and unresolved-handoff treatment are visibly different motifs |
| Prior Design Read | PASS: the three operator-screen reads were stated before HTML creation, not inferred after delivery |

### Craftsmanship and Quality Locks

| Item | Status and evidence |
| --- | --- |
| C-1, intention | PASS: per-direction color, layout, type, spacing and containment reasons are written above |
| C-2, completeness | PASS: V exercises every control type and all destinations; unsupported writes are absent |
| C-3, content composition | PASS: S contains only the required ledger regions and clearly separated study controls |
| C-4, resilience | PASS: V covers states, schemes, breakpoints, expanded text, no-JS content and keyboard behavior |
| C-5, evidence | PASS: full-state records come from the supplied mockup, with explicit gaps |
| R-05, structure | PASS: each layout follows project/session/handoff work rather than a default dashboard sidebar/chart template |
| R-11, radius | PASS: A square; B 14 px surfaces/6 px controls; C 18 px attention/8 px controls and summaries; no everything-pill system |
| R-15, actions | PASS: Show/Hide old sessions/messages, Clear filter and Retry panel describe their exact local actions |
| R-16, language | PASS: no marketing buzzwords; errors name the failed read and what the operator can do |
| R-20, identity | PASS: seat-to-session relationship and persistent unresolved verdict distinguish this ledger from generic KPI dashboards |
| R-21, dark mode | PASS: System default plus working explicit scheme control, not a forced aesthetic default |
| R-29, palette limit | PASS: A one blue family; B one green family; C neutral slate/bone with periwinkle and apricot semantic roles |
| R-30, originality | PASS: no named-product clone or borrowed dashboard shell; theme material is adapted to the supplied ledger |
| R-31, reasons | PASS: all major design choices have one-line product/readability reasons in each direction's description |

The UI, Human, Layoutmobile and Copywriting supplements were also checked: no decorative emoji/status dots, no hover-only content, measured field/focus contrast, visible labels, reflowed tables, no fixed overlay covering content, no unsized media, no invented copy and no template CTA. Text resize and OS-scheme behavior have browser evidence; physical-phone, assistive-technology and field-performance measurements remain production validation work, not claimed passes.

## Shared implementation questions still open

1. The spec must determine the real project-name source and short-hash fallback from existing ledger fields. These studies do not add or infer a schema.
2. Reconcile the source's 1,345 old-auto omissions with its 14 dead-session toggle population. The example lacks those rows, so the study cannot prove the real seven-day selection behavior. Filtering must operate on actual state/timestamps, never on last-seen age alone: live sessions last seen 31/33 days ago stay live here.
3. Replace aggregate notices with the actual old records in the build. The supplied “50 latest” and “9 actors” populations also need complete data before large-ledger usability validation.
4. Production uses Tailwind v4 with `@tailwindcss/vite`, the approved shadcn/Radix pieces fixed by the spec, and self-hosted Plex. The CDN mockup is intentionally not compatible with the production no-third-party CSP. No install or package-list amendment was made in this design task.
5. Wire the chosen state treatments to existing read operations/SSE, retaining fragment-token handling, allow-lists, R9 sink rules and per-panel timeout/error behavior. The preview's local scheme persistence stores no access token.
6. Do the production security/UI checks and actual assistive-technology/device validation after implementation. This task did not alter or build the React application.

No image slots need replacement. The most useful next material is a sanitized complete read-operation payload with the real project populations and hidden counts, so density and age filtering can be validated without fabricating a ledger.

## Pick

I would pick **B: Room roster**. The reported failure was that the page read like a database dump and did not show who was working where. B makes project membership a visible surface and aligns the seat with its actual session, while keeping hashes, models, messages and run evidence available. It most directly realizes the brief's room/desk idea without drawing an office. A is the stronger choice for an operator who prioritizes register density; C is strongest when pending handoffs dominate the daily task. For this polish cut, B is the clearest improvement to the original reading problem.
