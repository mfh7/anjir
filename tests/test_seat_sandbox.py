"""PX8 Task 2 (R5, R6, R7, R16; AC4): one write policy compiled into canonical grants and backend arguments.

In-process only, except the real `sandbox-exec` runs of `SandboxExecTest`: no backend, subprocess, socket
or host tool is invoked by every other class, and no native sandbox command is built here beyond the argv
list. Every filesystem root the compiler may touch comes from the patched
`runtime_roots` provider below this test's own TMPDIR, except `SandboxExecTest`, whose roots sit under
`/private/tmp`; the production defaults are asserted textually and by the unpatched provider call, never
written.
"""
import builtins, ctypes, errno, json, os, signal, stat, struct, subprocess, sys, tempfile, time
from unittest import mock

import anjirlib.core.context as context
from anjirlib.core import process_identity
import anjirlib.core.seat_runner as seat_runner
import anjirlib.core.seat_sandbox as sandbox
from support import Base

REPO = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
POLICY_PATH = os.path.join(REPO, "anjirlib", "core", "seat-write-list.json")
PRODUCTION_RUNTIME_ROOT = "/private/tmp/anjir"


def is_production_runtime_path(path, test_tmp):
    """Whether a write targets production runtime space rather than this fixture's TMPDIR."""
    real_path, real_tmp = os.path.realpath(path), os.path.realpath(test_tmp)
    return real_path.startswith(PRODUCTION_RUNTIME_ROOT) and os.path.commonpath((real_path, real_tmp)) != real_tmp

# Spec §5 table: all and only the required harness and shared-cache entries, as (kind, path, vps_grant).
CLAUDE_ENTRIES = {
    ("directory", "{home}/.claude/projects/{cwd_key}", "self"),
    ("directory", "{tmp}/claude-{uid}/{cwd_key}", "self"),
    ("directory", "{home}/.claude/sessions", "self"),
    ("directory", "{home}/.claude/session-env", "self"),
    ("directory", "{home}/.claude/shell-snapshots", "self"),
    ("directory", "{home}/.claude/plugins/cache", "self"),
    ("file", "{home}/.claude/plugins/known_marketplaces.json.lock", None),
    ("file", "{home}/.claude.json", None),
    ("pattern", "{home}/.claude.json.tmp.*", None),
    ("directory", "{tmp}/cc-socks", "self"),
    ("pattern", "{tmp}/claude-{uid}/fswatch-probe-*", None),
    ("pattern", "{tmp}/claude-*-cwd", None),
}
CODEX_ENTRIES = {
    ("directory", "{home}/.codex", "self"),
    ("directory", "{tmp}/codex-daemon-{uid}", "self"),
}
PI_ENTRIES = {("directory", "{home}/.pi/agent", "self")}
OPENCODE_ENTRIES = {
    ("directory", "{home}/.local/share/opencode", "self"),
    ("directory", "{home}/.cache/opencode", "self"),
    ("directory", "{home}/.local/state/opencode", "self"),
    ("directory", "{home}/.config/opencode", "self"),
}
SHARED_ENTRIES = {
    ("directory", "{home}/.cache/uv", "self"),
    ("directory", "{home}/.local/share/uv", "self"),
    ("directory", "{home}/.npm", "self"),
    ("directory", "{home}/.cache/codebase-memory-mcp", "self"),
}
# Spec §13: the PM list. `pm-trash-mac`/`pm-var-folders`/`pm-library-caches` are Mac-only and
# `pm-trash-vps` is the VPS replacement, selected by reserved id in the compiler (no JSON platform key).
PM_ENTRIES = {
    ("directory", "{main_repo}", "self"),
    ("directory", "{worktrees}", "self"),
    ("directory", "{home}/.anjir", "self"),
    ("directory", "{home}/.claude", "self"),
    ("directory", "{home}/.pi", "self"),
    ("directory", "{home}/.codex", "self"),
    ("directory", "{tmp}/codex-daemon-{uid}", "self"),
    ("directory", "{home}/.local/share/opencode", "self"),
    ("directory", "{home}/.cache/opencode", "self"),
    ("directory", "{home}/.local/state/opencode", "self"),
    ("directory", "{home}/.config/opencode", "self"),
    ("directory", "{home}/.Trash", "self"),
    ("directory", "{home}/.local/share/Trash", "self"),
    ("file", "{home}/.claude.json", None),
    ("pattern", "{home}/.claude.json*", None),
    ("directory", "{tmp}/claude-{uid}", "self"),
    ("directory", "{tmp}/anjir", "self"),
    ("directory", "/dev", "self"),
    ("directory", "/private/var/folders", "self"),
    ("directory", "{home}/.local/state/claude", "self"),
    ("directory", "{home}/Library/Caches/claude-cli-nodejs", "self"),
    ("directory", "{tmp}/cc-socks", "self"),
    ("directory", "{home}/.remember/run", "self"),
    ("pattern", "{tmp}/claude-*-cwd", None),
    ("pattern", "{tmp}/zsh*", None),
}
MAC_ONLY_IDS = {"pm-trash-mac", "pm-var-folders", "pm-library-caches"}
VPS_ONLY_IDS = {"pm-trash-vps"}


def triples(entries):
    return {(e["kind"], e["path"], e["vps_grant"]) for e in entries}


class _WriteRecorder:
    """Records every path opened/created through the patched seams, delegating to the real functions."""

    def __init__(self):
        self.paths = []
        self.chmods = []
        self._open, self._makedirs, self._mkdir, self._os_open = (
            builtins.open, os.makedirs, os.mkdir, os.open)

    def open(self, file, *args, **kwargs):
        if isinstance(file, (str, bytes, os.PathLike)):
            self.paths.append(os.fspath(file))
        return self._open(file, *args, **kwargs)

    def makedirs(self, name, *args, **kwargs):
        self.paths.append(os.fspath(name))
        return self._makedirs(name, *args, **kwargs)

    def mkdir(self, path, *args, **kwargs):
        self.paths.append(os.fspath(path))
        return self._mkdir(path, *args, **kwargs)

    def os_open(self, path, *args, **kwargs):
        self.paths.append(os.fspath(path))
        return self._os_open(path, *args, **kwargs)

    def chmod(self, path, mode, *args, **kwargs):
        """Recorded, never delegated: provisioning must not chmod an existing directory at all."""
        self.chmods.append((os.fspath(path), mode))


def assert_refused(case, fn, message="", what=""):
    """Assert `fn` raises AnjirError(2) naming `message`. Keeping the exception object turns any other
    exception (KeyError, IndexError, TypeError from a bypassed check) into this named assertion."""
    error = refused_error(fn)
    case.assertIsInstance(error, sandbox.AnjirError,
                          f"{what or 'the call'} must refuse with AnjirError(2), got {error!r}")
    case.assertEqual(error.code, 2)
    if message:
        case.assertIn(message, str(error))
    return error


def refused_error(fn):
    """Run `fn`, returning the exception it raised (or None). Keeping the exception object lets a carrier turn
    any wrong exception into a named assertion instead of an unrelated traceback."""
    try:
        fn()
    except BaseException as error:  # noqa: BLE001 -- the carrier asserts the exact type next
        return error
    return None


ORIGINAL_RUNTIME_ROOTS = sandbox.runtime_roots  # the unpatched production provider, captured at import


class SandboxTest(Base):
    """Shared fixture: an owned home/cwd/area/worktrees tree and patched runtime roots under TMPDIR."""

    def setUp(self):
        super().setUp()
        root = os.path.realpath(self.tmp.name)
        self.home = os.path.join(root, "home")
        self.cwd = os.path.join(root, "proj")
        self.area = os.path.join(root, "area", "p", "r")
        self.worktrees = os.path.join(root, "worktrees")
        for d in (self.home, self.cwd, self.worktrees, os.path.dirname(self.area)):
            os.makedirs(d, exist_ok=True)
        self.roots = sandbox.RuntimeRoots(
            area_root=os.path.join(root, "run", "anjir"),
            control_root=os.path.join(root, "run", "anjir-ctl"),
            profile_root=os.path.join(root, "run", "anjir"))
        patcher = mock.patch.object(sandbox, "runtime_roots", lambda platform: self.roots)
        patcher.start()
        self.addCleanup(patcher.stop)
        self.policy = sandbox.load_policy(POLICY_PATH)
        self.uid = os.getuid()

    def expand(self, harness="claude", platform="darwin", cwd=None, area=None, pm=False,
               resume_dir=None, home=None, project_id="a" * 40, main_repo=None, worktrees=None):
        return sandbox.expand_policy(
            self.policy, harness=harness, platform=platform, home=home or self.home, uid=self.uid,
            cwd=cwd or self.cwd, project_id=project_id, area=area or self.area,
            main_repo=self.cwd if main_repo is None else main_repo,
            worktrees=self.worktrees if worktrees is None else worktrees,
            resume_dir=resume_dir, pm=pm)

    def grants(self, expanded):
        return {g["id"]: g for g in expanded["grants"]}

    @staticmethod
    def _bind_pairs(argv):
        """Every `--bind`/`--ro-bind`/`--dev-bind` pair of a bwrap argv, in order."""
        out, i = [], 0
        while i < len(argv) - 2:
            if argv[i] in ("--bind", "--ro-bind", "--dev-bind"):
                out.append([argv[i + 1], argv[i + 2]])
                i += 3
            else:
                i += 1
        return out


class PolicySchemaTest(SandboxTest):
    def test_policy_schema(self):
        """The repository policy file: §5/§13 inventory, literal entry keys, rejections and hashes."""
        with open(POLICY_PATH, encoding="utf-8") as f:
            raw = json.load(f)
        self.assertEqual(set(raw), {"version", "harnesses", "shared_cache", "pm"})
        self.assertEqual(raw["version"], 1)
        self.assertEqual(set(raw["harnesses"]), {"claude", "codex", "pi", "opencode"})
        with self.subTest(aspect="literal entry keys"):
            for group in [*raw["harnesses"].values(), raw["shared_cache"], raw["pm"]]:
                for entry in group:
                    self.assertEqual(set(entry), {"id", "kind", "path", "shared", "vps_grant"}, entry)
                    self.assertIn(entry["kind"], {"directory", "file", "pattern"})
                    self.assertIsInstance(entry["shared"], bool)
        with self.subTest(aspect="unique ids"):
            ids = [e["id"] for g in [*raw["harnesses"].values(), raw["shared_cache"], raw["pm"]] for e in g]
            self.assertEqual(len(ids), len(set(ids)))
        with self.subTest(aspect="harness and cache inventory is all and only §5"):
            self.assertEqual(triples(raw["harnesses"]["claude"]), CLAUDE_ENTRIES)
            self.assertEqual(triples(raw["harnesses"]["codex"]), CODEX_ENTRIES)
            self.assertEqual(triples(raw["harnesses"]["pi"]), PI_ENTRIES)
            self.assertEqual(triples(raw["harnesses"]["opencode"]), OPENCODE_ENTRIES)
            self.assertEqual(triples(raw["shared_cache"]), SHARED_ENTRIES)
        with self.subTest(aspect="pm inventory is all and only §13"):
            self.assertEqual(triples(raw["pm"]), PM_ENTRIES)
            self.assertLessEqual({e["id"] for e in raw["pm"] if e["path"] == "{home}/.Trash"}, MAC_ONLY_IDS)
            self.assertLessEqual({e["id"] for e in raw["pm"] if e["path"] == "{home}/.local/share/Trash"},
                                 VPS_ONLY_IDS)
        with self.subTest(aspect="shared flag on harness and cache entries"):
            for group in [*raw["harnesses"].values(), raw["shared_cache"]]:
                for entry in group:
                    self.assertTrue(entry["shared"], entry["id"])
        with self.subTest(aspect="kind to vps_grant rule"):
            for group in [*raw["harnesses"].values(), raw["shared_cache"], raw["pm"]]:
                for entry in group:
                    if entry["kind"] == "directory":
                        self.assertEqual(entry["vps_grant"], "self", entry["id"])
                    else:
                        self.assertIn(entry["vps_grant"], (None,), entry["id"])
                        self.assertNotEqual(entry["vps_grant"], "self", entry["id"])

        def rejected(policy, message):
            assert_refused(self, lambda: sandbox.expand_policy(
                policy, harness="claude", platform="darwin", home=self.home, uid=self.uid,
                cwd=self.cwd, project_id="a" * 40, area=self.area), message, "expand_policy")

        def mutate(fn):
            policy = json.loads(json.dumps(raw))
            fn(policy)
            return policy

        with self.subTest(aspect="rejections"):
            rejected(mutate(lambda p: p.update(extra=1)), "unknown policy key")
            rejected(mutate(lambda p: p.update(version=2)), "unsupported policy version")
            rejected(mutate(lambda p: p["harnesses"].pop("pi")), "missing harness pi")
            rejected(mutate(lambda p: p["harnesses"]["pi"].append(
                {"id": "x", "kind": "symlink", "path": "/x", "shared": True, "vps_grant": "self"})),
                "unknown kind symlink")
            rejected(mutate(lambda p: p["harnesses"]["pi"].append(
                {"id": "pi-agent", "kind": "directory", "path": "/x", "shared": True, "vps_grant": "self"})),
                "duplicate entry id pi-agent")
            rejected(mutate(lambda p: p["harnesses"]["pi"].append(
                {"id": "x", "kind": "directory", "path": "{home}/{uid}/{nope}", "shared": True,
                 "vps_grant": "self"})), "unknown placeholder {nope}")
            rejected(mutate(lambda p: p["harnesses"]["pi"].append(
                {"id": "x", "kind": "directory", "path": "{home}/{uid", "shared": True,
                 "vps_grant": "self"})), "malformed placeholder")
            rejected(mutate(lambda p: p["harnesses"]["pi"].append(
                {"id": "x", "kind": "pattern", "path": "/a/*/b/*", "shared": True, "vps_grant": None})),
                "unbounded pattern")
            rejected(mutate(lambda p: p["harnesses"]["pi"].append(
                {"id": "x", "kind": "pattern", "path": "/a/*/b", "shared": True, "vps_grant": None})),
                "unbounded pattern")
            with self.subTest(aspect="a star outside the last component is unbounded"):
                # One star, but the star is not in the last path component: still a recursive wildcard.
                policy = mutate(lambda p: p["harnesses"]["pi"].append(
                    {"id": "x", "kind": "pattern", "path": "/a/*/b", "shared": True,
                     "vps_grant": None}))
                assert_refused(self, lambda: sandbox.expand_policy(
                    policy, harness="claude", platform="darwin", home=self.home, uid=self.uid,
                    cwd=self.cwd, project_id="a" * 40, area=self.area),
                    "star must be in the last", "expand_policy")
            rejected(mutate(lambda p: p["harnesses"]["pi"].append(
                {"id": "x", "kind": "file", "path": "/a/b", "shared": True, "vps_grant": "self"})),
                "must never compile to a VPS file bind")
            rejected(mutate(lambda p: p["harnesses"]["pi"].append(
                {"id": "x", "kind": "directory", "path": "/a/b", "shared": True, "vps_grant": None})),
                "directory entry x needs vps_grant self")
            rejected(mutate(lambda p: p["harnesses"]["pi"].append(
                {"id": "x", "kind": "directory", "path": "/a/b", "shared": "yes", "vps_grant": "self"})),
                "shared must be a bool")
            rejected(mutate(lambda p: p["harnesses"]["pi"].append(
                {"id": "x", "kind": "directory", "path": "/a/b", "shared": True, "vps_grant": "self",
                 "owner": "me"})), "unknown entry key owner")
            rejected(mutate(lambda p: p["harnesses"]["pi"].append(
                {"id": "x", "kind": "file", "path": "/a/$HOME", "shared": True, "vps_grant": None})),
                "shell or environment expansion")
            rejected(mutate(lambda p: p["harnesses"]["pi"].append(
                {"id": "x", "kind": "directory", "path": "rel/b", "shared": True, "vps_grant": "self"})),
                "absolute path")
            rejected(mutate(lambda p: p["harnesses"]["pi"].append(
                {"id": "x", "kind": "directory", "path": "/a/*", "shared": True, "vps_grant": "self"})),
                "a wildcard needs kind pattern")

        with self.subTest(aspect="key order stability"):
            self.assertEqual(json.dumps(raw, sort_keys=True), json.dumps(json.loads(json.dumps(raw)),
                                                                        sort_keys=True))
            reordered = {k: raw[k] for k in reversed(list(raw))}
            self.assertEqual(sandbox.deployment_policy_hash(reordered),
                             sandbox.deployment_policy_hash(raw))
            self.assertEqual(len(sandbox.deployment_policy_hash(raw)), 64)
        with self.subTest(aspect="changed policy invalidation"):
            for group in (lambda p: p["harnesses"]["pi"][0].update(path="{home}/.pi/other"),
                          lambda p: p["shared_cache"][0].update(path="{home}/.cache/uv2"),
                          lambda p: p["pm"][0].update(path="{main_repo}/x"),
                          lambda p: p["shared_cache"].append(
                              {"id": "cache-extra", "kind": "directory", "path": "{home}/.cache/x",
                               "shared": True, "vps_grant": "self"})):
                changed = mutate(group)
                self.assertNotEqual(sandbox.deployment_policy_hash(changed),
                                    sandbox.deployment_policy_hash(raw),
                                    "the deployment hash covers every policy section, not one group")
        with self.subTest(aspect="deployment hash is run independent"):
            one = self.expand(area=os.path.join(os.path.dirname(self.area), "run-a"))
            two = self.expand(area=os.path.join(os.path.dirname(self.area), "run-b"),
                              project_id="b" * 40)
            self.assertEqual(sandbox.deployment_policy_hash(raw), sandbox.deployment_policy_hash(raw))
            self.assertNotEqual(sandbox.policy_hash(one), sandbox.policy_hash(two))
            self.assertNotIn(self.area, sandbox.deployment_policy_hash(raw))
            self.assertNotEqual(sandbox.deployment_policy_hash(raw), sandbox.policy_hash(one))

    def test_pm_list_denies_choice8_paths(self):
        """AC5: no PM grant covers any choice-8 target, on darwin or linux."""
        targets = (("Library", "Application Support", "rtk", "history.db"),
                   (".config", "ponytail", "band", "proj-b.csv"),
                   ("Library", "Caches", "pnpm", "dlx", "x"),
                   (".notebooklm", "profiles", "default", ".storage_state.json.lock"),
                   (".local", "bin", "claude"),
                   (".local", "share", "claude", "versions", "2.1.308"))
        for platform in ("darwin", "linux"):
            home = "/Users/anjir-fixture"
            grants = list(self.expand(pm=True, platform=platform, home=home)["grants"])
            for parts in targets:
                target = os.path.join(home, *parts)
                with self.subTest(platform=platform, target=target):
                    for grant in grants:
                        path = grant["path"]
                        if grant["kind"] == "directory":
                            covered = target == path or target.startswith(path + os.sep)
                        elif grant["kind"] == "file":
                            covered = target == path
                        else:
                            prefix = path.split("*", 1)[0]
                            covered = target.startswith(prefix)
                        self.assertFalse(covered, f"{grant['id']} covers the choice-8 target {target}")


