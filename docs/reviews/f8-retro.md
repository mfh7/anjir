# F8 retro (developer seat report, 2026-09-29)

Written by the developer seat (kenari/deepseek-v4-1-flash via opencode) from the F8 record set in
`docs/reviews/f8-*.md` and the 2026-09-29 rows of `docs/decisions.md`. F8 is not merged and not
tagged; the pm tags `v0.14.1` on the approved merge commit after the user merges PR #8.

## Outcome

- PR #8 (`https://github.com/mfh7/anjir/pull/8`), branch `f8`, worktree `~/work/worktrees/anjir/f8`.
- Two product commits, range `8ed097c..71920a4`, plus this docs commit:
  - `79e36d8` `refactor(anjir): extract notice and watcher rules` (Task 1 pure move + structural tests) — 5 files.
  - `71920a4` `refactor(anjir): F8 code-review cleanups` (code-review minors 1, 3, 4) — 2 files.
- Release **0.14.1**. F8 is the **first sibling to release**, so the F8-first order applies: F8 is a
  pure move (patch) and takes 0.14.1; the rebased F7 successor, which adds the AD3 `send` operation,
  owns 0.15.0. Version `0.14.0` -> `0.14.1`; `uv lock` changed `uv.lock` only in the project-version
  line, `uv lock --check` exit 0.
- Start 2026-09-29 05:13 WIB (user GO: "Cleanup F6, go f7 dan F8"); done 2026-09-29 (code review and
  QA OK 07:08 WIB). Not merged, not tagged.
- Tests: baseline **502**; Task 1 adds exactly four structural methods, so the required count is
  **506**. Observed **506 OK** on python3 3.14.7 and python3.12 3.12.14 under
  `env -i HOME="$HOME" PATH="$PATH" UV_CACHE_DIR="$PWD/.uv-cache"`, before and after the docs commit.
- Host TCP evidence: the developer sandbox refuses TCP, so the `tests/test_api.py` socket-bind tests
  cannot run here; the PM host run supplies the TCP evidence (506 OK on both interpreters at 06:56 WIB
  per the QA record; 506 again after `71920a4` at 07:2x WIB). The developer did not claim a sandbox full pass where TCP was denied.

## Review trail

- **Spec (Terra):** Fabian blocked revision 1 (`flush_notices` missing from the move list,
  `notify_codex_seen -> start_watcher` unhandled, `waive` destination contradicting the decision log,
  version conflict with F7) and revision 2 (`start_watcher` retarget not reaching the facade callers,
  and `_safe` having no route out of the facade); **OK** on revision 3 with minors only.
- **Plan (Terra):** the plan took several scanner-driven revision rounds. Opus blocked revision 1
  (the plan forbade editing `tests/test_sessions.py`, yet its new structural test breaks the F6
  `ADAPTERS` allowlist in that file) and revision 2 (step 7 both needed a `FACADE_ADAPTER_TESTS` key
  for the raising `anjir.ADAPTERS` map and patched through the `core_notices` alias while the plan
  allowed only `notices`). Revision 3 fixed both: it names
  `TestNoticesStructural.test_notices_start_watcher_spawn_is_byte_identical` as the
  `notices default adapter guard` and admits `core_notices.adapters_module.ADAPTERS`. The DeepSeek
  literal dry run of revision 1 passed every gate and recorded deviation D1 (the `anjir.ADAPTERS`
  collision that became the allowlist work) and D2 (stage only records that exist).
- **Code review:** Opus (headless read-only), **OK** on `79e36d8`; no blocking or major findings.
- **QA:** Luna Maya seat (GLM 5.3), **OK** on `79e36d8`: full gate 506 on both interpreters in the
  host run, structural F8 4 tests OK, independent identity/import/spawn probes, and CLI runs from
  another cwd and through a symlink.

## Code-review findings

1. **minor** `anjir.py` E303 blank lines where the moved functions were cut — fixed in `71920a4`.
2. **minor** drop the now-unused `select` import — **not applied.** `select` is part of the locked
   facade import surface (`testdata/import_surface.txt:202`), so removing it would change the public
   surface of a pure move. The PM decision row records this (2026-09-29).
