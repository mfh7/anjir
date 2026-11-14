#!/usr/bin/env python3
"""R3 Task 8: build and security guards for the web UI (spec R8, R9; AC9, AC10).

`python3 scripts/ui_checks.py --root DIR` runs every guard on the tree under DIR (`ui/` sources and
`anjirlib/ui/static/` build) and prints one `path: problem` line per violation. Exit 0 = clean (prints
`ok`), 1 = violations. A missing source, config or build file is a violation; nothing is skipped.

Python stdlib only: no Node, no browser, no YAML library. `ui/tsconfig.json` is strict JSON and is read
with `json.loads`; `ui/pnpm-lock.yaml` is matched by the lines of its `importers` block. Every helper
takes the root directory; nothing here touches a fixed live path or modifies the tree.
"""
import argparse
import json
import os
import re
import sys
from html.parser import HTMLParser

STATIC_REL = "anjirlib/ui/static"

# R6 (R3.1): the exact direct package sets and locked versions; build tools stay in devDependencies and every
# transitive lock entry below them is free.
DEPENDENCIES = ("@fontsource/ibm-plex-mono", "@fontsource/ibm-plex-sans", "@radix-ui/react-collapsible",
                "@radix-ui/react-select", "@radix-ui/react-separator", "@radix-ui/react-slot",
                "@radix-ui/react-toggle", "@radix-ui/react-toggle-group", "class-variance-authority", "clsx",
                "react", "react-dom", "tailwind-merge")
DEV_DEPENDENCIES = ("@tailwindcss/vite", "@types/react", "@types/react-dom", "@vitejs/plugin-react", "tailwindcss",
                    "typescript", "vite")
SCRIPTS = {"build": "tsc --noEmit && vite build", "dev": "vite", "test": "node --test 'test/*.test.ts'"}
LOCKED = {"@fontsource/ibm-plex-mono": "5.3.0", "@fontsource/ibm-plex-sans": "5.3.0",
          "@radix-ui/react-collapsible": "1.2.1", "@radix-ui/react-select": "2.4.1",
          "@radix-ui/react-separator": "1.2.0", "@radix-ui/react-slot": "1.5.0",
          "@radix-ui/react-toggle": "1.2.1", "@radix-ui/react-toggle-group": "1.2.1",
          "@tailwindcss/vite": "4.3.4", "@types/react": "19.3.0", "@types/react-dom": "19.3.0",
          "@vitejs/plugin-react": "6.1.2", "class-variance-authority": "0.7.1", "clsx": "2.1.1",
          "react": "19.3.1", "react-dom": "19.3.1", "tailwind-merge": "3.7.0", "tailwindcss": "4.3.4",
          "typescript": "7.0.2", "vite": "8.3.5"}
EXTRA_PACKAGE_KEYS = ("peerDependencies", "optionalDependencies", "bundledDependencies", "overrides",
                      "resolutions", "pnpm")
COMPILER_OPTIONS = {"target": "ES2022", "module": "ESNext", "moduleResolution": "bundler",
                    "lib": ["ES2022", "DOM", "DOM.Iterable"], "types": ["vite/client"], "strict": True,
                    "noEmit": True, "jsx": "react-jsx", "allowImportingTsExtensions": True,
                    "erasableSyntaxOnly": True, "noUncheckedSideEffectImports": True}
TSCONFIG = {"compilerOptions": COMPILER_OPTIONS, "include": ["src"]}
REQUIRED_FILES = ("ui/package.json", "ui/pnpm-lock.yaml", "ui/tsconfig.json", "ui/vite.config.ts",
                  "ui/index.html", "ui/src/main.tsx", "ui/src/fonts.css")