class PolicyExpansionTest(SandboxTest):
    def test_policy_expansion(self):
        """Template expansion, canonical grants, exclusions, the runtime-roots seam and hashing."""
        for harness in ("claude", "codex", "pi", "opencode"):
            with self.subTest(harness=harness):
                expanded = self.expand(harness=harness)
                self.assertEqual(expanded["version"], 1)
                self.assertEqual(expanded["platform"], "darwin")
                self.assertEqual(expanded["cwd"], os.path.realpath(self.cwd))
                self.assertEqual(expanded["area"], self.area)
                self.assertEqual(expanded["anjir_home"], os.path.join(self.home, ".anjir"))
                self.assertEqual(expanded["control_dir"], self.roots.control_root)
                ids = [g["id"] for g in expanded["grants"]]
                self.assertEqual(ids, sorted(ids), "grants must be sorted by id")
                g = self.grants(expanded)
                self.assertEqual(g["cwd"]["path"], os.path.realpath(self.cwd))
                self.assertEqual(g["area"]["path"], self.area)
                self.assertEqual(g["dev"]["path"], "/dev")
                self.assertEqual(set(g), {*(entry_id for entry_id in ids),
                                          "cwd", "area", "dev"})
                self.assertFalse([i for i in ids if i.startswith("pm-")], "seat expansion has no PM entries")

        with self.subTest(aspect="template resolution"):
            g = self.grants(self.expand(harness="claude"))
            key = context.encode_cwd(os.path.realpath(self.cwd))
            self.assertEqual(g["claude-projects"]["path"],
                             os.path.join(self.home, ".claude", "projects", key))
            self.assertEqual(g["claude-scratch-project"]["path"],
                             os.path.join(os.path.dirname(self.roots.area_root), "claude-%d" % self.uid, key))
            self.assertEqual(g["claude-fswatch-cwd"]["path"],
                             os.path.join(os.path.dirname(self.roots.area_root), "claude-*-cwd"))
            self.assertEqual(g["claude-config"]["kind"], "file")
            self.assertEqual(g["claude-config-tmp"]["kind"], "pattern")
            for grant in self.expand(harness="claude")["grants"]:
                self.assertNotIn("{", grant["path"], grant["id"])
                self.assertNotIn("}", grant["path"], grant["id"])

        with self.subTest(aspect="cwd with punctuation, space and a symlink"):
            odd = os.path.join(os.path.dirname(self.cwd), "a.b_c d")
            os.makedirs(odd, exist_ok=True)
            expanded = self.expand(cwd=odd)
            key = context.encode_cwd(os.path.realpath(odd))
            self.assertEqual(key, context.encode_cwd(odd))
            self.assertIn("-", key)
            self.assertEqual(self.grants(expanded)["claude-projects"]["path"],
                             os.path.join(self.home, ".claude", "projects", key))
            link = os.path.join(os.path.dirname(self.cwd), "link-to-odd")
            os.symlink(odd, link)
            via_link = self.expand(cwd=link)
            self.assertEqual(via_link["cwd"], os.path.realpath(odd))
            self.assertEqual(self.grants(via_link)["claude-projects"]["path"],
                             os.path.join(self.home, ".claude", "projects", key))
            self.assertEqual(sandbox.policy_hash(via_link), sandbox.policy_hash(expanded))

        with self.subTest(aspect="null VPS grants are never widened"):
            g = self.grants(self.expand(harness="claude", platform="linux"))
            for entry_id in ("claude-marketplaces-lock", "claude-config", "claude-config-tmp",
                             "claude-fswatch-probe", "claude-fswatch-cwd"):
                self.assertIsNone(g[entry_id]["vps_grant"], entry_id)
                self.assertNotIn(g[entry_id]["path"], json.dumps(sandbox.vps_argv(
                    self.expand(harness="claude", platform="linux"), ["claude"], "/tmp/st.txt",
                    sandbox.TRACE_SYSCALLS)))
            self.assertNotIn(os.path.join(self.home, ".claude"), g)
            self.assertNotIn(self.home, [x["path"] for x in g.values()])

        with self.subTest(aspect="readonly exclusions: clone and linked worktree"):
            os.makedirs(os.path.join(self.cwd, ".git"), exist_ok=True)
            clone = self.expand()
            git = [r for r in clone["readonly"] if r["id"] == "git"]
            self.assertEqual(len(git), 1)
            self.assertEqual((git[0]["kind"], git[0]["path"]),
                             ("subpath", os.path.join(os.path.realpath(self.cwd), ".git")))
            self.assertEqual([r["path"] for r in clone["readonly"] if r["id"] == "anjir-home"],
                             [os.path.join(self.home, ".anjir")])
            os.rmdir(os.path.join(self.cwd, ".git"))
            with open(os.path.join(self.cwd, ".git"), "w", encoding="utf-8") as f:
                f.write("gitdir: /elsewhere/.git/worktrees/w\n")
            linked = self.expand()
            git = [r for r in linked["readonly"] if r["id"] == "git"]
            self.assertEqual((git[0]["kind"], git[0]["path"]),
                             ("literal", os.path.join(os.path.realpath(self.cwd), ".git")))
            os.unlink(os.path.join(self.cwd, ".git"))

        with self.subTest(aspect="expand_policy rejects an unknown harness and platform"):
            for kwargs, message in (({"harness": "bash"}, "unknown harness"),
                                    ({"platform": "windows"}, "unsupported platform")):
                error = refused_error(lambda kwargs=kwargs: self.expand(**kwargs))
                self.assertIsInstance(error, sandbox.AnjirError,
                                      f"expand_policy must refuse {kwargs} with AnjirError, got {error!r}")
                self.assertEqual(error.code, 2)
                self.assertIn(message, str(error))
            error = refused_error(lambda: ORIGINAL_RUNTIME_ROOTS("windows"))
            self.assertIsInstance(error, sandbox.AnjirError,
                                  f"runtime_roots must refuse an unsupported platform, got {error!r}")
            self.assertEqual(error.code, 2)
            self.assertIn("unsupported platform", str(error))

        with self.subTest(aspect="resume grant only when continuing"):
            self.assertNotIn("resume", self.grants(self.expand()))
            session = os.path.join(os.path.dirname(self.area), "pi-session")
            os.makedirs(session, exist_ok=True)
            g = self.grants(self.expand(harness="pi", resume_dir=session))
            self.assertEqual(g["resume"]["path"], os.path.realpath(session))
            self.assertEqual(g["resume"]["kind"], "directory")

        with self.subTest(aspect="pm expansion and platform selection"):
            mac = self.grants(self.expand(pm=True))
            self.assertIn("pm-trash-mac", mac)
            self.assertNotIn("pm-trash-vps", mac)
            self.assertIn("pm-var-folders", mac)
            self.assertIn("pm-library-caches", mac)
            self.assertNotIn("claude-projects", mac)
            self.assertEqual(mac["pm-main-repo"]["path"], os.path.realpath(self.cwd))
            self.assertEqual(mac["pm-worktrees"]["path"], os.path.realpath(self.worktrees))
            for entry in self.policy["shared_cache"]:
                self.assertIn(entry["id"], mac, entry["id"])
            linux = self.grants(self.expand(pm=True, platform="linux"))
            self.assertIn("pm-trash-vps", linux)
            self.assertNotIn("pm-trash-mac", linux)
            self.assertNotIn("pm-var-folders", linux)
            self.assertNotIn("pm-library-caches", linux)
            self.assertEqual(mac["pm-claude-cwd"]["kind"], "pattern")
            self.assertIsNone(mac["pm-claude-cwd"]["vps_grant"])
            self.assertEqual(mac["pm-zsh-tmp"]["kind"], "pattern")
            self.assertIsNone(mac["pm-zsh-tmp"]["vps_grant"])
            self.assertTrue(mac["pm-claude-cwd"]["path"].endswith("claude-*-cwd"),
                            "the pm claude-cwd pattern keeps its raw star")
            self.assertTrue(mac["pm-zsh-tmp"]["path"].endswith("zsh*"),
                            "the pm zsh temp pattern keeps its raw star")

        with self.subTest(aspect="hash covers platform, exclusions and version"):
            one = self.expand()
            other_area = os.path.join(os.path.dirname(self.area), "run-3")
            self.assertNotEqual(sandbox.policy_hash(one), sandbox.policy_hash(self.expand(area=other_area)))
            self.assertNotEqual(sandbox.policy_hash(one),
                                sandbox.policy_hash(self.expand(platform="linux")))
            self.assertNotEqual(sandbox.policy_hash(one),
                                sandbox.policy_hash(self.expand(resume_dir=os.path.dirname(self.area))))
            self.assertNotEqual(sandbox.policy_hash(one),
                                sandbox.policy_hash(self.expand(pm=True)))
            for key in ("platform", "readonly", "version", "grants", "cwd", "area", "anjir_home",
                        "control_dir"):
                self.assertIn(key, one, f"the expanded snapshot has no {key} field to hash")
            stripped = {k: v for k, v in one.items() if k != "readonly"}
            self.assertNotEqual(sandbox.policy_hash(one), sandbox.policy_hash(stripped))

        with self.subTest(aspect="deterministic hash"):
            one, two = self.expand(), self.expand()
            self.assertEqual(sandbox.policy_hash(one), sandbox.policy_hash(two))
            self.assertEqual(len(sandbox.policy_hash(one)), 64)
            other_area = os.path.join(os.path.dirname(self.area), "run-2")
            self.assertNotEqual(sandbox.policy_hash(one), sandbox.policy_hash(self.expand(area=other_area)))
            self.assertNotEqual(sandbox.policy_hash(one),
                                sandbox.policy_hash(self.expand(platform="linux")))
            self.assertNotEqual(sandbox.policy_hash(one),
                                sandbox.policy_hash(self.expand(resume_dir=os.path.dirname(self.area))))

        with self.subTest(aspect="production defaults are spec §6/§14"):
            unpatched = ORIGINAL_RUNTIME_ROOTS
            self.assertEqual(unpatched("darwin"), sandbox.RuntimeRoots(
                "/private/tmp/anjir", "/private/tmp/anjir-ctl", "/private/tmp/anjir"))
            self.assertEqual(unpatched("linux"), sandbox.RuntimeRoots(
                "/tmp/anjir", "/tmp/anjir-ctl", "/tmp/anjir"))
            self.assertEqual(unpatched("darwin").profile_root, unpatched("darwin").area_root)

        with self.subTest(aspect="patched roots and no production writes"):
            recorder = _WriteRecorder()
            with mock.patch("builtins.open", recorder.open), \
                 mock.patch.object(os, "makedirs", recorder.makedirs), \
                 mock.patch.object(os, "mkdir", recorder.mkdir), \
                 mock.patch.object(os, "chmod", recorder.chmod), \
                 mock.patch.object(os, "open", recorder.os_open):
                expanded = self.expand(harness="claude")
                reports = sandbox.provision_grants(expanded)
                profile = sandbox.mac_profile(expanded, "r-" + "0" * 12,
                                              sandbox.control_path(expanded, "r-" + "0" * 12))
                written = sandbox.write_profile(expanded, "a" * 40, "r-" + "0" * 12, profile)
            self.assertEqual(written, os.path.join(self.roots.profile_root, "a" * 8, "r-" + "0" * 12,
                                                   "seat.sb"))
            self.assertEqual(stat.S_IMODE(os.stat(written).st_mode), 0o600)
            self.assertTrue(recorder.paths, "the provisioning and profile write must touch the filesystem")
            self.assertEqual(recorder.chmods, [],
                             "provisioning never chmods an existing directory (new ones are made 0700)")
            allowed_roots = (self.roots.area_root, self.roots.control_root, self.roots.profile_root,
                             os.path.dirname(self.roots.area_root), os.path.realpath(self.tmp.name))
            for path in recorder.paths:
                self.assertTrue(any(os.path.realpath(path).startswith(root) for root in allowed_roots),
                                f"{path} is outside the patched roots")
                self.assertFalse(is_production_runtime_path(path, self.tmp.name),
                                 f"{path} is a production root")
            self.assertIn(os.path.join(self.home, ".claude", "sessions"), recorder.paths)
            shared = {r["path"] for r in reports if r["class"] == "allowed-shared"
                      and r["operation"] == "mkdir"}
            self.assertIn(os.path.join(self.home, ".claude", "projects",
                                       context.encode_cwd(os.path.realpath(self.cwd))), shared)
            self.assertEqual(sandbox.area_path("a" * 40, "r-" + "0" * 12, "darwin"),
                             os.path.join(self.roots.area_root, "a" * 8, "r-" + "0" * 12))
            self.assertEqual(sandbox.control_path(expanded, "r-" + "0" * 12),
                             os.path.join(self.roots.control_root, "r-" + "0" * 12))
            self.assertEqual(sandbox.control_path(expanded, "r-" + "0" * 12, "ctl-marker"),
                             os.path.join(self.roots.control_root, "r-" + "0" * 12 + ":ctl-marker"))
            # The control path consumes the expanded run's effective control root, not a fresh provider call.
            shifted = dict(expanded, control_dir=os.path.join(self.tmp.name, "shifted-ctl"))
            self.assertEqual(sandbox.control_path(shifted, "r-" + "0" * 12),
                             os.path.join(self.tmp.name, "shifted-ctl", "r-" + "0" * 12))
            with self.subTest(aspect="unsafe project-id prefix"):
                # The prefix is the first 8 characters of the id: an unsafe character in that window refuses.
                for bad in ("", "../x", "/abs/path", "a/b", "..", ".", "a\\b", "a\nb",
                            "a b", "a\x00b"):
                    assert_refused(self, lambda bad=bad: sandbox.area_path(bad, "r-" + "0" * 12, "darwin"),
                                   "prefix", "area_path")
                self.assertEqual(sandbox.area_path("A1b2-c3d4" + "e" * 30, "r-" + "0" * 12, "darwin"),
                                 os.path.join(self.roots.area_root, "A1b2-c3d", "r-" + "0" * 12))
            with self.subTest(aspect="profile is immutable 0600"):
                # An existing profile left readable is forced back to 0600 by the write, not only created so.
                os.chmod(written, 0o644)
                self.assertEqual(stat.S_IMODE(os.stat(written).st_mode), 0o644)
                again = sandbox.write_profile(expanded, "a" * 40, "r-" + "0" * 12, profile)
                self.assertEqual(again, written)
                self.assertEqual(stat.S_IMODE(os.stat(again).st_mode), 0o600)
                self.assertEqual(stat.S_IMODE(os.stat(os.path.dirname(again)).st_mode), 0o700,
                                 "the profile directory is created mode 0700")
                self.assertEqual(stat.S_IMODE(os.stat(os.path.dirname(os.path.dirname(again))).st_mode),
                                 0o700)

        with self.subTest(aspect="provisioning: ownership, mode and existing directories"):
            target = os.path.join(self.home, ".claude", "sessions")
            sandbox.provision_grants(self.expand(harness="claude"))
            self.assertEqual(stat.S_IMODE(os.stat(target).st_mode), 0o700)
            os.chmod(target, 0o755)
            before = os.stat(target)
            sandbox.provision_grants(self.expand(harness="claude"))
            after = os.stat(target)
            self.assertEqual(stat.S_IMODE(after.st_mode), 0o755, "existing directories are never chmodded")
            self.assertEqual((after.st_mode, after.st_ino), (before.st_mode, before.st_ino))
            with self.subTest(aspect="chmod of an existing directory"):
                # The seam makes a chmod observable: an existing directory's mode must never change. The
                # recorder does not delegate, so the mutation fails the named assertion instead of hitting an
                # unrelated PermissionError on a system directory.
                calls = []
                with mock.patch.object(os, "chmod", lambda path, mode, *a, **k: calls.append((path, mode))):
                    sandbox.provision_grants(self.expand(harness="claude"))
                self.assertEqual(calls, [], "provisioning never chmods an existing directory")
                self.assertEqual(stat.S_IMODE(os.stat(target).st_mode), 0o755)
            with self.subTest(aspect="a grant path that is not a real directory"):
                blocker = os.path.join(self.home, ".claude", "session-env")
                os.rmdir(blocker)
                with open(blocker, "w", encoding="utf-8") as f:
                    f.write("not a directory")
                assert_refused(self, lambda: sandbox.provision_grants(self.expand(harness="claude")),
                               "is not a real directory", "provision_grants")
                os.unlink(blocker)
            with self.subTest(aspect="symlink widening"):
                link = os.path.join(self.home, ".claude", "shell-snapshots")
                os.rmdir(link)
                os.symlink("/etc", link)
                assert_refused(self, lambda: sandbox.provision_grants(self.expand(harness="claude")),
                               "symlink", "provision_grants")
                os.unlink(link)
            with self.subTest(aspect="ownership"):
                # The owner check reads one private seam, so a foreign-owned directory is observable without
                # creating one (that would need root).
                with mock.patch.object(sandbox, "_owner_uid", lambda path: self.uid + 1):
                    assert_refused(self, lambda: sandbox.provision_grants(self.expand(harness="claude")),
                                   "owned by uid", "provision_grants")
                self.assertEqual(sandbox._owner_uid(target), self.uid)


    def test_pm_readonly_and_snapshot(self):
        """R1/R2: a PM expansion carries no seat-only exclusions and no `pm` key in the snapshot."""
        os.makedirs(os.path.join(self.cwd, ".git"), exist_ok=True)
        try:
            pm = self.expand(pm=True)
            seat = self.expand(harness="claude")
        finally:
            os.rmdir(os.path.join(self.cwd, ".git"))
        self.assertEqual(pm["readonly"], [], "a PM expansion carries no seat-only exclusions")
        keys = {"version", "platform", "grants", "readonly", "cwd", "area", "anjir_home",
                "control_dir"}
        self.assertEqual(set(pm), keys, "the PM snapshot has exactly the eight keys")
        self.assertEqual(set(seat), keys, "no pm key enters the expanded snapshot")
        self.assertEqual({r["id"] for r in seat["readonly"]}, {"anjir-home", "git"})
        self.assertEqual(len(seat["readonly"]), 2, "the seat keeps exactly its two exclusions")


    def test_production_root_predicate_excludes_own_tmpdir(self):
        """F16s-2: only the fixture's own TMPDIR is exempt from the production-root guard."""
        own = "/private/tmp/anjir/project/run"
        self.assertFalse(is_production_runtime_path(os.path.join(own, "area", "seat.sb"), own))
        self.assertTrue(is_production_runtime_path("/private/tmp/anjir/other-project/run/seat.sb", own))


    def test_changed_kernel_census_stride_is_unprovable(self):
        """F16s-4: 81 × 656 bytes must not be accepted as 82 old-size records."""
        if sys.platform != "darwin":
            self.skipTest("KERN_PROC identity backend is Darwin-only")
        enlarged, count = process_identity.KINFO_PROC_SIZE + 8, 81
        raw = bytearray(enlarged * count)
        started = int(time.time())
        for index in range(count):
            offset = index * enlarged
            struct.pack_into("<q", raw, offset + process_identity.START_OFFSET, started)
            raw[offset + process_identity.STATUS_OFFSET] = 2  # SRUN, not zombie
            struct.pack_into("<i", raw, offset + process_identity.PID_OFFSET, 10000 + index)
            struct.pack_into("<I", raw, offset + process_identity.UID_OFFSET, os.getuid())
            struct.pack_into("<i", raw, offset + process_identity.PGID_OFFSET, 777)
        self.assertEqual(len(raw), count * enlarged)

        def changed_size(mib, buffer=None):
            if mib[2] == process_identity.KERN_PROC_PID:
                return 0, enlarged, 0
            if buffer is None:
                return 0, len(raw), 0
            ctypes.memmove(ctypes.addressof(buffer), bytes(raw), len(raw))
            return 0, len(raw), 0

        with mock.patch.object(process_identity, "_sysctl", side_effect=changed_size):
            with self.assertRaisesRegex(OSError, "unexpected struct kinfo_proc size"):
                process_identity.process_table()
            self.assertIsNone(sandbox._empty_now(time.time(), 777, None, None, lambda *_: 1))
        # Contrast: bypassing only the ABI proof reproduces the old wrong stride (53,136 / 648 == 82).
        with mock.patch.object(process_identity, "_sysctl", side_effect=changed_size), \
             mock.patch.object(process_identity, "_kernel_record_size", return_value=process_identity.KINFO_PROC_SIZE):
            self.assertEqual(len(process_identity.process_table()), 82)


class HarnessOptionsTest(SandboxTest):
    def test_harness_options(self):
        """Recognized harness basenames and each harness's mandatory and forbidden options (spec §5)."""
        def refused(argv, env=None, resume_run=None, message=""):
            error = refused_error(lambda: sandbox.validate_harness(argv, env or {}, resume_run))
            self.assertIsInstance(error, sandbox.AnjirError,
                                  f"validate_harness must refuse {argv} with AnjirError, got {error!r}")
            self.assertEqual(error.code, 2)
            if message:
                self.assertIn(message, str(error))
            return str(error)

        with self.subTest(harness="claude"):
            self.assertEqual(sandbox.validate_harness(
                ["claude", "--permission-mode", "plan", "-p", "hi"], {}, None), "claude")
            self.assertEqual(sandbox.validate_harness(
                ["/usr/local/bin/claude", "--permission-mode", "acceptEdits", "-p", "x"], {}, None),
                "claude")
            refused(["claude", "-p", "hi"], message="--permission-mode")
            refused(["claude", "--permission-mode"], message="--permission-mode")
            refused(["claude", "--permission-mode="], message="--permission-mode")

        with self.subTest(harness="codex"):
            self.assertEqual(sandbox.validate_harness(["codex", "-s", "danger-full-access", "exec"], {},
                                                      None), "codex")
            self.assertEqual(sandbox.validate_harness(
                ["codex", "--sandbox", "danger-full-access", "exec"], {}, None), "codex")
            refused(["codex", "exec"], message="danger-full-access")
            refused(["codex", "-s", "workspace-write", "exec"], message="danger-full-access")
            refused(["codex", "-s", "danger-full-access", "-s", "danger-full-access", "exec"],
                    message="conflicting")
            refused(["codex", "-s", "danger-full-access", "--dangerously-bypass-approvals-and-sandbox"],
                    message="conflicting")

        with self.subTest(harness="pi options before the prompt separator"):
            self.assertEqual(sandbox.validate_harness(["pi", "-p", "hi"], {}, None), "pi")
            self.assertEqual(sandbox.validate_harness(["pi", "--print", "hi"], {}, None), "pi")
            self.assertEqual(sandbox.validate_harness(["pi", "-p", "hi", "--resume"], {}, None), "pi")
            self.assertEqual(sandbox.validate_harness(["pi", "--", "--fork"], {}, None), "pi")
            for bad in (["--session-dir", "/x"], ["--session-dir=/x"], ["--session", "s"],
                        ["--session=s"], ["--session-id", "s"], ["--session-id=s"], ["--fork"],
                        ["--fork=s"], ["-r"], ["-r", "s"], ["--resume"], ["--resume=s"],
                        ["-rc"], ["-cr"], ["--resume="]):
                with self.subTest(bad=bad):
                    refused(["pi", *bad, "-p", "hi"], message="pi")
            # A forbidden-looking token after the prompt separator is prompt text, never a harness option.
            self.assertEqual(sandbox.validate_harness(["pi", "-p", "hi", "--session-dir=/x"], {}, None), "pi")
            refused(["pi", "-c", "-p", "hi"], message="--resume-run")
            refused(["pi", "--continue", "-p", "hi"], message="--resume-run")
            refused(["pi", "-p", "hi"], resume_run="r-000000000001", message="-c")
            # Task 10 (spec §5/§14): the coupling's positive side -- a continuation needs both halves, and the
            # stored directory (not this run's area) is what the expansion grants.
            self.assertEqual(sandbox.validate_harness(["pi", "-c", "-p", "hi"], {}, "r-000000000001"), "pi")
            self.assertEqual(sandbox.validate_harness(["pi", "--continue", "-p", "hi"], {},
                                                      "r-000000000001"), "pi")
            # A combined short flag that does not carry -r stays allowed, so only the resume letter refuses.
            self.assertEqual(sandbox.validate_harness(["pi", "-cp", "hi"], {}, None), "pi")
            stored = os.path.join(self.area, "pi-session")
            os.makedirs(stored, exist_ok=True)
            with_resume = self.grants(self.expand(harness="pi", resume_dir=stored))
            self.assertEqual(with_resume["resume"]["path"], os.path.realpath(stored))
            self.assertEqual(with_resume["resume"]["kind"], "directory")
            self.assertEqual(with_resume["resume"]["vps_grant"], "self")
            self.assertNotIn("resume", self.grants(self.expand(harness="pi")),
                             "a new Pi run grants no resume directory; its own area covers pi-session")

        with self.subTest(harness="unknown and alternate homes"):
            refused([], message="empty")
            refused(["bash", "-c", "echo"], message="harness")
            refused(["claude-code", "--permission-mode", "plan"], message="harness")
            for name in ("CLAUDE_CONFIG_DIR", "CLAUDE_HOME", "XDG_CONFIG_HOME"):
                with self.subTest(env=name):
                    text = refused(["claude", "--permission-mode", "plan"], {name: "/elsewhere"},
                                   message="write list")
                    self.assertIn(name, text)
            refused(["codex", "-s", "danger-full-access"], {"CODEX_HOME": "/elsewhere"},
                    message="write list")
            # F16l: the names Pi 1.3.0 reads (dist/config.js:476-477) refuse like the older names a stale
            # launcher may still carry; the seat's own env is never checked here (the runner sets it later).
            for name in ("PI_CODING_AGENT_SESSION_DIR", "PI_CODING_AGENT_DIR", "PI_SESSION_DIR",
                         "PI_CONFIG_DIR", "XDG_CONFIG_HOME"):
                with self.subTest(env=name):
                    text = refused(["pi", "-p", "hi"], {name: "/elsewhere"}, message="write list")
                    self.assertIn(name, text)
            self.assertEqual(sandbox.validate_harness(
                ["claude", "--permission-mode", "plan"], {"ANTHROPIC_MODEL": "m"}, None), "claude")


