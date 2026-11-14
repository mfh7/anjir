# SO2a code review (Sol) round 1

1. **blocking — Bootstrap errors escape before normal-command and hook error handling.** Component: CLI startup. **`anjirlib/cli/main.py:497`**, also `anjirlib/cli/main.py:85–90`.

   `note_venv_was_broken()` now resolves bootstrap-aware paths, but runs outside the command's exception handling. A malformed bootstrap raises `AnjirError` here before ordinary commands can return the required named exit-2 diagnostic, before gate can fail open, and before codex-stop/session-start can reach their hook guards. The special handling added for doctor and config does not protect the other commands. This is within the honest-malformed-input and preserved-hook-behavior boundary of spec §3.1/§3.6, not an adversarial-environment scenario.

   **Evidence:** ran `TMPDIR="$PWD/devrun-review/tmp" PYTHONPATH="$PWD" ~/.anjir/venv/bin/python -B devrun-review/probe_more.py < /dev/null` (saved output: `devrun-review/probe_more.out`). With an isolated HOME containing `schema=2`:

   ```text
   invalid-bootstrap status rc= 1 traceback= True last= anjirlib.core.errors.AnjirError: bootstrap.toml: schema must be the integer 1
   invalid-bootstrap gate rc= 1 traceback= True last= anjirlib.core.errors.AnjirError: bootstrap.toml: schema must be the integer 1
   invalid-bootstrap codex-stop rc= 1 traceback= True last= anjirlib.core.errors.AnjirError: bootstrap.toml: schema must be the integer 1
   ```

   **Fix:** put marker/path resolution inside an appropriate startup error boundary. Ordinary commands must emit one diagnostic and exit 2; gate and hooks must retain their specified fail-open/skip handling without deriving a guessed marker path. Add direct-entry CLI tests for malformed bootstrap and invalid location overrides on ordinary commands, gate, and both hook arms—not only doctor/config and the shell wrapper.

2. **blocking — Valid legacy nicknames are subjected to explicit-actor restrictions, permanently skipping their entire automatic import.** Component: legacy entity validation. **`anjirlib/core/config_codec.py:132–134`**.

   The name length/printability check executes before the explicit-versus-legacy branch. The first-cut parser accepts a nonempty legacy nickname without the explicit actor's ≤60/printability restriction. Spec §3.2 expressly preserves that exception: legacy name/persona are copied without adding explicit actor name restrictions. Consequently, an otherwise valid existing roster with a 61-character nickname (or a multiline nickname) becomes `roster_import_skipped`, commits config version 1 with zero user entities, and loses its working configuration until repaired. The pending operational migration also receives empty S rather than the valid source seats. Explicit import cannot repair it without changing previously valid user content.

   **Evidence:** ran `TMPDIR="$PWD/devrun-review/tmp" PYTHONPATH="$PWD" ~/.anjir/venv/bin/python -B devrun-review/probe.py < /dev/null` (saved output: `devrun-review/probe.out`):

   ```text
   legacy parser name length: 61
   legacy import: roster_import_skipped user rows: 0
   ```

   The probe first parses the identical source through `roster._load_configuration`, then opens its sibling state with `db.connect`. Existing q13/q14 fixtures exercise ordinary legacy names, not this first-cut compatibility boundary.

   **Fix:** apply explicit actor name restrictions only to explicit actors. Preserve the first-cut legacy nickname rules while enforcing legacy owner/name/persona equality. Extend q14 and portable roundtrip coverage with long and non-printable-but-valid legacy nicknames, asserting successful automatic import, exact values, and preserved migration S.

