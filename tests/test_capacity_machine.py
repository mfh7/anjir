"""`scripts/quota_lib.py --once --machine`: grammar, state matrix, exit codes (plan Task 5).

Every test injects its own fetcher or fixture: no test reaches a provider, starts `claude`, or
runs `codex`. The chatgpt success test counts the URLs it is handed and asserts `CODEX_API`
(the 13-token Responses probe) never appears.
"""
import json
import os
import subprocess
import sys
import tempfile
import urllib.error
import unittest
from unittest import mock

from scripts import quota_lib

REPO_ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
LIB = os.path.join(REPO_ROOT, "scripts", "quota_lib.py")
ZAI_FIXTURE = os.path.join(REPO_ROOT, "tests", "fixtures", "zai-quota-null-and-missing.json")

NOW = 1792322400  # 2026-10-18T11:20:00Z

# R18: the existing tests that drive `default_fetchers` get a usable liveness answer, so no test
# reaches a Keychain, a profile URL or a real `~/.anjir`.
USABLE = lambda account, config_dir, **kw: {"usable": True, "reason": "", "checked_at": None}

# The two recorded account shapes (Task 1 AC1): a is live, b is canceled with no plan flag.
CLAUDE_A = {"organization": {"subscription_status": "active", "billing_type": "stripe_subscription",
                             "organization_type": "claude_max"},
            "account": {"has_claude_max": True, "has_claude_pro": False}}
CLAUDE_B = {"organization": {"subscription_status": "canceled", "billing_type": "none",
                             "organization_type": "claude_team"},
            "account": {"has_claude_max": False, "has_claude_pro": False}}


def zai_rows(resets=NOW + 600):
    return [{"window": "5h", "used": 100, "limit": 1000, "resets_epoch": resets,
             "level": "glm-coding-plan", "unit": 3, "percentage": 10}]


def kenari_rows(resets=NOW + 600):
    return [{"window": "1wk", "pct": 1.0, "remaining_rp": 297072, "resets_epoch": resets,
             "key": "week", "used_rp": 3000, "resets_raw": "2026-10-24T14:40:28Z"}]


def claude_rows(resets=NOW + 600, account="a"):
    return [{"window": "5h", "pct": 19.0, "resets_epoch": resets, "account": account}]


def chatgpt_rows(resets=NOW + 600):
    return [{"window": "5h", "pct": 8.0, "resets_epoch": resets, "plan": "Plus"}]


def fetchers(**over):
    """Default fetchers for the machine mode, all offline."""
    base = {
        "claude": lambda: [("a", claude_rows())],
        "chatgpt": lambda: (chatgpt_rows(), "api", NOW),
        "kenari": lambda: kenari_rows(),
        "zai": lambda: zai_rows(),
    }
    base.update(over)
    return base


def lines_of(sections=None, now=NOW, **over):
    """An overridden lane is also the section under test, so a matrix case sees only its own line."""
    if sections is None and over:
        sections = list(over)
    return quota_lib.machine_lines(sections=sections, now=now, fetchers=fetchers(**over))


class StateMatrixCase(unittest.TestCase):
    def test_429_is_unknown(self):
        def boom():
            raise RuntimeError("HTTP 429")
        got = lines_of(zai=boom)
        self.assertEqual([s for _, s in got], ["unknown"])

    def test_past_reset_is_expired(self):
        got = lines_of(zai=lambda: zai_rows(resets=NOW - 1))
        self.assertEqual([s for _, s in got], ["expired"])

    def test_expired_beats_stale(self):
        got = lines_of(chatgpt=lambda: (chatgpt_rows(resets=NOW - 1), "rollout", NOW))
        self.assertEqual([s for _, s in got], ["expired"])

    def test_rollout_is_stale(self):
        got = lines_of(chatgpt=lambda: (chatgpt_rows(), "rollout", NOW - 600))
        self.assertEqual([s for _, s in got], ["stale"])

    def test_ok_with_dash_resets(self):
        got = lines_of(zai=lambda: zai_rows(resets=None))
        self.assertEqual([s for _, s in got], ["ok"])
        self.assertIn("resets=-", got[0][0])

    def test_ok_when_reset_is_ahead(self):
        got = lines_of(zai=lambda: zai_rows(resets=NOW + 60))
        self.assertEqual([s for _, s in got], ["ok"])

    def test_none_source_is_unknown_directly(self):
        """butir-3b: cabang `source is None` diuji langsung — `unknown` mengalahkan `expired`."""
        self.assertEqual(quota_lib.machine_state(None, None, NOW), "unknown")
        self.assertEqual(quota_lib.machine_state(None, NOW + 600, NOW), "unknown")


class GrammarCase(unittest.TestCase):
    def test_claude_key_order(self):
        line, state = lines_of(sections=["claude"])[0]
        keys = [part.split("=", 1)[0] for part in line.split()]
        self.assertEqual(keys, ["lane", "account", "window", "used_pct", "resets", "read_at",
                                "source", "state"])
        self.assertEqual(state, "ok")
        self.assertIn("lane=claude account=a window=5h used_pct=19.0", line)
        self.assertIn("resets=2026-10-18T11:30:00Z", line)

    def test_claude_b_account_printed(self):
        got = lines_of(claude=lambda: [("a", claude_rows()), ("b", claude_rows(account="b"))])
        self.assertEqual([l.split()[1] for l, _ in got], ["account=a", "account=b"])

    def test_chatgpt_key_order(self):
        line, _ = lines_of(sections=["chatgpt"])[0]
        keys = [part.split("=", 1)[0] for part in line.split()]
        self.assertEqual(keys, ["lane", "account", "window", "used_pct", "resets", "read_at",
                                "source", "state"])
        self.assertIn("lane=chatgpt account=- window=5h", line)

    def test_kenari_key_order(self):
        line, _ = lines_of(sections=["kenari"])[0]
        keys = [part.split("=", 1)[0] for part in line.split()]
        self.assertEqual(keys, ["lane", "account", "window", "used_pct", "remaining_rp", "resets",
                                "read_at", "source", "state"])
        self.assertIn("remaining_rp=297072", line)

    def test_zai_key_order(self):
        line, _ = lines_of(sections=["zai"])[0]
        keys = [part.split("=", 1)[0] for part in line.split()]
        self.assertEqual(keys, ["lane", "account", "window", "used", "limit", "resets", "read_at",
                                "source", "state"])
        self.assertIn("used=100 limit=1000", line)

    def test_failure_line_has_dash_read_at(self):
        def boom():
            raise RuntimeError("HTTP 429")
        line, state = lines_of(sections=["zai"], zai=boom)[0]
        self.assertIn("read_at=-", line)
        self.assertIn("source=-", line)
        self.assertIn("state=unknown", line)

    def test_reason_with_space_is_quoted(self):
        def boom():
            raise RuntimeError("HTTP 429")
        line, _ = lines_of(sections=["zai"], zai=boom)[0]
        self.assertIn('reason="HTTP 429"', line)