FORBIDDEN_FILES = ("ui/public", "ui/components.json")  # R6: no shadcn config, no Vite public directory
ASSET_RE = re.compile(r"[A-Za-z0-9][A-Za-z0-9_-]*\.(js|css|woff2)")  # same shape as http.py ASSET_RE
VENDOR_RE = re.compile(r"vendor-[A-Za-z0-9_-]+\.js")
# R7: the five faces are identified, not merely counted. The spike's emitted names fit this shape.
FONT_RE = re.compile(r"ibm-plex-(sans-latin-(400|500|600)|mono-latin-(400|500))-normal-[A-Za-z0-9_-]+\.woff2")
FONT_FACES = ("ibm-plex-sans-latin-400", "ibm-plex-sans-latin-500", "ibm-plex-sans-latin-600",
              "ibm-plex-mono-latin-400", "ibm-plex-mono-latin-500")
# R7/m6: every built-CSS `url(` names one existing local woff2 font; references in HTML stay JS/CSS only.
ASSET_PREFIX = "/ui/assets/"
HTML_REF_RE = re.compile(r"[A-Za-z0-9][A-Za-z0-9_-]*\.(js|css)")
CSS_URL_RE = re.compile(r"url\(\s*(?P<target>[^)]*?)\s*\)", re.I)
CSS_URL_OPEN_RE = re.compile(r"url\(", re.I)  # CSS closes an unterminated `url(` at end of file
CSS_ESCAPE_RE = re.compile(r"\\")  # minified Tailwind and fontsource output has no CSS escape
IMAGE_SET_STR_RE = re.compile(r"image-set\([^)]*['\"]", re.I)  # a quoted image-set URL is not a `url(` token
CSS_IMPORT_RE = re.compile(r"@import\b", re.I)
SCHEME_RE = re.compile(r"[A-Za-z][A-Za-z0-9+.-]*:")

# R9 (a): source files and app chunks; (b): the vendor chunk (React's own innerHTML names are allowed there)
FORBIDDEN_APP = ("dangerouslySetInnerHTML", "innerHTML", "outerHTML", "insertAdjacentHTML",
                 "createContextualFragment", "DOMParser", "document.write", "eval(", "new Function")
VENDOR_ALLOWED = ("dangerouslySetInnerHTML", "innerHTML")
FORBIDDEN_VENDOR = tuple(t for t in FORBIDDEN_APP if t not in VENDOR_ALLOWED)
SRC_ATTR_RE = re.compile(r"\b(?:href|src)\s*=(?!=)|srcDoc")
URL_ATTRS = ("href", "src", "srcset", "action", "formaction", "poster", "data")


def _read(path):
    with open(path, "rb") as f:
        return f.read()


def _dup_check(pairs):
    keys = [k for k, _ in pairs]
    if len(keys) != len(set(keys)):
        raise ValueError("duplicate key")
    return dict(pairs)


def _load_json(root, rel, problems):
    """Strict JSON (no comments, no trailing commas, no duplicate keys); None plus a problem on failure."""
    try:
        return json.loads(_read(os.path.join(root, rel)).decode("utf-8"), object_pairs_hook=_dup_check)
    except FileNotFoundError:
        problems.append(f"{rel}: missing")
    except (OSError, ValueError) as e:  # JSONDecodeError and UnicodeDecodeError are ValueErrors
        problems.append(f"{rel}: not strict JSON ({type(e).__name__})")
    return None


def _canon(value):
    return json.dumps(value, sort_keys=True)  # type-strict: True != 1


def check_files(root):
    """Required page source and config exist; no `ui/public/` and no `ui/components.json`."""
    problems = []
    for rel in REQUIRED_FILES:
        if not os.path.isfile(os.path.join(root, rel)):
            problems.append(f"{rel}: missing")
    for rel in FORBIDDEN_FILES:
        if os.path.lexists(os.path.join(root, rel)):
            problems.append(f"{rel}: must not exist")
    return problems


