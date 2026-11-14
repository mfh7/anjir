"""Claude liveness rule and liveness cache (plan Task 1, R1, R2, R18).

Every test injects its reader, clock and path: no test reaches the network, the macOS Keychain,
the real `~/.anjir` or a real profile endpoint.
"""
import copy
import json
import os
import shutil
import tempfile
import threading
import time
import urllib.error
import unittest
from unittest import mock

from scripts import quota_lib

NOW = 1792322400  # 2026-10-18T11:20:00Z

A = {"organization": {"subscription_status": "active", "billing_type": "stripe_subscription",
                      "organization_type": "claude_max"},
     "account": {"has_claude_max": True, "has_claude_pro": False}}
B = {"organization": {"subscription_status": "canceled", "billing_type": "none",
                      "organization_type": "claude_team"},
     "account": {"has_claude_max": False, "has_claude_pro": False}}

B_REASON = "subscription_status=canceled billing_type=none"


def changed(payload, org=None, account=None):
    """A deep copy of `payload` with organization/account fields updated."""
    out = copy.deepcopy(payload)
    out["organization"].update(org or {})
    out["account"].update(account or {})
    return out


class _FakeResponse:
    def __init__(self, payload):
        self.body = json.dumps(payload).encode()

    def __enter__(self):
        return self

    def __exit__(self, *exc):
        return False

    def read(self, *args):
        return self.body


class ClaudeRuleCase(unittest.TestCase):
    """AC1: the R1 rule over the recorded profile shapes."""

    def test_recorded_account_b_shape_is_not_usable(self):
        self.assertEqual(quota_lib.classify_claude_profile(B),
                         {"usable": False, "reason": B_REASON})

    def test_recorded_account_a_shape_is_usable(self):
        got = quota_lib.classify_claude_profile(A)
        self.assertIs(got["usable"], True)
        self.assertEqual(got["reason"], "")

    def test_one_plan_flag_or_active_status_is_usable(self):
        each = {"canceled with max": changed(B, account={"has_claude_max": True}),
                "canceled with pro": changed(B, account={"has_claude_pro": True}),
                "active with no plan flag": changed(B, org={"subscription_status": "active"})}
        for label, payload in each.items():
            with self.subTest(case=label):
                self.assertIs(quota_lib.classify_claude_profile(payload)["usable"], True)

    def test_absent_or_mistyped_fields_give_no_answer(self):
        cases = []
        for label, org in (("status absent", {}), ("status null", {"subscription_status": None}),
                           ("status number", {"subscription_status": 7})):
            payload = copy.deepcopy(B)
            if label == "status absent":
                payload["organization"].pop("subscription_status")
            else:
                payload["organization"].update(org)
            cases.append((label, payload))
        for flag in ("has_claude_max", "has_claude_pro"):
            for label, value in (("absent", ...), ("string", "false"), ("zero", 0)):
                payload = copy.deepcopy(B)
                if value is ...:
                    payload["account"].pop(flag)
                else:
                    payload["account"][flag] = value
                cases.append((f"{flag} {label}", payload))
        no_org = copy.deepcopy(B)
        no_org.pop("organization")
        cases.append(("no organization", no_org))
        no_account = copy.deepcopy(B)
        no_account.pop("account")
        cases.append(("no account", no_account))
        cases.append(("list body", [B]))
        for label, payload in cases:
            with self.subTest(case=label):
                self.assertIsNone(quota_lib.classify_claude_profile(payload))

    def test_reader_failures_give_no_answer(self):
        for err in (quota_lib.RateLimited("claude profile HTTP 429"),
                    RuntimeError("claude profile HTTP 500"),
                    urllib.error.URLError("x"),
                    TimeoutError()):
            with self.subTest(error=repr(err)):
                def reader(config_dir, err=err):
                    raise err
                self.assertIsNone(quota_lib.claude_verdict(reader, None))
        with mock.patch.object(quota_lib, "claude_oauth_token", return_value=None):
            self.assertIsNone(quota_lib.claude_verdict(quota_lib.claude_profile_data, None))
        seen = []

        def recorder(config_dir):
            seen.append(config_dir)
            return A

        self.assertEqual(quota_lib.claude_verdict(recorder, "~/.claude-b"),
                         {"usable": True, "reason": ""})
        self.assertEqual(seen, ["~/.claude-b"])

    def test_reason_never_holds_the_token(self):
        home = tempfile.mkdtemp(dir=os.environ["TMPDIR"])
        self.addCleanup(shutil.rmtree, home, ignore_errors=True)
        path = os.path.join(home, ".anjir", "lane-liveness.json")
        opener = lambda req, timeout=15: _FakeResponse(B)  # noqa: E731

        def reader(config_dir):
            return quota_lib.claude_profile_data(config_dir, opener=opener)

        with mock.patch.object(quota_lib, "claude_oauth_token", return_value="fake-token-123"):
            got = quota_lib.claude_liveness("b", None, reader=reader, clock=lambda: NOW,
                                            path=path)
        self.assertIs(got["usable"], False)
        self.assertEqual(got["reason"], B_REASON)
        self.assertNotIn("fake-token-123", got["reason"])
        with open(path, "rb") as f:
            self.assertNotIn(b"fake-token-123", f.read())