3. **blocking — The supposedly bytes-based roster parser rereads the source file for team, invalidating import provenance and skip handling.** Component: roster import parser seam. **`anjirlib/core/roster.py:135`**, called by `anjirlib/core/config_store.py:233–236` and `anjirlib/core/config.py:320–322`.

   `_configuration_from_data(path, data)` parses seats/actors from `data` but obtains team through `team_name(path)`, reopening and reparsing the pathname. Automatic and explicit imports therefore do not read source bytes once as required by spec §3.4/§3.5. An ordinary concurrent edit can produce entities from two different source versions while recording the SHA of only the first. If the second read becomes unreadable, its `OSError` also escapes `_import`'s parse-error catch rather than finalizing the required skipped outcome. The test helper's comment at `tests/support.py:350–351` explicitly accommodates this extra read instead of testing the approved interface.

   **Evidence:** the same `devrun-review/probe.py` command above changes only the on-disk team after the initial bytes read and before invoking the real parser:

   ```text
   roster opens: 2 imported team: Later event sha is original: True
   ```

   This is a deterministic interleaving at the parser boundary; the committed event claims the original bytes while the committed setting comes from the later file.

   **Fix:** factor team validation over the supplied parsed table and use it within `_configuration_from_data`; retain `team_name(path)` as a compatibility file-reading wrapper only. Assert exactly one content read for each import path, exact team/SHA agreement under a source-change interleaving, and the specified null-SHA/error behavior for genuine initial read failures.

4. **major — The store validates normalized copies but returns unvalidated raw bodies, allowing corruption to become a traceback.** Component: configuration snapshot validation. **`anjirlib/core/config_store.py:144–147`**, consumed at `anjirlib/core/config.py:121`.

   `validate(portable, ...)` fills absent optional fields in a separate normalized result, which `read` discards. It then returns the original decoded bodies. A stored seat body containing only `position` passes validation, but effective immediately indexes its missing `actors` field. This violates spec §3.2's exact stored body shape and named exit-2 corruption handling; the store is neither rejecting corruption nor returning a safe canonical snapshot. Missing actor persona/name/model fields have analogous risks where normalization accepts an omission. q10 checks malformed JSON, unknown fields, references and IDs, but does not pin missing persisted keys.

   **Evidence:** `devrun-review/probe_more.py` directly inserts a seat with body `{"position":"Developer"}` into an isolated version-1 config store:

   ```text
   missing-fields store read accepted: {'position': 'Developer'}
   missing-fields effective: KeyError 'actors'
   ```

   **Fix:** distinguish persisted canonical-body validation from portable-input normalization. Reject missing persisted keys with an `AnjirError(2)` naming config.db/entity/field, and never return raw values that differ from the validated representation. Extend q10 across missing seat/actor keys and verify effective/CLI/API report expected errors without traceback or mutation.

5. **major — Required portable files can be symlinks despite the explicit symlink rejection contract.** Component: portable directory trust boundary. **`anjirlib/core/config_codec.py:362–364, 409`**.

   Only the top directory, actors directory and actor files are checked for symlinks. `manifest.toml`, `seats.toml` and `settings.toml` are opened normally; the manifest is even read before directory-member validation. A portable directory can therefore depend on mutable files outside its boundary and import their contents, contrary to spec §3.5/AC20. This is an explicit honest-input validation requirement, not a proposed defense against an adversarial process racing filesystem checks. The M3-8/M3-8b mutation evidence covers symlinked directories and actor files only, leaving all three mandatory root files unpinned.

   **Evidence:** `devrun-review/probe.py` exports a valid directory, replaces all three required root files with symlinks to files in the isolated scratch area, then calls the real `load_dir`:

   ```text
   symlinked required files accepted: ['custom']
   ```

   **Fix:** validate that each required member is a nonsymlink regular file before opening it, including the manifest. Add independent q20 cases for each required root file, asserting whole-import rejection and unchanged rows/events.

