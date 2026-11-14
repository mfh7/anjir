"""PX2 Task 6 (spec §3.5): `anjir context` and the PM refresh gate.

All caller/transcript material is offline fixture JSONL under `tests/fixtures/claude-home`. No test reads a
real home directory, calls a provider, or glob-selects a transcript.
"""
import contextlib, io, json, locale, os
from unittest import mock

import anjir
from anjirlib.core import context
from anjirlib.core import paths
from anjirlib.core import handover as core_handover
from anjirlib.core import occupancy
from anjirlib.core import refresh
from anjirlib.core import sessions
from support import Base, HBase, seed_config

CLAUDE_HOME = os.path.join(os.path.dirname(__file__), "fixtures", "claude-home")
PM_NATIVE = "63f60c4f-4e34-4bfe-a615-8d3daf0d19d5"
PM_CWD = "/Users/user/.local/share/chezmoi"


def _assistant(input_tokens=1, cache_read=0, cache_creation=0, model="claude-opus-5-5", **extra):
    """One JSONL assistant record with a usage object (tests build their own transcripts with it)."""
    return {"type": "assistant", "message": {"model": model, "usage": {
        "input_tokens": input_tokens, "cache_read_input_tokens": cache_read,
        "cache_creation_input_tokens": cache_creation}}, **extra}


class CBase(Base):
    """`tests/test_context.py` base: the existing `Base` fixture's `self.db`/`self.conn`, a `roster.toml`
    written beside `self.db` (the temporary-`ANJIR_DB` sibling seam `roster_path()` derives), and the
    absolute fixture `CLAUDE_HOME`."""

    def setUp(self):
        super().setUp()
        os.environ["ANJIR_DB"] = self.db  # roster_path() -> dirname(abspath(db_path())) sibling
        self.addCleanup(os.environ.pop, "ANJIR_DB", None)
        self.env = {"CLAUDE_HOME": CLAUDE_HOME}

    def write_roster(self, text):
        with open(os.path.join(self.tmp.name, "roster.toml"), "w") as f:
            f.write(text)
        seed_config(self.conn, text)

    def default_roster(self):
        self.write_roster('[seats.pm]\nnickname = "Om Pusing"\nposition = "PM"\n')

    def register(self, name, native_id, cwd, harness="claude", project="p"):
        """Register a row with an explicit native id and recorded cwd (no live probe: no socket)."""
        anjir.upsert_session(self.conn, name, harness, native_id, None, cwd, None, "t",
                             adapters={"claude": _NoAdapter(), "codex": _NoAdapter()})
        self.conn.execute("UPDATE sessions SET project_id=? WHERE name=?", (project, name))

    def occupy(self, name, seat, actor=None):
        """§3.6/§3.8: give the session an active occupancy at `seat@<its project>` through the real seam."""
        with anjir.tx(self.conn):
            occupancy.occupy(self.conn, anjir.get_session(self.conn, name), seat, actor, "register")

    def raw_occupy(self, name, seat, actor=None):
        """§3.8: a raw active occupancy row, for the invalid/missing-roster cases where `occupy` cannot run
        (no effective seat)."""
        import uuid as _uuid
        view = anjir.get_session(self.conn, name)
        self.conn.execute("INSERT INTO occupancies(id, seat, project_id, actor, harness, native_id, model,"
                          " state, started_at, started_by) VALUES(?,?,?,?,?,?,NULL,'active',?, 'test')",
                          ("o-" + _uuid.uuid4().hex[:12], seat, view["project_id"], actor, view["harness"],
                           view["native_id"], 1.0))

    def register_as_pm(self, name, native_id, cwd):
        """§3.4/§3.6: the pm gate needs an active `pm@<caller project>` occupancy, not `sessions.name == pm`."""
        self.register("claude-" + native_id, native_id, cwd)
        self.raw_occupy("claude-" + native_id, "pm")
        return name  # the fixture label, for the transcript path

    def claude_env(self, native_id):
        return {**self.env, "CLAUDE_CODE_SESSION_ID": native_id}

    def write_transcript(self, home, cwd, native_id, *records, raw=None):
        """Write a JSONL transcript at the canonical path for (cwd, native_id) under `home`; `raw` bytes win."""
        path = context.transcript_path({"cwd": cwd, "native_id": native_id}, {"CLAUDE_HOME": home})
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "wb") as f:
            f.write(raw if raw is not None else "".join(json.dumps(r) + "\n" for r in records).encode("utf-8"))
        return path

    def measure(self, native_id=None, *, harness=None, codex=None):
        """Call the shared helper with the fixture home in the env mapping."""
        env = dict(self.env)
        if harness == "codex":
            env["CODEX_THREAD_ID"] = native_id
        else:
            env["CLAUDE_CODE_SESSION_ID"] = native_id
        return context.measure_context(self.conn, env)


class _NoAdapter:
    """Never probed in these tests; present only so `upsert_session` can resolve a harness."""
    def is_alive(self, s):
        return None

    def current_model(self, s):
        return None


