OK

# R3.1 Task 12 fixes, code review 3 (code-reviewer, strict)

Range under review: fix 10 `5957720..9308eed`, plus the whole `1b9ded0..9308eed` range read again for regressions.
Working directory: a clone of `r3-1` at `9308eed`. I ran no browser. Earlier reports:
`docs/reviews/r3-1-t12-review-1.md`, `docs/reviews/r3-1-t12-review-2.md`.

## Commands run

I ran every command from the clone root under one Python driver (`subprocess.run(..., timeout=600)`). The scripts
`run.py`, `probe.ts` and `mut.py` are in TMPDIR (`/private/tmp/anjir/73883338/r-d62b08c285dd/`).

| Command | Result |
| --- | --- |
| sha256 of every file under `anjirlib/ui/static/`, before the build | 10 files (listed below) |
| `pnpm --dir ui test` | `# tests 268` / `# pass 268` / `# fail 0` / `# cancelled 0` / `# skipped 0`, exit 0 |
| `pnpm --dir ui exec tsc --noEmit` | no output, exit 0 |
| `pnpm --dir ui build` | `✓ built in 205ms`, exit 0 |
| sha256 after the build | `IDENTICAL 10 files` (same set, same sha256 for each file) |
| `python3 scripts/ui_checks.py --root .` | `ok`, exit 0 |
| `python3 -m unittest discover -s tests -t tests -p test_ui.py` | `Ran 95 tests in 7.914s` / `OK`, exit 0 |
| `git status --porcelain` after everything (and after the mutants) | empty |

The static set. Its sha256 values were the same before and after the build:

```
08949f728dc52d528e69b1667d15c89a5686a4ee9a296ff90983985f99c380f7 assets/ibm-plex-mono-latin-400-normal-DMJ8VG8y.woff2
01d285447409c8a588692162439a038b8cbd7871309ee20267b0d2d91c6e8e22 assets/ibm-plex-mono-latin-500-normal-DSY6xOcd.woff2
3b646991d30055a93a4ecc499713d4347953a74a947ecab435ab72070cbdab0e assets/ibm-plex-sans-latin-400-normal-CDDApCn2.woff2
0717336fb31fcdcde4b8deb3675bb4a0f7f6d484864afcd6751ac29975962203 assets/ibm-plex-sans-latin-500-normal-6ng42L7E.woff2
8960851d691c054ed38e259bdcf1a6190d157b4203ed5bb32c632a863fb8ec2f assets/ibm-plex-sans-latin-600-normal-CuJfVYMP.woff2
f87bfc2d5e604dbdeb0b13a2e99359f2a0c9100e55a14ef6f80a72e47a1d32be assets/index-D8to3-59.js
dfd47c7bc7d4114d7d07c871f93dfd089ad419ead7d30d6639b8f2703941509d assets/index-JEwTb2eX.css
2629f2ad3cb75a57d98de697127f5af7d777ef572bbcdfa6e3ce8f438cd4527e assets/rolldown-runtime-WkwZ5CU-.js
f05ca4f823a1a07fd27be990534f7787496f17f4152f92f5d61ab9ec9170a5b0 assets/vendor-BGwpSZ2c.js
5f72e9c50db0cd6d5c34398ba4dfb76be09708fce2356ad8e53e09eb0ee1ba7f index.html
```

The committed build matches the committed source. No old asset is left behind: `index-CmLiDFRT.js` is gone and
`index-D8to3-59.js` replaces it.

### Probe (round-2 cases C, D, E, plus extra cases)

`probe.ts` imports the shipped `ui/src/region-state.ts`, `readability.ts` and `api.ts`. It also renders the shipped
`FloorRooms` with `renderToStaticMarkup` through the shipped `ui/test/tsx-loader.mjs`. I ran it with `node probe.ts`
from `ui/` and changed no file. All cases use round 2's ledger: label map `ao`, no sessions,
`hidden_dead_auto: 1345`, and one pending verdict for `ao` asked by `claude-2cf7db84`. Only the reads named in each
case differ.