6. **major — `read` is not a single SQLite snapshot across entities and events.** Component: configuration reader concurrency. **`anjirlib/core/config_store.py:134–139`**.

   Reader connections use `isolation_level=None`, and `read` never starts a read transaction. The version, entity query and event query consequently run in separate autocommit snapshots. A writer may commit between them, returning old entities with a newer import outcome/event history. In particular, a doctor read can stop reporting a skipped import while still reading the pre-repair user layer; a startup outcome can describe a different generation from its associated configuration. Spec §3.2 and the plan's store interface promise a validated snapshot, not independently current query results. The real writer/bind races in q23 do not cover this reader interleaving.

   **Evidence:** `devrun-review/probe.py` commits a real second-connection transaction immediately after the entity query, inserting both a seat and its event before the reader's event query:

   ```text
   snapshot entities: [] latest event: {'affected': ['seat:new']}
   ```

   **Fix:** wrap version/entities/events retrieval in one short read transaction, ending/closing it before any later state-lock acquisition. Add a deterministic reader/writer interleaving test asserting the result is wholly before or wholly after the commit, never mixed; retain no-write/read-only-WAL guarantees.

7. **major — Failed export leaves the partially written file behind without reporting retained output.** Component: portable export failure cleanup. **`anjirlib/core/config_codec.py:519–522, 553–560`**.

   Files are appended to `created` only after `_emit_file` returns successfully. If an ordinary write fails after opening/truncating and partially writing its file (disk exhaustion or I/O error), that file is absent from the cleanup list. Previous files are removed but the partial current file remains, and the error does not name it as retained. A subsequent export to the same destination then refuses because it is nonempty. This violates spec §3.5's cleanup requirement. The q20 cleanup tests fail a later operation or fail removal of already tracked files; they do not exercise a partial failure inside the current write.

   **Evidence:** `devrun-review/probe.py` injects an `OSError` after writing bytes to seats.toml through the real export path:

   ```text
   export error: configuration export failed: disk full
   failed export leftovers: ['seats.toml']
   ```

   **Fix:** track ownership of a newly created file before writing its contents, while avoiding removal of unrelated preexisting files. Clean the partial file on failure and name any cleanup failure. Extend q20 with partial failures in each emitted file category, checking destination contents as well as the diagnostic and successful retry.

8. **major — Required class-(a) mutation evidence is absent from the supplied review evidence.** Component: mutation verification/delivery evidence. **`docs/plans/2026-10-16-anjir-so2a.md:282–284, 314`**; `devrun-facts/task-2/DONE.md:75–83` and `devrun-facts/task-5/DONE.md:158–179`.

   The approved plan classifies context.py, roster.py and seat_runs.py as (a), explicitly requires mutmut 3.8.0 runs/results with survivor dispositions, and says to rerun after fixes. Process §2.3(a)/§2.15 requires this evidence for code review. The supplied task/fix DONE records describe manual mutation tables instead; no mutmut run/results/survivor evidence for these modules is supplied, including the subsequent Fix 5 changes to context.py and roster.py. Manual M2c/M7 edits are additional plan checks, not replacements for the separately mandated class-(a) runs. The earlier first-pass statements that the mutation evidence is sufficient do not establish this missing evidence.

   **Evidence:** ran:

   ```sh
   rg -n -i 'mutmut' devrun-facts/task-{1,2,3,4,5,6,7,8,9,10,11}/DONE.md devrun-facts/fix-{1,2,3,4,5}/DONE.md
   find devrun-facts -type f -iname '*mutmut*'
   ```

   Both produced no matches. Inspection of the provided manual records and Task 11 survivor dispositions provides no class-(a) run/results or documented replacement approval. This finding concerns evidence available to this review, not a claim to have inspected any external PM directory.

   **Fix:** supply the approved per-module mutmut configuration, commands, complete results and individual survivor dispositions for the delivered revisions (with reruns after relevant fixes), or supply a binding approved change to the verification requirement. The code-review seat must be able to judge those dispositions before clearing this gate.

blocking: bootstrap failures bypass command/hook guards, valid legacy configuration is skipped, roster import provenance is inconsistent, and configuration validation/concurrency/export boundaries and required mutation evidence remain incomplete
