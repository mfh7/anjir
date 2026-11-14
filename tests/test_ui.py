"""R3 Task 4: static /ui routes of `anjir serve` (spec R6, AC7)."""
import contextlib, http.client, io, json, os, re, shutil, sys, tempfile, threading, unittest, webbrowser
from unittest import mock

from support import Base
import anjir  # after support: the suite's import seam inserts the repository root

# R3.1 Task 5 (spec R5, m5): the delivered CSP as a literal, written out here so the test cannot agree with
# the production constant by construction.
CSP_LITERAL = ("default-src 'none'; script-src 'self'; connect-src 'self'; style-src 'self' 'unsafe-inline'; "
               "font-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
FONT_NAMES = ("ibm-plex-sans-latin-400-normal-AbC1.woff2", "ibm-plex-sans-latin-500-normal-AbC1.woff2",
              "ibm-plex-sans-latin-600-normal-AbC1.woff2", "ibm-plex-mono-latin-400-normal-AbC1.woff2",
              "ibm-plex-mono-latin-500-normal-AbC1.woff2")


class TestUiStatic(Base):
    def setUp(self):
        super().setUp()
        from anjirlib.api import http as api_http
        self.api = api_http
        self.static = tempfile.mkdtemp(dir=self.tmp.name)
        os.makedirs(os.path.join(self.static, "assets"))
        self.files = {"index.html": b"<!doctype html><h1>fixture</h1>\n",
                      "assets/index-AbC_1-x.js": b"console.log(1)\n",
                      "assets/index-AbC_1-x.css": b"body{color:red}\n"}
        # R3.1 Task 5 (R5, AC6): the five font faces are token-free static routes too.
        self.fonts = {f"assets/{name}": f"wOF2-{name}\n".encode() for name in FONT_NAMES}
        self.files.update(self.fonts)
        # R3.1 Task 5 (R5 "full match"): real files whose names merely *prefix*-match the asset pattern. They must
        # still be 404, so `ASSET_RE.match` (a prefix match) cannot pass for `ASSET_RE.fullmatch`.
        self.prefix_files = {"assets/index-AbC_1-x.js.map": b"{\n",
                             "assets/index-AbC_1-x.css.map": b"{\n",
                             "assets/ibm-plex-sans-latin-400-normal-AbC1.woff2.map": b"{\n"}
        self.files.update(self.prefix_files)
        for name, data in self.files.items():
            with open(os.path.join(self.static, name), "wb") as f:
                f.write(data)
        self.outside = os.path.join(tempfile.mkdtemp(dir=self.tmp.name), "secret.js")
        with open(self.outside, "wb") as f:
            f.write(b"SECRET")
        os.symlink(self.outside, os.path.join(self.static, "assets", "out.js"))
        os.symlink(self.outside, os.path.join(self.static, "assets", "out.woff2"))
        patch = mock.patch.object(api_http, "UI_STATIC", self.static)
        patch.start()
        self.addCleanup(patch.stop)
        self.srv = api_http.make_server("127.0.0.1", 0)
        threading.Thread(target=self.srv.serve_forever, daemon=True).start()
        self.port = self.srv.server_address[1]
        self.token = api_http.read_token()

    def tearDown(self):
        self.srv.shutdown()
        self.srv.server_close()
        super().tearDown()

    def raw(self, path, method="GET", host=None, headers=None):
        c = http.client.HTTPConnection("127.0.0.1", self.port, timeout=10)
        try:
            c.putrequest(method, path, skip_host=True, skip_accept_encoding=True)
            c.putheader("Host", f"127.0.0.1:{self.port}" if host is None else host)
            for k, v in (headers or {}).items():
                c.putheader(k, v)
            if method == "POST":
                c.putheader("Content-Length", "0")
            c.endheaders()
            r = c.getresponse()
            return r.status, r.read(), r.getheaders()
        finally:
            c.close()

    def check_ok(self, path, data, ctype):
        code, body, hdrs = self.raw(path)
        h = {k.lower(): v for k, v in hdrs}
        self.assertEqual(code, 200)
        self.assertEqual(body, data)
        self.assertEqual(h["content-type"], ctype)
        self.assertEqual(h["content-length"], str(len(data)))
        self.assertEqual(h["cache-control"], "no-store")
        self.assertEqual(h["x-content-type-options"], "nosniff")
        self.assertEqual(h["referrer-policy"], "no-referrer")
        self.assertEqual(h["content-security-policy"], self.api.UI_CSP)
        self.assertIn("frame-ancestors 'none'", h["content-security-policy"])
        self.assertNotIn(self.token.encode(), body)
        self.assertNotIn(self.token, repr(hdrs))

    def test_ok_without_token(self):
        self.check_ok("/ui", self.files["index.html"], "text/html; charset=utf-8")
        self.check_ok("/ui/assets/index-AbC_1-x.js", self.files["assets/index-AbC_1-x.js"],
                      "text/javascript; charset=utf-8")
        self.check_ok("/ui/assets/index-AbC_1-x.css", self.files["assets/index-AbC_1-x.css"],
                      "text/css; charset=utf-8")
        for name in FONT_NAMES:
            self.check_ok(f"/ui/assets/{name}", self.fonts[f"assets/{name}"], "font/woff2")

    def test_r31_font_routes_and_csp(self):
        """AC6: the font bytes, the `font/woff2` type and the literal CSP, independent of the production constant."""
        self.assertEqual(CSP_LITERAL, "default-src 'none'; script-src 'self'; connect-src 'self'; "
                         "style-src 'self' 'unsafe-inline'; font-src 'self'; base-uri 'none'; "
                         "form-action 'none'; frame-ancestors 'none'")
        for path in ("/ui", "/ui/assets/index-AbC_1-x.js", "/ui/assets/index-AbC_1-x.css",
                     "/ui/assets/ibm-plex-sans-latin-400-normal-AbC1.woff2"):
            code, body, hdrs = self.raw(path)
            h = {k.lower(): v for k, v in hdrs}
            self.assertEqual(code, 200, path)
            self.assertEqual(h["content-security-policy"], CSP_LITERAL, path)
            self.assertNotIn("data:", h["content-security-policy"], path)  # no inline or remote font source
            self.assertNotIn("http:", h["content-security-policy"], path)
            self.assertNotIn("https:", h["content-security-policy"], path)
            self.assertIn("font-src 'self'", h["content-security-policy"], path)
            self.assertEqual(h["x-content-type-options"], "nosniff", path)
        for name in FONT_NAMES:
            code, body, hdrs = self.raw(f"/ui/assets/{name}")
            self.assertEqual((code, body), (200, self.fonts[f"assets/{name}"]), name)
            self.assertEqual(dict((k.lower(), v) for k, v in hdrs)["content-type"], "font/woff2", name)

    def test_foreign_host_403(self):
        for p in ("/ui", "/ui/assets/index-AbC_1-x.js", "/ui/assets/index-AbC_1-x.css",
                  "/ui/assets/ibm-plex-sans-latin-400-normal-AbC1.woff2"):
            for host in ("evil.example", "evil.example:80", ""):
                self.assertEqual(self.raw(p, host=host)[0], 403, (p, host))

    def test_404_paths(self):
        paths = ["/ui/", "/ui/index.html", "/ui/app.js", "/ui/x", "/ui/assets/", "/ui/assets/x.map",
                 "/ui/assets/.hidden.js", "/ui/assets/../index.html", "/ui/assets/..%2findex.html",
                 "/ui/assets/%2e%2e/x.js", "/ui/assets/a/b.js", "/ui/../v1/health", "/ui/assets/missing-1.js",
                 "/ui/assets/index-AbC_1-x.js%00", "/ui/assets/index%2dAbC_1-x.js", "/ui/assets/index-AbC_1-x.JS",
                 "/ui/assets/index-AbC_1-x.js.map", "/ui/assets/index-AbC_1-x.css.map",
                 "/ui/assets/ibm-plex-sans-latin-400-normal-AbC1.woff2.map",
                 "/ui/assets/index-AbC_1-x.js\\", "/ui//assets/index-AbC_1-x.js", "/ui/assets/out.js",
                 "/ui/assets/out.woff2", "/ui/assets/ibm-plex-sans-latin-400-normal-AbC1.woff",
                 "/ui/assets/ibm-plex-sans-latin-400-normal-AbC1.WOFF2",
                 "/ui/assets/ibm-plex-sans-latin-700-normal-AbC1.woff2",
                 "/ui/assets/fonts/ibm-plex-sans-latin-400-normal-AbC1.woff2",
                 "/ui/assets/..%2fibm-plex-sans-latin-400-normal-AbC1.woff2"]
        for p in paths:
            code, body, _ = self.raw(p)
            self.assertEqual(code, 404, p)
            self.assertNotIn(self.static.encode(), body, p)
            self.assertNotIn(self.outside.encode(), body, p)
            self.assertNotIn(self.token.encode(), body, p)
            self.assertNotIn(b"SECRET", body, p)
            self.assertIn(b'"error"', body)

    def test_symlink_outside_404(self):
        code, body, _ = self.raw("/ui/assets/out.js")
        self.assertEqual((code, b"SECRET" in body), (404, False))

    def test_index_symlink_outside_404(self):
        idx = os.path.join(self.static, "index.html")
        os.remove(idx)
        os.symlink(self.outside, idx)
        self.assertEqual(self.raw("/ui")[0], 404)

    def test_file_vanishes_is_404(self):
        os.remove(os.path.join(self.static, "assets", "index-AbC_1-x.js"))
        self.assertEqual(self.raw("/ui/assets/index-AbC_1-x.js")[0], 404)

    def test_directory_named_like_asset_is_404(self):
        os.mkdir(os.path.join(self.static, "assets", "dir.js"))
        self.assertEqual(self.raw("/ui/assets/dir.js")[0], 404)

    def test_post_405(self):
        for p in ("/ui", "/ui/assets/index-AbC_1-x.js", "/ui/", "/ui/nothing",
                  "/ui/assets/ibm-plex-sans-latin-400-normal-AbC1.woff2"):
            code, body, _ = self.raw(p, method="POST")
            self.assertEqual(code, 405, p)
            self.assertNotIn(self.static.encode(), body)

    def test_other_paths_keep_token_check(self):
        self.assertEqual(self.raw("/uix")[0], 401)
        self.assertEqual(self.raw("/v1/health")[0], 401)
        self.assertEqual(self.raw("/v1/health", headers={"Authorization": f"Bearer {self.token}"})[0], 200)

    def test_static_read_at_request_time(self):
        other = tempfile.mkdtemp(dir=self.tmp.name)
        with open(os.path.join(other, "index.html"), "wb") as f:
            f.write(b"other")
        with mock.patch.object(self.api, "UI_STATIC", other):
            self.assertEqual(self.raw("/ui")[1], b"other")
        self.assertEqual(self.raw("/ui")[1], self.files["index.html"])


class TestUiCommittedBuild(Base):
    def setUp(self):
        super().setUp()
        from anjirlib.api import http as api_http
        self.api = api_http
        self.srv = api_http.make_server("127.0.0.1", 0)
        threading.Thread(target=self.srv.serve_forever, daemon=True).start()
        self.port = self.srv.server_address[1]
        self.token = api_http.read_token()

    def tearDown(self):
        self.srv.shutdown()
        self.srv.server_close()
        super().tearDown()

    def get(self, path):
        c = http.client.HTTPConnection("127.0.0.1", self.port, timeout=10)
        try:
            c.request("GET", path)
            r = c.getresponse()
            return r.status, r.read(), dict(r.getheaders())
        finally:
            c.close()

    def load_ui_checks(self):
        root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
        sys.path.insert(0, os.path.join(root, "scripts"))
        try:
            import ui_checks
        finally:
            sys.path.pop(0)
        return root, ui_checks

    def test_committed_index_and_references(self):
        with open(os.path.join(self.api.UI_STATIC, "index.html"), "rb") as f:
            committed = f.read()
        code, body, hdrs = self.get("/ui")
        self.assertEqual((code, body), (200, committed))
        self.assertNotIn(self.token.encode(), body)
        self.assertNotIn(self.token, repr(hdrs))
        refs = re.findall(rb'/ui/assets/[^"\'\s>)]+', committed)
        self.assertTrue(refs, "the committed page references no /ui/assets/ file")
        root, ui_checks = self.load_ui_checks()
        self.assertEqual(ui_checks.check_html(root), [])
        self.assertEqual(ui_checks.check_static_set(root), [])
        self.assertEqual(ui_checks.check_css_urls(root), [])
        self.assertEqual(ui_checks.check_vite_config(root), [])
        self.assertEqual(ui_checks.run_all(root), [])
        for ref in refs:
            self.assertEqual(self.get(ref.decode())[0], 200, ref)
        # review 1 m6: the committed faces are reached only from the built CSS, so fetch each of those too.
        assets = os.path.join(self.api.UI_STATIC, "assets")
        fonts = set()
        for ref in refs:
            if not ref.endswith(b".css"):
                continue
            with open(os.path.join(assets, ref.decode().rsplit("/", 1)[-1]), "rb") as f:
                css = f.read()
            fonts.update(t for t in re.findall(rb"url\(\s*['\"]?(/ui/assets/[^)'\"\s]+)", css)
                         if t.endswith(b".woff2"))
        self.assertTrue(fonts, "the committed CSS references no /ui/assets/ woff2 face")
        for ref in sorted(fonts):
            code, body, hdrs = self.get(ref.decode())
            h = {k.lower(): v for k, v in hdrs.items()}
            with open(os.path.join(assets, ref.decode().rsplit("/", 1)[-1]), "rb") as f:
                committed_font = f.read()
            self.assertEqual(code, 200, ref)
            self.assertEqual(h["content-type"], "font/woff2", ref)
            self.assertEqual(body, committed_font, ref)
            self.assertEqual(h["content-security-policy"], CSP_LITERAL, ref)

    def test_r31_guard_and_server_share_the_asset_pattern(self):
        """review 1 m7: one asset shape, so the guard never accepts what the server would 404."""
        _, ui_checks = self.load_ui_checks()
        self.assertEqual(ui_checks.ASSET_RE.pattern, self.api.ASSET_RE.pattern)


class TestSendHardening(Base):
    """Review 1 findings 6 and 8."""

    def test_unauthenticated_404_has_nosniff_and_dead_client_is_quiet(self):
        from anjirlib.api import http as api_http
        h = api_http.Handler.__new__(api_http.Handler)
        sent = []
        h.send_response = lambda code: sent.append(code)
        h.send_header = lambda k, v: sent.append((k, v))
        h.end_headers = lambda: None
        h.wfile = mock.Mock()
        h.wfile.write.side_effect = BrokenPipeError
        h._send(404, {"error": "x"})  # must not raise
        self.assertIn(("X-Content-Type-Options", "nosniff"), sent)


class TestUiCommand(Base):
    """R3 Task 5 (R7, AC8): `anjir ui` prints the link and writes nothing."""

    def setUp(self):
        super().setUp()
        from anjirlib.api import http as api_http
        self.api = api_http
        self.dir = os.path.dirname(self.api.token_path())

    def make_token(self):
        return self.api.read_token(create=True)

    def snapshot(self):
        """The home's directory listing plus the token file's bytes and mode, or None when absent."""
        token = self.api.token_path()
        try:
            with open(token, "rb") as f:
                token_state = (f.read(), os.stat(token).st_mode & 0o777)
        except FileNotFoundError:
            token_state = None
        return sorted(os.listdir(self.dir)), token_state

    def run_main(self, *argv):
        out, err = io.StringIO(), io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            rc = anjir.main(list(argv))
        return rc, out.getvalue(), err.getvalue()

    def assert_untouched(self, before):
        self.assertEqual(self.snapshot(), before, "`anjir ui` wrote to the anjir home")

    def hold_lock(self):
        """A held lock makes `server_state()` report `running` without starting a server."""
        lock = self.api.acquire_lock()
        self.addCleanup(lock.close)

    def test_default_host_and_port(self):
        token = self.make_token()
        before = self.snapshot()
        rc, out, err = self.run_main("ui")
        self.assertEqual((rc, out, err), (0, f"http://127.0.0.1:7788/ui#token={token}\n",
                                          "server not running: start `anjir serve`\n"))
        self.assert_untouched(before)

    def test_given_host_and_port(self):
        token = self.make_token()
        before = self.snapshot()
        rc, out, err = self.run_main("ui", "--host", "localhost", "--port", "8123")
        self.assertEqual((rc, out), (0, f"http://localhost:8123/ui#token={token}\n"))
        self.assertEqual(len(err.strip().splitlines()), 1)  # the stopped-server line only
        self.assert_untouched(before)

    def test_foreign_host_exits_2(self):
        before = self.snapshot()
        rc, out, err = self.run_main("ui", "--host", "0.0.0.0")
        self.assertEqual((rc, out, err), (2, "", "anjir: ui binds to localhost only, not 0.0.0.0\n"))
        self.assert_untouched(before)
        self.assertFalse(os.path.exists(self.api.token_path()))

    def test_missing_token_exits_2_and_creates_no_file(self):
        before = self.snapshot()
        self.assertIsNone(before[1])
        rc, out, err = self.run_main("ui")
        path = self.api.token_path()
        self.assertEqual((rc, out, err), (2, "", f"anjir: no read token at {path}; start `anjir serve` first\n"))
        self.assertFalse(os.path.exists(path))
        self.assert_untouched(before)

    def test_group_readable_token_exits_2(self):
        self.make_token()
        os.chmod(self.api.token_path(), 0o640)
        before = self.snapshot()
        rc, out, err = self.run_main("ui")
        path = self.api.token_path()
        self.assertEqual((rc, out, err), (2, "", f"anjir: {path} must be mode 0600 (chmod 600 {path})\n"))
        self.assert_untouched(before)

    def test_invalid_token_exits_2_with_its_message(self):
        self.make_token()
        path = self.api.token_path()
        with open(path, "w") as f:
            f.write("short")
        os.chmod(path, 0o600)
        before = self.snapshot()
        rc, out, err = self.run_main("ui")
        self.assertEqual((rc, out, err),
                         (2, "", "anjir: api-token is invalid; restart `anjir serve` to replace it\n"))
        self.assert_untouched(before)

    def test_server_stopped_is_one_stderr_line_and_exit_0(self):
        self.make_token()
        before = self.snapshot()
        rc, out, err = self.run_main("ui")
        self.assertEqual(rc, 0)
        self.assertEqual(err, "server not running: start `anjir serve`\n")
        self.assertEqual(out.count("\n"), 1)
        self.assert_untouched(before)

    def test_server_running_prints_no_stderr(self):
        self.make_token()
        self.hold_lock()
        before = self.snapshot()
        rc, out, err = self.run_main("ui")
        self.assertEqual((rc, err), (0, ""))
        self.assertTrue(out.startswith("http://127.0.0.1:7788/ui#token="))
        self.assert_untouched(before)

    def test_open_true_exits_0_after_printing(self):
        token = self.make_token()
        self.hold_lock()
        before = self.snapshot()
        url = f"http://127.0.0.1:7788/ui#token={token}"
        out = io.StringIO()
        err = io.StringIO()
        seen = []

        def opener(seen_url):
            seen.append(seen_url)
            self.assertEqual(out.getvalue(), url + "\n")  # printed before the launch (R7)
            return True

        with mock.patch.object(webbrowser, "open", side_effect=opener) as opened, \
                contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            rc = anjir.main(["ui", "--open"])
        self.assertEqual(rc, 0)
        self.assertEqual(seen, [url])
        self.assertEqual(opened.call_count, 1)
        self.assertEqual(out.getvalue(), url + "\n")
        self.assertEqual(err.getvalue(), "")
        self.assert_untouched(before)

    def test_open_false_is_one_stderr_line_and_exit_1(self):
        self.make_token()
        self.hold_lock()
        before = self.snapshot()
        with mock.patch.object(webbrowser, "open", return_value=False) as opened:
            rc, out, err = self.run_main("ui", "--open")
        self.assertEqual(rc, 1)
        self.assertEqual(opened.call_count, 1)
        self.assertEqual(out.count("\n"), 1)
        self.assertEqual(len(err.strip().splitlines()), 1)
        self.assert_untouched(before)


class UiChecksBase(unittest.TestCase):
    """R3 Task 8 (spec R8, R9; AC9, AC10): `scripts/ui_checks.py` guards on fixture directories.
    R3.1 Task 5 (plan review 1 finding 1): the fixture holds the exact R6 direct set and build instead; the old
    R3 set is now a planted rejection case in `TestUiChecksR6Sets`."""

    PACKAGE = {"name": "anjir-ui", "private": True, "type": "module", "scripts": {
        "build": "tsc --noEmit && vite build", "dev": "vite", "test": "node --test 'test/*.test.ts'"},
        "dependencies": {"@fontsource/ibm-plex-mono": "5.3.0", "@fontsource/ibm-plex-sans": "5.3.0",
                         "@radix-ui/react-collapsible": "1.2.1", "@radix-ui/react-select": "2.4.1",
                         "@radix-ui/react-separator": "1.2.0", "@radix-ui/react-slot": "1.5.0",
                         "@radix-ui/react-toggle": "1.2.1", "@radix-ui/react-toggle-group": "1.2.1",
                         "class-variance-authority": "0.7.1", "clsx": "2.1.1",
                         "react": "^19.3.1", "react-dom": "^19.3.1", "tailwind-merge": "3.7.0"},
        "devDependencies": {"@tailwindcss/vite": "4.3.4", "@types/react": "^19.3.0",
                            "@types/react-dom": "^19.3.0", "@vitejs/plugin-react": "^6.1.2",
                            "tailwindcss": "4.3.4", "typescript": "^7.0.2", "vite": "^8.3.5"}}
    LOCK = """lockfileVersion: '9.0'

settings:
  autoInstallPeers: true

importers:

  .:
    dependencies:
      '@fontsource/ibm-plex-mono':
        specifier: 5.3.0
        version: 5.3.0
      '@fontsource/ibm-plex-sans':
        specifier: 5.3.0
        version: 5.3.0
      '@radix-ui/react-collapsible':
        specifier: 1.2.1
        version: 1.2.1(react-dom@19.3.1(react@19.3.1))(react@19.3.1)
      '@radix-ui/react-select':
        specifier: 2.4.1
        version: 2.4.1(react-dom@19.3.1(react@19.3.1))(react@19.3.1)
      '@radix-ui/react-separator':
        specifier: 1.2.0
        version: 1.2.0(react-dom@19.3.1(react@19.3.1))(react@19.3.1)
      '@radix-ui/react-slot':
        specifier: 1.5.0
        version: 1.5.0(react@19.3.1)
      '@radix-ui/react-toggle':
        specifier: 1.2.1
        version: 1.2.1(react-dom@19.3.1(react@19.3.1))(react@19.3.1)
      '@radix-ui/react-toggle-group':
        specifier: 1.2.1
        version: 1.2.1(react-dom@19.3.1(react@19.3.1))(react@19.3.1)
      class-variance-authority:
        specifier: 0.7.1
        version: 0.7.1
      clsx:
        specifier: 2.1.1
        version: 2.1.1
      react:
        specifier: ^19.3.1
        version: 19.3.1
      react-dom:
        specifier: ^19.3.1
        version: 19.3.1(react@19.3.1)
      tailwind-merge:
        specifier: 3.7.0
        version: 3.7.0
    devDependencies:
      '@tailwindcss/vite':
        specifier: 4.3.4
        version: 4.3.4(vite@8.3.5)
      '@types/react':
        specifier: ^19.3.0
        version: 19.3.0
      '@types/react-dom':
        specifier: ^19.3.0
        version: 19.3.0(@types/react@19.3.0)
      '@vitejs/plugin-react':
        specifier: ^6.1.2
        version: 6.1.2(vite@8.3.5)
      tailwindcss:
        specifier: 4.3.4
        version: 4.3.4
      typescript:
        specifier: ^7.0.2
        version: 7.0.2
      vite:
        specifier: ^8.3.5
        version: 8.3.5

packages:

  react@19.3.1:
    resolution: {integrity: sha512-x}
"""
    TSCONFIG = {"compilerOptions": {
        "target": "ES2022", "module": "ESNext", "moduleResolution": "bundler",
        "lib": ["ES2022", "DOM", "DOM.Iterable"], "types": ["vite/client"], "strict": True, "noEmit": True,
        "jsx": "react-jsx", "allowImportingTsExtensions": True, "erasableSyntaxOnly": True,
        "noUncheckedSideEffectImports": True}, "include": ["src"]}
    SRC_HTML = ('<!doctype html><html><head><meta charset="utf-8"></head><body><div id="root"></div>'
                '<script type="module" src="/src/main.tsx"></script></body></html>')
    BUILT_HTML = ('<!doctype html><html><head><meta charset="utf-8">'
                  '<script type="module" crossorigin src="/ui/assets/index-AbC1.js"></script>'
                  '<link rel="modulepreload" crossorigin href="/ui/assets/rolldown-runtime-AbC1.js">'
                  '<link rel="modulepreload" crossorigin href="/ui/assets/vendor-AbC1.js">'
                  '<link rel="stylesheet" crossorigin href="/ui/assets/index-AbC1.css"></head>'
                  '<body><div id="root"></div></body></html>')
    FONTS = ("ibm-plex-sans-latin-400-normal-AbC1.woff2", "ibm-plex-sans-latin-500-normal-AbC1.woff2",
             "ibm-plex-sans-latin-600-normal-AbC1.woff2", "ibm-plex-mono-latin-400-normal-AbC1.woff2",
             "ibm-plex-mono-latin-500-normal-AbC1.woff2")
    CSS = """.a{color:red}
@font-face{font-family:'IBM Plex Sans';font-weight:400;src:url(/ui/assets/ibm-plex-sans-latin-400-normal-AbC1.woff2) format('woff2')}
@font-face{font-family:'IBM Plex Sans';font-weight:500;src:url(/ui/assets/ibm-plex-sans-latin-500-normal-AbC1.woff2) format('woff2')}
@font-face{font-family:'IBM Plex Sans';font-weight:600;src:url(/ui/assets/ibm-plex-sans-latin-600-normal-AbC1.woff2) format('woff2')}
@font-face{font-family:'IBM Plex Mono';font-weight:400;src:url(/ui/assets/ibm-plex-mono-latin-400-normal-AbC1.woff2) format('woff2')}
@font-face{font-family:'IBM Plex Mono';font-weight:500;src:url(/ui/assets/ibm-plex-mono-latin-500-normal-AbC1.woff2) format('woff2')}
"""
    ASSETS = {"index-AbC1.js": "console.log(1)\n",
              "rolldown-runtime-AbC1.js": "console.log('rt')\n",
              "vendor-AbC1.js": "var a='innerHTML',b='dangerouslySetInnerHTML'\n",
              "index-AbC1.css": CSS,
              **{name: "wOF2\n" for name in FONTS}}
    VITE_CONFIG = ('import { defineConfig } from "vite";\nimport react from "@vitejs/plugin-react";\n'
                   'import tailwindcss from "@tailwindcss/vite";\n\nexport default defineConfig({\n'
                   '  base: "/ui/",\n  plugins: [react(), tailwindcss()],\n  build: {\n'
                   '    outDir: "../anjirlib/ui/static",\n    assetsDir: "assets",\n'
                   '    assetsInlineLimit: 0,\n  },\n});\n')

    def setUp(self):
        from scripts import ui_checks
        self.c = ui_checks
        self._tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self._tmp.cleanup)
        self.root = os.path.join(self._tmp.name, "root")
        self.put("ui/package.json", json.dumps(self.PACKAGE, indent=2))
        self.put("ui/pnpm-lock.yaml", self.LOCK)
        self.put("ui/tsconfig.json", json.dumps(self.TSCONFIG, indent=2))
        self.put("ui/vite.config.ts", self.VITE_CONFIG)
        self.put("ui/index.html", self.SRC_HTML)
        self.put("ui/src/main.tsx", "import './app.css'\n")
        self.put("ui/src/fonts.css", "@font-face{src:url(font.woff2)}\n")
        self.put("ui/src/App.tsx", "export const App = () => <p>{'x'}</p>\n")
        self.put(self.c.STATIC_REL + "/index.html", self.BUILT_HTML)
        for name, data in self.ASSETS.items():
            self.put(f"{self.c.STATIC_REL}/assets/{name}", data)

    def path(self, rel):
        return os.path.join(self.root, *rel.split("/"))

    def put(self, rel, data):
        full = self.path(rel)
        os.makedirs(os.path.dirname(full), exist_ok=True)
        with open(full, "wb") as f:
            f.write(data if isinstance(data, bytes) else data.encode())

    def get(self, rel):
        with open(self.path(rel)) as f:
            return f.read()

    def drop(self, rel):
        os.remove(self.path(rel))

    def edit(self, rel, old, new):
        text = self.get(rel)
        self.assertIn(old, text)
        self.put(rel, text.replace(old, new))

    def edit_json(self, rel, fn):
        data = json.loads(self.get(rel))
        fn(data)
        self.put(rel, json.dumps(data))

    def static(self, rel):
        return f"{self.c.STATIC_REL}/{rel}"

    def only(self, fn, *needles):
        """The check returns problems, each needle appearing in some problem line."""
        problems = fn(self.root)
        self.assertTrue(problems, "expected a violation")
        for n in needles:
            self.assertTrue(any(n in p for p in problems), (n, problems))
        return problems


