# DONE — zai_text.py

## Files created (in this directory only)
- `zai_text.py` — stdlib-only tool implementing the fixed Z.ai GLM Coding Plan
  single tool-less chat completion contract.
- `test_zai_text.py` — fully offline `unittest` suite (22 tests).
- `DONE.md` — this file.

## Test command
```
~/.anjir/venv/bin/python -B -m unittest -v test_zai_text
```
Run in this directory with no extra env vars. Python 3.12.14 (system python3 is 3.9).

## Full test output
```
test_bad_run_id (test_zai_text.TestArgs.test_bad_run_id) ... ok
test_deadline_bounds (test_zai_text.TestArgs.test_deadline_bounds) ... ok
test_digest_bad_format (test_zai_text.TestArgs.test_digest_bad_format) ... ok
test_digest_mismatch (test_zai_text.TestArgs.test_digest_mismatch) ... ok
test_empty_key (test_zai_text.TestArgs.test_empty_key) ... ok
test_input_too_large (test_zai_text.TestArgs.test_input_too_large) ... ok
test_max_tokens_bounds (test_zai_text.TestArgs.test_max_tokens_bounds) ... ok
test_missing_args (test_zai_text.TestArgs.test_missing_args) ... ok
test_missing_key (test_zai_text.TestArgs.test_missing_key) ... ok
test_non_utf8 (test_zai_text.TestArgs.test_non_utf8) ... ok
test_symlink_input (test_zai_text.TestArgs.test_symlink_input) ... ok
test_body_and_no_send_on_existing (test_zai_text.TestRequest.test_body_and_no_send_on_existing) ... ok
test_redirect_handler_refuses (test_zai_text.TestRequest.test_redirect_handler_refuses) ... ok
test_request_body_shape (test_zai_text.TestRequest.test_request_body_shape) ... ok
test_http_500 (test_zai_text.TestResults.test_http_500) ... ok
test_key_never_leaks (test_zai_text.TestResults.test_key_never_leaks) ... ok
test_malformed_json (test_zai_text.TestResults.test_malformed_json) ... ok
test_missing_message (test_zai_text.TestResults.test_missing_message) ... ok
test_success (test_zai_text.TestResults.test_success) ... ok
test_timeout_unknown (test_zai_text.TestResults.test_timeout_unknown) ... ok
test_tool_calls (test_zai_text.TestResults.test_tool_calls) ... ok
test_truncated_saves_text (test_zai_text.TestResults.test_truncated_saves_text) ... ok

----------------------------------------------------------------------
Ran 22 tests in 0.065s

OK
```

## Design / contract notes
- Fixed endpoint `https://api.z.ai/api/coding/paas/v4/chat/completions`, model
  `glm-5.3`, `stream: false`. Request JSON keys are exactly
  `model`, `messages`, `max_tokens`, `stream`; no `tools`/`tool_choice`/`functions`.
- API key read only from `ZAI_PI_API_KEY`; missing/empty -> exit 2 with the exact
  message. The key is never printed/logged/written; any error text is redacted
  (key -> `***`).
- Output root defaults to `~/VSCode/anjir/.devrun/zai-out/`, created 0700, and
  must be a real directory owned by the current uid (symlink rejected).
- All four output names are reserved with `O_CREAT|O_EXCL` mode 0600 before any
  network call; any pre-existing name -> exit 2 and `post` is never called.
- HTTP is isolated in `post(url, headers, body_bytes, timeout) -> (status, body)`,
  replaceable by tests. A custom redirect handler refuses every redirect by
  raising `RedirectRefused`. Exactly one attempt, no retry.
- `main(argv, env, post=post, root=None)` returns the exit code; tests pass a
  temp `root` and fake env.

## Assumptions
- `choices[0].message` presence is required; if `message.tool_calls` is non-empty
  the result is `tool_calls` (exit 3) even when `content` is empty, matching real
  tool-call responses; an otherwise missing/empty/non-string content is
  `malformed` (exit 3).
- `usage` is recorded verbatim when it is a JSON object, including
  `completion_tokens_details`.
- On transport failure nothing is written to `.response.json` and
  `response_sha256` is `null`; `.meta.json` is still written.
- `--in-sha256` must be 64 lowercase hex; uppercase is rejected.
- `elapsed_s` uses a monotonic clock; `utc_start`/`utc_end` are ISO-8601 UTC.

OK

## Review round 1 (REVIEW-1.md) — fixes applied

Per-finding lines:
- F1 (medium) FIXED: `_read_capped()` reads the body in 64 KiB chunks and raises
  `DeadlineExceeded` once monotonic elapsed > `--deadline`; mapped to status
  `unknown`/exit 4. Test: `test_f1_total_deadline_enforced`,
  `test_f1_deadline_maps_to_unknown`.
