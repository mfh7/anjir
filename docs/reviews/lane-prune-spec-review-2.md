OK

# BA spec review — LANE-PRUNE spec revision 2 (delta of `a58d592..05218f9`, whole spec re-checked)

Target: `docs/specs/2026-11-07-anjir-lane-prune-design.md` (revision 2) against `docs/intent/lane-prune.md`
(SHA-256 re-verified: `dff5434657bcdc95cb974012f1f2d6b721bc22a580faef0c59d3e19c8b9912ab`, matches the spec
header), note review 2 (`docs/reviews/lane-prune-note-review-2.md`, `OK`), the pm answers
(`.devrun/lane-prune/facts/pm-answers-spec-1.md`), my revision-1 review (`.devrun/lane-prune/facts/ba-1-review.md`,
`OK`) and the pm gate baseline (`.devrun/lane-prune/facts/gate-a58d5921acdd-3.txt`, 2234 tests, pass).

Verdict: revision 2 carries every revision-1 finding and every pm answer correctly, adds no scope, and the new
"Delivery parts" split is complete and buildable as stated. Nothing blocking. Two minor recommendations follow.

## Delta findings

None blocking. All nine revision-1 findings are carried as I proposed, verified against the sources:

- Finding 1 (Correction A): R5 now names the measured request (`POST /v1/messages`, `x-api-key`,
  `anthropic-version: 2023-06-01`, model `Atria-Dawn`, the fixed one-word message), AC5 asserts the exact
  request shape and R18 adds the `x-api-key` value to the never-logged list — all matching
  `pm-answers-spec-1.md:5-19`. The "Atria endpoint" code-fact bullet now correctly demotes the
  `/v1/chat/completions` spike figures to non-probe background.
- Finding 2 (answer 3): R15/AC13 use a recorded switch-table data constant
  (`atria-claude.key`, key 1 → key 16, `2026-10-22T00:38:12Z`), no mtime or backup read at report time;
  AC13 also pins "setting the key file's mtime ... changes no figure" — matches `pm-answers-spec-1.md:31-37`.
- Finding 3 (answers 1-2): R16 names `~/.config/opencode/atria-pi.key`, `ssh vps`, `ssh vps-dev` (plain ssh,
  no sudo) and remote-side hashing as at `scripts/atria-usage.py:288`; R17 names `ssh vps-dev` and
  `~/.config/opencode/atria-codex.key`; AC14 pins the targets — matches `pm-answers-spec-1.md:23-30`.
- Findings 4-5 (answers 4-9): the preamble names gate runs 2 and 3 as the baseline (line cites verified:
  `gate-a58d5921acdd-3.txt:8,15,960,962,1240,1242`; `gate-a58d5921acdd-2.txt:1001,1003`); AC1 pins the
  recorded profile shapes including `organization_type` (`pm-answers-spec-1.md:44-47`); the narrower 401
  reading and "no fit label" are carried in R5 and R10.
- Findings 6-9 (my notes): the R3 deadline note (`preflight.py:199` `CAPACITY_DEADLINE = 60`, used at `:336`,
  `:340` — verified), the R4 mechanism note (`scripts/quota` reads `state[name]` at `:484`/`:488`, `render`
  `present` at `:383`, pre-fill at `:500` — all verified), the R13 renamed-wrapper note and the AC12
  `charge_before_log` pin move (`tests/test_atria_usage.py:72-87`, call at `:85`, assertion at `:86` — verified)
  are all in.

### 1. minor — "Delivery parts" / AC15: the part-B-token rg does not cover `scripts/quota`

