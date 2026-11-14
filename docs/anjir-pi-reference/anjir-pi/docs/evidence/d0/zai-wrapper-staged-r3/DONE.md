# DONE — Deadline correction round (REVIEW-2)

## Files
- `zai_text.py` — the tool (edited copy).
- `test_zai_text.py` — offline unittest suite (edited copy, +`TestReview2Deadline`).
- `DONE.md` — this file.

## D1 implementation notes
- `--deadline` is now a HARD total wall-clock bound from just before dispatch
  to the result decision.
- Dispatch runs `post(...)` in a daemon worker thread (`_run_post`). The main
  thread computes `remaining = deadline - (monotonic() - start_mono)` and calls
  `worker.join(timeout=remaining)`.
- If the worker is still alive (`worker.is_alive()`), the run is treated as:
  `status "unknown"`, exit 4, stderr
  `zai-text: deadline exceeded; delivery outcome unknown`,
  `.meta.json` written through the reserved fd with `deadline_exceeded: true`
  and `response_sha256: null`. The worker is never waited on and there is no
  retry. The process exits normally after `main` returns; the daemon thread dies
  with it.
- The worker communicates only via a `_Holder` object (`status`/`body`/`exc`);
  it never writes files. Any late result after the deadline is therefore
  ignored — no file writes can happen after `main` returns.
- `remaining` is passed to `post` as the urllib socket timeout (ceil'd to int,
  since `post` uses it as a socket timeout); `math.ceil(remaining)` >= 1 when
  `remaining > 0`.
- If `remaining <= 0` before dispatch, the same unknown/exit-4 path is taken
  without starting a worker.
- The existing in-read deadline check (`_read_capped`) and the 2,000,000-byte
  size cap are kept.
- Meta now records `deadline_s`, `elapsed_s`, and `deadline_exceeded` (the
  original `deadline` key is retained for compatibility).

## D1 tests added (offline, stub `post`)
- `TestReview2Deadline.test_a_deadline_returns_quickly_as_unknown`: stub sleeps
  5 s with `--deadline 1`; returns in < 1.5 s wall clock, exit 4, status
  unknown, `deadline_exceeded` true, no `.text.md` content.
- `TestReview2Deadline.test_b_worker_within_deadline_normal_path`: stub returns
  after 0.1 s -> normal path (exit 0, status ok, text written).
- `TestReview2Deadline.test_c_late_worker_result_writes_no_files`: after `main`
  returns, sleeps and confirms file sizes are unchanged and `.text.md` empty.
- All pre-existing tests remain green.

## Test command
`~/.anjir/venv/bin/python -B -m unittest -v test_zai_text`

## Full output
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
test_a_deadline_returns_quickly_as_unknown (test_zai_text.TestReview2Deadline.test_a_deadline_returns_quickly_as_unknown) ... ok
test_b_worker_within_deadline_normal_path (test_zai_text.TestReview2Deadline.test_b_worker_within_deadline_normal_path) ... ok
test_c_late_worker_result_writes_no_files (test_zai_text.TestReview2Deadline.test_c_late_worker_result_writes_no_files) ... ok

----------------------------------------------------------------------
Ran 34 tests in 3.186s

OK
```

## Assumptions
- `post` uses its `timeout` argument as a socket timeout, so the remaining
  seconds are rounded up to an integer for the worker call.
- The `deadline` meta key is kept alongside the new `deadline_s` key so the
  original contract consumers keep working.

OK
