# MP1 — a sandboxed PM can do PM work (multi-project)

Status: draft
Revision: 3
Design note: docs/intent/mp1.md
Intent: docs/intent/mp1.md
superpowers: 6.4.2; pinned path `~/.codex/plugins/cache/openai-curated-remote/superpowers/6.4.2/skills/` (no longer on this machine, see the decision row of 2026-10-31); copy `.devrun/mp1/facts/superpowers-6.4.2/`
Version class: patch

Rules: docs/process.md §2.1, §2.7, §2.9, §2.12, §2.13, §2.14.

## Outcome and invariants

A PM started through `anjir pm-launch` can record state in the anjir database at the fixed `{home}/.anjir` — a relocated bridge home or a bootstrap `stores.state` stays unwritable to a PM (`scripts/install.sh:12-15`) — run `git add` and `git commit` in its granted repositories, and run Claude Bash tool commands whose temp files stop being denied on the Mac; the new R3 entries carry `vps_grant` null, so `/tmp` temp files stay read-only on the VPS (PX8 line 161). Worker seats stay exactly as restricted as today; the only seat change is the wider `claude-*-cwd` star of design-note choice 4. Data flow is unchanged (the runner expands the write list and compiles the profile; `pm-launch` execs the backend with it), so PM row policy hashes change and seat hashes change only through choice 4. Error handling is unchanged: a denied write stays denied and is reported in `seat_write_reports`; no fallback is added.

## Ownership and boundaries

Code: `anjirlib/core/seat_sandbox.py`, `anjirlib/core/seat-write-list.json`, `anjirlib/core/seat_runner.py` (`_pm_argv_prefix`, `:2047`, the only PM caller of `vps_argv`, must pass `pm=True`; its Mac arm already passes it at `:2041`), tests `tests/test_seat_sandbox.py` and `tests/test_pm_launcher.py`. `docs/specs/2026-10-17-anjir-px8-design.md` is frozen history; the section below records what this spec supersedes. F-V2-3 (cross-project `anjir status` leakage) is out of scope and becomes a backlog row (choice 7). The choice-8 denials stay denied: rtk `history.db`, ponytail `band/`, pnpm dlx, notebooklm, Claude self-update (`~/.local/bin/claude`, `~/.local/share/claude/versions/`). No version of `~/.anjir` is installed by this slice (choice 10); the V2 rerun runs after the merge, on the installed build, not on a private home or runner (choice 9; see Post-merge check). R3 changes the deployed policy, so `deployment_policy_hash` changes (`anjirlib/core/seat_sandbox.py:408-411`); rewriting the deployment status file is a deployment step of that install, and until it is rewritten VPS Claude seats refuse with `claude-vps-unavailable` (`anjirlib/core/seat_sandbox.py:449`; `anjirlib/core/seat_runner.py:1483`).

## Overrides of the PX8 spec

`docs/specs/2026-10-17-anjir-px8-design.md` is not edited; each row states the old text, the new rule and the reason.

