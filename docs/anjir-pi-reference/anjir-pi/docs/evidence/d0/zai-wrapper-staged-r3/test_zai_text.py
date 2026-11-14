#!/usr/bin/env python3
"""Offline unittest suite for zai_text.py.  No network is ever used."""

import hashlib
import io
import json
import os
import socket
import stat
import sys
import tempfile
import time
import unittest
from contextlib import redirect_stderr

import zai_text

HELLO = "hello"
KEY = "supersecretkey123"
URL = "https://api.z.ai/api/coding/paas/v4/chat/completions"


def sha(data):
    return hashlib.sha256(data).hexdigest()


class Recorder:
    """Fake replacement for zai_text.post."""

    def __init__(self, status=200, body=b"", exc=None):
        self.status = status
        self.body = body
        self.exc = exc
        self.calls = []

    def __call__(self, url, headers, body_bytes, timeout):
        self.calls.append((url, headers, body_bytes, timeout))
        if self.exc is not None:
            raise self.exc
        return self.status, self.body


class Base(unittest.TestCase):
    def setUp(self):
        # Make any real network attempt fail loudly.
        def _boom(*a, **k):
            raise AssertionError("real network access attempted")

        self._patches = []
        for name in ("socket", "create_connection"):
            target = getattr(socket, name)
            setattr(socket, name, _boom)
            self._patches.append((name, target))
        self.addCleanup(self._restore)
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = self.tmp.name
        self.inpath = os.path.join(self.root, "input.txt")
        self.write_input(HELLO.encode("utf-8"))
        self.env = {zai_text.KEY_ENV: KEY}

    def _restore(self):
        for name, target in self._patches:
            setattr(socket, name, target)

    def write_input(self, data):
        with open(self.inpath, "wb") as fh:
            fh.write(data)
        return self.inpath

    def args(self, run_id="run1", data=HELLO.encode("utf-8"), max_tokens=10,
             deadline=30, digest=None):
        return [
            "--in", self.inpath,
            "--in-sha256", digest if digest is not None else sha(data),
            "--max-tokens", str(max_tokens),
            "--deadline", str(deadline),
            "--run-id", run_id,
        ]

    def run_main(self, argv, post=None, env=None):
        err = io.StringIO()
        with redirect_stderr(err):
            code = zai_text.main(
                argv,
                self.env if env is None else env,
                post=post if post is not None else Recorder(),
                root=self.root,
            )
        return code, err.getvalue()

    def out(self, run_id, suffix):
        return os.path.join(self.root, run_id + suffix)

    def read_meta(self, run_id):
        with open(self.out(run_id, ".meta.json"), encoding="utf-8") as fh:
            return json.load(fh)


class TestArgs(Base):
    def test_missing_args(self):
        code, _ = self.run_main([])
        self.assertEqual(code, 2)

    def test_bad_run_id(self):
        for bad in ("", ".", "-x", "has space", "a" * 65, "_lead"):
            code, _ = self.run_main(self.args(run_id=bad))
            self.assertEqual(code, 2, bad)

    def test_digest_mismatch(self):
        code, err = self.run_main(self.args(digest="0" * 64))
        self.assertEqual(code, 2)
        self.assertIn("sha256", err)

    def test_digest_bad_format(self):
        code, _ = self.run_main(self.args(digest="XYZ"))
        self.assertEqual(code, 2)

    def test_symlink_input(self):
        real = os.path.join(self.root, "real.txt")
        with open(real, "wb") as fh:
            fh.write(HELLO.encode())
        link = os.path.join(self.root, "link.txt")
        os.symlink(real, link)
        self.inpath = link
        code, err = self.run_main(self.args())
        self.assertEqual(code, 2)
        self.assertIn("symlink", err)

    def test_input_too_large(self):
        data = b"a" * 400001
        self.write_input(data)
        code, err = self.run_main(self.args(data=data))
        self.assertEqual(code, 2)
        self.assertIn("size", err)

    def test_non_utf8(self):
        data = b"\xff\xfe not utf8"
        self.write_input(data)
        code, err = self.run_main(self.args(data=data))
        self.assertEqual(code, 2)
        self.assertIn("UTF-8", err)

    def test_max_tokens_bounds(self):
        for value in (0, 16001):
            code, _ = self.run_main(self.args(max_tokens=value))
            self.assertEqual(code, 2, value)

    def test_deadline_bounds(self):
        for value in (0, 901):
            code, _ = self.run_main(self.args(deadline=value))
            self.assertEqual(code, 2, value)

    def test_missing_key(self):
        code, err = self.run_main(self.args(), env={})
        self.assertEqual(code, 2)
        self.assertEqual(err.strip(), "zai-text: ZAI_PI_API_KEY is not set")

    def test_empty_key(self):
        code, _ = self.run_main(self.args(), env={zai_text.KEY_ENV: ""})
        self.assertEqual(code, 2)


