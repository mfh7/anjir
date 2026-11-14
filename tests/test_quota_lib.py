"""`scripts/quota_lib.py`: shared helpers and the machine-shaped rows (plan Tasks 1-4)."""
import datetime as dt
import hashlib
import io
import json
import os
import tempfile
import unittest
import urllib.error
import urllib.request
from unittest import mock
import unittest.util

from scripts import quota_lib

# R18: the existing tests that drive `claude()` of `default_fetchers` get a usable liveness
# answer, so no test reaches a Keychain, a profile URL or a real `~/.anjir`.
USABLE = lambda account, config_dir, **kw: {"usable": True, "reason": "", "checked_at": None}


class WinMachineCase(unittest.TestCase):
    def test_machine_windows(self):
        self.assertEqual(quota_lib.win_machine(300), "5h")
        self.assertEqual(quota_lib.win_machine(10080), "1wk")
        self.assertEqual(quota_lib.win_machine(43200), "1mo")
        self.assertIsNone(quota_lib.win_machine(90))


class IsoZCase(unittest.TestCase):
    def test_iso_z_literal(self):
        self.assertEqual(quota_lib.iso_z(1792322400), "2026-10-18T11:20:00Z")

    def test_iso_z_none_is_dash(self):
        self.assertEqual(quota_lib.iso_z(None), "-")


CLAUDE_USAGE = {
    "five_hour": {"utilization": 19.0, "resets_at": "2026-10-18T11:20:00Z"},
    "seven_day": {"utilization": 41.0, "resets_at": "2026-10-22T09:00:00Z"},
    # live API never returns these; a fixture may, and the machine shape must drop them
    "seven_day_opus": {"utilization": 3.0, "resets_at": "2026-10-22T09:00:00Z"},
    "extra_usage": {"utilization": 5},
}


class FakeResponse:
    def __init__(self, payload):
        self._payload = payload

    def read(self):
        return json.dumps(self._payload).encode()

    def __enter__(self):
        return self

    def __exit__(self, *exc):
        return False


def opener_for(payload, seen=None):
    def opener(req, timeout=None):
        if seen is not None:
            seen.append(req.full_url)
        return FakeResponse(payload)
    return opener


def recording_opener(payload=None, error=None, seen=None):
    """Opener tiruan yang merekam `(req, timeout)` lalu mengembalikan payload / melempar error."""
    seen = [] if seen is None else seen

    def opener(req, timeout=None):
        seen.append((req, timeout))
        if error is not None:
            raise error
        return FakeResponse(payload)
    opener.seen = seen
    return opener


def sequenced_opener(steps, seen=None):
    """Opener berurutan: tiap panggilan memakai satu elemen `steps`
    `("payload", obj)` atau `("error", exc)` — untuk jalur 401 -> refresh -> retry."""
    seen = [] if seen is None else seen
    state = {"i": 0}

    def opener(req, timeout=None):
        seen.append((req, timeout))
        kind, value = steps[state["i"]]
        state["i"] += 1
        if kind == "error":
            raise value
        return FakeResponse(value)
    opener.seen = seen
    return opener


def http_error(url, code, headers=None):
    return urllib.error.HTTPError(url, code, "err", headers or {}, None)


class HomeCase(unittest.TestCase):
    """HOME=tmp per test (restorasi rapi), plus helper patch modul/env ber-`addCleanup`."""

    def setUp(self):
        self.tmp = tempfile.mkdtemp(dir=os.environ.get("TMPDIR", "/tmp"))
        self.addCleanup(__import__("shutil").rmtree, self.tmp, ignore_errors=True)
        self.home = os.path.join(self.tmp, "home")
        os.makedirs(self.home)
        self._old_home = os.environ.get("HOME")
        os.environ["HOME"] = self.home
        self.addCleanup(self._restore_home)

    def _restore_home(self):
        if self._old_home is None:
            os.environ.pop("HOME", None)
        else:
            os.environ["HOME"] = self._old_home

    def start(self, patcher):
        """Jalankan `mock.patch.object(quota_lib, "<literal>", …)`; berhenti otomatis.

        Nama atributnya literal di tiap call-site supaya pemindai F9 (tests/test_outbox.py)
        bisa membacanya; `setattr` dinamis dengan nama variabel terbaca `<unresolved>`.
        """
        patcher.start()
        self.addCleanup(patcher.stop)
        return patcher

    def set_env(self, name, value):
        old = os.environ.get(name)
        os.environ[name] = value
        self.addCleanup(lambda: os.environ.__setitem__(name, old) if old is not None
                        else os.environ.pop(name, None))

    def unset_env(self, name):
        old = os.environ.pop(name, None)
        self.addCleanup(lambda: os.environ.__setitem__(name, old) if old is not None
                        else os.environ.pop(name, None))


class ClaudeRowsCase(HomeCase):
    def write_credentials(self, config_dir, token):
        os.makedirs(config_dir, exist_ok=True)
        with open(os.path.join(config_dir, ".credentials.json"), "w") as f:
            json.dump({"claudeAiOauth": {"accessToken": token}}, f)

    def test_claude_rows_machine_shape(self):
        self.write_credentials(os.path.join(self.home, ".claude"), "tok-a")
        rows = quota_lib.claude_rows(opener=opener_for(CLAUDE_USAGE))
        self.assertEqual([r["window"] for r in rows], ["5h", "1wk"])
        self.assertEqual(rows[0]["pct"], 19.0)
        self.assertEqual(rows[0]["account"], "a")
        self.assertIsInstance(rows[0]["resets_epoch"], int)
        self.assertEqual(quota_lib.iso_z(rows[0]["resets_epoch"]), "2026-10-18T11:20:00Z")

    def test_claude_rows_b_account(self):
        self.write_credentials(os.path.join(self.home, ".claude-b"), "tok-b")
        rows = quota_lib.claude_rows("~/.claude-b", opener=opener_for(CLAUDE_USAGE))
        self.assertEqual({r["account"] for r in rows}, {"b"})

    def test_account_predicates(self):
        self.assertFalse(quota_lib.claude_account_a(self.home))
        self.assertFalse(quota_lib.claude_account_b(self.home))
        os.makedirs(os.path.join(self.home, ".claude"))
        self.assertTrue(quota_lib.claude_account_a(self.home))
        self.assertFalse(quota_lib.claude_account_b(self.home))
        os.makedirs(os.path.join(self.home, ".claude-b"))
        self.assertTrue(quota_lib.claude_account_a(self.home))
        self.assertTrue(quota_lib.claude_account_b(self.home))

    def test_b_account_predicate_alone(self):
        os.makedirs(os.path.join(self.home, ".claude-b"))
        self.assertFalse(quota_lib.claude_account_a(self.home))
        self.assertTrue(quota_lib.claude_account_b(self.home))

    def test_credentials_file_fallback_without_security(self):
        """No `security` on Linux: the token comes from `<config_dir>/.credentials.json`."""
        self.write_credentials(os.path.join(self.home, ".claude"), "tok-file")
        old_path = os.environ.get("PATH")
        os.environ["PATH"] = os.path.join(self.tmp, "no-bin")
        self.addCleanup(lambda: os.environ.__setitem__("PATH", old_path) if old_path is not None
                        else os.environ.pop("PATH", None))
        self.assertEqual(quota_lib.claude_oauth_token(), "tok-file")

    def test_error_message_carries_no_token(self):
        sentinel = "CLAUDE-SECRET-SENTINEL-4b1d"
        self.write_credentials(os.path.join(self.home, ".claude"), sentinel)

        def opener(req, timeout=None):
            raise urllib.error.HTTPError(req.full_url, 429, "Too Many", {}, None)

        with self.assertRaises(Exception) as ctx:
            quota_lib.claude_rows(opener=opener)
        self.assertNotIn(sentinel, str(ctx.exception))

    # --- karakterisasi survivor (analisis C-4) --------------------------------------------------

    def patch_token(self, token="tok-abc"):
        """Hermetik: jangan bergantung keychain mesin saat menguji jalur permintaan."""
        self.start(mock.patch.object(quota_lib, "claude_oauth_token",
                                     lambda config_dir=None: token))

    def test_b_account_normalizes_config_dir(self):
        self.patch_token()
        op = opener_for(CLAUDE_USAGE)
        rows = quota_lib.claude_rows("~/.claude-b/", opener=op)
        self.assertEqual({r["account"] for r in rows}, {"b"})
        rows = quota_lib.claude_rows("~/.claude-b", opener=op)
        self.assertEqual({r["account"] for r in rows}, {"b"})
        rows = quota_lib.claude_rows("~/.claude-bX", opener=op)
        self.assertEqual({r["account"] for r in rows}, {"a"})  # akhiran X bukan akun b

    def test_forwards_timeout_and_opener(self):
        self.patch_token()
        rec = recording_opener(CLAUDE_USAGE)
        quota_lib.claude_rows(opener=rec)
        self.assertEqual(len(rec.seen), 1)
        self.assertEqual(rec.seen[0][1], 15)
        rec2 = recording_opener(CLAUDE_USAGE)
        quota_lib.claude_rows(timeout=77, opener=rec2)
        self.assertEqual(rec2.seen[0][1], 77)
        self.assertEqual(len(rec2.seen), 1)

    def test_present_invalid_window_fails_the_account(self):
        """I1: an absent key is omitted; a present object without utilization is malformed."""
        self.patch_token()
        payload = {"five_hour": {"resets_at": "2026-10-18T11:20:00Z"},
                   "seven_day": {"utilization": 41.0, "resets_at": "2026-10-22T09:00:00Z"}}
        with self.assertRaises(quota_lib.QuotaError):
            quota_lib.claude_rows(opener=opener_for(payload))

    def test_missing_resets_is_none(self):
        self.patch_token()
        payload = {"five_hour": {"utilization": 19.0},  # tanpa resets_at
                   "seven_day": {"utilization": 41.0, "resets_at": "2026-10-22T09:00:00Z"}}
        rows = quota_lib.claude_rows(opener=opener_for(payload))
        self.assertIsNone(rows[0]["resets_epoch"])

    def test_no_windows_message_exact(self):
        self.patch_token()
        with self.assertRaises(RuntimeError) as ctx:
            quota_lib.claude_rows(opener=opener_for({}))
        self.assertEqual(str(ctx.exception), "no claude usage windows")

    # --- karakterisasi survivor (machine-survivor-dispositions Cluster A) ------------------------

    def test_claude_missing_first_window_still_yields_second(self):
        """I1: an absent first key is skipped; the later window still yields a row."""
        self.patch_token()
        payload = {"seven_day": {"utilization": 41.0, "resets_at": "2026-10-22T09:00:00Z"}}
        rows = quota_lib.claude_rows(opener=opener_for(payload))
        self.assertEqual(len(rows), 1)
        self.assertEqual(rows[0]["window"], "1wk")

    def test_claude_non_dict_window_message_exact(self):
        self.patch_token()
        with self.assertRaises(quota_lib.QuotaError) as ctx:
            quota_lib.claude_rows(opener=opener_for({"five_hour": "junk"}))
        self.assertEqual(str(ctx.exception), "claude usage window is not an object")

    def test_claude_missing_utilization_message_exact(self):
        self.patch_token()
        payload = {"five_hour": {"resets_at": "2026-10-18T11:20:00Z"}}
        with self.assertRaises(quota_lib.QuotaError) as ctx:
            quota_lib.claude_rows(opener=opener_for(payload))
        self.assertEqual(str(ctx.exception), "claude utilization is missing")


class ClaudeUsageDataCase(HomeCase):
    """Karakterisasi survivor C-3: akses mentah `claude_usage_data` — header, 401/429, pesan."""

    def setUp(self):
        super().setUp()
        self.start(mock.patch.object(quota_lib, "claude_oauth_token",
                                     lambda config_dir=None: "tok-abc"))

    def test_request_bearer_header_url_and_default_timeout(self):
        rec = recording_opener(CLAUDE_USAGE)
        data = quota_lib.claude_usage_data(opener=rec)
        self.assertEqual(data, CLAUDE_USAGE)
        self.assertEqual(len(rec.seen), 1)
        req = rec.seen[0][0]
        self.assertEqual(req.full_url, quota_lib.CLAUDE_USAGE_URL)
        self.assertEqual(req.get_header("Authorization"), "Bearer tok-abc")
        self.assertEqual(rec.seen[0][1], 15)

    def test_missing_token_message_exact(self):
        self.start(mock.patch.object(quota_lib, "claude_oauth_token",
                                     lambda config_dir=None: None))
        rec = recording_opener(CLAUDE_USAGE)
        with self.assertRaises(RuntimeError) as ctx:
            quota_lib.claude_usage_data(opener=rec)
        self.assertEqual(str(ctx.exception), "no claude oauth token in keychain")
        self.assertEqual(rec.seen, [])

    def test_429_is_rate_limited_with_header(self):
        rec = recording_opener(error=http_error(quota_lib.CLAUDE_USAGE_URL, 429,
                                                {"Retry-After": "7"}))
        with self.assertRaises(quota_lib.RateLimited) as ctx:
            quota_lib.claude_usage_data(opener=rec)
        self.assertEqual(str(ctx.exception), "claude usage HTTP 429")
        self.assertEqual(ctx.exception.retry_after, 7.0)

    def test_http_500_message_exact(self):
        rec = recording_opener(error=http_error(quota_lib.CLAUDE_USAGE_URL, 500))
        with self.assertRaises(RuntimeError) as ctx:
            quota_lib.claude_usage_data(opener=rec)
        self.assertEqual(str(ctx.exception), "claude usage HTTP 500")

    def test_non_dict_payload_message(self):
        rec = recording_opener([1, 2])
        with self.assertRaises(RuntimeError) as ctx:
            quota_lib.claude_usage_data(opener=rec)
        self.assertEqual(str(ctx.exception), "claude usage returned no object")


WHAM = {
    "plan_type": "plus",
    "rate_limit": {
        "primary_window": {"used_percent": 8, "limit_window_seconds": 18000, "reset_at": 1792322400},
        "secondary_window": {"used_percent": 21, "limit_window_seconds": 604800, "reset_at": 1792927200},
        "code_review_rate_limit": None,
    },
}