- Line 117 — old: "`{tmp}/claude-{uid}/fswatch-probe-*` pattern; `{tmp}/claude-*-cwd` pattern, with the star constrained to decimal pid digits for this entry | null for each". New: the `claude-*-cwd` star accepts lowercase hex; decimal keeps matching, the compiled star names lowercase hex only, and the Mac regex match ignores case (R4). Reason: Claude 2.1.316 builds the name as `claude-${id}-cwd` with hex ids (`cc07`, `63a0`; `.devrun/mp1/facts/pm-denials.md`); the decimal rule came from an older build (choice 4).
- Line 133 — old: "pattern grants `(regex #\"^<escaped absolute parent>/<escaped stem>[^/]*<escaped suffix>$\")`; decimal-pid pattern uses `[0-9]+`". New: that pattern's star uses `[0-9a-f]+` (R4). Reason: line 117's rule restated for the Mac profile compile; overridden with it.
- Line 135 — old: "Add final `.git` deny rules, and explicit final denies for anjir home and `/private/tmp/anjir-ctl`, except the run's control literal. PM profiles do not allow that control directory." New: the final `.git` and anjir-home denies are rules for seats; a PM profile carries neither, and the final deny on the control directory stays (R1, R2). Reason: the old text did not say the rule was seat-only, while line 270 grants `{home}/.anjir` and the main repository to the PM, and the PM's duties include commits and release steps; the `pm-anjir-home` grant has been dead since `22482f8` (choices 1, 2).
- Line 147 — old: "`[--ro-bind <cwd>/.git <cwd>/.git]` ... only when `.git` is a directory (clone)". New: that read-only `.git` bind is a rule for seats; with `pm=True` the argv adds no read-only bind of the cwd `.git` (R1). Reason: the `.git` carve-out is seat-only, as line 135's denies are, and line 270 grants the main repository to the PM, whose duties include commits and release steps (choices 1, 5).
- Line 157 — old: "Include extra read-only binds for anjir home if it is nested in an otherwise writable grant". New: with `pm=True` no `anjir_home` read-only bind is added, nested or not (R2). Reason: line 270 grants `{home}/.anjir` to the PM (choice 1).
- Line 270 — old: "PM entries in the same JSON file: main repository and project worktrees root; `{home}/.anjir`; ... `{home}/.remember/run`; all shared caches. ... The host control directory is not granted." New: the `pm` list additionally carries the pattern entries `{tmp}/claude-*-cwd` and `{tmp}/zsh*`, both `vps_grant` null; the rest of the enumeration and the ungranted host control directory stand (R3). Reason: the Claude Bash tool temp files were denied to the PM (`r-e4970f7cdd20`; `.devrun/mp1/facts/pm-denials.md`; choice 3).

## Requirements

