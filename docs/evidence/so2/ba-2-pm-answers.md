# SO2a BA round 2: pm answers (2026-10-16)

Input: `ba-2-glm-flash.md` (Fabian on `kenari/glm-5-3-flash`, delta on revision 2, `OK`; findings 1-6 resolved; new minor 7).

| # | Decision | What revision 3 must say |
| --- | --- | --- |
| 7 | accepted; the conflict came from the pm's own answer #4 wording ("writable terminal path") | For the read arms (`config show`, `export`, `diff`), readiness and automatic initialization follow §3.4's writable-open rule whatever the caller's authority ("writable" = not a read-only connection; no terminal requirement). The write arms (`import`, `rm`, `reset`, `import-roster`) keep the authority refusal first, then initialize on a writable path. AC26 scopes "authorized/terminal" to the write arms only. |
