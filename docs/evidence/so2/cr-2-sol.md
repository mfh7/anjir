# SO2a code review (Sol) round 2

Review boundary: installation configuration, honest malformed input, concurrent opens/edits, interrupted migration, read-only operation and preserved routing/PI1 behavior, per `docs/process.md` §2.1 and spec §1. Reviewed `3b7f310..0de819d` and the implementation against `cab0e5c`, intent C1–C10, spec revision 3, plan revision 2 and later SO/SO2a decision rows. Plan Task 12's PM documentation/release work is explicitly after this gate; its absence is not a finding here. Both fixes' developer is different from this reviewer.

## Findings

1. **blocking — Round-1 finding 1 is not fully closed: restore still resolves bootstrap-aware paths outside the error boundary.** Component: CLI startup. **`anjirlib/cli/main.py:487–489`**.

   Fix 6 guards `note_venv_was_broken`, but `restore` returns earlier and evaluates `db.db_path()` before entering either that guard or `db.restore`'s handling. An invalid bootstrap therefore still escapes the direct CLI entry as an exception/traceback rather than one named exit-2 diagnostic. It also precedes restore's authority check. This is the same ordinary-command malformed-bootstrap contract as round-1 finding 1, not a new requirement to change restore semantics.

   **Evidence:** ran:

   ```sh
   TMPDIR="$PWD/devrun-review/tmp" PYTHONPATH="$PWD" ~/.anjir/venv/bin/python -B devrun-review/probe_round2.py < /dev/null > devrun-review/probe_round2.out 2>&1
   ```

   With an isolated HOME containing `schema=2`, calling the real `anjir.main(['restore', isolated_copy_path])` produced:

   ```text
   restore invalid bootstrap escaped: AnjirError bootstrap.toml: schema must be the integer 1
   ```

   The probe catches outside `main` to record the exception; the product entry does not. Fix 6's new q02 cases cover status, gate and hooks, but not this earlier return.

   **Fix:** put restore path resolution inside an expected-error boundary without moving restore behind the marker or weakening its terminal-first authority rule. Extend direct-entry tests with restore under malformed bootstrap and invalid location overrides; assert exit 2, one diagnostic, no traceback and no marker/store mutation.

2. **major — A valid installation pathname containing URI metacharacters redirects the configuration reader and can create an unrelated file.** Component: configuration store location/read-only boundary. **`anjirlib/core/config_store.py:101,111`**.

   `_open_reader` concatenates a filesystem pathname into a SQLite URI without URI escaping. Paths accepted by the bootstrap contract may contain `#`, `?` or `%`. SQLite interprets those as URI syntax, not filename characters. For a parent named `hash#home`, the reader opens the truncated pathname `hash`; the fragment consumes `mode=ro`, so SQLite's default create mode can create that stray file. The correctly initialized sibling remains unreadable to effective, which misleadingly reports that it is not migrated. This violates the served-sibling and no-write-reader invariants (§3.1/§3.2), without any adversarial race.

   **Evidence:** the same probe creates a fresh served state under an isolated `hash#home` directory, then calls effective:

   ```text
   hash path effective error: AnjirError config.db missing or not migrated; run any anjir command outside the sandbox once
   hash path stray file: True
   ```

   The actual sibling was initialized at the full intended path. The stray `hash` file was created by the supposedly read-only config connection. Existing path tests include spaces, but not URI metacharacters.

   **Fix:** construct the URI from a properly escaped absolute filesystem path, preserving lexical symlink handling, then append the read-only parameters. Apply the same encoding to the immutable retry. Test `#`, `?` and percent-escape-looking names, successful served-sibling reads, and absence of unintended files. The existing state read-only URI construction at `db.py:343,348` has the same pathname hazard and should be covered when exercising the full CLI fallback.

