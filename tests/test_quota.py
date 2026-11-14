"""scripts/quota: run the script's offline self-test inside the unittest suite."""
import contextlib
import importlib.util
import io
import os
import subprocess
import sys
import threading
import time
import unittest
from importlib.machinery import SourceFileLoader

PATH = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "scripts", "quota")


class TestQuota(unittest.TestCase):
    def test_self_test(self):
        loader = SourceFileLoader("quota", PATH)
        mod = importlib.util.module_from_spec(importlib.util.spec_from_loader("quota", loader))
        loader.exec_module(mod)
        with contextlib.redirect_stdout(io.StringIO()):
            mod.self_test()

    def test_timeout_kills_the_whole_process_group(self):
        loader = SourceFileLoader("quota", PATH)
        mod = importlib.util.module_from_spec(importlib.util.spec_from_loader("quota", loader))
        loader.exec_module(mod)
        tag = f"quota-test-grandchild-{os.getpid()}"
        start = time.monotonic()
        with self.assertRaises(RuntimeError):
            mod.run_child(["sh", "-c", f"{sys.executable} -c 'import time; time.sleep(20)' {tag} & sleep 20"],
                          "", 1, "sh")
        self.assertLess(time.monotonic() - start, 10)  # a surviving grandchild holds the pipes open
        time.sleep(0.5)
        left = subprocess.run(["pgrep", "-f", tag], capture_output=True, text=True).stdout
        self.assertEqual(left, "")
        self.assertEqual(mod.CHILDREN, set())

    def test_shutdown_kills_running_children_and_blocks_new_spawns(self):
        loader = SourceFileLoader("quota", PATH)
        mod = importlib.util.module_from_spec(importlib.util.spec_from_loader("quota", loader))
        loader.exec_module(mod)
        result = {}

        def spawn():
            try:
                result["run"] = mod.run_child(["sh", "-c", "sleep 20"], "", 30, "sh")
            except RuntimeError as e:
                result["error"] = e
        worker = threading.Thread(target=spawn)
        worker.start()
        for _ in range(50):  # wait until the child is registered
            if mod.CHILDREN:
                break
            time.sleep(0.05)
        running = list(mod.CHILDREN)
        self.assertEqual(len(running), 1)
        start = time.monotonic()
        mod.shutdown_children()
        worker.join(5)
        self.assertFalse(worker.is_alive())
        self.assertLess(time.monotonic() - start, 5)
        self.assertIsNotNone(running[0].poll())
        self.assertEqual(mod.CHILDREN, set())
        with self.assertRaises(RuntimeError):  # a worker waking after quit cannot start a new child
            mod.run_child(["sh", "-c", "sleep 20"], "", 30, "sh")
        self.assertEqual(mod.CHILDREN, set())


class TestClaudePlanLive(unittest.TestCase):
    """The lane title must come from the live /api/oauth/profile, not the stale ~/.claude.json."""

    def _load(self):
        loader = SourceFileLoader("quota_plan_live", PATH)
        mod = importlib.util.module_from_spec(importlib.util.spec_from_loader("quota_plan_live", loader))
        loader.exec_module(mod)
        mod.claude_liveness = lambda account, config_dir, **kw: {"usable": True, "reason": "", "checked_at": None}
        return mod

    def test_plan_comes_from_the_live_profile_not_the_stale_file(self):
        """After a plan upgrade the file still says Pro; the live profile says Max."""
        mod = self._load()
        live_profile = {"account": {"has_claude_max": True, "has_claude_pro": False},
                        "organization": {"organization_type": "claude_max",
                                         "rate_limit_tier": "default_claude_max_5x"}}
        stale_file_plan = {"oauthAccount": {"organizationType": "claude_pro",
                                            "userRateLimitTier": None,
                                            "organizationRateLimitTier": "default_claude_pro"}}
        import io, json, os, tempfile
        home = tempfile.mkdtemp(dir=os.environ.get("TMPDIR", "/tmp"))
        self.addCleanup(__import__("shutil").rmtree, home, ignore_errors=True)
        with open(os.path.join(home, ".claude.json"), "w") as f:
            json.dump(stale_file_plan, f)

        def fake_opener(req, timeout=None):
            return io.BytesIO(json.dumps(live_profile).encode())

        old_home = os.environ.get("HOME")
        os.environ["HOME"] = home
        self.addCleanup(lambda: os.environ.__setitem__("HOME", old_home) if old_home
                        else os.environ.pop("HOME", None))
        # Stub the usage path (a separate concern) so only the plan source is under test.
        mod.claude_usage_api = lambda config_dir=None: [("5hr", 0.0, None)]
        mod.claude_oauth_token = lambda config_dir=None: "fake-token"
        # The profile fetch runs inside quota_lib, so its token lookup must be stubbed too.
        # The TUI imports the module by its bare name `quota_lib` (scripts/ is on sys.path),
        # which is a different module object from `scripts.quota_lib`; patch both.
        import sys as _sys
        from scripts import quota_lib as ql
        bare = _sys.modules.get("quota_lib")
        self.addCleanup(setattr, ql, "claude_oauth_token", ql.claude_oauth_token)
        ql.claude_oauth_token = lambda config_dir=None: "fake-token"
        if bare is not None:
            self.addCleanup(setattr, bare, "claude_oauth_token", bare.claude_oauth_token)
            bare.claude_oauth_token = lambda config_dir=None: "fake-token"
        plan, _rows = mod.fetch_claude(None, profile_opener=fake_opener)
        self.assertEqual(plan, "Max 5x")