class ReadAtCase(unittest.TestCase):
    """Code review round 1 finding 4: `read_at` is the completion time of each lane's own fetch.

    The reviewer's case: the clock advances from 100 to 120 *during* a Z.ai fetch whose reset is
    110. The old code stamped the pre-fetch time (100) and judged `ok` against it; the lane was
    actually read at 120, after its reset, so it must be `expired` with `read_at=...:120Z`.
    """

    def clock(self, values):
        """A clock that returns each value in turn; extra calls repeat the last one."""
        state = {"i": 0}

        def tick():
            value = values[min(state["i"], len(values) - 1)]
            state["i"] += 1
            return value
        return tick

    @staticmethod
    def read_ats(lines):
        return [next(part for part in line.split() if part.startswith("read_at="))
                for line, _ in lines]

    def test_reset_crossed_during_fetch_is_expired(self):
        tick = self.clock([100, 120])

        def zai():
            tick()  # the fetch consumes clock time: start 100, complete 120
            return [{"window": "5h", "used": 1, "limit": 10, "resets_epoch": 110,
                     "level": "glm-coding-plan", "unit": 3, "percentage": 10}]

        line, state = quota_lib.machine_lines(sections=["zai"], clock=tick,
                                              fetchers=fetchers(zai=zai))[0]
        self.assertEqual(state, "expired")
        self.assertIn("resets=1970-01-01T00:01:50Z", line)
        self.assertIn("read_at=1970-01-01T00:02:00Z", line)  # completion, not invocation

    def test_read_at_is_taken_after_each_lane(self):
        tick = self.clock([100, 105])
        got = quota_lib.machine_lines(sections=["kenari", "zai"], clock=tick, fetchers=fetchers())
        self.assertEqual(self.read_ats(got),
                         ["read_at=1970-01-01T00:01:40Z", "read_at=1970-01-01T00:01:45Z"])

    def test_sequential_lanes_get_increasing_read_at(self):
        tick = self.clock([100, 110, 120])
        got = quota_lib.machine_lines(sections=["claude", "kenari", "zai"], clock=tick,
                                      fetchers=fetchers())
        self.assertEqual(self.read_ats(got), ["read_at=1970-01-01T00:01:40Z",
                                              "read_at=1970-01-01T00:01:50Z",
                                              "read_at=1970-01-01T00:02:00Z"])

    def test_rollout_read_at_stays_the_file_mtime(self):
        tick = self.clock([500])
        got = quota_lib.machine_lines(sections=["chatgpt"], clock=tick,
                                      fetchers=fetchers(chatgpt=lambda: (chatgpt_rows(), "rollout", 300)))
        self.assertIn("read_at=1970-01-01T00:05:00Z", got[0][0])  # mtime 300, not the clock

    def test_failed_lane_read_at_stays_dash(self):
        def boom():
            raise RuntimeError("HTTP 429")
        got = quota_lib.machine_lines(sections=["zai"], clock=self.clock([100]),
                                      fetchers=fetchers(zai=boom))
        self.assertIn("read_at=-", got[0][0])

    def test_expiration_is_judged_after_the_fetch(self):
        """A rollout reset that passes while the lane is being read is `expired`, not `stale`."""
        tick = self.clock([100, 200])

        def chatgpt():
            tick()
            return chatgpt_rows(resets=150), "rollout", 90

        got = quota_lib.machine_lines(sections=["chatgpt"], clock=tick, fetchers=fetchers(chatgpt=chatgpt))
        self.assertEqual([s for _, s in got], ["expired"])

    def test_claude_read_at_is_per_account(self):
        """Each account's `read_at` is its own completion time, not one shared lane stamp."""
        tick = self.clock([100, 110])
        home = tempfile.mkdtemp(dir=os.environ["TMPDIR"])
        self.addCleanup(__import__("shutil").rmtree, home, ignore_errors=True)
        old_home = os.environ.get("HOME")
        os.environ["HOME"] = home
        self.addCleanup(lambda: os.environ.__setitem__("HOME", old_home) if old_home
                        else os.environ.pop("HOME", None))
        for d in (".claude", ".claude-b"):
            os.makedirs(os.path.join(home, d))
        patcher = mock.patch.object(quota_lib, "claude_rows", lambda config_dir=None: claude_rows())
        patcher.start()
        self.addCleanup(patcher.stop)
        with mock.patch.object(quota_lib, "claude_liveness", USABLE):
            got = quota_lib.machine_lines(sections=["claude"], clock=tick)
        self.assertEqual(self.read_ats(got), ["read_at=1970-01-01T00:01:40Z",
                                              "read_at=1970-01-01T00:01:50Z"])

    def test_default_clock_is_used_when_none_is_injected(self):
        import time as _time
        now = int(_time.time())
        got = quota_lib.machine_lines(sections=["zai"],
                                      fetchers=fetchers(zai=lambda: zai_rows(resets=now + 600)))
        self.assertIn("state=ok", got[0][0])
        self.assertNotIn("read_at=-", got[0][0])

    def test_default_fetchers_judge_claude_a_after_b_completes(self):
        """I2 reviewer reproduction: B crosses A's reset but A keeps its completion read_at."""
        home = tempfile.mkdtemp(dir=os.environ["TMPDIR"])
        self.addCleanup(__import__("shutil").rmtree, home, ignore_errors=True)
        old_home = os.environ.get("HOME")
        os.environ["HOME"] = home
        self.addCleanup(lambda: os.environ.__setitem__("HOME", old_home) if old_home
                        else os.environ.pop("HOME", None))
        for d in (".claude", ".claude-b"):
            os.makedirs(os.path.join(home, d))

        def source(config_dir=None):
            return claude_rows(resets=110, account="b" if config_dir else "a")

        with mock.patch.object(quota_lib, "claude_rows", source), \
             mock.patch.object(quota_lib, "claude_liveness", USABLE):
            got = quota_lib.machine_lines(sections=["claude"],
                                          clock=self.clock([100, 120, 120]))
        self.assertIn("read_at=1970-01-01T00:01:40Z", got[0][0])
        self.assertEqual([state for _, state in got], ["expired", "expired"])


