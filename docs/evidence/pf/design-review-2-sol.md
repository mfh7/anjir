# PF design note review (Sol) round 2

Review boundary: the four repeated launch-mistake classes in the intent record, under an **honest-mistake model**, not deliberate launcher evasion. I reviewed revision 2 as a whole against the user's recorded words, the PF decision rows, process requirements, supplied launchers and briefs, current code, and PX8 revision 4.

## Findings

1. **Blocking — appearing in the launcher body does not bind the checked metadata to the command executed.**  
   **Component/location:** launcher contract, `docs/intent/pf.md:69-78`; later integration at `:109-112`.

   **Evidence:** PF only requires `copy`, `brief`, `tmpdir`, and `model` to appear verbatim somewhere in the body. A stale assignment, guard, diagnostic, or comment can satisfy that predicate while the actual invocation uses a different value. This is an ordinary copy-and-edit mistake, not hostile evasion. The five supplied launchers illustrate the distinction: values occur in guards, dependent assignments, environment assignments, recorder arguments, harness arguments, and prompts. For example, `devrun-facts/launch-plan-px8-1.sh:4-15` supplies the model separately to the recorder and Pi, and supplies the brief through a prompt path.

   Merely adding `--pf FILE` later does not establish that the request being spawned corresponds to that file. The supplied PX8 spec §3 uses structured argv, cwd, model, environment and brief metadata; those are stronger authoritative inputs than substring occurrence.

   **After the fix:** specify one authoritative, non-executing contract that binds the checked cwd, effective temporary root, actual brief input, recorder/harness model, account, slice and stamp sequence to the launch. A stale value elsewhere in the file must not make a mismatched invocation pass. This does not require accepting arbitrary shell syntax.

2. **Blocking — the header grammar contradicts its own permitted values.**  
   **Component/location:** launcher grammar, `docs/intent/pf.md:69-77`; post-PX8 temporary-root form at `:110-112`.

   **Evidence:**
   - Every VALUE forbids spaces, but the permitted user-source value is `user:<YYYY-MM-DD HH:MM>`, which necessarily contains one.
   - `tmpdir` must be absolute, but later it may be `area`.
   - “Each key exactly once” includes `basis_reason` in the described key set, although that key is conditional on `basis=none`.
   - `lane` lacks a single declared spelling for OpenAI: C2 calls it `chatgpt`, while the prerequisite lists `codex`.
   - The note says PF reads “only these lines,” then requires inspection of the body.

   A restricted comment header can be parsed with POSIX `sh` without sourcing the launcher. The problem is not shell capability: no parser can accept the required user-report form while also enforcing the stated no-space rule.

   **After the fix:** give one consistent accepted language, including conditional keys, lane identifiers and phase-specific temporary-root values. Distinguish parsing the metadata from inspecting or constraining executable launch text. Include non-executing Mac/VPS parser evidence before treating portability as demonstrated.

3. **Blocking — the user-report path neither establishes quota fit nor preserves the evidenced legitimate fallback.**  
   **Component/location:** C2 and D4, `docs/intent/pf.md:89-97,130-131`.

   **Evidence:** The capacity branch now has a numeric fit predicate. The user branch instead requires a dated decision row quoting the user and a launch before a machine-reported reset. It does not require that the quotation concerns this lane/account, reports available quota, remains applicable, or supports the estimate. A quotation's existence is not a fit check.

   Conversely, the legitimate historical fallback was needed precisely because the machine reading was stale: `devrun-facts/px8/decisions.md:375` records “Sol sudah reset, bisa dipakai,” while `devrun-facts/launch-plan-px8-1.sh:3` records a machine reset already in the past. Applying the proposed earliest-reset rule to that available reading rejects the user-authorized fallback. An unknown reset (`-`) has no defined treatment either.

   The supplied decision table dates rows by day; the user's precise time appears in the Basis text. “A decision row … dated that time” does not identify an unambiguous reference or its timezone.

   **After the fix:** the PM must settle what a user report establishes: quantitative quota evidence, explicit permission to use a lane despite unavailable machine evidence, or another clearly defined case. Specify applicable lane/account, reference identity, time bounds, supersession, missing/stale reset handling, and the fit obligation for that branch. Do not silently infer a numerical reading or permission lasting until reset from an arbitrary quotation.