def check_package(root):
    """R8: dependency, devDependency and script sets of `ui/package.json`."""
    problems = []
    pkg = _load_json(root, "ui/package.json", problems)
    if pkg is None:
        return problems
    if not isinstance(pkg, dict):
        return ["ui/package.json: not an object"]
    for key, want in (("dependencies", DEPENDENCIES), ("devDependencies", DEV_DEPENDENCIES)):
        got = pkg.get(key)
        if not isinstance(got, dict) or sorted(got) != sorted(want):
            problems.append(f"ui/package.json: {key} must be exactly {', '.join(sorted(want))}")
        elif not all(isinstance(v, str) for v in got.values()):
            problems.append(f"ui/package.json: {key} specifiers must be strings")
    if _canon(pkg.get("scripts")) != _canon(SCRIPTS):
        problems.append("ui/package.json: scripts must be exactly build, dev and test as in R8")
    for key in EXTRA_PACKAGE_KEYS:
        if key in pkg:
            problems.append(f"ui/package.json: {key} is not allowed")
    return problems


def parse_importers(text):
    """The `importers:` block of pnpm-lock.yaml as {importer: {section: {name: {specifier, version}}}}.
    Matched line by line (2/4/6/8-space indents); any other line shape in the block is returned in the
    second value as an unparsed line."""
    result, bad = {}, []
    lines = text.splitlines()
    try:
        start = lines.index("importers:") + 1
    except ValueError:
        return None, bad
    importer = section = name = None
    for line in lines[start:]:
        if not line.strip():
            continue
        if not line.startswith(" "):
            break
        m = re.fullmatch(r"( *)(.*)", line)
        indent, body = len(m.group(1)), m.group(2).rstrip()
        key = re.fullmatch(r"('[^']*'|[^\s:']+):", body)
        kv = re.fullmatch(r"(specifier|version): ('[^']*'|\S+)", body)
        unq = lambda s: s[1:-1] if s.startswith("'") else s
        if indent == 2 and key:
            importer, section, name = unq(key.group(1)), None, None
            result[importer] = {}
        elif indent == 4 and key and importer is not None and unq(key.group(1)) in ("dependencies", "devDependencies"):
            section, name = unq(key.group(1)), None
            result[importer][section] = {}
        elif indent == 6 and key and section is not None:
            name = unq(key.group(1))
            result[importer][section][name] = {}
        elif indent == 8 and kv and name is not None:
            result[importer][section][name][kv.group(1)] = unq(kv.group(2))
        else:
            bad.append(line)
    return result, bad


def check_lock(root):
    """R8: `ui/pnpm-lock.yaml` fixes the locked versions, with the same specifiers as `ui/package.json`."""
    problems = []
    try:
        text = _read(os.path.join(root, "ui/pnpm-lock.yaml")).decode("utf-8")
    except FileNotFoundError:
        return ["ui/pnpm-lock.yaml: missing"]
    except (OSError, ValueError):
        return ["ui/pnpm-lock.yaml: unreadable"]
    importers, bad = parse_importers(text)
    if importers is None:
        return ["ui/pnpm-lock.yaml: no importers block"]
    for line in bad:
        problems.append(f"ui/pnpm-lock.yaml: unexpected importers line {line.strip()!r}")
    if sorted(importers) != ["."]:
        problems.append("ui/pnpm-lock.yaml: importers must hold exactly the root importer '.'")
        return problems
    root_imp = importers["."]
    pkg = {}
    try:
        pkg = json.loads(_read(os.path.join(root, "ui/package.json")).decode("utf-8"))
        if not isinstance(pkg, dict):
            pkg = {}
    except (OSError, ValueError):
        pass  # reported by check_package
    for section, want in (("dependencies", DEPENDENCIES), ("devDependencies", DEV_DEPENDENCIES)):
        got = root_imp.get(section)
        if got is None or sorted(got) != sorted(want):
            problems.append(f"ui/pnpm-lock.yaml: {section} must be exactly {', '.join(sorted(want))}")
            continue
        for pname in want:
            entry = got[pname]
            version = entry.get("version", "").split("(")[0]
            if version != LOCKED[pname]:
                problems.append(f"ui/pnpm-lock.yaml: {pname} must lock {LOCKED[pname]}, found {version or 'none'}")
            spec = (pkg.get(section) or {}).get(pname) if isinstance(pkg.get(section), dict) else None
            if spec is not None and entry.get("specifier") != spec:
                problems.append(f"ui/pnpm-lock.yaml: {pname} specifier differs from ui/package.json")
    return problems


