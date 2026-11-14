"""Human mode of `scripts/capacity.sh`: frozen output (spec §6) under malformed provider payloads.

`tests/test_capacity.py` stays untouched (eleven frozen tests). These are the contract tests the
code-review round 1 findings need: an empty/error payload is a lane failure, so the frozen Z.ai
error line appears exactly once and the other sections keep only their heading, with exit 0.
Every test injects a fixture; no test reaches a provider.
"""
import json
import os
import subprocess
import tempfile
import unittest

from scripts import quota_lib

REPO_ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SCRIPT = os.path.join(REPO_ROOT, "scripts", "capacity.sh")
FIXTURES = os.path.join(REPO_ROOT, "tests", "fixtures")

ZAI_HEADING = "== Z.ai GLM Coding Plan"
KENARI_HEADING = "== kenari (Studio)"


def run_capacity(sections, env_extra=None, home=None):
    """Run the real wrapper once; return (returncode, stdout, stderr)."""
    env = dict(os.environ)
    env["CAPACITY_SECTIONS"] = sections
    env.pop("ZAI_QUOTA_JSON", None)
    env.pop("KENARI_SEAM_JSON", None)
    env.update(env_extra or {})
    if home is not None:
        env["HOME"] = home
    proc = subprocess.run(["sh", SCRIPT], stdin=subprocess.DEVNULL, capture_output=True,
                          text=True, env=env, cwd=REPO_ROOT)
    return proc.returncode, proc.stdout, proc.stderr


def fixture(name):
    return os.path.join(FIXTURES, name)


class ZaiHumanFailureCase(unittest.TestCase):
    def test_empty_payload_prints_one_error_line_and_exits_zero(self):
        rc, out, err = run_capacity("zai", {"ZAI_QUOTA_JSON": fixture("zai-quota-empty.json")})
        self.assertEqual((rc, err), (0, ""), out + err)
        self.assertEqual(out.splitlines(), [ZAI_HEADING, "Z.ai: quota unavailable"])

    def test_api_error_payload_prints_one_error_line(self):
        rc, out, err = run_capacity("zai", {"ZAI_QUOTA_JSON": fixture("zai-quota-error.json")})
        self.assertEqual((rc, err), (0, ""), out + err)
        self.assertEqual(out.splitlines(), [ZAI_HEADING, "Z.ai: quota unavailable"])

    def test_missing_values_never_print_a_fabricated_row(self):
        rc, out, err = run_capacity("zai", {"ZAI_QUOTA_JSON": fixture("zai-quota-missing-values.json")})
        self.assertEqual((rc, err), (0, ""), out + err)
        self.assertEqual([line for line in out.splitlines() if line.startswith("glm-")], [])
        self.assertEqual([line for line in out.splitlines() if line.startswith("Z.ai:")],
                         ["Z.ai: quota unavailable"])


class KenariHumanFailureCase(unittest.TestCase):
    def test_empty_payload_prints_heading_only(self):
        rc, out, err = run_capacity("kenari", {"KENARI_SEAM_JSON": fixture("kenari-quota-empty.json")})
        self.assertEqual((rc, err), (0, ""), out + err)
        self.assertEqual(out.splitlines(), [KENARI_HEADING])


class MachineModeEmptyPayloadCase(unittest.TestCase):
    """The same payloads in machine mode: an `unknown` row with `-` values and exit 3."""

    def run_machine(self, sections, env_extra):
        env = dict(os.environ)
        env["CAPACITY_SECTIONS"] = sections
        env.pop("ZAI_QUOTA_JSON", None)
        env.pop("KENARI_SEAM_JSON", None)
        env.update(env_extra)
        proc = subprocess.run(["sh", SCRIPT, "--machine"], stdin=subprocess.DEVNULL,
                              capture_output=True, text=True, env=env, cwd=REPO_ROOT)
        return proc.returncode, proc.stdout, proc.stderr

    def test_zai_empty_payload_is_unknown_exit_three(self):
        rc, out, err = self.run_machine("zai", {"ZAI_QUOTA_JSON": fixture("zai-quota-empty.json")})
        self.assertEqual(rc, 3, out + err)
        self.assertEqual(len(out.splitlines()), 1, out)
        self.assertEqual(out.splitlines()[0],
                         "lane=zai account=- window=5h used=- limit=- resets=- read_at=- "
                         "source=- state=unknown reason=parse")

    def test_zai_error_payload_is_unknown_exit_three(self):
        rc, out, err = self.run_machine("zai", {"ZAI_QUOTA_JSON": fixture("zai-quota-error.json")})
        self.assertEqual(rc, 3, out + err)
        self.assertIn("state=unknown", out)
        self.assertIn("used=- limit=-", out)
        self.assertIn("reason=parse", out)

    def test_zai_missing_values_is_unknown_exit_three(self):
        rc, out, err = self.run_machine("zai", {"ZAI_QUOTA_JSON": fixture("zai-quota-missing-values.json")})
        self.assertEqual(rc, 3, out + err)
        self.assertIn("used=- limit=-", out)
        self.assertNotIn("used=0 limit=0", out)

    def test_kenari_empty_payload_is_unknown_exit_three(self):
        rc, out, err = self.run_machine("kenari", {"KENARI_SEAM_JSON": fixture("kenari-quota-empty.json")})
        self.assertEqual(rc, 3, out + err)
        self.assertIn("lane=kenari account=-", out)
        self.assertIn("state=unknown", out)
        self.assertIn("used_pct=- remaining_rp=-", out)