class TestClaudePlanFallbackMarker(unittest.TestCase):
    """The file-fallback plan carries its age; the live profile plan does not."""

    def _load(self):
        loader = SourceFileLoader("quota_plan_marker", PATH)
        mod = importlib.util.module_from_spec(importlib.util.spec_from_loader("quota_plan_marker", loader))
        loader.exec_module(mod)
        mod.claude_liveness = lambda account, config_dir, **kw: {"usable": True, "reason": "", "checked_at": None}
        return mod

    def test_the_file_fallback_is_marked_with_the_profile_date(self):
        """API profile fails -> the stale file says Pro; the label must show its age."""
        mod = self._load()
        import datetime, io, json, os, shutil, tempfile
        home = tempfile.mkdtemp(dir=os.environ.get("TMPDIR", "/tmp"))
        self.addCleanup(shutil.rmtree, home, ignore_errors=True)
        stale = {"oauthAccount": {"organizationType": "claude_pro", "userRateLimitTier": None,
                                  "organizationRateLimitTier": "default_claude_pro",
                                  "profileFetchedAt": datetime.datetime(2026, 10, 23, 14, 30).timestamp() * 1000}}  # 2026, not 2025
        with open(os.path.join(home, ".claude.json"), "w") as f:
            json.dump(stale, f)
        old_home = os.environ.get("HOME")
        os.environ["HOME"] = home
        self.addCleanup(lambda: os.environ.__setitem__("HOME", old_home) if old_home
                        else os.environ.pop("HOME", None))
        mod.claude_usage_api = lambda config_dir=None: [("5hr", 0.0, None)]
        import sys as _sys
        from scripts import quota_lib as ql
        bare = _sys.modules.get("quota_lib")

        def _no_token(config_dir=None):
            raise RuntimeError("no claude oauth token in keychain")

        self.addCleanup(setattr, ql, "claude_oauth_token", ql.claude_oauth_token)
        ql.claude_oauth_token = _no_token
        if bare is not None:
            self.addCleanup(setattr, bare, "claude_oauth_token", bare.claude_oauth_token)
            bare.claude_oauth_token = _no_token

        plan, _rows = mod.fetch_claude(None)
        self.assertEqual(plan, "Pro (profil 23 Okt)")
        # The fixture is 2026 (not 2025): the label's day/month must match a 2026 timestamp.
        self.assertEqual(datetime.datetime.fromtimestamp(
            stale["oauthAccount"]["profileFetchedAt"] / 1000).year, 2026)

    def test_the_live_profile_plan_is_unmarked(self):
        mod = self._load()
        import datetime, io, json, os, shutil, tempfile
        home = tempfile.mkdtemp(dir=os.environ.get("TMPDIR", "/tmp"))
        self.addCleanup(shutil.rmtree, home, ignore_errors=True)
        stale = {"oauthAccount": {"organizationType": "claude_pro", "userRateLimitTier": None,
                                  "organizationRateLimitTier": "default_claude_pro",
                                  "profileFetchedAt": datetime.datetime(2026, 10, 23, 14, 30).timestamp() * 1000}}
        with open(os.path.join(home, ".claude.json"), "w") as f:
            json.dump(stale, f)
        old_home = os.environ.get("HOME")
        os.environ["HOME"] = home
        self.addCleanup(lambda: os.environ.__setitem__("HOME", old_home) if old_home
                        else os.environ.pop("HOME", None))
        mod.claude_usage_api = lambda config_dir=None: [("5hr", 0.0, None)]
        live = {"account": {"has_claude_max": True, "has_claude_pro": False},
                "organization": {"organization_type": "claude_max",
                                 "rate_limit_tier": "default_claude_max_5x"}}

        def fake(req, timeout=None):
            return io.BytesIO(json.dumps(live).encode())

        import sys as _sys
        from scripts import quota_lib as ql
        bare = _sys.modules.get("quota_lib")
        self.addCleanup(setattr, ql, "claude_oauth_token", ql.claude_oauth_token)
        ql.claude_oauth_token = lambda config_dir=None: "fake-token"
        if bare is not None:
            self.addCleanup(setattr, bare, "claude_oauth_token", bare.claude_oauth_token)
            bare.claude_oauth_token = lambda config_dir=None: "fake-token"

        plan, _rows = mod.fetch_claude(None, profile_opener=fake)
        self.assertEqual(plan, "Max 5x")


