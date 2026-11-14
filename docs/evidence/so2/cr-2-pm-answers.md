# SO2a code review round 2: pm answers (2026-10-17, written 23:04 WIB)

Reviewer: Sol `openai/gpt-6.1-sol` via Pi, run `r-6ec27dc6c2ed`, verdict `blocking`. Report: `cr-2-sol.md`. pm checked each finding against the code at `0de819d`.

1. **Accepted -> Fix 8.** `anjirlib/cli/main.py:487-489`: the `restore` branch evaluates `db.db_path()` before the Fix 6 startup boundary and outside `db.restore`'s handling. A malformed bootstrap escapes as a traceback. Fix keeps restore before the marker and keeps its terminal-first authority rule.
2. **Accepted -> Fix 8.** `anjirlib/core/config_store.py:101,111` build `file:{path}?mode=ro` from the raw pathname; `anjirlib/core/db.py:343,348` do the same for the state reader. `#`, `?` and `%` in a valid path are read as URI syntax. Fix: percent-encode the absolute path (for example `urllib.parse.quote`, `/` kept) in all four sites.
3. **Accepted -> Fix 8.** `_import_outcome` (`config_store.py:68-72`) returns the latest outcome of any source; `apply_roster` (`:686-693`) records kind `roster_imported` with no `seats`; `db.py:373-378` then takes S from that latest event. Spec §3.4 takes S from the automatic import. Fix: the pending migration reads S from the automatic-import outcome only; doctor keeps the latest outcome.
4. **Accepted -> Fix 8.** `anjirlib/core/config_codec.py:63-64` quotes TOML with `json.dumps(ensure_ascii=False)`; U+007F and other TOML-forbidden control characters stay literal. Fix: TOML basic-string escaping for every control character, values unchanged.
5. **Accepted -> Fix 8.** `config_store.py:53-65` checks JSON syntax only; `config.py:227` calls `.get` on the decoded detail. Fix: refuse a non-object detail with a named exit-2 error (config.db, event id, field), and validate the fields consumed from recognized kinds.

Round-1 dispositions and the 47 equivalent-mutant judgments: accepted as written.

Order: Fix 8 (findings 1-5, DeepSeek) -> pm gate -> code review round 3 (Sol, delta).