def check_tsconfig(root):
    """R8: the exhaustive compiler-option contract of `ui/tsconfig.json`."""
    problems = []
    cfg = _load_json(root, "ui/tsconfig.json", problems)
    if cfg is None:
        return problems
    if not isinstance(cfg, dict):
        return ["ui/tsconfig.json: not an object"]
    opts = cfg.get("compilerOptions")
    if not isinstance(opts, dict):
        problems.append("ui/tsconfig.json: compilerOptions missing")
    else:
        for k in sorted(set(COMPILER_OPTIONS) | set(opts)):
            if k not in opts:
                problems.append(f"ui/tsconfig.json: compilerOptions.{k} missing")
            elif k not in COMPILER_OPTIONS:
                problems.append(f"ui/tsconfig.json: compilerOptions.{k} not allowed")
            elif _canon(opts[k]) != _canon(COMPILER_OPTIONS[k]):
                problems.append(f"ui/tsconfig.json: compilerOptions.{k} must be {_canon(COMPILER_OPTIONS[k])}")
    if _canon(cfg.get("include")) != _canon(TSCONFIG["include"]):
        problems.append('ui/tsconfig.json: include must be ["src"]')
    for k in sorted(set(cfg) - set(TSCONFIG)):
        problems.append(f"ui/tsconfig.json: top-level {k} not allowed")
    return problems


def check_static_set(root):
    """R7: `anjirlib/ui/static/` holds exactly `index.html` and `assets/` with the app chunk(s), exactly one
    vendor chunk, at most one stylesheet and exactly the five named latin normal font faces. Fonts have their
    own branch and are never counted as app JS; every non-vendor `.js` chunk (the spike's
    `rolldown-runtime-*.js` included) is an app chunk. Review 1 m4: each face must also start with `wOF2`."""
    problems = []
    static = os.path.join(root, STATIC_REL)
    if not os.path.isdir(static):
        return [f"{STATIC_REL}: missing"]
    for name in sorted(os.listdir(static)):
        if name not in ("index.html", "assets"):
            problems.append(f"{STATIC_REL}/{name}: unexpected file")
    index = os.path.join(static, "index.html")
    if os.path.islink(index) or not os.path.isfile(index):
        problems.append(f"{STATIC_REL}/index.html: missing")
    assets = os.path.join(static, "assets")
    if os.path.islink(assets) or not os.path.isdir(assets):
        problems.append(f"{STATIC_REL}/assets: missing")
        return problems
    app = vendor = css = fonts = 0
    faces = {}
    for name in sorted(os.listdir(assets)):
        rel = f"{STATIC_REL}/assets/{name}"
        full = os.path.join(assets, name)
        if os.path.islink(full) or not os.path.isfile(full) or not ASSET_RE.fullmatch(name):
            problems.append(f"{rel}: unexpected file")
        elif name.endswith(".css"):
            css += 1
        elif name.endswith(".woff2"):
            fonts += 1
            m = FONT_RE.fullmatch(name)
            if not m:
                problems.append(f"{rel}: is not one of the five faces ({', '.join(FONT_FACES)})")
            else:
                face = name[:len("ibm-plex-") + len(m.group(1))]
                faces[face] = faces.get(face, 0) + 1
                try:
                    magic = _read(full)[:4]
                except OSError:
                    magic = b""
                if magic != b"wOF2":  # review 1 m4: R7 says regular woff2 files
                    problems.append(f"{rel}: is not a woff2 file")
        elif VENDOR_RE.fullmatch(name):
            vendor += 1
        else:
            app += 1
    if app < 1:
        problems.append(f"{STATIC_REL}/assets: no app .js chunk")
    if vendor != 1:
        problems.append(f"{STATIC_REL}/assets: need exactly one vendor-*.js chunk, found {vendor}")
    if css > 1:
        problems.append(f"{STATIC_REL}/assets: at most one .css file, found {css}")
    if fonts != len(FONT_FACES):
        problems.append(f"{STATIC_REL}/assets: need exactly five .woff2 fonts, found {fonts}")
    for face in FONT_FACES:
        if faces.get(face, 0) > 1:
            problems.append(f"{STATIC_REL}/assets: font face {face} appears {faces[face]} times")
    return problems