class TestContext(CBase):
    """`measure_context` / the `context` CLI line."""

    def line(self, env):
        out, err = io.StringIO(), io.StringIO()
        with mock.patch.dict(os.environ, {"ANJIR_DB": self.db, **env}, clear=True), \
             contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            rc = anjir.main(["context"])
        return rc, out.getvalue(), err.getvalue()

    def test_cli_pm_fixture_context_is_62_percent(self):
        self.default_roster()
        self.register("pm", PM_NATIVE, PM_CWD)
        rc, out, err = self.line(self.claude_env(PM_NATIVE))
        self.assertEqual(rc, 0)
        self.assertEqual(out, "context: 62% (624466/1000000) model=claude-opus-5-5\n")
        self.assertEqual(err, "")

    def test_registered_non_pm_claude_context_succeeds(self):
        self.default_roster()
        self.register("claude-other", "non-pm-claude", "/work/non-pm")
        used, window, model = self.measure("non-pm-claude")
        self.assertEqual((used, window, model), (600002, 1000000, "claude-opus-5-5"))

    def test_codex_caller_wins_when_both_identity_variables_exist(self):
        self.register("codex-pm", "t1", "/work/codex", harness="codex")
        # both variables name registered sessions; Codex wins and has no measured window
        reason = context.measure_context(
            self.conn, {**self.env, "CODEX_THREAD_ID": "t1", "CLAUDE_CODE_SESSION_ID": "non-pm-claude"})
        self.assertIsInstance(reason, str)
        self.assertEqual(reason, "no context window for codex")

    def test_context_uses_three_usage_fields(self):
        self.register("three", "three-fields", "/work/three-fields")
        used, window, model = self.measure("three-fields")
        self.assertEqual((used, window, model), (7 + 11 + 13, 1000000, "claude-opus-5-5"))

    def test_context_ignores_later_sidechain_usage(self):
        self.register("side", "sidechain", "/work/sidechain")
        used, window, model = self.measure("sidechain")
        self.assertEqual((used, window, model), (7 + 11 + 13, 1000000, "claude-opus-5-5"))

    def test_context_missing_usage_fields_are_zero(self):
        self.register("miss", "missing-fields", "/work/missing-fields")
        used, window, model = self.measure("missing-fields")
        self.assertEqual((used, window, model), (0, 1000000, "claude-opus-5-5"))

    def test_context_unsupported_codex_is_unavailable(self):
        self.register("cx", "t1", "/work/codex", harness="codex")
        reason = self.measure("t1", harness="codex")
        self.assertEqual(reason, "no context window for codex")

    def test_context_unsupported_model_is_unavailable(self):
        self.register("unsup", "unsupported-model", "/work/unsupported-model")
        reason = self.measure("unsupported-model")
        self.assertEqual(reason, "no context window for model claude-sonnet-4-5")

    def test_context_missing_transcript_is_unavailable(self):
        self.register("mt", "missing-transcript", "/work/missing-transcript")
        reason = self.measure("missing-transcript")
        self.assertEqual(reason, "transcript not found")

    def test_context_uses_encoded_recorded_cwd(self):
        self.register("dot", "dotted-cwd", "/work/a.b")
        used, window, model = self.measure("dotted-cwd")
        self.assertEqual((used, window, model), (7 + 11 + 13, 1000000, "claude-opus-5-5"))

    def test_context_unavailable_exits_two(self):
        self.register("none", "missing-transcript", "/work/missing-transcript")
        rc, out, err = self.line(self.claude_env("missing-transcript"))
        self.assertEqual(rc, 2)
        self.assertTrue(out.startswith("context: unavailable ("), out)
        # malformed-pm: a truncated JSONL line maps to unavailable and exit 2
        self.register("bad", "malformed-pm", "/work/malformed-pm")
        rc, out, err = self.line(self.claude_env("malformed-pm"))
        self.assertEqual(rc, 2)
        self.assertTrue(out.startswith("context: unavailable ("), out)

    def test_context_wrongly_typed_or_undecodable_is_unavailable(self):
        """Code-review round 1 finding 2 and round 2 N3: an undecodable or wrongly typed transcript maps
        to unavailable/exit 2. Per case:

        - `wrong-types`: a non-str `model`, so `_usage_record` selects the record but `measure_context`
          stops at the selected-record model check, before `_token_count` runs.
        - `wrong-token-types`: a valid string `model` with `"input_tokens":"5"` (a str, not an int).
        - `wrong-token-negative`: a valid string `model` with `"input_tokens":-5` (a negative int).
        - `wrong-token-bool`: a valid string `model` with `"cache_read_input_tokens":true` (a bool).
        - `undecodable`: raises `UnicodeDecodeError` on read.

        All must exit 2 instead of raising `TypeError`/`ValueError` or counting a bool.
        """
        self.register("wt", "wrong-types", "/work/wrong-types")
        rc, out, err = self.line(self.claude_env("wrong-types"))
        self.assertEqual(rc, 2, err)
        self.assertTrue(out.startswith("context: unavailable ("), out)
        # a valid string model with a wrongly typed token field reaches _token_count
        self.register("wtt", "wrong-token-types", "/work/wrong-token-types")
        rc, out, err = self.line(self.claude_env("wrong-token-types"))
        self.assertEqual(rc, 2, err)
        self.assertTrue(out.startswith("context: unavailable ("), out)
        # a valid string model with a negative token field reaches _token_count
        self.register("wtn", "wrong-token-negative", "/work/wrong-token-negative")
        rc, out, err = self.line(self.claude_env("wrong-token-negative"))
        self.assertEqual(rc, 2, err)
        self.assertTrue(out.startswith("context: unavailable ("), out)
        # a valid string model with a boolean token field reaches _token_count
        self.register("wtb", "wrong-token-bool", "/work/wrong-token-bool")
        rc, out, err = self.line(self.claude_env("wrong-token-bool"))
        self.assertEqual(rc, 2, err)
        self.assertTrue(out.startswith("context: unavailable ("), out)
        self.register("und", "undecodable", "/work/undecodable")
        rc, out, err = self.line(self.claude_env("undecodable"))
        self.assertEqual(rc, 2, err)
        self.assertTrue(out.startswith("context: unavailable ("), out)

    def test_encode_cwd_and_transcript_path_are_exact(self):
        self.assertEqual(context.encode_cwd("/Users/a.b_c/d e-f9Z"), "-Users-a-b-c-d-e-f9Z")
        self.assertEqual(context.encode_cwd("AZaz09"), "AZaz09")
        self.assertEqual(context.encode_cwd(""), "")
        self.assertEqual(context.encode_cwd(None), "")
        self.assertEqual(context.default_home({"CLAUDE_HOME": "/h"}), "/h")
        # SO2a §3.1: an empty/absent supplied CLAUDE_HOME falls back to the resolved installation root.
        self.assertEqual(context.default_home({"CLAUDE_HOME": ""}), paths.integration("claude_home"))
        # a bootstrap integrations.claude_home is honored when no env value is supplied, and env wins.
        boot_home = os.path.join(self.tmp.name, "boot-home")
        claude_root = os.path.join(self.tmp.name, "boot-claude")
        os.makedirs(os.path.join(boot_home, ".config", "anjir"))
        with open(os.path.join(boot_home, ".config", "anjir", "bootstrap.toml"), "w") as f:
            f.write('schema = 1\n[integrations]\nclaude_home = "%s"\n' % claude_root)
        with mock.patch.dict(os.environ, {"HOME": boot_home}):
            os.environ.pop("CLAUDE_HOME", None)
            self.assertEqual(context.default_home({}), claude_root)
            self.assertEqual(context.default_home({"CLAUDE_HOME": "/h"}), "/h")
            self.assertEqual(context.transcript_path({"cwd": "/w/a.b", "native_id": "nid"}, {}),
                             os.path.join(claude_root, "projects", "-w-a-b", "nid.jsonl"))
        self.assertEqual(context.transcript_path({"cwd": "/w/a.b", "native_id": "nid"}, {"CLAUDE_HOME": "/h"}),
                         "/h/projects/-w-a-b/nid.jsonl")
        # PX8 §5 (AC4): the private name is replaced by one public encoder, and both existing callers encode
        # `os.path.realpath(cwd)` so transcript lookup, task-output lookup and write-list expansion share one
        # key. A symlinked cwd whose literal path differs from its realpath pins that.
        self.assertFalse(hasattr(context, "_encode_cwd"),
                         "the private encoder name is replaced by the public encode_cwd, not kept alongside it")
        root = os.path.realpath(self.tmp.name)
        real = os.path.join(root, "re.al_ dir")
        os.makedirs(real)
        link = os.path.join(root, "link-cwd")
        os.symlink(real, link)
        with self.subTest(caller="transcript_path"):
            self.assertNotEqual(link, os.path.realpath(link))
            self.assertEqual(context.transcript_path({"cwd": link, "native_id": "nid"}, {"CLAUDE_HOME": "/h"}),
                             "/h/projects/" + context.encode_cwd(os.path.realpath(link)) + "/nid.jsonl")
            self.assertNotEqual(context.transcript_path({"cwd": link, "native_id": "nid"},
                                                       {"CLAUDE_HOME": "/h"}),
                                "/h/projects/" + context.encode_cwd(link) + "/nid.jsonl")
        with self.subTest(caller="refresh._derived_log"):
            self.assertEqual(refresh._derived_log("nid", link, "j1"),
                             f"/private/tmp/claude-{os.getuid()}/"
                             f"{context.encode_cwd(os.path.realpath(link))}/nid/tasks/j1.output")
        with self.subTest(caller="write-list expansion"):
            import anjirlib.core.seat_sandbox as seat_sandbox
            expanded = seat_sandbox.expand_policy(
                seat_sandbox.load_policy(), harness="claude", platform="darwin", home=self.tmp.name,
                uid=os.getuid(), cwd=link, project_id="a" * 40,
                area=os.path.join(root, "area"))
            self.assertEqual(expanded["cwd"], os.path.realpath(link))
            self.assertEqual(context.encode_cwd(expanded["cwd"]), context.encode_cwd(os.path.realpath(link)))

    def test_usage_record_skips_each_non_usage_record(self):
        home = os.path.join(self.tmp.name, "home")
        base = _assistant(input_tokens=1)
        skipped = [
            {**_assistant(input_tokens=2), "type": "user"},
            _assistant(input_tokens=3, isSidechain=True),
            {"type": "assistant", "message": "text"},
            {"type": "assistant", "message": {"model": "m"}},
            {"type": "assistant", "message": {"model": "m", "usage": [1]}},
        ]
        path = self.write_transcript(home, "/w", "n1", base, *skipped)
        self.assertEqual(context._usage_record(path), (base, None))
        raw = (json.dumps(base) + '\n\n[1]\n"x"\nnull\n' + "".join(json.dumps(r) + "\n" for r in skipped)).encode()
        path = self.write_transcript(home, "/w", "n2", raw=raw)
        self.assertEqual(context._usage_record(path), (base, None))
        newer = _assistant(input_tokens=9, isSidechain=False)
        path = self.write_transcript(home, "/w", "n3", base, newer)
        self.assertEqual(context._usage_record(path), (newer, None))
        for skip in skipped:  # a usable record after each skipped kind: the reader continues at the skip
            with self.subTest(skip=skip):
                path = self.write_transcript(home, "/w", "n7", base, skip, newer)
                self.assertEqual(context._usage_record(path), (newer, None))
        raw = (json.dumps(base) + "\n\n" + json.dumps(newer) + "\n").encode()
        path = self.write_transcript(home, "/w", "n8", raw=raw)  # a blank line before the usable record
        self.assertEqual(context._usage_record(path), (newer, None))
        self.assertEqual(context._usage_record(os.path.join(home, "missing.jsonl")), (None, "transcript not found"))
        self.assertEqual(context._usage_record(home), (None, "transcript unreadable"))
        path = self.write_transcript(home, "/w", "n4", raw=b"\xff\xfe\n")
        self.assertEqual(context._usage_record(path), (None, "transcript unreadable"))
        path = self.write_transcript(home, "/w", "n5", raw=b"{not json\n")
        self.assertEqual(context._usage_record(path), (None, "transcript unreadable"))
        path = self.write_transcript(home, "/w", "n6", {"type": "user"})
        self.assertEqual(context._usage_record(path), (None, "no main-chain usage record"))
        # The transcript is decoded as UTF-8 whatever the process locale is: a non-ASCII byte inside a
        # record never turns a measurable transcript into "transcript unreadable".
        non_ascii = {**_assistant(input_tokens=4), "note": "caf\u00e9"}
        path = self.write_transcript(home, "/w", "n9",
                                     raw=(json.dumps(non_ascii, ensure_ascii=False) + "\n").encode("utf-8"))
        self.assertEqual(context._usage_record(path), (non_ascii, None))
        previous = locale.setlocale(locale.LC_CTYPE)
        try:
            locale.setlocale(locale.LC_CTYPE, "C")
            if locale.getencoding().lower().replace("-", "") != "utf8":
                self.assertEqual(context._usage_record(path), (non_ascii, None))
        finally:
            locale.setlocale(locale.LC_CTYPE, previous)

    def test_token_count_rejects_bool_non_int_and_negative(self):
        count = context._token_count
        self.assertEqual(count({"f": 5}, "f"), 5)
        self.assertEqual(count({"f": 0}, "f"), 0)
        self.assertEqual(count({}, "f"), 0)
        for bad in (-1, True, False, "5", 1.5, None, [1]):
            with self.subTest(bad=bad):
                self.assertIsNone(count({"f": bad}, "f"))

    def test_measure_context_reasons_and_home_override(self):
        home = os.path.join(self.tmp.name, "home")
        other = os.path.join(self.tmp.name, "other-home")
        env = {"CLAUDE_HOME": other, "CLAUDE_CODE_SESSION_ID": "mc1"}
        self.assertEqual(context.measure_context(self.conn, None), "no registered session for this caller")
        self.assertEqual(context.measure_context(self.conn, env), "no registered session for this caller")
        self.register("mc", "mc1", "/w/mc")
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "mc1"}):  # None means no caller, not os.environ
            self.assertEqual(context.measure_context(self.conn, None), "no registered session for this caller")
        self.assertEqual(context.measure_context(self.conn, env), "transcript not found")
        self.write_transcript(home, "/w/mc", "mc1", _assistant(input_tokens=1, cache_read=20, cache_creation=300))
        self.assertEqual(context.measure_context(self.conn, env, home), (321, 1000000, "claude-opus-5-5"))
        self.assertEqual(env["CLAUDE_HOME"], other)
        self.assertEqual(context.measure_context(self.conn, env), "transcript not found")
        self.register("cx", "cx1", "/w/cx", harness="codex")
        self.assertEqual(context.measure_context(self.conn, {"CODEX_THREAD_ID": "cx1"}), "no context window for codex")
        for native, record, reason in (
                ("mc2", _assistant(model="claude-sonnet-x"), "no context window for model claude-sonnet-x"),
                ("mc3", _assistant(model=5), "transcript unreadable"),
                ("mc4", _assistant(input_tokens=-1), "transcript unreadable"),
                ("mc5", {"type": "user"}, "no main-chain usage record")):
            with self.subTest(native=native):
                self.register(native, native, "/w/mc")
                self.write_transcript(home, "/w/mc", native, record)
                self.assertEqual(context.measure_context(self.conn, {"CLAUDE_CODE_SESSION_ID": native}, home), reason)

    def test_atria_limits_measurement_context_and_api_error_fallback(self):
        """R1/AC1: the per-model limits record, Atria measurement and denominator, the selective skip
        rules, and the fallback past a terminal API-error record."""
        # both mapping entries, in the exact order and field order the spec fixes
        self.assertEqual(list(context.MODEL_LIMITS), ["claude-opus-5-5", "Atria-Dawn-Preview"])
        self.assertEqual(context.MODEL_LIMITS, {
            "claude-opus-5-5": {"context_window": 1000000, "refresh_threshold": 20, "gate_threshold": 50},
            "Atria-Dawn-Preview": {"context_window": 256000, "refresh_threshold": 70, "gate_threshold": 80},
        })
        for record in context.MODEL_LIMITS.values():
            self.assertEqual(list(record), ["context_window", "refresh_threshold", "gate_threshold"])
        home = os.path.join(self.tmp.name, "home")
        # Atria is measured at its own 256000 window, and `anjir context` prints that denominator
        self.register("atria", "atria1", "/w/atria")
        env = {"CLAUDE_HOME": home, "CLAUDE_CODE_SESSION_ID": "atria1"}
        self.write_transcript(home, "/w/atria", "atria1",
                              _assistant(input_tokens=204798, cache_read=1, cache_creation=1,
                                         model="Atria-Dawn-Preview"))
        self.assertEqual(context.measure_context(self.conn, env), (204800, 256000, "Atria-Dawn-Preview"))
        self.assertEqual(context.context_line(self.conn, env),
                         (0, "context: 80% (204800/256000) model=Atria-Dawn-Preview"))
        # an unmapped string model keeps its stated text
        self.register("unmapped", "unmapped1", "/w/unmapped")
        self.write_transcript(home, "/w/unmapped", "unmapped1", _assistant(model="claude-sonnet-x"))
        self.assertEqual(context.measure_context(
            self.conn, {"CLAUDE_HOME": home, "CLAUDE_CODE_SESSION_ID": "unmapped1"}),
            "no context window for model claude-sonnet-x")
        # every otherwise usable record skipped reports the all-skipped reason
        self.register("all-skipped", "all-skipped1", "/w/all-skipped")
        self.write_transcript(home, "/w/all-skipped", "all-skipped1",
                              _assistant(model="<synthetic>"),
                              {**_assistant(input_tokens=5), "isApiErrorMessage": True})
        self.assertEqual(context.measure_context(
            self.conn, {"CLAUDE_HOME": home, "CLAUDE_CODE_SESSION_ID": "all-skipped1"}),
            "no main-chain usage record")
        # a terminal top-level API-error record is skipped; the preceding real record is measured
        self.register("fallback", "fallback1", "/w/fallback")
        self.write_transcript(home, "/w/fallback", "fallback1",
                              _assistant(input_tokens=100, cache_read=2, cache_creation=3,
                                         model="Atria-Dawn-Preview"),
                              {**_assistant(input_tokens=999, model="Atria-Dawn-Preview"),
                               "isApiErrorMessage": True})
        self.assertEqual(context.measure_context(
            self.conn, {"CLAUDE_HOME": home, "CLAUDE_CODE_SESSION_ID": "fallback1"}),
            (105, 256000, "Atria-Dawn-Preview"))
        # a skip is a skip, not a stop: a `<`-prefixed synthetic and a terminal API-error record in
        # the middle do not end the scan, so the later real main-chain record is the one measured
        self.register("mid-skip", "mid-skip1", "/w/mid-skip")
        self.write_transcript(home, "/w/mid-skip", "mid-skip1",
                              _assistant(input_tokens=1, model="<synthetic>"),
                              {**_assistant(input_tokens=2, model="Atria-Dawn-Preview"),
                               "isApiErrorMessage": True},
                              _assistant(input_tokens=7, cache_read=8, cache_creation=9,
                                         model="Atria-Dawn-Preview"))
        self.assertEqual(context.measure_context(
            self.conn, {"CLAUDE_HOME": home, "CLAUDE_CODE_SESSION_ID": "mid-skip1"}),
            (24, 256000, "Atria-Dawn-Preview"))
        # a selected empty-string model and a selected non-string model are both unreadable
        self.register("empty-model", "empty-model1", "/w/empty-model")
        self.write_transcript(home, "/w/empty-model", "empty-model1", _assistant(model=""))
        self.assertEqual(context.measure_context(
            self.conn, {"CLAUDE_HOME": home, "CLAUDE_CODE_SESSION_ID": "empty-model1"}),
            "transcript unreadable")
        self.register("nonstr-model", "nonstr-model1", "/w/nonstr-model")
        self.write_transcript(home, "/w/nonstr-model", "nonstr-model1", _assistant(model=5))
        self.assertEqual(context.measure_context(
            self.conn, {"CLAUDE_HOME": home, "CLAUDE_CODE_SESSION_ID": "nonstr-model1"}),
            "transcript unreadable")
        # R1: neither docstring still states one universal threshold
        self.assertNotIn("at least 50", context.__doc__)
        self.assertNotIn("at 50% or more", context.pm_refresh_gate.__doc__)

    def test_context_line_floor_percentage_and_text(self):
        home = os.path.join(self.tmp.name, "home")
        env = {"CLAUDE_HOME": home, "CLAUDE_CODE_SESSION_ID": "cl1"}
        self.register("cl", "cl1", "/w/cl")
        for used, pct in ((0, 0), (1, 0), (9999, 0), (10000, 1), (499999, 49), (500000, 50), (1000000, 100)):
            with self.subTest(used=used):
                self.write_transcript(home, "/w/cl", "cl1", _assistant(input_tokens=used))
                self.assertEqual(context.context_line(self.conn, env),
                                 (0, f"context: {pct}% ({used}/1000000) model=claude-opus-5-5"))
        os.remove(context.transcript_path({"cwd": "/w/cl", "native_id": "cl1"}, env))
        self.assertEqual(context.context_line(self.conn, env), (2, "context: unavailable (transcript not found)"))


