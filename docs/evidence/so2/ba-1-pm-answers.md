# SO2a BA round 1: pm answers (2026-10-16)

Input: `ba-1-glm-flash.md` (run `r-04dae81ba5be`, Fabian on `kenari/glm-5-3-flash` after the Z.ai 429 of `r-922c482d6d7e`; last line `OK`; recorded verdict `none`). Note: the report names its own model `zai/glm-5.3`; the recorder row says `kenari/glm-5-3-flash` (self-report not trusted). All six findings accepted; the spec author folds them into revision 2.

| # | Decision | What revision 2 must say |
| --- | --- | --- |
| 1 | accepted | The §3.1 sweep sentence names `paths.pi_home` (and `_pi_dir`'s delegation to it) as the sanctioned Python fallback next to the unchanged TypeScript root; AC5's scan allows exactly these. |
| 2 | accepted | §3.6 states that the context-pointer findings (`_context_pointer_findings`, `occupancy.py:855-904`) stay with occupancy; AC24 names them in the keep-list. |
| 3 | accepted, decided by the pm | Not a user question: C5 restricts writes to the terminal; export mutates nothing and personas are delivered into sessions anyway (profile delivery). §3.5 states the disclosure in one sentence: export is readable by any caller, including harness sessions, because it mutates nothing. |
| 4 | accepted | §3.5 maps each of `config export/import/diff/rm/reset/import-roster` onto the §3.2/§3.4 rules for a missing or unmigrated store (initialize on a writable terminal path; exit 2 with the fix line on a read-only path). One line on the second state file sharing `config.db`: it imports nothing, and `import-roster`'s default path is the requesting connection's sibling `roster.toml`. |
| 5 | accepted | §3.7/AC33 name `docs/reference.md:22`, `README.md:175`, `tests/test_roster.py` `TestRosterExample` (two methods converted to defaults assertions, not deleted) and `tests/test_config.py:377` (example parse replaced); test-count arithmetic updated if a method count changes. |
| 6 | accepted | §3.1: the `venv_was_broken` marker is skipped when state is `:memory:` or unresolvable, mirroring the read-only skip (`scripts/anjir-wrapper.sh:13`). |
