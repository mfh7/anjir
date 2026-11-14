#!/usr/bin/env python3
"""zai_text.py -- one tool-less chat completion against the Z.ai GLM Coding Plan.

Contract: see BRIEF.md.  Standard library only.  The HTTP call is isolated in
``post()`` so tests can replace it; ``main()`` returns the exit code.
"""

import argparse
import hashlib
import json
import math
import os
import re
import stat
import sys
import threading
import time
import urllib.error
import urllib.request
from datetime import datetime, timezone

URL = "https://api.z.ai/api/coding/paas/v4/chat/completions"
MODEL = "glm-5.3"
KEY_ENV = "ZAI_PI_API_KEY"
DEFAULT_ROOT = "~/VSCode/anjir/.devrun/zai-out/"

RUN_ID_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$")
SHA256_RE = re.compile(r"^[0-9a-f]{64}$")

MIN_BYTES = 1
MAX_BYTES = 400000
MAX_TOKENS_MIN = 1
MAX_TOKENS_MAX = 16000
DEADLINE_MIN = 1
DEADLINE_MAX = 900

SUFFIXES = (".request.json", ".response.json", ".text.md", ".meta.json")

MAX_RESPONSE_BYTES = 2000000
CHUNK_BYTES = 65536


class RedirectRefused(Exception):
    """Raised when the server answers with a redirect (never followed)."""


class DeadlineExceeded(Exception):
    """Raised when the total wall-clock deadline elapses while reading."""


class ResponseTooLarge(Exception):
    """Raised when the response body exceeds MAX_RESPONSE_BYTES.

    ``body`` carries the first MAX_RESPONSE_BYTES bytes that were received.
    """

    def __init__(self, body):
        super().__init__("response body too large")
        self.body = body


class _RefuseRedirect(urllib.request.HTTPRedirectHandler):
    """Redirect handler that refuses every redirect by raising."""

    def redirect_request(self, req, fp, code, msg, headers, newurl):
        raise RedirectRefused(
            "refusing redirect: HTTP %s -> %s" % (code, newurl)
        )


def _read_capped(resp, start, deadline, clock=time.monotonic):
    """Read ``resp`` in chunks under a total wall-clock deadline.

    Raises :class:`DeadlineExceeded` once ``clock() - start > deadline`` and
    :class:`ResponseTooLarge` (carrying the first MAX_RESPONSE_BYTES bytes)
    once the body grows past MAX_RESPONSE_BYTES.
    """
    chunks = []
    total = 0
    while True:
        if clock() - start > deadline:
            raise DeadlineExceeded(
                "deadline exceeded while reading response body"
            )
        chunk = resp.read(CHUNK_BYTES)
        if not chunk:
            break
        total += len(chunk)
        if total > MAX_RESPONSE_BYTES:
            keep = MAX_RESPONSE_BYTES - (total - len(chunk))
            if keep > 0:
                chunks.append(chunk[:keep])
            raise ResponseTooLarge(b"".join(chunks))
        chunks.append(chunk)
    return b"".join(chunks)


def post(url, headers, body_bytes, timeout):
    """Perform exactly one POST.  Returns ``(status:int, body:bytes)``.
    Tests replace this function.  Non-2xx statuses are returned via
    ``urllib.error.HTTPError``; network problems propagate as exceptions.
    The body is read in chunks under the total wall-clock ``timeout`` and is
    capped at MAX_RESPONSE_BYTES.
    """
    req = urllib.request.Request(
        url, data=body_bytes, headers=headers, method="POST"
    )
    opener = urllib.request.build_opener(_RefuseRedirect)
    start = time.monotonic()
    try:
        with opener.open(req, timeout=timeout) as resp:
            return resp.status, _read_capped(resp, start, timeout)
    except urllib.error.HTTPError as exc:
        try:
            return exc.code, _read_capped(exc, start, timeout)
        except ResponseTooLarge as too_large:
            too_large.status = exc.code
            raise


class _Holder:
    """Result slot shared between the worker thread and the main thread.

    The worker only ever assigns attributes here; it never touches files, so
    a result that arrives after the deadline is harmlessly ignored.
    """

    def __init__(self):
        self.status = None
        self.body = None
        self.exc = None


def _run_post(holder, post_fn, url, headers, body_bytes, timeout):
    """Worker entry point: call ``post_fn`` and stash the outcome."""
    try:
        holder.status, holder.body = post_fn(url, headers, body_bytes, timeout)
    except BaseException as exc:  # noqa: BLE001 - relayed to the main thread
        holder.exc = exc


def _redact(text, key):
    if key and isinstance(text, str):
        return text.replace(key, "***")
    return text


def _fail(message):
    sys.stderr.write("zai-text: %s\n" % message)
    return 2


def _sha256_hex(data):
    return hashlib.sha256(data).hexdigest()


