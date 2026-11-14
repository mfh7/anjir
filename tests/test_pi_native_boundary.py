"""PI-N1 Task 2 (AC1) and Task 10 (AC3): the static boundary of the Pi-native operation transport.

The one-request JSON CLI publishes exactly the ten allow-listed registry operations, takes its schemas from
the live registry that `anjir serve --schema` prints (no second schema document), resolves the caller
identity in Python only, and the Pi extension holds none of the named domain stores: seat/occupancy, verdict
adjudication, handover state, configuration truth, or the ledger/SQL. Task 10 adds the transport side of the
same boundary: deferred registry tools and `/anjir-refresh` are thin source-visible wiring. Every assertion
here is a static or source assertion; it is never proof of TypeScript runtime behavior (Task 11 owns the
live extension proof).
"""
from support import *  # noqa: F401,F403  shared imports, fixtures and fakes
import ast
import json
import re
import anjirlib.api.http  # noqa: F401  registers every operation, exactly as `anjir serve --schema` does
import anjirlib.api.registry as registry
import anjirlib.cli.operation as operation

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
OPERATION_MODULE = os.path.join(ROOT, "anjirlib", "cli", "operation.py")
EXTENSION = os.path.join(ROOT, "pi-extension", "anjir.ts")

ALLOWED_READS = ("health", "roster", "sessions", "whoami", "handoffs_list")
ALLOWED_WRITES = ("wrap", "claim", "handover_offer", "handover_accept", "handover_cancel")
# Known registry operations that PI-N1 must not expose as tools: registration stays the extension's
# `anjir register --harness pi` command, `send` stays Claude-only, and the configuration read is not a tool.
NOT_ALLOWED = ("register", "send", "config_show")
# AC1's named no-domain-logic list: a source word that names an independent seat/occupancy, verdict,
# handover, configuration or ledger/SQL store in the extension would duplicate Python's authority.
PROHIBITED_STORES = {
    "seat/occupancy": (r"\bseat", r"occupanc"),
    "verdict adjudication": (r"\bverdict", r"\bblocking\b"),
    "handover state": (r"\bhandover\b",),
    "configuration truth": (r"\broster\b", r"config\.db", r"\bconfig_store\b"),
    "ledger/SQL": (r"\bsqlite", r"\bledger\b", r"\bPRAGMA\b", r"\bSELECT\b", r"\bINSERT\b", r"\bUPDATE\b",
                   r"\bDELETE\b", r"\bCREATE\s+TABLE\b"),
}
# A second, hand-written schema document in the edge would let the extension and Python disagree.
SCHEMA_LITERALS = ('"additionalProperties"', "'additionalProperties'", '"$schema"', '"required"',
                   '"type": "object"', "'$schema'")
# Task 10: the same rule for the TypeScript transport -- every schema keyword comes from the served document.
SCHEMA_TOKENS = (r"additionalProperties", r'"properties"', r'"required"', r'"\$schema"', r'"enum"')
# One double-quoted string element of a TypeScript array literal. The allow-list exemption below matches
# only declarations built from these; a nonliteral list expression is rejected, never mined for strings.
ALLOW_ENTRY = r'"(?:[^"\\\n]|\\.)*"'
SETTINGS = os.path.join(ROOT, ".pi", "settings.json")


