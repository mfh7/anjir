You are a developer. Write a small, stdlib-only Python 3.12 tool and its offline tests in THIS directory only (the directory containing this BRIEF.md). Do not read or write anything outside it, except reading Python's own stdlib. No network, no package installs, no git. Never read environment variable values except in the code you write; do not print any environment variable. Keep thinking short and act.

## Files to create
- `zai_text.py` — the tool.
- `test_zai_text.py` — `unittest` tests, fully offline.
- `DONE.md` — files, test command and its full output, assumptions; last line `OK` or `blocked: <reason>`.

## Tool contract: `~/.anjir/venv/bin/python zai_text.py --in PATH --in-sha256 HEX --max-tokens N --deadline SECONDS --run-id ID`
Purpose: send ONE tool-less chat completion to the Z.ai GLM Coding Plan and save the answer. Fixed, not configurable by arguments or environment:
- URL `https://api.z.ai/api/coding/paas/v4/chat/completions`, model `glm-5.3`, `stream: false`.
- Request JSON has exactly the keys `model`, `messages`, `max_tokens`, `stream`. `messages` = one `{"role":"user","content": <input file text>}`. Never send `tools`, `tool_choice`, `functions`.
- API key from env var `ZAI_PI_API_KEY` only; missing/empty -> exit 2 with message `zai-text: ZAI_PI_API_KEY is not set`. The key is never printed, logged or written; any error text is redacted (replace the key string with `***` if it appears).
- Output root fixed: `~/VSCode/anjir/.devrun/zai-out/` (expanduser; created with mode 0700 if missing; must be a real directory owned by the current uid, not a symlink, else exit 2). `--run-id` matches `^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`; output files `<root>/<run-id>.request.json` (request body without headers), `.response.json` (raw body bytes as received), `.text.md` (message content), `.meta.json`. If ANY of the four already exists -> exit 2 before sending (no overwrite). Create files with `O_CREAT|O_EXCL`, mode 0600.
- Input checks before sending (exit 2 on failure): `--in` is a regular file, not a symlink (lstat), owned by the current uid, size 1..400000 bytes, valid UTF-8, SHA-256 of its bytes equals `--in-sha256` (64 lowercase hex).
- `--max-tokens` integer 1..16000; `--deadline` integer 1..900 seconds (used as the HTTP timeout); else exit 2.
- Transport: `urllib.request` with an opener whose redirect handler REFUSES every redirect (raise); headers `Authorization: Bearer <key>`, `Content-Type: application/json`. Exactly one attempt; no retry, no fallback.
- Result handling:
  - Timeout or connection error or unknown outcome -> exit 4, meta `status: "unknown"` (request may or may not have been delivered), no retry.
  - HTTP status != 200 -> exit 3, meta `status: "http_error"` with the code; response body saved.
  - Body not JSON, or no `choices[0].message`, or content not a non-empty string -> exit 3 `status: "malformed"`.
  - `message.tool_calls` present and non-empty -> exit 3 `status: "tool_calls"`.
  - `finish_reason` != `"stop"` (e.g. `"length"`) -> exit 3 `status: "truncated"` (content still saved to `.text.md`).
  - Success -> exit 0 `status: "ok"`.
- `.meta.json` always written once a request was attempted: run_id, utc start/end, elapsed_s, url, model, max_tokens, deadline, input path, input sha256, input bytes, request sha256, response sha256 (if any), http_status, finish_reason, usage (as returned, incl. `completion_tokens_details` if present), status, exit_code. The content is untrusted data: never eval/exec it.
- Structure the code so the HTTP call is one function `post(url, headers, body_bytes, timeout) -> (status:int, body:bytes)` that tests replace; `main(argv, env, post=post, root=None)` returns the exit code (tests pass a temp `root` and a fake env).

## Tests (`test_zai_text.py`, offline)
In `setUp`, patch `socket.socket` (and `socket.create_connection`) to raise, so any real network use fails. Use `tempfile` dirs and synthetic public text only (e.g. "hello"). Cover at least: missing/invalid args; bad run-id; digest mismatch; symlink input; input too large; non-UTF-8 input; max_tokens 0 and 16001; deadline 0 and 901; existing output file -> no overwrite and post never called; missing key; request body has exactly the four keys, fixed URL/model, no tools; redirect handler refuses (unit-test the handler); post raises timeout -> exit 4 status unknown, called once; HTTP 500 -> exit 3; malformed JSON -> exit 3; tool_calls -> exit 3; finish_reason length -> exit 3 + text saved; valid stop -> exit 0, files written 0600, meta has usage and hashes; key string never appears in any output file or captured stderr.
Run: `~/.anjir/venv/bin/python -B -m unittest -v test_zai_text` (Python 3.12; system python3 is 3.9) in this directory with no extra env vars; include the full output in DONE.md.