class CodexMachineRowsCase(unittest.TestCase):
    def test_machine_windows_not_tui_labels(self):
        rows = quota_lib.codex_machine_rows(WHAM)
        self.assertEqual([r["window"] for r in rows], ["5h", "1wk"])
        self.assertNotIn("5hr", [r["window"] for r in rows])
        self.assertEqual(rows[0]["pct"], 8.0)
        self.assertEqual(rows[0]["plan"], "Plus")
        self.assertEqual(quota_lib.iso_z(rows[0]["resets_epoch"]), "2026-10-18T11:20:00Z")

    def test_missing_reset_is_none(self):
        data = {"plan_type": "plus", "rate_limit": {"primary_window": {"used_percent": 8,
                                                                      "limit_window_seconds": 18000}}}
        rows = quota_lib.codex_machine_rows(data)
        self.assertIsNone(rows[0]["resets_epoch"])

    def test_usage_data_gets_wham_only(self):
        """The machine source is GET wham/usage: 0 tokens, never the Responses POST."""
        seen = []
        home = tempfile.mkdtemp(dir=os.environ["TMPDIR"])
        self.addCleanup(__import__("shutil").rmtree, home, ignore_errors=True)
        os.makedirs(os.path.join(home, ".codex"))
        with open(os.path.join(home, ".codex", "auth.json"), "w") as f:
            json.dump({"tokens": {"access_token": "tok", "account_id": "acct"}}, f)
        old = os.environ.get("HOME")
        os.environ["HOME"] = home
        self.addCleanup(lambda: os.environ.__setitem__("HOME", old) if old else os.environ.pop("HOME", None))
        data = quota_lib.codex_usage_data(opener=opener_for(WHAM, seen))
        self.assertEqual(len(seen), 1)
        self.assertIn("wham/usage", seen[0])
        self.assertNotIn("codex/responses", " ".join(seen))
        self.assertEqual([r["window"] for r in quota_lib.codex_machine_rows(data)], ["5h", "1wk"])

    # --- karakterisasi survivor (analisis C-6) --------------------------------------------------

    def test_not_an_object_message_exact(self):
        with self.assertRaises(RuntimeError) as ctx:
            quota_lib.codex_machine_rows([1])
        self.assertEqual(str(ctx.exception), "codex usage response is not an object")

    def test_non_dict_rate_limit_is_windows_error(self):
        with self.assertRaises(RuntimeError) as ctx:
            quota_lib.codex_machine_rows({"plan_type": "plus", "rate_limit": "bogus"})
        self.assertEqual(str(ctx.exception), "no rate_limit windows in codex usage response")
        with self.assertRaises(RuntimeError) as ctx:
            quota_lib.codex_machine_rows({"plan_type": "plus"})
        self.assertEqual(str(ctx.exception), "no rate_limit windows in codex usage response")

    def test_primary_missing_secondary_kept(self):
        data = {"rate_limit": {"secondary_window": {"used_percent": 21,
                                                    "limit_window_seconds": 604800,
                                                    "reset_at": 1792927200}}}
        rows = quota_lib.codex_machine_rows(data)
        self.assertEqual([r["window"] for r in rows], ["1wk"])

    def test_present_invalid_primary_pct_fails_the_api_payload(self):
        """I1: a present unusable API window falls back; it is not silently dropped."""
        data = {"rate_limit": {"primary_window": {"used_percent": "junk",
                                                  "limit_window_seconds": 18000},
                               "secondary_window": {"used_percent": 21,
                                                    "limit_window_seconds": 604800}}}
        with self.assertRaises(quota_lib.QuotaError):
            quota_lib.codex_machine_rows(data)

    # --- karakterisasi survivor (machine-survivor-dispositions Cluster B) ------------------------

    def test_codex_non_dict_window_message_exact(self):
        with self.assertRaises(quota_lib.QuotaError) as ctx:
            quota_lib.codex_machine_rows({"rate_limit": {"primary_window": "x"}})
        self.assertEqual(str(ctx.exception), "codex usage window is not an object")

    def test_codex_missing_used_percent_message_exact(self):
        data = {"rate_limit": {"primary_window": {"limit_window_seconds": 18000}}}
        with self.assertRaises(quota_lib.QuotaError) as ctx:
            quota_lib.codex_machine_rows(data)
        self.assertEqual(str(ctx.exception), "codex used_percent is missing")


CODEX_TOKENS = {"tokens": {"access_token": "tok-1", "refresh_token": "ref-1",
                           "account_id": "acct-1"}}


class CodexUsageDataCase(HomeCase):
    """Karakterisasi survivor C-5 (MANDAT plan): cabang header/401->refresh->retry/429
    `codex_usage_data`."""

    def setUp(self):
        super().setUp()
        self.write_auth(CODEX_TOKENS)

    def write_auth(self, payload):
        os.makedirs(os.path.join(self.home, ".codex"), exist_ok=True)
        with open(os.path.join(self.home, ".codex", "auth.json"), "w") as f:
            json.dump(payload, f)

    def patch_refresh(self, result=("tok-2", "acct-2")):
        """Rekam argumen pemanggilan `codex_refresh_token`; tak pernah menyentuh jaringan."""
        calls = []

        def fake(refresh, opener=None, timeout=None):
            calls.append(refresh)
            return result
        self.start(mock.patch.object(quota_lib, "codex_refresh_token", fake))
        return calls

    def test_headers_account_id_and_default_timeout(self):
        rec = recording_opener(WHAM)
        data = quota_lib.codex_usage_data(opener=rec)
        self.assertEqual(data, WHAM)
        self.assertEqual(len(rec.seen), 1)
        req = rec.seen[0][0]
        self.assertEqual(req.full_url, quota_lib.CODEX_USAGE)
        self.assertEqual(req.get_header("Authorization"), "Bearer tok-1")
        # Python 3.13+: get_header exact-match; add_header menyimpan key.capitalize().
        self.assertEqual(req.get_header("Chatgpt-account-id"), "acct-1")
        self.assertEqual(rec.seen[0][1], 15)

    def test_no_account_id_header_when_account_missing(self):
        self.write_auth({"tokens": {"access_token": "tok-1", "refresh_token": "ref-1"}})
        rec = recording_opener(WHAM)
        quota_lib.codex_usage_data(opener=rec)
        self.assertIsNone(rec.seen[0][0].get_header("Chatgpt-account-id"))

    def test_429_is_rate_limited_with_header(self):
        rec = recording_opener(error=http_error(quota_lib.CODEX_USAGE, 429, {"Retry-After": "7"}))
        with self.assertRaises(quota_lib.RateLimited) as ctx:
            quota_lib.codex_usage_data(opener=rec)
        self.assertEqual(str(ctx.exception), "codex usage HTTP 429")
        self.assertEqual(ctx.exception.retry_after, 7.0)

    def test_401_refreshes_token_and_retries_with_new_account(self):
        calls = self.patch_refresh()
        rec = sequenced_opener([("error", http_error(quota_lib.CODEX_USAGE, 401)),
                                ("payload", WHAM)])
        data = quota_lib.codex_usage_data(opener=rec)
        self.assertEqual(data, WHAM)
        self.assertEqual(calls, ["ref-1"])
        self.assertEqual(len(rec.seen), 2)
        retry = rec.seen[1][0]
        self.assertEqual(retry.get_header("Authorization"), "Bearer tok-2")
        self.assertEqual(retry.get_header("Chatgpt-account-id"), "acct-2")

    def test_401_without_refresh_reraises_and_skips_refresh(self):
        self.write_auth({"tokens": {"access_token": "tok-1", "account_id": "acct-1"}})
        calls = self.patch_refresh()
        rec = recording_opener(error=http_error(quota_lib.CODEX_USAGE, 401))
        with self.assertRaises(quota_lib.CodexUnauthorized) as ctx:
            quota_lib.codex_usage_data(opener=rec)
        self.assertEqual(str(ctx.exception), "codex usage HTTP 401")
        self.assertEqual(calls, [])

    def test_500_message_exact(self):
        rec = recording_opener(error=http_error(quota_lib.CODEX_USAGE, 500))
        with self.assertRaises(RuntimeError) as ctx:
            quota_lib.codex_usage_data(opener=rec)
        self.assertEqual(str(ctx.exception), "codex usage HTTP 500")


class CodexRolloutShapeCase(unittest.TestCase):
    def test_rollout_keeps_plan_and_four_tuples(self):
        home = tempfile.mkdtemp(dir=os.environ["TMPDIR"])
        self.addCleanup(__import__("shutil").rmtree, home, ignore_errors=True)
        d = os.path.join(home, ".codex", "sessions", "2026", "10", "18")
        os.makedirs(d)
        with open(os.path.join(d, "rollout-2026-10-18T08-00-00.jsonl"), "w") as f:
            f.write(json.dumps({"payload": {"rate_limits": {
                "plan_type": "plus",
                "primary": {"used_percent": 12.5, "window_minutes": 300, "resets_at": 1790657849},
                "secondary": {"used_percent": 50, "resets_at": 1790657849}}}}) + "\n")
        old = os.environ.get("HOME")
        os.environ["HOME"] = home
        self.addCleanup(lambda: os.environ.__setitem__("HOME", old) if old else os.environ.pop("HOME", None))
        plan, rows = quota_lib.fetch_codex_rollout()
        self.assertEqual(plan, "Plus")
        self.assertEqual(len(rows[0]), 4)
        self.assertEqual(rows[0][0], "5hr")  # TUI label shape is kept for the caller in quota
        self.assertTrue(rows[0][3].startswith("data "))

    def test_rollout_raw_returns_raw_rate_limits_of_newest_file(self):
        """Raw accessor (plan T3/T6): dict `rate_limits` apa adanya — dipakai baris manusia
        `week used=50% … plan=plus`; tanpa label `win()` dan tanpa `titled()`."""
        home = tempfile.mkdtemp(dir=os.environ["TMPDIR"])
        self.addCleanup(__import__("shutil").rmtree, home, ignore_errors=True)
        d = os.path.join(home, ".codex", "sessions", "2026", "10", "18")
        os.makedirs(d)

        def rollout(name, payload, mtime_s):
            path = os.path.join(d, name)
            with open(path, "w") as f:
                f.write(json.dumps(payload) + "\n")
            os.utime(path, (mtime_s, mtime_s))
            return path

        limits = lambda pct: {"payload": {"rate_limits": {
            "plan_type": "plus",
            "primary": {"used_percent": pct, "window_minutes": 300, "resets_at": 1790657849},
            "secondary": {"used_percent": 50, "resets_at": 1790657849}}}}
        rollout("rollout-2026-10-18T07-00-00.jsonl", limits(12.5), 1790657800)
        rollout("rollout-2026-10-18T08-00-00.jsonl", limits(33.0), 1790657850)
        # File terbaru tanpa rate_limits harus dilewati, bukan menggagalkan.
        rollout("rollout-2026-10-18T09-00-00.jsonl", {"payload": {"session_meta": {}}}, 1790657900)
        old = os.environ.get("HOME")
        os.environ["HOME"] = home
        self.addCleanup(lambda: os.environ.__setitem__("HOME", old) if old
                        else os.environ.pop("HOME", None))
        raw = quota_lib.codex_rollout_raw()
        self.assertIsInstance(raw, dict)
        self.assertEqual(raw["plan_type"], "plus")
        self.assertEqual(raw["primary"]["used_percent"], 33.0)
        self.assertEqual(raw["secondary"]["used_percent"], 50)

    def test_rollout_machine_read_at_is_file_mtime(self):
        """butir-3c review-2: `rows, read_at = codex_rollout_machine()` — `read_at` =
        mtime file rollout terbaru yang punya `rate_limits`, bukan `time.time()`."""
        home = tempfile.mkdtemp(dir=os.environ["TMPDIR"])
        self.addCleanup(__import__("shutil").rmtree, home, ignore_errors=True)
        d = os.path.join(home, ".codex", "sessions", "2026", "10", "18")
        os.makedirs(d)
        path = os.path.join(d, "rollout-2026-10-18T08-00-00.jsonl")
        with open(path, "w") as f:
            f.write(json.dumps({"payload": {"rate_limits": {
                "plan_type": "plus",
                "primary": {"used_percent": 12.5, "window_minutes": 300, "resets_at": 1790657849},
                "secondary": {"used_percent": 50, "resets_at": 1790657849}}}}) + "\n")
        os.utime(path, (1790657850, 1790657850))
        old = os.environ.get("HOME")
        os.environ["HOME"] = home
        self.addCleanup(lambda: os.environ.__setitem__("HOME", old) if old
                        else os.environ.pop("HOME", None))
        rows, read_at = quota_lib.codex_rollout_machine()
        self.assertEqual(read_at, 1790657850)
        self.assertEqual(rows[0]["window"], "5h")
        self.assertEqual(rows[0]["pct"], 12.5)
        self.assertEqual(rows[0]["plan"], "Plus")
        self.assertIsInstance(rows[0]["resets_epoch"], int)


KENARI = {"plan": {"name": "Studio", "windows": {
    "month": {"remaining_rp": 1040198, "resets_at": "2026-10-26T14:40:23Z", "used_rp": 159802},
    "week": {"remaining_rp": 100, "used_rp": 0, "resets_at": None}}}}

# Fixture uji (analisis C-8): jendela equal/zero/custom di samping month yang biasa.
KENARI_EDGE = {"plan": {"name": "Studio", "windows": {
    "month":  {"remaining_rp": 1040198, "resets_at": "2026-10-26T14:40:23Z", "used_rp": 159802},
    "equal":  {"used_rp": 50, "remaining_rp": 50, "resets_at": None},
    "custom": {"used_rp": 10, "remaining_rp": 90, "resets_at": None},  # key tak dikenal
}}}