class TestPmRefreshGate(CBase):
    """Direct `context.pm_refresh_gate(conn, env)` rule tests."""

    def gate(self, env):
        return context.pm_refresh_gate(self.conn, env)

    def test_pm_context_49_percent_permits(self):
        self.default_roster()
        self.register_as_pm("pm-49", "pm-49", "/work/pm-49")
        self.assertEqual(self.gate(self.claude_env("pm-49")), (0, []))

    def test_pm_context_50_percent_refuses(self):
        self.default_roster()
        self.register_as_pm("pm-50", "pm-50", "/work/pm-50")
        rc, lines = self.gate(self.claude_env("pm-50"))
        self.assertEqual(rc, 1)
        self.assertTrue(any("pm context 50%: commits, pushes, and rebases are refused until the pm seat is "
                            "handed over; run anjir refresh" in l for l in lines), lines)

    def test_atria_79_80_and_opus_49_50_boundaries(self):
        """R2/AC2: the gate reads the measured model's own threshold; Atria 79 permits / 80 refuses,
        and Opus 49 permits / 50 refuses."""
        home = os.path.join(self.tmp.name, "home")
        self.default_roster()
        for native, model, used, expected in (
                ("atria-79", "Atria-Dawn-Preview", 202240, (0, [])),
                ("atria-80", "Atria-Dawn-Preview", 204800, (1, [(
                    "anjir gate: pm context 80%: commits, pushes, and rebases are refused until the pm "
                    "seat is handed over; run anjir refresh")])),
                ("opus-49", "claude-opus-5-5", 490000, (0, [])),
                ("opus-50", "claude-opus-5-5", 500000, (1, [(
                    "anjir gate: pm context 50%: commits, pushes, and rebases are refused until the pm "
                    "seat is handed over; run anjir refresh")])),
        ):
            with self.subTest(native=native):
                self.register_as_pm(native, native, f"/work/{native}")
                self.write_transcript(home, f"/work/{native}", native,
                                      _assistant(input_tokens=used, model=model))
                self.assertEqual(self.gate({"CLAUDE_HOME": home, "CLAUDE_CODE_SESSION_ID": native}),
                                 expected)

    def test_pm_refresh_rule_only_measures_named_claude_pm(self):
        self.default_roster()
        # a registered non-PM Claude caller at/above 50%: no new line, no refusal
        self.register("claude-other", "non-pm-claude", "/work/non-pm")
        self.assertEqual(self.gate(self.claude_env("non-pm-claude")), (0, []))
        # a Codex caller: no new line
        self.register("codex-x", "t1", "/work/codex", harness="codex")
        self.assertEqual(self.gate({"CLAUDE_CODE_SESSION_ID": "non-pm-claude", "CODEX_THREAD_ID": "t1"}), (0, []))
        # an unregistered caller: no new line
        self.assertEqual(self.gate(self.claude_env("nobody")), (0, []))
        # a terminal (no variables): no new line
        self.assertEqual(self.gate({}), (0, []))
        # the non-PM Claude caller gets no PM line even with an invalid roster or unavailable context
        self.write_roster("this is not toml = = =\n")
        self.assertEqual(self.gate(self.claude_env("non-pm-claude")), (0, []))
        self.default_roster()
        self.register("bad", "malformed-pm", "/work/malformed-pm")
        self.assertEqual(self.gate(self.claude_env("malformed-pm")), (0, []))

    def test_missing_roster_named_pm_at_50_percent_is_not_refused(self):
        # SO2a §3.3: a fresh installation ships a `pm` default seat, so a caller named pm resolves it and
        # the gate refuses at 50%. A fresh empty installation (no defaults) is the no-seat case.
        self.register_as_pm("pm-50", "pm-50", "/work/pm-50")
        with mock.patch("anjirlib.core.config_codec.load_defaults",
                        return_value={"version": "0.0.0", "entities": []}):
            self.assertEqual(self.gate(self.claude_env("pm-50")), (0, []))
        # The rule reads the caller's project selection, so a project whose selection removes the pm seat
        # is not refused even though the installation has one.
        home = os.path.join(self.tmp.name, "selection-home")
        pointer = os.path.join(self.tmp.name, "selection.toml")
        with open(pointer, "w") as f:
            f.write('schema=1\nid="proj"\nseats=["dev"]\n')
        self.conn.execute("INSERT OR REPLACE INTO projects VALUES (?, ?, ?, ?)", ("proj", pointer, 1.0, None))
        self.default_roster()
        self.register("claude-pm-selected", "pm-selected", "/work/pm-selected", project="proj")
        self.raw_occupy("claude-pm-selected", "pm")
        self.write_transcript(home, "/work/pm-selected", "pm-selected", _assistant(input_tokens=500000))
        self.assertEqual(self.gate({"CLAUDE_HOME": home, "CLAUDE_CODE_SESSION_ID": "pm-selected"}), (0, []))

    def test_invalid_roster_named_pm_at_50_percent_fails_open_with_one_line(self):
        # SO2a §3.4/§3.6: the retired file is not a runtime source, so an invalid one no longer fails the
        # gate open; the seeded `pm` default still resolves and the 50% rule refuses.
        self.write_roster("this is not toml = = =\n")
        self.register_as_pm("pm-50", "pm-50", "/work/pm-50")
        rc, lines = self.gate(self.claude_env("pm-50"))
        self.assertEqual(rc, 1)
        self.assertEqual(len(lines), 1)
        self.assertTrue(lines[0].startswith("anjir gate: pm context 50%"))

    def test_unavailable_context_named_pm_fails_open_with_one_line(self):
        self.default_roster()
        self.register_as_pm("pm-bad", "malformed-pm", "/work/malformed-pm")
        rc, lines = self.gate(self.claude_env("malformed-pm"))
        self.assertEqual(rc, 0)
        self.assertEqual(len(lines), 1)
        self.assertEqual(lines, ["anjir gate: context percentage unavailable; PM refresh gate not enforced"])

    def test_claimed_handoff_without_rename_does_not_lift(self):
        self.default_roster()
        self.register_as_pm("pm", PM_NATIVE, PM_CWD)
        # a claimed handoff does not rename the holder's row: the name is still pm, so it refuses
        with self.conn:
            self.conn.execute("INSERT INTO handoffs (id, key, project_id, cwd, author_harness, author_native,"
                              " author_name, title, body, state, claimed_by, claimed_native, created_at, updated_at)"
                              " VALUES ('h1','k','p','/w','claude',?,'pm','t','b','open',?,?,1,1)",
                              (PM_NATIVE, PM_NATIVE, PM_NATIVE))
        rc, lines = self.gate(self.claude_env(PM_NATIVE))
        self.assertEqual(rc, 1)

    def test_successor_pm_below_threshold_is_permitted(self):
        self.default_roster()
        self.register_as_pm("successor-pm", "successor-pm", "/work/successor")
        self.assertEqual(self.gate(self.claude_env("successor-pm")), (0, []))

    def test_gate_harness_threshold_and_refusal_text(self):
        home = os.path.join(self.tmp.name, "home")
        line = ("anjir gate: pm context {p}%: commits, pushes, and rebases are refused until the pm seat is handed "
                "over; run anjir refresh")
        self.default_roster()
        self.register_as_pm("pm", "g-pm", "/w/g")
        env = {"CLAUDE_HOME": home, "CLAUDE_CODE_SESSION_ID": "g-pm"}
        for used, expected in ((499999, (0, [])), (500000, (1, [line.format(p=50)])),
                               (1000000, (1, [line.format(p=100)]))):
            with self.subTest(used=used):
                self.write_transcript(home, "/w/g", "g-pm", _assistant(input_tokens=used))
                self.assertEqual(context.pm_refresh_gate(self.conn, env), expected)
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "g-pm"}):  # None means no caller, not os.environ
            self.assertEqual(context.pm_refresh_gate(self.conn, None), (0, []))
        self.conn.execute("DELETE FROM sessions WHERE name='claude-g-pm'")
        self.register("codex-g", "g-cx", "/w/g", harness="codex")
        self.assertEqual(context.pm_refresh_gate(self.conn, {"CODEX_THREAD_ID": "g-cx", "CLAUDE_HOME": home}), (0, []))
        # §3.5: a measurable record whose token count is far above the window still refuses; the rule
        # compares integer percentages, so no float conversion of the count can overflow.
        self.register_as_pm("pm", "g-pm2", "/w/g2")
        self.write_transcript(home, "/w/g2", "g-pm2", _assistant(input_tokens=10 ** 400))
        rc, lines = context.pm_refresh_gate(self.conn, {"CLAUDE_HOME": home, "CLAUDE_CODE_SESSION_ID": "g-pm2"})
        self.assertEqual(rc, 1)
        self.assertTrue(lines[0].startswith("anjir gate: pm context "), lines)
        self.assertTrue(lines[0].endswith("run anjir refresh"), lines)