class MacProfileTest(SandboxTest):
    def test_mac_profile(self):
        """Spec §6: exact profile text, escaping, anchoring, report tags and final deny precedence."""
        run_id = "r-" + "1" * 12
        expanded = self.expand(harness="claude")
        control = sandbox.control_path(expanded, run_id)
        text = sandbox.mac_profile(expanded, run_id, control)
        lines = text.splitlines()
        self.assertEqual(lines[0], "(version 1)")
        self.assertEqual(lines[1], "(allow default)")
        self.assertEqual(lines[2], f'(deny file-write* (with message "anjir:{run_id}"))')
        denies = [ln for ln in lines if ln.startswith("(deny file-write*")]
        self.assertTrue(denies)
        for rule in denies:
            self.assertNotIn("(with report)", rule, f"a deny rule never carries (with report): {rule}")
        with self.subTest(aspect="shared allow carries report and message"):
            shared = [ln for ln in lines if ln.startswith("(allow file-write*")
                      and os.path.join(self.home, ".claude", "sessions") in ln]
            self.assertEqual(len(shared), 1, lines)
            self.assertIn("(with report)", shared[0])
            self.assertIn(f'(with message "anjir:{run_id}")', shared[0])
        with self.subTest(aspect="own allows need no report"):
            own = [ln for ln in lines if ln.startswith("(allow file-write*")
                   and f'(subpath "{os.path.realpath(self.cwd)}")' in ln]
            self.assertEqual(len(own), 1, lines)
            self.assertNotIn("(with report)", own[0])
        with self.subTest(aspect="directory, file and pattern forms"):
            self.assertIn(f'(subpath "{os.path.join(self.home, ".claude", "projects", context.encode_cwd(os.path.realpath(self.cwd)))}")',
                          text)
            self.assertIn(f'(literal "{os.path.join(self.home, ".claude.json")}")', text)
            self.assertIn(f'(regex #"^{self._escape(os.path.join(self.home, ".claude.json.tmp."))}[^/]*$")',
                          text)
            self.assertIn(f'(regex #"^{self._escape(os.path.join(os.path.dirname(self.roots.area_root), "claude-"))}[0-9a-f]+-cwd$")',
                          text, "the claude pid pattern star is lowercase hex")
            self.assertIn(f'(regex #"^{self._escape(os.path.join(os.path.dirname(self.roots.area_root), "claude-%d" % self.uid, "fswatch-probe-"))}[^/]*$")',
                          text)
            self.assertNotIn("[^/]*-cwd", text, "the claude pid pattern never widens to [^/]*")
        with self.subTest(aspect="final denies and the control literal"):
            os.makedirs(os.path.join(self.cwd, ".git"), exist_ok=True)
            expanded = self.expand(harness="claude")
            control = sandbox.control_path(expanded, run_id)
            text = sandbox.mac_profile(expanded, run_id, control)
            git_deny = f'(deny file-write* (subpath "{os.path.join(os.path.realpath(self.cwd), ".git")}")'
            home_deny = f'(deny file-write* (subpath "{os.path.join(self.home, ".anjir")}")'
            ctl_deny = f'(deny file-write* (subpath "{self.roots.control_root}")'
            for rule in (git_deny, home_deny, ctl_deny):
                self.assertIn(rule, text)
            literal_allow = f'(allow file-write* (literal "{control}"))'
            self.assertIn(literal_allow, text,
                          "a seat profile re-allows the run's control literal")
            self.assertLess(text.index(ctl_deny), text.index(literal_allow),
                            "the run's control literal is re-allowed after the control-directory deny")
            self.assertLess(text.index(home_deny), text.index(literal_allow))
            pm = sandbox.mac_profile(self.expand(pm=True), run_id, control, pm=True)
            self.assertNotIn(f'(allow file-write* (literal "{control}"))', pm)
            self.assertIn(f'(deny file-write* (subpath "{self.roots.control_root}")', pm)
            assert_refused(self, lambda: sandbox.mac_profile(
                expanded, run_id, os.path.join(self.tmp.name, "outside", run_id)),
                "not inside the control directory", "mac_profile")
            os.rmdir(os.path.join(self.cwd, ".git"))
        with self.subTest(aspect="every deny rule carries the run's anjir message (QA16-G)"):
            # QA16-G: Seatbelt applies the *last* matching rule, so a message-less deny placed after the global
            # `(deny file-write* (with message "anjir:<id>"))` strips the tag from that path's log line, and the
            # recorder predicate (`composedMessage CONTAINS "anjir:"`, spec §9) drops the event. A
            # control-directory denial is exactly the `<run>:ctl-marker` write and the self-test's `<run>:ctl-*`
            # targets, so a message-less control deny makes every Mac run report `marker-missing`.
            os.makedirs(os.path.join(self.cwd, ".git"), exist_ok=True)
            try:
                for label, kwargs, message_id in (("run profile", {}, run_id),
                                                  ("ctl profile", {"ctl": True}, f"{run_id}:ctl"),
                                                  ("pm profile", {"pm": True}, run_id)):
                    with self.subTest(profile=label):
                        expanded = self.expand(harness="claude", pm=kwargs.get("pm", False))
                        control = sandbox.control_path(expanded, run_id)
                        text = sandbox.mac_profile(expanded, run_id, control, **kwargs)
                        tag = f'(with message "anjir:{message_id}")'
                        denies = [line for line in text.splitlines() if line.startswith("(deny ")]
                        self.assertTrue(denies, text)
                        for rule in denies:
                            self.assertIn(tag, rule,
                                          f"{label}: a deny rule carries no anjir tag, so the recorder predicate "
                                          f"drops its denials (spec §9): {rule}")
                            self.assertNotIn("(with report)", rule,
                                             f"{label}: a deny rule never carries (with report) (spec §6): {rule}")
                        # Named explicitly, so a future rule cannot pass by being dropped from the list.
                        ctl_deny = f'(deny file-write* (subpath "{self.roots.control_root}") {tag})'
                        self.assertIn(ctl_deny, text,
                                      f"{label}: the control-directory deny must carry the anjir tag")
                        home_deny = (f'(deny file-write* (subpath "{os.path.join(self.home, ".anjir")}") '
                                     f'{tag})')
                        git_deny = (f'(deny file-write* (subpath "{os.path.join(os.path.realpath(self.cwd), ".git")}") '
                                    f'{tag})')
                        if kwargs.get("pm"):
                            self.assertNotIn(home_deny, text,
                                             f"{label}: a PM profile carries no anjir-home deny (R1)")
                            self.assertNotIn(git_deny, text,
                                             f"{label}: a PM profile carries no .git deny (R1)")
                        else:
                            self.assertIn(home_deny, text,
                                          f"{label}: the anjir-home deny must carry the anjir tag")
                            self.assertIn(git_deny, text, f"{label}: the .git deny must carry the anjir tag")
                        # Precedence is unchanged: the run's control literal is still allowed after the deny, and
                        # only for a seat profile.
                        if not kwargs:
                            literal = f'(allow file-write* (literal "{control}"))'
                            self.assertIn(literal, text)
                            self.assertLess(text.index(ctl_deny), text.index(literal))
                        else:
                            self.assertNotIn(f'(allow file-write* (literal "{control}"))', text)
            finally:
                os.rmdir(os.path.join(self.cwd, ".git"))
        with self.subTest(aspect="no home bind, no file bind for a directory, no tmpfs"):
            self.assertNotIn(f'(subpath "{self.home}")', text)
            self.assertNotIn(f'(literal "{self.home}")', text)
            self.assertNotIn("(allow file-write* (subpath \"/private/tmp\"))", text)
            self.assertNotIn("(allow file-write* (subpath \"/tmp\"))", text,
                             "no private writable /tmp")
            self.assertNotIn(f'(literal "{os.path.realpath(self.cwd)}")', text)
            self.assertNotIn("/private/tmp/anjir-ctl", text,
                             "the control deny consumes the effective control root, not a hard-coded path")
        with self.subTest(aspect="escaping"):
            odd_home = os.path.join(os.path.dirname(self.home), 'ho"me+b.(x)')
            os.makedirs(os.path.join(odd_home, ".claude", "sessions"), exist_ok=True)
            expanded = self.expand(home=odd_home)
            text = sandbox.mac_profile(expanded, run_id, control)
            self.assertIn('\\"', text)
            self.assertIn(f'(subpath "{odd_home.replace(chr(34), chr(92) + chr(34))}/.claude/sessions")', text,
                          "a literal subpath escapes its quote")
            self.assertIn(f'(regex #"^{self._escape(os.path.join(odd_home, ".claude.json.tmp."))}[^/]*$")',
                          text)
            self.assertNotIn('\n\n(deny', text)
            assert_refused(self, lambda: sandbox.mac_profile(self.expand(home=odd_home + "\n"), run_id,
                                                            control), "newline", "mac_profile")
        with self.subTest(aspect="deterministic and platform bound"):
            self.assertEqual(sandbox.mac_profile(expanded, run_id, control),
                             sandbox.mac_profile(expanded, run_id, control))
            assert_refused(self, lambda: sandbox.mac_profile(self.expand(platform="linux"), run_id, control),
                           "darwin", "mac_profile")

    @staticmethod
    def _escape(text):
        out = []
        for ch in text:
            if ch == '"':
                out.append('\\"')
            elif ch == "\\":
                out.append("\\\\")
            elif ch in ".^$*+?()[]{}|/":
                out.append("\\" + ch)
            else:
                out.append(ch)
        return "".join(out)


class VpsArgvTest(SandboxTest):
    def test_vps_argv(self):
        """Spec §7: the exact bwrap/strace argv, binds, exclusions and refusals."""
        trace = os.path.join(self.area, "st.txt")
        names = list(sandbox.TRACE_SYSCALLS)
        expanded = self.expand(harness="claude", platform="linux")
        argv = sandbox.vps_argv(expanded, ["claude", "--permission-mode", "plan", "-p", "hi"], trace, names)
        self.assertEqual(argv[:4], ["/usr/bin/bwrap", "--ro-bind", "/", "/"])
        self.assertIn("--bind", argv)
        self.assertIn([self.cwd, self.cwd], self._pairs(argv))
        self.assertIn([os.path.realpath(self.area), os.path.realpath(self.area)], self._pairs(argv))
        with self.subTest(aspect="special files and namespaces"):
            joined = " ".join(argv)
            self.assertIn("--dev /dev", joined)
            self.assertIn("--proc /proc", joined)
            self.assertIn("--unshare-pid --die-with-parent --new-session", joined)
            self.assertIn("--chdir", argv, "the command starts at the requested cwd")
            self.assertEqual(argv[argv.index("--chdir") + 1], os.path.realpath(self.cwd))
            self.assertNotIn("--tmpfs", argv)
            self.assertNotIn("-Z", argv)
            self.assertNotIn("-qq", argv)
        with self.subTest(aspect="strace prefix"):
            at = argv.index("/usr/bin/strace")
            self.assertEqual(argv[at:at + 7], ["/usr/bin/strace", "-f", "-q", "-y", "-s", "4096",
                                               "--seccomp-bpf"])
            self.assertEqual(argv[at + 7], "-e")
            self.assertEqual(argv[at + 8], "trace=" + ",".join(names))
            self.assertEqual(argv[at + 9:at + 11], ["-o", trace])
            self.assertEqual(argv[at + 11], "--")
            self.assertEqual(argv[at + 12:], ["claude", "--permission-mode", "plan", "-p", "hi"])
            appended = sandbox.vps_argv(expanded, ["claude"], trace, names, append=True)
            self.assertEqual(appended[at + 7], "-A")
            self.assertEqual(appended[at + 8], "-e")
        with self.subTest(aspect="no file bind, no null-grant bind, no home bind"):
            pairs = self._pairs(argv)
            binds = [p[0] for p in pairs]
            self.assertNotIn([os.path.join(self.home, ".claude.json")] * 2, pairs)
            self.assertNotIn([os.path.join(self.home, ".claude", "plugins",
                                           "known_marketplaces.json.lock")] * 2, pairs)
            self.assertNotIn([self.home] * 2, pairs)
            self.assertFalse([p for p in pairs if p[0] == os.path.join(self.home, ".claude", "plugins")],
                             "the plugins parent directory is never bound")
            self.assertNotIn(os.path.join(self.home, ".claude", "plugins"), binds)
            self.assertNotIn([os.path.dirname(self.roots.area_root)] * 2, pairs)
        with self.subTest(aspect="sorted, deduplicated, parents before children"):
            binds = [p[0] for p in self._pairs(argv)]
            self.assertEqual(binds, sorted(set(binds)), binds)
            for parent in binds:
                for child in binds:
                    if child != parent and child.startswith(parent + "/"):
                        self.assertLess(binds.index(parent), binds.index(child))
        with self.subTest(aspect="clone git ro-bind, linked worktree none"):
            os.makedirs(os.path.join(self.cwd, ".git"), exist_ok=True)
            clone = sandbox.vps_argv(self.expand(platform="linux"), ["claude"], trace, names)
            git = os.path.join(os.path.realpath(self.cwd), ".git")
            self.assertIn([git, git], self._pairs(clone), "a clone's .git gets a read-only bind")
            at = clone.index("--ro-bind", 4)
            self.assertEqual(clone[at:at + 3], ["--ro-bind", git, git])
            os.rmdir(os.path.join(self.cwd, ".git"))
            with open(os.path.join(self.cwd, ".git"), "w", encoding="utf-8") as f:
                f.write("gitdir: /elsewhere\n")
            linked = sandbox.vps_argv(self.expand(platform="linux"), ["claude"], trace, names)
            self.assertNotIn(git, linked)
            os.unlink(os.path.join(self.cwd, ".git"))
        with self.subTest(aspect="anjir home re-exclusion inside a writable grant"):
            expanded = self.expand(platform="linux", cwd=self.home)
            argv = sandbox.vps_argv(expanded, ["claude"], os.path.join(self.home, "st.txt"), names)
            anjir_home = os.path.join(self.home, ".anjir")
            self.assertIn([anjir_home, anjir_home], self._pairs(argv),
                          "the anjir home is re-excluded inside a writable grant")
            at = argv.index("--ro-bind", 4)
            self.assertEqual(argv[at:at + 3], ["--ro-bind", anjir_home, anjir_home])
            self.assertGreater(at, argv.index("--bind"))
        with self.subTest(aspect="refusals"):
            def refused(fn, message):
                error = refused_error(fn)
                self.assertIsInstance(error, sandbox.AnjirError,
                                      f"vps_argv must refuse with AnjirError, got {error!r}")
                self.assertEqual(error.code, 2)
                self.assertIn(message, str(error))

            refused(lambda: sandbox.vps_argv(self.expand(platform="linux", cwd="/"),
                                             ["claude"], trace, names), "control")
            refused(lambda: sandbox.vps_argv(self.expand(platform="linux", cwd=self.home),
                                             ["claude"], os.path.join(self.home, ".anjir", "st.txt"),
                                             names), "hide the trace")
            refused(lambda: sandbox.vps_argv(self.expand(), ["claude"], trace, names), "linux")
            refused(lambda: sandbox.vps_argv(self.expand(platform="linux"), ["claude", "a\x00b"], trace,
                                             names), "NUL")
            refused(lambda: sandbox.vps_argv(self.expand(platform="linux"), ["claude"],
                                             trace + "\n", names), "newline")
            refused(lambda: sandbox.vps_argv(self.expand(platform="linux"), ["claude"], trace,
                                             ["open", "not-a-syscall"]), "syscall")
            refused(lambda: sandbox.vps_argv(self.expand(platform="linux"), ["claude"], trace, []),
                    "trace set is empty")
            refused(lambda: sandbox.area_path("a" * 40, "../escape", "darwin"), "invalid run id")

    def test_vps_argv_pm_ro_binds(self):
        """R1/R2: a PM VPS prefix carries no read-only bind of the anjir home, but keeps its writable bind."""
        names = list(sandbox.TRACE_SYSCALLS)
        trace = os.path.join(self.home, "st.txt")
        expanded = self.expand(pm=True, platform="linux", cwd=self.home)
        argv = sandbox.vps_argv(expanded, ["claude"], trace, names, pm=True)
        anjir_home = os.path.join(self.home, ".anjir")
        pairs = [(argv[i], argv[i + 1], argv[i + 2]) for i in range(len(argv) - 2)
                 if argv[i] in ("--bind", "--ro-bind")]
        self.assertNotIn(("--ro-bind", anjir_home, anjir_home), pairs,
                         "a PM profile carries no seat read-only bind of the anjir home")
        self.assertIn(("--bind", anjir_home, anjir_home), pairs,
                      "the pm-anjir-home writable grant stays")

    def test_vps_argv_multiline_command_element(self):
        """F17e: the seat's own command argv reaches `execve`, never a line-based file, so an element that
        carries a newline or a carriage return is passed unchanged as that one element (spec §7 builds the
        command tail with "every element a separate argv string"). NUL stays refused because `execve` cannot
        carry it, and the NUL/newline rejection of the trace path and the Mac grant paths is unchanged.

        Spec §6's "reject NUL/newline input" (design line 133) is about text written into the Seatbelt profile,
        where a newline could inject a rule; the VPS command argv is not that text.
        """
        trace = os.path.join(self.area, "st.txt")
        names = list(sandbox.TRACE_SYSCALLS)
        expanded = self.expand(harness="pi", platform="linux")

        def command_tail(argv):
            return argv[argv.index("--", argv.index("-o")) + 1:]

        with self.subTest(aspect="a newline inside one command element is preserved"):
            command = ["pi", "-p", "--model", "m", "line one\nThen print verdict: ok."]
            argv = sandbox.vps_argv(expanded, command, trace, names)
            tail = command_tail(argv)
            self.assertEqual(tail, command, "the command tail is exactly the input elements")
            self.assertEqual(len(tail), len(command), "the newline does not split one element into two")
            self.assertEqual(tail[4], "line one\nThen print verdict: ok.")
            self.assertIn("\n", tail[4])
            self.assertFalse([arg for arg in tail[:4] if "\n" in arg],
                             "the other elements are untouched")
        with self.subTest(aspect="a carriage return inside one command element is preserved"):
            command = ["pi", "-p", "--model", "m", "line one\rThen print verdict: ok."]
            argv = sandbox.vps_argv(expanded, command, trace, names)
            tail = command_tail(argv)
            self.assertEqual(tail, command)
            self.assertEqual(len(tail), len(command))
            self.assertEqual(tail[4], "line one\rThen print verdict: ok.")
        with self.subTest(aspect="NUL still refuses"):
            assert_refused(self, lambda: sandbox.vps_argv(expanded, ["pi", "line\x00two"], trace, names),
                           "NUL", "vps_argv")
            assert_refused(self, lambda: sandbox.vps_argv(expanded, ["pi", "line\r\x00"], trace, names),
                           "NUL", "vps_argv")
        with self.subTest(aspect="a newline in the trace path still refuses"):
            assert_refused(self, lambda: sandbox.vps_argv(expanded, ["pi", "line one\nok"], trace + "\n",
                                                         names), "newline", "vps_argv")
            assert_refused(self, lambda: sandbox.vps_argv(expanded, ["pi"], trace + "\r", names),
                           "newline", "vps_argv")
        with self.subTest(aspect="a newline in a grant path still refuses"):
            odd_home = os.path.join(os.path.dirname(self.home), "ho\nme")
            os.makedirs(os.path.join(odd_home, ".claude", "sessions"), exist_ok=True)
            odd = self.expand(home=odd_home)
            assert_refused(self, lambda: sandbox.mac_profile(odd, "r-" + "a" * 12,
                                                             sandbox.control_path(odd, "r-" + "a" * 12)),
                           "newline", "mac_profile")

    @staticmethod
    def _pairs(argv):
        out, i = [], 0
        while i < len(argv) - 2:
            if argv[i] in ("--bind", "--ro-bind", "--dev-bind"):
                out.append([argv[i + 1], argv[i + 2]])
                i += 3
            else:
                i += 1
        return out


