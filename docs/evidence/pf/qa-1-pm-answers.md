# PF QA round 1: pm answers (2026-10-20 07:40 WIB)

Head verified: `a195381` (code `b3303cf`). QA seat Luna Maya on `openai/gpt-6-astra` (run `r-703a5ca3c33c`, 10.2 min), report `qa-1-astra.md`, verdict `blocking` (AC5). Full suite 835 OK, traceability OK (spec-only and with plan), AC1-AC4, AC6-AC14, AC17-AC20 pass; AC15 and AC16 pending by design. Manual P1/P2/P3/P4 refusals and one accepted launch reproduced with fake reader and fake `pi`.

pm reproduction of finding 1 (pf worktree, `/Users/user/.anjir/venv/bin/python -B`): `lint_brief(S + b'\r')` returns `()` while `lint_brief(S + b' ')` returns `brief-token` (S = the exact exemption sentence). Spec §2.1 line 60 removes only LF or CRLF line endings, so a standalone CR at EOF is line content and the exemption must not match.

| QA finding | severity | disposition |
| --- | --- | --- |
| 1 exact P1 exemption accepts a standalone CR at EOF (`anjirlib/core/preflight.py:157-160`) | blocking | accept: numbered **Fix 3** (product + tests) — strip a terminal CR only when the segment was followed by a consumed LF; keep a final standalone CR as content; add the case to `test_p1_literal_brief_matrix` (with exact/no-newline/LF/CRLF passing controls) and a recorder no-spawn regression; mutation of the new condition |
| 2 `tests/test_adapters.py:72` binds an AF_UNIX socket under hard-coded `/tmp` (pre-existing, outside the run roots) | minor | accept into **Fix 3**: build the socket path under `tempfile.gettempdir()`; when that path exceeds the AF_UNIX limit, `skipTest` with an explicit reason instead of falling back to `/tmp`. pm gates already run with a short TMPDIR, so the test still executes there; seat runs that must execute it get a short `SEAT_TMPDIR` (PX8 precedent) |

Order: Fix 2 (test only, finding 8 of CR round 3) is running from `a195381`; Fix 3 starts from Fix 2's head after its gate, because both touch `tests/test_pf_recorder.py`. After Fix 3: Mac and VPS gates, Sol delta code review, then QA round 2 on the same QA model limited to the Fix 2 + Fix 3 delta plus AC5 and a full suite.