class TestRequest(Base):
    def test_body_and_no_send_on_existing(self):
        rec = Recorder(200, b"{}")
        # Pre-create one output file.
        open(self.out("run1", ".text.md"), "wb").close()
        code, _ = self.run_main(self.args(), post=rec)
        self.assertEqual(code, 2)
        self.assertEqual(rec.calls, [])

    def test_request_body_shape(self):
        body = json.dumps({
            "choices": [{"message": {"role": "assistant", "content": "hi"},
                         "finish_reason": "stop"}],
            "usage": {"total_tokens": 3},
        }).encode()
        rec = Recorder(200, body)
        code, _ = self.run_main(self.args(), post=rec)
        self.assertEqual(code, 0)
        self.assertEqual(len(rec.calls), 1)
        url, headers, body_bytes, timeout = rec.calls[0]
        self.assertEqual(url, URL)
        self.assertEqual(timeout, 30)
        self.assertEqual(headers["Content-Type"], "application/json")
        self.assertEqual(headers["Authorization"], "Bearer " + KEY)
        obj = json.loads(body_bytes)
        self.assertEqual(set(obj.keys()), {"model", "messages", "max_tokens", "stream"})
        self.assertEqual(obj["model"], "glm-5.3")
        self.assertIs(obj["stream"], False)
        self.assertEqual(obj["max_tokens"], 10)
        self.assertEqual(obj["messages"], [{"role": "user", "content": "hello"}])
        self.assertNotIn("tools", obj)
        self.assertNotIn("tool_choice", obj)
        self.assertNotIn("functions", obj)

    def test_redirect_handler_refuses(self):
        handler = zai_text._RefuseRedirect()
        with self.assertRaises(zai_text.RedirectRefused):
            handler.redirect_request(None, None, 302, "Found", {}, "https://x/")