class TestUiChecksValid(UiChecksBase):
    def test_valid_fixture_is_clean_for_every_check(self):
        c = self.c
        for fn in (c.check_files, c.check_package, c.check_lock, c.check_tsconfig, c.check_source_html,
                   c.scan_sources, c.check_static_set, c.scan_chunks, c.check_html):
            self.assertEqual(fn(self.root), [], fn.__name__)
        self.assertEqual(c.run_all(self.root), [])

    def test_vendor_chunk_may_hold_the_two_react_tokens_but_app_code_may_not(self):
        self.assertIn("innerHTML", self.get(self.static("assets/vendor-AbC1.js")))
        self.assertEqual(self.c.scan_chunks(self.root), [])
        for tok in ("innerHTML", "dangerouslySetInnerHTML"):
            self.put(self.static("assets/index-AbC1.js"), f"x.{tok}=1\n")
            self.only(self.c.scan_chunks, f"assets/index-AbC1.js: forbidden token {tok}")

    def test_parse_importers_shapes(self):
        got, bad = self.c.parse_importers(self.LOCK)
        self.assertEqual(bad, [])
        self.assertEqual(got["."]["dependencies"]["react-dom"],
                         {"specifier": "^19.3.1", "version": "19.3.1(react@19.3.1)"})
        self.assertEqual(got["."]["devDependencies"]["@types/react"]["version"], "19.3.0")
        self.assertEqual(list(got["."]["devDependencies"]), sorted(self.c.DEV_DEPENDENCIES))
        self.assertEqual(self.c.parse_importers("settings:\n  a: b\n"), (None, []))
        # the block ends at the next unindented line; blank lines inside are skipped
        got, bad = self.c.parse_importers("importers:\n\n  .:\n    dependencies:\n      x:\n"
                                          "        specifier: ^1\n        version: 1.0.0\npackages:\n  zz: y\n")
        self.assertEqual((got, bad), ({".": {"dependencies": {"x": {"specifier": "^1", "version": "1.0.0"}}}}, []))
        self.assertEqual(self.c.parse_importers("importers:\n   \n  .:\n  \t\n    dependencies: \n"),
                         ({".": {"dependencies": {}}}, []))
        got, bad = self.c.parse_importers("importers:\n  .:\n    dependencies:\n      x:\n        resolved: 1\n"
                                          "    other:\n")
        self.assertEqual(bad, ["        resolved: 1", "    other:"])

    def test_real_tree_command_runs_and_reports_by_exit_code(self):
        import contextlib, io
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            self.assertEqual(self.c.main(["--root", self.root]), 0)
        self.assertEqual(out.getvalue(), "ok\n")
        self.put("ui/src/App.tsx", "document.write(1)\n")
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            self.assertEqual(self.c.main(["--root", self.root]), 1)
        self.assertEqual(out.getvalue(), "ui/src/App.tsx: forbidden token document.write\n")
        import subprocess, sys
        script = os.path.join(os.path.dirname(self.c.__file__), "ui_checks.py")
        r = subprocess.run([sys.executable, script, "--root", self.root], capture_output=True, text=True)
        self.assertEqual((r.returncode, r.stdout.splitlines()),
                         (1, ["ui/src/App.tsx: forbidden token document.write"]))
        r = subprocess.run([sys.executable, script, "--root", os.path.join(self._tmp.name, "nowhere")],
                           capture_output=True, text=True)
        self.assertEqual(r.returncode, 1)
        self.assertIn("ui/package.json: missing", r.stdout)

    def test_run_all_lists_each_violation_once(self):
        self.drop("ui/index.html")
        lines = self.c.run_all(self.root)
        self.assertEqual(lines.count("ui/index.html: missing"), 1)