class TestClaudeProfileState(unittest.TestCase):
    """D1-D3: one explicit per-account state; request only when now >= due; one due-setter;
    one label function (live plan age > 3600s gets '(live HH:MM)')."""

    def _load(self):
        loader = SourceFileLoader("quota_profile_state", PATH)
        mod = importlib.util.module_from_spec(
            importlib.util.spec_from_loader("quota_profile_state", loader))
        loader.exec_module(mod)
        mod.claude_liveness = lambda account, config_dir, **kw: {"usable": True, "reason": "", "checked_at": None}
        return mod

    def _stub(self, mod):
        import sys as _sys
        from scripts import quota_lib as ql
        bare = _sys.modules.get("quota_lib")
        for m in (ql, bare):
            if m is None:
                continue
            self.addCleanup(setattr, m, "claude_oauth_token", m.claude_oauth_token)
            m.claude_oauth_token = lambda config_dir=None: "fake-token"
        mod.claude_usage_api = lambda config_dir=None: [("5hr", 0.0, None)]

    def _profile(self, plan="Max 5x", tier="default_claude_max_5x"):
        import io, json
        live = {"account": {"has_claude_max": plan == "Max 5x", "has_claude_pro": plan == "Pro"},
                "organization": {"organization_type": "claude_max" if plan == "Max 5x" else "claude_pro",
                                 "rate_limit_tier": tier}}
        def fake(req, timeout=None):
            return io.BytesIO(json.dumps(live).encode())
        return fake

    def test_a_plan_is_cached_for_an_hour_then_refetched(self):
        """D2: a successful plan sets due = now + 3600; the plan can change after the TTL."""
        mod = self._load()
        self._stub(mod)
        calls = []
        live1 = {"account": {"has_claude_max": True, "has_claude_pro": False},
                 "organization": {"organization_type": "claude_max",
                                  "rate_limit_tier": "default_claude_max_5x"}}
        live2 = {"account": {"has_claude_max": False, "has_claude_pro": True},
                 "organization": {"organization_type": "claude_pro",
                                  "rate_limit_tier": "default_claude_pro"}}
        payloads = [live1, live2]

        def fake(req, timeout=None):
            calls.append(1)
            import io, json
            return io.BytesIO(json.dumps(payloads[len(calls) - 1]).encode())

        p1, _ = mod.fetch_claude(None, profile_opener=fake, now=1000.0)
        p2, _ = mod.fetch_claude(None, profile_opener=fake, now=1000.0 + 3599)
        self.assertEqual((p1, p2), ("Max 5x", "Max 5x"), "cached within the hour")
        self.assertEqual(len(calls), 1)
        p3, _ = mod.fetch_claude(None, profile_opener=fake, now=1000.0 + 3601)
        self.assertEqual(p3, "Pro", "after the TTL the plan can change")
        self.assertEqual(len(calls), 2)

    def test_an_empty_profile_plan_does_not_lock_out_recovery(self):
        """D2: a valid-but-empty profile is a failure (due = now + 600), not a dead end."""
        mod = self._load()
        self._stub(mod)
        calls = []
        import io, json, os, shutil, tempfile
        home = tempfile.mkdtemp(dir=os.environ.get("TMPDIR", "/tmp"))
        self.addCleanup(shutil.rmtree, home, ignore_errors=True)
        with open(os.path.join(home, ".claude.json"), "w") as f:
            json.dump({"oauthAccount": {"organizationType": "claude_pro", "userRateLimitTier": None,
                                        "organizationRateLimitTier": "default_claude_pro"}}, f)
        old_home = os.environ.get("HOME")
        os.environ["HOME"] = home
        self.addCleanup(lambda: os.environ.__setitem__("HOME", old_home) if old_home
                        else os.environ.pop("HOME", None))
        empty = {}  # a valid-but-empty profile: no plan evidence at all
        good = {"account": {"has_claude_max": True, "has_claude_pro": False},
                "organization": {"organization_type": "claude_max",
                                 "rate_limit_tier": "default_claude_max_5x"}}
        payloads = [empty, good]

        def fake(req, timeout=None):
            calls.append(1)
            return io.BytesIO(json.dumps(payloads[min(len(calls), 2) - 1]).encode())

        p1, _ = mod.fetch_claude(None, profile_opener=fake, now=1000.0)
        self.assertEqual(len(calls), 1)
        self.assertEqual(p1, "Pro (file, umur tak diketahui)")
        # Within the 600s failure window: no request, same fallback.
        p2, _ = mod.fetch_claude(None, profile_opener=fake, now=1000.0 + 599)
        self.assertEqual(len(calls), 1)
        # After the window: recovery is possible.
        p3, _ = mod.fetch_claude(None, profile_opener=fake, now=1000.0 + 601)
        self.assertEqual(len(calls), 2)
        self.assertEqual(p3, "Max 5x")

    def test_repeated_401s_request_once_per_600s(self):
        """D2: a non-429 failure sets due = now + 600; one request per window."""
        mod = self._load()
        self._stub(mod)
        calls = []

        def denied(req, timeout=None):
            calls.append(1)
            import urllib.error
            raise urllib.error.HTTPError(req.full_url, 401, "Unauthorized", {}, None)

        mod.fetch_claude(None, profile_opener=denied, now=1000.0)
        mod.fetch_claude(None, profile_opener=denied, now=1000.0 + 599)
        self.assertEqual(len(calls), 1)
        mod.fetch_claude(None, profile_opener=denied, now=1000.0 + 601)
        self.assertEqual(len(calls), 2)

    def test_a_stale_live_plan_is_labelled_with_its_time(self):
        """D3: a live plan older than 3600s carries '(live HH:MM)' — it is not bare."""
        mod = self._load()
        self._stub(mod)
        calls = []
        live = {"account": {"has_claude_max": True, "has_claude_pro": False},
                "organization": {"organization_type": "claude_max",
                                 "rate_limit_tier": "default_claude_max_5x"}}

        def fake(req, timeout=None):
            calls.append(1)
            import io, json
            return io.BytesIO(json.dumps(live).encode())

        p1, _ = mod.fetch_claude(None, profile_opener=fake, now=1000.0)
        self.assertEqual(p1, "Max 5x", "a fresh live plan is bare")
        # After the TTL the refresh fails -> the cached plan is kept and marked with its time.
        def broken(req, timeout=None):
            calls.append(1)
            raise RuntimeError("profile down")
        p2, _ = mod.fetch_claude(None, profile_opener=broken, now=1000.0 + 3601)
        self.assertEqual(len(calls), 2)
        self.assertTrue(p2.startswith("Max 5x (live "), p2)

    def test_two_accounts_have_separate_state(self):
        mod = self._load()
        self._stub(mod)
        calls = []

        def fake(req, timeout=None):
            calls.append(1)
            import io, json
            return io.BytesIO(json.dumps({"account": {"has_claude_max": True},
                                          "organization": {"rate_limit_tier": "default_claude_max_5x"}}).encode())

        for _ in range(2):
            mod.fetch_claude(None, profile_opener=fake, now=1000.0)
            mod.fetch_claude("~/.claude-b", profile_opener=fake, now=1000.0)
        self.assertEqual(len(calls), 2, "each account caches its own profile")


