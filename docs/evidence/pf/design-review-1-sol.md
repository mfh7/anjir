# PF design note review (Sol) round 1

Review boundary: the four launch-mistake classes declared in `docs/intent/pf.md`, their correspondence to the recorded briefs and launchers, and the proposed standalone/PX8 contracts. This is an honest-mistake review, not a hostile-launcher security review. I have not treated every rule in §2.22 as additional PF scope.

## Findings

1. **Blocking — C2 checks for a reading, not whether the proposed work fits the quota.**  
   **Location:** `docs/intent/pf.md:54-63`, launcher contract and C2.

   **Evidence:** C2 requires a matching lane, `state=ok`, and a sufficiently recent `read_at`. It never requires remaining quota, a comparable-run reference, or a conclusion that the estimate fits. `estimate=<text>` can carry arbitrary text. A fresh, successfully obtained reading at 100% usage can satisfy the stated predicate unless the as-yet-undefined `state=ok` happens to mean something stronger.

   The user’s requirement is explicitly to estimate whether the remaining quota is sufficient: `devrun-facts/px8/decisions.md:372`. Rule 51 requires estimated cost **and remaining quota**, with a comparable recorded run as the estimate’s basis (`devrun-facts/px8/process.md:328`). Today’s launchers contain useful examples: `launch-dr-px8-1.sh:3-4` records both a monetary estimate and its comparison basis; `launch-plan-px8-1.sh:3` records a time estimate rather than an automatically comparable quota amount.

   **After the fix:** state unambiguously what PF mechanically verifies and what remains PM judgment. A launch must not pass merely because its reading is fresh and its estimate field is nonempty. If numeric fit enforcement, units, or margins require a product decision, put that question to the PM rather than leaving the spec author to invent it.

2. **Blocking — C2 assumes a machine-output contract that the supplied user draft does not establish.**  
   **Location:** `docs/intent/pf.md:17-18,61-63,77,88-89`.

   **Evidence:** The supplied `devrun-facts/2026-10-18-capacity-output-proposal.md` is a draft human-output proposal. It does not define `--machine`, `state=ok`, `read_at`, machine lane identifiers, account selection, or machine failure behavior. Its §2 defines staleness using both reading age and an expired reset, and distinguishes API, harness, probe, rollout, and unknown sources. PF instead introduces a 30-minute rule without explaining how that interacts with those states.

   Existing `scripts/capacity.sh:6,66-83` names the OpenAI section `codex`, whereas PF names it `chatgpt`; the equivalence needs an explicit interface mapping. The current script does not implement `--machine`.

   **After the fix:** retain the user-approved prerequisite order, but identify the machine schema as pending confirmation rather than an evidenced contract. Before specification, obtain or record the prerequisite’s actual lane/window/account/source/state/time contract, including expired resets, multiple limiting windows, unavailable readings, and future timestamps. Resolve the listed VPS-`dev` feasibility unknown with a PM spike or an explicitly agreed blocking prerequisite; do not pass it silently to the spec author.

3. **Blocking — C2 does not bind the quota evidence to the account actually launched, and its user-report alternative has no usable reference or validity rule.**  
   **Location:** `docs/intent/pf.md:54-63`.

   **Evidence:** `account=<a|b|->` is declared, but C2 only compares lanes. In `devrun-facts/launch-pr-px8-1.sh:3`, the reading is explicitly for Claude B; line 14 does not explicitly set `CLAUDE_CONFIG_DIR`. It therefore depends on inherited profile selection, which cannot be established from this launcher alone. PF’s stated check would not detect an A/B mismatch.

   For `source=user`, the declared fit line has no field naming a decision row, although C2 requires it to “name” one. There is also no expiry, supersession, or report-time rule. The legitimate example is the user’s “Sol sudah reset, bisa dipakai” report (`devrun-facts/px8/decisions.md:375`, `launch-plan-px8-1.sh:3`), not an indefinitely reusable assertion.

   **After the fix:** define how the launched account/profile is obtained and matched to the reading, and how a user-report reference identifies a specific, applicable, still-valid report. Preserve the documented user-report path without making an old report a permanent quota bypass.