class KenariMachineRowsCase(unittest.TestCase):
    def test_remaining_rp_is_an_int(self):
        rows = quota_lib.kenari_machine_rows(KENARI)
        self.assertIsInstance(rows[0]["remaining_rp"], int)
        self.assertEqual(rows[0]["remaining_rp"], 1040198)
        self.assertNotIn("Rp1,040,198", str(rows))

    def test_month_and_week_windows(self):
        rows = quota_lib.kenari_machine_rows(KENARI)
        self.assertEqual([r["window"] for r in rows], ["1mo", "1wk"])
        self.assertIsInstance(rows[0]["resets_epoch"], int)

    def test_null_resets_is_none_with_raw_passthrough(self):
        rows = quota_lib.kenari_machine_rows(KENARI)
        self.assertIsNone(rows[1]["resets_epoch"])
        self.assertIsNone(rows[1]["resets_raw"])
        self.assertEqual(rows[0]["resets_raw"], "2026-10-26T14:40:23Z")

    def test_human_fields_present(self):
        """`capacity.sh:40` prints the raw key, used_rp and resets string."""
        rows = quota_lib.kenari_machine_rows(KENARI)
        self.assertEqual(rows[0]["key"], "month")
        self.assertEqual(rows[0]["used_rp"], 159802)

    def test_kenari_seam_wins_before_read_key(self):
        """`KENARI_SEAM_JSON` (plan T4): baca file mentah, berhenti sebelum `read_key`
        — sama seperti `ZAI_QUOTA_JSON`."""
        poisoned = []

        def boom(*a, **k):
            poisoned.append("read_key")
            raise AssertionError("read_key must not run when KENARI_SEAM_JSON is set")

        old_read = quota_lib.read_key
        quota_lib.read_key = boom
        self.addCleanup(setattr, quota_lib, "read_key", old_read)
        path = os.path.join(tempfile.mkdtemp(dir=os.environ["TMPDIR"]), "kenari.json")
        with open(path, "w") as f:
            json.dump(KENARI, f)
        old = os.environ.get("KENARI_SEAM_JSON")
        os.environ["KENARI_SEAM_JSON"] = path
        self.addCleanup(lambda: os.environ.__setitem__("KENARI_SEAM_JSON", old) if old
                        else os.environ.pop("KENARI_SEAM_JSON", None))
        data = quota_lib.fetch_kenari()
        self.assertEqual(data, KENARI)  # dict mentah — bukan tuple (plan, rows)
        self.assertEqual(poisoned, [])

    def test_kenari_key_targets_deployed_file(self):
        """KENARI_KEY menunjuk file yang benar-benar ada di disk. Update plugin
        kenari v0.2.2 (2026-10-31) me-rename `kenari.key` -> `kenari.key.disabled`
        dan pindah ke per-lane `kenari-oc.key`; konstanta yang drift membuat
        fetch_kenari() FileNotFoundError dan lane Kenari stale."""
        self.assertEqual(quota_lib.KENARI_KEY, "~/.config/opencode/kenari-oc.key")

    def test_kenari_machine_rows_consumes_fetch_kenari(self):
        """Kontrak internal dua call-site (lane mesin + renderer manusia):
        `kenari_machine_rows(fetch_kenari())` — fetch_kenari harus mengembalikan data mentah."""
        home = tempfile.mkdtemp(dir=os.environ["TMPDIR"])
        self.addCleanup(__import__("shutil").rmtree, home, ignore_errors=True)
        keydir = os.path.join(home, ".config", "opencode")
        os.makedirs(keydir)
        with open(os.path.join(keydir, os.path.basename(quota_lib.KENARI_KEY)), "w") as f:
            f.write("dummy-key\n")
        old = os.environ.get("HOME")
        os.environ["HOME"] = home
        self.addCleanup(lambda: os.environ.__setitem__("HOME", old) if old
                        else os.environ.pop("HOME", None))
        old_get = quota_lib.get_json
        quota_lib.get_json = lambda *a, **k: KENARI
        self.addCleanup(setattr, quota_lib, "get_json", old_get)
        rows = quota_lib.kenari_machine_rows(quota_lib.fetch_kenari())
        self.assertEqual(rows[0]["window"], "1mo")
        self.assertEqual(rows[0]["key"], "month")

    # --- karakterisasi survivor (analisis C-8) --------------------------------------------------

    def test_pct_math_for_measured_values(self):
        rows = quota_lib.kenari_machine_rows(KENARI_EDGE)
        self.assertEqual([r["key"] for r in rows], ["month", "equal", "custom"])
        self.assertEqual(rows[0]["pct"], 159802 / 1200000 * 100)
        self.assertEqual(rows[1]["pct"], 50.0)

    def test_unknown_window_key_falls_back_and_pct_key_kept(self):
        rows = quota_lib.kenari_machine_rows(KENARI_EDGE)
        custom = rows[2]
        self.assertEqual(custom["window"], "custom")  # key tak dikenal tampil apa adanya
        self.assertEqual(custom["key"], "custom")
        self.assertEqual(custom["pct"], 10.0)

    def test_empty_payload_is_a_parse_failure(self):
        """Code review round 1 finding 2: `{}` has no windows; it must not print nothing and exit 0."""
        with self.assertRaises(RuntimeError):
            quota_lib.kenari_machine_rows({})
        with self.assertRaises(RuntimeError):
            quota_lib.kenari_machine_rows({"plan": {"name": "Studio", "windows": {}}})
        with self.assertRaises(RuntimeError):
            quota_lib.kenari_machine_rows({"code": 401, "msg": "unauthorized"})


class FetchKenariRequestCase(HomeCase):
    """Karakterisasi survivor C-7: jalur key `fetch_kenari` — URL/header/value get_json persis."""

    def test_get_json_called_with_exact_url_header_value(self):
        self.unset_env("KENARI_SEAM_JSON")
        seen = []

        def fake_read_key(path):
            seen.append(path)
            return "dummy-key"
        args = []

        def fake_get_json(*a):
            args.append(a)
            return KENARI
        self.start(mock.patch.object(quota_lib, "read_key", fake_read_key))
        self.start(mock.patch.object(quota_lib, "get_json", fake_get_json))
        data = quota_lib.fetch_kenari()
        self.assertEqual(data, KENARI)
        self.assertEqual(seen, [quota_lib.KENARI_KEY])
        self.assertEqual(args, [("https://kenari.id/v1/account/quota", "authorization",
                                 "Bearer dummy-key")])


ZAI = {"code": 200, "data": {"level": "glm-coding-plan", "limits": [
    {"type": "TOKENS_LIMIT", "unit": 3, "number": 5, "usage": 1000, "currentValue": 100,
     "percentage": 10, "nextResetTime": None},
    {"type": "TOKENS_LIMIT", "unit": 6, "number": 1, "usage": 2000, "currentValue": 500,
     "percentage": 25},
    {"type": "TOKENS_LIMIT", "unit": 9, "number": 1, "usage": 50, "currentValue": 5,
     "percentage": 10, "nextResetTime": 1792322400000}]}}


class ZaiMachineRowsCase(unittest.TestCase):
    def test_unit_mapping(self):
        rows = quota_lib.zai_machine_rows(ZAI)
        self.assertEqual([r["window"] for r in rows], ["5h", "1wk", "u9x1"])

    def test_int_values_and_human_fields(self):
        rows = quota_lib.zai_machine_rows(ZAI)
        self.assertEqual((rows[0]["used"], rows[0]["limit"]), (100, 1000))
        self.assertIsInstance(rows[0]["used"], int)
        self.assertEqual(rows[0]["level"], "glm-coding-plan")
        self.assertEqual(rows[0]["unit"], 3)
        self.assertEqual(rows[0]["percentage"], 10)

    def test_null_and_missing_resets(self):
        rows = quota_lib.zai_machine_rows(ZAI)
        self.assertIsNone(rows[0]["resets_epoch"])
        self.assertIsNone(rows[1]["resets_epoch"])
        self.assertEqual(quota_lib.iso_z(rows[2]["resets_epoch"]), "2026-10-18T11:20:00Z")

    def test_missing_values_are_a_parse_failure(self):
        """Code review round 1 finding 2: a window without `usage`/`currentValue` is not a
        fabricated `0/0`; it is a parse failure (`used=-`/`limit=-`, not `ok`)."""
        data = {"code": 200, "data": {"level": "glm-coding-plan", "limits": [
            {"type": "TOKENS_LIMIT", "unit": 3, "number": 5}]}}
        with self.assertRaises(RuntimeError):
            quota_lib.zai_machine_rows(data)

    def test_partial_window_fails_the_lane(self):
        """One unmeasurable window makes the payload unusable: no half-fabricated row set."""
        data = {"code": 200, "data": {"level": "glm-coding-plan", "limits": [
            {"unit": 3, "number": 5, "usage": 1000, "currentValue": 100, "percentage": 10},
            {"unit": 6, "number": 1, "percentage": 25}]}}
        with self.assertRaises(RuntimeError):
            quota_lib.zai_machine_rows(data)

    def test_empty_payload_is_a_parse_failure(self):
        """`{}` has no limits: it must not read as "nothing to print, everything ok"."""
        with self.assertRaises(RuntimeError):
            quota_lib.zai_machine_rows({})

    def test_api_error_payload_is_a_parse_failure(self):
        """An API error object carries no quota data; it is a parse failure, not an empty ok."""
        with self.assertRaises(RuntimeError):
            quota_lib.zai_machine_rows({"code": 401, "msg": "unauthorized", "success": False})
        with self.assertRaises(RuntimeError):
            quota_lib.zai_machine_rows({"code": 200, "data": {"level": "x", "limits": []}})
        with self.assertRaises(RuntimeError):
            quota_lib.zai_machine_rows({"code": 200, "data": {"level": "x"}})


class ZaiSeamCase(unittest.TestCase):
    def test_env_json_stops_before_read_key(self):
        """`ZAI_QUOTA_JSON` must win before `read_key` runs; a traced key path must stay unread."""
        trace = []
        path = os.path.join(tempfile.mkdtemp(dir=os.environ["TMPDIR"]), "zai.json")
        with open(path, "w") as f:
            json.dump(ZAI, f)

        def fake_read_key(p):
            trace.append(p)
            raise AssertionError("read_key must not run when ZAI_QUOTA_JSON is set")

        old_read, old_env = quota_lib.read_key, os.environ.get("ZAI_QUOTA_JSON")
        quota_lib.read_key = fake_read_key
        os.environ["ZAI_QUOTA_JSON"] = path

        def restore():
            quota_lib.read_key = old_read
            if old_env is None:
                os.environ.pop("ZAI_QUOTA_JSON", None)
            else:
                os.environ["ZAI_QUOTA_JSON"] = old_env
        self.addCleanup(restore)
        data = quota_lib.fetch_zai()
        self.assertEqual(trace, [])
        self.assertEqual([r["window"] for r in quota_lib.zai_machine_rows(data)], ["5h", "1wk", "u9x1"])

    def test_missing_env_file_raises_without_key(self):
        old = os.environ.get("ZAI_QUOTA_JSON")
        os.environ["ZAI_QUOTA_JSON"] = os.path.join(tempfile.mkdtemp(dir=os.environ["TMPDIR"]), "nope.json")
        self.addCleanup(lambda: os.environ.__setitem__("ZAI_QUOTA_JSON", old) if old
                        else os.environ.pop("ZAI_QUOTA_JSON", None))
        with self.assertRaises(Exception):
            quota_lib.fetch_zai()


class FetchZaiRequestCase(HomeCase):
    """Karakterisasi survivor C-10: seam env + argumen get_json/read_key persis.
    Stub beracun lama diganti recorder — kegagalan mutan jadi assertion bersih, bukan error."""

    def test_get_json_and_read_key_args_without_env(self):
        self.unset_env("ZAI_QUOTA_JSON")
        seen = []

        def fake_read_key(path):
            seen.append(path)
            return "zkey"
        args = []

        def fake_get_json(*a):
            args.append(a)
            return ZAI
        self.start(mock.patch.object(quota_lib, "read_key", fake_read_key))
        self.start(mock.patch.object(quota_lib, "get_json", fake_get_json))
        data = quota_lib.fetch_zai()
        self.assertEqual(data, ZAI)
        self.assertEqual(seen, [quota_lib.GLM_KEY])
        self.assertEqual(args, [("https://api.z.ai/api/monitor/usage/quota/limit",
                                 "Authorization", "zkey")])

    def test_env_file_wins_and_get_json_never_runs(self):
        path = os.path.join(self.tmp, "zai-env.json")
        with open(path, "w") as f:
            json.dump(ZAI, f)
        self.set_env("ZAI_QUOTA_JSON", path)
        seen = []

        def fake_read_key(p):
            seen.append(p)
            return "zkey"
        calls = []

        def fake_get_json(*a):
            calls.append(a)
            return ZAI
        self.start(mock.patch.object(quota_lib, "read_key", fake_read_key))
        self.start(mock.patch.object(quota_lib, "get_json", fake_get_json))
        data = quota_lib.fetch_zai()
        self.assertEqual(data, ZAI)
        self.assertEqual(seen, [])   # jalur key bila bocor terekam, bukan error
        self.assertEqual(calls, [])  # env menang sebelum get_json

    def test_explicit_json_path_beats_env(self):
        path_a, path_b = os.path.join(self.tmp, "a.json"), os.path.join(self.tmp, "b.json")
        with open(path_a, "w") as f:
            json.dump({"src": "A"}, f)
        with open(path_b, "w") as f:
            json.dump({"src": "B"}, f)
        self.set_env("ZAI_QUOTA_JSON", path_b)
        self.assertEqual(quota_lib.fetch_zai(json_path=path_a), {"src": "A"})


class RetryAfterCase(unittest.TestCase):
    """Karakterisasi survivor C-1: `retry_after` diuji langsung (dulu hanya lewat Exception
    generik)."""

    def test_header_both_cases_and_default(self):
        self.assertEqual(quota_lib.retry_after({"Retry-After": "42"}), 42.0)
        self.assertEqual(quota_lib.retry_after({"retry-after": "42"}), 42.0)
        self.assertEqual(quota_lib.retry_after({}), 180.0)
        self.assertEqual(quota_lib.retry_after({"Retry-After": "junk"}), 180.0)

    def test_invalid_values_fall_back(self):
        self.assertEqual(quota_lib.retry_after({"Retry-After": "0"}), 180.0)
        self.assertEqual(quota_lib.retry_after({"Retry-After": "-3"}), 180.0)
        self.assertEqual(quota_lib.retry_after({"Retry-After": "0.5"}), 0.5)
        self.assertEqual(quota_lib.retry_after({"Retry-After": "nan"}), 180.0)
        self.assertEqual(quota_lib.retry_after({"Retry-After": "inf"}), 180.0)


class AccountPredicatesCase(HomeCase):
    """Karakterisasi survivor C-2 (MANDAT plan): argumen `home` predikat akun — bukan `$HOME`."""

    def test_home_argument_is_not_the_home_env(self):
        os.makedirs(os.path.join(self.home, ".claude"))
        os.makedirs(os.path.join(self.home, ".claude-b"))
        self.assertFalse(quota_lib.claude_account_a("/no/such/home"))
        self.assertFalse(quota_lib.claude_account_b("/no/such/home"))
        self.assertTrue(quota_lib.claude_account_a())   # tanpa argumen -> default `~`
        self.assertTrue(quota_lib.claude_account_b())
        self.assertTrue(quota_lib.claude_account_a(None))  # None -> `~`


class RolloutDirCase(HomeCase):
    """Builder file rollout: tulis jsonl (atau byte mentah), atur mtime."""

    def setUp(self):
        super().setUp()
        self.sessions = os.path.join(self.home, ".codex", "sessions", "2026", "10", "18")
        os.makedirs(self.sessions)

    def rollout(self, name, payload, mtime_s, raw=None):
        path = os.path.join(self.sessions, name)
        with open(path, "wb" if raw is not None else "w") as f:
            f.write(raw if raw is not None else json.dumps(payload) + "\n")
        os.utime(path, (mtime_s, mtime_s))
        return path

    @staticmethod
    def limits(pct):
        return {"payload": {"rate_limits": {
            "plan_type": "plus",
            "primary": {"used_percent": pct, "window_minutes": 300, "resets_at": 1790657849},
            "secondary": {"used_percent": 50, "resets_at": 1790657849}}}}