4. **Blocking — C3 trusts the predecessor supplied by the same launcher whose missed sequencing it must detect.**  
   **Component/location:** C3, containment record identity and data flow, `docs/intent/pf.md:71-72,98-108,116-118`.

   **Evidence:** C3 skips its check for `prev_stamp=none`, without requiring that this really is the slice's first run. Otherwise it checks the named predecessor, without establishing that it is the actual preceding run. An accidentally retained `none` or older predecessor therefore permits the same missed post-CR10 check the note claims to prevent.

   Records are keyed by stamp filename, but real launchers reuse `run-start`: both `devrun-facts/launch-plan-px8-1.sh:13` and `launch-pr-px8-1.sh:12` touch that name. Others use per-run filenames, such as `launch-cr-so2a-10k.sh:11`. Current recorder rows contain run IDs and timestamps but no stamp association (`anjirlib/core/seat_runs.py:105-124`). `record-containment SLICE STAMP` has no defined way to obtain the correct run ID.

   The new ordering—check before touching the next stamp, record after the preceding row ends—is an improvement. It is insufficient without authoritative predecessor/run association.

   **After the fix:** define project/operator-root/slice/run identity, how a stamp is associated with one invocation, how the true predecessor is found or verified, and how first-run status is established. Reused stamp names must not reuse or overwrite another run's proof accidentally. Demonstrate separate chains for two slices, and explain same-slice overlapping runs with per-run stamps rather than assuming one linear predecessor always suffices.

5. **Blocking — the containment producer does not yet define executable inputs or safe result handling, especially across PX8.**  
   **Component/location:** `record-containment`, record format, C3 and D6, `docs/intent/pf.md:63-68,98-112,122-123`.

   **Evidence:**
   - Current `scripts/containment.sh:1-8` needs ROOT, SCRATCH, STAMP and BRIEFS_DIR. `record-containment SLICE STAMP` does not specify how it obtains the correct root, detached scratch copy and run-only brief directory. Process rule 10 specifically requires the run's own brief directory (`devrun-facts/px8/process.md:287`).
   - The record stores `exit=`, but C3 only requires `verdict=pass`. There is no rule preventing `judge-containment … pass` after exit 2, missing output, or an incomplete record. The general fail-closed paragraph does not resolve this explicit acceptance predicate.
   - The old scanner finds foreign writes under shared temporary/parent directories (`scripts/containment.sh:11-14`). Parallel tracks can therefore produce exit 1 for an otherwise correct run. PF neither defines how that result can be judged nor states the resulting operational limitation.
   - PX8 changes the shell interface to `containment.sh ROOT SLICE STAMP`, removes the filename/mtime scan and owner override, and makes enforcement determine the exit while denial records remain informational (supplied PX8 spec §§12 and 15). Keeping C3 is appropriate, but its producer must change with that interface.

   **After the fix:** define the producer's inputs and record lifecycle for the shipped PF phase, including run-only brief selection, errors, incomplete records and judgment. A check error must never become usable pass evidence. State what happens to legitimate parallel launches before PX8 without inventing an owner override forbidden by the user's recorded policy. Give the later producer adaptation explicitly, preserving PX8's enforcement/report distinction.

6. **Blocking — the post-PX8 `area` alternative is incompatible with unchanged C1.**  
   **Component/location:** C1 and later integration, `docs/intent/pf.md:80-83,109-112`.

   **Evidence:** C1 requires an absolute header temporary-root path and an identical absolute `tmpdir:` brief field. Component 5 permits the header sentinel `area`, but does not explain how C1 resolves it or what the brief contains. PX8 allocates a unique run area and overwrites TMPDIR during runner processing (supplied PX8 spec §§3 and 14).

   Consequently, the advertised `area` path cannot pass C1 as written, while pre-authoring the exact allocated path requires an allocation/input sequence the note does not define.

   **After the fix:** state which effective path C1 checks after allocation, how the header and brief refer to it, and where that check occurs before spawning. Later-slice implementation details may remain later, but the ownership boundary must not prescribe contradictory predicates now.

7. **Minor — the replay remains assigned inconsistently, and the note still overclaims reviewed-brief identity.**  
   **Component/location:** `docs/intent/pf.md:7,85-88,142`.

   **Evidence:** Lines 85–88 require replay **before** specification; line 142 assigns it to the spec author. Process §2.12 requires the PM's recorded-run check before the spec author's run. The supplied spike is a temp-mention inventory, not revision 2's full acceptance replay.

   My static replay found that **all 44 supplied briefs lack the newly required lowercase `tmpdir:` field**, so all 44 refuse as written; 27 also contain a banned keyword. This is useful migration evidence, not proof that all 44 contained the original mistake.

   Also, C4 checks byte identity with stored text, not that the brief itself was reviewed. The narrower mechanical/judgment discussion and preserved reviewed-input hashes correctly explain that distinction, but the plain-words claim remains unchanged.

   **After the fix:** record the replay outcome before authoring begins, with deliberate migration refusals distinguished from original errors, and make the checkpoint/owner wording consistent. Replace “stored, reviewed” with the identity property actually enforced.

## Round-1 findings 1–8