class TestPiNativeBoundary(Base):
    """R1/R2 (AC1): exact allow-lists, registry-generated schemas, Python-only identity dispatch and the
    extension's named prohibited stores, asserted from source only."""

    def read(self, path):
        with open(path, encoding="utf-8") as handle:
            return handle.read()

    def test_boundary(self):
        """The allow-lists are exact, the schema is the live registry's, identity is resolved only by
        `identity.from_env(conn, env)`, and `pi-extension/anjir.ts` names no independent domain store.
        """
        source = self.read(OPERATION_MODULE)
        with self.subTest(clause="exact-allow-lists"):
            self.assertEqual(operation.ALLOWED_READS, ALLOWED_READS)
            self.assertEqual(operation.ALLOWED_WRITES, ALLOWED_WRITES)
            self.assertEqual(operation.ALLOWED_READS + operation.ALLOWED_WRITES,
                             ("health", "roster", "sessions", "whoami", "handoffs_list", "wrap", "claim",
                              "handover_offer", "handover_accept", "handover_cancel"))
        with self.subTest(clause="registry-generated-schema"):
            schema = registry.schema()
            self.assertEqual(schema["api_version"], registry.API_VERSION)
            operations = schema["operations"]
            # R3 (Tasks 2-3) adds read operations the Pi allow-list does not expose; the exact set stays pinned.
            self.assertEqual(sorted(operations),
                             ["claim", "competence", "config_show", "handoffs_list", "handover_accept",
                              "handover_cancel", "handover_offer", "health", "inbox", "register", "roster", "runs",
                              "send", "sessions", "status", "whoami", "wrap"])
            for name in ALLOWED_READS:
                self.assertEqual(operations[name]["kind"], registry.READ)
            for name in ALLOWED_WRITES:
                self.assertEqual(operations[name]["kind"], registry.WRITE)
            for name in NOT_ALLOWED:
                self.assertIn(name, operations)  # known to the registry ...
                self.assertNotIn(name, operation.ALLOWED_READS + operation.ALLOWED_WRITES)  # ... not exposed
            tree = ast.parse(source)
            attributes = {node.attr for node in ast.walk(tree) if isinstance(node, ast.Attribute)}
            self.assertLessEqual({"API_VERSION", "check", "call", "get"}, attributes)
            imported = [alias.name for node in ast.walk(tree) if isinstance(node, ast.Import)
                        for alias in node.names]
            self.assertTrue([name for name in imported if name.startswith("anjirlib.api")],
                            imported)  # the same registration package `serve --schema` initializes
            for literal in SCHEMA_LITERALS:
                self.assertNotIn(literal, source)  # no second schema document in the edge
        with self.subTest(clause="python-only-identity"):
            tree = ast.parse(source)
            calls = [node for node in ast.walk(tree) if isinstance(node, ast.Call)
                     and isinstance(node.func, ast.Attribute) and node.func.attr == "from_env"]
            self.assertEqual(len(calls), 1, "identity is resolved once, at the edge")
            self.assertEqual(calls[0].func.value.id, "identity")
            self.assertEqual(len(calls[0].args), 2)  # (conn, env), never a request-supplied identity
            self.assertEqual([keyword.arg for keyword in calls[0].keywords], [])
            self.assertNotIn("subprocess", source)  # the edge spawns nothing
            extension = self.read(EXTENSION)
            self.assertNotIn("from_env", extension)
            self.assertNotIn("principal", extension)
        with self.subTest(clause="no-typescript-domain-store"):
            # The exact allow-list must name the `roster` operation (asserted equal to Python's list above);
            # it declares no store access, so the store scan applies to the rest of the file.
            extension = self.without_allow_lists(self.read(EXTENSION))
            for store, patterns in PROHIBITED_STORES.items():
                for pattern in patterns:
                    self.assertIsNone(re.search(pattern, extension),
                                      f"{store}: {pattern!r} appears in pi-extension/anjir.ts")
        with self.subTest(clause="allow-list-exemption-is-narrow"):
            # R2 regression: code appended to the ALLOWED_READS line must stay visible to the store scan.
            # Only the exact validated declaration is exempt, never the rest of the physical line.
            source = self.read(EXTENSION)
            line = next(item for item in source.splitlines()
                        if item.lstrip().startswith("const ALLOWED_READS = ["))
            mutated = source.replace(line, line + " const roster = [];", 1)
            self.assertIn(" const roster = [];", mutated)
            self.assertIsNotNone(re.search(r"\broster\b", self.without_allow_lists(mutated)),
                                 "code appended to the allow-list line must stay visible to the store scan")
            # a nonliteral list expression is rejected, never mined for quoted substrings
            nonliteral = source.replace(
                line, line.replace('"handoffs_list"];', '"handoffs_list"].concat(["roster"]);'), 1)
            self.assertNotEqual(nonliteral, source)
            with self.assertRaises(AssertionError):
                self.without_allow_lists(nonliteral)
            with self.assertRaises(AssertionError):
                self.ts_list(nonliteral, "ALLOWED_READS")

    def allow_declarations(self, source, name):
        """Every `const NAME = ["...", ...];` declaration whose body is only comma-separated entries.

        A nonliteral list expression (`.concat(...)`, a spread, a variable, ...) does not match, so it is
        rejected rather than mined for quoted substrings.
        """
        return list(re.finditer(r'const %s = \[((?:%s(?:\s*,\s*%s)*\s*,?)?)\];'
                                % (name, ALLOW_ENTRY, ALLOW_ENTRY), source))

    def without_allow_lists(self, source):
        """The source with ONLY the two validated allow-list declarations removed.

        Each declaration must consist solely of double-quoted string entries separated by commas and its
        entries must equal Python's tuple; only the declaration span through its first `;` is removed, so
        code after it on the same physical line stays visible to every scan.
        """
        spans = []
        for name, expected in (("ALLOWED_READS", operation.ALLOWED_READS),
                               ("ALLOWED_WRITES", operation.ALLOWED_WRITES)):
            matches = self.allow_declarations(source, name)
            self.assertEqual(len(matches), 1, f"no single literal `const {name} = [...]` declaration")
            entries = tuple(re.findall(r'"((?:[^"\\\n]|\\.)*)"', matches[0].group(1)))
            self.assertEqual(entries, expected)
            spans.append(matches[0].span())
        kept, start = [], 0
        for span_start, span_end in sorted(spans):
            kept.append(source[start:span_start])
            start = span_end
        kept.append(source[start:])
        return "".join(kept)

    def loader_source(self, extension):
        """The `loadOperationTools` definition through its closing brace."""
        loader = extension[extension.index("const loadOperationTools"):]
        return loader[:loader.index("\n  };")]

    def ts_list(self, source, name):
        """The string entries of the extension's one literal `const NAME = ["...", ...]` allow-list."""
        matches = self.allow_declarations(source, name)
        self.assertEqual(len(matches), 1, f"no single literal `const {name} = [...]` in pi-extension/anjir.ts")
        return tuple(re.findall(r'"((?:[^"\\\n]|\\.)*)"', matches[0].group(1)))

    def test_transport_source(self):
        """Task 10 (R1/R2/R4, AC3): the extension is a thin, deferred registry transport -- source only.

        The allow-list is exact and excludes `register`/`send`; every tool parameter and output schema is the
        served registry document's (wrapped, never hand-built); exactly one TUI-guarded
        `anjir serve --schema` fetch registers tools, so print/json/rpc fetch nothing, register nothing and
        show no tools-unavailable notice; a tool call is one child with one request and no retry; and
        `/anjir-refresh` runs exactly one `anjir pi-refresh` without building a launch line, choosing a
        branch or replacing the session. Static source assertions only: no TypeScript runtime claim.
        """
        extension = self.read(EXTENSION)

        def has(token):  # keeps a failing assertion short: never dump the whole extension into the log
            self.assertTrue(token in extension, f"missing from pi-extension/anjir.ts: {token!r}")

        def has_not(token):
            self.assertFalse(token in extension, f"unexpected in pi-extension/anjir.ts: {token!r}")

        with self.subTest(clause="exact-allow-list"):
            reads = self.ts_list(extension, "ALLOWED_READS")
            writes = self.ts_list(extension, "ALLOWED_WRITES")
            self.assertEqual(reads, operation.ALLOWED_READS)
            self.assertEqual(writes, operation.ALLOWED_WRITES)
            for name in ("register", "send"):
                self.assertNotIn(name, reads + writes)  # never a tool, never a write
        with self.subTest(clause="one-tui-guarded-schema-fetch"):
            guard = 'if (!extCtx || extCtx.mode !== "tui") return;'
            self.assertEqual(extension.count(guard), 1)  # the one mode gate
            guarded = extension.index(guard)
            self.assertEqual(extension.count("loadOperationTools"), 2)  # one definition, one call site
            self.assertGreater(extension.index("await loadOperationTools();"), guarded)
            loader = self.loader_source(extension)
            for token in ('spawnAnjir(["serve", "--schema"])', "pi.registerTool(definition);",
                          "anjir tools unavailable:", "Unsafe<any>(op.input)", "Unsafe<any>(op.output)"):
                with self.subTest(token=token):
                    self.assertEqual(extension.count(token), 1)  # one fetch/register/notice path
                    self.assertIn(token, loader)  # reachable only through the guarded loader
            self.assertEqual(extension.count("pi.registerCommand("), 1)  # session_start only
            self.assertGreater(extension.index("pi.registerCommand("), guarded)
        with self.subTest(clause="reject-nonplain-schemas"):
            # R1(a): the served document and every selected input/output must be a plain object. The asserted
            # predicate is the exact accepting form of the array test, so an inverted `!Array.isArray(value)`
            # check fails here. These are generic shape checks: not per-operation schema validation, and not
            # proof that any particular invalid schema is rejected at runtime.
            loader = self.loader_source(extension)
            tokens = ("const isPlainObject = (value: any): boolean => {",
                      '!value || typeof value !== "object" || Array.isArray(value)) return false;',
                      "Object.getPrototypeOf(value)", "proto === Object.prototype || proto === null",
                      "!isPlainObject(document)", "!isPlainObject(document.operations)",
                      "!isPlainObject(op.input)", "!isPlainObject(op.output)")
            self.assertEqual([token for token in tokens if token not in loader], [])
        with self.subTest(clause="typebox-schema-check"):
            # R1(b): Pi's supplied TypeBox root guard and compile module are called for each selected schema and
            # their guard is live: the asserted form is the exact `if (!IsSchema(...) || !IsSchema(...)) throw` predicate, so a
            # disabled (`false &&`) wrapper fails here. Nothing here hand-writes a per-operation schema check,
            # and these source assertions do not establish runtime rejection of an invalid schema.
            loader = self.loader_source(extension)
            tokens = ('await import("typebox")', 'await import("typebox/compile")',
                      "if (!IsSchema(op.input) || !IsSchema(op.output)) throw",
                      "Compile(op.input)", "Compile(op.output)")
            self.assertEqual([token for token in tokens if token not in loader], [])
            self.assertIsNone(re.search(r"not-a-json-schema-type|additionalProperties", loader))
        with self.subTest(clause="prepare-all-before-register"):
            # R1(c): every definition is wrapped and checked first; the guarded registration phase runs only
            # over the prepared list, so a preparation throw registers nothing and routes to the one notice.
            loader = self.loader_source(extension)
            tokens = ("const definitions: any[] = [];", "definitions.push({",
                      "const attempted: any[] = [];")
            self.assertEqual([token for token in tokens if token not in loader], [])
            prepare = loader.index("const definitions: any[] = [];")
            push = loader.index("definitions.push({")
            phase = loader.index("const attempted: any[] = [];")
            self.assertLess(prepare, push)
            self.assertLess(push, phase)
            handler = loader[prepare:phase]
            self.assertIn("} catch (e: any) {", handler)  # the one preparation failure handler
            self.assertIn("unavailable(", handler)  # ... routes every throw to the single notice
            self.assertNotIn("pi.registerTool(", handler)  # never register while preparing
            self.assertEqual(loader.count("pi.registerTool(definition);"), 1)  # one registration call
        with self.subTest(clause="guarded-registration-withdrawal"):
            # R1 (review round 2): registration is one guarded phase over the prepared definitions. Each
            # definition is recorded as attempted BEFORE the call (a throwing call may already have changed
            # state); any throw withdraws every attempted tool by re-registering it with `exposure: "hidden"`
            # -- Pi's documented withdrawal, since tools cannot be unregistered -- each inside its own `try`,
            # then shows exactly one notice and returns. Source assertions only: the deferred live rows own the
            # runtime proof.
            loader = self.loader_source(extension)
            self.assertNotIn("unregisterTool", extension)  # Pi 1.4.0 has no such API
            phase = loader[loader.index("const attempted: any[] = [];"):]
            guarded = phase.index("try {")
            attempt = phase.index("attempted.push(definition);")
            register = phase.index("pi.registerTool(definition);")
            failed = phase.index("} catch (e: any) {")
            self.assertLess(guarded, attempt)  # the attempt is recorded inside the guarded phase
            self.assertLess(attempt, register)  # ... before the registration call
            self.assertLess(register, failed)  # ... which is inside the same try
            branch = phase[failed:]
            self.assertIn("for (const definition of attempted) {", branch)  # every attempted definition
            self.assertIn('try { pi.registerTool({ ...definition, exposure: "hidden" }); } catch {', branch)
            self.assertEqual(branch.count("unavailable("), 1)  # exactly one notice on this path
            loop_end = branch.index("\n      }\n", branch.index("for (const definition of attempted) {"))
            self.assertGreater(branch.index("unavailable("), loop_end)  # ... after the withdrawal loop
            self.assertIn('const failed = attempted.length ? attempted[attempted.length - 1].name : '
                          '"anjir tools";', branch)  # the one notice names the failed tool
            self.assertIn("unavailable(`cannot register ${failed}: ", branch)  # ... and its error message
            self.assertIn("return;", branch)
            self.assertEqual(loader.count("pi.registerTool("), 2)  # the call and its withdrawal
        with self.subTest(clause="registry-generated-schemas"):
            has("Unsafe<any>(op.input)")  # the served document's schema, unchanged
            has("outputSchema: Unsafe<any>(op.output)")
            for token in SCHEMA_TOKENS:  # no second, hand-written schema document in the extension
                self.assertIsNone(re.search(token, extension), token)
        with self.subTest(clause="deferred-namespace-annotations"):
            has("name: `anjir_${name}`")  # `anjir_<operation>`
            has('exposure: "deferred"')
            has('namespace: { name: "anjir"')  # the object form, not a bare string
            has("annotations:")
            has("readOnlyHint: true")  # reads
            has("readOnlyHint: false")  # writes
            has("destructiveHint: true")
            has_not("idempotentHint")  # no invented idempotency hint
            has("structuredContent:")  # the declared outputSchema's result
            has("isError: true")  # exit-3 refusal carries its envelope
        with self.subTest(clause="one-request-no-retry"):
            has("{ api_version: API_VERSION, operation: name, args:")
            has('spawnAnjir(["operation", "--request", "-"]')
            self.assertEqual(extension.count("spawn("), 1)  # one child-process spawn, reused per call
            self.assertEqual(extension.count("stdin.end("), 1)  # exactly one stdin.end
            self.assertIsNone(re.search("retry", extension, re.IGNORECASE))  # never an automatic retry
            has_not("setTimeout")
        with self.subTest(clause="refresh-is-one-python-command"):
            self.assertEqual(extension.count('"pi-refresh"'), 1)
            # the closed set of command flags in the extension: adding a launcher/model/pane flag fails
            self.assertEqual(sorted(set(re.findall(r'"--[a-z-]+"', extension))),
                             ['"--body"', '"--file"', '"--harness"', '"--request"', '"--schema"',
                              '"--title"'])
            for forbidden in ("newSession", "withSession", "whoami", "--launch-command", "--model",
                              "--seat", "--tmux-bin"):
                with self.subTest(forbidden=forbidden):
                    # `whoami` is an allow-listed read name; the allow-list is asserted exact above
                    self.assertNotIn(forbidden, self.without_allow_lists(extension), forbidden)
        with self.subTest(clause="no-independent-store"):
            scanned = self.without_allow_lists(extension)
            for store, patterns in PROHIBITED_STORES.items():
                for pattern in patterns:
                    self.assertIsNone(re.search(pattern, scanned), f"{store}: {pattern!r}")
        with self.subTest(clause="settings-tool-search"):
            with open(SETTINGS, encoding="utf-8") as handle:
                settings = json.load(handle)
            self.assertEqual(settings, {"defaultTools": ["+tool_search"]})
            for entry in settings["defaultTools"]:  # additive only: the project list preserves defaults
                self.assertRegex(entry, r"^[+-][A-Za-z0-9_.-]+$")