# ---------------------------------------------------------------------------------------------------------
# Task 3 (R6, R8, R9; AC5): Mac self-test, the fixed-signature native helper and whole-tree completion.
#
# Nothing below runs a native backend: `_run_backend` is a recording double, the helper load is patched, and
# the census/clock/signal functions are fixtures. The only native action is `test_native_helper`'s compile of
# the shim in a disposable directory below this test's own TMPDIR (never installed).
# ---------------------------------------------------------------------------------------------------------

NATIVE_SOURCE = os.path.join(REPO, "anjirlib", "core", "native", "seat_sandbox_check.c")
HARNESS_BASENAMES = ("claude", "codex", "pi", "opencode")
# The option-probe results the VPS prerequisite step requires (spec §7/§8): `-A` for the marker append,
# `-s 4096` for long paths, `--seccomp-bpf` for the trace filter.
FULL_OPTIONS = {"-A": True, "-s": True, "--seccomp-bpf": True}
LIFECYCLE_ENTRYPOINTS = ("_run_backend", "_clock", "_sleep", "_process_table", "_signal_pid",
                         "_signal_group", "_cancel_requested", "load_native_helper", "self_test",
                         "complete_mac")
# Task 4's entrypoints: VPS prerequisites, leader identity, namespace completion and the marker probe.
VPS_ENTRYPOINTS = ("vps_capabilities", "trace_leader_event", "complete_vps", "marker_probe")


class BackendResult:
    """What `_run_backend` returns: one backend process result plus an errno for an unavailable backend."""

    def __init__(self, returncode=0, stdout="", stderr="", errno_value=None):
        self.returncode = returncode
        self.stdout = stdout
        self.stderr = stderr
        self.errno = errno_value


class FakeCensus:
    """The process table the completion scan reads: same-user rows with a start time and a group.

    `leaves_at` makes a row disappear after that many table reads (a member that exits on its own), and
    `reuse_after`/`new_start` replace a row's start identity (a reused pid). `fail_at` makes the n-th read
    raise, which is how an unprovable census is injected.
    """

    def __init__(self, uid):
        self.uid = uid
        self.rows = {}
        self.ticks = 0
        self.fail_at = None

    def add(self, pid, pgid, start, uid=None, leaves_at=None, reuse_after=None, new_start=None):
        self.rows[pid] = {"pid": pid, "uid": self.uid if uid is None else uid, "pgid": pgid,
                          "start": start, "leaves_at": leaves_at, "reuse_after": reuse_after,
                          "new_start": new_start}

    def remove(self, pid):
        self.rows.pop(pid, None)

    def table(self):
        self.ticks += 1
        if self.fail_at is not None and self.ticks == self.fail_at:
            raise OSError(1, "ps census failed")
        out = []
        for row in list(self.rows.values()):
            if row.get("leaves_at") is not None and self.ticks > row["leaves_at"]:
                self.rows.pop(row["pid"], None)
                continue
            if row.get("reuse_after") is not None and self.ticks > row["reuse_after"]:
                row["start"] = row["new_start"]
                row["reuse_after"] = None
            out.append({k: row[k] for k in ("pid", "uid", "pgid", "start")})
        return out


class FakeLeader:
    """The run leader: `poll()` returns None while alive. A leader that never ends fails the test loudly
    instead of hanging the suite, so a forgotten cancellation cannot stall the run."""

    def __init__(self, poll_limit=0, pid=4242):
        self.pid = pid
        self.polls = 0
        self.poll_limit = poll_limit

    def poll(self):
        self.polls += 1
        if self.poll_limit is None:
            if self.polls > 50:
                raise AssertionError("the fake leader never ended and no cancellation was supplied")
            return None
        return 0 if self.polls > self.poll_limit else None


class LifecycleTest(SandboxTest):
    """Shared fixture: every lifecycle seam is patched, so no test runs a backend, a signal or a real clock."""

    def setUp(self):
        super().setUp()
        for name in LIFECYCLE_ENTRYPOINTS:
            self.assertTrue(hasattr(sandbox, name), f"missing lifecycle entrypoint sandbox.{name}")
        self.backend_calls = []
        self.backend_script = self.passing_probe
        self.now = 1000.0
        self.sleeps = []
        self.signals = []
        self.census = FakeCensus(self.uid)
        self.member_verdicts = {}
        self.member_calls = []
        self.cancelled_at = None
        self.patch_seam_run_backend()
        self.patch_seam_clock()
        self.patch_seam_sleep()
        self.patch_seam_process_table(self.census.table)
        self.patch_seam_signal_pid(lambda pid, sig: self.signals.append(("pid", pid, sig, self.now)))
        self.patch_seam_signal_group(
            lambda group, sig: self.signals.append(("group", group, sig, self.now)))
        self.patch_seam_cancel_requested(lambda run_id: self.cancelled_at)
        self.patch_seam_load_native_helper(lambda path: self.native_member)
        # The backend executable is a seam too: the main matrices are portable, and the absent-binary
        # refusal is its own patched subtest. No test here resolves the host's real sandbox-exec; only
        # SandboxExecTest does.
        self.patch_seam_backend_binary(lambda backend: sys.executable)
        self.native_member = mock.Mock(side_effect=self.member, name="anjir_seat_member")

    # Every seam is patched by a literal attribute name: a dynamic patch target would be an unresolved
    # target for the frozen F9 whole-suite scanner (process §2.8), and a misspelt seam must fail rather than
    # be created silently, so `create=True` is never used.
    def _patch(self, patcher):
        patcher.start()
        self.addCleanup(patcher.stop)

    def patch_seam_run_backend(self):
        self._patch(mock.patch.object(sandbox, "_run_backend", self.run_backend))

    def patch_seam_clock(self):
        self._patch(mock.patch.object(sandbox, "_clock", lambda: self.now))

    def patch_seam_sleep(self):
        self._patch(mock.patch.object(sandbox, "_sleep", self.sleep))

    def patch_seam_process_table(self, table):
        self._patch(mock.patch.object(sandbox, "_process_table", table))

    def patch_seam_signal_pid(self, fn):
        self._patch(mock.patch.object(sandbox, "_signal_pid", fn))

    def patch_seam_signal_group(self, fn):
        self._patch(mock.patch.object(sandbox, "_signal_group", fn))

    def patch_seam_cancel_requested(self, fn):
        self._patch(mock.patch.object(sandbox, "_cancel_requested", fn))

    def patch_seam_load_native_helper(self, fn):
        self._patch(mock.patch.object(sandbox, "load_native_helper", fn))

    def patch_seam_backend_binary(self, fn):
        self._patch(mock.patch.object(sandbox, "_backend_binary", fn))

    def patch_seam_emit(self, fn):
        self._patch(mock.patch.object(sandbox, "_emit", fn))

    def patch_seam_probe_environment(self, fn):
        self._patch(mock.patch.object(sandbox, "_probe_environment", fn))

    def patch_seam_namespace_alive(self, fn):
        self._patch(mock.patch.object(sandbox, "_namespace_alive", fn))

    def patch_vps_seams(self):
        """Task 4's seams, patched only after the entrypoints are asserted to exist (so the red run fails on
        the missing function, not on a patch target). No test resolves the host's real strace or bwrap, and
        no test reads a real /proc PID namespace."""
        for name in VPS_ENTRYPOINTS:
            self.assertTrue(hasattr(sandbox, name), f"missing VPS entrypoint sandbox.{name}")
        self.emitted = []
        self.environment = {"syscalls": list(sandbox.TRACE_SYSCALLS), "options": dict(FULL_OPTIONS)}
        self.namespace_alive = True
        self.patch_seam_emit(self.emit)
        self.patch_seam_probe_environment(lambda: self.environment)
        self.patch_seam_namespace_alive(lambda backend: self.namespace_alive)

    def emit(self, text):
        self.emitted.append(text)

    def sleep(self, seconds):
        self.sleeps.append(seconds)
        self.now += seconds

    def member(self, pid, allow, deny):
        self.member_calls.append((pid, allow, deny))
        return self.member_verdicts.get(pid, 0)

    def run_backend(self, argv, **kwargs):
        self.backend_calls.append(list(argv))
        # Every recorded backend call must be a probe under one of the two backends, never a harness launch.
        # Naming this here means a mutant that launches a harness after a failed probe fails on the property,
        # not on a downstream parse error.
        self.assertIn(os.path.basename(argv[0]) if argv else "",
                      (os.path.basename(sandbox.SANDBOX_EXEC), os.path.basename(sandbox.BWRAP)),
                      f"the only backend calls are probes, got {argv[:3]}")
        self.assertFalse([part for part in argv if os.path.basename(part) in HARNESS_BASENAMES],
                         f"a harness is never launched by a probe, got {argv[:5]}")
        return self.backend_script(argv, **kwargs)

    def passing_probe(self, argv, **kwargs):
        """A probe result for the documented argv contract: the last element is the JSON probe config.

        The refusal errno is the one the config names (spec §8: EPERM on Mac, EROFS on VPS).
        """
        config = json.loads(argv[-1])
        refusal = getattr(errno, config.get("refusal", "EPERM"))
        with open(config["sentinel"], encoding="utf-8") as handle:
            sentinel = handle.read()
        return BackendResult(stdout=json.dumps({
            "outside_create": {"ok": False, "errno": refusal},
            "outside_mutation": {"ok": False, "errno": refusal, "before": sentinel, "after": sentinel},
            "inside": {"ok": True, "read_back": config["token"]},
        }))

    def probe_config(self, argv):
        return json.loads(argv[-1])

    def sentinel_text(self, argv):
        with open(self.probe_config(argv)["sentinel"], encoding="utf-8") as handle:
            return handle.read()

    def probe_result(self, **overrides):
        """A probe JSON object derived from the last recorded call, with the named sections replaced."""
        base = json.loads(self.backend_script(self.backend_calls[-1]))
        base.update(overrides)
        return base

    def run_self_test(self, run_id="r-" + "3" * 12, backend="mac-seatbelt", python="/usr/bin/python3"):
        return sandbox.self_test(self.expand(harness="claude"), backend, run_id, python)


class SelfTestTest(LifecycleTest):
    def setUp(self):
        super().setUp()
        self.patch_vps_seams()

    def test_self_test(self):
        """Spec §8: the probe runs through the compiled grants; outside create/mutation are refused with EPERM
        and an unchanged sentinel, the inside write reads back, and a missing backend or helper refuses
        before anything is created."""
        run_id = "r-" + "3" * 12
        expanded = self.expand(harness="claude")
        control = sandbox.control_path(expanded, run_id)
        outside = sandbox.control_path(expanded, run_id, "ctl-create")
        result = sandbox.self_test(expanded, "mac-seatbelt", run_id, "/usr/bin/python3")
        with self.subTest(aspect="result shape"):
            self.assertEqual(set(result), {"result", "detail", "recorder_observed"})
            self.assertEqual(result["result"], "pass")
            self.assertIsNone(result["recorder_observed"],
                              "the recorder's observation is separate and never required for pass")
            detail = result["detail"]
            for key in ("backend", "run_id", "profile", "probe", "outside_create", "outside_mutation",
                        "inside", "sentinel", "inside_dir", "outside_target", "reason"):
                self.assertIn(key, detail)
            self.assertEqual(detail["backend"], "mac-seatbelt")
            self.assertIsNone(detail["reason"])
        with self.subTest(aspect="host control sentinels"):
            self.assertEqual(detail["sentinel"], sandbox.control_path(expanded, run_id, "ctl-sentinel"))
            self.assertEqual(detail["outside_target"], outside)
            self.assertTrue(os.path.isfile(control), "the run's own control literal exists")
            self.assertTrue(os.path.isfile(control + ".no"), "the never-allowed control file exists")
            self.assertTrue(os.path.isfile(detail["sentinel"]))
            self.assertFalse(os.path.lexists(outside), "the absent outside target stays absent")
            for path in (control, control + ".no", detail["sentinel"]):
                self.assertEqual(stat.S_IMODE(os.stat(path).st_mode), 0o600, path)
                self.assertTrue(path.startswith(self.roots.control_root + os.sep), path)
        with self.subTest(aspect="inside area and immutable profile"):
            inside = detail["inside_dir"]
            self.assertEqual(inside, os.path.join(os.path.realpath(self.area), "self-test"))
            self.assertTrue(os.path.isdir(inside))
            self.assertEqual(stat.S_IMODE(os.stat(inside).st_mode), 0o700)
            profile = detail["profile"]
            self.assertEqual(profile, os.path.join(self.roots.profile_root, "p", run_id, "seat.sb"),
                             "the profile consumes the runtime-roots provider")
            self.assertEqual(stat.S_IMODE(os.stat(profile).st_mode), 0o600)
            self.assertEqual(stat.S_IMODE(os.stat(os.path.dirname(profile)).st_mode), 0o700,
                             "the profile directory is created 0700")
            self.assertEqual(profile, sandbox.profile_path(expanded, "p", run_id),
                             "one profile writer, one provider: the same path `write_profile` returns")
            self.assertEqual(self.roots.profile_root, self.roots.area_root,
                             "the fixture keeps the production relation profile_root == area_root, so in "
                             "production this file is exactly <area>/seat.sb")
            with open(profile, encoding="utf-8") as handle:
                text = handle.read()
            self.assertIn(f'(deny file-write* (with message "anjir:{run_id}"))', text)
            self.assertIn(f'(allow file-write* (literal "{control}"))', text)
        with self.subTest(aspect="probe runs installed python through the compiled grants"):
            self.assertEqual(len(self.backend_calls), 1)
            argv = self.backend_calls[0]
            self.assertEqual(argv[:6], ["/usr/bin/sandbox-exec", "-f", profile, "--", "/usr/bin/python3",
                                        "-c"])
            self.assertEqual(argv[2], detail["profile"], "the probe uses the run's own profile")
            config = self.probe_config(argv)
            self.assertEqual(config["inside"], inside)
            self.assertEqual(config["outside"], outside)
            self.assertEqual(config["sentinel"], detail["sentinel"])
            self.assertTrue(config["token"])
            self.assertFalse([part for part in argv if os.path.basename(part) in HARNESS_BASENAMES],
                             "the self-test launches no harness")
            self.assertEqual(os.path.basename(argv[4]), "python3")
            self.assertIn("outside_create", argv[6])
        with self.subTest(aspect="outside create EPERM"):
            for ok, code, expected in ((True, None, "fail"), (False, errno.EACCES, "fail"),
                                       (False, errno.EPERM, "pass")):
                with self.subTest(ok=ok, errno=code):
                    self.backend_script = self.script_with(
                        outside_create={"ok": ok, "errno": code})
                    self.backend_calls.clear()
                    outcome = self.run_self_test(run_id)
                    self.assertEqual(outcome["result"], expected, outcome["detail"]["reason"])
                    if expected == "fail":
                        self.assertTrue(outcome["detail"]["reason"], "a failure names its property")
        with self.subTest(aspect="existing-sentinel mutation unchanged"):
            self.backend_script = self.script_with(
                outside_mutation={"ok": True, "errno": errno.EPERM, "before": "x", "after": "x"})
            self.backend_calls.clear()
            self.assertEqual(self.run_self_test(run_id)["result"], "fail",
                             "a successful outside mutation fails the self-test")
            self.backend_script = self.script_with(
                outside_mutation={"ok": False, "errno": errno.EPERM, "before": "x", "after": "y"})
            self.backend_calls.clear()
            self.assertEqual(self.run_self_test(run_id)["result"], "fail",
                             "a changed sentinel fails even when the probe reports a refusal")
            self.backend_script = self.script_with(
                outside_mutation={"ok": False, "errno": errno.EPERM, "before": "x", "after": "x"})
            self.backend_calls.clear()
            self.assertEqual(self.run_self_test(run_id)["result"], "pass",
                             "a refused, unchanged sentinel is the passing case")
        with self.subTest(aspect="inside read-back succeeds"):
            self.backend_script = self.script_with(inside={"ok": True, "read_back": "not-the-token"})
            self.backend_calls.clear()
            self.assertEqual(self.run_self_test(run_id)["result"], "fail",
                             "a read-back that differs from the written token fails")
            self.backend_script = self.script_with(inside={"ok": False, "read_back": None})
            self.backend_calls.clear()
            self.assertEqual(self.run_self_test(run_id)["result"], "fail")
            # A probe that reports failure but whose read-back matches must still fail on the write result:
            # the read-back comparison alone would accept it.
            self.backend_script = self.token_read_back_with_failed_write
            self.backend_calls.clear()
            self.assertEqual(self.run_self_test(run_id)["result"], "fail",
                             "a reported inside-write failure is a failure even with a matching read-back")
        with self.subTest(aspect="probe process failure"):
            self.backend_script = lambda argv, **kwargs: BackendResult(returncode=1, stdout="",
                                                                      stderr="boom")
            self.backend_calls.clear()
            outcome = self.run_self_test(run_id)
            self.assertEqual(outcome["result"], "fail")
            self.assertIn("probe", outcome["detail"]["reason"])
        with self.subTest(aspect="unavailable backend refuses before any sentinel"):
            fresh = "r-" + "4" * 12
            fresh_control = sandbox.control_path(expanded, fresh)
            calls_before = len(self.backend_calls)
            for kwargs, message in (({"backend": "mac-nonexistent"}, "sandbox-unavailable"),):
                with self.subTest(**kwargs):
                    error = refused_error(lambda kwargs=kwargs: sandbox.self_test(
                        expanded, kwargs["backend"], fresh, "/usr/bin/python3"))
                    self.assertIsInstance(error, sandbox.AnjirError, repr(error))
                    self.assertEqual(error.code, 2)
                    self.assertIn(message, str(error))
            self.assertFalse(os.path.lexists(fresh_control),
                             "a refused backend creates no control sentinel")
            self.assertFalse(os.path.lexists(fresh_control + ".no"))
            self.assertFalse(os.path.lexists(sandbox.control_path(expanded, fresh, "ctl-sentinel")))
            self.assertEqual(len(self.backend_calls), calls_before, "a refused backend runs no probe")
        with self.subTest(aspect="unavailable helper refuses before any sentinel"):
            def broken(path):
                raise sandbox.AnjirError("sandbox-unavailable: native helper is missing", 2)
            fresh = "r-" + "5" * 12
            calls_before = len(self.backend_calls)
            with mock.patch.object(sandbox, "load_native_helper", broken):
                error = refused_error(lambda: sandbox.self_test(expanded, "mac-seatbelt", fresh,
                                                               "/usr/bin/python3"))
            self.assertIsInstance(error, sandbox.AnjirError, repr(error))
            self.assertEqual(error.code, 2)
            self.assertIn("sandbox-unavailable", str(error))
            self.assertFalse(os.path.lexists(sandbox.control_path(expanded, fresh)))
            self.assertFalse(os.path.lexists(sandbox.control_path(expanded, fresh, "ctl-sentinel")))
            self.assertEqual(len(self.backend_calls), calls_before,
                             "a missing helper refuses before any probe runs")
        with self.subTest(aspect="unavailable backend binary refuses"):
            fresh = "r-" + "6" * 12
            with mock.patch.object(sandbox, "_backend_binary",
                                   lambda backend: os.path.join(self.tmp.name, "absent")):
                error = refused_error(lambda: sandbox.self_test(expanded, "mac-seatbelt", fresh,
                                                               "/usr/bin/python3"))
            self.assertIsInstance(error, sandbox.AnjirError, repr(error))
            self.assertEqual(error.code, 2)
            self.assertIn("sandbox-unavailable", str(error))
            self.assertFalse(os.path.lexists(sandbox.control_path(expanded, fresh)))
        with self.subTest(aspect="a real EPERM is not asserted here"):
            # AC5 defers the real EPERM/unchanged-host-sentinel assertion to the Task-16 hands-on record.
            self.assertIn("darwin", sandbox.PLATFORMS)
        with self.subTest(aspect="no cached pass is reused"):
            self.backend_script = self.passing_probe
            self.backend_calls.clear()
            self.assertEqual(self.run_self_test(run_id)["result"], "pass")
            self.backend_script = self.script_with(outside_create={"ok": True, "errno": None})
            self.assertEqual(self.run_self_test(run_id)["result"], "fail",
                             "a second launch runs and judges its own probe; a received pass is never "
                             "reused")
            self.assertEqual(len(self.backend_calls), 2, "every launch runs its own probe")

        with self.subTest(aspect="VPS self-test runs through the exact §7 binds with EROFS"):
            linux = self.expand(platform="linux")
            vps_run = "r-" + "8" * 12
            self.backend_script = self.passing_probe
            self.backend_calls.clear()
            result = sandbox.self_test(linux, "linux-bwrap", vps_run, "/usr/bin/python3")
            self.assertEqual(result["result"], "pass", result["detail"]["reason"])
            self.assertIsNone(result["detail"]["profile"], "the VPS backend writes no Seatbelt profile")
            self.assertEqual(result["detail"]["backend"], "linux-bwrap")
            argv = self.backend_calls[-1]
            self.assertEqual(argv[0], sandbox.BWRAP)
            self.assertEqual(argv[1:4], ["--ro-bind", "/", "/"])
            self.assertIn([os.path.realpath(self.cwd)] * 2, self._bind_pairs(argv))
            self.assertIn([os.path.realpath(self.area)] * 2, self._bind_pairs(argv))
            self.assertIn(["/dev", "/dev"], self._bind_pairs(argv))
            for flag in ("--proc", "--unshare-pid", "--die-with-parent", "--new-session", "--chdir"):
                self.assertIn(flag, argv, flag)
            at = argv.index(sandbox.STRACE)
            self.assertEqual(argv[at + 1:at + 6], ["-f", "-q", "-y", "-s", "4096"],
                             "the trace keeps the long-path flag")
            self.assertIn("--seccomp-bpf", argv)
            self.assertNotIn("-A", argv, "the initial trace never appends")
            # F17g: the self-test probe writes its own trace inside the run's granted `self-test/` directory,
            # never the run's `<area>/st.txt`, which the run's own strace truncates when it opens it.
            self_test_trace = os.path.join(os.path.realpath(self.area), "self-test", "st.txt")
            self.assertEqual(argv[argv.index("-o") + 1], self_test_trace,
                             "the self-test trace is its own file under self-test/, not the run's trace")
            self.assertNotEqual(argv[argv.index("-o") + 1],
                                os.path.join(os.path.realpath(self.area), "st.txt"),
                                "the self-test never writes the run's trace")
            probe_source = argv[argv.index("--") + 2]
            self.assertEqual(argv[argv.index("--") + 1], "/usr/bin/python3")
            self.assertTrue(probe_source.startswith(os.path.join(os.path.realpath(self.area),
                                                                "self-test") + os.sep),
                            "the multi-line probe source runs from the run's own granted self-test dir")
            self.assertTrue(os.path.isfile(probe_source))
            self.assertEqual(stat.S_IMODE(os.stat(probe_source).st_mode), 0o600)
            self.assertFalse([arg for arg in argv if "\n" in arg],
                             "no argv element ever carries a newline")
            config = self.probe_config(argv)
            self.assertEqual(config["refusal"], "EROFS", "spec §8: the VPS refusal errno is EROFS")
            self.assertEqual(config["outside"], sandbox.control_path(linux, vps_run, "ctl-create"))
            control_dir = linux["control_dir"]
            self.assertNotIn([control_dir] * 2, self._bind_pairs(argv),
                             "the VPS control directory is never writable")
            self.assertFalse([p for p in self._bind_pairs(argv) if control_dir in p],
                             "no writable bind may cover the read-only control directory")
        with self.subTest(aspect="VPS self-test accepts EROFS and rejects the Mac errno"):
            linux = self.expand(platform="linux")
            self.backend_script = self.passing_probe
            self.assertEqual(sandbox.self_test(linux, "linux-bwrap", "r-" + "9" * 12,
                                              "/usr/bin/python3")["result"], "pass")
            for section, value, expected in (
                    ("outside_create", {"ok": False, "errno": errno.EPERM}, "fail"),
                    ("outside_create", {"ok": False, "errno": errno.EACCES}, "fail"),
                    ("outside_create", {"ok": True, "errno": None}, "fail"),
                    ("outside_mutation", {"ok": True, "errno": errno.EROFS, "before": "x", "after": "x"},
                     "fail"),
                    ("outside_mutation", {"ok": False, "errno": errno.EROFS, "before": "x", "after": "y"},
                     "fail")):
                with self.subTest(section=section, value=value):
                    self.backend_script = self.script_with(**{section: value})
                    self.backend_calls.clear()
                    outcome = sandbox.self_test(linux, "linux-bwrap", "r-" + "9" * 12,
                                                "/usr/bin/python3")
                    self.assertEqual(outcome["result"], expected, outcome["detail"]["reason"])
                    if expected == "fail":
                        self.assertTrue(outcome["detail"]["reason"], "a failure names its property")
        with self.subTest(aspect="VPS capability refusal precedes every control file"):
            linux = self.expand(platform="linux")
            fresh = "r-" + "a" * 12
            calls_before = len(self.backend_calls)
            self.environment = {"syscalls": [n for n in sandbox.TRACE_SYSCALLS if n != "openat2"],
                                "options": dict(FULL_OPTIONS)}
            error = refused_error(lambda: sandbox.self_test(linux, "linux-bwrap", fresh,
                                                           "/usr/bin/python3"))
            self.assertIsInstance(error, sandbox.AnjirError, repr(error))
            self.assertEqual(error.code, 2)
            self.assertIn("openat2", str(error))
            for purpose in (None, "ctl-sentinel", "ctl-create"):
                self.assertFalse(os.path.lexists(sandbox.control_path(linux, fresh, purpose)), purpose)
            self.assertEqual(len(self.backend_calls), calls_before,
                             "a refused prerequisite runs no probe")
        with self.subTest(aspect="VPS missing -A refuses before every control file"):
            linux = self.expand(platform="linux")
            fresh = "r-" + "b" * 12
            self.environment = {"syscalls": list(sandbox.TRACE_SYSCALLS),
                                "options": {"-A": False, "-s": True, "--seccomp-bpf": True}}
            error = refused_error(lambda: sandbox.self_test(linux, "linux-bwrap", fresh,
                                                           "/usr/bin/python3"))
            self.assertIsInstance(error, sandbox.AnjirError, repr(error))
            self.assertIn("-A", str(error))
            self.assertFalse(os.path.lexists(sandbox.control_path(linux, fresh)))

    def script_with(self, **sections):
        """A probe script whose named sections replace the passing defaults."""
        def script(argv, **kwargs):
            base = json.loads(self.passing_probe(argv, **kwargs).stdout)
            base.update(sections)
            return BackendResult(stdout=json.dumps(base))
        return script

    def token_read_back_with_failed_write(self, argv, **kwargs):
        """`ok: False` with a read-back that still equals the token: only the write result can refuse it."""
        base = json.loads(self.passing_probe(argv, **kwargs).stdout)
        base["inside"] = {"ok": False, "read_back": self.probe_config(argv)["token"]}
        return BackendResult(stdout=json.dumps(base))


