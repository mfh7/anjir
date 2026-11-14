OK

# LANE-PRUNE note re-review (§2.12 check 3, revision acc307f)

Targeted re-review per §2.13: the sections the revision table names (components 1, 2, 3, 6, pm choices,
self-check cost, replay bullets) and the seven findings of review 1, at `docs/intent/lane-prune.md`
acc307f vs eab2d10. Fact base: `facts/seat_runs.csv` (now with `kind`, `has_pf`), the two unchanged
transcript-replay fact files, and the code. No network request was made, so the pm's 2026-11-07 22:3x
probe observations are accepted as recorded observations; they are consistent with the note's earlier
recorded fact that Atria's public docs list `x-rpm-limit`/`x-rpm-remaining` headers.

## Findings of review 1

### 1. blocking — refusal taxonomy for the binary search: resolved

Components 1 and 6 now carry the full taxonomy: only a refusal with `code: "insufficient_quota"` counts
as "does not fit"; any other answer (429 without the code, 5xx, network, timeout, unparsable body) stops
the measurement, keeps the last known state and writes no mark; "exhausted" is `max_tokens: 1` refused
with `insufficient_quota`, with the input-size caveat. Component 6 records the measured `x-rpm-limit: 50`
and sets a 1.5 s pace (60/1.5 = 40/min, under the limit; 60/1.2 = 50/min = exactly at it) plus a pause on
`x-rpm-remaining` 0, and the self-check cost figure was recomputed correctly (450 x 1.5 s ≈ 11.25 min,
"about 11-12 minutes"). The harm class of finding 1 (rate-limit 429 marking a usable key exhausted) can
no longer be specified from this note. The Error handling section, which review 1 also wanted amended,
keeps its open-ended "fails for another reason ... never removes a lane" rule, which now composes with
component 1's explicit list without contradiction. One nit on the changed pm-choices line is new finding
N2 below.

### 2. minor — 348 vs 347 PF rows: resolved; the pm's partial refutation holds

Checked against the new fact file: `has_pf=1` on exactly 348 of 1,336 rows; lanes kenari 178, codex 102,
claude 38 (all `pf_account=a`), zai 29 — sum 347 — plus exactly one PF row with no lane:
`r-37483264166f`, started 2023-11-15 05:01:00, `kind=refusal`, `seat=developer`, `slice=pf`, exit 2,
verdict blocked. So my review-1 count of 347 was an artifact of the old CSV, which had no PF column and
could not show that the no-lane 2023 refusal row carries a PF record; "0 of the 23 rows dated 2023 carry
a PF record" is refuted (1 of 23). The revised replay bullet ("348 runs carry a PF record ... and one 2023
test row (`r-37483264166f`) whose PF record has no lane (refused at P1)") is now correct and consistent:
the row is a refusal row, and no anjir process ran in 2023, so "test row" and "refused" are right (the
specific P1 stage is not derivable from the CSV, but it is immaterial: a refusal row with no lane is what
the filter conclusion needs, and the filter still refuses 0). The lane mix still shows no account b and no
Atria lane.

### 3. minor — 12 pm-session rows: resolved

CSV: exactly 12 rows with `kind=pm-session`, seats `pm` 10 and `project-manager` 2, 2026-10-26 15:05:31 to
2026-11-02 20:50:22 WIB, empty slice/phase — matching the pm check "(10 seat `pm`, 2 seat
`project-manager`)" and the reworded bullet "holds 12 `pm-session` rows (2026-10-26 15:05 to 2026-11-02
20:50 WIB)". The false "holds no pm launch or refresh" claim is gone; the correct part (no table records
the Claude config dir) is kept.

### 4. minor — human output frozen, account a only: resolved

Component 2 now scopes the change to `capacity.sh --machine` and `aiquota` and states the human output
stays as it is. Code facts re-verified: `human_fetchers` (`scripts/quota_lib.py:1185-1188`) calls
`claude_usage_data()` with no config dir, i.e. account a only, while account b appears in machine rows via
`claude_accounts()` (`scripts/quota_lib.py:845-853`); machine `LANES = ("claude", "chatgpt", "kenari",
"zai")` (`scripts/quota_lib.py:767`), so no Atria row in capacity.sh; the freeze is
`docs/specs/2026-10-18-quota-lib-design.md` §6 ("Mode manusia: dibekukan, putusan user 2026-10-18") and
`tests/test_capacity_human.py` exists. The pm chose "unchanged" over review 1's "amend the freeze"; since
the human output never listed account b, nothing needs amending, and the spec author is no longer pointed
at a frozen contract.

### 5. minor — harness fit vs row filter: resolved

Component 1's bullet now says the harness fit "is advisory ... never removes a row" and "a key's row goes
only on a definite answer (401 invalid key, or exhausted as defined above)". Keys 8 and 10 keep their rows.

### 6. minor — profile 200 with absent/unparsable fields: resolved

New bullet in component 1: "A profile 200 whose `subscription_status` or plan flags are absent or do not
parse is no definite answer: the last known state stays."

### 7. minor — guard cache age: resolved

Component 3 now fixes one behavior: the guard reads the profile fresh at each launch or refresh (one GET,
no tokens) and falls back to the cached state only when the fresh read gives no definite answer.

## New findings (both from the revision, both non-blocking)

### N1. minor — the new taxonomy sentence can be read to cover a 401

- Severity: minor (non-blocking recommendation).
- Evidence: component 1's new sentence — "any other answer (a 429 without that code, 5xx, network,
  timeout, a body that does not parse) stops the measurement of that key, keeps its last known state and
  writes no mark" — is scoped by its parenthetical to non-definite failures, but the words "any other
  answer" literally include a `401 invalid_api_key`, which the same component (first Atria bullet) and the
  row-rule bullet treat as a definite answer that removes the row. A spec author reading only the taxonomy
  sentence could keep an invalid key's row and last known state; the rest of the note says the opposite.
- Proposed change: one clause, e.g. "... and writes no mark (a 401 stays a definite answer: the row goes,
  only the measurement stops)".

### N2. minor — pm-choices line misattributes the 50/min figure to note review 1

- Severity: minor (non-blocking recommendation).
- Evidence: the revised pm-choices parenthetical says "note review 1 found that 1.2 s equals the
  50-per-minute key limit". Review 1 recorded that the note had no `x-rpm-limit` value and that 1.2 s was
  ≈45-50 rpm; the value 50 is the pm's own 2026-11-07 22:3x probe recorded in component 6. The decision
  (1.5 s) and its arithmetic are correct either way, so nothing implemented from the note goes wrong.
- Proposed change: reword to "note review 1 flagged the 1.2 s pace; the pm probe measured
  `x-rpm-limit: 50`, so 1.2 s would equal the limit".

## Verdict

The blocking finding is resolved and the six minor findings are resolved (finding 2 by a refutation that
holds against the fact file). The two new points are non-blocking recommendations; neither would lead to
a wrong spec or implementation on its own.