- **R1** `expand_policy` builds the seat-only exclusions for seats only: with `pm=True` the `readonly` list carries neither the `anjir-home` entry nor the `git` exclusion (`anjirlib/core/seat_sandbox.py:352-353`); seat expansion is unchanged.
- **R2** `vps_argv` takes a `pm` keyword as `mac_profile` does (`anjirlib/core/seat_sandbox.py:857`, `:900`); with `pm=True` it adds no `anjir_home` read-only bind (`:935-937`) and no read-only bind of the cwd `.git` (`:932-934`, the exclusion R1 drops), and `_pm_argv_prefix`, its only PM caller, passes `pm=True` (`anjirlib/core/seat_runner.py:2047`), so the real VPS PM argv changes, not just the helper. No `pm` key enters the expanded snapshot.
- **R3** The `pm` list of `anjirlib/core/seat-write-list.json` (line 38) gains two entries of `kind` pattern, `shared` false, `vps_grant` null, for `{tmp}/claude-*-cwd` and `{tmp}/zsh*`, with ids under the list's `pm-` scheme.
- **R4** The `claude-*-cwd` star accepts lowercase hex, not decimal only: the constant `DECIMAL_PID_PATTERNS` (`anjirlib/core/seat_sandbox.py:51`) is renamed and the plan fixes the new name — the note names none — while the star compiles to `[0-9a-f]+` instead of `[0-9]+` (`:851`). The compiled star names lowercase hex only, and the Mac regex match ignores case; nothing that matched before stops matching. The test at `tests/test_seat_sandbox.py:744-748` changes with it, and `tests/test_pm_launcher.py:1030`, which asserts the PM anjir-home deny, is named as changing too (it flips with R1's PM profile).
- **R5** Under a PM profile, `git add` and `git commit` in the granted main repository and worktrees succeed (finding F-V2-5, same cause and code line as F-V2-2): the cwd `.git` carve-out no longer applies to PM profiles.

## Acceptance criteria

- **AC1** (R1, R2, R4) Seat runs keep every limit they have today: a seat Mac profile still carries the final `.git` and anjir-home denies and the VPS argv still binds both read-only (`tests/test_seat_sandbox.py:749-758` keeps passing); a seat's write to its `.git` and to `~/.anjir` stays denied on Mac and on VPS; the only seat change is R4's wider star.
- **AC2** (R2) No `pm` key enters the snapshot (`anjirlib/core/seat_sandbox.py:297-306` keys unchanged) and the snapshot keeps the raw `*` (`tests/test_seat_sandbox.py:353`), so the seat `write_list_hash` is byte-identical and the seat profile differs only by the one regex star; PM row hashes change.
- **AC3** (R1, R2) The final deny on the control directory stays in a PM profile (`anjirlib/core/seat_sandbox.py:890`): a PM write under the control root stays denied (choice 2).
- **AC4** (R4) `claude-beef-cwd` matches the star, `claude-123-cwd` still matches, the compiled star text is exactly `[0-9a-f]+`, and a name with non-hex characters, `claude-ZZ-cwd`, is refused (updated `tests/test_seat_sandbox.py` decimal-star test; host record `.devrun/mp1/facts/host-proof-task3.txt`).
- **AC5** (R3) The choice-8 denials of `.devrun/mp1/facts/pm-denials.md` stay denied — rtk `history.db`, ponytail `band/`, pnpm dlx, notebooklm, `~/.local/bin/claude`, `~/.local/share/claude/versions/` — and no list entry grants them.
- **AC6** (R1, R2, R3) No fallback is added: a denied write stays denied and is reported in `seat_write_reports` (the remaining choice-8 PM denials keep appearing there).
- **AC7** (R1, R2) Spike reversal under `pm=True` on Mac: writing `<home>/.anjir/state.db` succeeds (spike rc 1 → 0), and the argv prefix that `_pm_argv_prefix` (`anjirlib/core/seat_runner.py:2047`) returns for the VPS — not a direct `vps_argv` call — adds no `--ro-bind` of the anjir home and no read-only bind of the cwd `.git`.
- **AC8** (R1, R5) Spike reversal under `pm=True`, run on a clone and on a linked worktree: `git add` succeeds (spike rc 128 `Unable to create ... index.lock` → 0) and `git commit` succeeds (rc 128 → 0); the plain repo write stays rc 0.
- **AC9** (R3, R4) Spike reversal under `pm=True`: writing `{tmp}/claude-<hex>-cwd` succeeds (spike rc 1 → 0), and so do a decimal `claude-<decimal>-cwd` (spike rc 1) and a `{tmp}/zsh<x>` temp file (`.devrun/mp1/facts/pm-denials.md:20-23`).

## Post-merge check

After the merge and the user's install OK, the pm runs the V2 checks C1 to C10 of `.devrun/mp1/facts/verify-v2-multipm.md` as written, on the installed build with the live project A, while no seat run is active (choice 9). Choice 6 applies to C2: if C2 still fails after the fix, F-V2-1 goes to the backlog, not into this slice. A failure of any check there is a new slice. The merge does not wait for this check, and the merge request states that the two-PM proof comes after the merge.

## Open questions

- The entry ids of the two new `pm` patterns (R3) are not fixed by the note; the plan names them under the list's `pm-` scheme.

## Change log

| Revision | Finding | Section changed | Evidence |
| --- | --- | --- | --- |
| 1 | First specification of the MP1 design note: requirements R1–R5, criteria AC1–AC11, PX8 overrides | all | `docs/intent/mp1.md`; `.devrun/mp1/facts/spec-facts.txt` |
| 2 | BA round 1 finding 1 (blocking): VPS PM had no owner — `seat_runner.py` outside Ownership, R2 lacked the caller fix, AC7 could pass on a direct `vps_argv` call | Ownership, R2, AC7 | `anjirlib/core/seat_runner.py:2047` (only PM `vps_argv` call, no `pm=True`), `:2041` (Mac arm passes it); `.devrun/mp1/facts/ba-1-REVIEW.md` |
| 2 | BA round 1 finding 2 (blocking): AC10/AC11 unmeetable as written (vacuous private home, wrong `--anjir-home` meaning, unreachable private runner); removed, no private runner or home | AC10–AC11 removed, Post-merge check added, Ownership, Open questions | `docs/intent/mp1.md` choice 9 (revised after BA round 1); `.devrun/mp1/facts/verify-v2-multipm.md`; pm answer 2 |
| 2 | BA round 1 finding 3: AC9 covered neither `{tmp}/zsh*` nor the decimal cwd file | AC9 | `.devrun/mp1/facts/pm-denials.md:20-23`; note spike line "write `claude-<decimal>-cwd` rc 1" |
| 2 | BA round 1 finding 4: seat hash question answerable from code; VPS deployment consequence missing | AC2, Ownership, Open questions (first bullet removed) | `tests/test_seat_sandbox.py:353`; `anjirlib/core/seat_sandbox.py:851`, `:408-411`, `:449`; `anjirlib/core/seat_runner.py:1483` |
| 2 | BA round 1 finding 5: R1/R2 reverse PX8 lines 147 and 157 with no override rows | Overrides of the PX8 spec | `docs/specs/2026-10-17-anjir-px8-design.md` lines 147, 157 |
| 2 | BA round 1 finding 6: Outcome claimed VPS temp files and any ledger home | Outcome and invariants | PX8 line 161 (`vps_grant` null keeps `/tmp` read-only); `scripts/install.sh:12-15` |
| 2 | BA round 1 finding 7: AC8 named no fixtures; nothing checked the PM VPS `.git` bind | AC7, AC8 | `anjirlib/core/seat_sandbox.py:932-934` (`.git` ro comes from the exclusion R1 drops); PX8 line 147 |
| 2 | BA round 1 finding 8: "renamed per the note's wording" pointed at nothing; `tests/test_pm_launcher.py:1030` unnamed | R4 | `docs/intent/mp1.md` choice 4 (names no new constant); `tests/test_pm_launcher.py:1030` (asserts the PM anjir-home deny) |
| 3 | Host-run correction: the line-117 override row claimed "uppercase hex stays unmatched"; the Seatbelt regex match ignores case on the Mac, so no compiled star can refuse uppercase hex | Overrides of the PX8 spec (line 117 row) | `.devrun/mp1/facts/host-proof-task3.txt` (minimal profile: `claude-BEEF-cwd` rc 0, `claude-ZZ-cwd` rc 1 under `[0-9a-f]+`); `docs/decisions.md` 2026-10-31 row "MP1 AC4's clause" |
| 3 | Host-run correction: R4 claimed "Uppercase hex stays unmatched"; the star stays `[0-9a-f]+` and no compiled star can refuse uppercase hex on the Mac | R4 | `.devrun/mp1/facts/host-proof-task3.txt`; `docs/intent/mp1.md` choice 4 (corrected 2026-10-31) |
| 3 | Host-run correction: AC4 refused `claude-BEEF-cwd`; replaced with the exact star text `[0-9a-f]+` and the non-hex refuse arm `claude-ZZ-cwd`; Evidence points at the host record | AC4 | `.devrun/mp1/facts/host-proof-task3.txt` (`claude-beef-cwd` rc 0, `claude-123-cwd` rc 0, `claude-ZZ-cwd` rc 1); `docs/decisions.md` 2026-10-31 row "MP1 AC4's clause" |
| 3 | Sweep for other lines claiming uppercase hex is refused: none beyond the three lines above | none (no section changed) | `grep -ni "uppercase\|beef" docs/specs/2026-10-31-anjir-mp1-design.md` at revision 2: hits lines 24, 36, 44 only (recorded in `.devrun/mp1/facts/spec-facts.txt`) |
