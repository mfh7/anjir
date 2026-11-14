Plan-mode note: I wrote no plan file, because this task allows no file writes and the review is read-only. Report below.

# BA review, PX8 spec revision 2, round 2 (delta)

All ten round-1 findings are closed. I found four minor gaps and no blocking ones. I checked the design note hash (`086c439a…` matches) and the cited facts in the copy.

## Round-1 findings

| # | Status | Evidence |
|---|---|---|
| 1 `cwd_key` | Closed | §5 now defines `{cwd_key}` as `_encode_cwd(os.path.realpath(cwd))` with the `[A-Za-z0-9]` rule. The encoder is at `context.py:30-35`, and the callers at `context.py:45` and `refresh.py:137` match. AC4 adds a `.`/`_`/space cwd plus a symlink case. AC5 and AC16 record the real directory names Claude creates. See N2 for a residual gap. |
| 2 Baseline | Closed | §1 names the in-checkout TMPDIR as the cause. §12 drops the in-repo fallback and uses `/tmp/anjir/<p>/gate-<slice>/`. R17 and §14 drop the git-ceiling work. AC14 and AC20 are re-based on 818 tests with no waiver. `py312.err:328-330` and `py315.err:808-810` show `Ran 818 tests` and `OK`. `gate-px8m.sh:6-7` used a TMPDIR under the scratchpad, outside any git tree. See N1 for a residual gap. |
| 3 Counts and cites | Closed | §17 now says 818 + 40 = 858. The new-file table still sums to 40 (13+9+12+6). The three `/tmp` sites are cited by class and test name, and the sources confirm them (`test_pi_adapter.py:137`, `test_send.py:351`, `test_pi_register.py:27`). The AC1 and AC10 carrier methods all exist at the cited lines in `test_containment.py` and `test_gate.py`. |
| 4 Marketplaces lock | Closed | §5 table and prose now say `null` / `expected-denied`. No leftover mention of a plugins parent in the spec. |
| 5 Operator files | Closed | §4, §15 (twice) and §18 state that `.devrun/<slice>/` is seat-writable for developer seats. The `.git` carve-out is flagged as a spec addition beyond D9, with AC6 `vps-git.md` as its evidence. |
| 6 VPS Trash | Closed in text, with a minor gap | §13 adds `{home}/.local/share/Trash` to the VPS PM list. §14 adds the EXDEV and `mv` wording. See N3. |
| 7 VPS control dir and markers | Closed in text, with a minor gap | §7 names `/tmp/anjir-ctl`, read-only under `--ro-bind / /`, with no writable bind. §7 and §8 mark `execve`, `-s 4096` and the VPS marker probe as unspiked and name QA's verifier. `probes-pm.md:224-226,393` support the "spiked set" claim. See N3. |
| 8 Extra runs | Closed | §16 drops the extra runs and accepts `seats=0`. R19 and AC18 are consistent with that. |
| 9 VPS PM harnesses | Closed | R14, AC11, AC16 and §18 make Pi the VPS PM gate, keep Claude as L3, and make a refused VPS Claude seat acceptable when release notes name the gap. |
| 10 Citation and §18 | Closed | `install.sh` is 24 lines, and §16 now cites `1-24`. The §18 overclaim is replaced with a statement that is true. |

I do not disagree with any pm decision in `ba-1-pm-answers.md`.

## New findings (all minor)

**N1. §12 gate fallback mechanics are undefined, and AC10 does not cover them.**
- Location: §12 gate paragraph, AC10.
- Evidence:
  - The spec says "if unset create/use `/tmp/anjir/<p>/gate-<slice>/`" and "reject an in-checkout TMPDIR".
  - `scripts/gate.sh` is POSIX shell. The spec does not say how `<p>` (the first 8 characters of the project id) is computed in shell, or how "in-checkout" is detected. It also gives no exit code for the rejection.
  - The directory is 34+len(slice) bytes on Mac. The 43-byte AF_UNIX budget (§14) is exceeded once a slice name is longer than 9 characters.
  - No cleanup owner is named for the directory. §14's Trash rule covers run areas only.
  - AC10's "both env-i TMPDIR values" does not cover the unset-to-fallback case, the preserved caller TMPDIR, or the rejection.
- After the fix: the spec states the `<p>` source, the detection rule, the rejection exit code and the slice-length rule (a bound or a hash). It also names who cleans the directory. AC10 lists the three TMPDIR cases.

**N2. The shared encoder's effect on existing callers is unstated.**
- Location: §5.
- Evidence: `context.py:45` encodes the stored `row["cwd"]` as given, and `refresh.py:137` hard-codes `/private/tmp`. Neither calls `realpath`. The spec says "one shared encoder on the resolved cwd… not three implementations", but it does not say whether these two callers change. It does not say where the shared function lives, since `_encode_cwd` is private. AC4 covers expansion only.
- After the fix: the spec states one of two things. Either both callers resolve before encoding and a named test pins that, or they stay unchanged and the spec says why the stored cwd is already resolved.

**N3. AC6 and AC13 were not updated to carry the verifiers that §7, §8 and §14 assign to them.**
- Location: AC6, AC13, §14.
- Evidence:
  - The revision-2 diff has no AC6 or AC13 hunk. AC6's text does not list leader identification, truncated paths or the marker-probe checks that §7 and §8 assign to `vps-enforcement.md`.
  - AC13's `pi-resume.md` has no Trash-move step and does not say it runs on VPS. §14 assigns that check to it.
  - §14 states "crosses file systems (`EXDEV`)" as fact. No evidence shows `/tmp` and `$HOME` are separate file systems on the VPS.
  - On the VPS PM list, whether the generic `{home}/.Trash` entry is bound or skipped is ambiguous. §13 says "no Mac-only directories".
- After the fix: AC6 and AC13 list these checks, with host and Trash-move steps. The EXDEV wording becomes "may cross". The spec says whether `{home}/.Trash` applies on the VPS.

**N4. Accepted-limit scope for developer seats.**
- Location: §4, §18.
- Evidence: the limit names the log, briefs, stamp and facts as seat-writable. Verdict extraction reads that same log (`seat_recorder.py:194-203`), so a seat can alter its own verdict input by pathname.
- After the fix: §18 adds one clause saying the log's integrity is not guaranteed for developer seats.

## Could not verify
- I did not execute anything, per scope. That covers the sandbox, VPS, bwrap, strace and Claude behavior.
- I read the spike lines only in the evidence files.
- Claude's real directory-name encoding rests on the pm's on-disk observation, which I could not re-read. I also could not check how Claude names very long paths or non-ASCII ones. The Python encoder gives one dash per character. The spec's AC5 and AC16 comparison would catch a difference.
- The 818-test baseline is taken from the raw `.err` files. I did not re-run the suite.

blocking: none; OK

OK