class TestResults(Base):
    def test_timeout_unknown(self):
        rec = Recorder(exc=TimeoutError("timed out"))
        code, err = self.run_main(self.args(), post=rec)
        self.assertEqual(code, 4)
        self.assertEqual(len(rec.calls), 1)
        meta = self.read_meta("run1")
        self.assertEqual(meta["status"], "unknown")
        self.assertIsNone(meta["response_sha256"])
        self.assertNotIn(KEY, err)

    def test_http_500(self):
        rec = Recorder(500, b"boom")
        code, _ = self.run_main(self.args(), post=rec)
        self.assertEqual(code, 3)
        meta = self.read_meta("run1")
        self.assertEqual(meta["status"], "http_error")
        self.assertEqual(meta["http_status"], 500)
        with open(self.out("run1", ".response.json"), "rb") as fh:
            self.assertEqual(fh.read(), b"boom")

    def test_malformed_json(self):
        rec = Recorder(200, b"not json")
        code, _ = self.run_main(self.args(), post=rec)
        self.assertEqual(code, 3)
        meta = self.read_meta("run1")
        self.assertEqual(meta["status"], "malformed")

    def test_missing_message(self):
        rec = Recorder(200, json.dumps({"choices": []}).encode())
        code, _ = self.run_main(self.args(), post=rec)
        self.assertEqual(code, 3)
        meta = self.read_meta("run1")
        self.assertEqual(meta["status"], "malformed")

    def test_tool_calls(self):
        body = json.dumps({
            "choices": [{"message": {"role": "assistant", "content": "",
                                     "tool_calls": [{"id": "1"}]},
                         "finish_reason": "stop"}]
        }).encode()
        rec = Recorder(200, body)
        code, _ = self.run_main(self.args(), post=rec)
        self.assertEqual(code, 3)
        meta = self.read_meta("run1")
        self.assertEqual(meta["status"], "tool_calls")

    def test_truncated_saves_text(self):
        body = json.dumps({
            "choices": [{"message": {"role": "assistant", "content": "partial"},
                         "finish_reason": "length"}],
            "usage": {"total_tokens": 9},
        }).encode()
        rec = Recorder(200, body)
        code, _ = self.run_main(self.args(), post=rec)
        self.assertEqual(code, 3)
        meta = self.read_meta("run1")
        self.assertEqual(meta["status"], "truncated")
        with open(self.out("run1", ".text.md")) as fh:
            self.assertEqual(fh.read(), "partial")

    def test_success(self):
        body = json.dumps({
            "choices": [{"message": {"role": "assistant", "content": "hello"},
                         "finish_reason": "stop"}],
            "usage": {
                "prompt_tokens": 1, "completion_tokens": 2, "total_tokens": 3,
                "completion_tokens_details": {"reasoning_tokens": 0},
            },
        }).encode()
        rec = Recorder(200, body)
        code, err = self.run_main(self.args(), post=rec)
        self.assertEqual(code, 0)
        with open(self.out("run1", ".text.md")) as fh:
            self.assertEqual(fh.read(), "hello")
        for suffix in zai_text.SUFFIXES:
            path = self.out("run1", suffix)
            self.assertTrue(os.path.isfile(path), suffix)
            mode = stat.S_IMODE(os.stat(path).st_mode)
            self.assertEqual(mode, 0o600, suffix)
        meta = self.read_meta("run1")
        self.assertEqual(meta["status"], "ok")
        self.assertEqual(meta["exit_code"], 0)
        self.assertEqual(meta["usage"]["completion_tokens_details"],
                         {"reasoning_tokens": 0})
        self.assertEqual(meta["request_sha256"],
                         sha(rec.calls[0][2]))
        self.assertEqual(meta["response_sha256"], sha(body))
        self.assertEqual(meta["input_sha256"], sha(HELLO.encode()))
        self.assertEqual(meta["input_bytes"], 5)

    def test_key_never_leaks(self):
        body = json.dumps({
            "choices": [{"message": {"role": "assistant", "content": "ok"},
                         "finish_reason": "stop"}],
            "usage": {},
        }).encode()
        code, err = self.run_main(self.args(), post=Recorder(200, body))
        self.assertEqual(code, 0)
        # Transport error path that echoes the key in the exception.
        rec = Recorder(exc=RuntimeError("bad key " + KEY))
        code2, err2 = self.run_main(self.args(run_id="run2"), post=rec)
        self.assertEqual(code2, 4)
        self.assertNotIn(KEY, err2)
        self.assertIn("***", err2)
        for run_id in ("run1", "run2"):
            for suffix in zai_text.SUFFIXES:
                path = self.out(run_id, suffix)
                if os.path.exists(path):
                    with open(path, "rb") as fh:
                        self.assertNotIn(KEY.encode(), fh.read(), path)
        self.assertNotIn(KEY, err)