- Evidence: AC15's mechanical no-part-B-code check runs
  `rg -n 'insufficient_quota|x-api-key|quota_exhausted_at|atria-keys' scripts/quota_lib.py anjirlib/core/account_guard.py`.
  Part A does change `scripts/quota` (R4: `fetch_claude`, `lane_tick`), and the R8/R10 part-B dashboard work
  (probe scheduling, `(local count)` / `(Atria)` per-key rows) needs none of those four tokens — `--atria-every`
  already exists today (`scripts/quota:439`). A part A that wrongly shipped the Atria-lane dashboard code would
  pass that rg. The operative sentence ("changes neither `scripts/atria-usage.py` nor the Atria lane of
  `scripts/quota`") and the code review still forbid and catch it, so this cannot by itself produce a wrong
  release.
- Change: add `scripts/quota` to that rg command in AC15 (the first rg of AC15 already covers it for leaks).

### 2. minor — header "Version class": the part B summary omits the dashboard Atria lane

- Evidence: "Part B: new Atria probe, key-list mark and attribution sources, released after part A's tag" lists
  three of part B's four ownership-table units; the "Dashboard Atria lane" unit (R8, R10) is unnamed there.
  The "Delivery parts" section is the operative assignment and is complete, so no implementer decision changes.
- Change: optionally add "dashboard Atria lane" to that sentence, or leave it as a summary.

## Delivery-parts judgment (the revision-2 question)

Complete and buildable as stated:

- Assignment is total and disjoint: part A takes R1, R2 (whole), R3, R4, R11, R12, R13, R19 and the
  Claude-side R18 seams; part B takes R5-R10, R14-R17 and the Atria-side R18 seams. All 19 requirements and
  all 16 criteria appear exactly once, and each AC's "Part A"/"Part B" label matches the lists in the section
  (checked one by one). The R18 seam split covers every seam R18 names (reader/opener = network, clock → A,
  sleep/ssh/key-list path → B, cache path → A; no new Keychain access in either part).
- Part A alone builds: its units (`quota_lib.py` liveness+cache, `default_fetchers` filter, `scripts/quota`
  `fetch_claude`/`lane_tick`, `anjirlib/core/account_guard.py` + the two call sites) need no Atria code. R2
  ships whole as a generic entry store and AC2's `atria:7` case is a hand-written cache entry, so the
  keep-unknown-entries property is testable in part A without part B. The `lane_tick` change is shared code,
  not the Atria lane, and the Atria lane of `scripts/quota` (`fetch_atria`, `parse_atria`, `ATRIA_QUOTA`,
  `--atria-every`) stays as today until part B.
- Part B builds on part A: it starts from part A's tag and writes `atria:<n>` entries (with `remaining`,
  `exact`) through part A's store; no part B requirement depends on anything unshipped, and no part A
  requirement depends on part B (the pm guard loads `quota_lib.py` by file path, as PF locates
  `capacity.sh`).
- Release boundary: two minor releases, each one SemVer step over the latest tag at its time (part A 0.38.0
  over `v0.37.0` — `pyproject.toml:3` and `git describe --tags --abbrev=0` verified), consistent with §2.10's
  one-step validation per `release.sh` call and §2.23's recorded pm work-order choice. AC15's
  diff-from-previous-tag check (`scripts/atria-usage.py`, `tests/test_atria_usage.py` unchanged) and the
  full-suite pass on part A alone are checkable at part A's release.
- No scope change: the diff `a58d592..05218f9` adds only the findings' text, the pm answers' closures and the
  delivery-order section; every requirement keeps its revision-1 substance (verified requirement by
  requirement against the diff).

## Whole-spec re-check (beyond the delta)

- Traceability: `python3 scripts/traceability.py docs/specs/2026-11-07-anjir-lane-prune-design.md` →
  `OK: 19 requirements, 16 criteria`, exit 0.
- Note identity: `shasum -a 256 docs/intent/lane-prune.md` matches the spec header; note review 2 file
  exists with first line `OK`.
- Code facts re-verified at this HEAD: `quota_lib.py:1185-1188` (`human_fetchers().claude` →
  `claude_usage_data()`, no config dir), `scripts/quota:351-353` (six fixed lanes), `:383` (`present` draw),
  `:439` (`--atria-every` default 3600), `:469-489` (`lane_tick`, state reads `:484`/`:488`), `:500`
  (state pre-fill), `:836` (self-test lane list); `preflight.py:199/:336/:340`;
  `atria-usage.py:24/:27/:29/:249-250/:287-292`; `pm_launcher.py` `_session_script` (exec line ends
  `-- <executable> "$@"`, so R13's `shlex.split` parse is right); `tests/test_atria_usage.py:72-87`;
  `pyproject.toml:3` = 0.37.0, latest tag `v0.37.0`.
- Frozen behaviour protected: I3 unchanged (human output frozen, account a only), R19 adds no PF code change
  (PF's existing "missing required window" refusal, `preflight.py:499-505`, gains only a test case), AC3
  keeps `tests/test_capacity_human.py` and `tests/test_capacity.py` unchanged, and the gate's frozen check
  (`OK: 15 frozen items byte-identical to e0129c1`, `gate-a58d5921acdd-3.txt:1240`) pins modules this slice
  does not touch.
- Baseline: run 3 is 2234 tests, `OK`, `RESULT: pass` (`gate-a58d5921acdd-3.txt:960,962,1242`); the suite
  was not re-run (per brief).
- Decided choices of the note: all nine user choices and the pm choices (6 h re-check, binary search 1..65,536
  with ≤256 tolerance, 1.5 s pace) remain carried (R2-R4, R5/R6, R8-R12, R14-R17); nothing from the note is
  dropped and no behaviour beyond it is added by the delivery split.