class CodexRolloutMachineCase(RolloutDirCase):
    """Karakterisasi survivor C-11: sort mtime, slice 20, UTF-8 ignore, pesan error persis."""

    def test_newest_by_mtime_beats_filename_desc(self):
        self.rollout("rollout-2026-10-18T09-00-00.jsonl", self.limits(44.0), 1790657700)
        self.rollout("rollout-2026-10-18T08-00-00.jsonl", self.limits(33.0), 1790657900)
        rows, read_at = quota_lib.codex_rollout_machine()
        self.assertEqual(rows[0]["pct"], 33.0)
        self.assertEqual(read_at, 1790657900)

    def test_newest_by_mtime_beats_filename_asc(self):
        self.rollout("rollout-2026-10-18T08-00-00.jsonl", self.limits(44.0), 1790657700)
        self.rollout("rollout-2026-10-18T09-00-00.jsonl", self.limits(33.0), 1790657900)
        rows, read_at = quota_lib.codex_rollout_machine()
        self.assertEqual(rows[0]["pct"], 33.0)
        self.assertEqual(read_at, 1790657900)

    def test_slice_is_exactly_20(self):
        for i in range(20):
            self.rollout(f"rollout-2026-10-17T00-{i:02d}-00.jsonl",
                         {"payload": {"session_meta": {}}}, 1790658000 + i)
        self.rollout("rollout-2026-10-16T00-00-00.jsonl", self.limits(33.0), 1790657000)
        with self.assertRaises(RuntimeError) as ctx:
            quota_lib.codex_rollout_machine()
        self.assertEqual(str(ctx.exception), "no codex rollout with rate_limits")

    def test_invalid_utf8_line_still_parses_later_line(self):
        raw = b"\xff\xfe junk\n" + (json.dumps(self.limits(33.0)) + "\n").encode()
        self.rollout("rollout-2026-10-18T08-00-00.jsonl", None, 1790657850, raw=raw)
        rows, _ = quota_lib.codex_rollout_machine()
        self.assertEqual(rows[0]["pct"], 33.0)

    def test_newest_corrupt_file_falls_back_to_older(self):
        self.rollout("rollout-2026-10-18T09-00-00.jsonl", None, 1790657900,
                     raw=b'{"payload": {"rate_limits": {"plan_type": "plu\n')
        self.rollout("rollout-2026-10-18T08-00-00.jsonl", self.limits(33.0), 1790657700)
        rows, read_at = quota_lib.codex_rollout_machine()
        self.assertEqual(rows[0]["pct"], 33.0)
        self.assertEqual(read_at, 1790657700)

    def test_unknown_window_label_passthrough(self):
        payload = {"payload": {"rate_limits": {
            "plan_type": "plus",
            "primary": {"used_percent": 12.5, "window_minutes": 90, "resets_at": 1790657849}}}}
        self.rollout("rollout-2026-10-18T08-00-00.jsonl", payload, 1790657850)
        rows, _ = quota_lib.codex_rollout_machine()
        self.assertEqual(rows[0]["window"], "90min")

    def test_empty_home_message_exact(self):
        with self.assertRaises(RuntimeError) as ctx:
            quota_lib.codex_rollout_machine()
        self.assertEqual(str(ctx.exception), "no codex rollout with rate_limits")

    # --- karakterisasi survivor (machine-survivor-dispositions Cluster E) ------------------------

    def test_rollout_non_dict_window_message_exact(self):
        self.rollout("rollout-2026-10-18T08-00-00.jsonl",
                     {"payload": {"rate_limits": {"plan_type": "plus", "primary": "x"}}},
                     1790657850)
        with self.assertRaises(quota_lib.QuotaError) as ctx:
            quota_lib.codex_rollout_machine()
        self.assertEqual(str(ctx.exception), "rollout window is not an object")

    def test_rollout_missing_used_percent_message_exact(self):
        self.rollout("rollout-2026-10-18T08-00-00.jsonl",
                     {"payload": {"rate_limits": {"plan_type": "plus",
                                                  "primary": {"window_minutes": 300,
                                                              "resets_at": 1}}}},
                     1790657850)
        with self.assertRaises(quota_lib.QuotaError) as ctx:
            quota_lib.codex_rollout_machine()
        self.assertEqual(str(ctx.exception), "rollout used_percent is missing")

    def test_rollout_all_windows_invalid_raises_parse_error(self):
        """I1: a newest file whose windows fail the measurement gate falls back to an older file."""
        self.rollout("rollout-2026-10-18T09-00-00.jsonl",
                     {"payload": {"rate_limits": {"plan_type": "plus",
                                                  "primary": {"used_percent": "junk",
                                                              "window_minutes": 300,
                                                              "resets_at": 1}}}},
                     1790657900)
        self.rollout("rollout-2026-10-18T08-00-00.jsonl", self.limits(33.0), 1790657700)
        rows, read_at = quota_lib.codex_rollout_machine()
        self.assertEqual(rows[0]["pct"], 33.0)
        self.assertEqual(read_at, 1790657700)

    def test_rollout_windows_present_but_empty_raises_runtime_message(self):
        """rate_limits tanpa primary/secondary: `last` falsy, file di-skip, tidak ada fallback."""
        self.rollout("rollout-2026-10-18T08-00-00.jsonl",
                     {"payload": {"rate_limits": {"plan_type": "plus"}}}, 1790657850)
        with self.assertRaises(RuntimeError) as ctx:
            quota_lib.codex_rollout_machine()
        self.assertEqual(str(ctx.exception), "no codex rollout with rate_limits")

    # --- round-4 finding 15: scanning/window-identity survivors ---------------------

    def test_corrupt_rate_limits_line_then_valid_line_still_yields_primary(self):
        """_32: a corrupt rate-limits line stops scanning at `break`; scanning must continue."""
        good = json.dumps(self.limits(33.0))
        # corrupt line: rate_limits present in the text, but the line is not valid JSON
        raw = (b'{"payload": {"rate_limits": {"plan_type": "plu\n'
               + good.encode() + b"\n")
        self.rollout("rollout-2026-10-18T08-00-00.jsonl", None, 1790657850, raw=raw)
        rows, _ = quota_lib.codex_rollout_machine()
        self.assertEqual([r["window"] for r in rows], ["5h", "1wk"])
        self.assertEqual(rows[0]["pct"], 33.0)

    def test_primary_record_not_replaced_by_later_secondary_only_record(self):
        """_33: a secondary-only record must not replace a selected primary record."""
        primary_record = self.limits(33.0)
        secondary_only = {"payload": {"rate_limits": {
            "plan_type": "plus",
            "secondary": {"used_percent": 99, "window_minutes": 10080, "resets_at": 1}}}}
        self.rollout("rollout-2026-10-18T08-00-00.jsonl",
                     None, 1790657850,
                     raw=(json.dumps(primary_record) + "\n"
                          + json.dumps(secondary_only) + "\n").encode())
        rows, _ = quota_lib.codex_rollout_machine()
        self.assertEqual([r["window"] for r in rows], ["5h", "1wk"])
        self.assertEqual(rows[0]["pct"], 33.0)

    def test_secondary_window_is_reported_alongside_primary(self):
        """_46/_47: a valid primary plus secondary yields BOTH canonical windows."""
        self.rollout("rollout-2026-10-18T08-00-00.jsonl", self.limits(33.0), 1790657850)
        rows, _ = quota_lib.codex_rollout_machine()
        self.assertEqual([r["window"] for r in rows], ["5h", "1wk"])


class CodexRolloutRawCase(RolloutDirCase):
    """Karakterisasi survivor C-12: akses mentah `codex_rollout_raw` — sort, slice, skip baris."""

    def test_newest_by_mtime_beats_filename_desc(self):
        self.rollout("rollout-2026-10-18T09-00-00.jsonl", self.limits(44.0), 1790657700)
        self.rollout("rollout-2026-10-18T08-00-00.jsonl", self.limits(33.0), 1790657900)
        raw = quota_lib.codex_rollout_raw()
        self.assertEqual(raw["primary"]["used_percent"], 33.0)

    def test_newest_by_mtime_beats_filename_asc(self):
        self.rollout("rollout-2026-10-18T08-00-00.jsonl", self.limits(44.0), 1790657700)
        self.rollout("rollout-2026-10-18T09-00-00.jsonl", self.limits(33.0), 1790657900)
        raw = quota_lib.codex_rollout_raw()
        self.assertEqual(raw["primary"]["used_percent"], 33.0)

    def test_slice_is_exactly_20_raw(self):
        for i in range(20):
            self.rollout(f"rollout-2026-10-17T00-{i:02d}-00.jsonl",
                         {"payload": {"session_meta": {}}}, 1790658000 + i)
        self.rollout("rollout-2026-10-16T00-00-00.jsonl", self.limits(33.0), 1790657000)
        with self.assertRaises(RuntimeError) as ctx:
            quota_lib.codex_rollout_raw()
        self.assertEqual(str(ctx.exception), "no codex rollout with rate_limits")

    def test_invalid_utf8_then_valid_line(self):
        raw = b"\xff\xfe junk\n" + (json.dumps(self.limits(33.0)) + "\n").encode()
        self.rollout("rollout-2026-10-18T08-00-00.jsonl", None, 1790657850, raw=raw)
        self.assertEqual(quota_lib.codex_rollout_raw()["primary"]["used_percent"], 33.0)

    def test_line_without_marker_is_skipped(self):
        raw = (json.dumps({"payload": {"session_meta": {}}}) + "\n"
               + json.dumps(self.limits(33.0)) + "\n").encode()
        self.rollout("rollout-2026-10-18T08-00-00.jsonl", None, 1790657850, raw=raw)
        self.assertEqual(quota_lib.codex_rollout_raw()["primary"]["used_percent"], 33.0)

    def test_broken_json_line_is_skipped(self):
        raw = (b'{"payload": {"rate_limits": {"plan_type": "plu\n'
               + (json.dumps(self.limits(33.0)) + "\n").encode())
        self.rollout("rollout-2026-10-18T08-00-00.jsonl", None, 1790657850, raw=raw)
        self.assertEqual(quota_lib.codex_rollout_raw()["primary"]["used_percent"], 33.0)

    def test_rate_limits_without_primary_is_ignored(self):
        self.rollout("rollout-2026-10-18T08-00-00.jsonl",
                     {"payload": {"rate_limits": {"plan_type": "x"}}}, 1790657850)
        with self.assertRaises(RuntimeError) as ctx:
            quota_lib.codex_rollout_raw()
        self.assertEqual(str(ctx.exception), "no codex rollout with rate_limits")

    def test_unreadable_newest_entry_falls_back(self):
        d = os.path.join(self.sessions, "rollout-2026-10-18T10-00-00.jsonl")
        os.makedirs(d)
        os.utime(d, (1790658000, 1790658000))
        self.rollout("rollout-2026-10-18T08-00-00.jsonl", self.limits(33.0), 1790657700)
        self.assertEqual(quota_lib.codex_rollout_raw()["primary"]["used_percent"], 33.0)

    def test_message_exact(self):
        with self.assertRaises(RuntimeError) as ctx:
            quota_lib.codex_rollout_raw()
        self.assertEqual(str(ctx.exception), "no codex rollout with rate_limits")


# --- in-process coverage of the machine/human layer -------------------------------------------
# docs/process.md §2.3(a): mutmut selects only this file, so the machine and human renderers are
# covered here in-process as well as by the subprocess suites. The subprocess suites stay; these
# tests make the changed code load-bearing inside the mutation selection.

NOW = 1792322400  # 2026-10-18T11:20:00Z


def machine_fetchers(**over):
    base = {
        "claude": lambda: [("a", [{"window": "5h", "pct": 19.0, "resets_epoch": NOW + 600}])],
        "chatgpt": lambda: ([{"window": "5h", "pct": 8.0, "resets_epoch": NOW + 600}], "api", NOW),
        "kenari": lambda: [{"window": "1wk", "pct": 1.0, "remaining_rp": 297072,
                            "resets_epoch": NOW + 600, "key": "week", "used_rp": 3000,
                            "resets_raw": "2026-10-24T14:40:28Z"}],
        "zai": lambda: [{"window": "5h", "used": 100, "limit": 1000, "resets_epoch": NOW + 600,
                         "level": "glm-coding-plan", "unit": 3, "percentage": 10}],
    }
    base.update(over)
    return base


class MachineStateCase(unittest.TestCase):
    def test_precedence(self):
        self.assertEqual(quota_lib.machine_state(None, None, NOW), "unknown")
        self.assertEqual(quota_lib.machine_state(None, NOW + 600, NOW), "unknown")
        self.assertEqual(quota_lib.machine_state("api", NOW - 1, NOW), "expired")
        self.assertEqual(quota_lib.machine_state("rollout", NOW - 1, NOW), "expired")
        self.assertEqual(quota_lib.machine_state("rollout", NOW + 600, NOW), "stale")
        self.assertEqual(quota_lib.machine_state("api", NOW + 600, NOW), "ok")
        self.assertEqual(quota_lib.machine_state("api", None, NOW), "ok")

    def test_machine_exit(self):
        self.assertEqual(quota_lib.machine_exit(["ok", "ok"]), 0)
        self.assertEqual(quota_lib.machine_exit([]), 0)
        for state in ("stale", "expired", "unknown"):
            self.assertEqual(quota_lib.machine_exit(["ok", state]), 3)


class MachineLinesCase(unittest.TestCase):
    def lines(self, sections=None, **over):
        return quota_lib.machine_lines(sections=sections, now=NOW, fetchers=machine_fetchers(**over))

    def test_every_lane_ok(self):
        got = self.lines()
        self.assertEqual([state for _, state in got], ["ok"] * 4)
        self.assertEqual([line.split()[0] for line, _ in got],
                         ["lane=claude", "lane=chatgpt", "lane=kenari", "lane=zai"])

    def test_key_order_per_lane(self):
        expected = {
            "claude": ["lane", "account", "window", "used_pct", "resets", "read_at", "source", "state"],
            "chatgpt": ["lane", "account", "window", "used_pct", "resets", "read_at", "source", "state"],
            "kenari": ["lane", "account", "window", "used_pct", "remaining_rp", "resets", "read_at",
                       "source", "state"],
            "zai": ["lane", "account", "window", "used", "limit", "resets", "read_at", "source", "state"],
        }
        for lane, keys in expected.items():
            line = self.lines(sections=[lane])[0][0]
            self.assertEqual([part.split("=", 1)[0] for part in line.split()], keys, lane)

    def test_failed_lane_shape_per_lane(self):
        def boom():
            raise RuntimeError("HTTP 429")

        for lane in ("claude", "chatgpt", "kenari", "zai"):
            line, state = self.lines(sections=[lane], **{lane: boom})[0]
            self.assertEqual(state, "unknown")
            self.assertIn("resets=-", line)
            self.assertIn("read_at=-", line)
            self.assertIn("source=-", line)
            self.assertIn('reason="HTTP 429"', line)
            self.assertIn(f"lane={lane} account=- window=5h", line)

    def test_claude_accounts_are_separate_rows(self):
        got = self.lines(sections=["claude"],
                         claude=lambda: [("a", [{"window": "5h", "pct": 19.0, "resets_epoch": NOW + 60}]),
                                         ("b", [{"window": "1wk", "pct": 41.0, "resets_epoch": NOW + 60}])])
        self.assertEqual([line.split()[1] for line, _ in got], ["account=a", "account=b"])
        self.assertIn("window=1wk", got[1][0])

    def test_claude_failure_keeps_account_name(self):
        got = self.lines(sections=["claude"], claude=lambda: [("b", RuntimeError("HTTP 401"))])
        self.assertIn("lane=claude account=b ", got[0][0])
        self.assertEqual(got[0][1], "unknown")

    def test_chatgpt_rollout_read_at_is_the_mtime(self):
        got = self.lines(sections=["chatgpt"],
                         chatgpt=lambda: ([{"window": "5h", "pct": 8.0, "resets_epoch": NOW + 60}],
                                          "rollout", 300))
        self.assertIn("source=rollout", got[0][0])
        self.assertIn("read_at=1970-01-01T00:05:00Z", got[0][0])
        self.assertEqual(got[0][1], "stale")

    def test_expired_wins_over_stale(self):
        got = self.lines(sections=["chatgpt"],
                         chatgpt=lambda: ([{"window": "5h", "pct": 8.0, "resets_epoch": NOW - 1}],
                                          "rollout", 300))
        self.assertEqual(got[0][1], "expired")

    def test_section_mapping_and_duplicates(self):
        self.assertTrue(self.lines(sections=["codex"])[0][0].startswith("lane=chatgpt "))
        self.assertTrue(self.lines(sections=["chatgpt"])[0][0].startswith("lane=chatgpt "))
        self.assertEqual(len(self.lines(sections=["zai", "zai"])), 2)

    def test_claude_without_accounts_prints_nothing(self):
        got = self.lines(sections=["claude"], claude=lambda: [])
        self.assertEqual(got, [])
        self.assertEqual(quota_lib.machine_exit([]), 0)