class TestUiChecksSources(UiChecksBase):
    def test_every_forbidden_token_is_found_in_source_and_in_app_chunk(self):
        for tok in self.c.FORBIDDEN_APP:
            with self.subTest(tok=tok):
                self.put("ui/src/App.tsx", f"const q = 1; /* {tok} */\n")
                self.only(self.c.scan_sources, f"ui/src/App.tsx: forbidden token {tok}")
                self.put("ui/src/App.tsx", "ok\n")
                self.put("ui/src/deep/x.ts", f"// {tok}\n")
                self.only(self.c.scan_sources, f"ui/src/deep/x.ts: forbidden token {tok}")
                self.drop("ui/src/deep/x.ts")
                self.put(self.static("assets/index-AbC1.js"), f"a;{tok};b\n")
                self.only(self.c.scan_chunks, f"assets/index-AbC1.js: forbidden token {tok}")
                self.put(self.static("assets/index-AbC1.js"), "ok\n")
        self.assertEqual(self.c.scan_sources(self.root), [])

    def test_every_vendor_forbidden_token_is_found_in_vendor_chunk_only(self):
        self.assertEqual(self.c.FORBIDDEN_VENDOR, ("outerHTML", "insertAdjacentHTML", "createContextualFragment",
                         "DOMParser", "document.write", "eval(", "new Function"))
        for tok in self.c.FORBIDDEN_VENDOR:
            with self.subTest(tok=tok):
                self.put(self.static("assets/vendor-AbC1.js"), f"a;{tok};b\n")
                self.only(self.c.scan_chunks, f"assets/vendor-AbC1.js: forbidden token {tok}")
                self.assertEqual(len(self.c.scan_chunks(self.root)), 1)
        self.assertEqual(self.c.FORBIDDEN_APP[:2], ("dangerouslySetInnerHTML", "innerHTML"))

    def test_planted_app_innerhtml_and_vendor_eval_report_their_own_paths(self):
        self.put(self.static("assets/index-AbC1.js"), "e.innerHTML=x\n")
        self.put(self.static("assets/vendor-AbC1.js"), "eval(s)\n")
        self.assertEqual(self.c.scan_chunks(self.root), [
            "anjirlib/ui/static/assets/index-AbC1.js: forbidden token innerHTML",
            "anjirlib/ui/static/assets/vendor-AbC1.js: forbidden token eval("])

    def test_css_and_non_js_assets_are_not_scanned_as_chunks(self):
        self.put(self.static("assets/index-AbC1.css"), "innerHTML eval(\n")
        self.assertEqual(self.c.scan_chunks(self.root), [])

    def test_index_html_source_is_scanned(self):
        self.edit("ui/index.html", "<div", "<div data-x='innerHTML'")
        self.only(self.c.scan_sources, "ui/index.html: forbidden token innerHTML")

    def test_href_src_and_srcdoc_attributes_in_source(self):
        for text, tok in (("<a href='x'/>", "href="), ("<img src={u}/>", "src="), ("<a href = 'x'/>", "href ="),
                          ("<iframe srcDoc={t}/>", "srcDoc"), ("<p\n src=\"x\"/>", "src=")):
            with self.subTest(text=text):
                self.put("ui/src/App.tsx", text)
                self.only(self.c.scan_sources, f"ui/src/App.tsx: forbidden attribute {tok}")
        # not attributes: comparison, a longer word, the entry html's own src (html is not attribute-scanned)
        self.put("ui/src/App.tsx", "if (src === 1 || href == 2) {}\nconst xsrc = 1; const srcs = 2\n")
        self.assertEqual(self.c.scan_sources(self.root), [])

    def test_only_ts_and_tsx_are_source_files(self):
        self.put("ui/src/notes.md", "innerHTML")
        self.put("ui/src/x.css", "a{}")
        self.assertEqual(self.c.scan_sources(self.root), [])
        self.put("ui/src/z.ts", "innerHTML")
        self.only(self.c.scan_sources, "ui/src/z.ts")

    def test_missing_index_html_and_unreadable_source(self):
        self.drop("ui/index.html")
        self.assertEqual(self.c.scan_sources(self.root), ["ui/index.html: missing"])
        self.put("ui/index.html", self.SRC_HTML)
        os.symlink(os.path.join(self.root, "ui", "nonexistent"), self.path("ui/src/dead.ts"))
        self.only(self.c.scan_sources, "ui/src/dead.ts: symlink in source tree")

    def test_unreadable_source_file(self):
        self.put("ui/src/bad.ts", "x")
        real = open
        def fake(path, *a, **k):
            if str(path).endswith("bad.ts"):
                raise PermissionError("no")
            return real(path, *a, **k)
        with mock.patch("builtins.open", fake):
            self.assertEqual(self.c.scan_sources(self.root), ["ui/src/bad.ts: unreadable"])

    def test_symlinks_in_source_tree_are_reported(self):
        outside = os.path.join(self._tmp.name, "outside")
        os.makedirs(outside)
        with open(os.path.join(outside, "evil.ts"), "w") as f:
            f.write("eval(1)")
        os.symlink(outside, self.path("ui/src/linked"))
        self.only(self.c.scan_sources, "ui/src/linked: symlink in source tree")
        self.assertFalse(any("evil" in p for p in self.c.scan_sources(self.root)))
        os.remove(self.path("ui/src/linked"))
        os.symlink(os.path.join(outside, "evil.ts"), self.path("ui/src/evil.ts"))
        self.only(self.c.scan_sources, "ui/src/evil.ts: symlink in source tree")

    def test_scan_chunks_with_no_assets_directory(self):
        shutil.rmtree(self.path(self.static("assets")))
        self.assertEqual(self.c.scan_chunks(self.root), [self.static("assets: missing")])

    def test_unreadable_chunk(self):
        real = open
        def fake(path, *a, **k):
            if str(path).endswith("index-AbC1.js"):
                raise PermissionError("no")
            return real(path, *a, **k)
        with mock.patch("builtins.open", fake):
            self.assertEqual(self.c.scan_chunks(self.root), [self.static("assets/index-AbC1.js: unreadable")])


