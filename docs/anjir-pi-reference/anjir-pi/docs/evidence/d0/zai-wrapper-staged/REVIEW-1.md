# pm review round 1 (Opus, independent of the author model deepseek-v4-1-flash)
Fix all, add a test for each, keep everything else unchanged:
F1 (medium) Deadline is per socket operation (urllib timeout), not total wall clock: a slow-drip body can exceed --deadline. Enforce a total deadline: read the body in chunks and stop with status "unknown"/exit 4 once monotonic elapsed > deadline.
F2 (medium) Response body read is unbounded (resp.read(), exc.read()). Cap at 2,000,000 bytes; larger -> exit 3 status "oversize", save the first 2,000,000 bytes.
F3 (minor) Files reserved with O_EXCL are reopened by path with open("wb") (TOCTOU). Keep the four fds from os.open and write through them (os.fdopen), never reopen by path.
F4 (minor) If reserving the 2nd-4th file fails, earlier reserved files stay. On reservation failure, remove only the files this run created, then exit 2.
F5 (minor) An existing output root is accepted with any mode. Refuse a root whose mode grants group/other access (mode & 0o077 != 0) -> exit 2.
F6 (minor) An OSError while writing response/text after the request leaves meta unwritten and raises. Catch it, set status "write_error" exit 3, still write meta.
F7 (minor) A refused redirect is reported as transport "unknown". Report status "redirect_refused", exit 3 (the request was answered, nothing followed).
Re-run `~/.anjir/venv/bin/python -B -m unittest -v test_zai_text`; append the output and a per-finding line to DONE.md; last line OK or blocked.