3. **major — A later explicit roster import erases the automatic-import S used by another pending state ledger sharing config.db.** Component: pending operational migration provenance. **`anjirlib/core/config_store.py:68–72,681–693`; `anjirlib/core/db.py:373–378`**.

   `_import_outcome` returns the latest automatic **or explicit** roster event. Only the automatic success event carries `detail.seats`; explicit `apply_roster` events omit it. After an explicit forced import, startup of a second pending state file in the same directory therefore passes S empty, even though the automatic import recorded valid legacy seats. Its migration permanently advances state to version 2 without converting those seat-named sessions. The spec explicitly supports shared config between served state filenames and requires S from the **automatic** import (§3.4), not from whichever repair event happened last.

   **Evidence:** the same probe automatically imports `custom` through `first.db`, performs a real authorized forced import, and opens a separately prepared pending-version-1 `second.db` with a `custom` Claude session in project `proj`:

   ```text
   second pending migration session: {'name': 'custom'}
   second pending migration detail: {... 'config_import_seats': [], 'import_outcome': 'roster_imported'}
   control pending migration session: {'name': 'claude-12345678'}
   ```

   The saved output also shows the original automatic event with `seats: ['custom']` and the latest explicit event without `seats`. The control uses the same pending fixture with the explicit event removed from the scratch config store, exposing the original automatic outcome. Existing q16/q18 cases cover second served filenames and no remigration of an already-version-2 ledger, but not this combination.

   **Fix:** retain a separately identifiable immutable automatic-import outcome/S for operational migration, independent of the latest repair outcome used by doctor. Do not simply make S follow the latest explicit source: an automatic absent/skipped import must still yield empty S. Add pending-second-state tests after explicit forced import and after absent/skipped repair, asserting names, occupancies, version and recorded migration provenance.

4. **major — Export can report success while producing TOML that cannot import its own valid configuration.** Component: portable text serialization. **`anjirlib/core/config_codec.py:63–64`**, used by seat and actor front-matter writers.

   `_toml_string` uses JSON quoting with `ensure_ascii=False` as TOML quoting. JSON leaves U+007F literal; TOML basic strings forbid that character. Seat strings such as profile/character/expertise and legacy nicknames are not restricted to printable text. A valid stored string containing DEL therefore exports successfully but fails the required canonical roundtrip (§3.2/§3.5/AC19). Fix 6 tests a legacy newline, whose JSON escape happens to be valid TOML, but not this boundary.

   **Evidence:** the same probe validates a user seat with `profile='text\x7fend'`, calls the real `write_dir`, then loads that directory:

   ```text
   DEL export roundtrip: AnjirError seats.toml: malformed TOML: Illegal character '\x7f' (at line 5, column 16)
   ```

   **Fix:** use TOML-compatible string escaping for every accepted string code point, including DEL, without changing or restricting valid legacy/user values. Extend q19 through actual store export/import with DEL in nullable seat fields, expertise and a legacy nickname/front-matter name, asserting exact values and equal effective hash.

5. **major — Valid JSON event bodies of the wrong shape pass store validation and crash doctor.** Component: configuration snapshot/event validation. **`anjirlib/core/config_store.py:53–65`; `anjirlib/core/config.py:227–228`**.

   `_events` checks JSON syntax but not the required JSON-object shape. A stored `roster_import_skipped` detail of `[1]` is returned by `read`, then `_import_finding` calls `.get` on that list. Expected configuration corruption thus becomes `AttributeError`, rather than the named `AnjirError(2)` required by §3.2. This is independent of the persisted entity missing-key defect fixed for round-1 finding 4.

   **Evidence:** the same probe inserts the malformed event into an isolated initialized config store and invokes the real doctor findings helper:

   ```text
   nonobject event doctor: AttributeError 'list' object has no attribute 'get'
   ```

   **Fix:** reject non-object event details in the store reader, naming config.db, the event ID and detail field. Validate the fields actually consumed from recognized event kinds before using them. Extend q10 with valid-JSON scalar/list details and malformed recognized payloads; assert read/effective/doctor/CLI/API expected errors without traceback or mutation.

## Round-1 finding dispositions

The dispositions below concern the original defects, not a claim that all adjacent boundaries are complete. I read the Fix 6 test additions, `devrun-facts/fix-6/DONE.md`, its RED records and `devrun-facts/fix-6-mutation.txt`, alongside the product changes.