class TestUiChecksConfig(UiChecksBase):
    def test_required_files_and_public_dir(self):
        # R3.1 Task 5 (R7): the new font stylesheet is itself required, named literally so a guard change
        # cannot hide it from its own loop.
        self.assertIn("ui/src/fonts.css", self.c.REQUIRED_FILES)
        for rel in self.c.REQUIRED_FILES:
            with self.subTest(rel=rel):
                data = self.get(rel)
                self.drop(rel)
                self.assertIn(f"{rel}: missing", self.c.check_files(self.root))
                self.put(rel, data)
        self.assertEqual(self.c.check_files(self.root), [])
        os.makedirs(self.path("ui/public"))
        self.assertEqual(self.c.check_files(self.root), ["ui/public: must not exist"])

    def test_package_dependency_sets(self):
        cases = [("dependencies", lambda d: d["dependencies"].pop("react-dom")),
                 ("dependencies", lambda d: d["dependencies"].update(left_pad="^1")),
                 ("dependencies", lambda d: d.update(dependencies=[])),
                 ("devDependencies", lambda d: d["devDependencies"].pop("vite")),
                 ("devDependencies", lambda d: d["devDependencies"].update(vitest="^1")),
                 ("devDependencies", lambda d: d["dependencies"].update(typescript="^7.0.2")
                  or d["devDependencies"].pop("typescript")),
                 ("devDependencies", lambda d: d.pop("devDependencies"))]
        for key, fn in cases:
            with self.subTest(key=key):
                self.edit_json("ui/package.json", fn)
                self.only(self.c.check_package, f"ui/package.json: {key} must be exactly")
                self.put("ui/package.json", json.dumps(self.PACKAGE))
        self.edit_json("ui/package.json", lambda d: d["dependencies"].update(react=1))
        self.only(self.c.check_package, "dependencies specifiers must be strings")

    def test_package_scripts(self):
        for name in ("build", "dev", "test"):
            with self.subTest(name=name):
                self.edit_json("ui/package.json", lambda d: d["scripts"].update({name: "x"}))
                self.only(self.c.check_package, "ui/package.json: scripts must be exactly")
                self.put("ui/package.json", json.dumps(self.PACKAGE))
        self.edit_json("ui/package.json", lambda d: d["scripts"].update(lint="x"))
        self.only(self.c.check_package, "scripts must be exactly")
        self.edit_json("ui/package.json", lambda d: d.pop("scripts"))
        self.only(self.c.check_package, "scripts must be exactly")

    def test_package_extra_sections(self):
        for key in self.c.EXTRA_PACKAGE_KEYS:
            with self.subTest(key=key):
                self.edit_json("ui/package.json", lambda d: d.update({key: {}}))
                self.assertEqual(self.c.check_package(self.root), [f"ui/package.json: {key} is not allowed"])
                self.put("ui/package.json", json.dumps(self.PACKAGE))

    def test_package_not_json_missing_or_not_object(self):
        self.put("ui/package.json", "{ not json")
        self.assertEqual(self.c.check_package(self.root), ["ui/package.json: not strict JSON (JSONDecodeError)"])
        self.put("ui/package.json", b"\xff\xfe")
        self.assertEqual(self.c.check_package(self.root), ["ui/package.json: not strict JSON (UnicodeDecodeError)"])
        self.put("ui/package.json", '{"scripts": {}, "scripts": {}}')
        self.assertEqual(self.c.check_package(self.root), ["ui/package.json: not strict JSON (ValueError)"])
        self.put("ui/package.json", "[]")
        self.assertEqual(self.c.check_package(self.root), ["ui/package.json: not an object"])
        self.drop("ui/package.json")
        self.assertEqual(self.c.check_package(self.root), ["ui/package.json: missing"])

    def test_lock_versions(self):
        for name, old, new in (("react", "version: 19.3.1\n      react-dom", "version: 19.3.2\n      react-dom"),
                               ("react-dom", "19.3.1(react@19.3.1)", "19.3.2(react@19.3.1)"),
                               ("@types/react", "version: 19.3.0\n", "version: 19.3.1\n"),
                               ("@types/react-dom", "19.3.0(@types/react@19.3.0)", "19.3.1(@types/react@19.3.0)"),
                               ("@vitejs/plugin-react", "6.1.2(vite@8.3.5)", "6.1.3(vite@8.3.5)"),
                               ("typescript", "version: 7.0.2", "version: 6.9.9"),
                               ("vite", "version: 8.3.5\n\npackages", "version: 8.3.6\n\npackages")):
            with self.subTest(name=name):
                self.put("ui/pnpm-lock.yaml", self.LOCK.replace(old, new))
                self.assertEqual(len(self.c.check_lock(self.root)), 1, self.c.check_lock(self.root))
                self.only(self.c.check_lock, f"ui/pnpm-lock.yaml: {name} must lock ")
        self.put("ui/pnpm-lock.yaml", self.LOCK.replace("version: 19.3.1\n      react-dom", "\n      react-dom"))
        self.only(self.c.check_lock, "react must lock 19.3.1, found none")
        self.put("ui/pnpm-lock.yaml", self.LOCK)
        self.assertEqual(self.c.check_lock(self.root), [])

    def test_lock_sections_importers_and_specifiers(self):
        self.put("ui/pnpm-lock.yaml", self.LOCK.replace("      react-dom:\n        specifier: ^19.3.1\n"
                                                        "        version: 19.3.1(react@19.3.1)\n", ""))
        self.only(self.c.check_lock, "ui/pnpm-lock.yaml: dependencies must be exactly")
        self.put("ui/pnpm-lock.yaml", self.LOCK.replace("      vite:\n        specifier: ^8.3.5\n"
                                                        "        version: 8.3.5\n", ""))
        self.only(self.c.check_lock, "devDependencies must be exactly")
        self.put("ui/pnpm-lock.yaml", self.LOCK.replace("    devDependencies:", "    other:"))
        self.only(self.c.check_lock, "unexpected importers line", "devDependencies must be exactly")
        self.put("ui/pnpm-lock.yaml", self.LOCK.replace("\npackages:", "\n  extra:\n    dependencies: {}\n\npackages:"))
        self.only(self.c.check_lock, "importers must hold exactly the root importer")
        self.put("ui/pnpm-lock.yaml", self.LOCK.replace("importers:", "importerz:"))
        self.assertEqual(self.c.check_lock(self.root), ["ui/pnpm-lock.yaml: no importers block"])
        self.put("ui/pnpm-lock.yaml", self.LOCK.replace("specifier: ^7.0.2", "specifier: ^7.0.3"))
        self.assertEqual(self.c.check_lock(self.root), ["ui/pnpm-lock.yaml: typescript specifier differs from ui/package.json"])
        self.put("ui/pnpm-lock.yaml", self.LOCK.replace("specifier: ^19.3.1\n        version: 19.3.1\n",
                                                        "specifier: ^19.3.0\n        version: 19.3.1\n"))
        self.assertEqual(self.c.check_lock(self.root), ["ui/pnpm-lock.yaml: react specifier differs from ui/package.json"])

    def test_lock_with_unusable_package_json_and_unreadable_file(self):
        self.put("ui/package.json", "[]")
        self.assertEqual(self.c.check_lock(self.root), [])
        self.put("ui/package.json", "{")
        self.assertEqual(self.c.check_lock(self.root), [])
        self.put("ui/package.json", json.dumps({"dependencies": [], "devDependencies": 1}))
        self.assertEqual(self.c.check_lock(self.root), [])
        self.put("ui/pnpm-lock.yaml", b"\xff\xfe")
        self.assertEqual(self.c.check_lock(self.root), ["ui/pnpm-lock.yaml: unreadable"])
        self.drop("ui/pnpm-lock.yaml")
        self.assertEqual(self.c.check_lock(self.root), ["ui/pnpm-lock.yaml: missing"])

    def test_tsconfig_each_option_is_pinned(self):
        for key in self.TSCONFIG["compilerOptions"]:
            with self.subTest(key=key, how="missing"):
                self.edit_json("ui/tsconfig.json", lambda d: d["compilerOptions"].pop(key))
                self.assertEqual(self.c.check_tsconfig(self.root), [f"ui/tsconfig.json: compilerOptions.{key} missing"])
                self.put("ui/tsconfig.json", json.dumps(self.TSCONFIG))
            with self.subTest(key=key, how="wrong"):
                wrong = {"lib": ["ES2022"], "types": [], "target": "ES5"}.get(key)
                if wrong is None:
                    wrong = (not self.TSCONFIG["compilerOptions"][key]
                             if isinstance(self.TSCONFIG["compilerOptions"][key], bool) else "x")
                self.edit_json("ui/tsconfig.json", lambda d: d["compilerOptions"].update({key: wrong}))
                self.only(self.c.check_tsconfig, f"ui/tsconfig.json: compilerOptions.{key} must be")
                self.assertEqual(len(self.c.check_tsconfig(self.root)), 1)
                self.put("ui/tsconfig.json", json.dumps(self.TSCONFIG))

    def test_tsconfig_types_must_be_vite_client_and_bools_are_type_strict(self):
        self.edit_json("ui/tsconfig.json", lambda d: d["compilerOptions"].update(types=["node"]))
        self.only(self.c.check_tsconfig, 'compilerOptions.types must be ["vite/client"]')
        self.put("ui/tsconfig.json", json.dumps(self.TSCONFIG).replace('"strict": true', '"strict": 1'))
        self.only(self.c.check_tsconfig, "compilerOptions.strict must be true")
        self.put("ui/tsconfig.json", json.dumps(self.TSCONFIG).replace('"noEmit": true', '"noEmit": 1.0'))
        self.only(self.c.check_tsconfig, "compilerOptions.noEmit must be true")

    def test_tsconfig_extra_options_include_and_top_level(self):
        def case(fn, expect):
            self.put("ui/tsconfig.json", json.dumps(self.TSCONFIG))
            self.edit_json("ui/tsconfig.json", fn)
            self.assertEqual(self.c.check_tsconfig(self.root), [expect])
        case(lambda d: d["compilerOptions"].update(skipLibCheck=True),
             "ui/tsconfig.json: compilerOptions.skipLibCheck not allowed")
        case(lambda d: d.update(include=["src", "test"]), 'ui/tsconfig.json: include must be ["src"]')
        case(lambda d: d.pop("include"), 'ui/tsconfig.json: include must be ["src"]')
        for key in ("extends", "exclude", "files", "references"):
            with self.subTest(key=key):
                case(lambda d: d.update({key: []}), f"ui/tsconfig.json: top-level {key} not allowed")
        case(lambda d: d.pop("compilerOptions"), "ui/tsconfig.json: compilerOptions missing")
        case(lambda d: d.update(compilerOptions=[]), "ui/tsconfig.json: compilerOptions missing")

    def test_tsconfig_is_strict_json_not_jsonc(self):
        good = json.dumps(self.TSCONFIG)
        for label, text in (("comment", "// c\n" + good), ("block comment", "/* c */" + good),
                            ("trailing comma", good[:-1] + ",}"),
                            ("trailing comma in list", good.replace('["src"]', '["src",]')),
                            ("duplicate key", good.replace('"strict": true', '"strict": true, "strict": true'))):
            with self.subTest(label=label):
                self.put("ui/tsconfig.json", text)
                self.assertEqual(len(self.c.check_tsconfig(self.root)), 1)
                self.only(self.c.check_tsconfig, "ui/tsconfig.json: not strict JSON")
        self.put("ui/tsconfig.json", "[]")
        self.assertEqual(self.c.check_tsconfig(self.root), ["ui/tsconfig.json: not an object"])
        self.drop("ui/tsconfig.json")
        self.assertEqual(self.c.check_tsconfig(self.root), ["ui/tsconfig.json: missing"])

    def test_source_html_entry(self):
        base = self.SRC_HTML
        cases = [("script src must be /src/main.tsx", base.replace("/src/main.tsx", "/src/other.tsx")),
                 ("need exactly one external script", base.replace('<script type="module" src="/src/main.tsx">', "<script>")),
                 ("need exactly one external script", base + '<script type="module" src="/src/main.tsx"></script>'),
                 ("need exactly one external script", base.replace("<script", "<scripts")),
                 ("script must be type=module", base.replace(' type="module"', "")),
                 ("inline script", base.replace("</script>", "x=1</script>")),
                 ("inline style element", base.replace("</head>", "<style>a{}</style></head>")),
                 ("inline style", base.replace("<div ", '<div style="a:b" ')),
                 ("inline onclick", base.replace("<div ", '<div onclick="f()" ')),
                 ("need exactly one div#root", base.replace('id="root"', 'id="app"')),
                 ("need exactly one div#root", base + '<div id="root"></div>'),
                 ("foreign reference img src", base.replace("</body>", '<img src="//x"></body>')),
                 ("foreign reference a href", base.replace("</body>", '<a href="//x">y</a></body>'))]
        for needle, text in cases:
            with self.subTest(needle=needle, text=text[-50:]):
                self.put("ui/index.html", text)
                self.only(self.c.check_source_html, needle)
        self.drop("ui/index.html")
        self.assertEqual(self.c.check_source_html(self.root), ["ui/index.html: missing"])