```
C inbox loading -> floor kind: loading annotations: [] rooms: - meta: … live, … seated
   body: rooms-grid=false foot=true noRoomsClaim=false jump(ao)=disabled "No room on the floor for this project."
D inbox failed -> floor kind: full annotations: ["pending verdicts: not read"] rooms: - meta: 0 live, 0 seated
   body: rooms-grid=false foot=true noRoomsClaim=false jump(ao)=disabled
E inbox cached-error -> floor kind: full annotations: ["pending verdicts: not read"] rooms: ao:pending=1 meta: 0 live, 0 seated
   body: rooms-grid=true foot=true noRoomsClaim=false jump(ao)=enabled room floor-room-0
A inbox ok -> floor kind: full annotations: [] rooms: ao:pending=1
F inbox not_migrated -> floor kind: empty annotations: ["pending verdicts: not read"] rooms: -   (noRoomsClaim=true)
G inbox ok, no verdict -> floor kind: empty annotations: []   (noRoomsClaim=true)
H live room x, inbox loading -> floor kind: full annotations: ["pending verdicts: not read"] rooms: x:pending=0 meta: 1 live, 0 seated
I status loading, inbox failed -> floor kind: loading annotations: [] foot=false
```

C, D and E now give the treatment that review 2's fix asked for (see B3 below). A, G and H show that a successful
read is not annotated and that a Floor with a live room keeps it. F is finding n3. In D the strip cell for `ao` falls
back to the Floor head, because `roomFocusPlan("full", false)` returns `"floor"` (`region-state.ts:553-555`).

### Mutants

`mut.py` saves the original bytes and applies one mutant. It then runs `node --test --test-timeout=120000
'test/*.test.ts'` from `ui/` under `subprocess.run(..., timeout=600)`, writes the original bytes back and checks the
sha256. The restored sha256 matched every time (`restored sha256 match: True` ×10).

| Mutant | Result |
| --- | --- |
| M1 drop the Floor branch of `emptyBlocker` (`region-state.ts:240-243`) | `# fail 1`: B3 test |
| M2 drop `inbox: ["pending verdicts: not read"]` (`:132`) | `# fail 3`: "six regions … one source", "a loading shared read annotates nothing except the Floor's own consumers", B3 test |
| M3 `notRead`: Floor inbox counts as unread only on error (`:177`) | `# fail 2`: loading-consumer test, B3 test |
| M4 `notRead`: drop the `not_migrated` clause | `# fail 1`: B3 test |
| M5 `annotationsForKind`: no inbox annotation on an empty Floor (`:203`) | `# fail 1`: B3 test |
| M6 `emptyBlocker`: a failed inbox does not block the empty claim | `# fail 1`: B3 test |
| M7 `emptyBlocker`: a failed inbox makes the Floor loading instead of full | `# fail 1`: B3 test |
| M8 `floor.tsx`: drop the footer for a loading Floor that has a read (`:315`) | `# fail 1`: B1 test |
| M9 `floor.tsx`: draw the rooms grid on a loading Floor (`:322`) | `# fail 1`: B1 test |
| M10 `floor.tsx`: draw the footer on every loading Floor, even with no read | `# fail 1`: B1 test |

## Round-2 findings

| Finding | Verdict | Evidence |
| --- | --- | --- |
| B3 the Floor never says when its inbox read did not deliver | closed | `region-state.ts:130-133` adds `inbox: ["pending verdicts: not read"]`. `notRead` (`:172-181`) treats a Floor inbox with no data, or with `not_migrated`, as unread. `emptyBlocker` (`:235-245`) gives `loading` while the inbox has no data and no error, and `failed` → `full` with the annotation. `annotationsForKind` (`:200-205`) keeps competence tied to desks and draws the inbox annotation for full, cached and empty. The B1 footer is still drawn for a loading Floor that has its status read (`floor.tsx:314-315`), and the rooms grid waits for `show` (`:322`). Probes C/D/E match the fix. Mutants M1-M7 are all killed. The pure test "the Floor never claims an unread inbox…" (`panel.test.ts`) covers C, D, E, `not_migrated` and the successful read. |
| n1 B1 and m2 tests were source-text regexes | closed | `panel.test.ts` "the Floor footer renders for an empty Floor…" now renders `FloorRooms` and asserts both footer lines, that no rooms grid is drawn, the loading-with-read footer with "…", and that a loading Floor with no read draws nothing. `readability.test.ts` (m2) renders a dead-desk pending room (no note, desks present) and a desk-less pending room (note present). Mutants M8-M10 are killed. Round 2's "equivalent wrong form" (a ternary around `floor-foot`) would now fail. |
| n2 B2 test grepped the whole `floor.tsx` source | closed | The B2 test now asserts the note on `renderToStaticMarkup(FloorRooms({ floor, kind: "full" }))` of that room. |
| `ui/src/panels.tsx` deletion (brief item 3) | done | The file is gone. A search finds no import of `panels.tsx` or `./panels` in `ui/src`. `inbox.test.ts:379` and `competence.test.ts:429` assert `existsSync(...) === false` and keep their other assertions. |

