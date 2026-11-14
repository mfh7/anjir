"""PX2 §3.4 capacity script tests (plan Task 5, revision 2.4).

`scripts/capacity.sh` gains `CAPACITY_SECTIONS` (a comma-separated list of `claude`, `codex`, `kenari`,
`zai`; default all four) and the `ZAI_QUOTA_JSON` fixture seam. Every test here selects only Z.ai with the
JSON seam, so the suite is offline, reads no key file, and makes no provider call. No continuation seam and
no fake provider section is added (plan review finding 5, option b). A Z.ai failure prints exactly one
Z.ai-section error line, continues any remaining selected sections, and exits 0.
"""
import os
import subprocess
import tempfile
import unittest

REPO_ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SCRIPT = os.path.join(REPO_ROOT, "scripts", "capacity.sh")
FIXTURE = os.path.join(REPO_ROOT, "tests", "fixtures", "zai-quota-null-and-missing.json")

ZAI_HEADING = "== Z.ai GLM Coding Plan"
OTHER_HEADINGS = ("== Claude (Max/Pro)", "== ChatGPT (Codex)", "== kenari (Studio)")


def run_capacity(sections="zai", json_path=FIXTURE, home=None):
    """Run the script once; return (returncode, stdout, stderr). No provider call for the Z.ai selection."""
    env = dict(os.environ)
    env["CAPACITY_SECTIONS"] = sections
    if json_path is None:
        env.pop("ZAI_QUOTA_JSON", None)
    else:
        env["ZAI_QUOTA_JSON"] = json_path
    if home is not None:
        env["HOME"] = home
    proc = subprocess.run(
        ["sh", SCRIPT], stdin=subprocess.DEVNULL, capture_output=True, text=True, env=env, cwd=REPO_ROOT,
    )
    return proc.returncode, proc.stdout, proc.stderr


def zai_lines(stdout):
    """Limit rows of the Z.ai section: normalized `glm-* unit=...` lines, never the heading."""
    return [line for line in stdout.splitlines() if line.startswith("glm-")]


def zai_errors(stdout):
    """The Z.ai section's own error lines, distinct from its heading."""
    return [line for line in stdout.splitlines() if line.startswith("Z.ai:")]


class CapacityCase(unittest.TestCase):
    def setUp(self):
        os.makedirs(os.path.join(REPO_ROOT, ".devrun", "px2"), exist_ok=True)
        self.tmp = tempfile.mkdtemp(dir=os.path.join(REPO_ROOT, ".devrun", "px2"))
        self.addCleanup(__import__("shutil").rmtree, self.tmp, ignore_errors=True)
        self.fixture = FIXTURE
        self.assertTrue(os.path.isfile(self.fixture), f"missing fixture {self.fixture}")

    def test_zai_null_and_missing_resets_are_dash(self):
        rc, out, err = run_capacity()
        self.assertEqual((rc, err), (0, ""), out + err)
        self.assertIn(ZAI_HEADING, out)
        rows = zai_lines(out)
        self.assertEqual(len(rows), 2, out)
        for row in rows:
            self.assertIn("resets=-", row)
        # one limit has nextResetTime: null, the other omits the key entirely; both normalize to `-`.
        self.assertEqual(sum("resets=-" in r for r in rows), 2)

    def test_zai_output_does_not_expose_secret(self):
        sentinel = "ZAI-SECRET-SENTINEL-9f3c"
        home = os.path.join(self.tmp, "home")
        key_path = os.path.expanduser(os.path.join(home, "Backups/omniroute/keys/zai-codex.key"))
        os.makedirs(os.path.dirname(key_path), exist_ok=True)
        with open(key_path, "w") as f:
            f.write(sentinel + "\n")
        rc, out, err = run_capacity(home=home)
        self.assertEqual(rc, 0)
        self.assertNotIn(sentinel, out + err)
        self.assertNotIn("Authorization", out + err)
        self.assertTrue(zai_lines(out), "the Z.ai fixture section must still render its rows")

    def test_zai_failure_is_one_error_line_and_exit_zero(self):
        missing = os.path.join(self.tmp, "does-not-exist.json")
        rc, out, err = run_capacity(json_path=missing)
        self.assertEqual(rc, 0)
        self.assertEqual(len(zai_errors(out)), 1, out)
        # a read failure is one line in the Z.ai section, never a crash or a fabricated row.
        self.assertEqual(zai_lines(out), [])

    def test_zai_json_bypasses_key_with_empty_home(self):
        home = os.path.join(self.tmp, "empty-home")
        os.makedirs(home)
        rc, out, err = run_capacity(home=home)
        self.assertEqual((rc, err), (0, ""), out + err)
        self.assertIn(ZAI_HEADING, out)
        self.assertEqual(len(zai_lines(out)), 2, out)

    def test_capacity_sections_select_zai(self):
        rc, out, err = run_capacity(sections="zai")
        self.assertEqual((rc, err), (0, ""), out + err)
        self.assertIn(ZAI_HEADING, out)
        self.assertTrue(zai_lines(out))

    def test_capacity_sections_parse_list(self):
        rc, out, err = run_capacity(sections="zai,zai")
        self.assertEqual((rc, err), (0, ""), out + err)
        # two list elements dispatch the section twice: the value is split on commas, not read literally.
        self.assertEqual(out.count(ZAI_HEADING), 2, out)

    def test_unknown_capacity_section_exits_two(self):
        rc, out, err = run_capacity(sections="zai,bogus")
        self.assertEqual(rc, 2, out + err)

    def test_empty_capacity_sections_exits_two(self):
        rc, out, err = run_capacity(sections="")
        self.assertEqual(rc, 2, out + err)

    def test_empty_split_section_list_exits_two(self):
        """Code-review round 1 finding 7: a list that splits to zero sections (`CAPACITY_SECTIONS=,`) exits 2."""
        for sections in (",", ",,"):
            rc, out, err = run_capacity(sections=sections)
            self.assertEqual(rc, 2, (sections, out + err))

    def test_unsafe_reset_mutation_is_caught(self):
        """Restoring the unsafe `nextResetTime/1000` arithmetic would emit `null`/error instead of `-`."""
        rc, out, err = run_capacity()
        self.assertEqual(rc, 0)
        rows = zai_lines(out)
        self.assertTrue(rows, out)
        for row in rows:
            self.assertIn("resets=-", row)
            self.assertNotRegex(row, r"resets=(null|0|None)\b")
            self.assertFalse(row.rstrip().endswith("resets="), row)

    def test_ignored_section_filter_mutation_is_caught(self):
        """Ignoring the section filter would run all four sections (network) despite a `zai`-only selection."""
        rc, out, err = run_capacity(sections="zai")
        self.assertEqual(rc, 0, out + err)
        for heading in OTHER_HEADINGS:
            self.assertNotIn(heading, out)


if __name__ == "__main__":
    unittest.main()