class MachineCliDispatchCase(unittest.TestCase):
    """The reviewer's exact case: `main()` with a `{"code":401,...}` fixture."""

    def run_lib(self, argv, env_extra):
        env = dict(os.environ)
        env.pop("ZAI_QUOTA_JSON", None)
        env.update(env_extra)
        proc = subprocess.run([os.sys.executable, os.path.join(REPO_ROOT, "scripts", "quota_lib.py")]
                              + argv, stdin=subprocess.DEVNULL, capture_output=True, text=True,
                              env=env, cwd=REPO_ROOT)
        return proc.returncode, proc.stdout, proc.stderr

    def test_machine_dispatch_prints_unknown_row(self):
        rc, out, err = self.run_lib(["--once", "--machine"],
                                    {"CAPACITY_SECTIONS": "zai",
                                     "ZAI_QUOTA_JSON": fixture("zai-quota-error.json")})
        self.assertEqual(rc, 3, out + err)
        self.assertEqual(len(out.splitlines()), 1, out)
        self.assertIn("state=unknown", out)

    def test_human_dispatch_prints_the_frozen_error_line(self):
        rc, out, err = self.run_lib(["--once"],
                                    {"CAPACITY_SECTIONS": "zai",
                                     "ZAI_QUOTA_JSON": fixture("zai-quota-error.json")})
        self.assertEqual((rc, err), (0, ""), out + err)
        self.assertEqual(out.splitlines(), [ZAI_HEADING, "Z.ai: quota unavailable"])


class WrapperContainmentCase(unittest.TestCase):
    """Code review round 1 finding 5: the real `sh scripts/capacity.sh` wrapper never tracebacks.

    Human fixture: a Codex rollout whose secondary reset is null, followed by a valid Z.ai
    section. Machine fixture: a valid numeric quota value whose reset is an out-of-range epoch.
    """

    def setUp(self):
        self.tmp = tempfile.mkdtemp(dir=os.environ["TMPDIR"])
        self.addCleanup(__import__("shutil").rmtree, self.tmp, ignore_errors=True)
        self.home = os.path.join(self.tmp, "home")
        sessions = os.path.join(self.home, ".codex", "sessions", "2026", "10", "18")
        os.makedirs(sessions)
        self.rollout = os.path.join(sessions, "rollout-2026-10-18T08-00-00.jsonl")
        with open(self.rollout, "w") as f:
            f.write(json.dumps({"payload": {"rate_limits": {
                "plan_type": "plus",
                "primary": {"used_percent": 12.5, "window_minutes": 300, "resets_at": 1790657849},
                "secondary": {"used_percent": 50, "window_minutes": 10080,
                              "resets_at": None}}}}) + "\n")
        os.utime(self.rollout, (1790657850, 1790657850))

    def test_human_wrapper_survives_a_null_reset_and_continues(self):
        rc, out, err = run_capacity("chatgpt,zai", {"ZAI_QUOTA_JSON": fixture("zai-quota-null-and-missing.json")},
                                    home=self.home)
        self.assertEqual((rc, err), (0, ""), out + err)
        lines = out.splitlines()
        self.assertEqual(lines[0], "== ChatGPT (Codex)")
        self.assertIn(ZAI_HEADING, lines)
        self.assertEqual(len([line for line in lines if line.startswith("glm-")]), 2, out)

    def test_machine_wrapper_survives_an_out_of_range_reset(self):
        path = os.path.join(self.tmp, "zai-bad-reset.json")
        with open(path, "w") as f:
            json.dump({"code": 200, "data": {"level": "glm-coding-plan", "limits": [
                {"unit": 3, "number": 5, "usage": 1000, "currentValue": 100,
                 "percentage": 10, "nextResetTime": 10 ** 18}]}}, f)
        env = {**os.environ, "CAPACITY_SECTIONS": "zai", "ZAI_QUOTA_JSON": path}
        env.pop("KENARI_SEAM_JSON", None)
        proc = subprocess.run(["sh", SCRIPT, "--machine"], stdin=subprocess.DEVNULL,
                              capture_output=True, text=True, env=env, cwd=REPO_ROOT)
        self.assertEqual(proc.returncode, 3, proc.stdout + proc.stderr)
        self.assertEqual(proc.stderr, "")
        self.assertEqual(len(proc.stdout.splitlines()), 1, proc.stdout)
        self.assertIn("state=unknown", proc.stdout)
        self.assertIn("reason=parse", proc.stdout)