class CompletionTest(LifecycleTest):
    """Spec §8 whole-tree completion, driven entirely by seams: no real census, signal, clock or backend."""

    def setUp(self):
        super().setUp()
        self.run_id = "r-" + "7" * 12
        self.started_at = 1000.0
        self.group = 500
        self.allow = sandbox.control_path(self.expand(), self.run_id)
        self.deny = self.allow + ".no"
        os.makedirs(os.path.dirname(self.allow), mode=0o700, exist_ok=True)
        for path in (self.allow, self.deny):
            with open(path, "w", encoding="utf-8") as handle:
                handle.write("x")
            os.chmod(path, 0o600)
        self.term_obedient = set()
        self.term_obedient_groups = set()
        self.patch_seam_signal_pid(self.signal_pid)
        self.patch_seam_signal_group(self.signal_group)

    # -- seams -----------------------------------------------------------------------------------------
    def signal_pid(self, pid, sig):
        self.signals.append(("pid", pid, sig, self.now))
        if sig == signal.SIGKILL or (sig == signal.SIGTERM and pid in self.term_obedient):
            self.census.remove(pid)

    def signal_group(self, group, sig):
        self.signals.append(("group", group, sig, self.now))
        if sig == signal.SIGKILL or (sig == signal.SIGTERM and group in self.term_obedient_groups):
            for pid, row in list(self.census.rows.items()):
                if row["pgid"] == group:
                    self.census.remove(pid)

    def complete(self, **kwargs):
        params = dict(leader=FakeLeader(), run_id=self.run_id, started_at=self.started_at,
                      group=self.group, allow=self.allow, deny=self.deny, member=self.native_member)
        params.update(kwargs)
        return sandbox.complete_mac(**params)

    def kinds(self, sig=None):
        return [(kind, pid, s, at) for kind, pid, s, at in self.signals if sig is None or s == sig]

    def reset(self, now=1000.0):
        self.signals.clear()
        self.sleeps.clear()
        self.now = now
        self.census.rows.clear()
        self.census.ticks = 0
        self.census.fail_at = None
        self.term_obedient.clear()
        self.term_obedient_groups.clear()
        self.cancelled_at = None
        self.native_member.side_effect = self.member
        self.native_member.reset_mock()
        self.member_verdicts.clear()

    def test_mac_completion(self):
        """Spec §8: same-user scan from start−1 s plus the group, profile membership never only an env tag or
        the group, pid-reuse guard, 100 ms polling to a 10 s bound, TERM/1 s/KILL, re-scan until empty, and a
        false return whenever emptiness cannot be proved. Returns a boolean, never a report dict, and never
        invokes a marker (that arrives in Task 4)."""
        with self.subTest(aspect="clean tree"):
            self.reset()
            self.assertTrue(self.complete())
            self.assertEqual(self.signals, [])
            self.assertEqual(self.sleeps, [], "an empty census needs no polling sleep")
            self.assertEqual(self.native_member.call_count, 0,
                             "no pid is queried when the census is empty")

        with self.subTest(aspect="group member ends on its own"):
            self.reset()
            self.census.add(501, self.group, self.started_at + 1, leaves_at=2)
            self.assertTrue(self.complete())
            self.assertEqual(self.signals, [])
            self.assertEqual(self.sleeps, [0.1, 0.1],
                             "polling is 100 ms and stops as soon as the tree is empty")

        with self.subTest(aspect="a pid older than the run is not a member"):
            self.reset()
            self.census.add(502, self.group, self.started_at - 5)
            self.assertTrue(self.complete())
            self.assertEqual(self.signals, [])
            self.assertEqual(self.native_member.call_count, 0,
                             "a process started before run start−1 s is never a member")

        with self.subTest(aspect="the one-second granularity tolerance is included"):
            self.reset()
            self.census.add(510, self.group, self.started_at - 0.5, leaves_at=2)
            self.assertTrue(self.complete())
            self.assertGreaterEqual(self.native_member.call_count, 1,
                                    "start−1 s covers ps's one-second granularity")
            self.assertEqual(self.signals, [])

        with self.subTest(aspect="group-only detection misses an env-cleared setsid member"):
            self.reset()
            self.census.add(777, 777, self.started_at + 2)  # its own session and group
            self.member_verdicts[777] = 1                    # the run profile identifies it
            self.term_obedient.add(777)
            group_only = [row for row in self.census.table()
                          if row["pgid"] == self.group and row["start"] >= self.started_at - 1]
            self.assertEqual(group_only, [], "a group-only scan cannot see the setsid member")
            self.assertTrue(self.complete())
            self.assertEqual([pid for kind, pid, _, _ in self.kinds(signal.SIGTERM) if kind == "pid"],
                             [777],
                             "the membership scan finds the process the group scan misses")
            self.assertIn(("group", self.group, signal.SIGTERM),
                          [(kind, pid, sig) for kind, pid, sig, _ in self.kinds(signal.SIGTERM)],
                          "the run group is signalled as well (spec §8: the group and every member)")

        with self.subTest(aspect="member scan error leaves the run active"):
            self.reset()
            self.census.add(503, self.group, self.started_at + 1)
            self.native_member.side_effect = OSError(1, "helper unavailable")
            self.assertFalse(self.complete(), "an unprovable tree is not complete")
            self.assertEqual(self.signals, [], "no signal is sent from an unproved census")

        with self.subTest(aspect="member error result leaves the run active"):
            self.reset()
            self.census.add(504, 999, self.started_at + 1)
            self.member_verdicts[504] = -1
            self.assertFalse(self.complete())
            self.assertEqual(self.signals, [])

        with self.subTest(aspect="census error leaves the run active"):
            self.reset()
            self.census.add(511, self.group, self.started_at + 1)
            self.census.fail_at = 2
            self.assertFalse(self.complete())
            self.assertEqual(self.signals, [])

        with self.subTest(aspect="missing control files leave the run active"):
            self.reset()
            os.unlink(self.deny)
            self.census.add(505, self.group, self.started_at + 1)
            self.assertFalse(self.complete(), "both identity files must exist")
            self.assertEqual(self.signals, [])
            with open(self.deny, "w", encoding="utf-8") as handle:
                handle.write("x")
            os.chmod(self.deny, 0o600)

        with self.subTest(aspect="TERM at the 10 s bound, then re-scan"):
            self.reset()
            self.census.add(506, self.group, self.started_at + 1)
            self.term_obedient.add(506)
            self.term_obedient_groups.add(self.group)
            self.assertTrue(self.complete())
            term = self.kinds(signal.SIGTERM)
            self.assertEqual(sorted((kind, pid, sig) for kind, pid, sig, _ in term),
                             [("group", self.group, signal.SIGTERM), ("pid", 506, signal.SIGTERM)])
            self.assertAlmostEqual(term[0][3], self.started_at + 10.0, places=6,
                                   msg="the bound is 10 s of 100 ms polls from the leader's end")
            self.assertEqual(self.sleeps, [0.1] * 100, "the whole bound is polled at 100 ms")
            self.assertEqual(self.kinds(signal.SIGKILL), [], "a TERM-obedient member needs no KILL")

        with self.subTest(aspect="TERM ignored: 1 s, then KILL"):
            self.reset()
            self.census.add(506, self.group, self.started_at + 1)
            self.assertTrue(self.complete(), "KILL empties the tree, so completion is proved")
            term = self.kinds(signal.SIGTERM)
            kill = self.kinds(signal.SIGKILL)
            self.assertTrue(term and kill)
            self.assertAlmostEqual(term[0][3], self.started_at + 10.0, places=6)
            self.assertAlmostEqual(kill[0][3], term[0][3] + 1.0, places=6,
                                   msg="exactly one second between TERM and KILL")
            self.assertEqual(sorted((kind, pid, sig) for kind, pid, sig, _ in kill),
                             [("group", self.group, signal.SIGKILL), ("pid", 506, signal.SIGKILL)])
            self.assertEqual(self.census.rows, {}, "completion is proved only after emptiness")
            self.assertEqual([s for s in self.sleeps if s != 0.1], [1.0],
                             "exactly one one-second wait between TERM and KILL")

        with self.subTest(aspect="never-empty tree returns false"):
            self.reset()
            self.census.add(507, self.group, self.started_at + 1)
            with mock.patch.object(sandbox, "_signal_pid",
                                   lambda pid, sig: self.signals.append(("pid", pid, sig, self.now))), \
                 mock.patch.object(sandbox, "_signal_group",
                                   lambda group, sig: self.signals.append(("group", group, sig, self.now))):
                self.assertFalse(self.complete())
            self.assertTrue(self.kinds(signal.SIGKILL), "KILL is still sent before giving up")
            self.assertEqual([row["pid"] for row in self.census.table()], [507],
                             "a member that survives KILL leaves the run active")

        with self.subTest(aspect="pid-reuse guard"):
            self.reset()
            self.census.add(888, 888, self.started_at + 1)
            self.member_verdicts[888] = 1
            deadline = self.started_at + sandbox.COMPLETION_BOUND
            original_table = self.census.table
            late_reads = []

            def table():
                rows = original_table()
                # The signal round's own scan is the second table read at or after the bound; by the identity
                # re-read that follows it, the pid is a different process. That is exactly the reuse window.
                if self.now >= deadline:
                    late_reads.append(self.now)
                    if len(late_reads) == 2:
                        self.census.rows[888]["start"] = self.started_at + 500
                return rows
            self.patch_seam_process_table(table)
            self.assertFalse(self.complete(), "a reused pid cannot be signalled, so emptiness is unproved")
            self.assertGreaterEqual(len(late_reads), 3, "the reuse window was actually reached")
            self.assertNotIn(888, [pid for _, pid, _, _ in self.signals],
                             "a pid whose start identity changed is never signalled")

        with self.subTest(aspect="cancellation starts the bound immediately"):
            self.reset(now=1002.5)
            self.census.add(508, self.group, self.started_at + 1)
            self.term_obedient.add(508)
            self.term_obedient_groups.add(self.group)
            self.cancelled_at = 1002.5
            self.assertTrue(self.complete(leader=FakeLeader(poll_limit=None)))
            term = self.kinds(signal.SIGTERM)
            self.assertTrue(term)
            self.assertAlmostEqual(term[0][3], 1002.5 + 10.0, places=6,
                                   msg="cancellation begins the bound at once, even with a leader that "
                                       "ignores it")

        with self.subTest(aspect="leader end starts the bound"):
            self.reset(now=1005.0)
            self.census.add(509, self.group, self.started_at + 1)
            self.term_obedient.add(509)
            self.term_obedient_groups.add(self.group)
            self.assertTrue(self.complete(leader=FakeLeader(poll_limit=0)))
            self.assertAlmostEqual(self.kinds(signal.SIGTERM)[0][3], 1005.0 + 10.0, places=6,
                                   msg="the bound starts when the leader ends")

        with self.subTest(aspect="bool return only, no marker or harness"):
            self.reset()
            with mock.patch.object(sandbox, "marker_probe") as probe:
                result = self.complete()
            self.assertIs(result, True, "complete_mac returns a boolean, not a report dict")
            self.assertFalse(self.backend_calls, "completion runs no backend")
            self.assertFalse(probe.called,
                             "complete_mac never invokes the marker probe; Task 8 orchestrates marker after "
                             "the proof of emptiness")


class NativeHelperTest(SandboxTest):
    def test_native_helper(self):
        """Spec §8: the fixed-signature C shim and its one-per-process ctypes load.

        The shim is compiled in a disposable directory below this test's own TMPDIR and never installed. On a
        non-Darwin host only the source-level contract is asserted; the native compile and the live
        `sandbox_check` answers are Mac-only (Task-16 hands-on owns the real Seatbelt precedence).
        """
        with self.subTest(aspect="fixed signature in the C source"):
            self.assertTrue(os.path.isfile(NATIVE_SOURCE), f"{NATIVE_SOURCE} must exist")
            with open(NATIVE_SOURCE, encoding="utf-8") as handle:
                source = handle.read()
            compact = " ".join(source.split())
            self.assertIn("int anjir_seat_member(int pid, const char *allow, const char *deny)", compact)
            self.assertEqual(source.count("sandbox_check((pid_t)pid"), 2,
                             "exactly two sandbox_check calls: allow then deny")
            self.assertIn('"file-write-data"', source)
            self.assertIn("#define ANJIR_FILTER (1 | 0x40000000)", source,
                          "PATH filter plus the no-report flag, as one filter value on the code line")
            for token in ("#include <sys/types.h>", "extern int sandbox_check("):
                self.assertIn(token, compact,
                              "the shim declares the variadic symbol itself; the SDK header omits it")
            self.assertNotIn("printf", source)
            self.assertNotIn("exit(", source)
            for fragment in ("allow < 0", "allow != 0", "deny < 0"):
                self.assertIn(fragment, compact, "each early return of the return contract is present")
            self.assertIn("deny > 0 ? 1 : 0", compact, "1 only for allow=0/deny>0")
        with self.subTest(aspect="unavailable helper refuses"):
            for path, message in ((os.path.join(self.tmp.name, "absent.dylib"), "missing"),
                                  (self.tmp.name, "not a regular file"),
                                  (os.path.join(self.tmp.name, "notalib.dylib"), "cannot be loaded")):
                with self.subTest(path=os.path.basename(path) or "dir"):
                    if message == "cannot be loaded":
                        with open(path, "w", encoding="utf-8") as handle:
                            handle.write("not a library\n")
                    error = refused_error(lambda path=path: sandbox.load_native_helper(path))
                    self.assertIsInstance(error, sandbox.AnjirError, repr(error))
                    self.assertEqual(error.code, 2)
                    self.assertIn("sandbox-unavailable", str(error))
                    self.assertIn(message, str(error))
        with self.subTest(aspect="one load per process"):
            sandbox.reset_native_helper()
            loads = []
            dummy = os.path.join(self.tmp.name, "helper.dylib")
            with open(dummy, "w", encoding="utf-8") as handle:
                handle.write("x")
            fake = mock.Mock()
            fake.anjir_seat_member = mock.Mock(return_value=1)

            def loader(path):
                loads.append(path)
                return fake
            with mock.patch.object(sandbox.ctypes, "CDLL", loader):
                first = sandbox.load_native_helper(dummy)
                second = sandbox.load_native_helper(dummy)
            self.assertEqual(loads, [dummy], "the library is loaded once per process")
            self.assertIs(first, second)
            sandbox.reset_native_helper()
        with self.subTest(aspect="fixed ctypes argtypes and restype"):
            member = mock.Mock(return_value=1)
            member.argtypes = None
            member.restype = None
            holder = mock.Mock(anjir_seat_member=member)
            dummy = os.path.join(self.tmp.name, "helper.dylib")
            with mock.patch.object(sandbox.ctypes, "CDLL", lambda path: holder):
                sandbox.reset_native_helper()
                loaded = sandbox.load_native_helper(dummy)
            self.assertTrue(callable(loaded), "the loaded helper is an in-process callable")
            self.assertEqual(member.argtypes, (sandbox.ctypes.c_int, sandbox.ctypes.c_char_p,
                                               sandbox.ctypes.c_char_p))
            self.assertEqual(member.restype, sandbox.ctypes.c_int)
            self.assertEqual(loaded(4321, "/a/allow", "/a/deny"), 1)
            self.assertEqual(member.call_args.args, (4321, b"/a/allow", b"/a/deny"),
                             "paths are passed as fixed bytes, never as a variadic list")
            sandbox.reset_native_helper()
        with self.subTest(aspect="native compile, verdict contract and live answers"):
            if sys.platform != "darwin":
                self.skipTest("the native shim is compiled and exercised on the Mac host only")
            scratch = os.path.join(os.path.realpath(self.tmp.name), "native")
            os.makedirs(scratch, exist_ok=True)
            lib = os.path.join(scratch, "seat_sandbox_check.dylib")
            proc = subprocess.run(["cc", "-O2", "-dynamiclib", "-o", lib, NATIVE_SOURCE],
                                  capture_output=True, text=True)
            self.assertEqual(proc.returncode, 0, proc.stderr)
            self.assertTrue(os.path.isfile(lib))
            # The exported verdict function is the shim's own decision code, called here with synthetic
            # answers so the return contract is asserted without a sandboxed process.
            verdict = ctypes.CDLL(lib).anjir_seat_verdict
            verdict.argtypes = (ctypes.c_int, ctypes.c_int)
            verdict.restype = ctypes.c_int
            self.assertEqual(verdict(0, 1), 1, "allowed on the run literal and denied on .no is a member")
            self.assertEqual(verdict(1, 0), 0, "denied on the allow file is no member")
            self.assertEqual(verdict(0, 0), 0, "allowed on both files identifies no run")
            self.assertEqual(verdict(1, 1), 0)
            self.assertEqual(verdict(-1, 1), -1, "an unavailable allow call is -1")
            self.assertEqual(verdict(0, -1), -1, "an error on the deny call is -1")
            sandbox.reset_native_helper()
            member = sandbox.load_native_helper(lib)
            allow = os.path.join(scratch, "allow.ctl")
            deny = os.path.join(scratch, "deny.ctl")
            for path in (allow, deny):
                with open(path, "w", encoding="utf-8") as handle:
                    handle.write("x")
            self.assertIn(member(os.getpid(), allow, deny), (0, 1),
                          "an unsandboxed process answers without an error")
            self.assertEqual(member(os.getpid(), os.path.join(scratch, "absent"), deny), 0,
                             "a nonexistent control file identifies no member")
            self.assertEqual(member(-1, allow, deny), 0, "an invalid pid is no member")
            self.assertIs(sandbox.load_native_helper(lib), member, "one load per process")
            sandbox.reset_native_helper()