class ReasonCase(unittest.TestCase):
    def test_vocabulary(self):
        self.assertEqual(quota_lib.reason_of(TimeoutError("t")), "timeout")
        self.assertEqual(quota_lib.reason_of(urllib.error.URLError("u")), "network")
        self.assertEqual(quota_lib.reason_of(FileNotFoundError("f")), "config")
        self.assertEqual(quota_lib.reason_of(ValueError("v")), "parse")
        self.assertEqual(quota_lib.reason_of(KeyError("k")), "parse")
        self.assertEqual(quota_lib.reason_of(TypeError("t")), "parse")
        self.assertEqual(quota_lib.reason_of(OSError("o")), "network")
        self.assertEqual(quota_lib.reason_of(RuntimeError("HTTP 500")), "HTTP 500")
        self.assertEqual(quota_lib.reason_of(RuntimeError("boom")), "error")
        self.assertEqual(quota_lib.reason_of(quota_lib.RateLimited("x")), "HTTP 429")
        self.assertEqual(quota_lib.reason_of(quota_lib.QuotaError("x", reason="no-key")), "no-key")
        self.assertEqual(quota_lib.reason_of(quota_lib.QuotaError("x", reason="nonsense")), "error")

    def test_http_error_maps_to_code(self):
        err = urllib.error.HTTPError("u", 503, "m", {}, None)
        self.assertEqual(quota_lib.reason_of(err), "HTTP 503")

    def test_reason_never_carries_text(self):
        sentinel = "SENTINEL-1a2b"
        for exc in (RuntimeError(sentinel), ValueError(f'x "{sentinel}"'), KeyError(sentinel)):
            self.assertNotIn(sentinel, quota_lib.reason_of(exc))

    def test_reason_token_quoting(self):
        self.assertEqual(quota_lib.reason_token("parse"), "parse")
        self.assertEqual(quota_lib.reason_token("HTTP 429"), '"HTTP 429"')
        self.assertEqual(quota_lib.reason_token(""), "error")
        self.assertNotIn("\n", quota_lib.reason_token("a\nb"))
        self.assertNotIn("\t", quota_lib.reason_token("a\tb"))
        self.assertEqual(quota_lib.reason_token('a"b'), '"a\\"b"')
        self.assertEqual(quota_lib.reason_token("a\\b"), '"a\\\\b"')


class CheckedEpochCase(unittest.TestCase):
    def test_passthrough(self):
        self.assertIsNone(quota_lib.checked_epoch(None))
        self.assertEqual(quota_lib.checked_epoch(1792322400), 1792322400)
        self.assertEqual(quota_lib.checked_epoch(1792322400.7), 1792322400)

    def test_unrepresentable_is_a_lane_failure(self):
        for value in (10 ** 18, -10 ** 18, 253402300800, "junk"):
            with self.subTest(value=value):
                with self.assertRaises(quota_lib.QuotaError):
                    quota_lib.checked_epoch(value)

    def test_iso_z_never_raises(self):
        self.assertEqual(quota_lib.iso_z(10 ** 18), "-")
        self.assertEqual(quota_lib.iso_z(253402300800), "-")


class ParseSectionsCase(unittest.TestCase):
    def test_default_and_filters(self):
        self.assertEqual(quota_lib.parse_sections(None), list(quota_lib.LANES))
        self.assertEqual(quota_lib.parse_sections("zai"), ["zai"])
        self.assertEqual(quota_lib.parse_sections("zai, ,zai"), ["zai", "zai"])
        self.assertEqual(quota_lib.parse_sections("codex"), ["codex"])

    def test_input_errors(self):
        for value in ("", ",", ",,", "zai,bogus"):
            with self.subTest(value=value):
                with self.assertRaises(ValueError):
                    quota_lib.parse_sections(value)


class DefaultFetchersCase(HomeCase):
    """The default wiring, exercised in-process (no provider call)."""

    def setUp(self):
        super().setUp()
        self.start(mock.patch.object(quota_lib, "claude_liveness", USABLE))
        for d in (".claude", ".claude-b"):
            os.makedirs(os.path.join(self.home, d))

    def patch_rows(self, fake):
        patcher = mock.patch.object(quota_lib, "claude_rows", fake)
        patcher.start()
        self.addCleanup(patcher.stop)

    def test_claude_accounts_listing(self):
        self.assertEqual(quota_lib.claude_accounts(), [("a", None), ("b", "~/.claude-b")])
        os.rmdir(os.path.join(self.home, ".claude"))
        self.assertEqual(quota_lib.claude_accounts(), [("b", "~/.claude-b")])

    def test_one_account_failure_is_isolated(self):
        calls = []

        def fake(config_dir=None):
            calls.append(config_dir)
            if config_dir:
                raise RuntimeError("HTTP 401")
            return [{"window": "5h", "pct": 19.0, "resets_epoch": NOW + 60}]
        self.patch_rows(fake)
        out = quota_lib.default_fetchers(clock=lambda: NOW)["claude"]()
        self.assertEqual(calls, [None, "~/.claude-b"])
        self.assertEqual(out[0][0], "a")
        self.assertEqual(out[1][0], "b")
        self.assertIsInstance(out[1][1], RuntimeError)
        self.assertEqual(out[0][2], NOW)

    def test_chatgpt_falls_back_to_rollout(self):
        patcher = mock.patch.object(quota_lib, "codex_usage_data",
                                    lambda **kw: (_ for _ in ()).throw(RuntimeError("down")))
        patcher.start()
        self.addCleanup(patcher.stop)
        patcher2 = mock.patch.object(quota_lib, "codex_rollout_machine",
                                     lambda: ([{"window": "5h", "pct": 1.0, "resets_epoch": None}], 300))
        patcher2.start()
        self.addCleanup(patcher2.stop)
        rows, source, read_at = quota_lib.default_fetchers(clock=lambda: NOW)["chatgpt"]()
        self.assertEqual(source, "rollout")
        self.assertEqual(read_at, 300)

    def test_chatgpt_api_stamps_the_clock(self):
        patcher = mock.patch.object(quota_lib, "codex_usage_data", lambda **kw: {"rate_limit": {}})
        patcher.start()
        self.addCleanup(patcher.stop)
        patcher2 = mock.patch.object(quota_lib, "codex_machine_rows",
                                     lambda data: [{"window": "5h", "pct": 1.0, "resets_epoch": None}])
        patcher2.start()
        self.addCleanup(patcher2.stop)
        rows, source, read_at = quota_lib.default_fetchers(clock=lambda: NOW)["chatgpt"]()
        self.assertEqual((source, read_at), ("api", NOW))

    def test_kenari_and_zai_wire_the_parsers(self):
        patcher = mock.patch.object(quota_lib, "fetch_kenari", lambda: {"plan": {"windows": {}}})
        patcher.start()
        self.addCleanup(patcher.stop)
        patcher2 = mock.patch.object(quota_lib, "fetch_zai", lambda: {"data": {"limits": []}})
        patcher2.start()
        self.addCleanup(patcher2.stop)
        fetchers = quota_lib.default_fetchers(clock=lambda: NOW)
        with self.assertRaises(quota_lib.QuotaError):
            fetchers["kenari"]()
        with self.assertRaises(quota_lib.QuotaError):
            fetchers["zai"]()


class HumanRenderCase(unittest.TestCase):
    def test_headings_are_the_frozen_strings(self):
        self.assertEqual(quota_lib.HUMAN_HEADINGS, {
            "claude": "== Claude (Max/Pro)", "chatgpt": "== ChatGPT (Codex)",
            "kenari": "== kenari (Studio)", "zai": "== Z.ai GLM Coding Plan"})

    def test_claude_rows(self):
        out = quota_lib._human_claude({"five_hour": {"utilization": 18.5, "resets_at": None},
                                       "seven_day": {"utilization": 41.0,
                                                     "resets_at": "2026-10-22T09:00:00Z"},
                                       "seven_day_opus": {"utilization": 3.0},
                                       "seven_day_sonnet": {"utilization": None},
                                       "extra": {"utilization": 5}})
        self.assertEqual(out, ["five_hour used=19% resets=-",
                               "seven_day used=41% resets=2026-10-22T09:00:00Z",
                               "seven_day_opus used=3% resets=-"])

    def test_claude_rejects_a_non_object(self):
        with self.assertRaises(quota_lib.QuotaError):
            quota_lib._human_claude([])

    def test_num_keeps_the_json_number(self):
        self.assertEqual(quota_lib._num(50), "50")
        self.assertEqual(quota_lib._num(50.0), "50.0")
        self.assertEqual(quota_lib._num(12.5), "12.5")
        with self.assertRaises(ValueError):
            quota_lib._num(float("nan"))

    def test_jq_round(self):
        self.assertEqual(quota_lib.jq_round(18.5), 19)
        self.assertEqual(quota_lib.jq_round(41.5), 42)
        self.assertEqual(quota_lib.jq_round(41.4), 41)
        self.assertEqual(quota_lib.jq_round(19.0), 19)
        self.assertEqual(quota_lib.jq_round(0.5), 1)
        self.assertEqual(quota_lib.jq_round(-0.5), -1)
        self.assertEqual(quota_lib.jq_round(-2.5), -3)

    def test_chatgpt_rows(self):
        out = quota_lib._human_chatgpt({"plan_type": "plus",
                                        "primary": {"used_percent": 12.5, "resets_at": 1790657849},
                                        "secondary": {"used_percent": 50, "resets_at": 1790657849}})
        self.assertEqual(out[0], "5h used=12.5% resets=2026-09-29T11:57")
        self.assertEqual(out[1], "week used=50% resets=2026-09-29T11:57 plan=plus")

    def test_chatgpt_rejects_a_bad_payload(self):
        with self.assertRaises(quota_lib.QuotaError):
            quota_lib._human_chatgpt([])
        with self.assertRaises(quota_lib.QuotaError):
            quota_lib._human_chatgpt({"primary": {"used_percent": 1.0, "resets_at": None}})
        with self.assertRaises(quota_lib.QuotaError):
            quota_lib._human_chatgpt({"primary": {"used_percent": 1.0, "resets_at": 10 ** 18}})

    def test_kenari_rows_keep_the_raw_text(self):
        rows = quota_lib.kenari_machine_rows(KENARI)
        self.assertEqual(quota_lib._human_kenari(rows), [
            "month used=Rp159802 remaining=Rp1040198 resets=2026-10-26T14:40:23Z",
            "week used=Rp0 remaining=Rp100 resets=null"])

    def test_zai_rows(self):
        rows = quota_lib.zai_machine_rows(ZAI)
        self.assertEqual(quota_lib._human_zai(rows), [
            "glm-coding-plan unit=3 used=100/1000 (10%) resets=-",
            "glm-coding-plan unit=6 used=500/2000 (25%) resets=-",
            "glm-coding-plan unit=9 used=5/50 (10%) resets=2026-10-18T11:20:00Z"])

    def test_human_lines_contain_a_render_failure(self):
        fetchers = {"claude": lambda: [], "chatgpt": lambda: [],
                    "kenari": lambda: (_ for _ in ()).throw(RuntimeError("boom")),
                    "zai": lambda: (_ for _ in ()).throw(RuntimeError("boom"))}
        got = quota_lib.human_lines(sections=["claude", "chatgpt", "kenari", "zai"], fetchers=fetchers)
        self.assertEqual(got, ["== Claude (Max/Pro)", "== ChatGPT (Codex)", "== kenari (Studio)",
                               "== Z.ai GLM Coding Plan", "Z.ai: quota unavailable"])

    def test_human_lines_render_error_is_contained(self):
        fetchers = {"kenari": lambda: [{"window": "1wk"}],
                    "zai": lambda: [{"window": "5h", "used": 1, "limit": 10, "resets_epoch": None,
                                     "level": "glm-coding-plan", "unit": 3, "percentage": 10}]}
        got = quota_lib.human_lines(sections=["kenari", "zai"], fetchers=fetchers)
        self.assertEqual(got[0], "== kenari (Studio)")  # the broken lane keeps its heading only
        self.assertIn("== Z.ai GLM Coding Plan", got)
        self.assertTrue(any(line.startswith("glm-") for line in got), got)

    def test_human_lines_defaults_to_every_section(self):
        fetchers = {lane: (lambda: []) for lane in quota_lib.HUMAN_HEADINGS}
        got = quota_lib.human_lines(fetchers=fetchers)
        self.assertEqual(got, list(quota_lib.HUMAN_HEADINGS.values()))

    def test_human_fetchers_wire_the_library(self):
        patcher = mock.patch.object(quota_lib, "claude_usage_data", lambda **kw: {"five_hour": {}})
        patcher.start()
        self.addCleanup(patcher.stop)
        patcher2 = mock.patch.object(quota_lib, "codex_rollout_raw", lambda: {"plan_type": "plus"})
        patcher2.start()
        self.addCleanup(patcher2.stop)
        fetchers = quota_lib.human_fetchers()
        self.assertEqual(fetchers["claude"](), {"five_hour": {}})
        self.assertEqual(fetchers["chatgpt"](), {"plan_type": "plus"})