4. **Blocking — C1’s replay is incomplete, and its interpretation of brief text is not yet a deterministic check.**  
   **Location:** `docs/intent/pf.md:58-60,88`.

   **Evidence:** The note reports eight bad briefs. The supplied set contains **nine individual brief files with affirmative in-checkout test-TMPDIR instructions**:

   - `px8-spec-1.md:6,15`;
   - `so2-dev-fix9.md:7`;
   - `so2-cr-3.md:5` through `so2-cr-8.md:5`;
   - `so2-qa-1.md:4,9`.

   The spike itself lists the omitted Fix 9 path. `so2-dev-fix9b.md:5` subsequently corrects that instruction to a sibling directory. Several continuation briefs expressly retain earlier briefs except where overridden, so examining historical instructions without effective-brief precedence can incorrectly reject a corrected continuation.

   Conversely, the corrected PX8 spec briefs contain both a valid absolute `TMPDIR=` and the prohibition “never set TMPDIR inside the copy” (`px8-spec-2.md:6`, similarly revisions 3, 3b and 4). `px8-plan-1.md:7` and `px8-dr-1.md:5` use `TMPDIR:` rather than `TMPDIR=`. Neither a literal assignment scan nor a blanket keyword/path scan establishes the intended behavior.

   **After the fix:** decide the supported declaration/prose forms, relative-root precedence, negation/reference handling, and continuation handling. Correct the replay count and finish the false-positive/false-negative replay before specification, with expected outcomes and reasons. The nearest-existing-parent rule is useful and should remain; it does not solve extraction of the intended path.

5. **Blocking — C3 has no defined record producer or lifecycle, and its timestamp predicate can reject the normal launch order or accept an inadequate check.**  
   **Location:** `docs/intent/pf.md:64-65`, C3.

   **Evidence:** `scripts/containment.sh:1-14` returns a result but creates no PM completion record. `scripts/gate.sh:54-69` saves containment output as part of a gate report; neither interface defines the C3 record.

   Process §2.6 requires containment **after the preceding run and before touching the next stamp**. Today’s launchers touch their new stamp immediately before launch: `launch-plan-px8-1.sh:13-15`, `launch-pr-px8-1.sh:12-14`, and `launch-qa-so2a-1k.sh:11-13`. If preflight runs after that touch, the valid preceding containment record is older than the stamp. If it runs before it, “newer than the last run-start” alone does not prove that the check happened after the preceding run finished. The launchers also use both `run-start` and per-run names such as `run-start-cr10` and `run-start-qa1`.

   **After the fix:** define the record’s producer, location, successful/error outcome, project/slice/run or stamp identity, and launch ordering. Specify first-run behavior and concurrent/per-run stamps. Demonstrate that the missed post-CR10 containment described by rule 53 is refused, while the required successful sequence is accepted.

6. **Blocking — C3 retirement and C4 migration overstate what PX8 replaces.**  
   **Location:** `docs/intent/pf.md:19-20,64-67`.

   **Evidence:** PX8 revision 4 §4 (`devrun-facts/px8/2026-10-17-anjir-px8-design.md:96`) owns stored-brief byte equality and immediate hash validation. It does **not** require the copy’s HEAD to equal a launcher pin. Moving all of C4 into `seat-run --brief` would therefore lose the HEAD predicate.

   PX8’s enforcement/self-test makes containment prevention reliable, but it does not itself prove that the PM performed the required post-run containment query and read the denials. PX8’s replacement process text still requires that sequence (`:290`). Retiring C3 merely because sandbox enforcement exists loses the “skipped containment check” protection PF declares.

   **After the fix:** provide an explicit before/after ownership table for each predicate. Keep the HEAD check assigned somewhere or obtain a scope decision removing it. Distinguish replacement of the old filesystem scan from replacement of PM check-sequencing evidence; identify any accepted gap rather than calling it covered by PX8.