- F2 (medium) FIXED: body reads capped at `MAX_RESPONSE_BYTES = 2_000_000`;
  `ResponseTooLarge` carries the first 2,000,000 bytes, saved to `.response.json`,
  status `oversize`/exit 3. Test: `test_f2_read_capped_raises_oversize`,
  `test_f2_main_oversize_status`.
- F3 (minor) FIXED: the four `O_EXCL` fds are kept and all writes go through
  `_write_fd()` (`os.write`); no path is ever reopened. Test:
  `test_f3_no_reopen_of_output_paths`.
- F4 (minor) FIXED: on reservation failure, fds this run created are closed and
  only those files are unlinked, then exit 2. Test:
  `test_f4_partial_reservation_cleanup`.
- F5 (minor) FIXED: an existing root with `mode & 0o077 != 0` is refused (exit 2).
  Test: `test_f5_root_group_other_access_refused`.
- F6 (minor) FIXED: `OSError` while writing response/text sets status
  `write_error`/exit 3 and meta is still written. Test:
  `test_f6_write_error_still_writes_meta`.
- F7 (minor) FIXED: `RedirectRefused` is reported as status `redirect_refused`/
  exit 3, distinct from `unknown`. Test: `test_f7_redirect_refused_status`.

### Full test output (round 1)
```
test_bad_run_id (test_zai_text.TestArgs.test_bad_run_id) ... ok
test_deadline_bounds (test_zai_text.TestArgs.test_deadline_bounds) ... ok
test_digest_bad_format (test_zai_text.TestArgs.test_digest_bad_format) ... ok
test_digest_mismatch (test_zai_text.TestArgs.test_digest_mismatch) ... ok
test_empty_key (test_zai_text.TestArgs.test_empty_key) ... ok
test_input_too_large (test_zai_text.TestArgs.test_input_too_large) ... ok
test_max_tokens_bounds (test_zai_text.TestArgs.test_max_tokens_bounds) ... ok
test_missing_args (test_zai_text.TestArgs.test_missing_args) ... ok
test_missing_key (test_zai_text.TestArgs.test_missing_key) ... ok
test_non_utf8 (test_zai_text.TestArgs.test_non_utf8) ... ok
test_symlink_input (test_zai_text.TestArgs.test_symlink_input) ... ok
test_body_and_no_send_on_existing (test_zai_text.TestRequest.test_body_and_no_send_on_existing) ... ok
test_redirect_handler_refuses (test_zai_text.TestRequest.test_redirect_handler_refuses) ... ok
test_request_body_shape (test_zai_text.TestRequest.test_request_body_shape) ... ok
test_http_500 (test_zai_text.TestResults.test_http_500) ... ok
test_key_never_leaks (test_zai_text.TestResults.test_key_never_leaks) ... ok
test_malformed_json (test_zai_text.TestResults.test_malformed_json) ... ok
test_missing_message (test_zai_text.TestResults.test_missing_message) ... ok
test_success (test_zai_text.TestResults.test_success) ... ok
test_timeout_unknown (test_zai_text.TestResults.test_timeout_unknown) ... ok
test_tool_calls (test_zai_text.TestResults.test_tool_calls) ... ok
test_truncated_saves_text (test_zai_text.TestResults.test_truncated_saves_text) ... ok
test_f1_deadline_maps_to_unknown (test_zai_text.TestReview1.test_f1_deadline_maps_to_unknown) ... ok
test_f1_total_deadline_enforced (test_zai_text.TestReview1.test_f1_total_deadline_enforced) ... ok
test_f2_main_oversize_status (test_zai_text.TestReview1.test_f2_main_oversize_status) ... ok
test_f2_read_capped_raises_oversize (test_zai_text.TestReview1.test_f2_read_capped_raises_oversize) ... ok
test_f3_no_reopen_of_output_paths (test_zai_text.TestReview1.test_f3_no_reopen_of_output_paths) ... ok
test_f4_partial_reservation_cleanup (test_zai_text.TestReview1.test_f4_partial_reservation_cleanup) ... ok
test_f5_root_group_other_access_refused (test_zai_text.TestReview1.test_f5_root_group_other_access_refused) ... ok
test_f6_write_error_still_writes_meta (test_zai_text.TestReview1.test_f6_write_error_still_writes_meta) ... ok
test_f7_redirect_refused_status (test_zai_text.TestReview1.test_f7_redirect_refused_status) ... ok

----------------------------------------------------------------------
Ran 31 tests in 0.091s

OK
```

OK
