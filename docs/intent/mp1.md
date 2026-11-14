# MP1 — a sandboxed PM can do PM work (multi-project)

## User's words

2026-10-31 17:32 WIB, verbatim: "anjir-pi prioritas 1 itu bukan berarti task lain dikesampingkan, kalau ada yang tetap bisa dikerjakan parallel tanpa saling bergantung harusnya tetap dikerjakan!"

The pm's refresh note of 17:33 WIB records what that decision covers: the multi-project fix starts now, in parallel with PI-N1, and neither waits for the other. Scope named there: F-V2-2, F-V2-4, then a rerun of V2 checks C6-C9 per `.devrun/pm/verify-v2-multipm.md`; F-V2-1 and F-V2-3 only if they prove to be the same cause. That note is the pm's record, not the user's words.

2026-10-31 ~18:30 WIB, the user's answer to the pm's question on how to run the real two-PM test, option chosen verbatim: "Setelah merge (Rekomendasi)".

## In plain words

Two projects should each be able to have their own project manager session on one Mac. On 2026-10-29 a test tried this and failed. A PM started through `anjir pm-launch` runs inside a sandbox that limits where it may write. That sandbox was built for worker seats, and three of its seat-only limits were also applied to the PM. So the PM cannot record anything in anjir's database, cannot commit to git, and every shell command it runs reports an error.

The live PM has not noticed, because it runs outside the sandbox in the user's terminal. This slice lifts those limits for the PM only. Worker seats stay exactly as restricted as they are today. After the merge and the install, the part of the test that could not run gets run.

## Components

1. `anjirlib/core/seat_sandbox.py` `expand_policy`: the `readonly` list, which holds `anjir-home` and the cwd `git` exclusion, is built the same way for `pm=True` and for seats.
2. `anjirlib/core/seat_sandbox.py` `vps_argv`: adds `anjir_home` as a read-only bind on its own, independently of `readonly`. Fixing component 1 alone does not fix the VPS. Its only PM caller, `anjirlib/core/seat_runner.py` `_pm_argv_prefix` (`:2047`), must pass the new keyword, so that file joins the scope.
3. `anjirlib/core/seat-write-list.json` `pm` list: has no grant for the shell temp files of the Claude Bash tool.
4. `anjirlib/core/seat_sandbox.py` `DECIMAL_PID_PATTERNS`: limits the seat pattern `{tmp}/claude-*-cwd` to decimal digits.
5. Docs: `docs/specs/2026-10-17-anjir-px8-design.md` is frozen history; the new spec states which of its lines it overrides.

## Data flow

Unchanged. The runner expands the write list and compiles the profile; `pm-launch` execs the backend with it. Only the content of a PM policy changes. Consequence: the policy hash of PM rows changes, seat hashes change only through the widened seat pattern of choice 4.

## Error handling

Unchanged: a denied write stays a denied write, reported in `seat_write_reports`. No new fallback.

## Decided choices