def check_vite_config(root):
    """R6/R7: the local Tailwind Vite plugin and `assetsInlineLimit: 0`, with no `resolve.alias`.
    Review 1 m3: the alias word is banned anywhere in the comment-stripped code (so a quoted key and a
    shorthand `{ alias }` are caught) and the limit must be the literal `0` followed by `,`, `}` or a newline."""
    problems = []
    try:
        text = _read(os.path.join(root, "ui/vite.config.ts")).decode("utf-8", "replace")
    except FileNotFoundError:
        return ["ui/vite.config.ts: missing"]
    except OSError:
        return ["ui/vite.config.ts: unreadable"]
    code = re.sub(r"/\*.*?\*/|//[^\n]*", "", text, flags=re.S)
    if not re.search(r"from\s+['\"]@tailwindcss/vite['\"]", code):
        problems.append("ui/vite.config.ts: the local tailwindcss() plugin is required")
    elif not re.search(r"plugins\s*:\s*\[[^\]]*tailwindcss\s*\(", code):
        problems.append("ui/vite.config.ts: the local tailwindcss() plugin is required")
    if not re.search(r"assetsInlineLimit\s*:\s*0\s*[,}\n]", code):
        problems.append("ui/vite.config.ts: assetsInlineLimit: 0 is required")
    if re.search(r"\balias\b", code):  # a key-only regex misses `"alias":` and a shorthand `{ alias }`
        problems.append("ui/vite.config.ts: resolve.alias is not allowed")
    if re.search(r"@tailwindcss/browser|cdn\.tailwindcss", code):
        problems.append("ui/vite.config.ts: no Tailwind CDN, only the local Vite plugin")
    return problems


def _css_font_target(root, target):
    """Problem text for one `url(...)` target that is not an existing local woff2 font, else None."""
    value = target.strip().strip("'\"").strip()
    if not value or value.startswith("#") or SCHEME_RE.match(value) or value.startswith("//"):
        return f"url({target}) is not a local font asset"
    if value.startswith(ASSET_PREFIX):
        name = value[len(ASSET_PREFIX):]
    elif value.startswith("./"):
        name = value[2:]
    elif "/" not in value:
        name = value  # relative to `assets/`: the emitted CSS sits beside the fonts
    else:
        return f"url({target}) is not a local font asset"
    if not FONT_RE.fullmatch(name):
        return f"url({target}) is not a local woff2 font asset"
    full = os.path.join(root, STATIC_REL, "assets", name)
    if os.path.islink(full) or not os.path.isfile(full):
        return f"url({target}) does not exist"
    return None


def check_css_urls(root):
    """R7/m6: every `url(` in the built CSS is an existing local woff2 font under `/ui/assets/` (or the
    relative equivalent); built CSS has no `@import`, no CSS escape and no quoted `image-set(` URL, and the
    number of `url(` tokens equals the number of closed `url(...)` matches (review 1 m1, m2)."""
    problems = []
    assets = os.path.join(root, STATIC_REL, "assets")
    try:
        names = sorted(os.listdir(assets))
    except OSError:
        return [f"{STATIC_REL}/assets: missing"]
    for name in names:
        if not name.endswith(".css"):
            continue
        rel = f"{STATIC_REL}/assets/{name}"
        try:
            text = _read(os.path.join(assets, name)).decode("utf-8", "replace")
        except OSError:
            problems.append(f"{rel}: unreadable")
            continue
        if CSS_IMPORT_RE.search(text):
            problems.append(f"{rel}: @import not allowed")
        if CSS_ESCAPE_RE.search(text):
            problems.append(f"{rel}: CSS escape not allowed")
        if IMAGE_SET_STR_RE.search(text):
            problems.append(f"{rel}: image-set() with a quoted URL not allowed")
        urls = list(CSS_URL_RE.finditer(text))
        opens = len(CSS_URL_OPEN_RE.findall(text))
        if opens != len(urls):
            problems.append(f"{rel}: unclosed url( ({opens} url(, {len(urls)} closed)")
        for m in urls:
            msg = _css_font_target(root, m.group("target"))
            if msg:
                problems.append(f"{rel}: {msg}")
    return problems