| Round-1 finding | Disposition from code, tests and evidence |
|---|---|
| 1 — startup error boundary | **Not fully closed.** The marker call is guarded and q02 pins status/gate/both tested hook arms for malformed bootstrap and invalid ANJIR_HOME; M6-1 is killed. The earlier restore return remains unguarded: finding 1 above. |
| 2 — legacy nickname restriction | **Closed.** `_normalize_actor` applies printable/length restrictions only to explicit actors. q14 asserts exact long/newline legacy values and pending S; q19 asserts their portable roundtrip; M6-2 is killed. The serializer defect in finding 4 above is distinct. |
| 3 — team reread/provenance | **Closed.** `_configuration_from_data` now validates team from supplied data; the compatibility wrapper alone reads a pathname. q16 counts source opens, interleaves an automatic source edit, checks SHA/team, and covers initial read failure/null SHA; M6-3 is killed. |
| 4 — missing persisted entity keys | **Closed for the reported defect.** `_validated_entities` requires persisted keys and read returns validated bodies. q10 exercises missing seat/actor/setting keys through read/effective/CLI/API, with unchanged bytes; M6-4 is killed. Event validation is separately incomplete: finding 5 above. |
| 5 — symlinked required files | **Closed.** All required root files are checked before manifest read and again at directory loading. q20 separately replaces each with a symlink and spies on opens; M6-5 is killed after the test was strengthened. |
| 6 — mixed SQLite generations | **Closed.** Version/entities/events share an explicit read transaction, ended before return. q23 interleaves a committed writer between entity/event reads and asserts the wholly-before snapshot plus a wholly-after subsequent read; M6-6 is killed. |
| 7 — partial current export file left behind | **Closed for the reported partial-write failure.** Files are tracked before writing, newly created directories are tracked, missing paths are tolerated during cleanup and retained paths are reported. q20 injects partial writes in all four categories and retries; M6-7 is killed. |
| 8 — missing class-(a) mutation evidence | **Closed.** Fix 7 supplies per-module configurations, complete result files, reruns and survivor diffs. Final counts are context 240/239 killed/1 E, roster 611/604 killed/7 E, seat_runs 780/741 killed/39 E, with no final no-tests/timeout entries. Individual E judgments follow. |

## Individual equivalent-mutant judgments

I compared every final survivor diff in `devrun-facts/fix-7/mutmut/*/survivors-final.md` with the actual functions and the claims in `DONE.md`. IDs below use each module's `x_...__mutmut_N` names. These are contract equivalence judgments for the production SQLite/identity interfaces, not equivalence under arbitrary monkeypatches.

- **context — accept E:** `_usage_record:6`. Python resolves `UTF-8` and `utf-8` to the same codec; selected records and decode failures do not change.
- **roster — accept E:** `_roster_or_warn:2`. `include_team=None` and `False` are only truth-tested downstream, so neither parses team.
- **roster — accept E individually:** `_served_db_filename:3,4`; `_occupancy_actor:8,9`. The changed SQL contains no case-sensitive string literal; SQLite keyword/identifier casing preserves these queries and results.
- **roster — accept E:** `_occupancy_actor:15`. The production row is `sqlite3.Row`; ASCII key lookup is case-insensitive.
- **roster — accept E within the supported identity contract:** `whoami_data:24`. Supported recorded session harnesses are nonempty Claude/Codex/Pi identifiers. An absent/null harness cannot match `harness=?`; the additional lookup returns no session. The DONE explanation's `NOT NULL` argument alone would not exclude an empty-string harness, but the production harness/identity contract supplies that restriction. It is not evidence that arbitrary malformed rows or caller-supplied mock identities are equivalent.
- **seat_runs — accept E individually (SQL casing):** `guard_rules:8,9`; `open_run_counts:7,8,10,11,13,14`; `stale_open_runs:7,8,10,11`; `_start:11,12,14,15`; `finish:7,8`; `report_data:8,9`. These 20 changes alter keywords/identifiers only. The uppercased aggregate alias in `open_run_counts:8` remains usable because its consumer uses `sqlite3.Row` key lookup. `stale_open_runs` selects real column names, whose stored spellings remain the dictionary keys.
- **seat_runs — accept E individually (Row key casing):** `guard_rules:20,25,35,39,59,62,80,92,95,99,106,121,129,139,158,160`; `open_run_counts:18,20`. All 18 change only ASCII key spelling on production `sqlite3.Row` values, not on ordinary dictionaries.
- **seat_runs — accept E for the covered-duration contract:** `union_minutes:6`. Splitting two touching intervals instead of merging them adds no gap or overlap; the covered duration is unchanged. No interval grouping is returned to a caller.

The final survivor sets total **47 accepted E dispositions**. The DONE/summary kill tables loosely include `_start` SQL-case IDs among killed entries, although the final results and E table correctly retain four of them; the final diffs/results, not that overlapping prose, determine the judgments above. Fix 7's added locale, project-selection, argument-column and report-boundary assertions were inspected; no baseline assertion was removed by that delta.

Evidence limits: I did not rerun mutmut, install anything or run the whole suite. The supplied independent PM gate at `devrun-facts/fix-7/pm/suite.err:331–333` records `Ran 836 tests in 217.098s` / `OK`; `pm/ids.txt` supplies the inventory. My executed behavioral evidence is the contained probe command above, not a new acceptance-suite claim. The normal test isolation seam creates `.devrun/so2/`, outside this brief's permitted write subtrees, so I did not launch those modules unchanged in this read-only review copy.

blocking: restore still bypasses bootstrap error handling; config readers misinterpret valid paths; shared-store pending migration loses automatic-import provenance; portable export and event corruption handling remain incorrect
