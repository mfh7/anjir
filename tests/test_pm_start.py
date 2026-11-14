"""PM-START: `anjir pm start` resolves the repo, the harness and the model, then calls the pm-launch path."""
import argparse
import contextlib
import io
import json
import os
import shlex
import shutil
import sqlite3
import subprocess
import tempfile
from unittest import mock

from support import Base
import anjir
import anjirlib.core.config as config
import anjirlib.core.db as db
import anjirlib.core.pm_launcher as pm_launcher
import anjirlib.core.pm_start as pm_start
import anjirlib.core.seat_sandbox as seat_sandbox
import anjirlib.core.sessions as sessions
from anjirlib.core.errors import AnjirError

GIT_ENV = {
    "GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_SYSTEM": os.devnull, "GIT_CONFIG_NOSYSTEM": "1",
    "GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t",
}
OPUS = "claude-opus-5-5"
SOL = "openai/gpt-6.1-sol"
CLAUDE_PROMPT = "Run: anjir register --name project-manager"
PI_PROMPT = "Run: anjir register --harness pi --name project-manager"
REAL_WORKTREES_BASE = pm_start._worktrees_base  # setUp redirects the module attribute; this keeps the real one
REAL_RUN = subprocess.run
REAL_OPEN = open


class PmStartTest(Base):
    def setUp(self):
        super().setUp()
        self.root = os.path.realpath(tempfile.mkdtemp(dir=os.environ["TMPDIR"]))
        self.addCleanup(shutil.rmtree, self.root, True)
        self.base = os.path.join(self.root, "wt-base")  # stands for ~/work/worktrees
        p = mock.patch.object(pm_start, "_worktrees_base", return_value=self.base)
        p.start()
        self.addCleanup(p.stop)
        # the fake pm-launch: records its keyword arguments and returns instead of exec'ing
        self.launches = []
        p = mock.patch.object(pm_launcher, "launch", side_effect=self._fake_launch)
        p.start()
        self.addCleanup(p.stop)
        self.repo = self.make_repo("alpha", "alphaid")

    def _fake_launch(self, argv, **kwargs):
        # the real launcher's harness rule must accept what pm start built (permission mode, family, options)
        self.assertEqual(seat_sandbox.validate_pm_harness(list(argv), {}), argv[0])
        self.launches.append({"argv": list(argv), **kwargs})
        return 0

    def make_repo(self, name, project_id):
        path = os.path.join(self.root, name)
        os.makedirs(os.path.join(path, ".anjir"))
        with open(os.path.join(path, ".anjir", "project.toml"), "w", encoding="utf-8") as handle:
            handle.write(f'schema=1\nid="{project_id}"\n')
        env = {**os.environ, **GIT_ENV}
        for args in (("init", "-q"), ("add", "-A"), ("commit", "-q", "-m", "root")):
            subprocess.run(["git", "-C", path, *args], check=True, capture_output=True, timeout=20, env=env)
        return path

    def start(self, *args, cwd=None):
        err = io.StringIO()
        with contextlib.chdir(cwd or self.repo), contextlib.redirect_stderr(err):
            code = anjir.main(["pm", "start", *args])
        return code, err.getvalue()

    def remembered(self):
        with open(pm_start.state_path(), encoding="utf-8") as handle:
            return json.load(handle)["projects"]

    # -- the launch it builds ---------------------------------------------------------------------------
    def test_first_use_defaults_to_claude_opus_and_remembers_nothing(self):
        code, err = self.start()
        self.assertEqual((code, err), (0, ""))
        (launch,) = self.launches
        self.assertEqual(launch["argv"], ["claude", "--model", OPUS, "--permission-mode", "auto", CLAUDE_PROMPT])
        self.assertEqual(launch["project_root"], self.repo)
        self.assertEqual(launch["worktrees_root"], os.path.join(self.base, "alpha"))
        self.assertEqual(launch["model"], OPUS)
        self.assertTrue(os.path.isdir(launch["worktrees_root"]))
        self.assertFalse(os.path.exists(pm_start.state_path()))  # a default is never written down

    def test_root_is_the_git_toplevel_from_a_subdirectory(self):
        sub = os.path.join(self.repo, "deep", "dir")
        os.makedirs(sub)
        self.assertEqual(self.start(cwd=sub)[0], 0)
        self.assertEqual(self.launches[0]["project_root"], self.repo)
        self.assertEqual(self.launches[0]["worktrees_root"], os.path.join(self.base, "alpha"))

    def test_worktrees_root_uses_the_main_repo_name_from_a_linked_worktree(self):
        linked = os.path.join(self.root, "feature-branch")
        subprocess.run(["git", "-C", self.repo, "worktree", "add", "-q", "-b", "feature", linked], check=True,
                       capture_output=True, timeout=20, env={**os.environ, **GIT_ENV})
        self.assertEqual(self.start(cwd=linked)[0], 0)
        self.assertEqual(self.launches[-1]["project_root"], linked)
        self.assertEqual(self.launches[-1]["worktrees_root"], os.path.join(self.base, "alpha"))
        self.assertEqual(pm_start.repo_name(self.repo), "alpha")

    def test_outside_a_git_repo_refuses_exit_2(self):
        outside = os.path.join(self.root, "plain")
        os.makedirs(outside)
        code, err = self.start(cwd=outside)
        self.assertEqual(code, 2)
        self.assertIn("inside a git repository", err)
        self.assertEqual(self.launches, [])
        self.assertFalse(os.path.exists(self.base))

    def test_extra_argv_follows_the_double_dash_and_can_name_the_permission_mode(self):
        self.assertEqual(self.start("--", "--verbose")[0], 0)
        self.assertEqual(self.launches[-1]["argv"],
                         ["claude", "--model", OPUS, "--permission-mode", "auto", "--verbose", CLAUDE_PROMPT])
        self.assertEqual(self.start("--", "--permission-mode", "plan")[0], 0)
        self.assertEqual(self.launches[-1]["argv"],
                         ["claude", "--model", OPUS, "--permission-mode", "plan", CLAUDE_PROMPT])
        self.assertEqual(self.start("--harness", "pi", "--model", SOL, "--", "--x")[0], 0)
        self.assertEqual(self.launches[-1]["argv"], ["pi", "--model", SOL, "--x", PI_PROMPT])

    def test_the_initial_prompt_makes_the_new_session_take_its_seat(self):
        self.assertEqual(self.start()[0], 0)
        self.assertEqual(self.launches[-1]["argv"][-1], "Run: anjir register --name project-manager")
        self.assertEqual(self.start("--harness", "pi", "--model", SOL)[0], 0)
        self.assertEqual(self.launches[-1]["argv"][-1], "Run: anjir register --harness pi --name project-manager")

    def test_an_initial_prompt_in_the_extra_argv_is_left_alone(self):
        self.assertEqual(self.start("--", "my own prompt", "--verbose")[0], 0)
        self.assertEqual(self.launches[-1]["argv"],
                         ["claude", "--model", OPUS, "--permission-mode", "auto", "my own prompt", "--verbose"])
        self.assertEqual(self.start("--", "--permission-mode=plan", "my own prompt")[0], 0)
        self.assertEqual(self.launches[-1]["argv"],
                         ["claude", "--model", OPUS, "--permission-mode=plan", "my own prompt"])
        self.assertEqual(self.start("--harness", "pi", "--model", SOL, "--", "my own prompt")[0], 0)
        self.assertEqual(self.launches[-1]["argv"], ["pi", "--model", SOL, "my own prompt"])
        # an option value is not a prompt: the seat prompt is still added
        self.assertEqual(self.start("--harness", "claude", "--model", OPUS, "--", "--permission-mode=plan",
                                    "--effort", "high")[0], 0)
        self.assertEqual(self.launches[-1]["argv"][-1], CLAUDE_PROMPT)

    def test_resume_continue_and_print_options_keep_their_own_input(self):
        base = ["claude", "--model", OPUS, "--permission-mode", "auto"]
        for flag in ("--resume", "-r", "--continue", "-c", "--print", "-p"):
            for extra in ([flag], [flag, "abc"], ["--verbose", flag]):
                self.assertEqual(self.start("--", *extra)[0], 0)
                self.assertEqual(self.launches[-1]["argv"], base + extra, extra)
        for extra in (["--resume=abc"], ["--print=x"], ["--continue=y"]):
            self.assertEqual(self.start("--", *extra)[0], 0)
            self.assertEqual(self.launches[-1]["argv"], base + extra, extra)
        for flag in ("--resume", "-r", "--print", "-p"):  # Pi too: the guard is by token, not by harness
            self.assertEqual(self.start("--harness", "pi", "--model", SOL, "--", flag)[0], 0)
            self.assertEqual(self.launches[-1]["argv"], ["pi", "--model", SOL, flag], flag)
        # a look-alike is not one of them: the seat prompt is still added
        self.assertEqual(self.start("--harness", "claude", "--model", OPUS, "--", "--resume-x")[0], 0)
        self.assertEqual(self.launches[-1]["argv"][-1], CLAUDE_PROMPT)

    def test_each_initial_prompt_is_a_valid_register_command(self):
        """AC7: the prompt minus `Run: anjir ` parses with anjir's own parser as `register`."""
        class Parsed(Exception):
            pass

        real = argparse.ArgumentParser.parse_args
        seen = []

        def capture(parser, args=None, namespace=None):
            seen.append(real(parser, args, namespace))
            raise Parsed

        for harness, prompt in pm_start.INITIAL_PROMPTS.items():
            prefix = "Run: anjir "
            self.assertTrue(prompt.startswith(prefix), prompt)
            argv = shlex.split(prompt[len(prefix):])
            with mock.patch.object(argparse.ArgumentParser, "parse_args", capture):
                with self.assertRaises(Parsed):
                    anjir.main(argv)
            ns = seen[-1]
            self.assertEqual((ns.cmd, ns.name), ("register", "project-manager"), harness)
            self.assertEqual(ns.harness, "pi" if harness == "pi" else None, harness)

    def test_a_model_in_the_extra_argv_is_refused(self):
        for extra in (["--model", SOL], [f"--model={SOL}"]):
            code, err = self.start("--", *extra)
            self.assertEqual(code, 2, extra)
            self.assertIn("pm start --model", err)
        self.assertEqual(self.launches, [])

    # -- remembered choice ------------------------------------------------------------------------------
    def test_a_given_model_is_remembered_with_its_derived_harness_and_reused(self):
        self.assertEqual(self.start("--model", OPUS)[0], 0)
        self.assertEqual(self.remembered(), {"alphaid": {"harness": "claude", "model": OPUS}})
        # only --model given: the harness comes from the model id (provider/model is Pi), replacing claude
        self.assertEqual(self.start("--model", SOL)[0], 0)
        self.assertEqual(self.launches[-1]["argv"], ["pi", "--model", SOL, PI_PROMPT])
        self.assertEqual(self.remembered(), {"alphaid": {"harness": "pi", "model": SOL}})
        self.assertEqual(self.start()[0], 0)
        self.assertEqual(self.launches[-1]["argv"], ["pi", "--model", SOL, PI_PROMPT])
        self.assertEqual(self.start("--model", OPUS)[0], 0)  # and back: claude-* is Claude
        self.assertEqual(self.launches[-1]["argv"][:3], ["claude", "--model", OPUS])
        self.assertEqual(self.remembered()["alphaid"], {"harness": "claude", "model": OPUS})

    def test_model_alone_derives_the_harness_when_nothing_is_remembered(self):
        self.assertEqual(self.start("--model", SOL)[0], 0)
        self.assertEqual(self.launches[-1]["argv"], ["pi", "--model", SOL, PI_PROMPT])
        self.assertEqual(self.remembered(), {"alphaid": {"harness": "pi", "model": SOL}})

    def test_a_model_that_does_not_fit_the_harness_is_refused_and_not_remembered(self):
        for harness, model in (("pi", OPUS), ("claude", SOL), ("claude", "plain-model"), ("pi", "plain-model")):
            code, err = self.start("--harness", harness, "--model", model)
            self.assertEqual(code, 2, (harness, model))
            self.assertIn(f"model {model} is not for harness {harness}", err)
        self.assertEqual(self.launches, [])
        self.assertFalse(os.path.exists(pm_start.state_path()))

    def test_a_remembered_pair_that_does_not_fit_is_refused_and_left_alone(self):
        os.makedirs(os.path.dirname(pm_start.state_path()), exist_ok=True)
        text = json.dumps({"schema": 1, "projects": {"alphaid": {"harness": "claude", "model": SOL}}})
        with open(pm_start.state_path(), "w", encoding="utf-8") as handle:
            handle.write(text)
        code, err = self.start()
        self.assertEqual(code, 2)
        self.assertIn(f"model {SOL} is not for harness claude", err)
        self.assertEqual(self.launches, [])
        with open(pm_start.state_path(), encoding="utf-8") as handle:
            self.assertEqual(handle.read(), text)

    def test_choice_is_per_project(self):
        other = self.make_repo("beta", "betaid")
        self.assertEqual(self.start("--model", SOL)[0], 0)
        self.assertEqual(self.start(cwd=other)[0], 0)
        self.assertEqual(self.launches[-1]["model"], OPUS)
        self.assertEqual(self.launches[-1]["worktrees_root"], os.path.join(self.base, "beta"))
        self.assertEqual(set(self.remembered()), {"alphaid"})

    def test_pi_without_a_model_refuses_and_names_the_flag(self):
        code, err = self.start("--harness", "pi")
        self.assertEqual(code, 2)
        self.assertIn("--model", err)
        self.assertEqual(self.launches, [])
        self.assertFalse(os.path.exists(pm_start.state_path()))

    def test_pi_choice_is_remembered_and_a_bare_start_reuses_it(self):
        self.assertEqual(self.start("--harness", "pi", "--model", SOL)[0], 0)
        self.assertEqual(self.remembered(), {"alphaid": {"harness": "pi", "model": SOL}})
        self.assertEqual(self.start()[0], 0)
        self.assertEqual(self.launches[-1]["argv"], ["pi", "--model", SOL, PI_PROMPT])

    def test_another_harness_drops_the_remembered_model(self):
        self.assertEqual(self.start("--harness", "pi", "--model", SOL)[0], 0)
        self.assertEqual(self.start("--harness", "claude")[0], 0)
        self.assertEqual(self.launches[-1]["model"], OPUS)  # Claude default, not Pi's Sol
        self.assertEqual(self.remembered()["alphaid"], {"harness": "claude", "model": OPUS})
        code, err = self.start("--harness", "pi")  # and back: Pi has no default, the Claude model is not Pi's
        self.assertEqual(code, 2)
        self.assertIn("--model", err)

    def test_an_invalid_sidecar_is_ignored_and_then_replaced(self):
        os.makedirs(os.path.dirname(pm_start.state_path()), exist_ok=True)
        for text in ("not json", '{"schema": 9, "projects": {}}', '{"schema": 1, "projects": []}',
                     '{"schema": 1, "projects": {"alphaid": {"harness": "codex", "model": "x"}}}'):
            with open(pm_start.state_path(), "w", encoding="utf-8") as handle:
                handle.write(text)
            self.assertEqual(self.start()[0], 0, text)
            self.assertEqual(self.launches[-1]["model"], OPUS, text)
        self.assertEqual(self.start("--model", OPUS)[0], 0)
        self.assertEqual(self.remembered(), {"alphaid": {"harness": "claude", "model": OPUS}})

    def test_the_choice_lives_beside_the_ledger_and_never_bumps_user_version(self):
        self.assertEqual(self.start()[0], 0)  # first connect settles the ledger's own version
        conn = db.connect(self.db, readonly=True)
        before = conn.execute("PRAGMA user_version").fetchone()[0]
        conn.close()
        self.assertEqual(self.start("--model", SOL)[0], 0)
        conn = db.connect(self.db, readonly=True)
        after = conn.execute("PRAGMA user_version").fetchone()[0]
        conn.close()
        self.assertEqual(before, after)
        self.assertEqual(os.path.dirname(pm_start.state_path()), os.path.dirname(os.path.abspath(self.db)))
        self.assertEqual(os.path.basename(pm_start.state_path()), "pm-start.json")

    # -- seat policy ------------------------------------------------------------------------------------
    def test_a_model_the_seat_does_not_allow_refuses_listing_the_allowed_ones(self):
        code, err = self.start("--model", "zai/glm-5.3")
        self.assertEqual(code, 2)
        self.assertIn("project-manager", err)
        self.assertIn(OPUS, err)
        self.assertIn(SOL, err)
        self.assertEqual(self.launches, [])
        self.assertFalse(os.path.exists(pm_start.state_path()))  # a refused choice is not remembered

    def test_a_remembered_model_the_seat_no_longer_allows_refuses(self):
        os.makedirs(os.path.dirname(pm_start.state_path()), exist_ok=True)
        with open(pm_start.state_path(), "w", encoding="utf-8") as handle:
            json.dump({"schema": 1, "projects": {"alphaid": {"harness": "claude", "model": "claude-gone-5"}}}, handle)
        code, err = self.start()
        self.assertEqual(code, 2)
        self.assertIn("claude-gone-5", err)
        self.assertIn("permitted models", err)
        self.assertEqual(self.launches, [])

    def test_a_launcher_refusal_is_reported_with_its_own_code(self):
        with mock.patch.object(pm_launcher, "launch", side_effect=anjir.AnjirError("pm-launch: boom", 2)):
            code, err = self.start()
        self.assertEqual((code, err), (2, "anjir: pm-launch: boom\n"))

    # -- shipped defaults -------------------------------------------------------------------------------
    def test_shipped_project_manager_allows_opus_first_then_sol(self):
        seat = config.effective(self.conn, None)["seats"]["project-manager"]
        self.assertEqual(seat["allowed_models"], [OPUS, SOL])
        self.assertEqual(seat["actors"], ["opus", "sol"])

    # -- mutation hardening: seams, arguments, exact texts ------------------------------------------------
    def bare_repo(self, name):
        path = os.path.join(self.root, name)
        subprocess.run(["git", "init", "-q", "--bare", path], check=True, capture_output=True, timeout=20,
                       env={**os.environ, **GIT_ENV})
        return os.path.realpath(path)

    def test_worktrees_base_is_work_worktrees_under_home(self):
        home = os.path.join(self.root, "home")
        with mock.patch.dict(os.environ, {"HOME": home}):
            self.assertEqual(REAL_WORKTREES_BASE(), os.path.join(home, "work", "worktrees"))

    def test_repo_name_asks_git_with_stdin_closed_and_a_20_second_limit(self):
        calls = []

        def spy(*args, **kwargs):
            calls.append((args, kwargs))
            return REAL_RUN(*args, **kwargs)

        with mock.patch.object(pm_start.subprocess, "run", side_effect=spy):
            self.assertEqual(pm_start.repo_name(self.repo), "alpha")
        (args, kwargs), = calls
        self.assertEqual(args, (["git", "-C", self.repo, "rev-parse", "--git-common-dir"],))
        self.assertEqual(kwargs, {"capture_output": True, "text": True, "stdin": subprocess.DEVNULL, "timeout": 20})

    def test_repo_name_falls_back_to_the_root_name_when_git_cannot_say(self):
        root = os.path.join(self.root, "somewhere", "folder")
        failed = subprocess.CompletedProcess([], 128, stdout="elsewhere/.git\n", stderr="")
        empty = subprocess.CompletedProcess([], 0, stdout="", stderr="")
        for label, effect in (("nonzero exit", failed), ("empty output", empty), ("no git", OSError("no git")),
                              ("timeout", subprocess.TimeoutExpired("git", 20))):
            with mock.patch.object(pm_start.subprocess, "run", side_effect=[effect]):
                self.assertEqual(pm_start.repo_name(root), "folder", label)

    def test_repo_name_of_a_bare_repository_drops_only_the_git_suffix(self):
        self.assertEqual(pm_start.repo_name(self.bare_repo("proj.git")), "proj")
        self.assertEqual(pm_start.repo_name(self.bare_repo("a.git")), "a")
        self.assertEqual(pm_start.repo_name(self.bare_repo("plainrepo")), "plainrepo")

    def test_read_state_refuses_a_non_object_and_reads_valid_entries(self):
        path = os.path.join(self.root, "state.json")
        for text in ("[]", "[1, 2]", '"x"', "1", '{"schema": 1}', '{"schema": 1, "projects": 3}'):
            with open(path, "w", encoding="utf-8") as handle:
                handle.write(text)
            self.assertEqual(pm_start._read_state(path), {}, text)
        with open(path, "w", encoding="utf-8") as handle:
            handle.write('{"schema": 1, "projects": {"p": {"harness": "pi", "model": "a/b"}, "q": {"harness": "pi",'
                         ' "model": ""}}}')
        self.assertEqual(pm_start._read_state(path), {"p": {"harness": "pi", "model": "a/b"}})

    def test_the_sidecar_is_read_and_written_as_utf_8(self):
        path = os.path.join(self.root, "enc", "state.json")
        opened = []

        def spy(file, *args, **kwargs):
            opened.append((os.fspath(file), kwargs.get("encoding")))
            return REAL_OPEN(file, *args, **kwargs)

        with mock.patch("builtins.open", side_effect=spy):
            pm_start._write_state(path, {"p": {"harness": "claude", "model": OPUS}})
            pm_start._read_state(path)
        mine = [entry for entry in opened if entry[0].startswith(path)]
        self.assertEqual(len(mine), 2, opened)
        self.assertEqual([enc for _, enc in mine], ["utf-8", "utf-8"])

    def test_write_state_layout_is_sorted_one_space_indented_with_a_final_newline(self):
        path = os.path.join(self.root, "layout", "state.json")
        pm_start._write_state(path, {"zz": {"model": "m1", "harness": "claude"},
                                     "aa": {"model": "m2", "harness": "pi"}})
        with open(path, encoding="utf-8") as handle:
            self.assertEqual(handle.read(), '{\n "projects": {\n  "aa": {\n   "harness": "pi",\n   "model": "m2"\n'
                                            '  },\n  "zz": {\n   "harness": "claude",\n   "model": "m1"\n  }\n },'
                                            '\n "schema": 1\n}\n')
        self.assertEqual(os.listdir(os.path.dirname(path)), ["state.json"])

    def test_a_failed_replace_is_exit_2_naming_the_file_and_leaves_no_temporary_file(self):
        folder = os.path.join(self.root, "fail")
        path = os.path.join(folder, "state.json")
        with mock.patch.object(pm_start.os, "replace", side_effect=OSError("denied")):
            with self.assertRaises(AnjirError) as caught:
                pm_start._write_state(path, {})
        self.assertEqual(caught.exception.code, 2)
        self.assertEqual(str(caught.exception), f"pm start: cannot remember the choice in {path}: denied")
        self.assertEqual(os.listdir(folder), [])

    def test_check_pair_message_is_exact(self):
        with self.assertRaises(AnjirError) as caught:
            pm_start.check_pair("claude", SOL)
        self.assertEqual(caught.exception.code, 2)
        self.assertEqual(str(caught.exception), f"pm start: model {SOL} is not for harness claude (claude takes"
                                                " claude-* ids, pi takes provider/model ids); pass a fitting"
                                                " --model or --harness")

    def test_check_model_reads_the_configuration_of_the_project(self):
        with mock.patch.object(pm_start.config, "effective", wraps=config.effective) as effective:
            pm_start._check_model("alphaid", OPUS)
        (call,) = effective.call_args_list
        self.assertEqual(call.args[1], "alphaid")
        with mock.patch.object(pm_start, "_check_model", wraps=pm_start._check_model) as check:
            self.assertEqual(self.start("--model", OPUS)[0], 0)
        check.assert_called_once_with("alphaid", OPUS)

    def test_an_unreadable_configuration_fails_closed_with_exit_2(self):
        text = "pm start: seat-policy: the project configuration cannot be read: "
        with mock.patch.object(pm_start.db, "connect", side_effect=sqlite3.OperationalError("locked")):
            with self.assertRaises(AnjirError) as caught:
                pm_start._check_model("alphaid", OPUS)
        self.assertEqual((caught.exception.code, str(caught.exception)), (2, text + "locked"))
        with mock.patch.object(pm_start.config, "effective", side_effect=OSError("gone")):
            with self.assertRaises(AnjirError) as caught:
                pm_start._check_model("alphaid", OPUS)
        self.assertEqual((caught.exception.code, str(caught.exception)), (2, text + "gone"))

    def test_refusal_lines_are_exact(self):
        outside = os.path.join(self.root, "plain")
        os.makedirs(outside)
        self.assertEqual(self.start(cwd=outside), (2, "anjir: pm start: run it from inside a git repository\n"))
        self.assertEqual(self.start("--model", " "), (2, "anjir: pm start: --model needs a nonempty value\n"))
        self.assertEqual(self.start("--", "--model", SOL), (
            2, "anjir: pm start: give the model with pm start --model, not in the harness argv\n"))
        self.assertEqual(self.launches, [])

    def test_no_project_identity_exit_2_with_the_root_named(self):
        with mock.patch.object(sessions, "project_id", return_value=None):
            with self.assertRaises(AnjirError) as caught:
                pm_start.run(cwd=self.repo)
        self.assertEqual(caught.exception.code, 2)
        self.assertEqual(str(caught.exception), f"pm start: project root {self.repo} has no project identity")

    def test_run_uses_the_given_cwd(self):
        with contextlib.chdir(self.root):  # not a repository: only the explicit cwd leads to the project
            self.assertEqual(pm_start.run(cwd=self.repo), 0)
        self.assertEqual(self.launches[-1]["project_root"], self.repo)

    def test_an_unchanged_choice_is_not_written_again(self):
        with mock.patch.object(pm_start, "_write_state", wraps=pm_start._write_state) as write:
            self.assertEqual(self.start("--model", OPUS)[0], 0)
            self.assertEqual(self.start("--model", OPUS)[0], 0)
            self.assertEqual(self.start()[0], 0)
        self.assertEqual(write.call_count, 1)

    def test_an_option_value_does_not_hide_a_following_prompt(self):
        self.assertEqual(self.start("--", "--effort", "high", "my prompt")[0], 0)
        self.assertEqual(self.launches[-1]["argv"], ["claude", "--model", OPUS, "--permission-mode", "auto",
                                                     "--effort", "high", "my prompt"])

    def test_an_equals_form_keeps_everything_after_the_first_equals_sign(self):
        self.assertEqual(self.start("--", "--resume=a=b")[0], 0)
        self.assertEqual(self.launches[-1]["argv"], ["claude", "--model", OPUS, "--permission-mode", "auto",
                                                     "--resume=a=b"])
