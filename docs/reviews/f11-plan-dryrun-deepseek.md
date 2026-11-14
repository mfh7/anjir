# F11 plan dry run: plan-review seat, dry-run capacity (kenari/deepseek-v4-1-flash via opencode), plan revision 1

Run 2026-09-29 16:15-16:54 WIB in throwaway clone `dry-f11-1` at master cdab2d6 (dry commits 52c19a8, 3e56237; not pushed). Verdict OK. Final report verbatim:

## Verdict

`OK`

No step was `blocked:`. Both commits landed and both gates reach the plan's exact counts.

## Per-step result

**Baseline (all read-only)** — `git status --short` clean except the untracked plan; `git rev-parse HEAD` = `cdab2d6`; `git merge-base --is-ancestor cdab2d6 HEAD` → 0; both version controls `0.16.0`; `python3` 3.14.7, `python3.12` 3.12.14. Baseline **523/523 OK** on both interpreters. **done.**

**Commit A** — `done` for steps 1–5, with these caveats recorded:
- Step 1–2 (create core module, translate deps): done; `_alive_cached` owner was unspecified → `adapters_module._alive_cached`.
- Step 3 (facade import/aliases/routes): done, except the plan/spec **contradiction** on CLI-arm `adapters=ADAPTERS` (see finding 3). `adapters=ADAPTERS` added on accept only.
- Step 4 (retargets): done, except the `FACADE_SEND_STUBS` instruction (finding 2) and the F10 scanner allowlist (finding 4).
- Step 5 (4 structural tests): done; the scanner needed literal-loop expansion to satisfy the plan's own `for n in [...]` mutation requirement.

**Commit B** — `done` steps 1–4. All mutations bite; two required *both* validation layers relaxed (defense in depth).

**Commit C** — `skipped`; every step checked executable (packaging/uv green, version-bump mechanics verified in a throwaway edit and reverted, `origin/master` already an ancestor so the conditional rebase block is skipped).

## Findings

1. **Focused gate commands fail as written:** `python3 -m unittest tests.test_*` → `ModuleNotFoundError: No module named 'support'` (no `tests/__init__.py`; `cd` forbidden). Used `PYTHONPATH="$PWD/tests"`.
2. **`FACADE_SEND_STUBS` edit is inert and self-defeating** — it's only consumed by the F7 send scanner (`SEND_NAMES`), so adding `handover_offer` breaks that scanner's exact-equality check. Kept `{"send"}`; used a local constant.
3. **Plan/spec contradiction:** plan omits `adapters=ADAPTERS` on CLI arms; spec line 34 mandates it, but line 34 is wrong for offer/cancel (neither takes `adapters`; `TypeError` if passed). Applied to accept only.
4. **F10 scanner facade-read allowlist silently invalidated** by the move; plan silent. Removed 3 stale entries.
5. **New integration test's `anjir.ADAPTERS` patch** needed a `FACADE_ADAPTER_TESTS` entry; plan didn't say.
6. **Accept wait can exceed `HANDOVER_ACCEPTED_WAIT`** (10.2 s worst case) — check-before-sleep plus float drift; spec's "at most ten seconds" not literally met.
7. `_alive_cached` dependency owner unspecified.
8. Mutation "change either binding to the facade wrapper" is a no-op post-move (facade alias *is* the core function); a distinct wrapper bites.

## Counts after A and B (both interpreters)

| Gate | python3 | python3.12 | target |
|---|---|---|---|
| baseline | 523 OK | 523 OK | 523 |
| A | **527 OK** | **527 OK** | 527 |
| B | **533 OK** | **533 OK** | 533 |

Focused sets green throughout (`tests.test_handover`, `test_handoffs`, `test_sessions`, `test_notices`, `test_api`); `git diff --check` clean at A and B. Changed files exactly the plan's allowed lists. Dry commits `52c19a8` (A, message `refactor(anjir): extract handover rules`) and `3e56237` (B, `feat(anjir): add handover operations`) exist in the clone; not pushed.

## Mutation checks — did they bite?

**A:** all named mutations **bit** — `patch.object(anjir,_wait_for_claims)`, `patch("anjir.handover_checks")`, `patch(target=anjir._handover_notice)`, `patch.multiple(anjir,...)`, `setattr(anjir,...)`, `anjir._open_offer,x=...`, `for n in [...]: patch(f"anjir.{n}")`, `patch("anjir."+n)`, `patch.object(anjir,n)` loop form (after strengthening the scanner), facade duplicate `handover_accept`, distinct-wrapper binding, `import anjir`, guard bypass, definition-time capture, F12 route removal. Controls (`core_handover`) pass. The literal "facade wrapper" binding variant did **not** bite (finding 8).

**B:** all **bit** — relative file, watcher start, field omitted, order changed, non-CLI text, exceeded wait bound (after switching to a literal bound), Codex/unregistered accept and terminal cancel (each only when both validation layers were relaxed), duplicate API SQL, HTTP guard after `registry.call`. Correct-core control passes.

## Socket binds

TCP errors: **0**. No `PermissionError` in any gate; the host-TCP HTTP tests bound successfully, so the plan's assumed sandbox limitation did not apply here.

Full report written to `docs/reviews/f11-plan-dryrun-deepseek.md`.