class LaneRenderContainmentCase(unittest.TestCase):
    """A parse or render error in one lane must not suppress later lanes or escape the contract."""

    def test_machine_parse_error_still_prints_later_lanes(self):
        bad_payload = {"plan": {"name": "Studio", "windows": {
            "month": {"used_rp": 1, "remaining_rp": 1,
                      "resets_at": "999999999999-01-01T00:00:00Z"}}}}
        good = [{"window": "5h", "used": 1, "limit": 10, "resets_epoch": None,
                 "level": "glm-coding-plan", "unit": 3, "percentage": 10}]
        got = quota_lib.machine_lines(
            sections=["kenari", "zai"], now=1792322400,
            fetchers={"kenari": lambda: quota_lib.kenari_machine_rows(bad_payload),
                      "zai": lambda: good})
        self.assertEqual([state for _, state in got], ["unknown", "ok"])
        self.assertIn("lane=kenari account=- window=5h used_pct=- remaining_rp=-", got[0][0])
        self.assertIn("lane=zai account=- window=5h used=1 limit=10", got[1][0])

    def test_machine_render_error_is_contained_as_unknown(self):
        """A row the renderer cannot format is that lane's failure, not a traceback."""
        bad = [{"window": "5h", "pct": "not-a-number", "resets_epoch": None, "account": "a"}]
        got = quota_lib.machine_lines(sections=["claude"], now=1792322400,
                                      fetchers={"claude": lambda: [("a", bad)]})
        self.assertEqual([state for _, state in got], ["unknown"])
        self.assertIn("lane=claude account=a window=5h used_pct=-", got[0][0])

    def test_machine_render_error_keeps_the_other_account(self):
        bad = [{"window": "5h", "pct": "not-a-number", "resets_epoch": None}]
        good = [{"window": "5h", "pct": 19.0, "resets_epoch": None}]
        got = quota_lib.machine_lines(sections=["claude"], now=1792322400,
                                      fetchers={"claude": lambda: [("a", bad), ("b", good)]})
        self.assertEqual([state for _, state in got], ["unknown", "ok"])
        self.assertIn("account=a", got[0][0])
        self.assertIn("account=b", got[1][0])

    def test_human_parse_error_on_zai_prints_the_frozen_error_line(self):
        payload = {"code": 200, "data": {"level": "glm-coding-plan", "limits": [
            {"unit": 3, "number": 5, "usage": 1000, "currentValue": 100, "percentage": 10,
             "nextResetTime": 10 ** 18}]}}
        got = quota_lib.human_lines(sections=["zai"],
                                    fetchers={"zai": lambda: quota_lib.zai_machine_rows(payload)})
        self.assertEqual(got, [ZAI_HEADING, "Z.ai: quota unavailable"])

    def test_human_render_error_keeps_headings_and_later_sections(self):
        bad = {"primary": {"used_percent": 1.0, "resets_at": None}}
        good = [{"window": "5h", "used": 1, "limit": 10, "resets_epoch": None,
                 "level": "glm-coding-plan", "unit": 3, "percentage": 10}]
        got = quota_lib.human_lines(sections=["chatgpt", "zai"],
                                    fetchers={"chatgpt": lambda: bad, "zai": lambda: good})
        self.assertEqual(got[0], "== ChatGPT (Codex)")
        self.assertIn(ZAI_HEADING, got)
        self.assertTrue(any(line.startswith("glm-") for line in got), got)

    def test_human_kenari_render_error_is_heading_only(self):
        bad = [{"window": "1wk", "pct": 1.0}]  # no `key`/`used_rp`: the frozen renderer raises
        good = [{"window": "5h", "used": 1, "limit": 10, "resets_epoch": None,
                 "level": "glm-coding-plan", "unit": 3, "percentage": 10}]
        got = quota_lib.human_lines(sections=["kenari", "zai"],
                                    fetchers={"kenari": lambda: bad, "zai": lambda: good})
        self.assertEqual(got[0], KENARI_HEADING)
        self.assertIn(ZAI_HEADING, got)
        self.assertTrue(any(line.startswith("glm-") for line in got), got)
        self.assertFalse(any(line.startswith("Z.ai:") for line in got), got)

    def test_iso_z_rejects_unrepresentable_epochs(self):
        for value in (10 ** 18, -10 ** 18, 253402300800):
            with self.subTest(value=value):
                self.assertEqual(quota_lib.iso_z(value), "-")


