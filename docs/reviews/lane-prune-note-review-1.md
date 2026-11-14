blocking: the Atria binary-search probe has no refusal taxonomy, so a rate-limit 429 can be read as "quota does not fit" and mark a usable key exhausted (row removed, persistent mark in atria-keys.jsonl)

# LANE-PRUNE design-note review (§2.12 check 3)

Reviewed `docs/intent/lane-prune.md` at commit eab2d10 against the code, `docs/process.md`
(§2.6, §2.12, §2.14, §2.23) and `facts/seat_runs.csv`, `facts/claude-b-refresh-commands.txt`,
`facts/claude_b_refresh_replay.py`.

## Findings

### 1. BLOCKING — the binary search cannot tell a quota refusal from a rate-limit refusal

- Severity: blocking.
- Evidence: the note (component 1, component 6) defines the search only by accept/refuse:
  "answers `429 insufficient_quota` when they do not fit", "A key is exhausted when
  `max_tokens: 1` is refused". The same note quotes Atria's own docs as answering
  "`429 请求频率过高或额度不足`" (rate too high OR quota insufficient) and exposing
  `x-rpm-limit`/`x-rpm-remaining` headers — so a 429 during the search is not necessarily a
  quota answer. The probe pace is 9 requests per key at 1.2 s (≈45 rpm burst per key; 450
  requests per full 50-key scan), and the note records no `x-rpm-limit` value. The error
  handling section governs lane removal ("only a definite answer ... removes it") but says
  nothing about the measurement path: a spec written from the note can implement
  "refused ⇒ does not fit", and a rate-limited probe then under-measures a key, at the
  extreme refusing `max_tokens: 1` and marking a usable key exhausted — the row disappears
  from `aiquota` for the ~6 h re-check window and the mark persists in
  `~/VSCode/omniroute/misc/atria-keys.jsonl` until "a later probe that succeeds". That is
  exactly the "usable lane is removed" case the error-handling section promises to prevent.
- Proposed change: in components 1 and 6 and in Error handling, state that only a refusal
  whose error names `insufficient_quota` counts as "does not fit"; any other answer
  (including a 429 that is a rate limit, 5xx, network, timeout, unparsable body) aborts the
  measurement for that key, keeps the last known state, and writes no mark; "exhausted"
  means "`max_tokens: 1` refused with `insufficient_quota`" (acknowledging remaining may
  still be up to the probe's own input size). Record the observed `x-rpm-limit` (or pace
  under it) so the spec can set a safe probe interval.

### 2. minor — replay count: 347 PF rows, not 348, and no 2023 row carries a PF record

- Severity: minor.
- Evidence: note ("Recorded-runs replay"): "348 runs carry a PF record (`pf_json`); their
  lanes are kenari 178, codex 102, claude account a 38, zai 29, one 2023 test row".
  `python3` over `facts/seat_runs.csv`: rows with a non-empty `pf_lane`/`pf_account` =
  347; lanes kenari 178, codex 102, claude/a 38, zai 29 (sum 347); of the 23 rows dated
  2023, 0 carry a PF record. The note's own lane totals sum to 347, contradicting its 348.
  The conclusion (the lane filter refuses 0) is unchanged.
- Proposed change: correct the count to 347 and drop the "one 2023 test row" clause (or
  name the actual extra row id if one was meant).

### 3. minor — "seat_runs holds no pm launch or refresh" is false; 12 pm-session rows exist

