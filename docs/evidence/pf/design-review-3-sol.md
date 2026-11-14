# PF design note review (Sol) round 3

Review boundary: the four repeated launch-mistake classes in the intent record, under an **honest-mistake model**, not deliberate evasion. I reviewed revision 3 afresh against the user’s recorded words, decisions, process, supplied briefs and launchers, current code, and PX8 revision 4.

## Findings

1. **Blocking — becoming the launcher does not yet bind the checked brief and model to the harness’s actual inputs.**

   **Location:** `docs/intent/pf.md:64-70`, C2 and C4 at `:78-91`.

   **Evidence:** PF constructs the recorder’s arguments, cwd and environment, but appends independently supplied **harness argv** unchanged. Nothing requires the harness model to equal PF’s `--model`, or makes the checked `--brief` the harness’s input.

   This is an ordinary copy-and-edit risk demonstrated by `devrun-facts/launch-plan-px8-1.sh:15`: recorder model, Pi model and the prompt’s brief path are separately supplied. The Claude launcher instead redirects a brief onto stdin (`launch-pr-px8-1.sh:14`). Current `seat_recorder.py:156-159,181-184` removes specified environment variables and spawns the supplied command; its recorded model does not configure that command.

   Revision 3 therefore binds some values, but not all values covered by “checked values are the executed values.” A stale Pi `--model` or prompt path can still pass the checks.

   **After the fix:** define one authoritative handoff for the actual brief and harness model, including refusal of conflicting independent values. Preserve the intended account/profile binding as well. The spec author must not have to decide whether PF constructs harness arguments, validates a restricted invocation, or leaves these properties unenforced.

2. **Blocking — PF cannot associate its state with the recorder’s generated run ID by executing the lifecycle described.**

   **Location:** `docs/intent/pf.md:67,92-95`, data flow at `:103-104`.

   **Evidence:** PF must create state and touch a stamp before `exec`, yet the state directory is keyed by a run ID generated later inside `seat_runs._start` (`anjirlib/core/seat_runs.py:105-112`). After `exec anjir seat-run`, the PF shell no longer exists to read the start line and link that directory.

   Nor is the run ID reliably the first output line: `seat_recorder.py:140-151` can print override/gap diagnostics before the start line at `:181`. There is no current recorder interface accepting PF’s state association.

   **After the fix:** specify a feasible pre-PX8 association mechanism, including exclusive per-invocation state, refusal/spawn failures, interruption, and how `record-containment RUN_ID` finds that state. Keep any required recorder change explicit against the approved “PF script and tests, integration after PX8” boundary; an unresolved scope question belongs to the PM.

3. **Blocking — C3’s ledger selection improves predecessor discovery, but still admits premature proof and misses failed completion recording.**

   **Location:** `docs/intent/pf.md:86-88,92-108`.

   **Evidence and cases:**
   - **First run:** an empty, successfully read project/slice ledger can legitimately pass. “No ended row,” however, also includes a slice containing only open rows.
   - **Parallel runs in one slice:** skipping genuinely running rows permits parallel starts; requiring every ended row prevents accidentally naming an older predecessor. These are improvements.
   - **Two slices in parallel:** project-plus-slice selection separates their obligations logically, assuming both launch and later commands resolve the same ledger and operator state.
   - **Ended row without containment:** C3 correctly refuses it.
   - **Run ended but ledger finish failed:** it remains an open row and is skipped indefinitely. Current code explicitly permits this outcome: `seat_recorder.py:199-203` reports a failed `finish` and continues; `seat_runs.py:91-95` recognizes stale open rows.
   - **Premature containment:** neither producer nor judge is required to wait for `ended_at`, or to prove the record was produced after completion. A zero-exit check recorded during a running seat can satisfy C3 after that seat ends.

   The generic “missing ledger row exits 2” sentence does not explain how an entirely absent row is discovered, or distinguish an empty first-run history from missing expected history.

   **After the fix:** require completed-run proof to be produced after authoritative completion, distinguish live from abandoned/open or missing run state, and define project/ledger/operator-root resolution consistently. State the recovery behavior without treating an unrecorded completion as a running seat forever.