class TestClaudeRetryAfter(unittest.TestCase):
    """D4: Retry-After accepts seconds and an HTTP-date, with an injectable clock."""

    def test_seconds_and_http_date_both_honor_the_deadline(self):
        from scripts import quota_lib as ql
        # seconds
        self.assertEqual(ql.retry_after({"Retry-After": "120"}, now=lambda: 0.0), 120.0)
        # HTTP-date
        import email.utils
        future = email.utils.formatdate(2000000000, usegmt=True)
        v = ql.retry_after({"Retry-After": future}, now=lambda: 1999990000.0)
        self.assertEqual(v, 10000.0)
        # past/invalid -> default
        past = email.utils.formatdate(1000000000, usegmt=True)
        self.assertEqual(ql.retry_after({"Retry-After": past}, default=180.0, now=lambda: 1999990000.0), 180.0)
        self.assertEqual(ql.retry_after({"Retry-After": "junk"}, default=180.0, now=lambda: 0.0), 180.0)


class TestClaudeMachineNoProfile(unittest.TestCase):
    """D5 scope guard: --machine must not add a profile request (frozen key=value shape)."""

    def test_machine_rows_do_not_call_the_profile_endpoint(self):
        from scripts import quota_lib as ql
        import unittest.mock as mock
        with mock.patch.object(ql, "claude_oauth_token", lambda config_dir=None: "fake-token"):
            with mock.patch.object(ql, "claude_profile_data",
                                   side_effect=AssertionError("machine must not fetch the profile")):
                rows = ql.claude_rows(config_dir=None, opener=lambda req, timeout=None: _fake_usage())
        self.assertTrue(rows)

    def test_the_profile_label_is_not_in_machine_lines(self):
        from scripts import quota_lib as ql
        import unittest.mock as mock
        with mock.patch.object(ql, "claude_profile_data",
                               side_effect=AssertionError("machine must not fetch the profile")):
            lines = ql.machine_lines(sections=["claude"],
                                     fetchers={"claude": lambda: [("a", {"window": "5h", "pct": 1.0,
                                                                        "resets_epoch": None}, None)]},
                                     now=1000.0)
        self.assertTrue(all("live" not in line for line, _ in lines))


def _fake_usage():
    import io, json
    return io.BytesIO(json.dumps({"five_hour": {"utilization": 1.0, "resets_at": "2026-10-24T10:00:00Z"},
                                  "seven_day": {"utilization": 2.0, "resets_at": "2026-10-30T10:00:00Z"}}).encode())