class TestReview1(Base):
    """Regression tests for the round-1 review findings F1..F7."""

    def ok_body(self, content="hello", finish="stop"):
        return json.dumps({
            "choices": [{"message": {"role": "assistant", "content": content},
                         "finish_reason": finish}],
            "usage": {"total_tokens": 1},
        }).encode()

    # F1: total wall-clock deadline while reading the body.
    def test_f1_total_deadline_enforced(self):
        class Drip:
            def __init__(self):
                self.n = 0

            def read(self, size):
                self.n += 1
                return b"x" * size

        clock = [0.0]

        def fake_clock():
            clock[0] += 1.0
            return clock[0]

        with self.assertRaises(zai_text.DeadlineExceeded):
            zai_text._read_capped(Drip(), 0.0, 5, clock=fake_clock)

    def test_f1_deadline_maps_to_unknown(self):
        rec = Recorder(exc=zai_text.DeadlineExceeded("deadline"))
        code, _ = self.run_main(self.args(), post=rec)
        self.assertEqual(code, 4)
        self.assertEqual(self.read_meta("run1")["status"], "unknown")

    # F2: response body capped at 2,000,000 bytes.
    def test_f2_read_capped_raises_oversize(self):
        class Big:
            def __init__(self, total):
                self.remaining = total

            def read(self, size):
                if self.remaining <= 0:
                    return b""
                n = min(size, self.remaining)
                self.remaining -= n
                return b"y" * n

        with self.assertRaises(zai_text.ResponseTooLarge) as ctx:
            zai_text._read_capped(Big(zai_text.MAX_RESPONSE_BYTES + 10),
                                  time.monotonic(), 900)
        self.assertEqual(len(ctx.exception.body), zai_text.MAX_RESPONSE_BYTES)

    def test_f2_main_oversize_status(self):
        rec = Recorder(exc=zai_text.ResponseTooLarge(b"z" * 100))
        code, err = self.run_main(self.args(), post=rec)
        self.assertEqual(code, 3)
        meta = self.read_meta("run1")
        self.assertEqual(meta["status"], "oversize")
        with open(self.out("run1", ".response.json"), "rb") as fh:
            self.assertEqual(fh.read(), b"z" * 100)

    # F3: output files are written through the reserved fds, never reopened.
    def test_f3_no_reopen_of_output_paths(self):
        import builtins

        opened = []
        real_open = builtins.open

        def spy(path, *a, **k):
            opened.append(str(path))
            return real_open(path, *a, **k)

        builtins.open = spy
        try:
            code, _ = self.run_main(self.args(), post=Recorder(200, self.ok_body()))
        finally:
            builtins.open = real_open
        self.assertEqual(code, 0)
        for suffix in zai_text.SUFFIXES:
            target = self.out("run1", suffix)
            self.assertNotIn(target, opened, suffix)

    # F4: partial reservation failure removes only this run's files.
    def test_f4_partial_reservation_cleanup(self):
        real_create = zai_text._create_excl
        calls = {"n": 0}

        def flaky(path):
            calls["n"] += 1
            if calls["n"] == 2:
                raise OSError("boom")
            return real_create(path)

        zai_text._create_excl = flaky
        try:
            code, _ = self.run_main(self.args(), post=Recorder(200, self.ok_body()))
        finally:
            zai_text._create_excl = real_create
        self.assertEqual(code, 2)
        for suffix in zai_text.SUFFIXES:
            self.assertFalse(os.path.lexists(self.out("run1", suffix)), suffix)

    # F5: a root granting group/other access is refused.
    def test_f5_root_group_other_access_refused(self):
        os.chmod(self.root, 0o755)
        code, err = self.run_main(self.args(), post=Recorder(200, self.ok_body()))
        self.assertEqual(code, 2)
        self.assertIn("group/other", err)

    # F6: a write error after the request still writes meta.
    def test_f6_write_error_still_writes_meta(self):
        real_write = zai_text._write_fd
        state = {"n": 0}

        def flaky(fd, data):
            state["n"] += 1
            if state["n"] == 2:  # response body write
                raise OSError("disk full")
            return real_write(fd, data)

        zai_text._write_fd = flaky
        try:
            code, _ = self.run_main(
                self.args(), post=Recorder(200, self.ok_body())
            )
        finally:
            zai_text._write_fd = real_write
        self.assertEqual(code, 3)
        meta = self.read_meta("run1")
        self.assertEqual(meta["status"], "write_error")
        self.assertEqual(meta["exit_code"], 3)

    # F7: a refused redirect is reported distinctly, not as unknown.
    def test_f7_redirect_refused_status(self):
        rec = Recorder(exc=zai_text.RedirectRefused("refusing redirect"))
        code, _ = self.run_main(self.args(), post=rec)
        self.assertEqual(code, 3)
        meta = self.read_meta("run1")
        self.assertEqual(meta["status"], "redirect_refused")


