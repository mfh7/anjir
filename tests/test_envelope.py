"""anjir tests: TestEnvelope, TestVerdictParse (pure helpers moved from test_protocol.py, F3)."""
from support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)
from support import _OLD_USR_PY3, _old_usr_python3  # noqa: F401  underscore names skip the star import
from anjirlib.core import envelope as core_envelope

class TestEnvelope(Base):
    def test_envelope_fields_and_last_hop_warning(self):
        env = core_envelope.build_envelope("c1", "m-1", "cc", "claude-opus-5", None, 6, 6, ["m-0"])
        first, second = env.split("\n")
        self.assertEqual(first, "[anjir conv=c1 msg_id=m-1 from=cc model=claude-opus-5 tier=unknown hop=6/6 reply_to=m-0]")
        self.assertIn("--reply-to m-1", second)
        self.assertIn("Never retry", second)
        self.assertIn("Never open a new conversation to continue one that hit its hop cap.", second)
        self.assertIn(".anjir/delivery/$CODEX_THREAD_ID.json", second)
        self.assertIn("rename it to $CODEX_THREAD_ID.json.read", second)
        self.assertNotIn("hop 1/6:", core_envelope.build_envelope("c1", "m", "cc", None, None, 1, 6, []))
        self.assertIn("hop 6/6", second)
        self.assertNotIn("hop 1/6:", core_envelope.build_envelope("c1", "m", "cc", None, None, 1, 6, []))
    def test_parse_reply_header(self):
        self.assertEqual(core_envelope.parse_reply_header("[reply_to=m-1,m-2]  answer"), (["m-1", "m-2"], "answer"))
        self.assertEqual(core_envelope.parse_reply_header("no header"), ([], "no header"))
        self.assertEqual(core_envelope.parse_reply_header(None), ([], ""))


    def test_envelope_fyi_and_harness(self):  # gaps G-1, G-3
        env = core_envelope.build_envelope("c1", "m", "cc", None, None, 1, 6, [], fyi=True, harness="claude")
        self.assertIn(" expects_reply=no]", env.split("\n")[0])
        self.assertNotIn(".anjir/delivery", env)
        self.assertIn("expects no reply", env)
        self.assertIn(".anjir/delivery", core_envelope.build_envelope("c1", "m", "cc", None, None, 1, 6, [], harness="codex"))


class TestVerdictParse(Base):
    def test_parse(self):
        P = core_envelope.parse_verdict
        for t in ("OK", "ok.", "OK, looks good", "**OK**", "  OK", "[reply_to=m-1] OK. fine"):
            self.assertEqual(P(t), "ok", t)
        for t in ("blocking: x", "**blocking:** x", "Blocking : y", "[reply_to=m-1,m-2] blocking: z"):
            self.assertEqual(P(t), "blocking", t)
        for t in ("blocking I/O is slow", "LGTM", "setuju", "Oke", "okay", "Review utuh ... Satu blocking", "", None,
                  "OK?", "Ok-ish, but one thing", "OK -- blocking: x", "OK\u2014no",
                  "Blocking: none. Nits: x", "**Blocking:** none", "blocking: 0", "blocking: n/a", "blocking: -"):
            self.assertIsNone(P(t), t)
    def test_envelope_verdict(self):
        env = core_envelope.build_envelope("c1", "m", "cc", None, None, 1, 6, [], verdict=True, harness="claude")
        self.assertIn(" verdict=required]", env.split("\n")[0])
        self.assertIn("must start with `OK` or `blocking: <reason>`", env)
        self.assertNotIn("verdict=required", core_envelope.build_envelope("c1", "m", "cc", None, None, 1, 6, []))


if __name__ == "__main__":
    unittest.main()