class TestClaudePlanFallbackAlwaysMarked(unittest.TestCase):
    """Finding 1: a file fallback is never bare, even without a timestamp."""

    def _load(self):
        loader = SourceFileLoader("quota_plan_always_marked", PATH)
        mod = importlib.util.module_from_spec(
            importlib.util.spec_from_loader("quota_plan_always_marked", loader))
        loader.exec_module(mod)
        mod.claude_liveness = lambda account, config_dir, **kw: {"usable": True, "reason": "", "checked_at": None}
        return mod

    def _fetch_with_file(self, account):
        mod = self._load()
        import json, os, shutil, tempfile
        home = tempfile.mkdtemp(dir=os.environ.get("TMPDIR", "/tmp"))
        self.addCleanup(shutil.rmtree, home, ignore_errors=True)
        with open(os.path.join(home, ".claude.json"), "w") as f:
            json.dump({"oauthAccount": account}, f)
        old_home = os.environ.get("HOME")
        os.environ["HOME"] = home
        self.addCleanup(lambda: os.environ.__setitem__("HOME", old_home) if old_home
                        else os.environ.pop("HOME", None))
        mod.claude_usage_api = lambda config_dir=None: [("5hr", 0.0, None)]
        import sys as _sys
        from scripts import quota_lib as ql
        bare = _sys.modules.get("quota_lib")

        def _no_token(config_dir=None):
            raise RuntimeError("no claude oauth token in keychain")

        for m in (ql, bare):
            if m is None:
                continue
            self.addCleanup(setattr, m, "claude_oauth_token", m.claude_oauth_token)
            m.claude_oauth_token = _no_token
        plan, _rows = mod.fetch_claude(None)
        return plan

    def test_missing_timestamp_is_marked(self):
        plan = self._fetch_with_file({"organizationType": "claude_pro", "userRateLimitTier": None,
                                      "organizationRateLimitTier": "default_claude_pro"})
        self.assertEqual(plan, "Pro (file, umur tak diketahui)")

    def test_invalid_timestamp_is_marked(self):
        plan = self._fetch_with_file({"organizationType": "claude_pro", "userRateLimitTier": None,
                                      "organizationRateLimitTier": "default_claude_pro",
                                      "profileFetchedAt": "not-a-date"})
        self.assertEqual(plan, "Pro (file, umur tak diketahui)")

    def test_valid_timestamp_is_dated(self):
        import datetime
        fetched = datetime.datetime(2026, 10, 23, 14, 30, 20).timestamp() * 1000
        plan = self._fetch_with_file({"organizationType": "claude_pro", "userRateLimitTier": None,
                                      "organizationRateLimitTier": "default_claude_pro",
                                      "profileFetchedAt": fetched})
        self.assertEqual(plan, "Pro (profil 23 Okt)")
        self.assertEqual(datetime.datetime.fromtimestamp(fetched / 1000).year, 2026)

    def test_account_b_is_marked_too(self):
        mod = self._load()
        import json, os, shutil, tempfile
        home = tempfile.mkdtemp(dir=os.environ.get("TMPDIR", "/tmp"))
        self.addCleanup(shutil.rmtree, home, ignore_errors=True)
        bdir = os.path.join(home, ".claude-b")
        os.makedirs(bdir)
        with open(os.path.join(bdir, ".claude.json"), "w") as f:
            json.dump({"oauthAccount": {"organizationType": "claude_team", "userRateLimitTier": "default_raven",
                                        "organizationRateLimitTier": "default_raven"}}, f)
        old_home = os.environ.get("HOME")
        os.environ["HOME"] = home
        self.addCleanup(lambda: os.environ.__setitem__("HOME", old_home) if old_home
                        else os.environ.pop("HOME", None))
        mod.claude_usage_api = lambda config_dir=None: [("5hr", 0.0, None)]
        import sys as _sys
        from scripts import quota_lib as ql
        bare = _sys.modules.get("quota_lib")

        def _no_token(config_dir=None):
            raise RuntimeError("no claude oauth token in keychain")

        for m in (ql, bare):
            if m is None:
                continue
            self.addCleanup(setattr, m, "claude_oauth_token", m.claude_oauth_token)
            m.claude_oauth_token = _no_token
        plan, _rows = mod.fetch_claude("~/.claude-b")
        self.assertEqual(plan, "Raven (file, umur tak diketahui)")


class TestClaudePlanRenderAges(unittest.TestCase):
    """B1: the rendered heading is derived from the label function at render time, so a live
    plan ages into '(live HH:MM)' even when no new fetch happens."""

    def _load(self):
        loader = SourceFileLoader("quota_render_ages", PATH)
        mod = importlib.util.module_from_spec(
            importlib.util.spec_from_loader("quota_render_ages", loader))
        loader.exec_module(mod)
        mod.claude_liveness = lambda account, config_dir, **kw: {"usable": True, "reason": "", "checked_at": None}
        return mod

    def test_an_unchanged_lane_renders_with_live_age_after_3600s(self):
        mod = self._load()
        import contextlib, io as _io, json
        # A successful fetch at t=1000; the render at t=4601 must show the age marker.
        mod.claude_usage_api = lambda config_dir=None: [("5hr", 0.0, None)]
        import sys as _sys
        from scripts import quota_lib as ql
        bare = _sys.modules.get("quota_lib")
        for m in (ql, bare):
            if m is None:
                continue
            self.addCleanup(setattr, m, "claude_oauth_token", m.claude_oauth_token)
            m.claude_oauth_token = lambda config_dir=None: "fake-token"
        live = {"account": {"has_claude_max": True, "has_claude_pro": False},
                "organization": {"organization_type": "claude_max",
                                 "rate_limit_tier": "default_claude_max_5x"}}

        def fake(req, timeout=None):
            return _io.BytesIO(json.dumps(live).encode())

        plan, rows = mod.fetch_claude(None, profile_opener=fake, now=1000.0)
        self.assertEqual(plan, "Max 5x")
        # The worker stores provenance, not the formatted string; render derives the heading.
        state = {"Claude": (rows, __import__("datetime").datetime.now(), None,
                            mod._provenance_for("Claude", plan), "")}
        frame = mod.render(state, now=__import__("datetime").datetime.fromtimestamp(4801.0), width=120)
        self.assertIn("(live ", frame, frame)
        self.assertNotIn("Claude - Max 5x  ", frame)  # bare heading must be gone

    def test_usage_waiting_after_profile_expiry_still_ages_the_heading(self):
        """B1: the _Waiting/error branches keep provenance; the heading still ages."""
        mod = self._load()
        import contextlib, io as _io, json
        mod.claude_usage_api = lambda config_dir=None: [("5hr", 0.0, None)]
        import sys as _sys
        from scripts import quota_lib as ql
        bare = _sys.modules.get("quota_lib")
        for m in (ql, bare):
            if m is None:
                continue
            self.addCleanup(setattr, m, "claude_oauth_token", m.claude_oauth_token)
            m.claude_oauth_token = lambda config_dir=None: "fake-token"
        live = {"account": {"has_claude_max": True, "has_claude_pro": False},
                "organization": {"organization_type": "claude_max",
                                 "rate_limit_tier": "default_claude_max_5x"}}

        def fake(req, timeout=None):
            return _io.BytesIO(json.dumps(live).encode())

        plan, rows = mod.fetch_claude(None, profile_opener=fake, now=1000.0)
        prov = mod._provenance_for("Claude", plan)
        # The worker's _Waiting branch keeps the old provenance; render must still age it.
        state = {"Claude": (rows, __import__("datetime").datetime.now(), None, prov,
                            "api rate-limited, retry in 1h")}
        frame = mod.render(state, now=__import__("datetime").datetime.fromtimestamp(4801.0), width=120)
        self.assertIn("(live ", frame, frame)


