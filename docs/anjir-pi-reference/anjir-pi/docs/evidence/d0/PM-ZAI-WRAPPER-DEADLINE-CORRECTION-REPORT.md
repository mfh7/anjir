# PI-ZAI-WRAPPER-DEADLINE-CORRECTION-20261015-01 — pm report (2026-10-15 08:14 WIB)

Classification: **completed (staged revision r3 + delta review)**; not installed, no allow rule, no network, no inference.

## Preserved round 2 (unchanged, still in ../../PI-ZAI-WRAPPER-CREATE-REVIEW-20261015-01/staged/)
zai_text.py `e219d631c1e95766de0bbee3111b0f7262b6c82adc4b6436d53fb447960c1a11`, test_zai_text.py `2ab5a436c54626bd0eeb644c085b12f1cb52392218e420e26a2a816b874f5ed8`; its report is not edited.

## Revision r3 (`/Users/user/VSCode/anjir/.devrun/pi-outbox/PI-ZAI-WRAPPER-DEADLINE-CORRECTION-20261015-01/staged-r3/`)
- zai_text.py `bb472c24e3dfaf2749c4da627cca5e698df94dd99c26d7ee2f0992722bbd9793`
- test_zai_text.py `c5d74cc0563f66b41a79ac3203195b2b77fb9067faa7912df1fb933d94cb137e`
- pm-test-run.txt `1b61174ca45f1192e29997c804ffbad134b31451519f49e01a6469d5add36097` — `env -u ZAI_PI_API_KEY -u ZAI_API_KEY -u ZAI_PI_KEY -u ZAI_OC_API_KEY -u ZAI_CODEX_API_KEY ~/.anjir/venv/bin/python -B -m unittest -v test_zai_text` -> `Ran 34 tests in 3.358s` `OK` (31 previous + 3 deadline tests).
- REVIEW-2.md (the one correction brief), DONE.md (author log). Author `kenari/deepseek-v4-1-flash`, one round, `--thinking low`.

## Deadline semantics now
- The HTTP call (`post`) runs in a daemon worker thread that only fills a holder object; the main thread waits `join(timeout = deadline - elapsed)` where elapsed counts from before file reservation. DNS, connect, TLS, headers and body all happen inside the worker, so a stall in any of them is bounded.
- On expiry: status `unknown`, exit 4, stderr `zai-text: deadline exceeded; delivery outcome unknown`, meta `deadline_exceeded: true`, response_sha256 null; no wait for the worker, no retry; a late worker result writes nothing (test c). The process exits after `main` returns; the daemon thread dies with it, so an in-flight HTTP connection is dropped by the OS at exit.
- Enforceable bound: return within deadline + thread-wake latency + meta write (offline test: deadline 1 s, stub sleeps 5 s, returns in < 1.5 s). Interpreter shutdown time after return is not part of the measured bound.
- Socket timeout = ceil(remaining) and the in-read check stay as inner limits.

## Delta review (pm, Opus; independent of the author model; offline evidence only)
- D1 implemented as specified; tests a/b/c present and green.
- Note: ceil(remaining) can exceed remaining by < 1 s; harmless because the join bounds the total.
- Not shown offline: real endpoint behaviour, TLS stalls on a live network, whether the provider processed a request that timed out (unknown by design).
- Remaining gate unchanged: install to a fixed path and an allow rule for it, both by the native user.