3. **minor** detect F7 with `importlib.util.find_spec` instead of `try/except ImportError` — fixed in
   `71920a4`.
4. **minor** stale "facade re-exports both" section header — fixed in `71920a4`.
5. **minor (evidence)** record that every mutation was reversed — this retro and the dry-run record
   carry that evidence; the two import mutations fail with `ImportError` at module load, which the
   import-allowlist equality check in the same test also rejects.

Because `71920a4` changes no behaviour (formatting, an unused import left in place, a comment, and
test detection that only makes the combined-tree check stricter), the PM reruns the full suite on the
host and does not repeat review or QA.

## Mutations reverted (all failed as required, then reverted)

- Restore `def flush_notices`; wrap `waive` in the facade.
- Add `import anjir`; add a `core.send` import; bind a stale delivery callable; remove the handover
  bind; leave the entry script unbound (the named `RuntimeError` fires before `os.makedirs` or the log
  open).
- Rebind `anjir.NOTICE_RATE`; patch `anjir.flush_notices`; hide `anjir.NOTICE_RATE` inside a tuple and
  inside a list assignment target; remove the `core_notices` rule-5 allowance; remove the
  `FACADE_ADAPTER_TESTS` key.
- Alter the spawned command; bypass a `notices` module attribute at a facade route; direct-import
  handover in `watch`; move lock handling into `start_watcher`.

## Process lessons

- **The scanner drove the plan rounds, not the product code.** Two of the three Opus plan-review
  blocking rounds were about the F6 `ADAPTERS` allowlist in `tests/test_sessions.py` (rule 5 and 5b),
  not about the move itself. Lesson: when a slice adds a structural test that patches `ADAPTERS`, it
  must budget the shared allowlist edit on the first draft, and name the exact alias the test uses.
- **Test-count-as-a-gate worked.** The dry run counted 502 -> 506 and the gates matched exactly; an
  unexpected count would have caught a lost or duplicated test.
- **Stage only records that exist.** Deviation D2: the dry run correctly skipped records its seats had
  not produced rather than fabricating them; Task 2 uses a loop over the optional review records.

## Follow-ups (not F8 scope)

- **Logged scanner gap (from F6 code review, still open):** the whole-suite patch scanner does not
  resolve deeper attribute chains (for example `self.core_notices.adapters_module`) beyond a
  two-component normalisation, nor `setattr`-style dynamic rebinds; it covers the current tree's forms
  only. Tracked for a later hardening slice. This is the only unresolved follow-up F8 logs.
- **F7 rebase duties (whichever slice rebases second).** F8 released first, so F7 rebases on F8 and the
  F7-side rebase must: (a) keep one copy of every shared 2026-09-29 `docs/decisions.md` row; (b) in
  `tests/test_sessions.py`, keep F7's `FACADE_ADAPTER_TESTS` send/handover entries **and** F7's guard
  key, F7's rule-5 `send`/`core_send` aliases and F7's scanner assertions **and** F8's
  `notices default adapter guard` key, `core_notices` rule-5 alias and both F8 scanner mutations; (c)
  in `tests/test_notices.py`, keep F7's core-send watcher patch and F8's core-notices watcher/route
  assertions; (d) add F8's `TestNoticesStructural.test_notices_start_watcher_spawn_is_byte_identical`
  to F7's `FACADE_SEND_STUBS` set, because that test stubs `anjir.send` (and `anjir.handover_offer`)
  only to drive a CLI arm — a collaborator stub, not a moved system under test. F7 then redoes its
  whole release step (version 0.15.0, CHANGELOG, roadmap, `pyproject.toml`, `uv.lock`) and reruns both
  gates on the combined tree.
- **FA** still owns paired HTTP writes and the `AnjirError` -> HTTP error normalization (F6 carry-over);
  F8 adds no HTTP route and no new authority.

Never claimed: merge, tag, or a sandbox full pass over HTTP.