class HumanNumberFormatCase(unittest.TestCase):
    """Code review round 1 finding 8: the frozen per-lane numbers, not a shared formatter.

    The old Codex renderer was Python and printed an integral float as `50.0`; the old Claude
    renderer was jq and rounded a positive half upward (`18.5` -> `19`, not ties-to-even `18`).
    """

    def test_codex_integral_float_keeps_its_point(self):
        out = quota_lib._human_chatgpt({"primary": {"used_percent": 50.0, "resets_at": 1790657849},
                                       "secondary": {"used_percent": 12, "resets_at": 1790657849},
                                       "plan_type": "plus"})
        self.assertIn("used=50.0%", out[0])
        self.assertIn("used=12%", out[1])

    def test_codex_fractional_value_is_untouched(self):
        out = quota_lib._human_chatgpt({"primary": {"used_percent": 12.5, "resets_at": 1790657849},
                                       "secondary": {"used_percent": 50, "resets_at": 1790657849}})
        self.assertIn("used=12.5%", out[0])

    def test_claude_half_values_round_up(self):
        data = {"five_hour": {"utilization": 18.5, "resets_at": None},
                "seven_day": {"utilization": 41.5, "resets_at": None}}
        out = quota_lib._human_claude(data)
        self.assertEqual(out, ["five_hour used=19% resets=-", "seven_day used=42% resets=-"])

    def test_claude_integer_and_fraction_unchanged(self):
        data = {"five_hour": {"utilization": 19.0, "resets_at": None},
                "seven_day": {"utilization": 41.4, "resets_at": None}}
        self.assertEqual(quota_lib._human_claude(data),
                         ["five_hour used=19% resets=-", "seven_day used=41% resets=-"])

    def test_golden_evidence_covers_every_numeric_shape(self):
        """The committed offline golden pins integer, integral-float, fractional and half values.

        Rows are `lane | input | expected used= text`; the test replays each row through the
        frozen renderer, so the evidence cannot drift from the code without failing here.
        """
        golden = os.path.join(REPO_ROOT, "docs", "evidence", "quota-lib", "t6-golden-numbers.txt")
        self.assertTrue(os.path.isfile(golden), golden)
        rows = []
        with open(golden) as f:
            for line in f:
                line = line.strip()
                if not line or line.startswith("#"):
                    continue
                lane, raw, expected = [part.strip() for part in line.split("|")]
                rows.append((lane, raw, expected))
        self.assertGreaterEqual(len(rows), 8, rows)
        for lane, raw, expected in rows:
            value = float(raw) if "." in raw else int(raw)
            with self.subTest(lane=lane, raw=raw):
                if lane == "codex":
                    out = quota_lib._human_chatgpt({"primary": {"used_percent": value,
                                                                "resets_at": 1790657849}})
                    self.assertIn(f"used={expected} ", out[0])
                else:
                    out = quota_lib._human_claude({"five_hour": {"utilization": value,
                                                                 "resets_at": None}})
                    self.assertEqual(out[0], f"five_hour used={expected} resets=-")


if __name__ == "__main__":
    unittest.main()