class TestAcceptedHandover(HBase):
    """§3.8: accept transfers the pm occupancy to the receiver; the former holder keeps its handle."""

    def offer_canonical(self):
        # HBase binds claude-aaaa1111 -> aaaa1111-pm at pm@p; re-bind the canonical PM fixture native id
        # and cwd to that same address, then offer from it.
        self.conn.execute("UPDATE occupancies SET state='ended', ended_reason='released'"
                          " WHERE seat='project-manager' AND state='active'")
        with anjir.tx(self.conn):
            anjir._bind_session(self.conn, "claude-63f60c4f", "claude", PM_NATIVE, None, PM_CWD, None, "t")
            self.conn.execute("UPDATE sessions SET project_id='p' WHERE name='claude-63f60c4f'")
            occupancy.occupy(self.conn, anjir.get_session(self.conn, "claude-63f60c4f"), "pm", None, "register")
        return anjir.handover_offer(self.conn, "pm", self.file, env={"CLAUDE_CODE_SESSION_ID": PM_NATIVE})

    def test_accepted_handover_same_native_id_lifts_without_context_line(self):
        self.offer_canonical()
        out = core_handover.handover_accept(self.conn, "pm", adapters=self.ad,
                                            env={"CLAUDE_CODE_SESSION_ID": "bbbb2222-rx"})
        self.assertIn("you now hold seat project-manager", out)
        # the receiver holds pm@p; the former holder keeps its handle and no longer holds the seat
        self.assertEqual(anjir.get_session(self.conn, "pm@p")["native_id"], "bbbb2222-rx")
        self.assertEqual(anjir.session_by_native(self.conn, "claude", PM_NATIVE)["name"], "claude-63f60c4f")
        rc, lines = context.pm_refresh_gate(self.conn, {"CLAUDE_CODE_SESSION_ID": PM_NATIVE,
                                                        "CLAUDE_HOME": CLAUDE_HOME})
        self.assertEqual((rc, lines), (0, []))