class MainDispatchCase(HomeCase):
    def run_main(self, argv, env=None):
        old = {k: os.environ.get(k) for k in (env or {})}
        os.environ.update(env or {})
        try:
            out = io.StringIO()
            import contextlib
            with contextlib.redirect_stdout(out), contextlib.redirect_stderr(io.StringIO()):
                rc = quota_lib.main(argv)
            return rc, out.getvalue()
        finally:
            for k, v in old.items():
                if v is None:
                    os.environ.pop(k, None)
                else:
                    os.environ[k] = v

    def test_unknown_section_exits_two(self):
        rc, out = self.run_main(["--machine"], {"CAPACITY_SECTIONS": "zai,bogus"})
        self.assertEqual((rc, out), (2, ""))

    def test_human_mode_exits_zero_on_a_failed_lane(self):
        path = os.path.join(self.tmp, "zai.json")
        with open(path, "w") as f:
            json.dump({"code": 401}, f)
        rc, out = self.run_main(["--once"], {"CAPACITY_SECTIONS": "zai", "ZAI_QUOTA_JSON": path})
        self.assertEqual(rc, 0)
        self.assertEqual(out.splitlines(), ["== Z.ai GLM Coding Plan", "Z.ai: quota unavailable"])

    def test_machine_mode_exits_three_on_a_failed_lane(self):
        path = os.path.join(self.tmp, "zai.json")
        with open(path, "w") as f:
            json.dump({"code": 401}, f)
        rc, out = self.run_main(["--once", "--machine"],
                                {"CAPACITY_SECTIONS": "zai", "ZAI_QUOTA_JSON": path})
        self.assertEqual(rc, 3)
        self.assertIn("state=unknown", out)
        self.assertIn("reason=parse", out)

    def test_machine_mode_exits_zero_on_a_good_lane(self):
        path = os.path.join(self.tmp, "zai.json")
        with open(path, "w") as f:
            json.dump({"code": 200, "data": {"level": "glm-coding-plan", "limits": [
                {"unit": 3, "number": 5, "usage": 1000, "currentValue": 100, "percentage": 10,
                 "nextResetTime": None}]}}, f)
        rc, out = self.run_main(["--machine"], {"CAPACITY_SECTIONS": "zai", "ZAI_QUOTA_JSON": path})
        self.assertEqual(rc, 0, out)
        self.assertIn("state=ok", out)
        self.assertNotIn("state=unknown", out)


# --- load-bearing tests for the changed and new code (code review round 1 finding 7) ------------
# Each class below kills a survivor that the first mutation run reported against code this slice
# added or changed, so the mutation budget is met by behaviour rather than by argument.


class KeychainTokenCase(HomeCase):
    """`claude_oauth_token` is changed code: the keychain path and the new file fallback."""

    def run_security(self, stdout, returncode=0, seen=None):
        class Result:
            def __init__(self):
                self.returncode = returncode
                self.stdout = stdout

        def fake_run(argv, **kwargs):
            if seen is not None:
                seen.append((argv, kwargs))
            return Result()

        patcher = mock.patch.object(quota_lib.subprocess, "run", fake_run)
        patcher.start()
        self.addCleanup(patcher.stop)

    def write_file_token(self, token):
        self.write_credentials(os.path.join(self.home, ".claude"), token)

    def write_credentials(self, config_dir, token):
        os.makedirs(config_dir, exist_ok=True)
        with open(os.path.join(config_dir, ".credentials.json"), "w") as f:
            json.dump({"claudeAiOauth": {"accessToken": token}}, f)

    def test_keychain_token_wins_over_the_file(self):
        self.write_file_token("file-token")
        self.run_security(json.dumps({"claudeAiOauth": {"accessToken": "keychain-token"}}))
        self.assertEqual(quota_lib.claude_oauth_token(), "keychain-token")

    def test_security_argv_and_timeout_are_exact(self):
        seen = []
        self.run_security(json.dumps({"claudeAiOauth": {"accessToken": "t"}}), seen=seen)
        quota_lib.claude_oauth_token()
        argv, kwargs = seen[0]
        self.assertEqual(argv, ["security", "find-generic-password", "-s",
                                "Claude Code-credentials", "-w"])
        self.assertEqual(kwargs, {"capture_output": True, "text": True, "timeout": 5})

    def test_security_timeout_is_forwarded(self):
        seen = []
        self.run_security(json.dumps({"claudeAiOauth": {"accessToken": "t"}}), seen=seen)
        quota_lib.claude_oauth_token(timeout=9)
        self.assertEqual(seen[0][1]["timeout"], 9)

    def test_second_profile_service_name(self):
        seen = []
        self.run_security(json.dumps({"claudeAiOauth": {"accessToken": "t"}}), seen=seen)
        quota_lib.claude_oauth_token("~/.claude-b")
        self.assertEqual(seen[0][0][3], quota_lib.claude_keychain_service("~/.claude-b"))
        self.assertTrue(seen[0][0][3].startswith("Claude Code-credentials-"))

    def test_nonzero_returncode_falls_back_to_the_file(self):
        self.write_file_token("file-token")
        self.run_security(json.dumps({"claudeAiOauth": {"accessToken": "keychain-token"}}),
                          returncode=44)
        self.assertEqual(quota_lib.claude_oauth_token(), "file-token")

    def test_unparsable_keychain_output_falls_back_to_the_file(self):
        self.write_file_token("file-token")
        self.run_security("not json")
        self.assertEqual(quota_lib.claude_oauth_token(), "file-token")

    def test_keychain_payload_without_a_token_falls_back(self):
        self.write_file_token("file-token")
        self.run_security(json.dumps({"claudeAiOauth": {}}))
        self.assertEqual(quota_lib.claude_oauth_token(), "file-token")

    def test_keychain_payload_shape_is_exact(self):
        """`claudeAiOauth.accessToken` -- a renamed key must not yield a token."""
        self.write_file_token("file-token")
        for payload in ({"claudeAiOauth": {"access_token": "keychain-token"}},
                        {"claudeAIOauth": {"accessToken": "keychain-token"}},
                        {"claudeAiOauth": {"AccessToken": "keychain-token"}}):
            with self.subTest(payload=payload):
                self.run_security(json.dumps(payload))
                self.assertEqual(quota_lib.claude_oauth_token(), "file-token")

    def test_empty_stdout_falls_back(self):
        self.write_file_token("file-token")
        self.run_security("   ")
        self.assertEqual(quota_lib.claude_oauth_token(), "file-token")

    def test_credentials_file_name_is_exact(self):
        """The fallback file is literally `<config_dir>/.credentials.json`."""
        opened = []
        real_open = open

        def fake_open(path, *a, **kw):
            opened.append(str(path))
            if str(path).endswith(".credentials.json"):
                import io as _io
                return _io.StringIO(json.dumps({"claudeAiOauth": {"accessToken": "file-token"}}))
            raise FileNotFoundError(path)

        self.run_security("")
        patcher = mock.patch("builtins.open", fake_open)
        patcher.start()
        try:
            token = quota_lib.claude_oauth_token()
        finally:
            patcher.stop()
        self.assertEqual(token, "file-token")
        self.assertEqual(opened, [os.path.join(self.home, ".claude", ".credentials.json")])

    def test_default_config_dir_is_dot_claude(self):
        self.assertEqual(quota_lib._claude_config_dir(None), os.path.expanduser("~/.claude"))
        self.assertEqual(quota_lib._claude_config_dir("~/.claude-b"),
                         os.path.expanduser("~/.claude-b"))


class CredentialsFallbackCorruptFileCase(HomeCase):
    """Code review round 1 finding 7 (manual mutant 2): the fallback swallows a corrupt file.

    `json.load` raises `ValueError` on malformed content; the handler must cover it, or a broken
    credentials file turns a lane failure into an unhandled exception.
    """

    def run_security_failing(self):
        class Result:
            returncode = 127
            stdout = ""

        patcher = mock.patch.object(quota_lib.subprocess, "run", lambda *a, **k: Result())
        patcher.start()
        self.addCleanup(patcher.stop)

    def setUp(self):
        super().setUp()
        # R18: the lane must reach `claude_rows`, not a liveness profile read.
        self.start(mock.patch.object(quota_lib, "claude_liveness", USABLE))

    def write_raw(self, text):
        config = os.path.join(self.home, ".claude")
        os.makedirs(config, exist_ok=True)
        path = os.path.join(config, ".credentials.json")
        with open(path, "w") as f:
            f.write(text)
        return path

    def test_corrupt_credentials_file_returns_none(self):
        self.run_security_failing()
        self.write_raw("{not json")
        self.assertIsNone(quota_lib.claude_oauth_token())

    def test_empty_credentials_file_returns_none(self):
        self.run_security_failing()
        self.write_raw("")
        self.assertIsNone(quota_lib.claude_oauth_token())

    def test_credentials_file_without_a_token_returns_none(self):
        self.run_security_failing()
        self.write_raw(json.dumps({"claudeAiOauth": {}}))
        self.assertIsNone(quota_lib.claude_oauth_token())

    def test_missing_credentials_file_returns_none(self):
        self.run_security_failing()
        self.assertIsNone(quota_lib.claude_oauth_token())

    def test_a_lane_never_raises_on_a_corrupt_credentials_file(self):
        self.run_security_failing()
        self.write_raw("{not json")
        os.makedirs(os.path.join(self.home, ".claude"), exist_ok=True)
        rows = quota_lib.machine_lines(sections=["claude"], now=NOW)
        self.assertEqual([state for _, state in rows], ["unknown"])
        self.assertIn("account=a", rows[0][0])


class AccountPredicatePathCase(HomeCase):
    """The predicates test the literal `.claude`/`.claude-b` names, not a case variant."""

    def test_literal_names(self):
        seen = []

        def fake_isdir(path):
            seen.append(path)
            return True

        patcher = mock.patch.object(quota_lib.os.path, "isdir", fake_isdir)
        patcher.start()
        try:
            self.assertTrue(quota_lib.claude_account_a(self.home))
            self.assertTrue(quota_lib.claude_account_b(self.home))
        finally:
            patcher.stop()
        self.assertEqual(seen, [os.path.join(self.home, ".claude"),
                                os.path.join(self.home, ".claude-b")])


class EpochOfCase(unittest.TestCase):
    def test_numbers_and_datetimes(self):
        self.assertIsNone(quota_lib._epoch_of(None))
        self.assertEqual(quota_lib._epoch_of(300), 300)
        self.assertEqual(quota_lib._epoch_of(300.7), 300)
        self.assertEqual(quota_lib._epoch_of(dt.datetime.fromtimestamp(300)), 300)


class MachineStateBoundaryCase(unittest.TestCase):
    def test_reset_equal_to_now_is_expired(self):
        self.assertEqual(quota_lib.machine_state("api", NOW, NOW), "expired")
        self.assertEqual(quota_lib.machine_state("rollout", NOW, NOW), "expired")


class LaneLineValuesCase(unittest.TestCase):
    """Every lane line carries that row's own resets and the lane's own read_at."""

    def test_resets_and_read_at_are_the_row_values(self):
        rows = quota_lib.machine_lines(sections=None, now=NOW, fetchers=machine_fetchers())
        for line, _ in rows:
            self.assertIn("resets=2026-10-18T11:30:00Z", line)
            self.assertIn("read_at=2026-10-18T11:20:00Z", line)
        kenari = [line for line, _ in rows if line.startswith("lane=kenari")][0]
        self.assertIn("remaining_rp=297072", kenari)
        zai = [line for line, _ in rows if line.startswith("lane=zai")][0]
        self.assertIn("used=100 limit=1000", zai)

    def test_a_row_without_a_reset_prints_a_dash(self):
        rows = quota_lib.machine_lines(sections=["zai"], now=NOW, fetchers=machine_fetchers(
            zai=lambda: [{"window": "5h", "used": 1, "limit": 10, "resets_epoch": None,
                          "level": "x", "unit": 3, "percentage": 10}]))
        self.assertIn("resets=-", rows[0][0])

    def test_failed_line_shape_per_lane(self):
        def boom():
            raise RuntimeError("HTTP 429")

        expected = {
            "claude": "lane=claude account=- window=5h used_pct=- resets=-",
            "chatgpt": "lane=chatgpt account=- window=5h used_pct=- resets=-",
            "kenari": "lane=kenari account=- window=5h used_pct=- remaining_rp=- resets=-",
            "zai": "lane=zai account=- window=5h used=- limit=- resets=-",
        }
        for lane, prefix in expected.items():
            line, state = quota_lib.machine_lines(sections=[lane], now=NOW,
                                                  fetchers={lane: boom})[0]
            self.assertEqual(state, "unknown")
            self.assertTrue(line.startswith(prefix + " read_at=- source=- state=unknown reason="),
                            line)

    def test_a_failed_lane_does_not_stop_the_next_one(self):
        def boom():
            raise RuntimeError("HTTP 429")

        rows = quota_lib.machine_lines(sections=["kenari", "zai"], now=NOW,
                                       fetchers=machine_fetchers(kenari=boom))
        self.assertEqual([state for _, state in rows], ["unknown", "ok"])
        self.assertTrue(rows[1][0].startswith("lane=zai "))

    def test_unknown_section_name_is_its_own_lane(self):
        rows = quota_lib.machine_lines(sections=["bogus"], now=NOW, fetchers={})
        self.assertTrue(rows[0][0].startswith("lane=bogus "), rows[0][0])
        self.assertEqual(rows[0][1], "unknown")

    def test_default_fetchers_receive_the_clock(self):
        """The clock machine_lines uses is handed to default_fetchers, not just to the renderer."""
        seen = []

        def fake_default(clock=None):
            seen.append(clock)
            return {"claude": lambda: []}

        patcher = mock.patch.object(quota_lib, "default_fetchers", fake_default)
        patcher.start()
        self.addCleanup(patcher.stop)
        tick = lambda: NOW + 42
        quota_lib.machine_lines(sections=["claude"], clock=tick)
        self.assertEqual(seen, [tick])


class QuotaErrorMessageCase(unittest.TestCase):
    def test_message_survives_construction(self):
        self.assertEqual(str(quota_lib.QuotaError("a message")), "a message")

    def test_reason_is_validated(self):
        self.assertEqual(quota_lib.QuotaError("x").reason, "parse")
        self.assertEqual(quota_lib.QuotaError("x", reason="no-key").reason, "no-key")
        self.assertEqual(quota_lib.QuotaError("x", reason="nonsense").reason, "error")


class RateLimitedCase(unittest.TestCase):
    def test_default_and_valid_values(self):
        self.assertEqual(quota_lib.RateLimited("x").retry_after, 180.0)
        self.assertEqual(quota_lib.RateLimited("x", 0.5).retry_after, 0.5)
        self.assertEqual(quota_lib.RateLimited("x", "7").retry_after, 7.0)
        self.assertEqual(quota_lib.RateLimited("x", 1).retry_after, 1.0)

    def test_invalid_values_fall_back_to_180(self):
        for value in (None, "junk", 0, -3, float("nan"), float("inf")):
            with self.subTest(value=value):
                self.assertEqual(quota_lib.RateLimited("x", value).retry_after, 180.0)


