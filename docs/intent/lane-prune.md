# LANE-PRUNE design note

Slice: LANE-PRUNE. Intent file: `docs/intent/lane-prune.md`. Branch `lane-prune`.
Brainstorm: pm session `claude-7fa39bdf` with the user, 2026-11-07 19:47-20:14 WIB.

## In plain words

The quota screen (`aiquota`) and the capacity check that anjir runs before every seat run (`scripts/capacity.sh`)
still show accounts and keys that can no longer be used. The second Claude account (`~/.claude-b`) was suspended:
its subscription is cancelled, but its folder still exists, so both tools keep listing it as a lane that only
says "429" or "stale", and anjir could still start a pm session on it. The Atria lane counts tokens from local
logs and never asks Atria itself, so a key whose quota is used up on the Atria side still looks half full (the
Claude Code key answered `429 Token quota exhausted` while the local count said 60% used).

After this slice:

- a lane whose account or key cannot be used disappears from both tools, and comes back by itself when it can be
  used again;
- anjir refuses to start or refresh a pm session on the suspended Claude account, with a message that says why;
- an Atria key whose quota is used up is marked in the key list file, so the mark survives restarts;
- the Atria lane shows every key that was used, not only some of them.

## Components

1. Lane liveness in `scripts/quota_lib.py`: one function per lane kind answers "usable now?" with a reason and a
   check time; the answer is cached and re-checked about every 6 hours.
   - Claude account b: the profile endpoint (`claude_profile_data`) says the subscription is not active. Seen
     2026-11-07: `organization.subscription_status: "canceled"`, `billing_type: "none"`, `has_claude_max` and
     `has_claude_pro` both false. The usage API answers `HTTP 429` and cannot tell suspended from rate-limited.
     Account a (active) answers `subscription_status: "active"`, `billing_type: "stripe_subscription"`,
     `has_claude_max: true`. Not usable = profile 200 with `subscription_status` other than `"active"` and both
     plan flags false (pm choice, self-check).
   - Atria key: Atria checks the request's input tokens plus the requested `max_tokens` against the key's
     remaining quota before it runs the request, and answers `429 insufficient_quota` when they do not fit
     (`401 invalid_api_key` for an invalid key). So the remaining quota is measured by a binary search on
     `max_tokens` (component 6). Only a refusal whose error code is `insufficient_quota` (seen 2026-11-07:
     `{"error":{"message":"Token quota exhausted.","type":"atria_api_error","code":"insufficient_quota"}}`)
     counts as "does not fit"; any other answer (a 429 without that code, 5xx, network, timeout, a body that
     does not parse) stops the measurement of that key, keeps its last known state and writes no mark. A key
     is exhausted when `max_tokens: 1` is refused with `insufficient_quota` (it may still hold less than the
     probe's own input size). `GET /v1/models` answers
     200 for an exhausted key, so it is not a liveness check.
   - Measured 2026-11-07 (all 50 keys of `atria-keys.jsonl`): 9 exhausted (keys 1-6, 11, 13, 15); 41 with at
     most about 9,728 left (key 10 about 768, key 8 about 8,320); none invalid. The figure falls with use and
     did not refill in 23 minutes (key 50: 9,468 at 21:08, 9,187 at 21:31; key 10: 768, 750), so it is the
     remaining quota, not a per-request cap. Re-measured 22:10 WIB (binary search 1..12,000, 128-token steps):
     key 10 750, key 16 9,562 (about 9,718 at ~20:10), key 50 9,000; no refill after about 2 hours, so it is
     not a window allowance either. One Claude Code request is larger than 9,728 tokens, so no key
     serves Claude Code (`claude-atria` gets `429 Token quota exhausted.` even with
     `CLAUDE_CODE_MAX_OUTPUT_TOKENS=8000`).
   - A key serves a harness only while its remaining quota is at least that harness's request size. This
     harness fit is advisory: the lane shows the server figure per key, and it never removes a row. A key's
     row goes only on a definite answer (401 invalid key, or exhausted as defined above); the key list marks
     exhausted keys (component 4).
   - A profile 200 whose `subscription_status` or plan flags are absent or do not parse is no definite answer:
     the last known state stays.
2. `scripts/capacity.sh --machine` and the `aiquota` dashboard (`scripts/quota`) leave out a lane that is not
   usable: no row, no heading (user choice A). The human output of `capacity.sh` stays as it is: it is frozen
   by the user decision of 2026-10-18 (`docs/specs/2026-10-18-quota-lib-design.md` §6, pinned by
   `tests/test_capacity_human.py`), and its Claude section reads account a only (`scripts/quota_lib.py`
   `human_fetchers`), so it never showed account b. The Atria lane in `aiquota` is one row per key:
   a key that is not usable loses its row, and the heading goes when no key is usable. `capacity.sh` has no
   Atria lane.
3. PM launch and refresh (`anjirlib/core/pm_launcher.py`, `anjirlib/core/refresh.py`): a launch or refresh whose
   Claude profile is a non-usable account refuses before it starts anything, naming the account and the reason.
   The guard reads the profile fresh at each launch or refresh (one GET, no tokens); only when that read gives
   no definite answer does it use the cached state (pm choice, note review 1).
4. Key list mark: an exhausted Atria key gets a mark (field and time) in its row of
   `~/VSCode/omniroute/misc/atria-keys.jsonl`; a later probe that succeeds clears it. The key value itself is
   never printed or moved.
5. Atria attribution (`scripts/atria-usage.py`): every used key appears. Causes found 2026-11-07:
   - usage is charged to the key a client's key file holds today, not the key it held at the time of use;
     `atria-claude.key` moved from key 1 (line 4) to key 16 (line 29) on 2026-10-22
     (`atria-claude.key.bak-line4-2026-10-22`), so all of key 1's Claude Code usage is shown under key 16 and
     key 1 disappears; the slot label in `atria-keys.jsonl` still names key 1 as `claude-atria`;
   - Pi sessions are not a source, so the Pi slots (keys 2, 3, 15) never show;
   - Codex on the VPS is not a source (key 14);
   - OmniRoute no longer exists (user, 2026-11-07 20:26, said several times before). The keys it used are
     reused directly until their quota is gone. The OmniRoute ssh source in `atria-usage.py` is removed, not
     repaired; its past `usage_history` rows count only where they are already recorded locally.
6. Remaining quota per key from Atria itself. Atria has no balance endpoint (checked 2026-11-07: `/v1/usage`,
   `/v1/me`, `/v1/credits`, `/v1/balance`, `/v1/quota`, `/v1/dashboard/billing/*`, `/api/usage/token` and
   similar all 404; `/api/keys/info` answers 405 to every method; the public docs at `/docs` list only
   `x-rpm-limit`/`x-rpm-remaining` headers and "429 请求频率过高或额度不足"). The one server-side signal is the
   pre-check on `max_tokens`: a binary search between 1 and 65,536 finds the remaining quota to about 250
   tokens in about 9 requests (refused requests cost nothing; an accepted one costs about 16 output tokens).
   Atria limits each key to 50 requests per minute (`x-rpm-limit: 50`, `x-rpm-remaining` on a 200 answer,
   seen 2026-11-07 22:3x; a 429 answer carries neither header), so the probe waits about 1.5 s between
   requests (40 per minute) and pauses when `x-rpm-remaining` reaches 0.
   So Atria gives an exact figure only when less than 65,536 tokens remain; above that the lane shows the local
   count, marked as a local count.

## Data flow

Liveness probe -> cache (per lane, check time, reason) -> capacity.sh / aiquota filter; liveness cache -> pm
launch and refresh guard; Atria probe result -> `atria-keys.jsonl` mark. PF reads capacity.sh, so a removed
lane leaves PF with no row and PF refuses, as it already does for an unknown lane.

## Error handling

- A probe that fails for another reason (network, 5xx, timeout) keeps the last known state and never removes a
  lane; only a definite answer (subscription not active, 401, 429 insufficient_quota) removes it.
- No secret is printed, logged or written outside the files that already hold it.
- A probe that succeeds costs about 16 output tokens (measured); refused probes cost nothing.

## Decided choices

User words, 2026-11-07:

1. 19:47 "kalau kayak gini bisa otomatis aja ngga sih lane nya hilang?"; 20:05 "a": the lane disappears fully
   (option A), not a dimmed line.
2. 20:05 "capacity.sh perlu dicek dong, karena proses anjir sebelumnya beberapa kali menggunakan claude-b":
   capacity.sh is in scope, not only the dashboard.
3. 20:05 "begitu juga lane atria, kalau memang endpoint/key nya udah ngga valid hilangkan lane nya".
4. 20:10 "1. jelas ya": pm launch and refresh on the suspended account refuse.
5. 20:10 "2. slice anjir": this is an anjir slice, run by the pm.
6. 20:14 "ya, setuju": an exhausted key (429 insufficient_quota) counts as not usable, like an invalid key.
7. 20:14 "key tersebut ditandai di file json kalau sudah habis quotanya": the mark goes in the key list JSON.
8. 20:14 "key atria yang sudah dipakai ngga semua muncul juga di aiquota": the attribution gaps are in scope.
9. 20:26 "TIDAK ADA LAGI OMNIROUTE, key sisa omniroute masih bisa direuse sampai habis": no OmniRoute source;
   former OmniRoute keys are ordinary direct keys. "saya cuma beli key2 itu dengan kapasitas 1 key 100M
   token": no dashboard or account exists; every check works from the key alone.

pm choices (§2.23, recorded): re-check interval about 6 hours; remaining quota by binary search on
`max_tokens` (1 to 65,536, about 250-token steps, about 1.5 s between requests: note review 1 found that
1.2 s equals the 50-per-minute key limit).

Self-check (§2.12 check 1), pm `claude-065e34c0`, 2026-11-07 ~21:50 WIB. Every decided choice was checked
against the user's words above and against `docs/process.md` §2.12, §2.23:

- Choices 1-3, 6: component 2 removes a lane that is not usable. `capacity.sh --machine` prints no Atria row
  today (only chatgpt, claude, kenari, zai), so for Atria the filter applies to the `aiquota` lane, which is one
  row per key (`scripts/quota` `parse_atria`): a key that is not usable loses its row, and the Atria heading
  goes when no key is usable. Added to component 2.
- Choice 4: component 3 refuses. S4 spike (2026-11-07 ~21:48, `claude_profile_data`): account a answers
  `subscription_status: "active"`, `billing_type: "stripe_subscription"`, `has_claude_max: true`; account b
  answers `"canceled"`, `"none"`, both plan flags false. pm choice (§2.23): an account is not usable when the
  profile answers 200 with `subscription_status` other than `"active"` and both plan flags false; any other
  failure keeps the last state (Error handling). A suspended account's profile stays unseen; it falls under
  the same rule only if it answers that way, else it keeps showing as today. Added to component 1; S4 closed.
- Choices 5, 7, 8, 9: components 4 and 5 match; no OmniRoute source is kept or repaired.
- Cost of the Atria probe (Error handling): one full scan is about 9 requests per key, about 450 requests for
  50 keys, about 11-12 minutes at 1.5 s; the 6-hour re-check bounds it. Recorded for the spec.
- §2.23: pm choices are recorded as pm choices; no intent change; no new cost beyond the probe tokens.

Recorded-runs replay (§2.12 check 2), pm `claude-065e34c0`, 2026-11-07 ~21:55 WIB, on `~/.anjir/state.db`
(1,336 `seat_runs`) and the pm transcripts in `~/.claude/projects/-Users-user-VSCode-anjir/*.jsonl`:

- Lane filter (components 2, 4): 348 runs carry a PF record (`pf_json`); their lanes are kenari 178, codex 102,
  claude account a 38, zai 29, and one 2023 test row (`r-37483264166f`) whose PF record has no lane (refused
  at P1). None used Claude account b or an Atria lane, so the filter
  refuses 0 of them. The 8 Atria runs (`Atria-Dawn-Preview`, 2026-10-04 to 10-22) predate PF and carry no
  lane record.
- PM guard (component 3): `seat_runs` holds 12 `pm-session` rows (2026-10-26 15:05 to 2026-11-02 20:50 WIB),
  and none of them, nor any other `state.db` table, records which Claude config dir a session used (`~/.claude-b/projects` is a symlink to `~/.claude/projects`, so transcript
  paths do not tell the accounts apart). The transcripts hold 81 Bash calls (distinct
  tool-use ids) that begin `ANJIR_CLAUDE_COMMAND=/Users/user/.local/bin/claude-b anjir refresh ...`, found in
  49 transcript files, dated 2026-10-18 09:54 to 2026-11-05 00:39 WIB (script and output in
  `.devrun/lane-prune/facts/`: `claude_b_refresh_replay.py`, `claude-b-refresh-commands.txt`; the replay's own
  session is left out). The successors
  they started worked on account b (their transcripts continue), so account b was usable then; each was the
  process the user asked for (user 2026-11-04 21:08: refresh stays on
  claude-b while account A's week is spent). The guard refuses only on a definite "not active" profile answer,
  so it refuses 0 of these at their time; with today's profile (`subscription_status: "canceled"`) it refuses
  every one, and the process no longer requires any of them.

Note review (§2.12 check 3): review 1, zai/glm-5.3, run `r-9ca6c8c93697` (seat spec-reviewer, phase spec),
clone of `eab2d10`, 2026-11-07 22:14-22:26 WIB: `blocking`. The pm checked each cited fact against the source:

| finding | pm check | change |
| --- | --- | --- |
| 1 blocking: a rate-limit 429 can read as "does not fit" | accepted; one probe on key 50: 200 carries `x-rpm-limit: 50`, quota 429 carries `code: "insufficient_quota"`; 1.2 s pace = 50/min | components 1 and 6, pm choices: only `insufficient_quota` counts; other answers stop, keep state, no mark; 1.5 s pace |
| 2 minor: 347 PF rows, no 2023 PF row | refuted in part: 348 rows have `pf_json`; `r-37483264166f` (2023) has a PF record without a lane, absent from the fact CSV, which had no `pf_json` column | replay bullet names the row |
| 3 minor: 12 pm-session rows exist | accepted (10 seat `pm`, 2 seat `project-manager`) | replay bullet reworded |
| 4 minor: human output frozen, reads account a only | accepted (`human_fetchers`, quota-lib spec §6, `tests/test_capacity_human.py`) | component 2: `--machine` and `aiquota` only; human output unchanged |
| 5 minor: harness fit vs row filter | accepted | component 1: harness fit advisory, row goes only on a definite answer |
| 6 minor: profile 200 with absent fields | accepted | component 1: no definite answer |
| 7 minor: guard cache age | accepted | component 3: fresh profile read per launch or refresh |

## Open unknowns needing a spike

- S1 (answered 2026-11-07): Pi records each assistant message with `provider: "atria"` and `usage`
  (`input`, `output`, `cacheRead`, `cacheWrite`) in `~/.pi/agent/sessions/**/*.jsonl`. Tally: Mac mini 1,883
  tokens (2026-10-13), VPS `user` 1,591 (2026-10-12), VPS `dev` 20,583,511 (2026-10-10 to 10-12).
- S2 (answered for reachable machines): key per harness, by hash of each key file. Key 1: `claude-atria` until
  2026-10-22 (`atria-claude.key.bak-line4-2026-10-22`); key 16: `claude-atria` since. Key 2: Pi, VPS `user`.
  Key 3: Pi, Mac mini. Key 6: Mac mini `~/Backups/omniroute/keys/atria.key` and VPS `user`
  `~/.config/opencode/atria.key`. Key 11: OpenCode, Mac mini. Key 12: `atria-codex.key`, Mac mini. Key 13:
  OpenCode, VPS `dev`. Key 14: `atria-codex.key`, VPS `dev`. Key 15: Pi, VPS `dev`. Keys 4 and 5: in no file
  on the Mac mini or the VPS; the MacBook was unreachable (10.10.10.2, 100.88.88.88). Local logs explain about
  120M of the 5,000M bought; the rest is not recorded on any reachable machine and Atria offers no way to trace
  it.
- S3 (answered 2026-11-07): the pre-check counts input tokens (about 3.6k input with `max_tokens: 5000` was
  refused on a key with about 9.7k left).
- S4 (closed 2026-11-07 ~21:48): active (account a) and cancelled (account b) profile states seen; the rule in
  component 1 covers them. A suspended state is not seen and needs no spike: the rule removes it only on the
  same definite answer.

## Seats for this slice

Per §2.17 and §2.23 at launch time; OpenAI quota is out until 2026-11-08 08:51 WIB, so OpenAI seats take the
standing substitute. The pm records each seat's model when it launches.

## User approval

Approved with the start signal: user 2026-11-07 21:40 WIB, "lane-prune OK, mulai".