7. **Blocking — the launcher contract is not yet a static, portable data contract, and the later `seat-run` caller has no specified way to supply it.**  
   **Location:** `docs/intent/pf.md:52-56,68-73`.

   **Evidence:** All five supplied launchers use dependent assignments such as `s=...; d=$s/...; tag=...`; TMPDIR is supplied inline to `env`, and brief, log, model and commit values occur in command arguments or guard expressions rather than the promised named variables. Two fit lines also have trailing parenthetical commentary (`launch-dr-px8-1.sh:3`, `launch-pr-px8-1.sh:3`). Three launchers use `# fit check`, not `# fit:`.

   POSIX `sh` can read a deliberately restricted data grammar, but “shell variables the script can read” does not say whether quoting, variable references, multiple assignments, duplicate declarations, command substitutions, or inherited values are supported. Sourcing the launcher would execute it and violate the stated requirement.

   After PX8, the executable request contains recognized harness argv and structured metadata, not the originating launcher filename or its comments (PX8 spec §3, `:74-76`). It also replaces TMPDIR with its assigned run area. Simply saying `seat-run` calls `pm-preflight.sh LAUNCHER` leaves a missing input path and an unclear effective TMPDIR.

   **After the fix:** choose a non-executing, restricted grammar and define how its values correspond to the actual launch. Exact variable names can remain spec detail, but supported expansion and authoritative-value rules cannot be implicit. Define how direct `seat-run` invocations provide the required fit/launch metadata, how missing metadata refuses, and which TMPDIR PF checks after PX8. Require Mac and VPS parser evidence without executing a launcher.

8. **Minor — the note blurs stored-brief identity, reviewed-input integrity, and coverage of the cited rules.**  
   **Location:** `docs/intent/pf.md:6-7,13,66-67`.

   **Evidence:** Byte equality to any stored file plus a matching checkout HEAD does not establish that a brief was reviewed, that a reviewed artifact remains unchanged in a dirty copy, or that an old scope section was not copied into a new brief. The current launchers separately hash their brief; plan/spec/intent inputs are separately guarded in `launch-plan-px8-1.sh:8-11` and `launch-pr-px8-1.sh:8-10`. Process §2.12 requires the reviewed-artifact hash guards.

   Rules 45 and 48 also cover banned commands/monitoring, refresh-profile preservation, recorded timestamps, PATH ordering, and stale scope content (`devrun-facts/px8/process.md:322,325`). C1-C4 do not enforce most of those properties.

   **After the fix:** narrow the plain-words claim to the identity properties actually checked, preserve existing reviewed-input hash obligations, and name which clauses of the cited rules PF replaces. Do not retire an entire multi-part rule because one clause is covered.

## Facts verified

- D1’s in-product placement and D3’s order faithfully reflect the user’s 16:01 and 16:05 words. The note correctly limits 16:05 approval to order/scope, not launches, installations or merges.
- A shell-invocable product script is consistent with the user’s cross-harness requirement. Choosing POSIX `sh` is an implementation choice supporting that requirement, not evidence that the undeclared launcher grammar is already portable.
- I read all **44** supplied brief files and all **five** launchers. The C1 historical error set is nine files as listed above; continuation files must be distinguished from independent complete briefs.
- C1, if it recognizes the specified forms and resolves relative roots correctly, would reject the PX8 spec-1 and SO2 QA in-checkout TMPDIR mistakes even when the launcher TMPDIR is outside the checkout.
- The nearest-existing-parent check addresses a real weakness in today’s launchers: their direct `git -C <tmp>` checks can fail merely because the directory does not yet exist.
- A literal `# fit:` requirement would reject three of the five historical launchers on format alone. That is not proof they lacked fit reasoning: all five contain estimate/quota commentary. The revised contract needs to distinguish deliberate migration failures from substantive quota failures.
- C4’s stored-byte predicate addresses rule 42’s unstored-brief mistake. PX8 explicitly owns that predicate, but not the launcher commit pin.
- The user’s supplied quota evidence establishes account-level ChatGPT coverage of Sol via Pi; a separate Sol lane is unnecessary.
- No implementation, seat, network access, installation or test suite was run, and I made no intentional file or Git writes.

## Could not verify

- Live historical temporary-directory existence, repository boundaries, launch outcomes, actual inherited account profiles, or contemporaneous quota amounts. Those paths are outside this review copy and were not accessed.
- A complete dynamic refusal count for C1-C4: PF is not implemented, its parsing/record contracts are incomplete, and the supplied package has no complete containment-record/run ledger replay.
- Any actual `capacity.sh --machine` output/schema or its credential availability as VPS user `dev`.
- Mac/VPS execution portability of the proposed parser or later integration; neither exists in this tree.

blocking: quota-fit semantics, C1 interpretation/replay, containment sequencing, and the standalone-to-PX8 contracts need resolution before specification.