## Findings

### n3 (minor): a `not_migrated` verdict read still lets the Floor make its "No rooms" claim

- **Evidence.**
  - Probe F: on an unmigrated ledger (`open_verdicts.not_migrated: true`) with no session evidence, the Floor is
    `empty`. It prints "No rooms. A desk appears when a session reports a project." and carries
    "pending verdicts: not read".
  - The cause is that `emptyBlocker` (`region-state.ts:240-243`) blocks only on `inbox.data === null` or on an inbox
    error. Needs you refuses its own empty claim on the same read (`verdictsUnread`, `:251-253`, `isEmpty` `:258`;
    Task 9 review 1 B1). So two regions treat one unread verdict half differently.
  - The annotation does say the verdicts were not read, so the empty claim is qualified rather than silent. The
    brief's `emptyBlocker` sentence named only "no data" and "failed", and disposition 2 in `plan-ambiguities.md`
    records this choice. That is why this is minor.
- **Fix.** Optional. In the Floor branch of `emptyBlocker`, return `"failed"` when
  `panels.inbox.data?.open_verdicts.not_migrated === true`. The Floor is then `full` with the annotation and no empty
  claim, the same as Needs you. Change the `not_migrated` line of the B3 test to expect `"full"`.

### n4 (minor, outside fix 10): the same question applies to Projects' own inbox input

- **Evidence.**
  - Projects' empty claim comes from `buildProjects(status, inbox, projectRuns)` (`region-state.ts:263-267`), and a
    visible verdict can name a project there. But `emptyBlocker` for Projects waits only on status (`:236-239`).
  - Take a ledger with no label map entry, no session and no run, where the only project named is a pending
    verdict's. If the inbox read fails, Projects shows "No projects." plus "blocks and pending: not read". Before fix
    9, the Floor had this shape for the same input.
  - It is annotated, and the code dates from before this range. I note it only for consistency with B3.
- **Fix.** Optional, in a later task. Let `emptyBlocker("projects")` also wait on `inbox`, and on `projectRuns` the
  same way, or record it as an accepted disposition.

### n5 (minor): a loading Floor draws its footer under the skeleton

- **Evidence.** In probe C the Region draws "Loading floor from the ledger.", the skeleton and then the footer, with
  both figures "…" (`region.tsx:96-101`, `floor.tsx:314-315`). DESIGN.md:213/241 describe the loading state as the
  line plus a static skeleton. The footer with "…" breaks no R9 rule, since no zero is shown, and the brief asked to
  keep it drawn (disposition 3). The status read's hidden figures are known in this state but are printed as "…".
- **Fix.** None required. If a later visual pass prefers it, hand the loading-with-read footer the status figures:
  it is a status read, and the blocker is only the inbox.

## Checked and found correct

- **`ui/test/tsx-loader.mjs`.**
  - It changes only URLs that end in `.tsx` and passes everything else to `nextLoad`. `.ts` modules still go through
    Node's own type stripping.
  - `transformWithOxc` comes from the installed Vite 8.3.5. Its default JSX runtime is automatic, which matches
    `@vitejs/plugin-react` in `vite.config.ts`.
  - It is registered once per test process (`panel.test.ts`, `readability.test.ts`; `node --test` runs each file in
    its own process). The `test/*.test.ts` glob does not match it, and the product build does not import it
    (`ui_checks.py` `ok`, build output byte-identical).
  - It installs nothing and needs no network.
- **Annotations stay off the failure count.** `failedRegions` is unchanged. Probe D reports `failed: false`, and the
  32-combination failure-count test is green.
- **Competence stays tied to desks.** The Floor's competence annotation is still withheld on loading, error and
  empty, as Task 8 review 2 n2 requires. The existing B3 test from that task is green.
- **Floor head and jumps.** For an inbox-blocked `full` Floor the meta reads `0 live, 0 seated`, which is a real
  status read. The Floor jump and the strip cell fall back to the Floor head when the room is missing (`floorJump`
  `readability.ts:400-403`, `roomFocusPlan`).
- **Cached inbox (E).** The pending room drawn from the last good read keeps its jump (round 1 m1 rule: the Floor is
  `full`), and the annotation marks it as not current.
- **Nothing else changed.** Fix 10 touches no other part of `1b9ded0..5957720`: the F2 runs table, the strip, label
  breaks, `openRoomAndFocus`, toggles and the read-only posture are as before. The "checked and found correct" lists
  of rounds 1 and 2 still hold, and every earlier test is green.