class TestGateCli(CBase):
    """The separate CLI integration tests for the `anjir gate` PM refresh extension."""

    def blocked(self):
        """Create one open blocking block whose requester is the caller named `pm`."""
        self.conn.execute("INSERT INTO conversations(id, project_id, cross_project, max_hops, peer_extensions,"
                          " created_at, hops_auto) VALUES('c1','p',0,12,1,1,0)")
        # requester pm@p asks 'other'; 'other' answers blocking to pm@p (the seat address, §3.5)
        self.conn.execute("INSERT INTO sessions(name, harness, native_id, socket, cwd, project_id, last_model,"
                          " model_source, last_seen) VALUES('other','claude','other-nid',NULL,'/w','p',NULL,'t',1)")
        self.conn.execute("INSERT INTO messages(msg_id, recipient, conv_id, sender, body, status, created_at,"
                          " updated_at, expects_reply, kind) VALUES('q1','other','c1','pm@p','please review','sent',"
                          "1,1,1,'message')")
        self.conn.execute("INSERT INTO messages(msg_id, recipient, conv_id, sender, body, status, created_at,"
                          " updated_at, verdict, reply_to, expects_reply, kind, verdict_waived)"
                          " VALUES('b1','pm@p','c1','other','blocking: fix x','sent',2,2,'blocking','q1',1,'message',0)")
        self.conn.commit()

    def run_gate(self, env):
        out, err = io.StringIO(), io.StringIO()
        with mock.patch.object(sessions.adapters_module, "ADAPTERS", {"claude": _NoAdapter(), "codex": _NoAdapter()}), \
             mock.patch.object(sessions, "project_id", return_value="p"), \
             mock.patch.dict(os.environ, {"ANJIR_DB": self.db, **env}, clear=True), \
             contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            rc = anjir.main(["gate"])
        return rc, out.getvalue(), err.getvalue()

    @staticmethod
    def gate_lines(err):
        """Only the product lines; ignore interpreter ResourceWarning noise from the readonly connection."""
        return [l for l in err.splitlines() if l.startswith("anjir gate")]

    def test_gate_pm_context_refusal_exits_ten_on_stderr(self):
        self.default_roster()
        self.register_as_pm("pm", "pm-atria-80", "/work/pm-atria-80")
        self.blocked()
        rc, out, err = self.run_gate(self.claude_env("pm-atria-80"))
        self.assertEqual(rc, 10)
        self.assertEqual(out, "")
        lines = self.gate_lines(err)
        self.assertTrue(any("open block" in l for l in lines), lines)
        self.assertTrue(any("pm context" in l for l in lines), lines)
        # the unchanged block lines precede the PM refusal
        self.assertLess(next(i for i, l in enumerate(lines) if "open block" in l),
                        next(i for i, l in enumerate(lines) if "pm context" in l))

    def test_gate_open_block_and_malformed_pm_context_keeps_block_refusal(self):
        self.default_roster()
        self.register_as_pm("pm", "malformed-pm", "/work/malformed-pm")
        self.blocked()
        rc, out, err = self.run_gate(self.claude_env("malformed-pm"))
        self.assertEqual(rc, 10)
        self.assertEqual(out, "")
        lines = self.gate_lines(err)
        self.assertTrue(any("open block" in l for l in lines), lines)
        self.assertTrue(any("context percentage unavailable; PM refresh gate not enforced" in l for l in lines),
                        lines)
