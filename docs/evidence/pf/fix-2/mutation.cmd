# mutation start 20261020T003125Z
# backup: /private/tmp/claude-501/-Users-user-VSCode-anjir/e54c4a37-dd77-427f-94b1-caec2efafaaf/scratchpad/dev-pf-fix2-tmp/mut-backup.py
# file sha256 before: 96b860ea42832de42cc0bda80c7606ea7bc0978e44b426da89e7f4279d80385d
# file sha256 mutated: 4b5c664dca9573640eb644aecb0368634e8021d1bb2e9fa7e717e1b4b8c6c796
# isolated mutation diff (intended -> mutated):
--- /private/tmp/claude-501/-Users-user-VSCode-anjir/e54c4a37-dd77-427f-94b1-caec2efafaaf/scratchpad/dev-pf-fix2-tmp/mut-backup.py	2026-10-20 07:31:25
+++ tests/test_pf_recorder.py	2026-10-20 07:31:25
@@ -1587,7 +1587,7 @@
                 # cr-3 finding 8: when every forwarded signal is inherited ignored the expected set is empty,
                 # so there is no last install to order against the start line; the start line still prints.
                 self.assertIn(("start", None), order, "the start line is printed")
-                if expected:
+                if expected is not None:
                     self.assertLess(order.index(("install", expected[-1])),
                                     order.index(("start", None)),
                                     "handlers are installed before the start line")
# mutant probe 20261020T003125Z
# mutant probe exit: 1
# cmp: byte-equal
# file sha256 after restore: 96b860ea42832de42cc0bda80c7606ea7bc0978e44b426da89e7f4279d80385d
# restored probe 20261020T003128Z
# restored probe exit: 0
# restored at 20261020T003131Z (script exit 0)