class CheckedEpochMessageCase(unittest.TestCase):
    def test_message_exact(self):
        with self.assertRaises(quota_lib.QuotaError) as ctx:
            quota_lib.checked_epoch(10 ** 18)
        self.assertEqual(str(ctx.exception), "timestamp is not representable")


class ZaiIntCase(unittest.TestCase):
    def test_missing_and_boolean_values(self):
        with self.assertRaises(quota_lib.QuotaError) as ctx:
            quota_lib._zai_int(None)
        self.assertEqual(str(ctx.exception), "zai window measurement is missing")
        with self.assertRaises(quota_lib.QuotaError):
            quota_lib._zai_int(True)

    def test_non_numeric_value(self):
        with self.assertRaises(quota_lib.QuotaError) as ctx:
            quota_lib._zai_int("junk")
        self.assertEqual(str(ctx.exception), "zai window measurement is not a finite number")

    def test_valid_values(self):
        self.assertEqual(quota_lib._zai_int(100), 100)
        self.assertEqual(quota_lib._zai_int(100.9), 100)
        self.assertEqual(quota_lib._zai_int("100"), 100)


class ParserMessageCase(unittest.TestCase):
    def test_zai_messages(self):
        cases = [([], "zai quota response is not an object"),
                 ({}, "no zai quota limits in response"),
                 ({"code": 401}, "no zai quota limits in response"),
                 ({"data": {"limits": []}}, "no zai quota limits in response"),
                 ({"data": {"limits": ["x"]}}, "zai quota limit is not an object")]
        for payload, message in cases:
            with self.subTest(payload=payload):
                with self.assertRaises(quota_lib.QuotaError) as ctx:
                    quota_lib.zai_machine_rows(payload)
                self.assertEqual(str(ctx.exception), message)

    def test_kenari_messages(self):
        cases = [([], "kenari quota response is not an object"),
                 ({}, "no kenari quota windows in response"),
                 ({"plan": {"windows": {}}}, "no kenari quota windows in response"),
                 ({"plan": {"windows": {"week": "x"}}}, "kenari quota window is not an object")]
        for payload, message in cases:
            with self.subTest(payload=payload):
                with self.assertRaises(quota_lib.QuotaError) as ctx:
                    quota_lib.kenari_machine_rows(payload)
                self.assertEqual(str(ctx.exception), message)

    def test_kenari_non_dict_plan_is_a_parse_failure(self):
        for payload in ({"plan": "bogus"}, {"plan": ["x"]}):
            with self.subTest(payload=payload):
                with self.assertRaises(quota_lib.QuotaError):
                    quota_lib.kenari_machine_rows(payload)

    def test_human_renderer_messages(self):
        with self.assertRaises(quota_lib.QuotaError) as ctx:
            quota_lib._human_claude([])
        self.assertEqual(str(ctx.exception), "claude usage payload is not an object")
        with self.assertRaises(quota_lib.QuotaError) as ctx:
            quota_lib._human_chatgpt([])
        self.assertEqual(str(ctx.exception), "codex rollout payload is not an object")
        with self.assertRaises(quota_lib.QuotaError) as ctx:
            quota_lib._human_chatgpt({"primary": {"used_percent": 1.0, "resets_at": None}})
        self.assertEqual(str(ctx.exception), "codex rollout window has no reset")

    def test_parse_sections_messages(self):
        with self.assertRaises(ValueError) as ctx:
            quota_lib.parse_sections(",")
        self.assertEqual(str(ctx.exception), "capacity: CAPACITY_SECTIONS selects no section")
        with self.assertRaises(ValueError) as ctx:
            quota_lib.parse_sections("zai,bogus")
        self.assertEqual(str(ctx.exception), "capacity: unknown section: bogus")

    def test_codex_string_reset_is_missing_not_a_failure(self):
        rows = quota_lib.codex_machine_rows({"rate_limit": {"primary_window": {
            "used_percent": 8, "limit_window_seconds": 18000, "reset_at": "junk"}}})
        self.assertIsNone(rows[0]["resets_epoch"])


class HumanRendererShapeCase(unittest.TestCase):
    def test_every_window_key_is_rendered(self):
        data = {"five_hour": {"utilization": 1.0, "resets_at": None},
                "seven_day": {"utilization": 2.0, "resets_at": None},
                "seven_day_opus": {"utilization": 3.0, "resets_at": None},
                "seven_day_sonnet": {"utilization": 4.0, "resets_at": None}}
        self.assertEqual(quota_lib._human_claude(data), [
            "five_hour used=1% resets=-", "seven_day used=2% resets=-",
            "seven_day_opus used=3% resets=-", "seven_day_sonnet used=4% resets=-"])

    def test_an_invalid_window_does_not_stop_later_windows(self):
        data = {"five_hour": {"resets_at": None},
                "seven_day": {"utilization": 41.0, "resets_at": None}}
        self.assertEqual(quota_lib._human_claude(data), ["seven_day used=41% resets=-"])

    def test_chatgpt_primary_only(self):
        out = quota_lib._human_chatgpt({"plan_type": "plus",
                                        "primary": {"used_percent": 12.5, "resets_at": 1790657849}})
        self.assertEqual(out, ["5h used=12.5% resets=2026-09-29T11:57 plan=plus"])

    def test_chatgpt_secondary_only_keeps_its_own_label(self):
        out = quota_lib._human_chatgpt({"plan_type": "plus",
                                        "secondary": {"used_percent": 50, "resets_at": 1790657849}})
        self.assertEqual(out, ["week used=50% resets=2026-09-29T11:57 plan=plus"])


class HumanLinesDispatchCase(unittest.TestCase):
    def test_each_section_renders_its_own_row(self):
        fetchers = {
            "claude": lambda: {"five_hour": {"utilization": 1.0, "resets_at": None}},
            "chatgpt": lambda: {"primary": {"used_percent": 2.0, "resets_at": 1790657849}},
            "kenari": lambda: [{"window": "1wk", "pct": 1.0, "remaining_rp": 1, "resets_epoch": None,
                                "key": "week", "used_rp": 1, "resets_raw": None}],
            "zai": lambda: [{"window": "5h", "used": 1, "limit": 10, "resets_epoch": None,
                             "level": "glm-coding-plan", "unit": 3, "percentage": 10}],
        }
        got = quota_lib.human_lines(fetchers=fetchers)
        self.assertIn("five_hour used=1% resets=-", got)
        self.assertIn("5h used=2.0% resets=2026-09-29T11:57 plan=None", got)
        self.assertIn("week used=Rp1 remaining=Rp1 resets=null", got)
        self.assertIn("glm-coding-plan unit=3 used=1/10 (10%) resets=-", got)

    def test_human_fetcher_keys_are_exactly_the_lanes(self):
        self.assertEqual(set(quota_lib.human_fetchers()),
                         {"claude", "chatgpt", "kenari", "zai"})

    def test_human_fetchers_parse_through_the_library(self):
        patcher = mock.patch.object(quota_lib, "fetch_kenari", lambda: KENARI)
        patcher.start()
        self.addCleanup(patcher.stop)
        patcher = mock.patch.object(quota_lib, "fetch_zai", lambda: ZAI)
        patcher.start()
        self.addCleanup(patcher.stop)
        fetchers = quota_lib.human_fetchers()
        self.assertEqual([r["window"] for r in fetchers["kenari"]()], ["1mo", "1wk"])
        self.assertEqual([r["window"] for r in fetchers["zai"]()], ["5h", "1wk", "u9x1"])


class MainArgvCase(HomeCase):
    def run_main(self, argv="<default>", env=None):
        old = {k: os.environ.get(k) for k in (env or {})}
        os.environ.update(env or {})
        old_argv = list(__import__("sys").argv)
        import contextlib
        out, err = io.StringIO(), io.StringIO()
        try:
            if argv == "<default>":
                __import__("sys").argv = ["quota_lib.py", "--machine"]
                with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
                    rc = quota_lib.main()
            else:
                with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
                    rc = quota_lib.main(argv)
            return rc, out.getvalue(), err.getvalue()
        finally:
            __import__("sys").argv = old_argv
            for k, v in old.items():
                if v is None:
                    os.environ.pop(k, None)
                else:
                    os.environ[k] = v

    def test_argv_defaults_to_sys_argv_after_the_script_name(self):
        path = os.path.join(self.tmp, "zai.json")
        with open(path, "w") as f:
            json.dump({"code": 200, "data": {"level": "glm-coding-plan", "limits": [
                {"unit": 3, "number": 5, "usage": 1000, "currentValue": 100, "percentage": 10,
                 "nextResetTime": None}]}}, f)
        rc, out, _ = self.run_main(env={"CAPACITY_SECTIONS": "zai", "ZAI_QUOTA_JSON": path})
        self.assertEqual(rc, 0, out)
        self.assertIn("lane=zai", out)  # `--machine` from sys.argv[1:] was honoured

    def test_human_mode_is_the_default_without_the_flag(self):
        path = os.path.join(self.tmp, "zai.json")
        with open(path, "w") as f:
            json.dump({"code": 200, "data": {"level": "glm-coding-plan", "limits": [
                {"unit": 3, "number": 5, "usage": 1000, "currentValue": 100, "percentage": 10,
                 "nextResetTime": None}]}}, f)
        rc, out, _ = self.run_main(["--once"], env={"CAPACITY_SECTIONS": "zai",
                                                   "ZAI_QUOTA_JSON": path})
        self.assertEqual(rc, 0)
        self.assertIn("== Z.ai GLM Coding Plan", out)

    def test_input_error_message_reaches_stderr(self):
        rc, out, err = self.run_main(["--machine"], env={"CAPACITY_SECTIONS": "zai,bogus"})
        self.assertEqual(rc, 2)
        self.assertEqual(out, "")
        self.assertEqual(err.strip(), "capacity: unknown section: bogus")

    def test_empty_section_message_reaches_stderr(self):
        rc, _, err = self.run_main(["--machine"], env={"CAPACITY_SECTIONS": ","})
        self.assertEqual(rc, 2)
        self.assertEqual(err.strip(), "capacity: CAPACITY_SECTIONS selects no section")


class DefaultFetcherParsersCase(HomeCase):
    """`default_fetchers()` calls the real parsers, not a stand-in."""

    def setUp(self):
        super().setUp()
        self.start(mock.patch.object(quota_lib, "claude_liveness", USABLE))

    def test_chatgpt_uses_codex_machine_rows(self):
        patcher = mock.patch.object(quota_lib, "codex_usage_data", lambda **kw: WHAM)
        patcher.start()
        self.addCleanup(patcher.stop)
        rows, source, read_at = quota_lib.default_fetchers(clock=lambda: NOW)["chatgpt"]()
        self.assertEqual([r["window"] for r in rows], ["5h", "1wk"])
        self.assertEqual((source, read_at), ("api", NOW))

    def test_kenari_and_zai_use_their_parsers(self):
        patcher = mock.patch.object(quota_lib, "fetch_kenari", lambda: KENARI)
        patcher.start()
        self.addCleanup(patcher.stop)
        patcher = mock.patch.object(quota_lib, "fetch_zai", lambda: ZAI)
        patcher.start()
        self.addCleanup(patcher.stop)
        fetchers = quota_lib.default_fetchers(clock=lambda: NOW)
        self.assertEqual([r["window"] for r in fetchers["kenari"]()], ["1mo", "1wk"])
        self.assertEqual([r["window"] for r in fetchers["zai"]()], ["5h", "1wk", "u9x1"])


class LaneStateAndFailureIdentityCase(unittest.TestCase):
    """Each lane line's state comes from that row's own reset, and a render failure keeps its name."""

    def test_each_lane_reports_expired_from_its_own_reset(self):
        rows = quota_lib.machine_lines(sections=None, now=NOW, fetchers=machine_fetchers(
            claude=lambda: [("a", [{"window": "5h", "pct": 1.0, "resets_epoch": NOW - 1}])],
            chatgpt=lambda: ([{"window": "5h", "pct": 1.0, "resets_epoch": NOW - 1}], "api", NOW),
            kenari=lambda: [{"window": "1wk", "pct": 1.0, "remaining_rp": 1, "resets_epoch": NOW - 1,
                             "key": "week", "used_rp": 1, "resets_raw": None}],
            zai=lambda: [{"window": "5h", "used": 1, "limit": 10, "resets_epoch": NOW - 1,
                          "level": "x", "unit": 3, "percentage": 10}]))
        self.assertEqual([state for _, state in rows], ["expired"] * 4)

    def test_each_lane_reports_ok_from_its_own_reset(self):
        rows = quota_lib.machine_lines(sections=None, now=NOW, fetchers=machine_fetchers())
        self.assertEqual([state for _, state in rows], ["ok"] * 4)

    def test_a_render_failure_keeps_the_lane_name(self):
        bad_kenari = [{"window": "1wk", "pct": "junk", "remaining_rp": 1, "resets_epoch": None,
                       "key": "week", "used_rp": 1, "resets_raw": None}]
        bad_zai = [{"window": "5h", "limit": 10, "resets_epoch": None,
                    "level": "x", "unit": 3, "percentage": 10}]  # no `used`: the renderer raises
        bad_chatgpt = ([{"window": "5h", "pct": "junk", "resets_epoch": None}], "api", NOW)
        for lane, value in (("kenari", bad_kenari), ("zai", bad_zai), ("chatgpt", bad_chatgpt)):
            with self.subTest(lane=lane):
                rows = quota_lib.machine_lines(sections=[lane], now=NOW,
                                               fetchers={lane: lambda v=value: v})
                self.assertEqual([s for _, s in rows], ["unknown"])
                self.assertTrue(rows[0][0].startswith(f"lane={lane} "), rows[0][0])
                self.assertIn("state=unknown reason=", rows[0][0])

    def test_a_claude_render_failure_keeps_the_account(self):
        bad = [{"window": "5h", "pct": "junk", "resets_epoch": None}]
        rows = quota_lib.machine_lines(sections=["claude"], now=NOW,
                                       fetchers={"claude": lambda: [("b", bad)]})
        self.assertTrue(rows[0][0].startswith("lane=claude account=b "), rows[0][0])
        self.assertIn("state=unknown reason=", rows[0][0])

    def test_an_account_fetch_failure_keeps_its_reason(self):
        rows = quota_lib.machine_lines(sections=["claude"], now=NOW,
                                       fetchers={"claude": lambda: [("a", RuntimeError("HTTP 401"))]})
        self.assertIn("lane=claude account=a ", rows[0][0])
        self.assertIn('reason="HTTP 401"', rows[0][0])

    def test_one_failed_account_does_not_stop_the_next(self):
        good = [{"window": "5h", "pct": 19.0, "resets_epoch": None}]
        rows = quota_lib.machine_lines(sections=["claude"], now=NOW,
                                       fetchers={"claude": lambda: [("a", RuntimeError("HTTP 401")),
                                                                    ("b", good)]})
        self.assertEqual([line.split()[1] for line, _ in rows], ["account=a", "account=b"])
        self.assertEqual([state for _, state in rows], ["unknown", "ok"])

    def test_a_per_account_read_at_is_honoured(self):
        """A fetcher that stamps `(account, rows, read_at)` keeps its own completion time."""
        good = [{"window": "5h", "pct": 19.0, "resets_epoch": None}]
        rows = quota_lib.machine_lines(sections=["claude"], clock=lambda: NOW,
                                       fetchers={"claude": lambda: [("a", good, NOW + 5)]})
        self.assertIn("read_at=2026-10-18T11:20:05Z", rows[0][0])

    def test_a_two_element_account_item_uses_the_lane_clock(self):
        good = [{"window": "5h", "pct": 19.0, "resets_epoch": None}]
        rows = quota_lib.machine_lines(sections=["claude"], clock=lambda: NOW,
                                       fetchers={"claude": lambda: [("a", good)]})
        self.assertIn("read_at=2026-10-18T11:20:00Z", rows[0][0])

    def test_a_per_account_read_at_of_none_falls_back_to_the_lane_clock(self):
        good = [{"window": "5h", "pct": 19.0, "resets_epoch": None}]
        rows = quota_lib.machine_lines(sections=["claude"], clock=lambda: NOW,
                                       fetchers={"claude": lambda: [("a", good, None)]})
        self.assertIn("read_at=2026-10-18T11:20:00Z", rows[0][0])