def _hits(data, tokens):
    return [t for t in tokens if t.encode() in data]


def scan_sources(root):
    """R9(a) over `ui/src/**/*.ts(x)` and `ui/index.html`: full forbidden list; for `ui/src` also no
    `href=`, `src=` or `srcDoc` attribute."""
    problems = []
    files = []
    src = os.path.join(root, "ui/src")
    for dirpath, dirnames, filenames in os.walk(src):
        dirnames.sort()
        for d in list(dirnames):
            if os.path.islink(os.path.join(dirpath, d)):
                problems.append(f"{os.path.relpath(os.path.join(dirpath, d), root)}: symlink in source tree")
                dirnames.remove(d)
        for n in sorted(filenames):
            full = os.path.join(dirpath, n)
            if os.path.islink(full):
                problems.append(f"{os.path.relpath(full, root)}: symlink in source tree")
            elif n.endswith((".ts", ".tsx")):
                files.append((full, True))
    files.append((os.path.join(root, "ui/index.html"), False))
    for full, is_src in files:
        rel = os.path.relpath(full, root).replace(os.sep, "/")
        try:
            data = _read(full)
        except OSError:
            problems.append(f"{rel}: " + ("unreadable" if is_src else "missing"))
            continue
        for t in _hits(data, FORBIDDEN_APP):
            problems.append(f"{rel}: forbidden token {t}")
        if is_src:
            text = data.decode("utf-8", "replace")
            for m in SRC_ATTR_RE.finditer(text):
                problems.append(f"{rel}: forbidden attribute {m.group(0).strip()}")
    return problems


def scan_chunks(root):
    """R9(a)/(b) over the built chunks: every app `.js` under `assets/` gets the full list, the
    `vendor-*.js` chunk gets the list minus React's own `innerHTML` names."""
    problems = []
    assets = os.path.join(root, STATIC_REL, "assets")
    try:
        names = sorted(os.listdir(assets))
    except OSError:
        return [f"{STATIC_REL}/assets: missing"]
    for name in names:
        if not name.endswith(".js"):
            continue
        rel = f"{STATIC_REL}/assets/{name}"
        try:
            data = _read(os.path.join(assets, name))
        except OSError:
            problems.append(f"{rel}: unreadable")
            continue
        tokens = FORBIDDEN_VENDOR if VENDOR_RE.fullmatch(name) else FORBIDDEN_APP
        for t in _hits(data, tokens):
            problems.append(f"{rel}: forbidden token {t}")
    return problems