class TestUiChecksStaticSet(UiChecksBase):
    def test_static_dir_missing(self):
        shutil.rmtree(self.path(self.c.STATIC_REL))
        self.assertEqual(self.c.check_static_set(self.root), [self.static("") [:-1] + ": missing"])

    def test_extra_top_level_entries(self):
        for name in ("extra.txt", "favicon.ico", "assets2"):
            with self.subTest(name=name):
                self.put(self.static(name), "x")
                self.assertEqual(self.c.check_static_set(self.root), [self.static(f"{name}: unexpected file")])
                self.drop(self.static(name))

    def test_missing_index_or_assets(self):
        self.drop(self.static("index.html"))
        self.assertEqual(self.c.check_static_set(self.root), [self.static("index.html: missing")])
        os.makedirs(self.path(self.static("index.html")))
        self.assertEqual(self.c.check_static_set(self.root), [self.static("index.html: missing")])
        os.rmdir(self.path(self.static("index.html")))
        self.put(self.static("index.html"), "x")
        shutil.rmtree(self.path(self.static("assets")))
        self.assertEqual(self.c.check_static_set(self.root), [self.static("assets: missing")])
        self.put(self.static("assets"), "file, not dir")
        self.assertEqual(self.c.check_static_set(self.root), [self.static("assets: missing")])

    def test_symlinked_index_and_assets_dir(self):
        real = os.path.join(self._tmp.name, "real")
        os.makedirs(real)
        with open(os.path.join(real, "i.html"), "w") as f:
            f.write("x")
        self.drop(self.static("index.html"))
        os.symlink(os.path.join(real, "i.html"), self.path(self.static("index.html")))
        self.assertEqual(self.c.check_static_set(self.root), [self.static("index.html: missing")])
        self.drop(self.static("index.html"))
        self.put(self.static("index.html"), "x")
        shutil.rmtree(self.path(self.static("assets")))
        os.symlink(real, self.path(self.static("assets")))
        self.assertEqual(self.c.check_static_set(self.root), [self.static("assets: missing")])

    def test_extra_and_odd_asset_files(self):
        for name in ("index-AbC1.js.map", "index-AbC1.png", "-bad.js", ".hid.js", "a b.js", "UP.JS", "x.mjs"):
            with self.subTest(name=name):
                self.put(self.static(f"assets/{name}"), "x")
                self.assertEqual(self.c.check_static_set(self.root), [self.static(f"assets/{name}: unexpected file")])
                os.remove(self.path(self.static(f"assets/{name}")))
        os.makedirs(self.path(self.static("assets/sub")))
        self.assertEqual(self.c.check_static_set(self.root), [self.static("assets/sub: unexpected file")])
        os.rmdir(self.path(self.static("assets/sub")))
        os.symlink(self.path(self.static("assets/index-AbC1.js")), self.path(self.static("assets/link-Zz.js")))
        self.assertEqual(self.c.check_static_set(self.root), [self.static("assets/link-Zz.js: unexpected file")])

    def test_chunk_counts(self):
        self.drop(self.static("assets/vendor-AbC1.js"))
        self.assertEqual(self.c.check_static_set(self.root),
                         [self.static("assets: need exactly one vendor-*.js chunk, found 0")])
        self.put(self.static("assets/vendor-AbC1.js"), "x")
        self.put(self.static("assets/vendor-Other.js"), "x")
        self.assertEqual(self.c.check_static_set(self.root),
                         [self.static("assets: need exactly one vendor-*.js chunk, found 2")])
        self.drop(self.static("assets/vendor-Other.js"))
        # R3.1 Task 5: the spike's `rolldown-runtime-*.js` chunk is an app chunk, so both go.
        self.drop(self.static("assets/index-AbC1.js"))
        self.drop(self.static("assets/rolldown-runtime-AbC1.js"))
        self.assertEqual(self.c.check_static_set(self.root), [self.static("assets: no app .js chunk")])
        self.put(self.static("assets/index-AbC1.js"), "x")
        self.put(self.static("assets/rolldown-runtime-AbC1.js"), "x")
        self.put(self.static("assets/other-Zz9.js"), "x")  # a second app chunk is fine
        self.assertEqual(self.c.check_static_set(self.root), [])
        self.put(self.static("assets/second-Zz9.css"), "x")
        self.assertEqual(self.c.check_static_set(self.root), [self.static("assets: at most one .css file, found 2")])
        self.drop(self.static("assets/second-Zz9.css"))
        self.drop(self.static("assets/index-AbC1.css"))
        self.assertEqual(self.c.check_static_set(self.root), [])  # no stylesheet at all is allowed


