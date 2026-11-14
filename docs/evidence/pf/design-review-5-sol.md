# PF design note review (Sol) round 5

Review boundary: the four launch-mistake classes approved in the recorded 16:55–16:57 exchange, under an **honest-mistake model**, not deliberate evasion. I reviewed revision 5 against the user’s words, decisions, process, current code, all supplied briefs and launchers, and the supplied PX8 specification.

Revision 5 materially improves the design. The commit check, tool-owned brief handoff, computed containment states, cutover boundary and final-environment evaluation point are now explicit. **Containment lifecycle and integration still prevent an unambiguous, workable specification.**

## Findings

1. **Blocking — the pre-PX8 containment acceptance rule neither establishes foreign ownership nor accommodates every permitted temporary root.**

   **Component/location:** containment producer and acceptance table, `docs/intent/pf.md:113–124`; P1 at `:95–99`.

   **Evidence:** `scripts/containment.sh:9–14` combines brief-path tokens with files found by an mtime scan. It does not identify the writer. A path beneath another run’s cwd, while that run overlaps the window, is not evidence that the other run wrote it. Nevertheless, revision 5 converts that result to `pass`.

   Computing this exception instead of typing an owner does not resolve the policy conflict: process rule 31 records the user’s instruction to fix foreign attribution rather than override a wrong result (`devrun-facts/px8/process.md:308`). The note provides no spike showing that its cwd-and-overlap predicate establishes ownership.

   There is also a correct-launch refusal: P1 permits an external temporary root such as `/private/tmp/pf-temp`. The old scanner excludes the slice worktree and row cwd, but not that run’s external TMPDIR. A legitimate retained temporary file there can therefore produce exit 1, fall outside every other run’s cwd, and block the next launch. The scanner’s whole-harness-directory exclusion hides some historical TMPDIR locations; it does not solve this general incompatibility.

   **After the fix:** define a pre-PX8 containment result that accepts legitimate writes to the run’s permitted temporary root without claiming ownership from overlap alone. Resolve any proposed owner exception against the recorded user policy through the PM. If the intended solution instead depends on PX8, the PM must settle that implementation-order choice explicitly; the spec author must not invent it.

2. **Blocking — abandoned/open runs still bypass P4 indefinitely.**

   **Component/location:** P4 and containment producer, `docs/intent/pf.md:107–115`.

   **Evidence:** P4 exempts running rows, and `seat-run-check` refuses to check them. Current recording can leave an actually completed run open: `anjirlib/core/seat_recorder.py:202–205` reports a failed database finish but continues. `seat_runs.py:83–87` already recognizes stale open rows. A killed recorder creates the same unresolved state.

   Revision 5 correctly prevents a check while the row is recorded as running, closing premature proof. It still supplies no distinction between a live parallel run and an abandoned row. The latter is consequently exempt forever and cannot acquire proof through the specified producer.

   PX8 does not automatically close this hole: its runner-death contract deliberately leaves rows active, with containment exit 2 (`devrun-facts/px8/2026-10-17-anjir-px8-design.md:80`). PF’s exemption must not turn that uncertainty into launch permission.

   **After the fix:** define authoritative handling and recovery for abandoned/open rows and failed completion recording, while retaining legitimate parallel starts. Missing completion must not become permanent exemption from containment.

3. **Blocking — the post-PX8 producer assumes a run-ID query that PX8 does not provide, and its result table remains phase-dependent without saying how.**

   **Component/location:** evaluation point and post-PX8 producer, `docs/intent/pf.md:79–83,124–125`.

   **Evidence:** PX8 §12 provides:

   `anjir containment --root ROOT --slice SLICE --stamp FILE`

   It selects all qualifying slice rows since the stamp, accepts zero selected seats, and exits 2 if any selected row is active (`devrun-facts/px8/2026-10-17-anjir-px8-design.md:228–230`). It has no named-run selector.

   Using a run-specific stamp with that interface is not equivalent to checking that run. A later parallel run can make the earlier ended run’s check return 2; an incorrectly positioned stamp can select zero seats and return 0.

   Furthermore, PX8 exit 1 means missing or failed enforcement evidence, not listed offending paths. The PF table’s owner-based exit-1 branch cannot remain applicable, and removing strays cannot repair a missing backend or failed self-test.

   **After the fix:** explicitly identify the PF-owned adaptation needed to obtain and verify evidence for exactly the named run, including its presence and completion. State the post-PX8 acceptance and recovery rules separately from the old scanner’s rules. Preserve PX8’s enforcement/report distinction; reports or owner annotations must never repair failed enforcement evidence.

