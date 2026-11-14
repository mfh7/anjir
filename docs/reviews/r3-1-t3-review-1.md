OK

# R3.1 Task 3 — code review 1 (code-reviewer, strict; stack python, tier high)

Scope: code diff `50c330d..cbc805c` (`anjirlib/core/views.py`, `anjirlib/api/ops_views.py`,
`tests/test_office_api.py`, `tests/test_views.py`, `tests/test_cli.py`, `tests/test_ui.py`, generated
`ui/src/api-types.ts`), reviewed on `r3-1` at `9b290b3`. Reviewed against plan Task 3, its Global Constraints,
"Baseline and gates" and mutation row M3; spec R3, R16, AC2, AC4; decisions rows 2026-11-04 (spec m1–m12, plan
1–12); the developer brief `docs/evidence/r3-1/t3-developer-brief.md`; the mutation record
`docs/evidence/r3-1/t3-mutations.md`; the Task 3 ambiguity notes; the pm live read `t3-live-read.md`.

Verdict: `OK`, 0 blocking, 4 minor.

## Commands run (python3, clean checkout of `9b290b3`, nothing installed)

```
$ python3 -m unittest discover -s tests -t tests -p test_office_api.py
Ran 72 tests in 16.863s
OK
$ python3 -m unittest discover -s tests -t tests -p test_views.py
Ran 27 tests in 1.758s
OK
$ python3 -m unittest discover -s tests -t tests -p test_cli.py
Ran 45 tests in 9.477s
OK
$ python3 -m unittest discover -s tests -t tests -p test_ui.py
Ran 71 tests in 6.464s
OK
$ python3 scripts/ui_types.py > g1.ts; python3 scripts/ui_types.py > g2.ts
$ cmp g1.ts ui/src/api-types.ts && cmp g2.ts ui/src/api-types.ts
generator: both runs byte-identical to committed api-types.ts
$ git diff 50c330d..cbc805c -- tests | grep '^-' | grep -v '^---'
-BLOCK_KEYS = {...}   -PENDING_KEYS = {...}   -UNANSWERED_KEYS = {...}
```

The only removed test lines are the three inbox key-set constants the brief allows; every other test change is
an addition; no golden file, `PinFixture` or `RichFixture` is touched (diff stat lists only the seven files above).

### Mutation spot-checks (manual, class (b); apply one edit, run, restore from saved bytes, verify identical bytes)

Driver in the scratchpad applied each edit by exact-string replacement, ran `U test_office_api.py` and
`U test_views.py`, restored the saved bytes and asserted byte identity. No git write touched the product files.

| Row | Edit | `U test_office_api.py` | `U test_views.py` |
| --- | --- | --- | --- |
| M3-a count before eligibility | cutoff block moved above the eligibility `continue` | FAILED (failures=3): boundary_population…, hidden_counts_only_eligible…, over_http_schema… | OK |
| M3-b age after cap | cap block moved above the cutoff block | FAILED (failures=3): same three | OK |
| M3-f reverse seat-before-prefix | session-prefix return inserted before the roster test | FAILED (failures=1): test_r31_party_kind_values | FAILED (1): party_kind_is_a_pure_function… |
| M3-g skip suffix stripping | `name = party` | FAILED (failures=8): kinds_use_the_displayed_party, party_kind_helper…, party_kind_values | FAILED (1) |
| own: operation ignores effective roster | `seats=effective["seats"]` removed from both helper calls in `inbox` | FAILED (failures=2): test_r31_party_kind_values | OK |
| own: equality hidden | `> cutoff` → `>= cutoff` | FAILED (failures=3, errors=1): boundary…, hidden_counts…, null_equal_and_future…, over_http… | OK |
| own: drop operation-level validation | `views.age_days(...)` in `inbox` → `pass` | FAILED (failures=1): bad_days_are_value_errors_before_any_adapter_probe | OK |
| own: no canonicalization | `seat = name` | **OK (survives)** | FAILED (1): party_kind_is_a_pure_function… |

Final rerun after all restores: `Ran 72 tests … OK`, `Ran 27 tests … OK`; `git status --short` empty.
All four M3 rows I re-ran are killed with the same failing tests the developer recorded. The last row is
discussed in minor finding 2.

## Requirement check

- **Input/validation (R3 = R1 rules):** `inbox` input adds only `older_than_days: integer`
  (`ops_views.py:123-124`); `views.age_days` runs before `config.effective`, `time.time()` and any adapter
  (`ops_views.py:134-135`), and again inside `unanswered_data` (`views.py:221-223`) as in Task 2. Bool, float,
  string, 0 and negatives raise `ValueError` in-process and give HTTP 400 (`test_r31_bad_days_…`,
  `test_r31_over_http_schema_hidden_old_and_400`), with zero probes recorded.
- **Ordering (R3):** eligibility (`stale/seen/expired`) → strict age cutoff on non-null `updated_at` with the
  operation's one `now` → 20-row cap (`views.py:229-237`). `hidden_old` and `more` are disjoint; null, equal and
  future timestamps stay visible; FYI, unacked and answered old rows are counted nowhere. Verified by tests with
  22 hidden + 22 visible eligible rows and by M3-a/b/e.
