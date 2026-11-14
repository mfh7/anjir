# Fix 3, finding 2 (minor, test only): the AF_UNIX socket fixture must stay inside the run's temporary root

Authority: `docs/evidence/pf/qa-1-astra.md` finding 2, accepted into Fix 3 in
`docs/evidence/pf/qa-1-pm-answers.md` ("build the socket path under `tempfile.gettempdir()`; when that path
exceeds the AF_UNIX limit, `skipTest` with an explicit reason instead of falling back to `/tmp`").

## Defect

`tests/test_adapters.py` `TestAdapters.test_claude_deliver_over_socket` built its socket path as
`os.path.join("/tmp", f"anjir-test-{os.getpid()}.sock")`. A full-suite run therefore bound an AF_UNIX socket
under `/tmp`, outside the copy and outside the inherited temporary root (QA observed
`laddr=/tmp/anjir-test-31540.sock`).

## Change (test only, `tests/test_adapters.py:72-79`)

```python
path = os.path.join(tempfile.gettempdir(), f"anjir-test-{os.getpid()}.sock")
size = len(os.fsencode(path))
if size > 100:
    self.skipTest(f"AF_UNIX socket path is {size} bytes, over the 100-byte bound: {path}")
```

- The root is `tempfile.gettempdir()`, which honours `TMPDIR`; there is no `/tmp` fallback anywhere in the path.
- The bound is 100 bytes, below the 104-byte macOS and 108-byte Linux `sun_path` limits, measured on the
  filesystem-encoded path so a non-ASCII temporary root is counted in bytes, not characters.
- A too-long root skips with an explicit reason naming the byte length and the full path.
- The existing `PermissionError` skip for a sandbox that denies `bind()` is unchanged and still follows the
  length check; only the length check was added above it.
- No other test and no product code changed.

## Run proof (test executes, not skipped, under this run's short TMPDIR)

`socket-run.out` — `TMPDIR=/private/tmp/pf-d3` (inherited, unmodified):

```
test_claude_deliver_over_socket (test_adapters.TestAdapters.test_claude_deliver_over_socket) ... ok
Ran 1 test in 0.010s
OK
```

The `ResourceWarning` names the socket as `laddr=/private/tmp/pf-d3/anjir-test-28661.sock`, i.e. inside the
temporary root, replacing the previous `/tmp/anjir-test-*.sock`. (The warning itself is the pre-existing
unclosed accepted connection in the fixture body; it is outside this finding's scope.)

## Skip proof (explicit reason under a longer TMPDIR)

`socket-skip.out` — `TMPDIR=$TMPDIR/longtmpdirlongtmpdir…` (a 109-byte directory created under `$TMPDIR`,
path recorded in `.devrun/pf/dev/longtmp.path`; the resulting socket path is 131 bytes):

```
test_claude_deliver_over_socket (test_adapters.TestAdapters.test_claude_deliver_over_socket) ... skipped 'AF_UNIX socket path is 131 bytes, over the 100-byte bound: /private/tmp/pf-d3/longtmpdir…/anjir-test-28916.sock'
Ran 1 test in 0.008s
OK (skipped=1)
```

The reason names the length, so a skipped full-suite run is self-explaining rather than a silent pass.

Both runs: `env -u CLAUDE_CONFIG_DIR /Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests
-p test_adapters.py -k test_claude_deliver_over_socket -v`, bounded at 300 s, `< /dev/null`, recorded in the
`.cmd` files with a UTC stamp.