4. **Blocking — containment judgment is contradictory and can make an error satisfy the launch gate through the `fail` branch. It also restores a prohibited owner override.**

   **Location:** `docs/intent/pf.md:86-88,95-99`.

   **Evidence:**
   - “Refuses `pass` unless exit was 0” contradicts the next clause allowing exit 1 to receive `pass` with path owners.
   - Exit 2 cannot be judged `pass`, but C3 also accepts **`fail` with a closing note**. No rule prevents an exit-2 record from taking that route and making the next launch pass. This is not a relabeled pass, but it is operational fail-open unless “closing” has substantive conditions.
   - The owner-reason path is an override in behavior, regardless of the absence of an override flag. `docs/process.md` rule 31 (`:308`) records the user’s instruction to fix foreign-file attribution, not override it. The same rule is in `devrun-facts/px8/process.md:308`.
   - After PX8, exit 1 means missing/failed enforcement evidence, not a list of foreign paths; exit 2 includes active runs. PX8 §12 and §15 expressly make those blocking and reports informational. Merely changing the producer’s argument list does not define the corresponding judgment transition.

   **After the fix:** give one consistent, phase-specific result/judgment acceptance table. An unreadable, incomplete, premature or erroneous check must not satisfy C3 through either verdict. Define what genuinely closes a failed run and what evidence is required. Any proposed departure from the user’s no-owner-override policy must go to the PM as a product question, not be inferred from the older §2.6 text.

5. **Blocking — the quota fallback is clearer, but its authorization, account applicability and validation contract remain insufficiently defined.**

   **Location:** `docs/intent/pf.md:65,78-85,115-116`.

   **Evidence:** Revision 3 correctly removes the stale-reset deadline and explicitly makes user-source fit PM judgment. However, its mechanical evidence requirement remains any verbatim sentence in a today-dated decision row naming the lane. It does not require that the sentence actually reports quota availability or authorizes use, or applies to the selected account.

   The legitimate evidence is specific: “Sol sudah reset, bisa dipakai” at 15:32 WIB (`devrun-facts/px8/decisions.md:375`). That supports the historical fallback; it does not establish a general five-hour reusable authorization for every sentence mentioning a lane.

   The quote’s time/reference identity and timezone remain unspecified. `--user-quote` is absent from the declared argument list. `--basis` and `--reading` remain arguments without acceptance semantics; the previous comparable-run/first-of-kind contract has disappeared. C2 also says only “within 30 min,” losing the explicit rejection of future readings, and leaves mixed-window states unclear.

   **After the fix:** the PM must settle the fallback’s intended authority and applicability, including account, reference/time identity, supersession and fit statement. Distinguish PM design choices from user authorization. Retain an unambiguous comparable-run obligation and define invalid/future readings and unavailable/mixed window results. The spec author must not invent these policies.

6. **Blocking — the claimed historical containment migration cannot be performed from the state the design defines, and the required replay is incomplete.**

   **Location:** `docs/intent/pf.md:92-95,127-129`.

   **Evidence:** New `record-containment RUN_ID` obtains root, copy, stamp and run-only brief directory from PF’s per-run state. Historical rows did not launch through PF and therefore have no such state. Current `seat_runs` rows contain cwd/log/start/end but no stamp or brief association (`anjirlib/core/seat_runs.py:105-124`). The supplied launchers also reuse or vary stamps.

   Consequently, “record and judge the open ended rows once” is not an executable migration instruction. C3’s **every ended row** predicate is not limited to today’s rows either.

   The supplied `c1_replay.py` and `replay-c1-rev3.txt` contain C1 text classification only. They contain no C4 comparison or C3 ledger replay, per-row containment outcome, or historical state reconstruction. The note’s sentence that no run has a new-form record is not that replay.

   **After the fix:** define an honest, evidence-backed cutover/migration policy without fabricating historical stamps or successful checks. Record the promised C3/C4 outcomes before the spec-author run, or explicitly identify unavailable evidence and resolve its consequences. The PM, not the spec author, owns that prerequisite.