class ExitCase(unittest.TestCase):
    def test_all_ok_exits_zero(self):
        got = lines_of()
        self.assertEqual(quota_lib.machine_exit([s for _, s in got]), 0)

    def test_any_not_ok_exits_three(self):
        self.assertEqual(quota_lib.machine_exit(["ok", "stale"]), 3)
        self.assertEqual(quota_lib.machine_exit(["expired"]), 3)
        self.assertEqual(quota_lib.machine_exit(["unknown"]), 3)


class SuccessPathPerLaneCase(unittest.TestCase):
    """FINAL.md finding 6: one `state=ok` per lane, or a crash in a lane's happy path goes unseen."""

    def test_claude_ok(self):
        got = lines_of(sections=["claude"])
        self.assertEqual([s for _, s in got], ["ok"])

    def test_chatgpt_ok_and_never_posts_to_codex_api(self):
        seen = []

        def opener(req, timeout=None):
            seen.append(req.full_url)
            raise AssertionError("no network in a dry run")

        home = tempfile.mkdtemp(dir=os.environ["TMPDIR"])
        self.addCleanup(__import__("shutil").rmtree, home, ignore_errors=True)
        os.makedirs(os.path.join(home, ".codex"))
        with open(os.path.join(home, ".codex", "auth.json"), "w") as f:
            json.dump({"tokens": {"access_token": "tok", "account_id": "acct"}}, f)
        old = os.environ.get("HOME")
        os.environ["HOME"] = home
        self.addCleanup(lambda: os.environ.__setitem__("HOME", old) if old else os.environ.pop("HOME", None))

        class Resp:
            def read(self):
                return json.dumps({"plan_type": "plus", "rate_limit": {
                    "primary_window": {"used_percent": 8, "limit_window_seconds": 18000,
                                       "reset_at": NOW + 600}}}).encode()

            def __enter__(self):
                return self

            def __exit__(self, *a):
                return False

        def counting(req, timeout=None):
            seen.append(req.full_url)
            return Resp()

        rows = quota_lib.codex_machine_rows(quota_lib.codex_usage_data(opener=counting))
        got = lines_of(sections=["chatgpt"], chatgpt=lambda: (rows, "api", NOW))
        self.assertEqual([s for _, s in got], ["ok"])
        self.assertEqual(sum("wham/usage" in u for u in seen), 1)
        self.assertEqual(sum(quota_lib.CODEX_API in u for u in seen), 0)

    def test_kenari_ok(self):
        got = lines_of(sections=["kenari"])
        self.assertEqual([s for _, s in got], ["ok"])

    def test_zai_ok(self):
        got = lines_of(sections=["zai"])
        self.assertEqual([s for _, s in got], ["ok"])


class ClaudePredicateCase(unittest.TestCase):
    def setUp(self):
        self.home = tempfile.mkdtemp(dir=os.environ["TMPDIR"])
        self.addCleanup(__import__("shutil").rmtree, self.home, ignore_errors=True)
        self._old = os.environ.get("HOME")
        os.environ["HOME"] = self.home
        self.addCleanup(lambda: os.environ.__setitem__("HOME", self._old) if self._old
                        else os.environ.pop("HOME", None))

    def accounts(self):
        out = []
        if quota_lib.claude_account_a():
            out.append(("a", claude_rows()))
        if quota_lib.claude_account_b():
            out.append(("b", claude_rows(account="b")))
        return out

    def test_a_only(self):
        os.makedirs(os.path.join(self.home, ".claude"))
        got = lines_of(claude=self.accounts)
        self.assertEqual([l.split()[1] for l, _ in got], ["account=a"])

    def test_b_only(self):
        os.makedirs(os.path.join(self.home, ".claude-b"))
        got = lines_of(claude=self.accounts)
        self.assertEqual([l.split()[1] for l, _ in got], ["account=b"])

    def test_both(self):
        os.makedirs(os.path.join(self.home, ".claude"))
        os.makedirs(os.path.join(self.home, ".claude-b"))
        got = lines_of(claude=self.accounts)
        self.assertEqual([l.split()[1] for l, _ in got], ["account=a", "account=b"])

    def test_none_prints_no_line_and_exits_zero(self):
        got = lines_of(claude=self.accounts)
        self.assertEqual(got, [])
        self.assertEqual(quota_lib.machine_exit([s for _, s in got]), 0)