- **Shape (plan Interfaces, m3 pattern):** `unanswered_data` keeps `{items, more}`; `hidden_old` travels only
  through the opt-in `metadata` dict (`views.py:239-240`); default callers (CLI status, inbox, standup) pass
  nothing and their text is unchanged (`TestCliInboxDefaults`, `TestInboxDefaultCallerParity`, existing pins
  green). Required `unanswered.hidden_old` in the closed schema (`ops_views.py:75-78`); unfiltered value 0.
- **Verdicts never age-filtered:** `open_verdicts_data` takes no age input; an old block, its old question and
  an old pending request all survive `older_than_days=1` while the pending one is hidden from Unanswered.
- **Party kinds (R3, m8):** computed on the already displayed party: strip final `@project`, `seat_names.canonical`,
  effective roster (one `config.effective(conn, None)` snapshot, same pattern as `status` at `ops_views.py:94`)
  or `CANONICAL_SEATS`, then the three prefixes, else null (`views.py:135-149`). Block has no `recipient` → null
  `recipient_kind`; no `requester_kind` anywhere. Schema `{"type": ["string","null"], "enum": ["seat","session",null]}`
  in both item schemas, required, closed; registry checks `enum` (`registry.py:72`), so a wrong value fails
  schema tests. Tests cover shipped, custom, alias, prefixed custom seat, cross-project, three session prefixes,
  unknown, plain handle, null/empty.
- **Generated types:** `InboxInput { older_than_days?: number }`, `hidden_old: number`, two
  `null | "seat" | "session"` unions per item; generator reused unchanged, two runs identical, pinned in
  `test_ui.py:984-991`.
- **Leaks:** kinds are literal strings; no path, cwd, config text or secret enters the projection. The pm live
  read (`t3-live-read.md`) shows only `seat/session/null` values and `hidden_old` = 20 + 118 on a real copy.

## Findings

### 1. minor — kinds are computed in the shared helpers, so default CLI read models carry kinds from a different roster

Evidence: `views.py:205` and `views.py:241` add `sender_kind`/`recipient_kind` to every item for every caller;
the CLI callers (`anjirlib/cli/main.py:370,375`, `views.py:352-353` standup, `views.py:559-560` status) pass no
`seats`, so a custom installation seat reads `seat` in the API but `null` in the CLI read model. Nothing renders
or serialises these CLI dicts (no JSON dump of `status_data`/`standup_data` in `main.py`), all CLI pins pass, and
ambiguity note 1–2 records the choice (it keeps the unmodifiable `test_ac3_matches_the_view_functions` green).
The plan says the default `items/more` shape is retained; it is at the dict level, items gain two additive keys.
Not wrong against the plan, but the two kind sources can drift.
Fix: either leave as is and add one sentence to the `party_kinds` docstring that CLI-path kinds are not
authoritative, or (later slice) compute kinds only in `ops_views.inbox` after the shared call.

### 2. minor — canonicalization is not exercised through the operation

Evidence: mutation `seat = seat_names.canonical(name)` → `seat = name` survives `U test_office_api.py` (72 OK)
and is killed only by `test_views.py::test_r31_party_kind_is_a_pure_function_of_the_displayed_party`
(`party_kind(seats, "dev@p")`). Through the operation, `_display_parties` has already rewritten the stored alias
`dev@p` to `code-writer@p` (`test_r31_kinds_use_the_displayed_party` asserts this), so the canonical step is
redundant there. The property is still pinned by the helper test, so no wrong implementation passes the gate set.
Fix: none required; optionally add a comment in `test_r31_party_kind_values` that the alias row tests display
canonicalization and the helper test owns `seat_names.canonical`.

### 3. minor — mutation record counts disagree with its own driver log

Evidence: `docs/evidence/r3-1/t3-mutations.md` table row M3-a says "5 failures" while the driver log for M3-a
says `FAILED (failures=3)` (my rerun: failures=3); rows M3-a and M3-e list `OFFICE + VIEWS` as commands with
office-only failing tests while the log shows `U test_views.py exit=0 OK`. The kill verdicts are right; the
counts are copied loosely. Docs/process.md 2026-10-21 rule asks that report figures come from output.
Fix: correct the table counts to the log (pm, evidence only; no product gate restart).

### 4. minor — small test hygiene

Evidence: three identical `inbox()` helpers in `InboxAgeFixture`, `InboxBoundaryFixture`, `InboxPartyFixture`
(`tests/test_office_api.py`, Task 3 block); `test_r31_over_http_schema_hidden_old_and_400` asserts
`self.OLD + 2` instead of `self.HIDDEN_7`; a stray double blank line before
`test_r31_boundary_population_is_kept_beside_the_capped_head` inside the class.
Fix: hoist one `inbox()` into a small mixin and use `HIDDEN_7`; cosmetic, do whenever the file is next touched.

## Not findings (checked)

- Double validation (operation and helper) is the Task 2 pattern, intended; the operation layer is the one that
  guarantees no probe, and its removal is killed.
- `config.effective(conn, None)` is a pure reader that never raises a conflict and never initialises the
  sibling store (`config.py:135-142`); the unmigrated-ledger inbox test stays green.
- `rsplit("@", 1)` removes only the final suffix as R3 says; an empty name or a bare `@p` yields null.