class TestClaudePlanLaneMapping(unittest.TestCase):
    """D6-D8: only Claude lanes read PROFILE; every other lane shows its own plan verbatim;
    render takes the production clock (a datetime), as main() passes it."""

    def _load(self):
        loader = SourceFileLoader("quota_lane_map", PATH)
        mod = importlib.util.module_from_spec(
            importlib.util.spec_from_loader("quota_lane_map", loader))
        loader.exec_module(mod)
        mod.claude_liveness = lambda account, config_dir, **kw: {"usable": True, "reason": "", "checked_at": None}
        return mod

    def _frame(self, mod, name, plan, now_ts):
        import datetime as dtm
        now = dtm.datetime.fromtimestamp(now_ts)
        state = {name: ([("5hr", 10.0, None, "")], now, None,
                        mod._provenance_for(name, plan), "")}
        return mod.render(state, now, width=120)

    def test_no_default_profile_key(self):
        with open(PATH) as f:
            self.assertNotIn("CLAUDE_KEYS.get(", f.read())

    def test_non_claude_lanes_never_show_claude_a_plan(self):
        mod = self._load()
        mod.PROFILE["~/.claude"] = {"plan": "Max 5x", "fetched_at": 1000.0,
                                    "due": 9e9, "error": None}
        non_claude = [n for n, _ in mod.LANES if n not in mod.CLAUDE_KEYS]
        self.assertTrue(non_claude)
        for name in non_claude:
            for now_ts in (1500.0, 9000.0):  # fresh and aged Claude A profile
                frame = self._frame(mod, name, "Plus", now_ts)
                self.assertIn(f"{name} - Plus", frame, frame)
                self.assertNotIn("Max 5x", frame, frame)
                self.assertNotIn("(live", frame, frame)
                empty = self._frame(mod, name, "", now_ts)
                self.assertNotIn("Max 5x", empty, empty)
                self.assertNotIn(f"{name} - ", empty, empty)

    def test_claude_b_with_empty_profile_never_shows_a_plan(self):
        mod = self._load()
        mod.PROFILE["~/.claude"] = {"plan": "Max 5x", "fetched_at": 1000.0,
                                    "due": 9e9, "error": None}
        frame = self._frame(mod, "Claude B", "", 1500.0)
        self.assertNotIn("Max 5x", frame, frame)

    def test_claude_lane_ages_with_a_datetime_clock(self):
        mod = self._load()
        mod.PROFILE["~/.claude"] = {"plan": "Max 5x", "fetched_at": 1000.0,
                                    "due": 9e9, "error": None}
        self.assertIn("Claude - Max 5x", self._frame(mod, "Claude", "", 1500.0))
        self.assertIn("(live ", self._frame(mod, "Claude", "", 9000.0))