class TestReview2Deadline(Base):
    """Regression tests for D1: hard total wall-clock deadline."""

    class SleepRecorder:
        """Fake post that takes a fixed wall-clock time before returning."""

        def __init__(self, delay, status=200, body=b""):
            self.delay = delay
            self.status = status
            self.body = body
            self.calls = []

        def __call__(self, url, headers, body_bytes, timeout):
            self.calls.append((url, headers, body_bytes, timeout))
            time.sleep(self.delay)
            return self.status, self.body

    def ok_body(self, content="hello", finish="stop"):
        return json.dumps({
            "choices": [{"message": {"role": "assistant", "content": content},
                         "finish_reason": finish}],
            "usage": {"total_tokens": 1},
        }).encode()

    def test_a_deadline_returns_quickly_as_unknown(self):
        rec = self.SleepRecorder(5.0, 200, self.ok_body())
        start = time.monotonic()
        code, err = self.run_main(self.args(deadline=1), post=rec)
        elapsed = time.monotonic() - start
        self.assertEqual(code, 4)
        self.assertLess(elapsed, 1.5)
        self.assertIn("deadline exceeded", err)
        self.assertIn("delivery outcome unknown", err)
        meta = self.read_meta("run1")
        self.assertEqual(meta["status"], "unknown")
        self.assertTrue(meta["deadline_exceeded"])
        self.assertIsNone(meta["response_sha256"])
        self.assertEqual(meta["deadline_s"], 1)
        text_path = self.out("run1", ".text.md")
        self.assertTrue(os.path.isfile(text_path))
        with open(text_path, "rb") as fh:
            self.assertEqual(fh.read(), b"")

    def test_b_worker_within_deadline_normal_path(self):
        rec = self.SleepRecorder(0.1, 200, self.ok_body())
        code, _ = self.run_main(self.args(deadline=30), post=rec)
        self.assertEqual(code, 0)
        meta = self.read_meta("run1")
        self.assertEqual(meta["status"], "ok")
        self.assertFalse(meta["deadline_exceeded"])
        with open(self.out("run1", ".text.md")) as fh:
            self.assertEqual(fh.read(), "hello")

    def test_c_late_worker_result_writes_no_files(self):
        rec = self.SleepRecorder(1.2, 200, self.ok_body("late"))
        code, _ = self.run_main(self.args(deadline=1), post=rec)
        self.assertEqual(code, 4)
        snap = {}
        for suffix in zai_text.SUFFIXES:
            snap[suffix] = os.path.getsize(self.out("run1", suffix))
        # Let the worker finish; it must not have written anything.
        time.sleep(0.6)
        for suffix in zai_text.SUFFIXES:
            self.assertEqual(
                os.path.getsize(self.out("run1", suffix)), snap[suffix], suffix
            )
        with open(self.out("run1", ".text.md"), "rb") as fh:
            self.assertEqual(fh.read(), b"")


if __name__ == "__main__":
    unittest.main()