class ClaudePerAccountFailureCase(unittest.TestCase):
    """Code review round 1 finding 3: each configured account has its own failure boundary.

    One account failing must not skip the other and must not discard the successful rows; the
    `unknown` row names the account (`account=a` / `account=b`), never `account=-`. The fake is the
    module's own free fetcher, so the test exercises `default_fetchers()` wiring, not a stand-in.
    """

    def setUp(self):
        self.home = tempfile.mkdtemp(dir=os.environ["TMPDIR"])
        self.addCleanup(__import__("shutil").rmtree, self.home, ignore_errors=True)
        self._old = os.environ.get("HOME")
        os.environ["HOME"] = self.home
        self.addCleanup(lambda: os.environ.__setitem__("HOME", self._old) if self._old
                        else os.environ.pop("HOME", None))
        self._old_cfg = os.environ.pop("CLAUDE_CONFIG_DIR", None)
        self.addCleanup(lambda: os.environ.__setitem__("CLAUDE_CONFIG_DIR", self._old_cfg)
                        if self._old_cfg else None)
        for d in (".claude", ".claude-b"):
            os.makedirs(os.path.join(self.home, d))
        self.install_liveness()

    def install_liveness(self):
        """R18: a usable fake for the liveness check this class does not exercise."""
        patcher = mock.patch.object(quota_lib, "claude_liveness", USABLE)
        patcher.start()
        self.addCleanup(patcher.stop)

    def install(self, fake):
        """Patch the free fetcher `claude_rows` with a fake that fails or succeeds per account."""
        calls = []

        def wrapper(config_dir=None, **kw):
            calls.append(config_dir)
            return fake(config_dir)
        patcher = mock.patch.object(quota_lib, "claude_rows", wrapper)
        patcher.start()
        self.addCleanup(patcher.stop)
        return calls

    def lines(self):
        return quota_lib.machine_lines(sections=["claude"], now=NOW,
                                       fetchers=quota_lib.default_fetchers(clock=lambda: NOW))

    def test_a_fails_b_still_attempted_and_kept(self):
        calls = self.install(lambda config_dir: (_ for _ in ()).throw(RuntimeError("HTTP 401"))
                             if config_dir is None else claude_rows(account="b"))
        got = self.lines()
        self.assertEqual(calls, [None, "~/.claude-b"])  # a failed, b was still fetched
        self.assertEqual([line.split()[1] for line, _ in got], ["account=a", "account=b"])
        self.assertEqual([state for _, state in got], ["unknown", "ok"])
        self.assertIn("lane=claude account=a window=5h used_pct=-", got[0][0])
        self.assertIn("lane=claude account=b window=5h used_pct=19.0", got[1][0])

    def test_b_fails_a_rows_are_not_discarded(self):
        self.install(lambda config_dir: (_ for _ in ()).throw(RuntimeError("HTTP 401"))
                     if config_dir else claude_rows())
        got = self.lines()
        self.assertEqual([line.split()[1] for line, _ in got], ["account=a", "account=b"])
        self.assertEqual([state for _, state in got], ["ok", "unknown"])
        self.assertIn("used_pct=19.0", got[0][0])
        self.assertIn("lane=claude account=b window=5h used_pct=-", got[1][0])

    def test_both_fail_two_named_unknown_rows(self):
        self.install(lambda config_dir: (_ for _ in ()).throw(RuntimeError("HTTP 500")))
        got = self.lines()
        self.assertEqual([line.split()[1] for line, _ in got], ["account=a", "account=b"])
        self.assertEqual([state for _, state in got], ["unknown", "unknown"])
        self.assertTrue(all("account=-" not in line for line, _ in got))

    def test_both_succeed(self):
        self.install(lambda config_dir: claude_rows(account="b" if config_dir else "a"))
        got = self.lines()
        self.assertEqual([line.split()[1] for line, _ in got], ["account=a", "account=b"])
        self.assertEqual([state for _, state in got], ["ok", "ok"])

    def test_unconfigured_account_is_not_printed(self):
        __import__("shutil").rmtree(os.path.join(self.home, ".claude-b"))
        self.install(lambda config_dir: claude_rows(account="b" if config_dir else "a"))
        got = self.lines()
        self.assertEqual([line.split()[1] for line, _ in got], ["account=a"])


class ClaudeLivenessFilterCase(unittest.TestCase):
    """AC3 (R3, R19): a not-usable account contributes no machine line at all.

    The profile fake answers from the two recorded shapes (`CLAUDE_A`, `CLAUDE_B`) and
    `claude_rows` stays the per-account fake, so a line can only come from the real
    `default_fetchers()` wiring. `liveness` is left at its default, so the R2 cache under the
    temporary `HOME` is the real one.
    """

    def setUp(self):
        self.home = tempfile.mkdtemp(dir=os.environ["TMPDIR"])
        self.addCleanup(__import__("shutil").rmtree, self.home, ignore_errors=True)
        self._old = os.environ.get("HOME")
        os.environ["HOME"] = self.home
        self.addCleanup(lambda: os.environ.__setitem__("HOME", self._old) if self._old
                        else os.environ.pop("HOME", None))
        self._old_cfg = os.environ.pop("CLAUDE_CONFIG_DIR", None)
        self.addCleanup(lambda: os.environ.__setitem__("CLAUDE_CONFIG_DIR", self._old_cfg)
                        if self._old_cfg else None)
        for d in (".claude", ".claude-b"):
            os.makedirs(os.path.join(self.home, d))
        self.t = NOW

    def install(self, fake):
        """Patch the free fetcher `claude_rows`; the fake answers per account, the calls are returned."""
        calls = []

        def wrapper(config_dir=None, **kw):
            calls.append(config_dir)
            return fake(config_dir)
        patcher = mock.patch.object(quota_lib, "claude_rows", wrapper)
        patcher.start()
        self.addCleanup(patcher.stop)
        return calls

    def profile(self, fake):
        """Patch the liveness reader; returns the config dirs it was handed."""
        calls = []

        def wrapper(config_dir=None, **kw):
            calls.append(config_dir)
            return fake(config_dir)
        patcher = mock.patch.object(quota_lib, "claude_profile_data", wrapper)
        patcher.start()
        self.addCleanup(patcher.stop)
        return calls

    def lines(self, **kw):
        clock = lambda: self.t
        return quota_lib.machine_lines(sections=["claude"], clock=clock,
                                       fetchers=quota_lib.default_fetchers(clock=clock, **kw))

    @staticmethod
    def accounts(lines):
        return [line.split()[1] for line, _ in lines]

    def test_not_usable_b_prints_only_a_lines_exit_0(self):
        self.install(lambda config_dir: claude_rows(account="b" if config_dir else "a"))
        self.profile(lambda config_dir: CLAUDE_A if config_dir is None else CLAUDE_B)
        got = self.lines()
        self.assertTrue(got)
        self.assertEqual(set(self.accounts(got)), {"account=a"})
        self.assertEqual(quota_lib.machine_exit([state for _, state in got]), 0)

    def test_not_usable_b_with_failing_usage_prints_no_b_line(self):
        self.install(lambda config_dir: (_ for _ in ()).throw(urllib.error.URLError("down"))
                     if config_dir else claude_rows())
        self.profile(lambda config_dir: CLAUDE_A if config_dir is None else CLAUDE_B)
        got = self.lines()
        self.assertTrue(got)
        self.assertNotIn("account=b", "\n".join(line for line, _ in got))

    def test_b_returns_when_the_check_answers_usable(self):
        self.install(lambda config_dir: claude_rows(account="b" if config_dir else "a"))
        answer = {"verdict": CLAUDE_B}
        self.profile(lambda config_dir: CLAUDE_A if config_dir is None else answer["verdict"])
        self.assertEqual(set(self.accounts(self.lines())), {"account=a"})
        answer["verdict"] = CLAUDE_A
        self.t = NOW + quota_lib.LIVENESS_TTL
        self.assertIn("account=b", self.accounts(self.lines()))

    def test_no_answer_and_no_cache_prints_b_as_today(self):
        self.install(lambda config_dir: claude_rows(account="b" if config_dir else "a"))

        def reader(config_dir):
            if config_dir is None:
                return CLAUDE_A
            raise urllib.error.URLError("down")

        self.profile(reader)
        got = self.lines()
        self.assertIn("account=b", self.accounts(got))
        self.assertEqual(got, self.lines(liveness=USABLE))

    def test_fresh_cache_entry_skips_the_reader(self):
        path = quota_lib.liveness_path()
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w") as f:
            json.dump({"claude:b": {"usable": False, "reason": "subscription_status=canceled",
                                     "checked_at": NOW - 10}}, f)
        self.install(lambda config_dir: claude_rows(account="b" if config_dir else "a"))
        seen = self.profile(lambda config_dir: CLAUDE_A)
        got = self.lines()
        self.assertNotIn("~/.claude-b", seen)
        self.assertNotIn("account=b", self.accounts(got))