class TestUiChecksR6Sets(UiChecksBase):
    """R3.1 Task 5 (spec R6, AC7): the exact R6 direct package/lock sets replace the R3 sets."""

    R3_PACKAGE = {"name": "anjir-ui", "private": True, "type": "module", "scripts": {
        "build": "tsc --noEmit && vite build", "dev": "vite", "test": "node --test 'test/*.test.ts'"},
        "dependencies": {"react": "^19.3.1", "react-dom": "^19.3.1"},
        "devDependencies": {"@types/react": "^19.3.0", "@types/react-dom": "^19.3.0",
                            "@vitejs/plugin-react": "^6.1.2", "typescript": "^7.0.2", "vite": "^8.3.5"}}
    R3_LOCK = """lockfileVersion: '9.0'

settings:
  autoInstallPeers: true

importers:

  .:
    dependencies:
      react:
        specifier: ^19.3.1
        version: 19.3.1
      react-dom:
        specifier: ^19.3.1
        version: 19.3.1(react@19.3.1)
    devDependencies:
      '@types/react':
        specifier: ^19.3.0
        version: 19.3.0
      '@types/react-dom':
        specifier: ^19.3.0
        version: 19.3.0(@types/react@19.3.0)
      '@vitejs/plugin-react':
        specifier: ^6.1.2
        version: 6.1.2(vite@8.3.5)
      typescript:
        specifier: ^7.0.2
        version: 7.0.2
      vite:
        specifier: ^8.3.5
        version: 8.3.5
"""

    def test_r31_r6_direct_sets_and_locked_versions(self):
        """The guard's own constants are the R6 set, build tools dev-only, every version exact."""
        c = self.c
        self.assertEqual(sorted(c.DEPENDENCIES), sorted([
            "@fontsource/ibm-plex-mono", "@fontsource/ibm-plex-sans", "@radix-ui/react-collapsible",
            "@radix-ui/react-select", "@radix-ui/react-separator", "@radix-ui/react-slot",
            "@radix-ui/react-toggle", "@radix-ui/react-toggle-group", "class-variance-authority",
            "clsx", "react", "react-dom", "tailwind-merge"]))
        self.assertEqual(sorted(c.DEV_DEPENDENCIES), sorted([
            "@tailwindcss/vite", "@types/react", "@types/react-dom", "@vitejs/plugin-react",
            "tailwindcss", "typescript", "vite"]))
        self.assertEqual(dict(c.LOCKED), {
            "@fontsource/ibm-plex-mono": "5.3.0", "@fontsource/ibm-plex-sans": "5.3.0",
            "@radix-ui/react-collapsible": "1.2.1", "@radix-ui/react-select": "2.4.1",
            "@radix-ui/react-separator": "1.2.0", "@radix-ui/react-slot": "1.5.0",
            "@radix-ui/react-toggle": "1.2.1", "@radix-ui/react-toggle-group": "1.2.1",
            "class-variance-authority": "0.7.1", "clsx": "2.1.1", "react": "19.3.1",
            "react-dom": "19.3.1", "tailwind-merge": "3.7.0", "tailwindcss": "4.3.4",
            "@tailwindcss/vite": "4.3.4", "@types/react": "19.3.0", "@types/react-dom": "19.3.0",
            "@vitejs/plugin-react": "6.1.2", "typescript": "7.0.2", "vite": "8.3.5"})
        self.assertEqual(c.check_package(self.root), [])
        self.assertEqual(c.check_lock(self.root), [])

    def test_r31_the_r3_package_set_is_rejected(self):
        """Plan review 1 finding 1: the old R3 set is a planted rejection, not a passing alternative."""
        self.put("ui/package.json", json.dumps(self.R3_PACKAGE, indent=2))
        self.put("ui/pnpm-lock.yaml", self.R3_LOCK)
        self.only(self.c.check_package, "ui/package.json: dependencies must be exactly")
        self.only(self.c.check_lock, "ui/pnpm-lock.yaml: dependencies must be exactly")
        self.assertEqual(self.c.check_package(self.root),
                         ["ui/package.json: dependencies must be exactly " + ", ".join(sorted(self.c.DEPENDENCIES)),
                          "ui/package.json: devDependencies must be exactly " + ", ".join(sorted(self.c.DEV_DEPENDENCIES))])

    def test_r31_build_tools_must_not_sit_in_dependencies(self):
        for name in ("tailwindcss", "@tailwindcss/vite"):
            with self.subTest(name=name):
                self.edit_json("ui/package.json", lambda d: d["dependencies"].update({name: "4.3.4"})
                               or d["devDependencies"].pop(name))
                problems = self.only(self.c.check_package, "ui/package.json: dependencies must be exactly",
                                     "ui/package.json: devDependencies must be exactly")
                self.assertEqual(len(problems), 2)
                self.put("ui/package.json", json.dumps(self.PACKAGE, indent=2))
        self.assertEqual(self.c.check_package(self.root), [])

    def test_r31_each_locked_version_is_pinned(self):
        lines = self.LOCK.splitlines()
        for name, want in sorted(self.c.LOCKED.items()):
            with self.subTest(name=name):
                head = next(i for i, ln in enumerate(lines)
                            if ln.strip() in (f"{name}:", f"'{name}':") and ln.startswith("      "))
                at = next(i for i in range(head + 1, len(lines))
                          if lines[i].strip().startswith("version: "))
                self.assertEqual(lines[at].strip().split("(")[0], f"version: {want}", name)
                mutated = lines[:]
                mutated[at] = "        version: 0.0.0"
                self.put("ui/pnpm-lock.yaml", "\n".join(mutated) + "\n")
                problems = self.only(self.c.check_lock, f"ui/pnpm-lock.yaml: {name} must lock {want}")
                self.assertEqual(len(problems), 1, (name, problems))
        self.put("ui/pnpm-lock.yaml", self.LOCK)
        self.assertEqual(self.c.check_lock(self.root), [])

    def test_r31_alias_extra_dependency_and_components_file_are_rejected(self):
        self.edit_json("ui/package.json", lambda d: d["dependencies"].update({"@radix-ui/react-label": "1.0.0"}))
        self.only(self.c.check_package, "ui/package.json: dependencies must be exactly")
        self.put("ui/package.json", json.dumps(self.PACKAGE, indent=2))
        self.put("ui/components.json", "{}")
        self.only(self.c.check_files, "ui/components.json: must not exist")
        self.drop("ui/components.json")
        self.put("ui/tsconfig.json", json.dumps({**self.TSCONFIG, "compilerOptions": {
            **self.TSCONFIG["compilerOptions"], "paths": {"@/*": ["./src/*"]}}}))
        self.only(self.c.check_tsconfig, "ui/tsconfig.json: compilerOptions.paths not allowed")

    def test_r31_vite_config_keeps_the_local_tailwind_plugin_and_no_inline_limit(self):
        good = self.VITE_CONFIG
        self.put("ui/vite.config.ts", good)
        self.assertEqual(self.c.check_vite_config(self.root), [])
        self.put("ui/vite.config.ts", good.replace("assetsInlineLimit: 0,\n", ""))
        self.only(self.c.check_vite_config, "ui/vite.config.ts: assetsInlineLimit: 0 is required")
        self.put("ui/vite.config.ts", good.replace("plugins: [react(), tailwindcss()]", "plugins: [react()]"))
        self.only(self.c.check_vite_config, "ui/vite.config.ts: the local tailwindcss() plugin is required")
        # the plugin must be the *local* package: `tailwindcss()` called with no `@tailwindcss/vite` import is
        # rejected too, so the import requirement is not shadowed by the `plugins: [...]` shape check
        self.put("ui/vite.config.ts", good.replace('import tailwindcss from "@tailwindcss/vite";\n', ""))
        self.only(self.c.check_vite_config, "ui/vite.config.ts: the local tailwindcss() plugin is required")
        self.put("ui/vite.config.ts", good.replace("base: \"/ui/\",", "base: \"/ui/\",\n  resolve: { alias: { '@': '/src' } },"))
        self.only(self.c.check_vite_config, "ui/vite.config.ts: resolve.alias is not allowed")
        self.put("ui/vite.config.ts", "export default {}\n")
        self.only(self.c.check_vite_config, "ui/vite.config.ts: the local tailwindcss() plugin is required")
        self.put("ui/vite.config.ts", good)

    def test_r31_vite_config_quoted_alias_shorthand_alias_and_computed_limit_are_rejected(self):
        """Review 1 m3: a quoted key, a shorthand alias and a computed limit get past the old regexes."""
        good = self.VITE_CONFIG
        plants = (
            ("quoted alias key",
             good.replace('base: "/ui/",', 'base: "/ui/",\n  resolve: { "alias": { "@": "/src" } },'),
             "resolve.alias is not allowed"),
            ("shorthand alias", good.replace('base: "/ui/",', 'base: "/ui/",\n  resolve: { alias },'),
             "resolve.alias is not allowed"),
            ("computed inline limit", good.replace("assetsInlineLimit: 0,", "assetsInlineLimit: 0.5 * 8192,"),
             "assetsInlineLimit: 0 is required"))
        for label, text, needle in plants:
            with self.subTest(label=label):
                self.put("ui/vite.config.ts", text)
                self.only(self.c.check_vite_config, f"ui/vite.config.ts: {needle}")
        # a bare `alias` word in a comment is not alias usage: the comment is stripped before the check
        self.put("ui/vite.config.ts", good.replace("export default defineConfig({",
                                                   "// no resolve alias here\nexport default defineConfig({"))
        self.assertEqual(self.c.check_vite_config(self.root), [])
        self.put("ui/vite.config.ts", good)