def _prepare_root(root, env):
    """Validate or create the output root.  Returns (ok, error_message)."""
    if root is None:
        root = os.path.expanduser(DEFAULT_ROOT)
    root = os.path.abspath(root)
    if os.path.lexists(root):
        st = os.lstat(root)
        if stat.S_ISLNK(st.st_mode):
            return None, "output root is a symlink"
        if not stat.S_ISDIR(st.st_mode):
            return None, "output root is not a directory"
        if st.st_uid != os.getuid():
            return None, "output root is not owned by the current uid"
        if stat.S_IMODE(st.st_mode) & 0o077 != 0:
            return None, "output root grants group/other access"
        return root, None
    try:
        os.makedirs(root, mode=0o700, exist_ok=True)
    except OSError as exc:
        return None, "cannot create output root: %s" % exc
    st = os.lstat(root)
    if stat.S_ISLNK(st.st_mode) or not stat.S_ISDIR(st.st_mode):
        return None, "output root is not a real directory"
    if st.st_uid != os.getuid():
        return None, "output root is not owned by the current uid"
    os.chmod(root, 0o700)
    return root, None


def _validate_input(path, expected_sha):
    """Return (ok, text_bytes_or_message).  ok=False -> message is an error."""
    try:
        st = os.lstat(path)
    except OSError as exc:
        return False, "cannot stat input: %s" % exc
    if stat.S_ISLNK(st.st_mode):
        return False, "input is a symlink"
    if not stat.S_ISREG(st.st_mode):
        return False, "input is not a regular file"
    if st.st_uid != os.getuid():
        return False, "input is not owned by the current uid"
    if not (MIN_BYTES <= st.st_size <= MAX_BYTES):
        return False, "input size out of range"
    try:
        with open(path, "rb") as fh:
            raw = fh.read()
    except OSError as exc:
        return False, "cannot read input: %s" % exc
    if not (MIN_BYTES <= len(raw) <= MAX_BYTES):
        return False, "input size out of range"
    try:
        raw.decode("utf-8")
    except UnicodeDecodeError:
        return False, "input is not valid UTF-8"
    if _sha256_hex(raw) != expected_sha:
        return False, "input sha256 mismatch"
    return True, raw


def _create_excl(path):
    return os.open(path, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600)


def _write_fd(fd, data):
    """Write all of ``data`` through an already-open fd (no reopen by path)."""
    view = memoryview(data)
    while view:
        written = os.write(fd, view)
        view = view[written:]


def _close_quietly(fd):
    try:
        os.close(fd)
    except OSError:
        pass