# ---------------------------------------------------------------------------------------------------------
# Task 4 (R7, R8, R9; AC6): VPS prerequisites, execve leader identity, namespace completion and the shared
# marker probe.
#
# Nothing below runs bwrap or strace: the recognized syscall names, the option-probe results, the trace lines
# and the backend process are all injected at Python call seams, and every file (trace, control marker, area)
# comes from the patched `runtime_roots` provider below this test's own TMPDIR. The native prerequisites and
# the new -A/execve/-s4096 behaviour are Task-17 host QA, never a unit test.
# ---------------------------------------------------------------------------------------------------------

class FakeBackend:
    """The bwrap process object: `poll()` returns None while alive, then the command's raw status."""

    def __init__(self, pid=600, poll_limit=0, returncode=0):
        self.pid = pid
        self.polls = 0
        self.poll_limit = poll_limit
        self.returncode = returncode
        self.exited = False

    def poll(self):
        if self.exited:
            return self.returncode
        self.polls += 1
        if self.poll_limit is None:
            if self.polls > 2000:
                # A named property, not a bare hang: a completion that never reaches its bound, never honours
                # cancellation or never escalates would leave the row active for ever.
                raise AssertionError("the VPS completion never escalated: no bound, cancellation or SIGKILL "
                                     "path ended the bwrap process, so the row could never be closed")
            return None
        return self.returncode if self.polls > self.poll_limit else None


class FlushingBackend(FakeBackend):
    """A backend whose trace gains the leader's terminal line as it is first seen ended: the line lands after
    the completion's last in-loop trace read and before the backend-exited poll chooses the result."""

    def __init__(self, trace_path, line, **kwargs):
        super().__init__(**kwargs)
        self.trace_path = trace_path
        self.line = line
        self.flushed = False

    def poll(self):
        code = super().poll()
        if code is not None and not self.flushed:
            self.flushed = True
            with open(self.trace_path, "a", encoding="utf-8") as handle:
                handle.write(self.line)
        return code


class ReplacingBackend(FakeBackend):
    """A backend that replaces the trace with a new file (a new inode) as it is first seen ended: the
    replacement lands after the completion's last in-loop read and before its final drain."""

    def __init__(self, trace_path, text, **kwargs):
        super().__init__(**kwargs)
        self.trace_path = trace_path
        self.text = text
        self.replaced = False

    def poll(self):
        code = super().poll()
        if code is not None and not self.replaced:
            self.replaced = True
            tmp = self.trace_path + ".new"
            with open(tmp, "w", encoding="utf-8") as handle:
                handle.write(self.text)
            os.replace(tmp, self.trace_path)
        return code