CLAUDE_USAGE_PAYLOAD = {
    "five_hour": {"utilization": 19.0, "resets_at": "2026-10-18T11:30:00Z"},
    "seven_day": {"utilization": 41.0, "resets_at": "2026-10-22T09:00:00Z"},
}


class ReasonVocabularyCase(unittest.TestCase):
    """Code review round 1 finding 6: `reason` is one token from a fixed vocabulary.

    Machine mode used to print `str(exception)`, so a pasted multi-line key made stdlib header
    validation quote the whole credential into the output, and an embedded quote or newline broke
    the one-token/one-line grammar.
    """

    def line_for(self, exc):
        got = quota_lib.machine_lines(sections=["zai"], now=NOW,
                                      fetchers={"zai": lambda: (_ for _ in ()).throw(exc)})
        self.assertEqual(len(got), 1)
        return got[0][0]

    def reason_of_line(self, line):
        token = line.split(" reason=", 1)[1]
        self.assertEqual(len(line.splitlines()), 1)
        return token

    def test_http_code_is_the_only_parameterised_token(self):
        line = self.line_for(RuntimeError("HTTP 429"))
        # spec §5: a reason with a space is quoted, so the row stays one token per key.
        self.assertEqual(self.reason_of_line(line), '"HTTP 429"')

    def test_arbitrary_exception_text_never_reaches_the_output(self):
        sentinel = "ZAI-SECRET-SENTINEL-7d2e"
        for exc in (RuntimeError(f"Invalid header value b'{sentinel}\\nsecond-line'"),
                    ValueError(f'boom "{sentinel}"'),
                    OSError(f"failed for {sentinel}"),
                    KeyError(sentinel)):
            with self.subTest(exc=type(exc).__name__):
                line = self.line_for(exc)
                self.assertNotIn(sentinel, line)
                token = self.reason_of_line(line)
                self.assertIn(token, quota_lib.REASONS + ("HTTP 429",), token)

    def test_embedded_newline_and_quotes_stay_one_physical_line(self):
        line = self.line_for(RuntimeError('a "quoted"\nsecond line\ttab\\slash'))
        self.assertEqual(len(line.splitlines()), 1, line)
        self.assertNotIn("\n", line)
        self.assertNotIn("\t", line)
        self.assertRegex(line, r" reason=[^\s]+$")

    def test_vocabulary_maps_each_failure_class(self):
        self.assertEqual(quota_lib.reason_of(TimeoutError("timed out")), "timeout")
        self.assertEqual(quota_lib.reason_of(urllib.error.URLError("dns")), "network")
        self.assertEqual(quota_lib.reason_of(FileNotFoundError("no key file")), "config")
        self.assertEqual(quota_lib.reason_of(ValueError("bad json")), "parse")
        self.assertEqual(quota_lib.reason_of(quota_lib.QuotaError("no windows")), "parse")
        self.assertEqual(quota_lib.reason_of(quota_lib.QuotaError("x", reason="no-key")), "no-key")
        self.assertEqual(quota_lib.reason_of(RuntimeError("HTTP 500")), "HTTP 500")
        self.assertEqual(quota_lib.reason_of(RuntimeError("HTTP 429")), "HTTP 429")
        self.assertEqual(quota_lib.reason_of(RuntimeError("something odd")), "error")

    def test_rate_limited_maps_to_http_429(self):
        self.assertEqual(quota_lib.reason_of(quota_lib.RateLimited("claude usage HTTP 429")), "HTTP 429")

    def test_reason_token_is_exactly_one_token(self):
        import shlex
        self.assertEqual(quota_lib.reason_token("HTTP 429"), '"HTTP 429"')
        self.assertEqual(quota_lib.reason_token("parse"), "parse")
        self.assertEqual(quota_lib.reason_token('a"b'), '"a\\"b"')
        self.assertEqual(quota_lib.reason_token("a\nb"), '"a\\nb"')
        for raw in ("x y", 'a"b', "a\nb", "a\tb", "a\\b", "HTTP 429"):
            token = quota_lib.reason_token(raw)
            self.assertNotIn("\n", token)
            self.assertNotIn("\t", token)
            # exactly one shell word: a quoted reason with spaces stays a single token
            self.assertEqual(len(shlex.split(token)), 1, token)

    def test_secret_test_uses_a_real_key_bearing_failure_path(self):
        """The reviewer's case: a synthetic multi-line key through real stdlib header construction.

        No `ZAI_QUOTA_JSON` seam: the key file under a temporary HOME is read, the key becomes the
        `Authorization` header, stdlib header validation raises `ValueError` quoting the whole
        credential, and that ValueError never reaches stdout or stderr. No connection is made.
        """
        sentinel = "REVIEW-FAKE-SECRET-ONLY"
        home = tempfile.mkdtemp(dir=os.environ["TMPDIR"])
        self.addCleanup(__import__("shutil").rmtree, home, ignore_errors=True)
        key_path = os.path.join(home, "Backups", "omniroute", "keys", "zai-codex.key")
        os.makedirs(os.path.dirname(key_path))
        with open(key_path, "w") as f:
            f.write(sentinel + "\nsecond-line\n")
        env = {**os.environ, "CAPACITY_SECTIONS": "zai", "HOME": home}
        env.pop("ZAI_QUOTA_JSON", None)
        proc = subprocess.run([sys.executable, LIB, "--once", "--machine"],
                              stdin=subprocess.DEVNULL, capture_output=True, text=True,
                              cwd=REPO_ROOT, env=env)
        self.assertNotIn(sentinel, proc.stdout + proc.stderr)
        self.assertNotIn("second-line", proc.stdout + proc.stderr)
        self.assertIn("state=unknown", proc.stdout)
        self.assertEqual(proc.returncode, 3, proc.stdout + proc.stderr)
        self.assertEqual(len(proc.stdout.splitlines()), 1, proc.stdout)

    def test_multi_line_key_is_absent_from_stderr_too(self):
        sentinel = "REVIEW-FAKE-SECRET-ONLY-B"
        home = tempfile.mkdtemp(dir=os.environ["TMPDIR"])
        self.addCleanup(__import__("shutil").rmtree, home, ignore_errors=True)
        key_path = os.path.join(home, ".config", "opencode",
                                os.path.basename(quota_lib.KENARI_KEY))
        os.makedirs(os.path.dirname(key_path))
        with open(key_path, "w") as f:
            f.write(sentinel + "\nsecond-line\n")
        env = {**os.environ, "CAPACITY_SECTIONS": "kenari", "HOME": home}
        env.pop("KENARI_SEAM_JSON", None)
        proc = subprocess.run([sys.executable, LIB, "--once", "--machine"],
                              stdin=subprocess.DEVNULL, capture_output=True, text=True,
                              cwd=REPO_ROOT, env=env)
        self.assertNotIn(sentinel, proc.stdout + proc.stderr)
        self.assertEqual(proc.returncode, 3, proc.stdout + proc.stderr)