- Severity: minor.
- Evidence: `facts/seat_runs.csv` holds 12 rows with seat `pm`/`project-manager` and empty
  slice and phase (the `kind=pm-session` rows of §2.18), 2026-10-26 15:05:31 to
  2026-11-02 20:50:22 WIB. What is true is the sentence's second half: no row records which
  Claude config dir a session used. The guard-replay conclusion (refuses 0 at their time,
  all 81 transcript refreshes with today's profile) is unchanged.
- Proposed change: reword to "seat_runs holds 12 pm-session rows, none of which records the
  Claude config dir; the transcripts are the only source" — so the spec author is not told
  the table has no pm rows at all.

### 4. minor — capacity.sh human output never listed Claude B, and it is a frozen contract

- Severity: minor.
- Evidence: the note's plain words say "both tools keep listing it [Claude b]" and component
  2 changes capacity.sh's "human and `--machine` output". The human path reads only account
  a (`scripts/quota_lib.py:1185-1188`, `human_fetchers` → `claude_usage_data()`; account b
  appears only in the machine rows via `claude_accounts()`, `scripts/quota_lib.py:845-852`),
  so for Claude b the human-output change is a no-op — the claim holds only for `--machine`
  and `aiquota` (`scripts/quota`:302 `fetch_claude_b`, :352-353 `LANES`). Also the human
  output is frozen by a user decision (docs/specs/2026-10-18-quota-lib-design.md §6;
  `scripts/quota_lib.py:1015-1018`), and `tests/test_capacity_human.py` pins it, so
  "no heading for a not-usable lane" is an amendment of that freeze the spec must state.
- Proposed change: add one sentence to component 2: the human claude section covers account
  a only, and this slice amends quota-lib spec §6's frozen human output (and its tests) for
  removed lanes.

### 5. minor — "not usable" for the Atria row filter is confusable with harness-relative usability

- Severity: minor.
- Evidence: component 1's last bullet makes usability harness-relative ("usable for a
  harness only while its remaining quota is at least that harness's request size"), while
  component 2 removes a key's row when the key "is not usable" and choice 6 defines not
  usable as exhausted-or-invalid. Keys 8 and 10 (about 8,320 / 768 left) are not usable for
  Claude Code but still serve smaller requests; a spec that applies the harness-relative
  reading to the row filter removes usable keys (same harm class as finding 1).
- Proposed change: state that the row filter removes a key only on a definite answer
  (401 invalid key, exhausted per finding 1's definition), never on harness-relative fit;
  the harness-fit rule stays advisory with the server figure shown per key.

### 6. minor — a profile 200 with absent or unparsable fields must not count as "not active"

- Severity: minor.
- Evidence: component 1's rule reads "profile 200 with `subscription_status` other than
  `active` and both plan flags false". Read literally, a payload that omits the field (or a
  200 whose body does not parse as the expected shape) satisfies "other than active" with
  flags false, removing a usable account for the ~6 h window. (Today's flags live under
  `account.*`: `scripts/quota_lib.py:321-323`.)
- Proposed change: one sentence in component 1: a 200 whose `subscription_status` or plan
  flags are absent or unparsable is "no definite answer" — keep the last known state.

### 7. minor — the launch/refresh guard's cache freshness is unspecified

- Severity: minor.
- Evidence: component 3 guards via the liveness cache ("re-checked about every 6 hours",
  Data flow: "liveness cache -> pm launch and refresh guard"). An account cancelled inside
  the cache window still passes the guard and starts, which the replay bullet's "refuses
  only on a definite answer" permits for unknown states but the note never bounds for stale
  usable states. A profile GET costs 0 tokens (`scripts/quota_lib.py:343-358`).
- Proposed change: state whether the guard accepts any cached age or re-probes when the
  entry is older than a bound, so the spec fixes one behavior.

## Checked and holds

- All 9 decided choices are carried by components 1-6 with nothing dropped; component 6
  (probe) is the mechanism behind choices 6/9 and is recorded as a pm choice with its cost
  (§2.23 form).
- Code facts: `claude_profile_data` (`scripts/quota_lib.py:343`); `capacity.sh --machine`
  lanes are only claude/chatgpt/kenari/zai (`scripts/quota_lib.py:767`), so no Atria row and
  the Atria filter applies to `aiquota`'s per-key rows (`scripts/quota`:324-341 `parse_atria`);
  `atria-usage.py` charges Claude/Codex/OpenCode usage to the key the file holds today
  (`claude_source`, `scripts/atria-usage.py:140-150`), has no Pi source and no VPS Codex
  source, and the OmniRoute ssh source is as described (`ssh`, `omni_connections`,
  `omni_history`, `charge_before_log`, `scripts/atria-usage.py:26-28,224-252`); refresh uses
  `ANJIR_CLAUDE_COMMAND` (`anjirlib/core/refresh.py:404-414`) and pm-launch sets it
  (`anjirlib/core/pm_launcher.py:173-175`); a removed lane row makes PF refuse via the
  missing-required-window path (`anjirlib/core/preflight.py:499-504`).
- Replay: 1,336 rows; lane mix kenari 178 / codex 102 / claude a 38 / zai 29; no account b
  or Atria lane in any PF record; the 8 `Atria-Dawn-Preview` runs (2026-10-04 22:20 to
  2026-10-22 07:38 WIB) carry no lane record; the transcript replay's 81 distinct tool-use
  ids in 49 sessions, 2026-10-18 09:54 to 2026-11-05 00:39 WIB, reproduces exactly from
  `facts/claude-b-refresh-commands.txt`.
- Self-check: the `--machine` lane list and the per-key Atria shape are as stated; the scan
  cost arithmetic (450 x 1.2 s ≈ 9-10 min; log2(65536/250) ≈ 8-9 requests) is consistent.