7. **Minor — the C1 replay supports the reported counts, but not an exact, fully decided acceptance language.**

   **Location:** `docs/intent/pf.md:73-77,117,127-129`; `devrun-facts/c1_replay.py`.

   **Evidence:** I independently reproduced **44 files, 31 refusals, 13 passes, nine original errors caught and 22 migration refusals**, using only files in this copy.

   The helper nevertheless differs from the literal rule: it uses `line.strip() == EXEMPT`, while the note requires an exactly equal line. Its seven case-insensitive deferral substrings are supplied by the helper, whereas the note delegates the fixed list to the spec. No supplied brief exercises the exception-whitespace difference.

   These results establish the historical text classification, not detection of every possible temporary-root instruction or filesystem validation of historical roots. For example, the four keywords alone do not prohibit every prose instruction naming a scratch directory.

   **After the fix:** decide whether whitespace normalization and the helper’s exact phrase list are normative, align replay with that decision, and describe the scanner’s actual coverage rather than an unrestricted “no temporary root” guarantee.

## Round-2 findings 1–7

| Round-2 finding | Revision-3 disposition |
|---|---|
| **1 — checked metadata versus executed command** | **Partially closed.** PF now owns recorder argv/cwd/environment, but actual harness model and brief remain independent: finding 1. |
| **2 — contradictory header grammar** | **Old grammar made moot.** Arguments remove its space, header/body and lane-spelling contradictions. The new command still needs the quota input semantics identified in finding 5. |
| **3 — user-report quota semantics** | **Partially closed.** Stale/unknown fallback and PM-judged fit now match the historical use better. Authorization/reference/account questions remain: finding 5. |
| **4 — predecessor and run association** | **Partially closed.** Ledger selection removes the launcher-supplied predecessor sentinel and supports multiple ended predecessors. State association and incomplete-run handling remain: findings 2–3. |
| **5 — containment producer and safe judgment** | **Partially closed.** Producer inputs and missing/exit-2 pass prohibition are stated, but lifecycle, alternate acceptance and forbidden override issues remain: findings 3–4. |
| **6 — post-PX8 `area` contradiction** | **Closed at design-boundary level.** PF checks the allocated run area before spawning; no pre-authored area path or `tmpdir:` field is required. |
| **7 — replay ownership and identity overclaim** | **Partially closed.** PM ownership and the before-spec checkpoint are consistent; plain words now correctly claim stored-byte identity. C1 counts are evidenced, but C3/C4 replay is not: findings 6–7. |

## Authority and prerequisite conclusions

- **D4–D7:** numeric fit margins, a restricted self-contained brief format, retained predicate ownership, and making PF the launcher are plausible **PM technical choices within PF’s approved purpose**, not additional user decisions. The 16:05 approval remains order/scope approval, not authorization to launch, install or merge.
- That scope does **not** establish the fallback’s general five-hour authorization semantics or permit reversing the recorded prohibition on foreign-owner containment overrides.
- D6 correctly retains C3 and the HEAD pin while transferring stored-brief equality to PX8. PX8 §4’s “No scan of other brief paths” does not supply PF’s C1 scan.
- **`capacity.sh --machine` is explicitly a prerequisite**, owned by the user, with the requested schema labeled unconfirmed and specification held for the user’s report (`docs/intent/pf.md:123-126`). This is correctly stated. Current `scripts/capacity.sh` does not implement that interface.

## Facts verified and limits

I read all 44 supplied briefs, all five launchers and their fit commentary, both previous reviews, the revision delta, the replay helper/output, the quota proposal, relevant PX8 decisions/process/specification, and the named current code/template files. The C1 replay catches the nine affirmative historical in-tree instructions; the remaining refusals include corrected external-root instructions, evidence descriptions and continuation briefs.

I ran only read-only inspection and an in-memory static replay. I did not execute the supplied helper with its outside-copy paths, run anjir or any seat, run tests, access the network, or make file/Git changes.

I could not verify historical filesystem boundaries, live quota/account state, ownership of historical writes, a historical run-to-stamp mapping, actual machine-output schema/VPS availability, or runtime portability and post-PX8 integration. PF is not implemented here.

blocking: actual harness-input binding, feasible run-state association, completion-aware containment sequencing, fail-closed judgment, quota fallback authority, and historical cutover/replay remain unresolved.