def run_lib(sections, json_path=None, extra_env=None):
    env = {**os.environ, "CAPACITY_SECTIONS": sections}
    env.pop("ZAI_QUOTA_JSON", None)
    if json_path is not None:
        env["ZAI_QUOTA_JSON"] = json_path
    env.update(extra_env or {})
    proc = subprocess.run([sys.executable, LIB, "--once", "--machine"], stdin=subprocess.DEVNULL,
                          capture_output=True, text=True, cwd=REPO_ROOT, env=env)
    return proc.returncode, proc.stdout, proc.stderr


class SubprocessCase(unittest.TestCase):
    def test_zai_fixture_is_ok_exit_zero(self):
        rc, out, err = run_lib("zai", ZAI_FIXTURE)
        self.assertEqual(rc, 0, out + err)
        self.assertIn("lane=zai", out)
        self.assertIn("state=ok", out)

    def test_missing_fixture_is_unknown_exit_three(self):
        missing = os.path.join(tempfile.mkdtemp(dir=os.environ["TMPDIR"]), "nope.json")
        rc, out, err = run_lib("zai", missing)
        self.assertEqual(rc, 3, out + err)
        self.assertIn("state=unknown", out)
        self.assertIn("reason=", out)

    def test_unknown_section_exits_two(self):
        rc, out, err = run_lib("zai,bogus", ZAI_FIXTURE)
        self.assertEqual(rc, 2, out + err)
        self.assertEqual(out, "")

    def test_space_and_empty_elements_dispatch_twice(self):
        """`zai, ,zai` is two elements: two dispatches, two rows each (the fixture has two windows)."""
        rc, out, err = run_lib("zai, ,zai", ZAI_FIXTURE)
        self.assertEqual(rc, 0, out + err)
        self.assertEqual(out.count("lane=zai"), 4)

    def test_only_separators_exits_two(self):
        rc, out, err = run_lib(",", ZAI_FIXTURE)
        self.assertEqual(rc, 2, out + err)

    def test_wrapper_sh_capacity_machine_ok(self):
        """butir-3a: `capacity.sh` tetap `.sh` tipis yang dipanggil via `sh` — jalur resmi
        pm-preflight (`sh scripts/capacity.sh --machine`), bukan python3 langsung."""
        env = {**os.environ, "CAPACITY_SECTIONS": "zai", "ZAI_QUOTA_JSON": ZAI_FIXTURE}
        proc = subprocess.run(["sh", os.path.join(REPO_ROOT, "scripts", "capacity.sh"), "--machine"],
                              stdin=subprocess.DEVNULL, capture_output=True, text=True,
                              cwd=REPO_ROOT, env=env)
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        self.assertIn("lane=zai", proc.stdout)
        self.assertIn("state=ok", proc.stdout)


class SectionMappingCase(unittest.TestCase):
    def test_codex_section_prints_lane_chatgpt(self):
        got = lines_of(sections=["codex"])
        self.assertTrue(got[0][0].startswith("lane=chatgpt "))

    def test_chatgpt_alias_accepted(self):
        got = lines_of(sections=["chatgpt"])
        self.assertTrue(got[0][0].startswith("lane=chatgpt "))

    def test_filter_selects_only_zai(self):
        got = lines_of(sections=["zai"])
        self.assertEqual([l.split()[0] for l, _ in got], ["lane=zai"])

    def test_claude_primary_account_has_no_config_dir(self):
        """Account `a` is read with CLAUDE_CONFIG_DIR unset (PM probe 19:57 WIB)."""
        old = os.environ.pop("CLAUDE_CONFIG_DIR", None)
        self.addCleanup(lambda: os.environ.__setitem__("CLAUDE_CONFIG_DIR", old) if old else None)
        got = lines_of(sections=["claude"])
        self.assertEqual([s for _, s in got], ["ok"])

    def test_decimal_dot_and_iso_z(self):
        line, _ = lines_of(sections=["claude"])[0]
        self.assertRegex(line, r"used_pct=\d+\.\d+ ")
        self.assertRegex(line, r"resets=\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z ")