4. **Blocking — the launch-input contract still contains an unobservable condition and leaves one PX8-supported harness undefined.**

   **Component/location:** launch inputs, `docs/intent/pf.md:87–91`.

   **Evidence:** `run_seat` receives argv and a stdin stream (`anjirlib/core/seat_recorder.py:61–65`), not the caller shell’s redirection syntax. It cannot generally determine whether an inherited descriptor was established by “a stdin redirect from the caller.” The supplied Pi launchers use `< /dev/null`; the Claude launcher redirects its brief. Thus “a stdin redirect … refuses” has materially different plausible implementations, including refusing the normal headless `/dev/null` form.

   Tool-owned Claude stdin removes the wrong-redirection risk without needing knowledge of shell syntax. The design should describe an observable descriptor/input policy rather than that syntax.

   Also, PX8 recognizes `claude`, `codex`, `pi` **and `opencode`** (`devrun-facts/px8/2026-10-17-anjir-px8-design.md:76,104–120`). Revision 5 specifies handoff only for the first three and universally requires a `--model` option. It does not define opencode handoff or explicitly decide its support boundary.

   **After the fix:** state how incoming stdin is handled in observable terms, including `/dev/null` and detached launches. Define the authoritative prompt/model contract for each supported harness, or explicitly identify a support restriction for PM resolution. Preserve the useful new rule that seat-run constructs the actual brief handoff; do not restore substring-based prompt validation.

5. **Minor — the required pre-spec application record is still absent from the note.**

   **Component/location:** revision 5 as a whole, especially its claim to answer R4-5; `docs/process.md` §2.12.

   **Evidence:** §2.12 requires the PM’s recorded-run application and refusal classification before the spec-author run. Revision 5 supplies a sensible historical cutover but no recorded application result or explicit statement that the necessary ledger evidence is unavailable. The supplied fact package contains brief replays, not a complete historical seat-run/containment replay.

   **After the fix:** before specification, record what was actually replayed, the refusal counts and required versus migration refusals, and which ledger outcomes could not be established. Do not fabricate historical containment evidence. This is a readiness checkpoint, not a demand to backfill exempt rows.

## Round-4 findings 1–8

| Round-4 finding | Revision-5 disposition |
|---|---|
| **1 — missing commit predicate** | **Closed at design level.** `--head` and actual-cwd HEAD-prefix comparison are restored (`:87,105–106`). This does not replace §2.12’s reviewed-artifact hashes. |
| **2 — actual brief/model binding** | **Partially closed.** Seat-run now owns Claude bytes and Pi/Codex prompt construction, and requires one matching model option. Incoming-stdin semantics and the supported-harness boundary remain unresolved: finding 4. |
| **3 — producer and completion lifecycle** | **Partially closed.** Per-run stamp/brief state, evidence storage and a post-completion producer are specified. Abandoned/open rows and exact post-PX8 run selection remain unresolved: findings 2–3. |
| **4 — containment acceptance/no override** | **Partially closed.** P4 explicitly requires `pass`; `fail`, errors and missing records no longer satisfy it. The computed owner exception and phase-specific result meanings remain unresolved: findings 1 and 3. |
| **5 — cutover and row-kind boundary** | **Closed for selection policy.** Only executed rows after an explicit install cutoff acquire the obligation; refusals and PM sessions are excluded. The historical application record remains outstanding: finding 5. |
| **6 — basis semantics** | **Closed at design level, subject to the stated machine prerequisite.** A basis must be an ended executed same-model row; first-of-kind has an existence predicate; comparison quality remains PM judgment. |
| **7 — authoritative evaluation point** | **Closed for placement.** Checks see final child environment/argv before spawn; after PX8 they run in the runner after area allocation. This does not close the separate containment-query incompatibility. |
| **8 — exact P1 language and bounded coverage** | **Closed in the note.** The exact exception, case rules, seven deferral substrings and bounded coverage are stated. Updating the template remains implementation work. |