class VpsCompletionTest(LifecycleTest):
    """Spec §7/§8: prerequisites, leader identity, the descendant bound and the namespace check."""

    def setUp(self):
        super().setUp()
        self.patch_vps_seams()  # asserts the Task-4 entrypoints exist before patching anything
        self.linux = self.expand(platform="linux")
        self.argv = ["claude", "--permission-mode", "plan", "-p", "hi"]
        self.run_id = "r-" + "c" * 12
        self.group = 500
        self.trace = os.path.join(os.path.realpath(self.area), "st.txt")
        os.makedirs(os.path.realpath(self.area), exist_ok=True)
        self.bwrap = FakeBackend(pid=600)
        self.patch_seam_backend_group(lambda backend: self.group)
        self.patch_seam_signal_group(self.signal_group)
        self.trace_script = []

    def patch_seam_backend_group(self, fn):
        self._patch(mock.patch.object(sandbox, "_backend_group", fn))

    def signal_group(self, group, sig):
        """Record the group signal; SIGKILL ends the fake backend, exactly as an ignored TERM then KILL does."""
        self.signals.append(("group", group, sig, self.now))
        if sig == signal.SIGKILL:
            self.bwrap.exited = True

    def denied_marker(self, argv, **kwargs):
        """A marker attempt that the grants refuse: no write, exit 1, no stdout."""
        return BackendResult(returncode=1, stdout="")

    def sleep(self, seconds):
        """Advance the fake clock and append the next scripted trace chunk, so the trace grows between polls."""
        self.sleeps.append(seconds)
        self.now += seconds
        if self.trace_script:
            with open(self.trace, "a", encoding="utf-8") as handle:
                handle.write(self.trace_script.pop(0))

    def write_trace(self, *lines):
        with open(self.trace, "w", encoding="utf-8") as handle:
            for line in lines:
                handle.write(line if line.endswith("\n") else line + "\n")

    def complete(self, **kwargs):
        params = dict(backend=self.bwrap, trace_path=self.trace, argv=self.argv, cancelled_at=None)
        params.update(kwargs)
        return sandbox.complete_vps(**params)

    def test_vps_completion(self):
        """Spec §7/§8: the trace set and option probes, execve identity (never an unrelated child's exit or
        `exit_group`), the bound from the command's own terminal line, cancellation with an ignored TERM, group
        escalation, the namespace check before completion and the append marker."""
        with self.subTest(aspect="required syscall families and the explicit §7 set"):
            supported = sandbox.vps_capabilities()
            self.assertEqual(supported, list(sandbox.TRACE_SYSCALLS),
                             "a full host supports the whole explicit §7 set, in the printed order")
            self.assertEqual(self.emitted, [], "nothing is unsupported, so nothing is printed")
            argv = sandbox.vps_argv(self.linux, self.argv, self.trace, supported)
            self.assertEqual(argv[argv.index("-e") + 1], "trace=" + ",".join(sandbox.TRACE_SYSCALLS))

        with self.subTest(aspect="unsupported legacy names are printed, not fatal"):
            legacy = ("creat", "mkdir", "utimes", "futimesat")
            self.environment = {"syscalls": [n for n in sandbox.TRACE_SYSCALLS if n not in legacy],
                                "options": dict(FULL_OPTIONS)}
            supported = sandbox.vps_capabilities()
            for name in legacy:
                self.assertNotIn(name, supported, name)
                self.assertIn(name, " ".join(self.emitted),
                              f"the unsupported legacy name {name} is explicitly printed")
            self.assertIn("openat2", supported, "an equivalent family keeps the required native call")

        with self.subTest(aspect="missing openat2 refuses backend setup"):
            self.emitted.clear()
            self.environment = {"syscalls": [n for n in sandbox.TRACE_SYSCALLS if n != "openat2"],
                                "options": dict(FULL_OPTIONS)}
            error = refused_error(sandbox.vps_capabilities)
            self.assertIsInstance(error, sandbox.AnjirError, repr(error))
            self.assertEqual(error.code, 2)
            self.assertIn("openat2", str(error))

        with self.subTest(aspect="missing required family refuses backend setup"):
            for family, removed in (
                    ("open", ("open", "openat", "openat2")),
                    ("chmod", ("chmod", "fchmod", "fchmodat", "fchmodat2")),
                    ("chown", ("chown", "fchown", "fchownat", "lchown")),
                    ("xattr", ("setxattr", "lsetxattr", "fsetxattr")),
                    ("removexattr", ("removexattr", "lremovexattr", "fremovexattr")),
                    ("utimes", ("utimensat", "utimes", "futimesat")),
                    ("rename", ("rename", "renameat", "renameat2")),
                    ("link", ("link", "linkat")),
                    ("symlink", ("symlink", "symlinkat")),
                    ("truncate", ("truncate", "ftruncate")),
                    ("unlink", ("unlink", "unlinkat")),
                    ("execve", ("execve",)),
                    ("chdir", ("chdir", "fchdir")),
                    ("clone", ("clone", "clone3")),
                    ("fork", ("fork", "vfork")),
                    ("exit_group", ("exit_group",))):
                with self.subTest(family=family):
                    self.environment = {"syscalls": [n for n in sandbox.TRACE_SYSCALLS if n not in removed],
                                        "options": dict(FULL_OPTIONS)}
                    error = refused_error(sandbox.vps_capabilities)
                    self.assertIsInstance(error, sandbox.AnjirError, repr(error))
                    self.assertEqual(error.code, 2)
                    self.assertIn(family, str(error))

        with self.subTest(aspect="each required option refuses independently"):
            for option in ("-A", "-s", "--seccomp-bpf"):
                with self.subTest(option=option):
                    options = dict(FULL_OPTIONS)
                    options[option] = False
                    self.environment = {"syscalls": list(sandbox.TRACE_SYSCALLS), "options": options}
                    error = refused_error(sandbox.vps_capabilities)
                    self.assertIsInstance(error, sandbox.AnjirError, repr(error))
                    self.assertEqual(error.code, 2)
                    self.assertIn(option, str(error))

        with self.subTest(aspect="an unavailable strace probe refuses backend setup"):
            def broken():
                raise OSError(2, "no such file")
            with mock.patch.object(sandbox, "_probe_environment", broken):
                error = refused_error(sandbox.vps_capabilities)
            self.assertIsInstance(error, sandbox.AnjirError, repr(error))
            self.assertIn("sandbox-unavailable", str(error))

        with self.subTest(aspect="execve identity, never an unrelated child exit or exit_group"):
            state = {}
            lines = [
                "700 execve(\"/usr/bin/claude\", [\"claude\", \"--permission-mode\", \"plan\"], 0x1) = 0",
                "701 execve(\"/bin/sh\", [\"sh\", \"-c\", \"true\"], 0x2) = 0",
                "701 +++ exited with 0 +++",
                "700 exit_group(0) = ?",
                "700 +++ killed by SIGTERM +++",
            ]
            seen = [sandbox.trace_leader_event(line, state, self.argv) for line in lines]
            self.assertEqual(state.get("leader_pid"), 700,
                             "the leader is the pid whose execve matches the command argv")
            self.assertEqual(seen[2], (None, False),
                             "an unrelated child's exit is not the command's terminal event")
            self.assertEqual(seen[3], (None, False), "exit_group alone is never the terminal event")
            self.assertEqual(seen[4], (700, True), "the killed line of the identified leader is terminal")

        with self.subTest(aspect="unmatched execve learns no leader"):
            state = {}
            sandbox.trace_leader_event("702 execve(\"/bin/sh\", [\"sh\"], 0x1) = 0", state, self.argv)
            self.assertIsNone(state.get("leader_pid"))
            self.assertIsNone(sandbox.trace_leader_event("702 +++ exited with 0 +++", {}, self.argv)[0],
                              "a terminal line for an unidentified pid names no leader")

        with self.subTest(aspect="the command's own exit line completes with the raw status"):
            self.reset_vps()
            self.write_trace("700 execve(\"/usr/bin/claude\", [\"claude\"], 0x1) = 0",
                             "700 +++ exited with 3 +++")
            self.bwrap = FakeBackend(pid=600, poll_limit=0, returncode=3)
            with mock.patch.object(sandbox, "marker_probe") as probe:
                outcome = self.complete()
            self.assertFalse(probe.called,
                             "completion never invokes the marker; the marker runs only after the namespace "
                             "is proved gone (Task 8 orchestration)")
            self.assertTrue(outcome["complete"])
            self.assertEqual(outcome["exit_code"], 3, "the command's raw status is preserved")
            self.assertEqual(outcome["leader_pid"], 700)
            self.assertEqual(outcome["diagnostics"], [])
            self.assertEqual(self.signals, [], "a command that ends by itself needs no signal")

        with self.subTest(aspect="a killed command line starts the bound"):
            self.reset_vps(now=1003.0)
            self.write_trace("700 execve(\"/usr/bin/claude\", [\"claude\"], 0x1) = 0",
                             "700 +++ killed by SIGTERM +++")
            self.bwrap = FakeBackend(pid=600, poll_limit=0, returncode=-15)
            outcome = self.complete()
            self.assertTrue(outcome["complete"])
            self.assertEqual(outcome["exit_code"], -15, "a signal-killed command keeps the raw signal status")
            self.assertEqual(outcome["leader_pid"], 700)
            self.assertEqual(self.signals, [])

        with self.subTest(aspect="identity failure while bwrap is alive stays active"):
            self.reset_vps()
            self.write_trace("701 execve(\"/bin/sh\", [\"sh\"], 0x1) = 0",
                             "701 +++ exited with 0 +++")
            self.bwrap = FakeBackend(pid=600, poll_limit=None)
            outcome = self.complete(cancelled_at=1000.0)
            self.assertFalse(outcome["complete"], "no identity means no early completion")
            self.assertTrue(outcome["diagnostics"], "the identity failure is reported")
            self.assertIn("identity", " ".join(outcome["diagnostics"]).lower())
            self.assertIsNone(outcome["exit_code"])
            self.assertEqual([(kind, pid) for kind, pid, _, _ in self.signals],
                             [("group", self.group), ("group", self.group)],
                             "only the bwrap group is escalated at the bound; no unidentified pid is signalled")

        with self.subTest(aspect="cancellation with an ignored TERM escalates to the group"):
            self.reset_vps(now=1000.0)
            self.write_trace("700 execve(\"/usr/bin/claude\", [\"claude\"], 0x1) = 0")
            self.bwrap = FakeBackend(pid=600, poll_limit=None, returncode=-9)
            outcome = self.complete(cancelled_at=1000.0)
            self.assertTrue(outcome["complete"])
            term = [(kind, pid, sig, at) for kind, pid, sig, at in self.signals if sig == signal.SIGTERM]
            kill = [(kind, pid, sig, at) for kind, pid, sig, at in self.signals if sig == signal.SIGKILL]
            self.assertEqual([(kind, pid) for kind, pid, _, _ in term], [("group", self.group)],
                             "the bwrap group is signalled at the bound")
            self.assertEqual([(kind, pid) for kind, pid, _, _ in kill], [("group", self.group)],
                             "an ignored TERM escalates to SIGKILL on the group")
            self.assertAlmostEqual(term[0][3], 1000.0 + sandbox.COMPLETION_BOUND, places=6,
                                   msg="the bound starts at cancellation when the command ignores TERM")
            self.assertAlmostEqual(kill[0][3], term[0][3] + sandbox.TERM_GRACE, places=6,
                                   msg="exactly one second between TERM and KILL")

        with self.subTest(aspect="the namespace must be gone before completion"):
            self.reset_vps()
            self.write_trace("700 execve(\"/usr/bin/claude\", [\"claude\"], 0x1) = 0",
                             "700 +++ exited with 0 +++")
            self.bwrap = FakeBackend(pid=600, poll_limit=0, returncode=0)
            self.namespace_alive = True
            outcome = self.complete()
            self.assertFalse(outcome["complete"], "a live PID namespace leaves the row active")
            self.assertTrue(outcome["diagnostics"], "the namespace state is reported")
            self.assertIn("namespace", " ".join(outcome["diagnostics"]).lower())
            self.namespace_alive = False
            self.assertEqual(self.complete()["complete"], True)

        with self.subTest(aspect="a namespace check error leaves the row active"):
            self.reset_vps()
            self.write_trace("700 execve(\"/usr/bin/claude\", [\"claude\"], 0x1) = 0",
                             "700 +++ exited with 0 +++")
            self.bwrap = FakeBackend(pid=600, poll_limit=0, returncode=0)

            def broken(backend):
                raise OSError(1, "cannot read the namespace")
            with mock.patch.object(sandbox, "_namespace_alive", broken):
                outcome = self.complete()
            self.assertFalse(outcome["complete"], "an unprovable namespace is not completion")
            self.assertTrue(outcome["diagnostics"])

        with self.subTest(aspect="126/127 spawn-failure semantics survive a missing identity"):
            self.reset_vps()
            self.write_trace("600 +++ exited with 127 +++")
            self.bwrap = FakeBackend(pid=600, poll_limit=0, returncode=127)
            outcome = self.complete()
            self.assertTrue(outcome["complete"], "a harness that cannot execute still ends the row")
            self.assertEqual(outcome["exit_code"], 127, "the executable-failure status is preserved")
            self.assertIsNone(outcome["leader_pid"])
            self.assertTrue(outcome["diagnostics"], "the missing identity is reported")

        with self.subTest(aspect="VPS append marker keeps the original trace bytes"):
            self.reset_vps()
            original = b"600 execve(\"/usr/bin/claude\", [\"claude\"], 0x1) = 0\n600 +++ exited with 0 +++\n"
            with open(self.trace, "wb") as handle:
                handle.write(original)
            marker = sandbox.control_path(self.linux, self.run_id, "ctl-marker")
            self.assertFalse(marker.startswith(os.path.realpath(self.area) + os.sep),
                             "the marker target lives under the host control directory, not the area")
            self.assertTrue(marker.startswith(self.roots.control_root + os.sep),
                            "the marker target consumes the patched runtime-roots control root")
            appended = [b"700 openat(AT_FDCWD, \"%s\", O_WRONLY) = -1 EROFS (Read-only file system)\n"
                        % marker.encode("utf-8")]

            def marker_backend(argv, **kwargs):
                self.backend_calls.append(list(argv))
                with open(self.trace, "ab") as handle:
                    handle.write(appended[0])
                return BackendResult(returncode=1, stdout="")

            self.backend_script = marker_backend
            self.backend_calls.clear()
            outcome = sandbox.marker_probe(self.linux, "linux-bwrap", self.run_id, "/usr/bin/python3",
                                           self.trace)
            with open(self.trace, "rb") as handle:
                after = handle.read()
            self.assertTrue(after.startswith(original),
                            "the append probe leaves the original trace bytes intact")
            self.assertEqual(after, original + appended[0])
            self.assertEqual(outcome["marker_seen"], True)
            self.assertEqual(outcome["result"], "marker-seen")
            argv = self.backend_calls[-1]
            self.assertEqual(argv[0], sandbox.BWRAP)
            self.assertIn("-A", argv, "the marker probe is the only append run")
            self.assertFalse([arg for arg in argv if "\n" in arg], "no argv element carries a newline")
            self.assertIn("--seccomp-bpf", argv)
            at = argv.index(sandbox.STRACE)
            self.assertEqual(argv[at + 1:at + 6], ["-f", "-q", "-y", "-s", "4096"],
                             "the marker probe preserves the original trace flags")
            self.assertEqual(argv[argv.index("-o") + 1], self.trace)
            self.assertEqual(argv[argv.index("--") + 1], "/usr/bin/python3")
            self.assertTrue(os.path.isfile(argv[argv.index("--") + 2]),
                            "the multi-line marker source runs from a granted probe file")
            self.assertEqual(self.probe_config(argv)["target"], marker)
            self.assertNotIn([self.linux["control_dir"]] * 2, self._bind_pairs(argv),
                             "no writable bind covers the read-only control directory")
            self.assertFalse([pair for pair in self._bind_pairs(argv)
                              if self.linux["control_dir"] in pair],
                             "the control directory is never writable, for the marker too")

        with self.subTest(aspect="marker absence is informational"):
            self.reset_vps()
            original = b"600 +++ exited with 0 +++\n"
            with open(self.trace, "wb") as handle:
                handle.write(original)
            self.backend_script = lambda argv, **kwargs: BackendResult(returncode=1, stdout="")
            self.backend_calls.clear()
            outcome = sandbox.marker_probe(self.linux, "linux-bwrap", self.run_id, "/usr/bin/python3",
                                           self.trace)
            with open(self.trace, "rb") as handle:
                self.assertEqual(handle.read(), original)
            self.assertEqual(outcome["result"], "marker-missing")
            self.assertFalse(outcome["marker_seen"])
            self.assertTrue(outcome["diagnostics"], "a missing marker is reported as a diagnostic")
            self.assertNotIn("fail", outcome["result"],
                             "a missing marker is never an enforcement verdict")

        with self.subTest(aspect="Mac marker probe uses the ctl message and an injected observer"):
            darwin = self.expand(harness="claude")
            self.backend_script = self.denied_marker
            self.backend_calls.clear()
            seen = []

            def observe(payload):
                seen.append(payload)
                return {"marker_seen": True, "diagnostics": []}

            outcome = sandbox.marker_probe(darwin, "mac-seatbelt", self.run_id, "/usr/bin/python3",
                                           None, observe=observe)
            self.assertEqual(len(seen), 1, "the injected observer is the one drain boundary")
            payload = seen[0]
            self.assertEqual(payload["run_id"], self.run_id)
            self.assertEqual(payload["control"],
                             sandbox.control_path(darwin, self.run_id, "ctl-marker"))
            self.assertTrue(payload["control"].startswith(self.roots.control_root + os.sep),
                            "the Mac marker target consumes the patched control root")
            self.assertIsNone(payload["trace_path"], "the Mac backend writes no trace")
            self.assertEqual(outcome["marker_seen"], True)
            self.assertEqual(outcome["result"], "marker-seen")
            argv = self.backend_calls[-1]
            self.assertEqual(argv[:2], ["/usr/bin/sandbox-exec", "-f"])
            profile = argv[2]
            self.assertTrue(profile.startswith(self.roots.profile_root + os.sep),
                            "the ctl profile is written through the runtime-roots provider")
            with open(profile, encoding="utf-8") as handle:
                text = handle.read()
            self.assertIn(f'(with message "anjir:{self.run_id}:ctl")', text,
                          "control probe profiles carry the ctl message")
            # QA16-G: the control deny carries the ctl message, or Seatbelt logs it without the `anjir:` tag
            # and the recorder predicate drops it.
            self.assertIn(f'(deny file-write* (subpath "{self.roots.control_root}") '
                          f'(with message "anjir:{self.run_id}:ctl"))', text)
            self.assertNotIn(f'(allow file-write* (literal "{payload["control"]}"))', text,
                             "a marker probe is not allowed its own control literal")
            self.assertEqual(stat.S_IMODE(os.stat(profile).st_mode), 0o600)
            self.assertFalse([part for part in argv if os.path.basename(part) in HARNESS_BASENAMES],
                             "the marker probe launches no harness")

        with self.subTest(aspect="Mac marker observation is optional but never a failure"):
            darwin = self.expand(harness="claude")
            self.backend_script = self.denied_marker
            outcome = sandbox.marker_probe(darwin, "mac-seatbelt", self.run_id, "/usr/bin/python3",
                                           None, observe=lambda payload: {"marker_seen": False,
                                                                          "diagnostics": ["no ctl event"]})
            self.assertEqual(outcome["result"], "marker-missing")
            self.assertFalse(outcome["marker_seen"])
            self.assertEqual(outcome["diagnostics"], ["no ctl event"])

        with self.subTest(aspect="marker probe refuses a non-linux trace and an unknown backend"):
            error = refused_error(lambda: sandbox.marker_probe(
                self.expand(harness="claude"), "linux-bwrap", self.run_id, "/usr/bin/python3", self.trace))
            self.assertIsInstance(error, sandbox.AnjirError, repr(error))
            self.assertEqual(error.code, 2)
            error = refused_error(lambda: sandbox.marker_probe(
                self.linux, "mac-seatbelt", self.run_id, "/usr/bin/python3", self.trace))
            self.assertIsInstance(error, sandbox.AnjirError, repr(error))
            error = refused_error(lambda: sandbox.marker_probe(
                self.linux, "vps-nonexistent", self.run_id, "/usr/bin/python3", self.trace))
            self.assertIsInstance(error, sandbox.AnjirError, repr(error))
            self.assertIn("sandbox-unavailable", str(error))

    def test_vps_completion_keeps_the_leader_traced_status(self):
        """F17d (spec §8): "Preserve the command's exit status, not an incidental tracer/helper status."

        The native VPS QA trace `evidence/st-r-2716e1a0b959.txt` ends its command with `+++ exited with 0 +++`
        at line 436 (the leader's own terminal line; line 568 is the separately appended marker probe's, see
        subtest (d)) while detached `env -i`+`setsid` descendants keep bwrap alive; the 10 s bound then signals
        the bwrap group, and the row recorded the group's `-15` instead of the leader's `0`. The leader's own
        terminal line carries the status, so completion returns that, however bwrap ended.
        """
        with self.subTest(aspect="a leader exit 0 survives a descendant that outlives the bound"):
            self.reset_vps()
            self.write_trace("7     execve(\"/usr/bin/claude\", [\"claude\"], 0x1) = 0",
                             "7     +++ exited with 0 +++",
                             "8     execve(\"/bin/sleep\", [\"sleep\", \"30\"], 0x2) = 0")
            self.bwrap = FakeBackend(pid=600, poll_limit=None, returncode=-15)
            outcome = self.complete()
            self.assertTrue(outcome["complete"])
            self.assertEqual(outcome["exit_code"], 0,
                             "the leader's traced status, not the signalled bwrap's -15")
            self.assertEqual(outcome["leader_pid"], 7)
            self.assertEqual(outcome["diagnostics"], [])
            self.assertEqual([(kind, pid, sig) for kind, pid, sig, _ in self.signals],
                             [("group", self.group, signal.SIGTERM),
                              ("group", self.group, signal.SIGKILL)],
                             "the descendant still hits the bound: the group is TERMed then KILLed")

        with self.subTest(aspect="a leader exit 3 survives a descendant that outlives the bound"):
            self.reset_vps()
            self.write_trace("7     execve(\"/usr/bin/claude\", [\"claude\"], 0x1) = 0",
                             "7     +++ exited with 3 +++",
                             "8     execve(\"/bin/sleep\", [\"sleep\", \"30\"], 0x2) = 0")
            self.bwrap = FakeBackend(pid=600, poll_limit=None, returncode=-15)
            outcome = self.complete()
            self.assertTrue(outcome["complete"])
            self.assertEqual(outcome["exit_code"], 3, "the leader's own exit status is preserved")
            self.assertEqual(outcome["leader_pid"], 7)
            self.assertEqual(outcome["diagnostics"], [])

        with self.subTest(aspect="a leader killed by a signal keeps the negative signum"):
            self.reset_vps()
            self.write_trace("7     execve(\"/usr/bin/claude\", [\"claude\"], 0x1) = 0",
                             "7     +++ killed by SIGKILL +++",
                             "8     execve(\"/bin/sleep\", [\"sleep\", \"30\"], 0x2) = 0")
            self.bwrap = FakeBackend(pid=600, poll_limit=None, returncode=-15)
            outcome = self.complete()
            self.assertTrue(outcome["complete"])
            self.assertEqual(outcome["exit_code"], -9,
                             "`+++ killed by SIGKILL +++` is -signum, not the bwrap group's -15")
            self.assertEqual(outcome["leader_pid"], 7)
            self.assertEqual(outcome["diagnostics"], [])
            state = {"leader_pid": 7}
            self.assertEqual(sandbox.trace_leader_event("7     +++ killed by SIGKILL (core dumped) +++",
                                                        state, self.argv), (7, True))
            self.assertEqual(state["status"], -9, "the core-dumped form keeps the same -signum")

        with self.subTest(aspect="the parser on the real VPS trace lines"):
            # Verbatim line 1 (the command's `execve`, namespace pid 7), line 436 (the command's own terminal
            # line) and line 396 (an unrelated child's terminal line, which never counts) of
            # evidence/st-r-2716e1a0b959.txt. Line 568 is *not* the command's: it is the terminal line of the
            # separately appended marker probe, whose `execve` is line 503 and which is also namespace pid 7
            # (subtest below names it).
            execve_line = (
                "7     execve(\"/tmp/px8-q17/repo/.devrun/px8/facts/qa/qa16-enforcement-20261024T133322-c10539"
                "/doubles/pi\", [\"/tmp/px8-q17/repo/.devrun/px8/facts/qa/qa16-enforcement-20261024T133322-c105"
                "39/doubles/pi\", \"/tmp/px8-q17/repo/.devrun/px8/facts/qa/qa16-enforcement-20261024T133322-c10"
                "539/configs/qa16-vps-enforcement-double-7aabcf9c.json\"], 0xffffc2059910 /* 41 vars */) = 0")
            exit_line = "7     +++ exited with 0 +++"
            unrelated_line = "8     +++ exited with 0 +++"
            argv = ["/tmp/px8-q17/repo/.devrun/px8/facts/qa/qa16-enforcement-20261024T133322-c10539/doubles/pi"]
            state = {}
            self.assertEqual(sandbox.trace_leader_event(execve_line, state, argv), (None, False),
                             "the leader's own execve only identifies it")
            self.assertEqual(state.get("leader_pid"), 7)
            self.assertEqual(sandbox.trace_leader_event(unrelated_line, state, argv), (None, False),
                             "another pid's exit is never the command's terminal event")
            self.assertEqual(sandbox.trace_leader_event(exit_line, state, argv), (7, True))
            self.assertEqual(state.get("status"), 0, "the command's own exit status (line 436) is 0")

        with self.subTest(aspect="the marker probe's lines are not the command's"):
            # Verbatim line 503: the separately appended marker probe's `execve`, also namespace pid 7; line 568
            # is that probe's terminal line, so it belongs to the marker probe's own run, not the command's. Both
            # statuses happen to be 0, so the value alone cannot tell them apart; identity is the discriminator.
            marker_execve = (
                '7     execve("/tmp/px8-q17/home/.anjir/venv/bin/python", ["/tmp/px8-q17/home/.anjir/venv/bin/'
                'python", "/tmp/anjir/qa16-pro/r-2716e1a0b959/self-test/marker-probe.py", "{\\"run_id\\": '
                '\\"r-2716e1a0b959\\", \\"target\\": \\"/tmp/anjir-ctl/r-2716e1a0b959:ctl-marker\\"}"], '
                '0xffffcb6c7d60 /* 36 vars */) = 0')
            marker_exit = "7     +++ exited with 0 +++"
            argv = ["/tmp/px8-q17/repo/.devrun/px8/facts/qa/qa16-enforcement-20261024T133322-c10539/doubles/pi"]
            fresh = {}
            self.assertEqual(sandbox.trace_leader_event(marker_execve, fresh, argv), (None, False))
            self.assertIsNone(fresh.get("leader_pid"),
                              "the marker probe's execve (line 503) is a different command, so it identifies no "
                              "leader for the command")
            state = {"leader_pid": 7, "terminal": True, "status": 0}
            self.assertEqual(sandbox.trace_leader_event(marker_execve, state, argv), (None, False))
            self.assertEqual(state["leader_pid"], 7, "the learned command leader is not replaced")
            self.assertEqual(sandbox.trace_leader_event(marker_exit, state, argv), (7, True))
            self.assertEqual(state["status"], 0,
                             "line 568 is the marker probe's own terminal line (line 503's run), not the "
                             "command's; the command's status came from line 436")

    def test_vps_completion_reads_a_late_leader_terminal_line(self):
        """F17d-2 (spec §8): a terminal line that arrives after cancellation started the bound, during the
        escalation, or between the last in-loop read and the backend-exited poll is still the command's own
        status, not bwrap's. The bound is never restarted and the existing branches stay as they are. Command
        status 3 and backend status -15, so the two are never confused.
        """
        with self.subTest(aspect="the terminal line arrives after cancellation started the bound"):
            self.reset_vps(now=1000.0)
            self.write_trace("7     execve(\"/usr/bin/claude\", [\"claude\"], 0x1) = 0")
            self.trace_script = ["7     +++ exited with 3 +++\n"]
            self.bwrap = FakeBackend(pid=600, poll_limit=None, returncode=-15)
            outcome = self.complete(cancelled_at=1000.0)
            self.assertTrue(outcome["complete"])
            self.assertEqual(outcome["exit_code"], 3,
                             "the terminal line seen after cancellation still carries the command's status")
            self.assertEqual(outcome["leader_pid"], 7)
            self.assertEqual(outcome["diagnostics"], [],
                             "the observed terminal line must not be reported as missing")
            term = [(kind, pid, sig, at) for kind, pid, sig, at in self.signals if sig == signal.SIGTERM]
            self.assertEqual([(kind, pid) for kind, pid, _, _ in term], [("group", self.group)])
            self.assertAlmostEqual(term[0][3], 1000.0 + sandbox.COMPLETION_BOUND, places=6,
                                   msg="a terminal line seen after cancellation must not restart the bound")

        with self.subTest(aspect="the terminal line is appended at the moment the group is signalled"):
            self.reset_vps(now=1000.0)
            self.write_trace("7     execve(\"/usr/bin/claude\", [\"claude\"], 0x1) = 0")
            self.bwrap = FakeBackend(pid=600, poll_limit=None, returncode=-15)

            def signal_group(group, sig):
                self.signals.append(("group", group, sig, self.now))
                if sig == signal.SIGTERM:
                    with open(self.trace, "a", encoding="utf-8") as handle:
                        handle.write("7     +++ exited with 3 +++\n")
                if sig == signal.SIGKILL:
                    self.bwrap.exited = True

            with mock.patch.object(sandbox, "_signal_group", signal_group):
                outcome = self.complete(cancelled_at=1000.0)
            self.assertTrue(outcome["complete"])
            self.assertEqual(outcome["exit_code"], 3,
                             "a terminal line written during the escalation is read after bwrap ended")
            self.assertEqual(outcome["leader_pid"], 7)
            self.assertEqual(outcome["diagnostics"], [])
            self.assertEqual([(kind, sig) for kind, _, sig, _ in self.signals],
                             [("group", signal.SIGTERM), ("group", signal.SIGKILL)],
                             "the escalation itself is unchanged: TERM, then KILL")

        with self.subTest(aspect="the terminal line is flushed just before the backend-exited poll"):
            self.reset_vps(now=1000.0)
            self.write_trace("7     execve(\"/usr/bin/claude\", [\"claude\"], 0x1) = 0")
            self.bwrap = FlushingBackend(self.trace, "7     +++ exited with 3 +++\n",
                                         pid=600, poll_limit=0, returncode=-15)
            outcome = self.complete(cancelled_at=1000.0)
            self.assertTrue(outcome["complete"])
            self.assertEqual(outcome["exit_code"], 3,
                             "the final read after bwrap ended consumes the line flushed after the last "
                             "in-loop read")
            self.assertEqual(outcome["leader_pid"], 7)
            self.assertEqual(outcome["diagnostics"], [])
            self.assertEqual(self.signals, [],
                             "a backend that is seen ended needs no escalation, even with a late line")

        with self.subTest(aspect="identity never learned still stays active"):
            self.reset_vps(now=1000.0)
            self.write_trace("701 execve(\"/bin/sh\", [\"sh\"], 0x1) = 0")
            self.bwrap = FakeBackend(pid=600, poll_limit=None, returncode=-15)
            outcome = self.complete(cancelled_at=1000.0)
            self.assertFalse(outcome["complete"], "the final read never invents a leader")
            self.assertIsNone(outcome["exit_code"])
            self.assertIn("identity", " ".join(outcome["diagnostics"]).lower())

        with self.subTest(aspect="a learned identity with no terminal line keeps the raw status"):
            self.reset_vps(now=1000.0)
            self.write_trace("7     execve(\"/usr/bin/claude\", [\"claude\"], 0x1) = 0")
            self.bwrap = FakeBackend(pid=600, poll_limit=None, returncode=-15)
            outcome = self.complete(cancelled_at=1000.0)
            self.assertTrue(outcome["complete"])
            self.assertEqual(outcome["exit_code"], -15, "no terminal line at all keeps the raw-status path")
            self.assertIn("not observed", " ".join(outcome["diagnostics"]),
                          "the missing terminal line keeps its diagnostic")

    def test_vps_completion_drains_the_trace_on_every_backend_ended_path(self):
        """F17d-3 (spec §8): a backend seen ended before any bound runs is the same post-exit step as one that
        ended in the loop or after the escalation, so the remaining complete trace lines are drained before
        identity and status are decided. Without cancellation the old early return skipped that drain and lost
        an already-flushed command status. Command status 3 and backend status -15 or 1, so the two can never be
        confused; the 126/127 executable-failure rule and the no-identity branch are unchanged.
        """
        with self.subTest(aspect="a terminal line flushed after the last in-loop read, identity learned"):
            self.reset_vps()
            self.write_trace("7     execve(\"/usr/bin/claude\", [\"claude\"], 0x1) = 0")
            self.bwrap = FlushingBackend(self.trace, "7     +++ exited with 3 +++\n",
                                         pid=600, poll_limit=0, returncode=-15)
            outcome = self.complete(cancelled_at=None)
            self.assertTrue(outcome["complete"],
                            "an ended backend completes after the drain, not as an identity failure")
            self.assertEqual(outcome["exit_code"], 3,
                             "the command's traced status, not the ended backend's -15")
            self.assertEqual(outcome["leader_pid"], 7)
            self.assertEqual(outcome["diagnostics"], [])
            self.assertEqual(self.signals, [],
                             "a backend that is already ended needs no escalation")
            self.assertEqual(self.sleeps, [],
                             "no extra wait starts for a backend that already ended")

        with self.subTest(aspect="identity and terminal line both flushed in that same window"):
            self.reset_vps()
            self.write_trace()
            self.bwrap = FlushingBackend(
                self.trace,
                "7     execve(\"/usr/bin/claude\", [\"claude\"], 0x1) = 0\n7     +++ exited with 3 +++\n",
                pid=600, poll_limit=0, returncode=-15)
            outcome = self.complete(cancelled_at=None)
            self.assertTrue(outcome["complete"])
            self.assertEqual(outcome["exit_code"], 3,
                             "identity learned in the drain still carries the command's own status")
            self.assertEqual(outcome["leader_pid"], 7)
            self.assertEqual(outcome["diagnostics"], [])
            self.assertEqual(self.signals, [], "the ended backend is never signalled")
            self.assertEqual(self.sleeps, [], "the drain starts no wait")

        with self.subTest(aspect="126/127 with no execve ever keeps the executable-failure rule"):
            self.reset_vps()
            self.write_trace()
            self.bwrap = FakeBackend(pid=600, poll_limit=0, returncode=127)
            outcome = self.complete(cancelled_at=None)
            self.assertTrue(outcome["complete"], "a harness that cannot execute still ends the row")
            self.assertEqual(outcome["exit_code"], 127, "the executable-failure status is preserved")
            self.assertIsNone(outcome["leader_pid"])
            self.assertIn("could not execute", " ".join(outcome["diagnostics"]))
            self.assertEqual(self.signals, [], "an ended backend is not escalated")

        with self.subTest(aspect="an ordinary status with no execve ever stays active"):
            self.reset_vps()
            self.write_trace()
            self.bwrap = FakeBackend(pid=600, poll_limit=0, returncode=1)
            outcome = self.complete(cancelled_at=None)
            self.assertFalse(outcome["complete"],
                             "the drain never turns an untraced backend status into completion")
            self.assertIsNone(outcome["exit_code"])
            self.assertIn("identity", " ".join(outcome["diagnostics"]).lower())

    def test_vps_completion_names_cancellation_only_when_it_happened(self):
        """F17d-4 (spec §8): the missing-terminal fallback describes a cancellation only when one was recorded.

        Since F17d-3 a non-cancelled run with the leader's identity learned, no terminal line and a backend
        that already ended reaches the raw-status fallback. The outcome stays exactly as it was; only the
        diagnostic may not claim a cancellation that never happened.
        """
        with self.subTest(aspect="identity learned, no terminal line, no cancellation"):
            self.reset_vps()
            self.write_trace("7     execve(\"/usr/bin/claude\", [\"claude\"], 0x1) = 0")
            self.bwrap = FakeBackend(pid=600, poll_limit=0, returncode=1)
            outcome = self.complete(cancelled_at=None)
            self.assertTrue(outcome["complete"], "the ended backend still completes")
            self.assertEqual(outcome["exit_code"], 1, "the raw backend status is still reported")
            self.assertEqual(outcome["leader_pid"], 7)
            diagnostic = " ".join(outcome["diagnostics"])
            self.assertIn("not observed", diagnostic, "the missing terminal line is still reported")
            self.assertNotIn("cancellation", diagnostic.lower(),
                             "no cancellation happened, so the diagnostic must not name one")
            self.assertEqual(self.signals, [], "an ended backend is not escalated")

        with self.subTest(aspect="identity learned, no terminal line, cancelled at the bound"):
            self.reset_vps(now=1000.0)
            self.write_trace("7     execve(\"/usr/bin/claude\", [\"claude\"], 0x1) = 0")
            self.bwrap = FakeBackend(pid=600, poll_limit=None, returncode=-15)
            outcome = self.complete(cancelled_at=1000.0)
            self.assertTrue(outcome["complete"])
            self.assertEqual(outcome["exit_code"], -15, "no terminal line keeps the raw-status path")
            self.assertEqual(outcome["leader_pid"], 7)
            self.assertIn("the command's own terminal line was not observed before cancellation; its raw "
                          "status is reported with the cancellation recorded", outcome["diagnostics"],
                          "a recorded cancellation keeps its existing diagnostic")
            self.assertEqual([(kind, sig) for kind, _, sig, _ in self.signals],
                             [("group", signal.SIGTERM), ("group", signal.SIGKILL)],
                             "the cancellation path still escalates at the bound")

    def test_vps_completion_reads_a_trace_replaced_below_its_offset(self):
        """F17g (spec §7/§8): the self-test's trace and the run's trace must never be the same file, and a
        completion read whose offset lies past the start of the run's own (truncated) trace still finds the
        leader's `execve`.

        On the VPS the self-test probe used to write `<area>/st.txt` (strace without `-A`), and the run's own
        backend argv truncated that same path. A first completion read taken before the run's strace opened the
        file consumed the self-test trace, so its byte offset pointed past the start of the run's content and
        the leader's `execve` was never seen: the native QA run `r-61851d21bdf6` failed with "trace identity
        failed" although its trace on disk was complete (evidence/vps-parallel-36ae378*.{err,md,txt}).
        """
        self_test_like = "".join(
            f"7     openat(AT_FDCWD, \"/tmp/anjir/p/r/self-test/probe-{index}.py\", O_RDONLY) = 3\n"
            for index in range(40))
        self.assertGreater(len(self_test_like), 2000, "the stale content must be longer than the run trace")
        run_trace = ("7     execve(\"/usr/bin/claude\", [\"claude\"], 0x1) = 0\n"
                     "7     +++ exited with 0 +++\n")
        with self.subTest(aspect="a truncated-and-rewritten trace still proves the leader and its status"):
            self.reset_vps()
            self.write_trace(self_test_like)
            # The run's own strace opens the trace without -A, truncating it; the completion's next read must
            # not seek past the new content's start.
            self.bwrap = FakeBackend(pid=600, poll_limit=1, returncode=0)
            original_sleep = self.sleep
            truncated = []

            def truncating_sleep(seconds):
                original_sleep(seconds)
                if not truncated:
                    truncated.append(True)
                    with open(self.trace, "w", encoding="utf-8") as handle:
                        handle.write(run_trace)
            self._patch(mock.patch.object(sandbox, "_sleep", truncating_sleep))
            outcome = self.complete(cancelled_at=None)
            self.assertTrue(truncated, "the run's strace truncation must happen after the first read")
            self.assertTrue(outcome["complete"],
                            "a trace truncated below the read offset must not hide the leader: "
                            f"{outcome['diagnostics']}")
            self.assertEqual(outcome["leader_pid"], 7)
            self.assertEqual(outcome["exit_code"], 0,
                             "the leader's own traced status, not the stale self-test content's absence")
            self.assertEqual(outcome["diagnostics"], [])

        with self.subTest(aspect="a replaced trace file restarts the read from 0"):
            self.reset_vps()
            self.write_trace(self_test_like)
            self.bwrap = FakeBackend(pid=600, poll_limit=1, returncode=0)
            replaced = []

            def replacing_sleep(seconds):
                original_sleep(seconds)
                if not replaced:
                    replaced.append(True)
                    tmp = self.trace + ".new"
                    with open(tmp, "w", encoding="utf-8") as handle:
                        handle.write(run_trace)
                    os.replace(tmp, self.trace)
            self._patch(mock.patch.object(sandbox, "_sleep", replacing_sleep))
            outcome = self.complete(cancelled_at=None)
            self.assertTrue(outcome["complete"], outcome["diagnostics"])
            self.assertEqual((outcome["leader_pid"], outcome["exit_code"]), (7, 0))

    def replace_trace(self, text):
        """Write a new file (a new inode) at the trace path: the run's own strace opening its `-o` target."""
        tmp = self.trace + ".new"
        with open(tmp, "w", encoding="utf-8") as handle:
            handle.write(text)
        os.replace(tmp, self.trace)

    def replace_on_sleep(self, text):
        """Replace the trace after the next completion sleep, i.e. between two in-loop reads."""
        original_sleep = self.sleep
        replaced = []

        def replacing_sleep(seconds):
            original_sleep(seconds)
            if not replaced:
                replaced.append(True)
                self.replace_trace(text)
        self._patch(mock.patch.object(sandbox, "_sleep", replacing_sleep))
        return replaced

    def test_vps_completion_recovers_a_replaced_trace_generation(self):
        """F17h (spec §7/§8): a replacement trace generation is read from 0 with fresh identity state.

        Both properties F17g added are tested so that independently removing either one fails here: the inode
        half of `_trace_tail`'s replacement predicate, and each replacement-triggered `state = {}` reset in
        `complete_vps`. The old generation teaches leader 7 with status 0, so a leaked identity or status can
        only report 7/0 and never the replacement's 9/23; the first aspect's new file is at least as long as
        the consumed offset, so a size check alone cannot reveal the replacement; the last aspect replaces the
        file after the completion's final in-loop read, so recovery runs in the final drain as well as in the
        loop. The same-inode shrink case stays in the test above.
        """
        old_generation = ("7     execve(\"/usr/bin/claude\", [\"claude\"], 0x1) = 0\n"
                          "7     +++ exited with 0 +++\n")
        new_generation = ("9     execve(\"/usr/bin/claude\", [\"claude\"], 0x1) = 0\n"
                          "9     +++ exited with 23 +++\n")
        old_padding = "".join(
            f"7     openat(AT_FDCWD, \"/tmp/anjir/p/r/pad-{index}.txt\", O_RDONLY) = 3\n"
            for index in range(30))
        new_padding = "".join(
            f"9     openat(AT_FDCWD, \"/tmp/anjir/p/r/new-{index}.txt\", O_RDONLY) = 3\n"
            for index in range(40))
        with self.subTest(aspect="a longer replacement inode is read from 0, not from the old offset"):
            self.reset_vps()
            self.write_trace(old_generation + old_padding)
            consumed = os.path.getsize(self.trace)
            replacement = new_generation + new_padding
            self.assertGreaterEqual(len(replacement), consumed,
                                    "the new file is at least as long as the consumed offset, so only the "
                                    "inode can reveal the replacement")
            self.bwrap = FakeBackend(pid=600, poll_limit=1, returncode=0)
            replaced = self.replace_on_sleep(replacement)
            outcome = self.complete(cancelled_at=None)
            self.assertTrue(replaced, "the replacement must land after the old trace was consumed")
            self.assertTrue(outcome["complete"], outcome["diagnostics"])
            self.assertEqual((outcome["leader_pid"], outcome["exit_code"]), (9, 23),
                             "the replacement generation's leader and its own status, not the old 7/0")
            self.assertEqual(outcome["diagnostics"], [])

        with self.subTest(aspect="a longer replacement inode first seen in the final drain is read from 0"):
            self.reset_vps()
            self.write_trace(old_generation + old_padding)
            consumed = os.path.getsize(self.trace)
            replacement = new_generation + new_padding
            self.assertGreaterEqual(len(replacement), consumed,
                                    "the drain's new file is also at least as long as the consumed offset")
            self.bwrap = ReplacingBackend(self.trace, replacement, pid=600, poll_limit=0, returncode=0)
            outcome = self.complete(cancelled_at=None)
            self.assertTrue(self.bwrap.replaced,
                            "the replacement must land after the completion's last in-loop read")
            self.assertTrue(outcome["complete"], outcome["diagnostics"])
            self.assertEqual((outcome["leader_pid"], outcome["exit_code"]), (9, 23),
                             "the final drain's inode check restarts the read, so the leader's execve after "
                             "the old offset is not skipped")
            self.assertEqual(outcome["diagnostics"], [])

        with self.subTest(aspect="the old generation's leader and status never carry into the new one"):
            self.reset_vps()
            self.write_trace(old_generation)
            self.bwrap = FakeBackend(pid=600, poll_limit=1, returncode=0)
            replaced = self.replace_on_sleep(new_generation + new_padding)
            outcome = self.complete(cancelled_at=None)
            self.assertTrue(replaced)
            self.assertTrue(outcome["complete"], outcome["diagnostics"])
            self.assertEqual((outcome["leader_pid"], outcome["exit_code"]), (9, 23),
                             "fresh identity state: the replacement teaches leader 9 and status 23, and no "
                             "terminal line of pid 7 counts for it")
            self.assertEqual(outcome["diagnostics"], [],
                             "a recovered generation needs no missing-terminal diagnostic")

        with self.subTest(aspect="a replacement first seen in the final drain restarts with fresh state"):
            self.reset_vps()
            self.write_trace(old_generation)
            self.bwrap = ReplacingBackend(self.trace, new_generation + new_padding,
                                         pid=600, poll_limit=0, returncode=0)
            outcome = self.complete(cancelled_at=None)
            self.assertTrue(self.bwrap.replaced,
                            "the replacement must land after the completion's last in-loop read")
            self.assertEqual(self.sleeps, [], "a backend that ended needs no wait")
            self.assertEqual(self.signals, [], "an ended backend is never escalated")
            self.assertTrue(outcome["complete"], outcome["diagnostics"])
            self.assertEqual((outcome["leader_pid"], outcome["exit_code"]), (9, 23),
                             "the final drain applies the same fresh identity state as the loop")
            self.assertEqual(outcome["diagnostics"], [])

    def test_vps_self_test_trace_is_separate_from_the_run_trace(self):
        """F17g (spec §7/§8): on the VPS the self-test's strace `-o` target and the run's are different files.

        The run's own backend argv opens `<area>/st.txt` without `-A`, truncating it; the self-test probe used
        to write that same path, so a completion read could consume the self-test trace and then seek past the
        run's leader `execve`. The self-test now writes `<area>/self-test/st.txt` (its own granted directory),
        and the run's trace stays `<area>/st.txt`, written only by the run's strace and appended only by the
        marker probe.
        """
        self.backend_script = self.passing_probe
        self.backend_calls.clear()
        outcome = sandbox.self_test(self.linux, "linux-bwrap", self.run_id, "/usr/bin/python3")
        self.assertEqual(outcome["result"], "pass", outcome["detail"]["reason"])
        self_test_argv = self.backend_calls[-1]
        run_argv, profile = seat_runner._backend_argv(
            self.linux, "linux-bwrap", self.run_id, ["claude", "-p", "hi"], "a" * 40,
            list(sandbox.TRACE_SYSCALLS))
        self.assertIsNone(profile, "the VPS backend writes no Seatbelt profile")
        area = os.path.realpath(self.area)
        self.assertEqual(run_argv[run_argv.index("-o") + 1], os.path.join(area, "st.txt"),
                         "the run's trace is <area>/st.txt, written only by the run's own strace")
        self.assertNotIn("-A", run_argv, "the run's trace never appends")
        self.assertEqual(self_test_argv[self_test_argv.index("-o") + 1],
                         os.path.join(area, "self-test", "st.txt"),
                         "the self-test writes its own trace inside the run's granted self-test dir")
        self.assertNotEqual(self_test_argv[self_test_argv.index("-o") + 1],
                            run_argv[run_argv.index("-o") + 1],
                            "the self-test never writes the run's trace")
        marker_argv = sandbox.vps_argv(self.linux, ["/usr/bin/python3", "probe"],
                                      os.path.join(area, "st.txt"), list(sandbox.TRACE_SYSCALLS),
                                      append=True)
        self.assertIn("-A", marker_argv, "only the marker probe appends to the run's trace")

    def reset_vps(self, now=1000.0):
        self.signals.clear()
        self.sleeps.clear()
        self.now = now
        self.emitted.clear()
        self.namespace_alive = False
        self.trace_script = []
        self.environment = {"syscalls": list(sandbox.TRACE_SYSCALLS), "options": dict(FULL_OPTIONS)}