class QuotaCallerShapeCase(unittest.TestCase):
    """`scripts/quota:534` unpacks the rollout's 4-tuples; a 3-tuple would raise ValueError there."""

    def test_codex_probe_call_still_unpacks_four_tuples(self):
        from importlib.machinery import SourceFileLoader
        import importlib.util
        path = os.path.join(REPO_ROOT, "scripts", "quota")
        loader = SourceFileLoader("quota_for_probe", path)
        mod = importlib.util.module_from_spec(importlib.util.spec_from_loader("quota_for_probe", loader))
        loader.exec_module(mod)
        mod.fetch_codex_api = lambda: (_ for _ in ()).throw(RuntimeError("no api in a dry run"))
        mod.fetch_codex_rollout = lambda: ("Plus", [("5hr", 12.5, None, "data 10-18 08:00"),
                                                    ("1wk", 50.0, None, "data 10-18 08:00")])
        plan, rows = mod.codex_probe_call()
        self.assertEqual(plan, "Plus")
        self.assertEqual(rows, [("5hr", 12.5, None), ("1wk", 50.0, None)])


class DesignReviewRegressionCase(unittest.TestCase):
    """Required change 3: real wrapper I1 payloads and I2 cross-lane judging."""

    def test_kenari_missing_measurements_reach_unknown_through_capacity_wrapper(self):
        cases = [("empty", {}), ("used-missing", {"remaining_rp": 10}),
                 ("remaining-missing", {"used_rp": 0}), ("used-null", {"used_rp": None, "remaining_rp": 10}),
                 ("remaining-null", {"used_rp": 0, "remaining_rp": None}),
                 ("used-bool", {"used_rp": True, "remaining_rp": 10}),
                 ("remaining-bool", {"used_rp": 0, "remaining_rp": True}),
                 ("used-text", {"used_rp": "x", "remaining_rp": 10}),
                 ("remaining-text", {"used_rp": 0, "remaining_rp": "x"}),
                 ("used-nan", {"used_rp": float("nan"), "remaining_rp": 10}),
                 ("remaining-nan", {"used_rp": 0, "remaining_rp": float("nan")}),
                 ("zero-denominator", {"used_rp": 0, "remaining_rp": 0})]
        with tempfile.TemporaryDirectory(dir=os.environ["TMPDIR"]) as tmp:
            path = os.path.join(tmp, "kenari.json")
            for name, window in cases:
                with self.subTest(case=name):
                    with open(path, "w") as f:
                        json.dump({"plan": {"windows": {"week": window}}}, f)
                    env = {**os.environ, "CAPACITY_SECTIONS": "kenari", "KENARI_SEAM_JSON": path}
                    proc = subprocess.run(["sh", os.path.join(REPO_ROOT, "scripts", "capacity.sh"), "--machine"],
                                          stdin=subprocess.DEVNULL, capture_output=True, text=True,
                                          cwd=REPO_ROOT, env=env)
                    self.assertEqual(proc.returncode, 3, proc.stdout + proc.stderr)
                    self.assertIn("lane=kenari", proc.stdout)
                    self.assertIn("state=unknown reason=parse", proc.stdout)
                    self.assertEqual(proc.stderr, "")

    def test_later_lane_fetch_is_the_judging_boundary_for_every_row(self):
        tick = iter([100, 120, 120])
        got = quota_lib.machine_lines(sections=["kenari", "zai"], clock=lambda: next(tick),
                                      fetchers=fetchers(kenari=lambda: kenari_rows(resets=110),
                                                        zai=lambda: zai_rows(resets=200)))
        self.assertEqual([state for _, state in got], ["expired", "ok"])
        self.assertIn("read_at=1970-01-01T00:01:40Z", got[0][0])