## Scope and historical refusal assessment

The direction **stays on the user-approved goal**: checks live inside anjir at the launch action point, apply across PM harnesses, record refusals and have no PF override. The broader review of script-coverable rules remains explicitly owed rather than silently added to implementation scope. The latest approval supports moving inside seat-run; I do not require resurrection of the earlier external launcher.

The owner-based containment acceptance remains the substantive policy conflict. Resolving it is a PM responsibility, not a user decision I can supply.

### P1 — temporary root and brief language

I independently replayed revision 5’s literal text predicates over all **44 supplied briefs**:

- **31 refuse; 13 pass.**
- All **nine historical in-tree instructions** refuse: `px8-spec-1`, `so2-dev-fix9`, `so2-cr-3` through `so2-cr-8`, and `so2-qa-1`.
- The other **22 refusals** include correct external-root instructions, evidence-only TMPDIR mentions and continuation briefs.

Those 22 are restricted-format migration costs, not 22 additional temporary-root mistakes. The scanner expressly does not detect every differently worded temporary-root instruction.

### P2 — quota fit

Missing estimates and stale/non-OK readings would refuse the documented Sol quota mistakes. The historical Sol plan launch authorized by the user’s reset report would also refuse while its machine reading remained stale (`devrun-facts/launch-plan-px8-1.sh:3`). That is consistent with the later approved fresh-machine-only direction.

All five launchers contain fit reasoning, although none supplies the new numeric argument contract. Their migration refusal must not be reported as absence of historical estimation.

The actual machine interface remains a valid **blocking prerequisite to specification**, not a verified interface. Its confirmation must settle nonempty required-window coverage, account identity, compatible units and malformed/unavailable results.

### P3 — brief and commit

Stored-byte equality addresses the unstored-brief mistake, and the restored HEAD comparison addresses the wrong-copy-commit class. Tool-owned handoff substantially improves wrong-brief protection. Supplied launchers already perform HEAD, brief-hash and stored-copy checks; those safeguards are evidence of correct launches, not newly discovered mistakes.

### P4 — containment sequencing

A **post-install analogue** of ended CR10 without containment would block the following QA launch. The actual historical rows are deliberately exempt, so revision 5 must not claim to refuse them retrospectively.

Correct launches can still be blocked by legitimate external TMPDIR writes before PX8, or by applying PX8’s slice-wide query to an ended run beside a later active run. Conversely, abandoned open rows evade the obligation as written.

## Values available at the check point

- **P1:** child environment and brief bytes are owned/read inputs. Before PX8, TMPDIR is currently inherited; the note does not describe seat-run assigning it despite the template sentence saying it does. Missing-value behavior should be explicit.
- **P2:** model and ledger are available; quota is read directly. Actual account/window resolution depends on the pending machine contract.
- **P3:** expected HEAD is a new explicit input; actual HEAD and stored bytes are directly readable.
- **P4:** ledger selection and new per-run state are feasible inside seat-run. Reliable completion, foreign ownership and an exact PX8 run query do **not** follow merely from holding those inputs.

## Facts verified and limits

I read revision 5 and its intent record, PF decision rows, all four earlier reviews, the round-5 delta, the named code/scripts/template and process sections, all **44 briefs**, all **five launchers**, the C1 fact inventory, the quota proposal, and the relevant PX8 process/decisions and complete revision-4 specification.

I performed read-only inspection and an in-memory text replay. I wrote no files, made no Git writes, used no network, and ran no anjir command, seat or test suite.

I could not verify historical filesystem boundaries, inherited account profiles, live quota, actual machine output or VPS credential availability, historical run-to-stamp associations, historical ownership/containment results, or runtime PF/PX8 behavior. The supplied material does not contain a complete historical ledger replay.

blocking: containment attribution and completion recovery remain unsound, the post-PX8 run-check interface is undefined, and the harness/stdin contract still has ambiguous or unavailable inputs.