# SO2a code review round 1: pm answers (2026-10-17, written between 20:05 and 20:10 WIB)

Reviewer: Sol `openai/gpt-6.1-sol` via Pi, run `r-6d929863d8d1`, verdict `blocking`. Report: `cr-1-sol.md`. pm checked each finding against the code at `69b2c0e` and the approved spec/plan.

1. **Accepted -> Fix 6.** `anjirlib/cli/main.py:497` calls `note_venv_was_broken()` -> `venv_marker()` outside any error boundary; only `doctor` (`main.py:490-496`) and `config` (`:485`) are guarded before it. A malformed `bootstrap.toml` therefore escapes as a traceback for ordinary commands, `gate` and both hook arms.
2. **Accepted -> Fix 6.** `anjirlib/core/config_codec.py:132-134` applies the explicit-actor name rule (non-empty, at most 60, printable) before the `legacy_seat is None` branch. Spec line 207 says legacy name and persona are copied "without adding explicit actor name restrictions".
3. **Accepted -> Fix 6.** `anjirlib/core/roster.py:135` returns `team_name(path)`, which reads the file a second time, so the team setting is not taken from the bytes that were parsed (spec §3.4/§3.5, read the source once).
4. **Accepted -> Fix 6.** `anjirlib/core/config_store.py:144-147` validates a copy and returns the raw entity bodies. Missing persisted keys must be refused with a named exit-2 error.
5. **Accepted -> Fix 6.** `config_codec.py:355-366` and `:409` check only that the required root files exist. The manifest is read before any member check, and symlinks are not refused for `manifest.toml`, `seats.toml` or `settings.toml` (spec §3.5/AC20).
6. **Accepted -> Fix 6.** `config_store.py:101` opens the reader with `isolation_level=None`, and `read` (`:134-139`) runs three statements without `BEGIN`, so each statement sees its own snapshot.
7. **Accepted -> Fix 6.** `config_codec.py:519-522` and `:553-560` add a path to `created` only after `_emit_file` returns, so a partial write of the current file is never cleaned up (spec §3.5 cleanup).
8. **Accepted, pm process miss -> Fix 7 (mutmut run).** Plan lines 282-284 classify `context.py`, `roster.py` and `seat_runs.py` as (a), and process §2.3(a) requires mutmut 3.8.0 evidence before code review. No task brief included the mutmut step, and no `mutmut` result exists under `.devrun/so2/`. This is a pm error (briefs from Task 1 onward). Fix 7 runs mutmut on the three modules at the Fix 6 head, then kills or justifies every survivor. §2.22 records the lesson.

Order: Fix 6 (findings 1-7, DeepSeek) -> pm gate -> Fix 7 (mutmut, class (a)) -> pm gate -> code review round 2 (Sol, delta plus mutmut result).
