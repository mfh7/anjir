"""scripts/atria-usage.py: pure aggregation functions against fixture logs, rows and ssh output (fake keys)."""
import importlib.util
import json
import os
import unittest
from collections import defaultdict
from importlib.machinery import SourceFileLoader

PATH = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "scripts", "atria-usage.py")
loader = SourceFileLoader("atria_usage", PATH)
au = importlib.util.module_from_spec(importlib.util.spec_from_loader("atria_usage", loader))
loader.exec_module(au)


def collector():
    usage = defaultdict(lambda: [0, 0])

    def add(lbl, i, o):
        usage[lbl][0] += i
        usage[lbl][1] += o
    return usage, add


def ev(kind, **payload):
    return json.dumps({"type": kind, "timestamp": "2026-09-01T00:00:00Z", "payload": payload})


def tokens(i, o):
    return ev("event_msg", type="token_count", info={"total_token_usage": {"input_tokens": i, "output_tokens": o}})


class TestAtriaUsage(unittest.TestCase):
    def test_key_lines_count_keys_from_line_4(self):
        text = "header\nnote\r\n\natr_fake_one\natr_fake_two extra\rjunk\nnot a key\natr_fake_three"
        line_of = au.key_lines(text)
        self.assertEqual(line_of[au.sha("atr_fake_one")], "key 1 (line 4)")
        self.assertEqual(line_of[au.sha("atr_fake_two")], "key 2 (line 5)")
        self.assertEqual(line_of[au.sha("atr_fake_three")], "key 3 (line 7)")
        self.assertEqual(au.label(line_of, au.sha("atr_other")), "key not in atria.txt")

    def test_codex_deltas_reset_and_corrupt_lines(self):
        usage, add = collector()
        via = []
        lines = [ev("session_meta", model_provider="atria"), ev("turn_context", model="Atria-Dawn"),
                 tokens(100, 10), "{not json", tokens(150, 15), '{"type": "event_msg", "payload": {"type":',
                 ev("event_msg", type="token_count", info={"total_token_usage": {"input_tokens": None}}),
                 tokens(40, 4)]  # counter reset: counts 40/4 as a new thread
        au.codex_file(lines, "key 6 (line 9)", add, via)
        self.assertEqual(usage["key 6 (line 9) (Codex direct)"], [190, 19])
        self.assertEqual(via, [])

    def test_codex_via_omniroute_and_other_models(self):
        usage, add = collector()
        via = []
        au.codex_file([ev("session_meta", model_provider="omniroute"), ev("turn_context", model="gpt-6"),
                       tokens(5, 5), ev("turn_context", model="atria-x"), tokens(25, 7)], "k", add, via)
        self.assertEqual(dict(usage), {})
        self.assertEqual(via, [(au.iso_ms("2026-09-01T00:00:00Z"), 25, 7, "Codex omni")])  # non-Atria turns never move the baseline

    def test_opencode_rows_skip_bad_rows(self):
        usage, add = collector()
        via = []
        rows = [("atria", 1, json.dumps({"input": 10, "cache": {"read": 5, "write": 1}, "output": 3, "reasoning": 2})),
                ("atria", 2, None), ("atria", 3, "{broken"), ("atria",), ("atria", 4, json.dumps({"input": "x"})),
                ("omniroute", "bad", json.dumps({"input": 99, "output": 9})),
                ("omniroute", None, json.dumps({"input": 98, "output": 8})),
                ("omniroute", 5, json.dumps({"input": 7, "output": 1}))]
        au.opencode_rows(rows, "key 6 (line 9)", "Mac", add, via)
        self.assertEqual(usage["key 6 (line 9) (OpenCode Mac direct)"], [16, 5])
        self.assertEqual(via, [(5, 7, 1, "OpenCode Mac omni")])

    def test_omniroute_labels_history_and_pre_log_charge(self):
        conn = au.omni_connections("c1\tAtria 1\nc5\tAtria 5\nc9\tAtria 9\n\n")
        self.assertEqual(conn, {"c1": "key 1 (line 4) (OmniRoute 'Atria 1')",
                                "c5": "key 5 (line 8) (OmniRoute 'Atria 5')",
                                "c9": "key unknown (OmniRoute 'Atria 9')"})
        usage, add = collector()
        hist = [{"c": "c5", "first": "2026-09-10T00:00:00Z", "i": 100, "o": 1},
                {"c": "zz", "first": "2026-09-12T00:00:00Z", "i": None, "o": 2},
                {"c": "c1", "first": "bad date", "i": 9, "o": 9}]
        start = au.omni_history(hist, conn, add)
        self.assertEqual(start, au.iso_ms("2026-09-10T00:00:00Z"))
        self.assertEqual(usage["key 5 (line 8) (OmniRoute 'Atria 5')"], [100, 1])
        self.assertEqual(usage["unknown connection zz"], [0, 2])
        au.charge_before_log([(start - 1, 50, 5, "Codex omni"), (start, 99, 9, "Codex omni")], start, add)
        self.assertEqual(usage["key 5 (line 8) (Codex omni, before OmniRoute log start)"], [50, 5])
        self.assertEqual(au.omni_history([], conn, add), float("inf"))

    def test_claude_file_dedupes_by_message_id(self):
        def msg(mid, model, i, o, cw=0, cr=0):
            return json.dumps({"message": {"id": mid, "model": model, "usage": {
                "input_tokens": i, "output_tokens": o,
                "cache_creation_input_tokens": cw, "cache_read_input_tokens": cr}}})
        seen = {}
        au.claude_file([msg("m1", "Atria-Dawn-Preview", 10, 1, 2, 3), msg("m1", "Atria-Dawn-Preview", 10, 1, 2, 3),
                        msg("m2", "claude-opus-5-5", 99, 9), '{"atria": broken', '{"message": "tria"}',
                        json.dumps({"message": {"id": "m3", "model": "atria-x"}})], seen)
        au.claude_file([msg("m1", "Atria-Dawn-Preview", 10, 1, 2, 3), msg("m4", "atria-x", 5, None)], seen)
        self.assertEqual(seen, {"m1": (15, 1), "m4": (5, 0)})
        for order in ((msg("m5", "atria-x", 7, 1), msg("m5", "atria-x", 3, 4)),
                      (msg("m5", "atria-x", 3, 4), msg("m5", "atria-x", 7, 1))):
            got = {}
            au.claude_file(order, got)
            self.assertEqual(got, {"m5": (7, 4)})

    def test_claude_source_label_total_and_unreadable_key(self):
        import tempfile
        with tempfile.TemporaryDirectory() as d:
            key, log = os.path.join(d, "atria-claude.key"), os.path.join(d, "s.jsonl")
            with open(key, "w") as f:
                f.write("atr_fake_one\n")
            with open(log, "w") as f:
                f.write(json.dumps({"message": {"id": "m1", "model": "Atria-Dawn-Preview",
                                                "usage": {"input_tokens": 15, "output_tokens": 1}}}) + "\n")
            line_of = au.key_lines("h\nh\nh\natr_fake_one")
            usage, add = collector()
            au.claude_source(key, [log, os.path.join(d, "missing.jsonl")], line_of, add)
            self.assertEqual(dict(usage), {"key 1 (line 4) (Claude Code direct)": [15, 1]})
            self.assertIn(f"{'key 1 (line 4)':<30}{16:>15,}  0.00% of 100M", au.report(usage, False))
            usage, add = collector()
            au.claude_source(d, [log], line_of, add)  # a directory: open() raises OSError
            au.claude_source(os.path.join(d, "none.key"), [log], line_of, add)
            self.assertEqual(dict(usage), {})

    def test_report_appends_slot_suffix(self):
        old = au._SLOT_OF
        au._SLOT_OF = {5: "atria-vps-user-pi", 6: "bebas-key-6"}
        try:
            lines = au.report({"key 5 (line 8) (Codex direct)": [100, 0],
                               "key 6 (line 14) (Codex direct)": [200, 0]}, False)
        finally:
            au._SLOT_OF = old
        self.assertIn(f"{'key 5 (line 8) [atria-vps-user-pi]':<30}{100:>15,}  0.00% of 100M", lines)
        # "bebas-key-N" is only a placeholder for an unnamed key: never shown
        self.assertIn(f"{'key 6 (line 14)':<30}{200:>15,}  0.00% of 100M", lines)
        old = au._SLOT_OF
        au._SLOT_OF = {7: "s" * 40}
        try:
            lines = au.report({"key 7 (line 99) (Codex direct)": [100, 0]}, False)
        finally:
            au._SLOT_OF = old
        self.assertIn(f"{'key 7 (line 99) [' + 's' * 27 + '…]':<30}{100:>15,}  0.00% of 100M", lines)

    def test_report_totals_per_key(self):
        usage = {"key 5 (line 8) (OmniRoute 'Atria 5')": [60, 1],
                 "key 5 (line 8) (Codex omni, before OmniRoute log start)": [39, 0],
                 "key 6 (line 9) (Codex direct)": [1_000_000, 0], "key not in atria.txt (Codex direct)": [3, 0]}
        lines = au.report(usage, False)
        self.assertIn(f"{'key 5 (line 8)':<30}{100:>15,}  0.00% of 100M", lines)
        self.assertIn(f"{'key 6 (line 9)':<30}{1_000_000:>15,}  1.00% of 100M", lines)
        self.assertTrue(any(l.startswith("key not in atria.txt") and l.rstrip().endswith("3") for l in lines))
        self.assertEqual(au.report(usage, True)[0].split(), ["source", "input", "output", "total"])
