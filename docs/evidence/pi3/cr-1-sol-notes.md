# Review execution notes

Boundary: side-text producers and Pi head recognition, plus handover's existing claim/delivery boundary. Sources: docs/intent/pi3.md, revision-3 plan R1–R3, PI1 spec §§3.2–3.3, later PI1–PI3 decision rows (including first-pass dispositions). Authentication, exactly-once retry identity, aborted-turn close-out, configuration, extension modifications and new token-length policy are outside approved scope. Developer model is DeepSeek, not this reviewer.

Read the specified code diff/log, intent, plan, plan reviews and answers, first-pass review and answers, developer DONE records and mutation summaries. Cross-checked actual mutation red/restored artifacts via rg. Compared product changes against existing claim, recipient, retry, event and transport code. Shared template-derived pattern excludes whitespace and closing brackets, has anchored alternatives and newline/end boundary. Formatter deliberately preserves legacy string contents, as required by the plan. Numeric token-length cap is not part of this approved contract (decision row 354/backlog disposition), despite the brief's shorthand 'bounded'.

Own test runs (no whole-suite run):
- TMPDIR="$PWD/devrun-review/tmp" ~/.anjir/venv/bin/python -B devrun-review/run_module.py test_pi_adapter.py < /dev/null: final exit 0; Ran 14 tests in 54.000s, OK; no skips.
- Same runner, test_handover.py: exit 0; Ran 67 tests in 17.995s, OK; no skips.
- git diff --check 1427a88..654a0d3 -- anjirlib tests scripts anjir.py < /dev/null: exit 0, no output.

Runner accommodation only: temp roots under devrun-review, explicit /tmp and legacy .devrun fixture roots redirected to devrun-review/s; Git global/system config disabled and ceiling set to copy root. Initial adapter run failed six cases because Python 3.12 mkdtemp returned absolute paths exceeding AF_UNIX limits; corrected runner return to relative paths (no source/test change), reran module successfully. Initial log retained in pi-adapter.txt. No shell/harness command was blocked.

Supplied gates and mutation artifacts are evidence from their recorded runs, not own execution. Fix-2 test additions pin builder exceptions as failed deliveries and exact fresh retry head/id/body. F2-2 and F2-3 mutants die before reaching retry-specific assertions; they do not independently isolate the added retry assertions, but those assertions are directly present and pass the actual no-ack/retry integration path. No requirement calls for additional mutation variants beyond the approved table.

No code-review finding identified. Functional acceptance/live extension validation remains QA's role. No product/test edits or Git writes made.
