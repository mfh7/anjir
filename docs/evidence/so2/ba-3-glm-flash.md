# BA review — SO2a spec revision 3 (`docs/specs/2026-10-16-anjir-so2a-design.md`), round 3, delta

Hashes recomputed in this copy: spec revision 3 `8d6ce8a7…0fdd39` and note revision 4 `b0feeb9d…35801` — both match the brief. The delta (`.devrun/so2/facts/spec-r2-to-r3.diff`, 52 lines) is far under one third, so this round is delta as required; I also compared the author's own `.devrun/so2/facts/spec-3/revision.diff` against it: the changed hunks are byte-identical (only the diff header labels differ), so the delta touches exactly the five blocks the revision table claims — revision header, §3.5 readiness paragraph, AC26, §7 check-provenance sentence, and the revision-table row. No C1–C10 choice, contract, AC arithmetic or other AC text was altered.

## Round 2 finding 7

**Resolved.** The spec no longer contains any "writable terminal" or "authorized writable" initialization requirement for read arms — `rg -n 'writable terminal|authorized writable|terminal path'` returns zero hits. §3.5 (readiness paragraph, spec lines 342–347) now splits the seven commands: read arms (show/export/diff) follow "§3.2/§3.4's writable-open rule regardless of caller authority: writable means not a read-only connection, with no terminal requirement"; write arms (import/rm/reset/import-roster) keep "authority refusal precedes connection/initialization"; both groups keep the exact §3.2 read-only fix line with no writes. AC26 (line 551) states the same split, including harness sessions for read arms. This is consistent with §3.4 line 245 ("available to writable command/hook opens only"), with AC27's harness-export permission, and with pm answer #7's required wording; the arm lists match the CLI grammar's 3 read + 4 write commands. The pm answer confirms the conflicting "writable terminal path" wording came from pm answer #4 and the fix direction matches it.

## New findings

None. I specifically checked the seams the delta could disturb: (a) the write-arm sentence "authorized writes then initialize on a writable path" does not reintroduce a terminal requirement beyond the by_user_allowed authority check (§3.5 line 367, AC27); (b) §3.4's `effective`-is-always-a-reader and raw-connection restrictions are untouched by this wording; (c) §3.2's read-only fix line and gate not-gating path are retained verbatim; (d) the revision-table row and §7 provenance accurately describe the change; (e) traceability rerun by me, independently of the author's record: `python3 -B scripts/traceability.py docs/specs/2026-10-16-anjir-so2a-design.md < /dev/null` → exit 0, `OK: 12 requirements, 36 criteria`, matching `spec-3/traceability.txt`; 30 named methods (6+18+6) and 805+30=835 unchanged. The author's `spec-3/review.md` self-check is consistent with what I verified independently, including its placeholder scan and containment claim.

## Facts verified in this copy

- Spec rev-3 and note rev-4 SHA-256 recomputed, match brief.
- Finding-7 fix present in both §3.5 and AC26; old conflicting wording absent from the entire file; delta contains only the five claimed blocks (brief diff vs author's revision.diff cross-checked hunk by hunk).
- Traceability script rerun by me: exit 0, `OK: 12 requirements, 36 criteria`; `spec-3/` fact files complete (cited-facts.txt, review.md, revision.diff, traceability.txt, manual-traceability.txt, final-checks.txt, input-hashes.txt); cited-facts.txt correctly cites the pre-edit lines 343–344/549 and pm answer #7.
- The cited governing texts re-read directly in this copy: spec lines 245–246 (§3.4 writable command/hook rule), 367 (write authority diagnostic), AC27 line 553 (harness read permission); intent C5 (`docs/intent/so2.md` line 78, writes from the terminal only) is not weakened — the fix concerns initialization/readiness, not write authority.
- Worktree state: HEAD `de38dd0` as briefed; no writes performed by me beyond reading (stdout-only report).

## Could not verify

- The 789/805 baseline suite counts (supplied by pm/brief, not rerun here) and the actual merged PI1 tree — review is against the `pi-tip/` export at `4ecad6f`; §4's stop-and-ask rule covers post-merge drift.
- The user's live `~/.anjir/roster.toml` and live home (only the supplied copy read, as instructed).
- Note-review rounds 1–3 run records (round 4's report is present and matches the brief).
- The superpowers copy's identity against the pinned plugin path (outside the worktree; presence verified at `.devrun/so2/facts/superpowers-6.4.2/`).
- Future runtime behavior (lock order, migration-kill, WAL/immutable fallback) — held as assumptions to test (§7, AC7/AC8/AC9/AC23), unchanged by this delta.

The single delta resolves the one open minor exactly as the pm answer required, introduces nothing new, and all checks rerun clean. The spec is ready.

OK