class TestClaudePlanLaneTick(unittest.TestCase):
    """D9/D10: the real per-lane tick (what main()'s worker runs), the label allowance and the
    profile error note."""

    def _load(self):
        loader = SourceFileLoader("quota_lane_tick", PATH)
        mod = importlib.util.module_from_spec(
            importlib.util.spec_from_loader("quota_lane_tick", loader))
        loader.exec_module(mod)
        mod.claude_liveness = lambda account, config_dir, **kw: {"usable": True, "reason": "", "checked_at": None}
        return mod

    def _fetch(self, mod, name, profile):
        """Run a Claude lane's real fetcher through lane_tick with stubbed usage and profile."""
        mod.claude_usage_api = lambda config_dir=None: [("5hr", 10.0, None)]
        seen = []

        def prof(config_dir=None, **kw):
            seen.append(config_dir)
            if isinstance(profile, BaseException):
                raise profile
            return profile

        mod.claude_profile_data = prof
        fn = mod.fetch_claude_b if name == "Claude B" else mod.fetch_claude
        state = {name: ([], None, None, {}, "")}
        mod.lane_tick(name, fn, state, threading.Lock(), [0.0], [0.0])
        return state, seen

    def test_healthy_plan_within_one_lane_interval_past_ttl_is_not_stale(self):
        mod = self._load()
        st = {"plan": "Max 5x", "fetched_at": 1000.0, "error": None, "every": 3600.0}
        self.assertEqual(mod._profile_label(st, 1000.0 + 3600.0 + 3000.0), "Max 5x")
        self.assertIn("(live ", mod._profile_label(st, 1000.0 + 3600.0 + 3700.0))
        self.assertIn("(live ", mod._profile_label({**st, "every": 0.0}, 1000.0 + 3600.0 + 120.0))

    def test_failed_refresh_gets_no_allowance(self):
        mod = self._load()
        st = {"plan": "Max 5x", "fetched_at": 1000.0, "error": "profil gagal", "every": 3600.0}
        self.assertIn("(live ", mod._profile_label(st, 1000.0 + 3601.0))

    def test_profile_error_is_its_own_note_not_waiting(self):
        mod = self._load()
        state, _ = self._fetch(mod, "Claude", RuntimeError("claude profile HTTP 401"))
        rows, ts, err, prov, note = state["Claude"]
        self.assertEqual(note, "")
        self.assertEqual(prov.get("profile_error"), "profil gagal")
        self.assertTrue(rows)
        import datetime as dtm
        frame = mod.render(state, dtm.datetime.now(), width=120)
        self.assertIn("profil gagal", frame, frame)
        self.assertNotIn("waiting", frame, frame)

    def test_profile_429_sets_due_from_retry_after_honoured(self):
        mod = self._load()
        for retry, expect in ((30, 600), (1800, 1800), (7200, 7200)):
            mod.PROFILE.clear()
            before = time.time()
            state, _ = self._fetch(mod, "Claude", mod._RateLimited("x", retry))
            due = mod.PROFILE["~/.claude"]["due"] - before
            self.assertTrue(expect - 1 <= due <= expect + 5, (retry, due))
            self.assertEqual(state["Claude"][3].get("profile_error"), "profil dibatasi")

    def test_claude_b_lane_reads_its_own_profile_key(self):
        mod = self._load()
        _, seen = self._fetch(mod, "Claude B", {})
        self.assertEqual(seen, [mod.CLAUDE_KEYS["Claude B"]])
        self.assertIn("~/.claude-b", mod.PROFILE)

    def test_every_claude_lane_has_an_interval(self):
        mod = self._load()
        self.assertTrue(set(mod.CLAUDE_KEYS) <= set(mod.lane_intervals(mod.parse_args([]))))

    def test_profile_http_errors_map_to_rate_limited_and_runtime(self):
        import urllib.error
        from scripts import quota_lib as ql
        self.addCleanup(setattr, ql, "claude_oauth_token", ql.claude_oauth_token)
        ql.claude_oauth_token = lambda config_dir=None: "fake-token"

        def err(code, hdr=None):
            def opener(req, timeout=None):
                raise urllib.error.HTTPError("u", code, "m", hdr or {}, None)
            return opener

        with self.assertRaises(ql.RateLimited) as cm:
            ql.claude_profile_data(opener=err(429, {"Retry-After": "77"}))
        self.assertEqual(cm.exception.retry_after, 77.0)
        with self.assertRaises(RuntimeError):
            ql.claude_profile_data(opener=err(401))
        with self.assertRaises(RuntimeError):
            ql.claude_profile_data(opener=lambda req, timeout=None: io.BytesIO(b"[]"))

    def _tick_claude(self, mod, state, fn=None, lock=None):
        mod.lane_tick("Claude", fn or mod.fetch_claude, state, lock or threading.Lock(),
                      [0.0], [0.0])

    def _frame(self, mod, state, ts):
        import datetime as dtm
        return mod.render(state, dtm.datetime.fromtimestamp(ts), width=120)

    def test_main_fills_profile_every_from_the_lane_intervals(self):
        mod = self._load()
        started = []

        class FakeThread:
            def __init__(self, *a, **kw):
                pass

            def start(self):
                started.append(1)

        self.addCleanup(setattr, mod.threading, "Thread", mod.threading.Thread)
        mod.threading.Thread = FakeThread
        old_argv, old_stdin = sys.argv, sys.stdin
        self.addCleanup(setattr, sys, "argv", old_argv)
        self.addCleanup(setattr, sys, "stdin", old_stdin)
        sys.argv = ["quota"]
        sys.stdin = io.StringIO()  # no fileno: main() stops right after starting the workers
        try:
            mod.main()
        except Exception:
            pass
        self.assertEqual(mod.PROFILE_EVERY, {"~/.claude": 300.0, "~/.claude-b": 3600.0})

    def test_allowance_reaches_the_rendered_heading_through_lane_tick(self):
        mod = self._load()
        mod.PROFILE_EVERY["~/.claude"] = 300.0
        mod.claude_usage_api = lambda config_dir=None: [("5hr", 10.0, None)]
        mod.claude_profile_data = lambda **kw: {"organization": {"rate_limit_tier": "default_claude_max_5x"}}
        state = {"Claude": ([], None, None, {}, "")}
        self._tick_claude(mod, state)
        t0 = mod.PROFILE["~/.claude"]["fetched_at"]
        fresh = self._frame(mod, state, t0 + 3600 + 300 + 30)
        self.assertIn("Max 5x", fresh)
        self.assertNotIn("(live", fresh, fresh)
        self.assertIn("(live ", self._frame(mod, state, t0 + 3600 + 300 + 120))

    def test_failed_refresh_reaches_the_rendered_heading_without_allowance(self):
        mod = self._load()
        mod.PROFILE_EVERY["~/.claude"] = 300.0
        mod.claude_usage_api = lambda config_dir=None: [("5hr", 10.0, None)]
        mod.claude_profile_data = lambda **kw: {"organization": {"rate_limit_tier": "default_claude_max_5x"}}
        state = {"Claude": ([], None, None, {}, "")}
        self._tick_claude(mod, state)
        t0 = mod.PROFILE["~/.claude"]["fetched_at"]
        mod.PROFILE["~/.claude"]["due"] = 0.0  # refresh is due, and it fails
        mod.claude_profile_data = lambda **kw: (_ for _ in ()).throw(RuntimeError("401"))
        self._tick_claude(mod, state)
        frame = self._frame(mod, state, t0 + 3700)
        self.assertIn("(live ", frame, frame)
        self.assertIn("profil gagal", frame, frame)

    def test_waiting_tick_keeps_the_provenance_and_the_heading(self):
        mod = self._load()
        mod.claude_usage_api = lambda config_dir=None: [("5hr", 10.0, None)]
        mod.claude_profile_data = lambda **kw: {"organization": {"rate_limit_tier": "default_claude_max_5x"}}
        state = {"Claude": ([], None, None, {}, "")}
        self._tick_claude(mod, state)
        self._tick_claude(mod, state, fn=lambda: (_ for _ in ()).throw(
            mod._Waiting("api rate-limited, retry in 1h")))
        rows, ts, err, prov, note = state["Claude"]
        self.assertTrue(rows)
        self.assertIsNone(err)
        self.assertIn("api rate-limited", note)
        self.assertEqual(prov["live"]["plan"], "Max 5x")
        import datetime as dtm
        self.assertIn("Claude - Max 5x", mod.render(state, dtm.datetime.now(), width=120))

    def test_empty_profile_is_its_own_error_and_keeps_no_plan(self):
        mod = self._load()
        state, _ = self._fetch(mod, "Claude", {})
        self.assertEqual(state["Claude"][3].get("profile_error"), "profil kosong")
        self.assertNotIn("live", state["Claude"][3])