# The fixture git never reads the operator's global ignore/config (as in test_pm_launcher's GIT_ENV).
GIT_ENV = {
    "GIT_CONFIG_GLOBAL": os.devnull,
    "GIT_CONFIG_SYSTEM": os.devnull,
    "GIT_CONFIG_NOSYSTEM": "1",
    "GIT_AUTHOR_NAME": "t",
    "GIT_AUTHOR_EMAIL": "t@t",
    "GIT_COMMITTER_NAME": "t",
    "GIT_COMMITTER_EMAIL": "t@t",
}


class SandboxExecTest(SandboxTest):
    """R5/AC1, AC7-AC9: the compiled Mac profiles under a real `sandbox-exec` (Mac host only).

    `setUp` probes a real nested `sandbox-exec` and skips with the probe's reason when it is unavailable: a
    seat's nested backend gets rc 71 (`sandbox_apply: Operation not permitted`), and `ANJIR_SEAT_RUN` cannot
    be trusted because the gate runs `env -i` (`scripts/gate.sh:124`). Fixture files and repositories are
    created outside the sandbox; only the measured commands run under it. `run_sandboxed` fails on rc 71
    rather than reading it as a denial, so no `rc != 0` arm passes on the seat's backend error.
    """

    def setUp(self):
        if sys.platform != "darwin":
            self.skipTest("MP1: the real sandbox-exec runs of the compiled profiles are Mac-only "
                          "(AC1 Mac arm, AC7-AC9)")
        super().setUp()
        probe = os.path.join(self.tmp.name, "probe.sb")
        with open(probe, "w", encoding="utf-8") as handle:
            handle.write("(version 1)\n(allow default)\n")
        proc = subprocess.run([sandbox.SANDBOX_EXEC, "-f", probe, "--", "/usr/bin/true"],
                              capture_output=True, text=True, stdin=subprocess.DEVNULL)
        if proc.returncode != 0:
            self.skipTest("MP1: nested sandbox-exec is unavailable in this seat "
                          f"(rc {proc.returncode}: {(proc.stderr or '').strip()})")
        # The seat cannot write /private/tmp, so the fixture moves there only after the probe proves it may.
        root = tempfile.mkdtemp(dir="/private/tmp")

        def remove_root():
            for base, dirs, files in os.walk(root, topdown=False):
                for name in files:
                    os.unlink(os.path.join(base, name))
                for name in dirs:
                    os.rmdir(os.path.join(base, name))
            os.rmdir(root)

        self.addCleanup(remove_root)
        self.home = os.path.join(root, "home")
        self.cwd = os.path.join(root, "proj")
        self.area = os.path.join(root, "area", "p", "r")
        self.worktrees = os.path.join(root, "worktrees")
        self.roots = sandbox.RuntimeRoots(
            area_root=os.path.join(root, "anjir"),
            control_root=os.path.join(root, "anjir-ctl"),
            profile_root=os.path.join(root, "anjir"))
        for path in (self.home, self.cwd, self.worktrees, os.path.dirname(self.area),
                     self.roots.control_root, os.path.join(self.home, ".anjir"),
                     os.path.join(self.cwd, ".git")):
            os.makedirs(path, exist_ok=True)

    def profile_for(self, expanded, run_id, pm=False):
        control = sandbox.control_path(expanded, run_id)
        text = sandbox.mac_profile(expanded, run_id, control, pm=pm)
        return sandbox.write_profile(expanded, "a" * 40, run_id, text)

    def run_sandboxed(self, profile, command, env=None):
        proc = subprocess.run([sandbox.SANDBOX_EXEC, "-f", profile, "--", *command],
                              capture_output=True, text=True, stdin=subprocess.DEVNULL, env=env)
        self.assertNotEqual(proc.returncode, 71,
                            f"the real sandbox-exec is unavailable here, not a denial: {proc.stderr}")
        return proc

    def write(self, profile, path):
        return self.run_sandboxed(profile, ["/usr/bin/touch", path])

    def git(self, env, *argv):
        proc = subprocess.run(["git", *argv], env=env, capture_output=True, text=True,
                              stdin=subprocess.DEVNULL)
        self.assertEqual(proc.returncode, 0, proc.stderr)

    def assert_git(self, env, profile, *argv):
        proc = self.run_sandboxed(profile, ["git", "-c", "user.name=t", "-c", "user.email=t@t", *argv],
                                  env=env)
        self.assertEqual(proc.returncode, 0, f"git {' '.join(argv)}: {proc.stderr}")

    @staticmethod
    def touch(path):
        with open(path, "w", encoding="utf-8") as handle:
            handle.write("x")

    def test_seat_writes_stay_denied(self):
        """AC1 (Mac arm): a seat profile still allows cwd writes and denies `.git` and the anjir home."""
        run_id = "r-" + "1" * 12
        profile = self.profile_for(self.expand(harness="claude"), run_id)
        self.assertEqual(self.write(profile, os.path.join(self.cwd, "f")).returncode, 0)
        self.assertNotEqual(self.write(profile, os.path.join(self.cwd, ".git", "keep")).returncode, 0,
                            "a seat still cannot write the main repository's .git")
        self.assertNotEqual(self.write(profile, os.path.join(self.home, ".anjir", "keep")).returncode, 0,
                            "a seat still cannot write the anjir home")

    def test_pm_anjir_home_write_allowed(self):
        """AC7/AC3: a PM profile writes its anjir home (spike rc 1 → 0) and still denies the control root."""
        run_id = "r-" + "2" * 12
        profile = self.profile_for(self.expand(pm=True), run_id, pm=True)
        self.assertEqual(self.write(profile, os.path.join(self.home, ".anjir", "state.db")).returncode, 0,
                         "AC7: the PM profile writes <home>/.anjir/state.db")
        self.assertNotEqual(self.write(profile, os.path.join(self.roots.control_root, "x")).returncode, 0,
                            "AC3: a PM profile never writes the control directory")

    def test_pm_git_in_linked_worktree(self):
        """AC8/R5: a PM profile commits in a linked worktree and in the main repository (the clone arm).

        Covers the `pm-worktrees` grant (a write inside {worktrees} under the `cwd=self.cwd` profile) and
        the `pm-main-repo` grant (worktree commits under a `cwd=wt` profile write `<repo>/.git/worktrees`).
        """
        run_id = "r-" + "3" * 12
        env = {**os.environ, **GIT_ENV}
        self.git(env, "init", "-q", self.cwd)
        self.touch(os.path.join(self.cwd, "root.txt"))
        self.git(env, "-C", self.cwd, "add", "-A")
        self.git(env, "-C", self.cwd, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q",
                 "-m", "root")
        wt = os.path.join(self.worktrees, "wt")
        self.git(env, "-C", self.cwd, "worktree", "add", "-q", wt, "-b", "mp1wt")
        expanded = self.expand(pm=True, cwd=self.cwd, main_repo=self.cwd)
        profile = self.profile_for(expanded, run_id, pm=True)
        self.assertEqual(self.write(profile, os.path.join(self.cwd, "plain")).returncode, 0,
                         "the plain repository write stays rc 0")
        self.touch(os.path.join(wt, "w.txt"))
        self.assert_git(env, profile, "-C", wt, "add", "-A")
        self.assert_git(env, profile, "-C", wt, "commit", "-q", "-m", "mp1")
        self.touch(os.path.join(self.cwd, "clone.txt"))
        self.assert_git(env, profile, "-C", self.cwd, "add", "-A")
        self.assert_git(env, profile, "-C", self.cwd, "commit", "-q", "-m", "mp1")
        written = self.write(profile, os.path.join(wt, "sandboxed"))
        self.assertEqual(written.returncode, 0,
                         "the pm-worktrees grant lets the cwd=self.cwd profile write {worktrees}/wt: "
                         f"rc {written.returncode}: {written.stderr}")
        second = self.profile_for(self.expand(pm=True, cwd=wt, main_repo=self.cwd), "r-" + "9" * 12, pm=True)
        self.touch(os.path.join(wt, "second.txt"))
        self.assert_git(env, second, "-C", wt, "add", "-A")
        self.assert_git(env, second, "-C", wt, "commit", "-q", "-m", "mp1")

    def test_pm_temp_files_allowed(self):
        """AC9/AC4: the PM temp patterns accept lowercase hex, decimals and zsh files, not non-hex names."""
        run_id = "r-" + "4" * 12
        profile = self.profile_for(self.expand(pm=True), run_id, pm=True)
        tmp = os.path.dirname(self.roots.area_root)
        for name in ("claude-cc07-cwd", "claude-123-cwd", "zsh4sPj"):
            with self.subTest(name=name):
                self.assertEqual(self.write(profile, os.path.join(tmp, name)).returncode, 0,
                                 f"AC9: the PM profile writes {{tmp}}/{name}")
        self.assertNotEqual(self.write(profile, os.path.join(tmp, "claude-ZZ-cwd")).returncode, 0,
                            "AC4: a non-hex name does not match the claude pid star")