class TestUiChecksFonts(UiChecksBase):
    """R3.1 Task 5 (spec R7, AC7): the five faces are identified by name, not merely counted."""

    def test_r31_five_faces_pass_and_are_not_app_chunks(self):
        self.assertEqual(self.c.check_static_set(self.root), [])
        self.assertEqual(len(self.FONTS), 5)
        self.assertEqual(sorted(n for n in self.ASSETS if n.endswith(".woff2")), sorted(self.FONTS))

    def test_r31_a_missing_face_is_rejected(self):
        for name in self.FONTS:
            with self.subTest(name=name):
                self.drop(self.static(f"assets/{name}"))
                self.only(self.c.check_static_set, "need exactly five .woff2 fonts, found 4")
                self.put(self.static(f"assets/{name}"), "wOF2\n")
        self.assertEqual(self.c.check_static_set(self.root), [])

    def test_r31_an_extra_or_duplicate_face_is_rejected(self):
        self.put(self.static("assets/ibm-plex-mono-latin-600-normal-AbC1.woff2"), "wOF2\n")
        self.only(self.c.check_static_set, "need exactly five .woff2 fonts, found 6")
        self.drop(self.static("assets/ibm-plex-mono-latin-600-normal-AbC1.woff2"))
        self.put(self.static("assets/ibm-plex-sans-latin-400-normal-Zz9.woff2"), "wOF2\n")
        self.only(self.c.check_static_set, "font face ibm-plex-sans-latin-400 appears 2 times")
        self.drop(self.static("assets/ibm-plex-sans-latin-400-normal-Zz9.woff2"))
        self.assertEqual(self.c.check_static_set(self.root), [])

    def test_r31_a_wrong_weight_or_style_face_is_rejected(self):
        for name in ("ibm-plex-mono-latin-600-normal-AbC1.woff2", "ibm-plex-sans-latin-700-normal-AbC1.woff2",
                     "ibm-plex-sans-latin-400-italic-AbC1.woff2", "ibm-plex-sans-cyrillic-400-normal-AbC1.woff2",
                     "ibm-plex-sans-latin-400-normal-AbC1.woff", "ibm-plex-sans-latin-400-normal-AbC1.woff2.map"):
            with self.subTest(name=name):
                self.put(self.static(f"assets/{name}"), "wOF2\n")
                if name.endswith(".woff2"):
                    self.only(self.c.check_static_set, "is not one of the five faces")
                else:
                    self.only(self.c.check_static_set, f"assets/{name}: unexpected file")
                self.drop(self.static(f"assets/{name}"))
        self.assertEqual(self.c.check_static_set(self.root), [])

    def test_r31_a_font_file_without_the_woff2_magic_is_rejected(self):
        """Review 1 m4: R7 says regular woff2 files, so the four magic bytes are required."""
        for label, data in (("zero bytes", b""), ("other bytes", b"OTTO-not-a-woff2")):
            with self.subTest(label=label):
                self.put(self.static(f"assets/{self.FONTS[0]}"), data)
                self.only(self.c.check_static_set, f"assets/{self.FONTS[0]}: is not a woff2 file")
        self.put(self.static(f"assets/{self.FONTS[0]}"), "wOF2\n")
        self.assertEqual(self.c.check_static_set(self.root), [])

    def test_r31_fonts_alone_with_no_js_are_rejected(self):
        self.drop(self.static("assets/index-AbC1.js"))
        self.drop(self.static("assets/vendor-AbC1.js"))
        self.drop(self.static("assets/rolldown-runtime-AbC1.js"))
        self.only(self.c.check_static_set, "no app .js chunk", "need exactly one vendor-*.js chunk, found 0")

    def test_r31_the_runtime_chunk_is_scanned_like_app_code(self):
        """The spike's `rolldown-runtime-<hash>.js` is an app chunk and is never exempted as vendor."""
        for tok in self.c.FORBIDDEN_APP:
            with self.subTest(tok=tok):
                self.put(self.static("assets/rolldown-runtime-AbC1.js"), f"a;{tok};b\n")
                self.only(self.c.scan_chunks, f"assets/rolldown-runtime-AbC1.js: forbidden token {tok}")
                self.assertEqual(len(self.c.scan_chunks(self.root)), 1)
        self.put(self.static("assets/rolldown-runtime-AbC1.js"), "ok\n")
        self.assertEqual(self.c.scan_chunks(self.root), [])


class TestUiChecksCssUrls(UiChecksBase):
    """R3.1 Task 5 (spec R7/m6, AC7): every built-CSS `url(` is an existing local woff2 font."""

    def set_css(self, text):
        self.put(self.static("assets/index-AbC1.css"), text)

    def test_r31_the_five_local_font_urls_pass(self):
        self.assertEqual(self.c.check_css_urls(self.root), [])
        self.assertEqual(self.get(self.static("assets/index-AbC1.css")).count("url("), 5)

    def test_r31_relative_url_forms_of_the_same_fonts_pass(self):
        for form in ("url(ibm-plex-sans-latin-400-normal-AbC1.woff2)",
                     'url("./ibm-plex-sans-latin-400-normal-AbC1.woff2")',
                     "url('/ui/assets/ibm-plex-sans-latin-400-normal-AbC1.woff2')",
                     "url( /ui/assets/ibm-plex-sans-latin-400-normal-AbC1.woff2 )"):
            with self.subTest(form=form):
                self.set_css(f"@font-face{{src:{form} format('woff2')}}\n")
                self.assertEqual(self.c.check_css_urls(self.root), [])

    def test_r31_each_unsafe_url_form_is_rejected(self):
        bad = {
            "data:": "url(data:font/woff2;base64,AAAA)",
            "http:": "url(http://fonts.example/x.woff2)",
            "https:": "url(https://fonts.example/x.woff2)",
            "//": "url(//fonts.example/x.woff2)",
            ".woff": "url(/ui/assets/ibm-plex-sans-latin-400-normal-AbC1.woff)",
            "other extension": "url(/ui/assets/logo-AbC1.png)",
            "missing file": "url(/ui/assets/ibm-plex-sans-latin-400-normal-Gone.woff2)",
            "not a font name": "url(/ui/assets/index-AbC1.css)",
            "other directory": "url(/other/ibm-plex-sans-latin-400-normal-AbC1.woff2)",
            "parent traversal": "url(/ui/assets/../ibm-plex-sans-latin-400-normal-AbC1.woff2)",
            "bare foreign": "url(x.woff2)",
        }
        for label, form in bad.items():
            with self.subTest(label=label):
                self.set_css(f"@font-face{{src:{form} format('woff2')}}\n")
                self.only(self.c.check_css_urls, "assets/index-AbC1.css: url(")
        self.set_css(self.CSS)
        self.assertEqual(self.c.check_css_urls(self.root), [])

    def test_r31_at_import_in_built_css_is_rejected(self):
        for form in ('@import "https://fonts.example/x.css";', "@import url(https://fonts.example/x.css);",
                     "@import 'tailwindcss';", "@import\n  \"other.css\";"):
            with self.subTest(form=form):
                self.set_css(form + "\n" + self.CSS)
                self.only(self.c.check_css_urls, "assets/index-AbC1.css: @import not allowed")
        self.set_css(self.CSS)
        self.assertEqual(self.c.check_css_urls(self.root), [])

    def test_r31_an_unclosed_url_is_reported(self):
        """Review 1 m1: CSS closes an unterminated `url(` at end of file, so the count must agree."""
        # the closed data: URL is reported once by the target rule: no unclosed problem, no double count
        self.set_css("a{src:url(data:font/woff2;base64,AAAA)}")
        problems = self.c.check_css_urls(self.root)
        self.assertEqual(len(problems), 1, problems)
        self.assertTrue(any("url(data:font/woff2;base64,AAAA) is not a local font asset" in p for p in problems),
                        problems)
        # the planted trailing `url(` with no `)`: the count disagrees, and the last target is checked too
        self.set_css(self.CSS + "a{background:url(data:image/png;base64,AAAA")
        self.only(self.c.check_css_urls, "assets/index-AbC1.css: unclosed url(")
        self.set_css(self.CSS)
        self.assertEqual(self.c.check_css_urls(self.root), [])

    def test_r31_css_escapes_and_image_set_strings_are_rejected(self):
        """Review 1 m2: an escaped `url`/`@import` and a quoted `image-set(` are not local font URLs."""
        cases = {
            "escaped url": ("a{background:u\\72l(https://evil.example/x.png)}", "CSS escape not allowed"),
            "escaped import": ('@\\69mport "https://e/x.css";', "CSS escape not allowed"),
            "image-set": ('a{background:image-set("https://evil.example/x.png" 1x)}',
                          "image-set() with a quoted URL not allowed"),
        }
        for label, (text, needle) in cases.items():
            with self.subTest(label=label):
                self.set_css(self.CSS + text)
                self.only(self.c.check_css_urls, f"assets/index-AbC1.css: {needle}")
        # the closed data: URL is reported by the url( target rule, escape rule aside
        self.set_css("a{src:url(data:font/woff2;base64,AAAA)}")
        self.only(self.c.check_css_urls, "assets/index-AbC1.css: url(data:font/woff2;base64,AAAA) is not a local font asset")
        self.set_css(self.CSS)
        self.assertEqual(self.c.check_css_urls(self.root), [])

    def test_r31_a_symlinked_css_reference_is_not_an_existing_font(self):
        real = os.path.join(self._tmp.name, "real.woff2")
        with open(real, "w") as f:
            f.write("wOF2")
        os.symlink(real, self.path(self.static("assets/ibm-plex-sans-latin-400-normal-Lnk1.woff2")))
        self.set_css("a{src:url(/ui/assets/ibm-plex-sans-latin-400-normal-Lnk1.woff2)}\n")
        self.only(self.c.check_css_urls, "does not exist")