class TestClaudeLaneLiveness(unittest.TestCase):
    """R4: a not-usable Claude account makes its lane absent from render entirely."""

    USABLE = {"usable": True, "reason": "", "checked_at": None}

    def _load(self):
        loader = SourceFileLoader("quota_claude_liveness", PATH)
        mod = importlib.util.module_from_spec(
            importlib.util.spec_from_loader("quota_claude_liveness", loader))
        loader.exec_module(mod)
        mod.claude_usage_api = lambda config_dir=None: [("5hr", 10.0, None)]
        mod.claude_profile_data = lambda **kw: {
            "account": {"has_claude_max": True, "has_claude_pro": False},
            "organization": {"organization_type": "claude_max",
                             "rate_limit_tier": "default_claude_max_5x"}}
        self.liveness_calls = []
        mod.claude_liveness = self._usable_liveness
        return mod

    def _usable_liveness(self, account, config_dir, **kw):
        self.liveness_calls.append((account, config_dir))
        return self.USABLE

    def _state(self):
        return {n: ([], None, None, {}, "") for n in ("Claude", "Claude B")}

    def _tick(self, mod, state, name, fn=None):
        if fn is None:
            fn = mod.fetch_claude_b if name == "Claude B" else mod.fetch_claude
        mod.lane_tick(name, fn, state, threading.Lock(), [0.0], [0.0])

    def _not_usable(self, config_dir):
        if config_dir is None:
            return self.USABLE
        return {"usable": False,
                "reason": "subscription_status=canceled billing_type=none", "checked_at": None}

    def test_each_lane_passes_its_own_account_key(self):
        """R4/R2: the Claude lane reads account a and Claude B reads account b."""
        mod = self._load()
        state = self._state()
        self._tick(mod, state, "Claude")
        self._tick(mod, state, "Claude B")
        self.assertEqual(self.liveness_calls, [("a", None), ("b", "~/.claude-b")])

    def test_not_usable_lane_has_no_heading_and_no_rows(self):
        mod = self._load()
        state = self._state()
        self._tick(mod, state, "Claude B")  # a usable tick puts rows in the lane
        self.assertTrue(state["Claude B"][0])
        mod.claude_liveness = lambda account, config_dir, **kw: self._not_usable(config_dir)
        self._tick(mod, state, "Claude B")
        self.assertNotIn("Claude B", state)
        frame = mod.render(state, __import__("datetime").datetime.now(), width=120)
        self.assertNotIn("Claude B", frame)
        self.assertIn("Claude", frame)

    def test_error_or_waiting_tick_keeps_the_absent_lane_absent(self):
        mod = self._load()
        state = self._state()
        del state["Claude B"]  # the lane was removed by the liveness tick
        self._tick(mod, state, "Claude B",
                   fn=lambda: (_ for _ in ()).throw(mod._Waiting("x")))
        self.assertNotIn("Claude B", state)
        self._tick(mod, state, "Claude B",
                   fn=lambda: (_ for _ in ()).throw(RuntimeError("x")))
        self.assertNotIn("Claude B", state)

    def test_lane_returns_when_usable_again(self):
        mod = self._load()
        state = self._state()
        del state["Claude B"]
        self._tick(mod, state, "Claude B")
        self.assertTrue(state["Claude B"][0])
        self.assertIn("Claude B",
                      mod.render(state, __import__("datetime").datetime.now(), width=120))

    def test_no_answer_keeps_the_lane_as_today(self):
        mod = self._load()
        mod.claude_liveness = lambda account, config_dir, **kw: {"usable": True, "reason": "",
                                                                 "checked_at": None}
        state = self._state()
        self._tick(mod, state, "Claude B")
        entry = state["Claude B"]
        self.assertIsNone(entry[2])
        # the unchanged path returns the same rows and provenance
        plan, rows = mod.fetch_claude_b()
        self.assertEqual(entry[0], rows)
        self.assertEqual(entry[3], mod._provenance_for("Claude B", plan))