class LivenessCacheCase(unittest.TestCase):
    """AC2: the R2 store, its age check and its failure boundaries."""

    def setUp(self):
        self.home = tempfile.mkdtemp(dir=os.environ["TMPDIR"])
        self.addCleanup(shutil.rmtree, self.home, ignore_errors=True)
        self._old = os.environ.get("HOME")
        os.environ["HOME"] = self.home
        self.addCleanup(self._restore_home)
        self.path = os.path.join(self.home, ".anjir", "lane-liveness.json")
        self.calls = []
        self.answer = A
        self.error = None

    def _restore_home(self):
        if self._old is None:
            os.environ.pop("HOME", None)
        else:
            os.environ["HOME"] = self._old

    def reader(self, config_dir):
        self.calls.append(config_dir)
        if self.error is not None:
            raise self.error
        return self.answer

    def write_cache(self, obj, path=None):
        path = path or self.path
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w", encoding="utf-8") as f:
            json.dump(obj, f)

    def call(self, **kw):
        return quota_lib.claude_liveness("b", None, reader=self.reader, clock=lambda: NOW, **kw)

    def entry(self, usable=True, checked_at=NOW - 21599):
        return {"usable": usable, "reason": "", "checked_at": checked_at}

    def test_entry_checked_21599_s_ago_skips_the_reader(self):
        explicit = os.path.join(self.home, "explicit", "lane-liveness.json")
        old = self.entry(checked_at=NOW - 21599)
        self.write_cache({"claude:b": old}, explicit)
        self.assertEqual(self.call(path=explicit), old)
        self.assertEqual(self.calls, [])

    def test_entry_checked_21600_s_ago_calls_the_reader(self):
        self.write_cache({"claude:b": self.entry(checked_at=NOW - 21600)})
        quota_lib.claude_liveness("b", "~/.claude-b", reader=self.reader, clock=lambda: NOW)
        self.assertEqual(self.calls, ["~/.claude-b"])

    def test_definite_answer_rewrites_the_entry(self):
        self.write_cache({"claude:b": self.entry(checked_at=NOW - 30000)})
        self.answer = B
        got = self.call()
        expected = {"usable": False, "reason": B_REASON, "checked_at": NOW}
        self.assertEqual(got, expected)
        self.assertEqual(quota_lib.read_liveness()["claude:b"], expected)

    def test_no_answer_leaves_the_file_bytes_unchanged(self):
        old = {"usable": False, "reason": "subscription_status=canceled", "checked_at": NOW - 30000}
        self.write_cache({"claude:b": old})
        with open(self.path, "rb") as f:
            before = f.read()
        self.error = urllib.error.URLError("x")
        self.assertEqual(self.call(), old)
        with open(self.path, "rb") as f:
            self.assertEqual(f.read(), before)

    def test_no_file_and_no_answer_is_usable(self):
        self.error = urllib.error.URLError("x")
        got = self.call()
        self.assertIs(got["usable"], True)
        self.assertEqual(got["reason"], "")
        self.assertIsNone(got["checked_at"])
        self.assertFalse(os.path.exists(self.path))

    def test_corrupt_file_reads_as_empty(self):
        os.makedirs(os.path.dirname(self.path), exist_ok=True)
        with open(self.path, "wb") as f:
            f.write(b"{not json")
        with mock.patch("builtins.open", wraps=open) as opened:
            self.assertEqual(quota_lib.read_liveness(), {})
        self.assertEqual(opened.call_args.kwargs.get("encoding"), "utf-8")
        with open(self.path, "wb") as f:
            f.write(b"[]")
        self.assertEqual(quota_lib.read_liveness(), {})
        got = self.call()
        self.assertIs(got["usable"], True)

    def test_unwritable_directory_does_not_raise(self):
        if os.geteuid() == 0:
            self.skipTest("root ignores directory permissions")
        anjir = os.path.dirname(self.path)
        os.makedirs(anjir)
        os.chmod(anjir, 0o500)
        self.addCleanup(os.chmod, anjir, 0o700)
        self.answer = B
        with mock.patch.object(quota_lib.os, "unlink", wraps=os.unlink) as unlink:
            got = self.call()
        self.assertEqual(unlink.call_count, 0)
        self.assertIs(got["usable"], False)
        self.assertFalse(os.path.exists(self.path))

    def test_write_goes_through_a_temp_file_and_os_replace(self):
        with mock.patch.object(quota_lib.os, "replace", wraps=os.replace) as replace, \
                mock.patch.object(quota_lib.os, "fdopen", wraps=os.fdopen) as fdopen:
            self.call()
        self.assertEqual(replace.call_count, 1)
        self.assertEqual(fdopen.call_args.kwargs.get("encoding"), "utf-8")
        tmp, final = replace.call_args.args
        self.assertEqual(final, quota_lib.liveness_path())
        self.assertEqual(os.path.dirname(tmp), os.path.dirname(quota_lib.liveness_path()))
        self.assertTrue(os.path.basename(tmp).startswith(".lane-liveness."))
        failed = os.path.join(self.home, "failed", "lane-liveness.json")
        with mock.patch.object(quota_lib.os, "replace", side_effect=OSError("full")):
            quota_lib.write_liveness_entry("claude:b", self.entry(), failed)
        self.assertEqual(os.listdir(os.path.dirname(failed)), ["lane-liveness.json.lock"])
        cwd, sub = os.getcwd(), os.path.join(self.home, "cwd")
        os.makedirs(sub)
        os.chdir(sub)
        self.addCleanup(os.chdir, cwd)
        quota_lib.write_liveness_entry("claude:b", self.entry(), "lane-liveness.json")
        self.assertEqual(sorted(os.listdir(sub)), ["lane-liveness.json", "lane-liveness.json.lock"])

    def test_concurrent_writers_serialize_on_a_sibling_lock_file(self):
        """m1/R2: two accounts written at once both survive; writers serialize on `<path>.lock`."""
        path = self.path
        real_read = quota_lib.read_liveness
        first_read = []
        entered = threading.Event()
        release = threading.Event()

        def slow_read(p=None):
            data = real_read(p)
            if not first_read:
                first_read.append(True)
                entered.set()
                release.wait(10)
            return data

        errors = []

        def writer(key):
            try:
                quota_lib.write_liveness_entry(
                    key, {"usable": True, "reason": "", "checked_at": NOW}, path)
            except BaseException as err:  # a thread must not fail silently
                errors.append(err)

        with mock.patch.object(quota_lib, "read_liveness", slow_read):
            first = threading.Thread(target=writer, args=("claude:a",))
            second = threading.Thread(target=writer, args=("claude:b",))
            first.start()
            self.assertTrue(entered.wait(10), "the first writer never reached its re-read")
            second.start()
            time.sleep(0.1)  # let the second writer reach the lock
            release.set()
            first.join(10)
            second.join(10)
        self.assertEqual(errors, [])
        self.assertFalse(first.is_alive() or second.is_alive(), "a writer deadlocked")
        self.assertTrue(os.path.exists(path + ".lock"), "writes use the sibling lock file")
        data = real_read(path)
        self.assertIn("claude:a", data, f"the first writer's entry was lost: {data}")
        self.assertIn("claude:b", data, f"the second writer's entry was lost: {data}")

    def test_entry_with_non_string_reason_is_not_valid(self):
        self.write_cache({"claude:b": {"usable": True, "reason": 7, "checked_at": NOW}})
        self.assertEqual(self.call(), {"usable": True, "reason": "", "checked_at": NOW})
        self.assertEqual(self.calls, [None], "a mistyped reason forces a fresh read")

    def test_entry_with_bool_checked_at_is_not_valid(self):
        self.write_cache({"claude:b": {"usable": False, "reason": "x", "checked_at": True}})
        self.error = urllib.error.URLError("x")  # no fresh answer: only the cached entry could answer
        self.assertEqual(self.call(), {"usable": True, "reason": "", "checked_at": None},
                         "a bool is not a timestamp, so the cached entry is not valid")
        self.assertEqual(self.calls, [None], "a bool checked_at forces a fresh read")

    def test_deeply_nested_file_reads_as_empty(self):
        os.makedirs(os.path.dirname(self.path), exist_ok=True)
        with open(self.path, "wb") as f:
            f.write(b"[" * 200000 + b"]" * 200000)
        self.assertEqual(quota_lib.read_liveness(), {})

    def test_writing_claude_b_keeps_atria_7(self):
        explicit = os.path.join(self.home, "explicit", "lane-liveness.json")
        atria = {"usable": True, "reason": "", "checked_at": 1, "remaining": 768,
                 "exact": True, "extra": 1}
        self.write_cache({"atria:7": atria}, explicit)
        self.answer = B
        self.call(path=explicit)
        self.assertEqual(quota_lib.read_liveness(explicit)["atria:7"], atria)

    def test_fresh_read_ignores_a_young_entry_and_falls_back_on_no_answer(self):
        young = self.entry(checked_at=NOW - 10)
        self.write_cache({"claude:b": young})
        self.answer = B
        got = self.call(fresh=True)
        self.assertEqual(self.calls, [None])
        self.assertIs(got["usable"], False)
        cached = self.entry(usable=False, checked_at=NOW - 10)
        cached["reason"] = B_REASON
        self.write_cache({"claude:b": cached})
        self.calls = []
        self.error = urllib.error.URLError("x")
        self.answer = None
        self.assertEqual(self.call(fresh=True), cached)

    def test_path_follows_home_at_call_time(self):
        first = quota_lib.liveness_path()
        other = tempfile.mkdtemp(dir=os.environ["TMPDIR"])
        self.addCleanup(shutil.rmtree, other, ignore_errors=True)
        os.environ["HOME"] = other
        second = quota_lib.liveness_path()
        self.assertEqual(first, os.path.join(self.home, ".anjir", "lane-liveness.json"))
        self.assertEqual(second, os.path.join(other, ".anjir", "lane-liveness.json"))


if __name__ == "__main__":
    unittest.main()