class RequiredMeasurementDefaultWiringCase(unittest.TestCase):
    """Round-3 I1: present invalid windows fail through real default_fetchers wiring."""

    BAD = ("missing", None, True, False, "x", float("nan"), float("inf"))

    def setUp(self):
        self.home = tempfile.mkdtemp(dir=os.environ["TMPDIR"])
        self.addCleanup(__import__("shutil").rmtree, self.home, ignore_errors=True)
        self.old_home = os.environ.get("HOME")
        os.environ["HOME"] = self.home
        self.addCleanup(lambda: os.environ.__setitem__("HOME", self.old_home)
                        if self.old_home is not None else os.environ.pop("HOME", None))
        os.makedirs(os.path.join(self.home, ".claude"))
        os.makedirs(os.path.join(self.home, ".claude-b"))
        patcher = mock.patch.object(quota_lib, "claude_liveness", USABLE)
        patcher.start()
        self.addCleanup(patcher.stop)

    @staticmethod
    def clock():
        return NOW

    def machine(self, sections):
        return quota_lib.machine_lines(sections=sections, clock=self.clock,
                                       fetchers=quota_lib.default_fetchers(clock=self.clock))

    def test_claude_present_invalid_utilization_fails_each_account(self):
        for bad in self.BAD:
            with self.subTest(bad=repr(bad)):
                payload = {"five_hour": {"utilization": 19, "resets_at": "2026-10-18T12:00:00Z"},
                           "seven_day": {"resets_at": "2026-10-22T09:00:00Z"}}
                if bad != "missing":
                    payload["seven_day"]["utilization"] = bad
                with mock.patch.object(quota_lib, "claude_usage_data", return_value=payload):
                    lines = self.machine(["claude"])
                self.assertEqual([state for _, state in lines], ["unknown", "unknown"])
                self.assertTrue(all("reason=parse" in line for line, _ in lines))
        payload = {"five_hour": {"utilization": 0, "resets_at": "2026-10-18T12:00:00Z"}}
        with mock.patch.object(quota_lib, "claude_usage_data", return_value=payload):
            self.assertEqual([s for _, s in self.machine(["claude"])], ["ok", "ok"])

    def test_chatgpt_api_present_invalid_window_uses_rollout_fallback(self):
        for key in ("primary_window", "secondary_window"):
            for bad in self.BAD:
                with self.subTest(window=key, bad=repr(bad)):
                    window = {"used_percent": 19, "reset_at": NOW + 600}
                    if bad == "missing":
                        window = {"reset_at": NOW + 600}
                    else:
                        window["used_percent"] = bad
                    data = {"rate_limit": {key: window}}
                    with mock.patch.object(quota_lib, "codex_usage_data", return_value=data), \
                         mock.patch.object(quota_lib, "codex_rollout_machine",
                                           return_value=(chatgpt_rows(), NOW - 10)):
                        lines = self.machine(["chatgpt"])
                    self.assertEqual([s for _, s in lines], ["stale"])
                    self.assertIn("source=rollout", lines[0][0])
        data = {"rate_limit": {"primary_window": {"used_percent": 0, "reset_at": NOW + 600}}}
        with mock.patch.object(quota_lib, "codex_usage_data", return_value=data):
            self.assertEqual([s for _, s in self.machine(["chatgpt"])], ["ok"])

    def test_actual_rollout_fallback_rejects_invalid_measurements(self):
        session = os.path.join(self.home, ".codex", "sessions", "2026", "10", "19")
        os.makedirs(session)
        path = os.path.join(session, "rollout-test.jsonl")
        for bad in self.BAD:
            with self.subTest(bad=repr(bad)):
                primary = {"window_minutes": 300, "resets_at": NOW + 600}
                if bad != "missing":
                    primary["used_percent"] = bad
                with open(path, "w") as f:
                    f.write(json.dumps({"payload": {"rate_limits": {"primary": primary}}}) + "\n")
                os.utime(path, (NOW - 10, NOW - 10))
                with mock.patch.object(quota_lib, "codex_usage_data", side_effect=RuntimeError("api down")):
                    lines = self.machine(["chatgpt"])
                self.assertEqual([s for _, s in lines], ["unknown"])
                self.assertIn("reason=parse", lines[0][0])
        with open(path, "w") as f:
            f.write(json.dumps({"payload": {"rate_limits": {"primary": {
                "window_minutes": 300, "used_percent": 0, "resets_at": NOW + 600}}}}) + "\n")
        os.utime(path, (NOW - 10, NOW - 10))
        with mock.patch.object(quota_lib, "codex_usage_data", side_effect=RuntimeError("api down")):
            lines = self.machine(["chatgpt"])
        self.assertEqual([s for _, s in lines], ["stale"])
        self.assertIn("used_pct=0.0", lines[0][0])

    # --- round-4 findings 14 and 16 ------------------------------------------------

    def rollout(self, name, records, age=10):
        session = os.path.join(self.home, ".codex", "sessions", "2026", "10", "19")
        os.makedirs(session, exist_ok=True)
        path = os.path.join(session, name)
        with open(path, "w") as f:
            for record in records:
                f.write(json.dumps(record) + "\n")
        os.utime(path, (NOW - age, NOW - age))
        return path

    @staticmethod
    def limits(primary=..., secondary=...):
        rate_limits = {"plan_type": "plus"}
        if primary is not ...:
            rate_limits["primary"] = primary
        if secondary is not ...:
            rate_limits["secondary"] = secondary
        return {"payload": {"rate_limits": rate_limits}}

    def test_rollout_null_or_zero_duration_keeps_canonical_window(self):
        """Finding 16: an explicit null/zero `window_minutes` still means 5h/1wk."""
        for duration in (None, 0):
            for window in ("primary", "secondary"):
                with self.subTest(duration=duration, window=window):
                    windows = {"primary": {"used_percent": 19.0, "window_minutes": 300,
                                           "resets_at": NOW + 600}}
                    if window == "secondary":
                        # A primary-absent record is not a rate-limits row; keep a valid
                        # primary and vary only the secondary's duration metadata.
                        windows["secondary"] = {"used_percent": 20.0,
                                                "window_minutes": duration,
                                                "resets_at": NOW + 600}
                    else:
                        windows["primary"]["window_minutes"] = duration
                    record = self.limits(**windows)
                    self.rollout("rollout-canonical.jsonl", [record])
                    with mock.patch.object(quota_lib, "codex_usage_data",
                                           side_effect=RuntimeError("api down")):
                        lines = self.machine(["chatgpt"])
                    expected = "5h" if window == "primary" else "1wk"
                    self.assertEqual([s for _, s in lines], ["stale"] * len(windows))
                    self.assertTrue(any(f"window={expected} " in line for line, _ in lines),
                                    [line for line, _ in lines])
                    self.assertFalse(any("window=?" in line for line, _ in lines))

    def test_rollout_present_empty_or_null_primary_is_a_parse_failure(self):
        """Finding 14: a PRESENT unusable primary fails the file, it is not skipped."""
        for primary in ({}, None):
            with self.subTest(primary=primary):
                self.rollout("rollout-present-bad.jsonl", [self.limits(primary=primary)])
                with mock.patch.object(quota_lib, "codex_usage_data",
                                       side_effect=RuntimeError("api down")):
                    lines = self.machine(["chatgpt"])
                self.assertEqual([s for _, s in lines], ["unknown"])
                self.assertIn("reason=parse", lines[0][0])

    def test_rollout_valid_record_then_malformed_is_rejected_not_reused(self):
        """Finding 14: a good record followed by a malformed one must not win silently."""
        good = self.limits(primary={"used_percent": 19.0, "window_minutes": 300,
                                    "resets_at": NOW + 600})
        self.rollout("rollout-valid-then-bad.jsonl", [good, self.limits(primary={})])
        with mock.patch.object(quota_lib, "codex_usage_data", side_effect=RuntimeError("api down")):
            lines = self.machine(["chatgpt"])
        self.assertEqual([s for _, s in lines], ["unknown"])
        self.assertIn("reason=parse", lines[0][0])

    def test_rollout_malformed_file_falls_back_to_older_valid_file(self):
        """Finding 14: a rejected file leaves older files eligible."""
        self.rollout("rollout-bad-newest.jsonl", [self.limits(primary={})], age=5)
        self.rollout("rollout-good-older.jsonl",
                     [self.limits(primary={"used_percent": 5.0, "window_minutes": 300,
                                           "resets_at": NOW + 600})], age=60)
        with mock.patch.object(quota_lib, "codex_usage_data", side_effect=RuntimeError("api down")):
            lines = self.machine(["chatgpt"])
        self.assertEqual([s for _, s in lines], ["stale"])
        self.assertIn("used_pct=5.0", lines[0][0])

    def test_api_parse_failure_with_no_rollout_keeps_parse_reason(self):
        """Finding 14: an empty rollout dir must not replace an API parse failure."""
        data = {"rate_limit": {"primary_window": {"used_percent": "junk",
                                                  "limit_window_seconds": 18000}}}
        with mock.patch.object(quota_lib, "codex_usage_data", return_value=data):
            lines = self.machine(["chatgpt"])
        self.assertEqual([s for _, s in lines], ["unknown"])
        self.assertIn("reason=parse", lines[0][0])


if __name__ == "__main__":
    unittest.main()
