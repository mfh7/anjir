All verification complete. Here is my round-2 report.

---

# BA review — SO2a spec revision 2 (`docs/specs/2026-10-16-anjir-so2a-design.md`), round 2, delta

Hashes recomputed in this copy: spec revision 2 `e6673976…acb18` and note revision 4 `b0feeb9d…35801` — both match the brief. The diff (`.devrun/so2/facts/spec-r1-to-r2.diff`, 159 lines against a 602-line spec) is well under one third, so this round is delta as §2.19 requires. The delta touches exactly the six findings and their AC/traceability consequences; no decided choice C1–C10 is altered.

## Round 1 findings 1–6

1. **Resolved.** §3.1 now names `paths.pi_home`'s expanded `~/.anjir` as the sanctioned Python fallback with `_pi_dir` delegating to it ("no independent literal fallback"), alongside the unchanged TypeScript root; AC5's scan allows exactly these. Verified in code: `pi-tip/anjirlib/core/adapters.py:95-97` (`_home("ANJIR_PI_HOME", "~/.anjir")` join) and `pi-tip/pi-extension/anjir.ts:27-28` (env-or-homedir). The contradiction with AC5 is gone.
2. **Resolved, and the author's factual correction is verified in the code by me.** `anjirlib/core/occupancy.py:880` `labels` covers only transcript/run-log/harness-ref; `:883` skips pointer kinds not in `labels` (so the `seat-handoff` pointer from `context_pointers`, `:873`, produces no warning); `:894` emits kinds `<kind>-missing`, i.e. exactly transcript-missing/run-log-missing/harness-ref-missing; `doctor_findings` calls `_context_pointer_findings` at `:995`. My round-1 claim of a generic `context-pointer-missing`/seat-handoff missing finding was wrong in detail; the §3.6 keep-list and AC24 now state the correct kinds and that the seat-handoff read model stays with occupancy with no new finding. Correct and consistent.
3. **Resolved.** §3.5 carries the one-sentence disclosure ("deliberately readable by any caller, including harness sessions … because it mutates no configuration"); AC27 asserts it explicitly. Matches pm answer #3; consistent with C5 (terminal-only *writes*) and the read model.
4. **Resolved.** §3.2 adds the shared-store sentence (second state file imports nothing once version1; `import-roster` default PATH is the requesting connection's sibling); §3.5 maps all six commands onto §3.2/§3.4 readiness; AC7, AC16, AC26 each assert their share. Consistent with §3.4's served-filename import source.
5. **Resolved.** §3.7/AC33 now name `docs/reference.md:22`, `README.md:175`, both `TestRosterExample` methods (`tests/test_roster.py:441-459` — verified: two methods, identifiers kept, conversions specified) and `tests/test_config.py:377-386` (verified: the example parse block), applied to the merged PI1 copies, with the no-method-count-change statement and the R12 tag added to AC33 and §7's inverse map. All sites exist as cited (also in `pi-tip/tests/`).
6. **Resolved.** §3.1 skips the `venv_was_broken` marker when state is `:memory:`/unresolvable, "never guess a directory"; AC4 asserts it. Mirrors the existing best-effort skip at `scripts/anjir-wrapper.sh:12-13` (verified).

## New findings

7. **minor — the new readiness sentence contradicts the automatic-initialization rule for read arms run by harness sessions.** §3.5 (readiness paragraph, after the counts line): "For each of config export/import/diff/rm/reset/import-roster, a missing/unmigrated store follows §3.2/§3.4: initialize on a **writable terminal path** …"; AC26 repeats "**authorized** writable terminal path". But §3.4 keys automatic initialization on *writable command/hook opens*, not terminal authority ("available to writable command/hook opens only"), and the delta's own finding-3 text plus AC27 grant a harness session export of all personas. Read strictly, AC26 makes a harness-session `config export` on a not-yet-initialized store exit 2, conflicting with §3.4 (its writable open initializes the store) and with AC27's assertion. Evidence: spec §3.5 readiness paragraph and AC26 vs §3.4 first paragraph and AC27; pm answer #4 used the "writable terminal path" wording and the author inherited it. After the fix: one clause states that for the read arms (`export`, `diff`, and show) readiness/initialization follows §3.4's writable-open rule regardless of caller authority — "writable" as in not a read-only connection, no terminal requirement — while the write arms keep the earlier authority refusal; AC26 drops "authorized/terminal" for the read arms or scopes it to the write arms. (The write-arm case is already correct: authority refusal precedes initialization.)

No other gap found in unchanged text on this pass: I re-checked the effective six-key shape and hash canonicalization (`anjirlib/core/config.py:43-85`), the legacy null-model actor derivation and grammars (`roster.py:63-132`, `SEAT_NAME_RE`/`ACTOR_ID_RE`/`MODEL_ID_RE` at `:11-13`), the served-sibling helper (`roster.py:146-152`), the defaults seed order against `roster.example.toml` (ten seats in §3.3's order, one `[actors.dev-standard]` on `seats.dev`), and the PI1 marker/authority tuple (`pi-tip/anjirlib/core/protocol.py:23-33`) — all match the spec's claims.

## Facts verified in this copy

- Spec rev-2 and note rev-4 SHA-256 recomputed, match brief; revision table rows 1–6 present and their evidence lines check out.
- **Finding-2 correction recomputed in code myself** (see above): emitted context-pointer finding kinds are exactly transcript-missing/run-log-missing/harness-ref-missing; no seat-handoff or generic context-pointer-missing finding exists (`occupancy.py:873,880,883,894,995`).
- All retirement-pointer citations exist as cited (`docs/reference.md:22`, `README.md:175`, `docs/process.md:215,240`, `tests/test_roster.py:441-459`, `tests/test_config.py:377-386`, and their `pi-tip/tests/` copies).
- `scripts/anjir-wrapper.sh:11-13` marker best-effort/read-only skip; `pi-tip/anjirlib/core/adapters.py:95-97`; `pi-tip/pi-extension/anjir.ts:27-28`; `pi-tip/anjirlib/core/protocol.py:23-33` (PI_SESSION_ID in markers, `by_user_allowed`).
- Traceability: I reran `python3 scripts/traceability.py docs/specs/2026-10-16-anjir-so2a-design.md < /dev/null` — exit 0, `OK: 12 requirements, 36 criteria`. The 30-method arithmetic (6+18+6, PI1 10+5+1 in `pi-tip/tests`) re-verified by count.
- `.devrun/so2/facts/spec-2/` complete (traceability, cited-facts, review.md, revision.diff, final-checks); its review.md self-check is consistent with what I independently verified, including the finding-2 refutation.

## Could not verify

- The 789/805 baseline suite counts (supplied by pm/brief, not rerun here) and the actual merged PI1 tree — review is against the `pi-tip/` export at `4ecad6f`; §4's stop-and-ask rule covers post-merge drift.
- The user's live `~/.anjir/roster.toml` and live home (only the supplied copy read, as instructed).
- Note-review rounds 1–3 run records (`r-…` ids in the note) — not in this export; round 4's report is present and matches.
- The superpowers copy's identity against the pinned plugin path (outside the worktree; presence verified at `.devrun/so2/facts/superpowers-6.4.2/`).
- Future runtime behavior (lock order, migration-kill, WAL/immutable fallback) — correctly held as assumptions to test (§7, AC7/AC8/AC9/AC23).

The single new minor is a one-clause wording fix at the seam of two delta edits; it does not change a decided choice, a contract, or the test arithmetic. With that recorded for the author to fold in, the spec is ready.

OK