class TestUiChecksBuiltHtml(UiChecksBase):
    def test_each_html_violation(self):
        base = self.BUILT_HTML
        js = '<script type="module" crossorigin src="/ui/assets/index-AbC1.js"></script>'
        cases = [
            ("inline script", base.replace("</head>", "<script>a=1</script></head>"), ["need exactly one"]),
            ("need exactly one external script", base.replace(js, ""), []),
            ("need exactly one external script", base.replace("</head>", js + "</head>"), []),
            ("need exactly one external script", base.replace("</head>", '<script src="/ui/assets/index-AbC1.js"></script></head>'), []),
            ("script must be type=module", base.replace('type="module" ', ""), []),
            ("script must be type=module", base.replace('type="module"', 'type="text/javascript"'), []),
            ("script reference '/assets/index-AbC1.js' is not a /ui/assets/ file",
             base.replace('src="/ui/assets/index-AbC1.js"', 'src="/assets/index-AbC1.js"'), []),
            ("script reference 'https://cdn.example/x.js' is not a /ui/assets/ file",
             base.replace('src="/ui/assets/index-AbC1.js"', 'src="https://cdn.example/x.js"'), []),
            ("script reference '/ui/assets/nope-Zz.js' does not exist",
             base.replace("src=\"/ui/assets/index-AbC1.js\"", "src=\"/ui/assets/nope-Zz.js\""), []),
            ("script reference '/ui/assets/../index.html' is not a /ui/assets/ file",
             base.replace("/ui/assets/index-AbC1.js", "/ui/assets/../index.html"), []),
            ("script reference '/ui/assets/index-AbC1.js?x=1' is not a /ui/assets/ file",
             base.replace("/ui/assets/index-AbC1.js", "/ui/assets/index-AbC1.js?x=1"), []),
            ("inline style element", base.replace("</head>", "<style>a{}</style></head>"), []),
            ("body has inline style", base.replace("<body>", '<body style="a:b">'), []),
            ("body has inline onload", base.replace("<body>", '<body onload="f()">'), []),
            ("link rel 'icon' not allowed", base.replace("</head>", '<link rel="icon" href="/ui/assets/index-AbC1.css"></head>'), []),
            ("link rel 'preload' not allowed", base.replace('rel="modulepreload"', 'rel="preload"'), []),
            ("link rel '' not allowed", base.replace("</head>", '<link href="/ui/assets/index-AbC1.css"></head>'), []),
            ("link rel 'stylesheet modulepreload' not allowed", base.replace('rel="modulepreload"', 'rel="stylesheet modulepreload"'), []),
            ("link without href", base.replace("</head>", '<link rel="stylesheet"></head>'), []),
            ("link reference '/assets/index-AbC1.css' is not a /ui/assets/ file",
             base.replace('href="/ui/assets/index-AbC1.css"', 'href="/assets/index-AbC1.css"'), []),
            ("link reference 'http://x/y.css' is not a /ui/assets/ file",
             base.replace('href="/ui/assets/index-AbC1.css"', 'href="http://x/y.css"'), []),
            ("link reference '/ui/assets/gone-Zz.css' does not exist",
             base.replace("index-AbC1.css", "gone-Zz.css"), []),
            ("link reference '/ui/assets/vendor-Nope.js' does not exist",
             base.replace("vendor-AbC1.js", "vendor-Nope.js"), []),
            ("foreign reference img src", base.replace("</body>", '<img src="/ui/assets/index-AbC1.css"></body>'), []),
            ("foreign reference a href", base.replace("</body>", '<a href="/ui/assets/index-AbC1.js">x</a></body>'), []),
            ("foreign reference iframe src", base.replace("</body>", '<iframe src="//evil"></iframe></body>'), []),
            ("foreign reference base href", base.replace("<head>", '<head><base href="//evil/">'), []),
            ("foreign reference form action", base.replace("</body>", '<form action="//x"></form></body>'), []),
        ]
        for needle, text, _ in cases:
            with self.subTest(needle=needle, text=text[:0] or needle):
                self.put(self.static("index.html"), text)
                self.only(self.c.check_html, f"{self.static('index.html')}: {needle}")
        self.drop(self.static("index.html"))
        self.assertEqual(self.c.check_html(self.root), [self.static("index.html: missing")])

    def test_r31_a_font_reference_in_html_is_rejected(self):
        """Plan review 1 finding 7: `check_html` keeps a JS/CSS-only pattern, so the widened asset shape
        cannot smuggle a font into a script or modulepreload reference."""
        font = "/ui/assets/ibm-plex-sans-latin-400-normal-AbC1.woff2"
        cases = [(self.BUILT_HTML.replace("</head>",
                                          f'<link rel="modulepreload" crossorigin href="{font}"></head>'), "link"),
                 (self.BUILT_HTML.replace('src="/ui/assets/index-AbC1.js"', f'src="{font}"'), "script")]
        for html, kind in cases:
            with self.subTest(kind=kind):
                self.put(self.static("index.html"), html)
                self.only(self.c.check_html, f"{kind} reference {font!r} is not a /ui/assets/ file")
        self.put(self.static("index.html"), self.BUILT_HTML)
        self.assertEqual(self.c.check_html(self.root), [])

    def test_link_kinds_and_crossorigin_are_allowed(self):
        html = self.BUILT_HTML.replace(" crossorigin", "").replace('rel="stylesheet"', 'rel="STYLESHEET"')
        self.put(self.static("index.html"), html)
        self.assertEqual(self.c.check_html(self.root), [])
        self.put(self.static("index.html"), self.BUILT_HTML.replace("crossorigin", 'crossorigin="anonymous"'))
        self.assertEqual(self.c.check_html(self.root), [])
        self.put(self.static("index.html"), self.BUILT_HTML.replace("<link", "<link ").replace(" crossorigin>", ">"))
        self.assertEqual(self.c.check_html(self.root), [])

    def test_html_without_links_and_comment_script_ignored(self):
        html = ('<!doctype html><!-- <script>evil()</script> --><html><head>'
                '<script type="module" src="/ui/assets/index-AbC1.js"></script></head><body></body></html>')
        self.put(self.static("index.html"), html)
        self.assertEqual(self.c.check_html(self.root), [])

    def test_asset_reference_symlink_does_not_count_as_existing(self):
        real = os.path.join(self._tmp.name, "real.css")
        with open(real, "w") as f:
            f.write("a{}")
        self.drop(self.static("assets/index-AbC1.css"))
        os.symlink(real, self.path(self.static("assets/index-AbC1.css")))
        self.only(self.c.check_html, "link reference '/ui/assets/index-AbC1.css' does not exist")
        self.drop(self.static("assets/index-AbC1.css"))
        os.makedirs(self.path(self.static("assets/index-AbC1.css")))
        self.only(self.c.check_html, "link reference '/ui/assets/index-AbC1.css' does not exist")

    def test_html_check_reports_unclosed_attribute_values_as_missing_script(self):
        self.put(self.static("index.html"), "<html></html>")
        self.assertEqual(self.c.check_html(self.root),
                         [self.static("index.html: need exactly one external script and no other script")])


class TestUiTypes(unittest.TestCase):
    """R3 Task 6 (R8, AC9): `scripts/ui_types.py` maps the registry schemas to TypeScript."""

    def setUp(self):
        from scripts import ui_types
        self.g = ui_types
        self.root = os.path.dirname(os.path.dirname(os.path.abspath(ui_types.__file__)))

    def block(self, schema, op="health", name="HealthOutput"):
        return self.g.declaration(name, schema, op)

    def test_generated_file_equals_the_committed_bytes_and_two_runs_agree(self):
        once = self.g.render()
        self.assertEqual(once, self.g.render())
        with open(os.path.join(self.root, "ui", "src", "api-types.ts"), encoding="utf-8") as f:
            self.assertEqual(f.read(), once)

    def test_module_shape_names_order_and_header(self):
        out = self.g.render()
        self.assertEqual(out.splitlines()[0], "// generated by scripts/ui_types.py; do not edit")
        self.assertEqual(out.splitlines()[1], "")
        self.assertNotRegex(out, r"\bany\b")  # the generator never emits `any`
        names = re.findall(r"^export (?:interface|type) (\w+)", out, re.M)
        self.assertEqual(names, sorted(names))
        self.assertEqual(sorted(names), sorted(f"{op}{side}" for op in
                         ("Health", "Inbox", "Runs", "Status", "Competence") for side in ("Input", "Output")))
        self.assertIn("export interface HealthOutput {", out)
        self.assertIn("export type HealthInput = Record<string, never>;", out)
        self.assertIn("export interface StatusOutput {", out)
        self.assertIn("export interface CompetenceOutput {", out)
        self.assertIn("export interface InboxOutput {", out)
        # R3.1 Task 3: the nullable party-kind enum and the new hidden count, as generated literals.
        self.assertIn("export interface InboxInput {\n  older_than_days?: number;\n}", out)
        self.assertIn('sender_kind: null | "seat" | "session";', out)
        self.assertIn('recipient_kind: null | "seat" | "session";', out)
        self.assertIn("unanswered: { hidden_old: number;", out)
        self.assertEqual(out.count('sender_kind: null | "seat" | "session";'), 2)  # verdict and unanswered
        self.assertEqual(out.count('recipient_kind: null | "seat" | "session";'), 2)
        self.assertNotIn("requester_kind", out)
        self.assertIn("export interface RunsOutput {", out)
        self.assertIn('kind: "block" | "pending";', out)  # enum literal union, sorted
        self.assertIn("sessions: ({ actor: string | null;", out)
        # R3.1 Task 4 (R4): the configured actor list beside the unchanged evidence rows.
        self.assertIn("actors: ({ id: string; model: string | null; name: string })[];", out)
        self.assertIn("export interface CompetenceOutput {\n  actors: ", out)
        self.assertEqual(out.count('rows: ({ actor: string; age_days: number | null;'), 1)

    def test_health_schema_keeps_required_and_additional_properties(self):
        self.assertEqual(self.block(self.g.registry.get("health").output), """export interface HealthOutput {
  api_version: number;
  events_max_id: number;
  ok: boolean;
}""")
        self.assertEqual(self.block(self.g.registry.get("status").input, name="StatusInput"),
                         "export interface StatusInput {\n  all_sessions?: boolean;\n"
                         "  dead_older_than_days?: number;\n}")

    def test_every_mapping_row(self):
        schema = {"type": "object", "required": ["count", "kind", "closed"], "additionalProperties": False,
                  "properties": {
                      "count": {"type": "integer"}, "label": {"type": ["string", "null"]},
                      "kind": {"type": "string", "enum": ["b", "a"]},
                      "closed": {"type": "object", "additionalProperties": False, "required": ["x"],
                                 "properties": {"x": {"type": "number"}}},
                      "open": {"type": "object", "required": ["y"], "properties": {"y": {"type": "boolean"}}},
                      "explicit": {"type": "object", "additionalProperties": True,
                                   "properties": {"z": {"type": "string"}}},
                      "bare": {"type": "object"},
                      "bare_closed": {"type": "object", "additionalProperties": False},
                      "rows": {"type": "array", "items": {"type": ["string", "null"]}},
                      "grid": {"type": "array", "items": {"type": "array", "items": {"type": "integer"}}},
                      "flag": {"type": "boolean"}, "nothing": {"type": "null"}}}
        self.assertEqual(self.block(schema), """export interface HealthOutput {
  bare?: Record<string, unknown>;
  bare_closed?: Record<string, never>;
  closed: { x: number };
  count: number;
  explicit?: { z?: string; [key: string]: unknown };
  flag?: boolean;
  grid?: number[][];
  kind: "a" | "b";
  label?: string | null;
  nothing?: null;
  open?: { y: boolean; [key: string]: unknown };
  rows?: (string | null)[];
}""")

    def test_closed_shape_has_no_index_signature_and_open_shape_has_one(self):
        closed = self.block({"type": "object", "additionalProperties": False,
                            "required": ["a"], "properties": {"a": {"type": "string"}}})
        self.assertEqual(closed, "export interface HealthOutput {\n  a: string;\n}")
        self.assertNotIn("[key: string]", closed)
        for extra in ({}, {"additionalProperties": True}):
            opened = self.block({"type": "object", "required": ["a"],
                                "properties": {"a": {"type": "string"}}, **extra})
            self.assertEqual(opened, "export interface HealthOutput {\n  a: string;\n"
                                     "  [key: string]: unknown;\n}")

    def test_unsupported_keyword_and_schema_object_raise_naming_the_operation(self):
        for bad in ({"type": "string", "format": "date-time"},
                    {"type": "object", "additionalProperties": {"type": "string"}},
                    {"type": "object", "properties": {"a": {"type": "string", "minLength": 1}}}):
            with self.subTest(bad=bad):
                with self.assertRaises(ValueError) as caught:
                    self.block(bad, op="status")
                self.assertIn("status:", str(caught.exception))
        operations = {op: {"input": {"type": "object", "additionalProperties": False},
                           "output": {"type": "string"}}
                      for op in ("health", "status", "inbox", "runs", "competence")}
        operations["health"]["output"] = {"type": "string", "pattern": "x"}
        with self.assertRaises(ValueError) as caught:
            self.g.render({"operations": operations})
        self.assertIn("health:", str(caught.exception))

    def test_render_rejects_missing_operations_and_never_emits_any(self):
        with self.assertRaises(ValueError):
            self.g.render({"operations": {}})
        with self.assertRaises(ValueError):
            self.g.render({"operations": {op: {"input": {"type": "object", "additionalProperties": False},
                                               "output": {"type": "string"}}
                                          for op in ("health", "status", "inbox", "runs")}})
        with self.assertRaises(ValueError):
            self.g.render({})
        self.assertNotRegex(self.g.render(), r"\bany\b")

    def test_cli_prints_the_module(self):
        import subprocess, sys
        script = os.path.join(self.root, "scripts", "ui_types.py")
        r = subprocess.run([sys.executable, script], capture_output=True, text=True,
                           cwd=os.path.join(self.root, "tests"))
        self.assertEqual(r.returncode, 0)
        self.assertEqual(r.stdout, self.g.render())


if __name__ == "__main__":
    unittest.main()