1. **Seat-only exclusions apply to seats only.** With `pm=True`, `expand_policy` adds neither `anjir-home` nor `git`, and `vps_argv` adds no `anjir_home` read-only bind. `vps_argv` takes a `pm` keyword as `mac_profile` does, because its input carries no PM marker; a `pm` key in the snapshot would change seat hashes. Basis: this reads PX8 spec line 135 as a rule for seats, which its text does not say outright; line 270 grants `{home}/.anjir` and the main repository to the PM, and the PM's duties include commits and release steps (`docs/process.md` §2.12, §2.10). The grant `pm-anjir-home` has been dead since `22482f8`. A PM needs no narrower list here because the live PM already runs with no sandbox at all.
2. **The final deny on the control directory stays for PMs.** Spec line 270 says the host control directory is not granted.
3. **The PM list gains patterns for the Claude Bash tool temp files**: `{tmp}/claude-*-cwd` and `{tmp}/zsh*`. Basis: `seat_write_reports` for `r-e4970f7cdd20`. Both have `vps_grant` null, same as the seat entry.
4. **The `claude-*-cwd` star accepts lowercase hex, not decimal only.** Basis: the Claude 2.1.316 binary builds the name as `claude-${id}-cwd`; both recorded names are hex (`cc07`, `63a0`). The decimal rule came from `docs/evidence/px8/probes-pm.md:95`, which was true of an older build, and this overrides PX8 spec line 117. Seats are widened too, to names such as `claude-beef-cwd`; nothing that matched before stops matching, since decimal digits are hex digits. The compiled star names lowercase hex only; the macOS Seatbelt regex match ignores case (the host run of 2026-10-31: `claude-BEEF-cwd` rc 0, `claude-ZZ-cwd` rc 1, under a bare `[0-9a-f]+` grant), so uppercase hex is not refused on the Mac and this slice makes no claim that it is. The constant `DECIMAL_PID_PATTERNS` and the test at `tests/test_seat_sandbox.py:743` change with it.
5. **`git add` and `git commit` under a PM profile join the scope** as new finding F-V2-5. It has the same cause and the same line as F-V2-2, and without it a contained PM cannot do its release steps. Spike result below.
6. **F-V2-1 is treated as probably the same cause and proven at rerun check C2.** If C2 still fails after the fix it goes to the backlog, not into this slice.
7. **F-V2-3 is out of scope.** `anjir status` showing another project's undelivered events is a query-scope defect in another module, a different cause. It becomes a backlog row.
8. **Denials of the user's own tools stay denied**: rtk `history.db`, ponytail `band/`, pnpm dlx, notebooklm, Claude self-update (`~/.local/bin/claude`, `~/.local/share/claude/versions/`). Not anjir's to grant here; recorded as a note.
9. **The real two-PM rerun runs after the merge, on the installed build, not on a private runner.** Revised after BA round 1, user's answer above. A private runner cannot serve `pm-launch` without new code: `pm_launcher.py:159` calls `ensure_runner` with no endpoint and `seat_recorder.py:411` calls `connect_runner()` with no endpoint, so both use the fixed uid-wide socket; project A would also be absent from a private home, so checks that compare against A would pass vacuously. Before the merge the proof is unit tests plus real `sandbox-exec` runs on the Mac of the compiled PM profile. After the merge and the user's install OK, the pm runs V2 checks C1 to C10 of `.devrun/pm/verify-v2-multipm.md` as written, with the live project A, while no seat run is active. A failure there is a new slice; the merge does not wait for this rerun, and the slice's merge request states that the two-PM proof comes after it.
10. **No version of `~/.anjir` is installed by this slice before the merge.** Installing after merge is the user's OK as usual.

## Check results (§2.12)

1. PM self-check: each choice read against the user's words and §2.17. Choice 5 and the `{tmp}/zsh*` half of choice 3 go beyond the named F-V2 list. They are kept because they share the cause and the rerun cannot pass without them; both are reported to the user.
2. Replay on recorded runs (`state.db`, 2026-10-31): 5 `pm-session` rows, 160 `seat`, 19 `refusal`. This change only widens PM writes, so it refuses nothing. Of the PM denials, 34 hit `~/.anjir` and 6 hit Claude or zsh temp files; these stop. 21 remain, all in choice 8. Seat denials on `.git` (1336) and `~/.anjir` (73) must not change: AC.
3. Headless review: `r-dbffbe8e5e64`, `zai/glm-5.3`, thinking low, bounded brief, `OK`; findings taken into choices 1, 2, 4, 8 and this check. Delta review of those changes: `r-cb9cd34e5dd8`, `OK`. The revision of choice 9 after BA round 1 has its review in `docs/decisions.md`.

Spike 2026-10-31, master `acac6b8`, profile compiled with `pm=True` on a fixture, run with `sandbox-exec`: write `.anjir/state.db` rc 1; `git add` rc 128 `Unable to create ... index.lock`; `git commit` rc 128; plain write in repo rc 0; write `claude-<hex>-cwd` rc 1; write `claude-<decimal>-cwd` rc 1. Script `<pm scratch>/v2fix/spike_git.py`.

## Open unknowns needing a spike

None.

## Seats for this slice

The ChatGPT lane is paused to 19:19 WIB and PI-N1 has first claim on it. kenari reads `state=unknown reason=config`.

| seat | model | basis |
| --- | --- | --- |
| design-note review | `zai/glm-5.3`, thinking low, bounded brief | user 2026-10-31 17:45 WIB: "task ini berapa besar? kalau tidak besar, bisa gunakan GLM dengan batasan pekerjaan jelas, mungkin bisa think levelnya diturunkan sedikit". The review is small: one note, six claims, three code files. Atria, named by §2.12 check 3, is retired (user 17:41 WIB, "atria sudah pensiun"). Z.ai read at 17:46 WIB: 5h 342/2000, weekly 1854/10000 |
| spec author, plan author | `zai/glm-5.3` | decision row of 2026-10-15 (PI1) as precedent; Z.ai 5h 290/2000, weekly 1801/10000 |
| BA, plan review, code review | Opus | §2.17 |
| dry run, developer | decided at the plan | kenari reads unknown; the user limits Sonnet load on the PM's account |
| QA | decided at the plan | |

## User approval

Start signal: the user's words above. Merge needs the user's OK as usual.

Rules: docs/process.md §2.12, §2.17.