| Round-1 finding | Revision-2 disposition |
|---|---|
| **1 — quota fit absent** | **Partially closed.** Numeric estimates, units, comparison basis and capacity-branch fit are now specified; estimate realism correctly stays PM judgment. The user-report branch still lacks equivalent fit semantics: finding 3 above. |
| **2 — assumed machine schema** | **Closed as a prerequisite-status correction.** Lines 137–141 explicitly call the schema a request, not confirmed output, require VPS `dev` availability, and hold specification for the user's completion report. This does not verify the interface; that prerequisite remains outstanding. |
| **3 — account binding/user report** | **Partially closed.** Explicit Claude profile selection is required, correctly rejecting the supplied profile-implicit plan-review launcher. Static effective-command binding and the user-report reference/validity path remain unresolved: findings 1–3. |
| **4 — C1 extraction/replay** | **Partially closed.** The nine-file count is corrected; a single field and blanket keyword refusal remove the earlier negation ambiguity. Migration refusals are expressly accepted. The replay checkpoint remains inconsistent, and continuation detection is not fully specified: “still holds except where this file changes…” in the supplied continuations is not one of the three literal phrases listed. Clarify whether those phrases are examples or the entire machine predicate. |
| **5 — containment lifecycle/order** | **Partially closed.** A producer, judgment command, record format, first-run sentinel and improved ordering are introduced. Authoritative run/stamp association, predecessor validation, producer inputs and error/concurrency behavior remain unresolved: findings 4–5. |
| **6 — PX8 migration overclaim** | **Closed for predicate ownership.** C3 and the HEAD pin stay in PF; only stored-brief byte equality transfers. That matches PX8. Producer cutover and effective-area compatibility still need the separate fixes above. |
| **7 — static launcher/later input contract** | **Partially closed.** A non-sourced comment grammar, explicit `--pf FILE` and missing-metadata refusal are useful choices. Grammar contradictions and substring-only command binding remain blocking: findings 1–2 and 6. |
| **8 — identity/integrity/rule coverage** | **Mostly closed.** Lines 55–59 narrow rule coverage, and C4 preserves reviewed-artifact hash guards. The remaining “reviewed brief” plain-words overclaim is minor, finding 7. |

## Facts verified

- **Scope and authority:** D1–D3 reflect the user's cross-harness requirement, in-product placement and approved order. The 16:05 statement is not launch, installation or merge approval.
- **D4–D6:** choosing a fit margin, a restricted brief format and predicate ownership is within the proposed PF mechanical-design scope as **PM decisions**, not user quotations. D5's deliberate migration cost and D6's retained sequencing/HEAD checks are consistent with that scope. D4's user-report validity policy is not established by the user's words and does not yet implement the evidenced fallback correctly; it needs the PM resolution in finding 3.
- **Historical temporary-root errors:** the nine affirmative in-tree instruction files are `px8-spec-1`, `so2-dev-fix9`, `so2-cr-3` through `so2-cr-8`, and `so2-qa-1`.
- **Static C1 replay:** all **44/44** supplied briefs refuse for a missing `tmpdir:` field. Of those, **27** additionally contain a prohibited keyword. Beyond the nine historical error files, keyword refusals include:
  - `px8-dr-1`, `px8-plan-1`, `px8-spec-2`, `px8-spec-3`, `px8-spec-3b`, `px8-spec-4`;
  - `so2-cr-9`, `so2-cr-10`, whose TMPDIR mentions occur in execution-evidence descriptions;
  - `so2-dev-fix10` through `so2-dev-fix15`;
  - corrected continuations `so2-dev-fix9b`, `9c`, `9d`, `9e`.
  
  The other **17** are `px8-ba-1`–`4`, `px8-design-review-7`–`14`, `px8-pr-1`, and `so2-dev-fix10b`, `14b`, `15b`, `9f`; these also lack the required field. Thus correct external-root instructions and read-only/evidence-only briefs require migration too.
- **Launcher migration:** all five supplied launchers lack the new header and would refuse on format alone. Their existing fit commentary must not be mistaken for absence of fit reasoning. The Claude plan-review launcher additionally lacks explicit profile selection; the Sol plan-author example exposes the stale-reset/user-report conflict.
- **C4:** byte comparison addresses the unstored-brief mistake; the HEAD check addresses a distinct pin property. Neither replaces reviewed-input hash guards.
- **Machine prerequisite:** current `scripts/capacity.sh` has no implemented `--machine` interface. I did not execute it.
- I used read-only source inspection and a static text replay. I ran no anjir command, seat, test suite, network operation or Git write, and wrote no report file.

## Could not verify

- Actual historical filesystem boundaries, inherited Claude profiles, quota values, launch outcomes or containment ownership outside this copy.
- Runtime C1–C4 refusal behavior: PF is not implemented here.
- A complete containment/ledger replay: the supplied material does not provide the run-to-stamp mapping and containment records needed to establish it.
- Actual machine-output schema, reset/state semantics, or credential availability as VPS user `dev`.
- Mac/VPS parser portability or post-PX8 integration; the proposed mechanisms do not yet exist.

blocking: executable-launch binding, contradictory header forms, user-report quota semantics, and authoritative containment sequencing/cutover remain unresolved.