def main(argv, env, post=post, root=None):
    parser = argparse.ArgumentParser(prog="zai_text.py", add_help=True)
    parser.add_argument("--in", dest="in_path", required=True)
    parser.add_argument("--in-sha256", dest="in_sha256", required=True)
    parser.add_argument("--max-tokens", dest="max_tokens", type=int, required=True)
    parser.add_argument("--deadline", dest="deadline", type=int, required=True)
    parser.add_argument("--run-id", dest="run_id", required=True)
    try:
        args = parser.parse_args(argv)
    except SystemExit as exc:
        code = exc.code
        return int(code) if code is not None else 2

    if not RUN_ID_RE.match(args.run_id or ""):
        return _fail("invalid --run-id")
    if not SHA256_RE.match(args.in_sha256 or ""):
        return _fail("invalid --in-sha256")
    if not (MAX_TOKENS_MIN <= args.max_tokens <= MAX_TOKENS_MAX):
        return _fail("--max-tokens out of range")
    if not (DEADLINE_MIN <= args.deadline <= DEADLINE_MAX):
        return _fail("--deadline out of range")

    key = env.get(KEY_ENV) if env else None
    if not key:
        return _fail("%s is not set" % KEY_ENV)

    root_dir, err = _prepare_root(root, env)
    if err:
        return _fail(_redact(err, key))

    ok, payload = _validate_input(args.in_path, args.in_sha256)
    if not ok:
        return _fail(_redact(payload, key))
    input_bytes = payload

    paths = {s: os.path.join(root_dir, args.run_id + s) for s in SUFFIXES}
    for path in paths.values():
        if os.path.lexists(path):
            return _fail("output file already exists: %s" % os.path.basename(path))

    request_obj = {
        "model": MODEL,
        "messages": [{"role": "user", "content": input_bytes.decode("utf-8")}],
        "max_tokens": args.max_tokens,
        "stream": False,
    }
    body_bytes = json.dumps(request_obj).encode("utf-8")
    request_sha = _sha256_hex(body_bytes)

    start_wall = datetime.now(timezone.utc)
    start_mono = time.monotonic()

    # Reserve all four names atomically before anything else, keeping the fds
    # open so every later write goes through the fd, never a reopen by path.
    fds = {}
    try:
        for suffix in SUFFIXES:
            fds[suffix] = _create_excl(paths[suffix])
        _write_fd(fds[".request.json"], body_bytes)
    except OSError as exc:
        for fd in fds.values():
            _close_quietly(fd)
        for suffix in fds:
            try:
                os.unlink(paths[suffix])
            except OSError:
                pass
        return _fail("cannot create output files: %s" % exc)

    headers = {
        "Authorization": "Bearer %s" % key,
        "Content-Type": "application/json",
    }

    http_status = None
    response_bytes = None
    finish_reason = None
    usage = None
    status = "unknown"
    exit_code = 4
    deadline_exceeded = False

    # Hard wall-clock bound: dispatch in a daemon worker and wait at most
    # ``remaining`` seconds for it.  The worker only stores its result in a
    # holder object and never touches files, so a result that arrives after
    # the deadline is ignored.  We never wait for the worker and never retry.
    remaining = args.deadline - (time.monotonic() - start_mono)
    if remaining <= 0:
        deadline_exceeded = True
        sys.stderr.write(
            "zai-text: deadline exceeded; delivery outcome unknown\n"
        )
    else:
        holder = _Holder()
        worker = threading.Thread(
            target=_run_post,
            args=(holder, post, URL, headers, body_bytes, math.ceil(remaining)),
            daemon=True,
        )
        worker.start()
        worker.join(timeout=remaining)
        if worker.is_alive():
            deadline_exceeded = True
            sys.stderr.write(
                "zai-text: deadline exceeded; delivery outcome unknown\n"
            )
        else:
            exc = holder.exc
            if isinstance(exc, RedirectRefused):
                status = "redirect_refused"
                exit_code = 3
                sys.stderr.write("zai-text: %s\n" % _redact(str(exc), key))
            elif isinstance(exc, ResponseTooLarge):
                http_status = getattr(exc, "status", None)
                response_bytes = exc.body
                try:
                    _write_fd(fds[".response.json"], response_bytes)
                except OSError:
                    pass
                status = "oversize"
                exit_code = 3
                sys.stderr.write("zai-text: response body too large\n")
            elif exc is not None:  # noqa: BLE001 - any transport failure is unknown
                status = "unknown"
                exit_code = 4
                sys.stderr.write(
                    "zai-text: transport error: %s\n" % _redact(str(exc), key)
                )
            else:
                http_status = holder.status
                response_bytes = holder.body
                if response_bytes is None:
                    response_bytes = b""
                try:
                    _write_fd(fds[".response.json"], response_bytes)
                except OSError as exc:
                    status = "write_error"
                    exit_code = 3
                    sys.stderr.write(
                        "zai-text: write error: %s\n" % _redact(str(exc), key)
                    )
                else:
                    if http_status != 200:
                        status = "http_error"
                        exit_code = 3
                        sys.stderr.write("zai-text: HTTP %s\n" % http_status)
                    else:
                        parsed = None
                        try:
                            parsed = json.loads(response_bytes.decode("utf-8"))
                        except (ValueError, UnicodeDecodeError):
                            parsed = None
                        message = None
                        content = None
                        if isinstance(parsed, dict):
                            choices = parsed.get("choices")
                            if isinstance(choices, list) and choices:
                                first = choices[0]
                                if isinstance(first, dict):
                                    finish_reason = first.get("finish_reason")
                                    msg = first.get("message")
                                    if isinstance(msg, dict):
                                        message = msg
                                        content = msg.get("content")
                            if isinstance(parsed.get("usage"), dict):
                                usage = parsed.get("usage")
                        if message is None:
                            status = "malformed"
                            exit_code = 3
                        else:
                            tool_calls = message.get("tool_calls")
                            if tool_calls:
                                status = "tool_calls"
                                exit_code = 3
                            elif not isinstance(content, str) or content == "":
                                status = "malformed"
                                exit_code = 3
                            else:
                                try:
                                    _write_fd(
                                        fds[".text.md"], content.encode("utf-8")
                                    )
                                except OSError as exc:
                                    status = "write_error"
                                    exit_code = 3
                                    sys.stderr.write(
                                        "zai-text: write error: %s\n"
                                        % _redact(str(exc), key)
                                    )
                                else:
                                    if finish_reason != "stop":
                                        status = "truncated"
                                        exit_code = 3
                                    else:
                                        status = "ok"
                                        exit_code = 0

    end_wall = datetime.now(timezone.utc)
    elapsed = time.monotonic() - start_mono

    meta = {
        "run_id": args.run_id,
        "utc_start": start_wall.isoformat(),
        "utc_end": end_wall.isoformat(),
        "elapsed_s": round(elapsed, 6),
        "url": URL,
        "model": MODEL,
        "max_tokens": args.max_tokens,
        "deadline": args.deadline,
        "deadline_s": args.deadline,
        "deadline_exceeded": deadline_exceeded,
        "input_path": args.in_path,
        "input_sha256": args.in_sha256,
        "input_bytes": len(input_bytes),
        "request_sha256": request_sha,
        "response_sha256": (
            _sha256_hex(response_bytes) if response_bytes is not None else None
        ),
        "http_status": http_status,
        "finish_reason": finish_reason,
        "usage": usage,
        "status": status,
        "exit_code": exit_code,
    }
    try:
        _write_fd(
            fds[".meta.json"],
            (json.dumps(meta, ensure_ascii=False, indent=2) + "\n").encode("utf-8"),
        )
    except OSError:
        pass
    for fd in fds.values():
        _close_quietly(fd)
    return exit_code


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:], os.environ))