class _Page(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.scripts, self.links, self.styles, self.divs, self.other = [], [], 0, [], []
        self.attrs_bad = []
        self._script = None

    def handle_starttag(self, tag, attrs):
        a = {k: (v if v is not None else "") for k, v in attrs}
        for k in a:
            if k == "style" or k.startswith("on"):
                self.attrs_bad.append(f"{tag} has inline {k}")
        if tag == "script":
            self._script = {"attrs": a, "text": ""}
            self.scripts.append(self._script)
        elif tag == "link":
            self.links.append(a)
        elif tag == "style":
            self.styles += 1
        elif tag == "div":
            self.divs.append(a)
        else:
            for k in URL_ATTRS:
                if k in a:
                    self.other.append(f"{tag} {k}")

    def handle_endtag(self, tag):
        if tag == "script":
            self._script = None

    def handle_data(self, data):
        if self._script is not None:
            self._script["text"] += data


def _parse_page(path):
    page = _Page()
    page.feed(_read(path).decode("utf-8", "replace"))
    page.close()
    return page


def _page_common(page, rel):
    problems = [f"{rel}: {m}" for m in page.attrs_bad]
    if page.styles:
        problems.append(f"{rel}: inline style element")
    for s in page.scripts:
        if s["text"].strip():
            problems.append(f"{rel}: inline script")
    srcs = [s for s in page.scripts if "src" in s["attrs"]]
    if len(page.scripts) != 1 or len(srcs) != 1:
        problems.append(f"{rel}: need exactly one external script and no other script")
    elif srcs[0]["attrs"].get("type") != "module":
        problems.append(f"{rel}: script must be type=module")
    for ref in page.other:
        problems.append(f"{rel}: foreign reference {ref}")
    return problems, srcs


def check_source_html(root):
    """R8: `ui/index.html` is the Vite entry: one `<div id="root">`, one module script `/src/main.tsx`."""
    rel = "ui/index.html"
    try:
        page = _parse_page(os.path.join(root, rel))
    except OSError:
        return [f"{rel}: missing"]
    problems, srcs = _page_common(page, rel)
    if len(srcs) == 1 and srcs[0]["attrs"]["src"] != "/src/main.tsx":
        problems.append(f"{rel}: script src must be /src/main.tsx")
    if sum(1 for d in page.divs if d.get("id") == "root") != 1:
        problems.append(f"{rel}: need exactly one div#root")
    return problems


def _asset_ref(root, value):
    """Problem text for a `/ui/assets/NAME` reference that is foreign or does not exist, else None.
    Plan review 1 finding 7: HTML references stay `.js`/`.css` only, so the widened `ASSET_RE` cannot smuggle a
    font into a script or `modulepreload` reference."""
    if not value.startswith(ASSET_PREFIX) or not HTML_REF_RE.fullmatch(value[len(ASSET_PREFIX):]):
        return f"reference {value!r} is not a /ui/assets/ file"
    full = os.path.join(root, STATIC_REL, "assets", value[len(ASSET_PREFIX):])
    if os.path.islink(full) or not os.path.isfile(full):
        return f"reference {value!r} does not exist"
    return None


def check_html(root):
    """R9(c) over the built `index.html`: no inline script or style; one module script; links only
    stylesheet or modulepreload; every reference an existing `/ui/assets/` file. `crossorigin` is allowed."""
    rel = f"{STATIC_REL}/index.html"
    try:
        page = _parse_page(os.path.join(root, rel))
    except OSError:
        return [f"{rel}: missing"]
    problems, srcs = _page_common(page, rel)
    if len(srcs) == 1:
        msg = _asset_ref(root, srcs[0]["attrs"]["src"])
        if msg:
            problems.append(f"{rel}: script {msg}")
    for link in page.links:
        kind = link.get("rel", "").strip().lower()
        if kind not in ("stylesheet", "modulepreload"):
            problems.append(f"{rel}: link rel {kind!r} not allowed")
        if "href" not in link:
            problems.append(f"{rel}: link without href")
            continue
        msg = _asset_ref(root, link["href"])
        if msg:
            problems.append(f"{rel}: link {msg}")
    return problems


def run_all(root):
    """Every guard; the list of `path: problem` lines (empty = clean)."""
    problems = []
    for check in (check_files, check_package, check_lock, check_tsconfig, check_vite_config, check_source_html,
                  scan_sources, check_static_set, check_css_urls, scan_chunks, check_html):
        problems.extend(check(root))
    return list(dict.fromkeys(problems))  # one line per distinct violation


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--root", default=os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
    args = ap.parse_args(argv)
    problems = run_all(args.root)
    for p in problems:
        print(p)
    if not problems:
        print("ok")
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main())