class ReasonTokenExactCase(unittest.TestCase):
    def test_safe_characters_are_not_quoted(self):
        for raw in ("parse", "no-key", "a.b", "a/b", "a+b", "a:b", "a_b"):
            with self.subTest(raw=raw):
                self.assertEqual(quota_lib.reason_token(raw), raw)

    def test_escaping_is_exact(self):
        self.assertEqual(quota_lib.reason_token("a\nb"), '"a\\nb"')
        self.assertEqual(quota_lib.reason_token("a\rb"), '"a\\rb"')
        self.assertEqual(quota_lib.reason_token("a\tb"), '"a\\tb"')
        self.assertEqual(quota_lib.reason_token("a\\b"), '"a\\\\b"')
        self.assertEqual(quota_lib.reason_token('a"b'), '"a\\"b"')


class ReasonTimeoutNameCase(unittest.TestCase):
    def test_a_class_named_timeout_is_a_timeout(self):
        class GatewayTimeout(Exception):
            pass
        self.assertEqual(quota_lib.reason_of(GatewayTimeout("x")), "timeout")


class HumanLinesUnknownSectionCase(unittest.TestCase):
    def test_an_unknown_section_is_rejected_before_render(self):
        """`parse_sections` is the gate: human_lines is only reached with a known section."""
        with self.assertRaises(ValueError):
            quota_lib.parse_sections("bogus")
        with self.assertRaises(KeyError):
            quota_lib.human_lines(sections=["bogus"], fetchers={})


class KeychainServiceNameCase(unittest.TestCase):
    """The moved helper's service name: `Claude Code-credentials` and sha256(dir)[:8]."""

    def test_default_service(self):
        self.assertEqual(quota_lib.claude_keychain_service(None), "Claude Code-credentials")

    def test_second_profile_suffix_is_the_first_eight_hex_digits(self):
        want = "Claude Code-credentials-" + hashlib.sha256(
            os.path.abspath(os.path.expanduser("~/.claude-b")).encode()).hexdigest()[:8]
        self.assertEqual(quota_lib.claude_keychain_service("~/.claude-b"), want)
        self.assertEqual(len(quota_lib.claude_keychain_service("~/.claude-b").rsplit("-", 1)[1]), 8)


class ReasonAttributeCase(unittest.TestCase):
    def test_a_reason_attribute_in_the_http_shape_is_kept(self):
        exc = RuntimeError("something else entirely")
        exc.reason = "HTTP 429"
        self.assertEqual(quota_lib.reason_of(exc), "HTTP 429")

    def test_a_reason_attribute_outside_the_vocabulary_is_not_printed(self):
        exc = RuntimeError("x")
        exc.reason = "HTTP 429 trailing words"
        self.assertEqual(quota_lib.reason_of(exc), "error")


class FailedLaneReasonCase(unittest.TestCase):
    def test_the_failure_reason_is_the_exception_token(self):
        def boom():
            raise RuntimeError("HTTP 429")

        for lane in ("claude", "chatgpt", "kenari", "zai"):
            with self.subTest(lane=lane):
                line, _ = quota_lib.machine_lines(sections=[lane], now=NOW,
                                                  fetchers={lane: boom})[0]
                self.assertIn('reason="HTTP 429"', line)


class HumanLinesCodexAliasCase(unittest.TestCase):
    def test_the_codex_section_prints_the_chatgpt_heading(self):
        got = quota_lib.human_lines(sections=["codex"],
                                    fetchers={"chatgpt": lambda: {"primary": {
                                        "used_percent": 1.0, "resets_at": 1790657849}}})
        self.assertEqual(got[0], "== ChatGPT (Codex)")
        self.assertTrue(got[1].startswith("5h used="), got)

    def test_a_bare_section_name_uses_the_fallback_key(self):
        """A section name that is also a lane name must not need a mapping entry."""
        got = quota_lib.human_lines(sections=["zai"], fetchers={"zai": lambda: []})
        self.assertEqual(got, ["== Z.ai GLM Coding Plan"])


class RenderFailureReasonCase(unittest.TestCase):
    """A render failure keeps the exception's vocabulary token, not a blanket `error`."""

    def test_each_lane_render_failure_keeps_its_reason_token(self):
        bad_kenari = [{"window": "1wk", "pct": "junk", "remaining_rp": 1, "resets_epoch": None,
                       "key": "week", "used_rp": 1, "resets_raw": None}]
        bad_zai = [{"window": "5h", "limit": 10, "resets_epoch": None,
                    "level": "x", "unit": 3, "percentage": 10}]
        bad_chatgpt = ([{"window": "5h", "pct": "junk", "resets_epoch": None}], "api", NOW)
        bad_claude = [("a", [{"window": "5h", "pct": "junk", "resets_epoch": None}])]
        for lane, value in (("kenari", bad_kenari), ("zai", bad_zai),
                            ("chatgpt", bad_chatgpt), ("claude", bad_claude)):
            with self.subTest(lane=lane):
                line, state = quota_lib.machine_lines(sections=[lane], now=NOW,
                                                      fetchers={lane: lambda v=value: v})[0]
                self.assertEqual(state, "unknown")
                self.assertIn("reason=parse", line)


class RequiredMachineMeasurementCase(unittest.TestCase):
    """I1: a present Kenari window is measurable or the whole lane is unknown."""

    def test_kenari_requires_both_finite_non_boolean_measurements(self):
        for field, value in (("used_rp", None), ("remaining_rp", None),
                             ("used_rp", True), ("remaining_rp", True),
                             ("used_rp", "x"), ("remaining_rp", "x"),
                             ("used_rp", float("nan")), ("remaining_rp", float("nan"))):
            with self.subTest(field=field, value=repr(value)):
                window = {"used_rp": 0, "remaining_rp": 10}
                window[field] = value
                with self.assertRaises(quota_lib.QuotaError):
                    quota_lib.kenari_machine_rows({"plan": {"windows": {"week": window}}})

    def test_kenari_zero_is_measured_but_zero_denominator_is_not(self):
        rows = quota_lib.kenari_machine_rows({"plan": {"windows": {
            "week": {"used_rp": 0, "remaining_rp": 10}}}})
        self.assertEqual(rows[0]["pct"], 0.0)
        with self.assertRaises(quota_lib.QuotaError):
            quota_lib.kenari_machine_rows({"plan": {"windows": {
                "week": {"used_rp": 0, "remaining_rp": 0}}}})

    # --- karakterisasi survivor (machine-survivor-dispositions Cluster C) ------------------------

    def test_kenari_missing_measurement_messages_exact(self):
        for window, message in (({"used_rp": None, "remaining_rp": 10},
                                 "kenari used_rp is missing"),
                                ({"used_rp": 10, "remaining_rp": None},
                                 "kenari remaining_rp is missing")):
            with self.subTest(message=message):
                with self.assertRaises(quota_lib.QuotaError) as ctx:
                    quota_lib.kenari_machine_rows({"plan": {"windows": {"week": window}}})
                self.assertEqual(repr(ctx.exception), f"QuotaError({message!r})",
                                 msg=unittest.util.safe_repr(ctx.exception))


    def test_kenari_zero_denominator_message_exact(self):
        with self.assertRaises(quota_lib.QuotaError) as ctx:
            quota_lib.kenari_machine_rows({"plan": {"windows": {
                "week": {"used_rp": 0, "remaining_rp": 0}}}})
        self.assertEqual(str(ctx.exception), "kenari quota window has zero denominator")



class ClaudePlanFromProfileCase(unittest.TestCase):
    """Live plan label from `GET /api/oauth/profile` (the CLI's own endpoint).

    The profile is the fresh source: `~/.claude.json` is only rewritten when Claude Code
    starts, so after a plan upgrade it goes stale. Mapping: the rate-limit tier names the
    plan; the has_claude_* flags and organization type are fallbacks.
    """

    def test_max_5x_rate_limit_tier_names_the_plan(self):
        profile = {"account": {"has_claude_max": True, "has_claude_pro": False},
                   "organization": {"organization_type": "claude_max",
                                    "rate_limit_tier": "default_claude_max_5x"}}
        self.assertEqual(quota_lib.claude_plan_from_profile(profile), "Max 5x")

    def test_pro_account_names_pro(self):
        profile = {"account": {"has_claude_max": False, "has_claude_pro": True},
                   "organization": {"organization_type": "claude_pro",
                                    "rate_limit_tier": "default_claude_pro"}}
        self.assertEqual(quota_lib.claude_plan_from_profile(profile), "Pro")

    def test_team_tier_names_the_tier(self):
        profile = {"account": {"has_claude_max": False, "has_claude_pro": False},
                   "organization": {"organization_type": "claude_team",
                                    "rate_limit_tier": "default_raven"}}
        self.assertEqual(quota_lib.claude_plan_from_profile(profile), "Raven")

    def test_team_seat_tier_names_the_seat_before_the_plan(self):
        """Measured 2026-11-04 on account b: a Team Premium seat metered as Max 5x."""
        profile = {"account": {"has_claude_max": False, "has_claude_pro": False},
                   "organization": {"organization_type": "claude_team",
                                    "rate_limit_tier": "default_claude_max_5x",
                                    "seat_tier": "team_bendep_nonprofit_premium"}}
        self.assertEqual(quota_lib.claude_plan_from_profile(profile), "Team Premium (Max 5x)")

    def test_team_seat_tier_without_a_tier_names_the_seat_only(self):
        profile = {"account": {}, "organization": {"organization_type": "claude_team",
                                                   "seat_tier": "team_standard"}}
        self.assertEqual(quota_lib.claude_plan_from_profile(profile), "Team Standard")

    def test_enterprise_seat_tier_names_the_seat(self):
        profile = {"account": {}, "organization": {"organization_type": "claude_enterprise",
                                                   "rate_limit_tier": "default_claude_max_20x",
                                                   "seat_tier": "enterprise_premium"}}
        self.assertEqual(quota_lib.claude_plan_from_profile(profile), "Enterprise Premium (Max 20x)")

    def test_a_seat_tier_outside_team_or_enterprise_is_ignored(self):
        profile = {"account": {}, "organization": {"organization_type": "claude_max",
                                                   "rate_limit_tier": "default_claude_max_20x",
                                                   "seat_tier": "premium"}}
        self.assertEqual(quota_lib.claude_plan_from_profile(profile), "Max 20x")

    def test_has_claude_max_is_a_fallback_without_a_tier(self):
        profile = {"account": {"has_claude_max": True, "has_claude_pro": False},
                   "organization": {"organization_type": "claude_max"}}
        self.assertEqual(quota_lib.claude_plan_from_profile(profile), "Max")

    def test_organization_type_is_the_last_fallback(self):
        profile = {"account": {},
                   "organization": {"organization_type": "claude_enterprise"}}
        self.assertEqual(quota_lib.claude_plan_from_profile(profile), "Enterprise")

    def test_an_empty_profile_is_not_a_plan(self):
        self.assertEqual(quota_lib.claude_plan_from_profile({}), "")

    def test_a_generic_ai_tier_falls_back_to_the_flags(self):
        """`default_claude_ai` is a generic tier, not a plan name (mirrors the file mapping)."""
        profile = {"account": {"has_claude_max": False, "has_claude_pro": True},
                   "organization": {"organization_type": "claude_pro",
                                    "rate_limit_tier": "default_claude_ai"}}
        self.assertEqual(quota_lib.claude_plan_from_profile(profile), "Pro")

    def test_a_generic_ai_tier_falls_back_to_the_organization_type(self):
        profile = {"account": {},
                   "organization": {"organization_type": "claude_team",
                                    "rate_limit_tier": "default_claude_ai"}}
        self.assertEqual(quota_lib.claude_plan_from_profile(profile), "Team")




class ClaudeProfileAgeLabelCase(unittest.TestCase):
    """The file-fallback plan is labelled with the profile's age, so staleness is visible.

    The live /api/oauth/profile path has no age marker (it is fresh by definition); only the
    ~/.claude.json fallback carries `oauthAccount.profileFetchedAt`.
    """

    def test_a_fetched_profile_shows_its_date(self):
        import datetime
        fetched = datetime.datetime(2026, 10, 23, 14, 30, 20)  # 2026, not 2025
        label = quota_lib.claude_profile_age_label({"profileFetchedAt": fetched.timestamp() * 1000})
        self.assertEqual(label, "(profil 23 Okt)")

    def test_an_unknown_age_is_still_labelled(self):
        """A file fallback must never masquerade as a live plan: no timestamp -> 'file'. """
        self.assertEqual(quota_lib.claude_profile_age_label({}), "(file, umur tak diketahui)")
        self.assertEqual(quota_lib.claude_profile_age_label({"profileFetchedAt": None}),
                         "(file, umur tak diketahui)")
        self.assertEqual(quota_lib.claude_profile_age_label({"profileFetchedAt": "not-a-date"}),
                         "(file, umur tak diketahui)")

    def test_a_missing_timestamp_is_unlabelled(self):
        self.assertEqual(quota_lib.claude_profile_age_label({}), "(file, umur tak diketahui)")
        self.assertEqual(quota_lib.claude_profile_age_label({"profileFetchedAt": None}),
                         "(file, umur tak diketahui)")

    def test_an_unparsable_timestamp_is_unlabelled(self):
        self.assertEqual(quota_lib.claude_profile_age_label({"profileFetchedAt": "not-a-date"}),
                         "(file, umur tak diketahui)")


if __name__ == "__main__":
    unittest.main()
