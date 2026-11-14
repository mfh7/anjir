# Task 13 — plan ambiguities and recorded choices

Plan: `docs/plans/2026-10-18-anjir-px8.md` **revision 5**, Task 13 (plan lines 211–220). Spec
`docs/specs/2026-10-17-anjir-px8-design.md` revision 4, §13 (PM launcher and hook boundary), §16
(Installation and cutover), §7 (the VPS trace set), with **R14, R19, R20** and **AC18**. These choices are
additive and stay consistent with `docs/evidence/px8/dev-3-mutation/plan-ambiguities.md` …
`dev-12-mutation/plan-ambiguities.md`; nothing here re-opens an earlier choice. In particular this task keeps
Task 12's `pm_launcher._session_script`/`PM_WRAPPER_CLAUDE` decisions (the per-session quoted invocation is a
file under `<anjir-home>/bin/`, the shared wrapper stays stateless), Task 2's policy compiler and
`runtime_roots`, and Task 3/4's `self_test`/`vps_capabilities` seams untouched. It adds no new mutmut
configuration because Task 13 changes no class-(a) module.

Every plan file:line anchor this task cites was **re-recorded from this tree** (Tasks 1–12 changed the line
numbers the plan carries). Two plan anchors no longer match byte-for-byte and are recorded here rather than
silently followed:

- The plan's `scripts/install.sh:14-24` ("its existing wrapper render") is, at `f0c12a0`, the wrapper render
  on `:14-17` and the post-render install body on `:18-24`; the extension point the plan names is therefore
  "immediately after the wrapper render", which is where the PM wrapper loop sits in the delivered file.
- The plan's `pyproject.toml:10` ("sets package=false") is `pyproject.toml:9` in this tree.

The re-recorded anchors and the commands that produced them are in `anchors.txt`.

- **Plan line 215, `Count +1 (test_install_contract)`** — resolved as exactly one new method,
  `InstallContractTest.test_install_contract` in `tests/test_pm_launcher.py`, growing that file 5 → 6.
  Discovery goes 857 → 858, the brief's expected `Ran 858`. Every case matrix is a `subTest`; no other test
  file is touched and no existing method is renamed or deleted (`methods.txt`).

- **Plan line 217, "fake tool PATH"** — resolved as a *closed* PATH, not a PATH prefix. The fixture links a
  curated set of ordinary shell utilities (`sh sed mkdir mv rm chmod ln cat dirname basename uname id cmp true
  false`) into one directory and appends no `/usr/bin` or `/bin` at all; every other name is either a
  recording double or genuinely unresolvable. A prefix-only PATH would silently reach the real host `cc`,
  `git` or `strace`, which is what the first two drafts of this test did (both are recorded as mistakes in
  `DONE.md`). The "no compiler/uv/prerequisite execution" property is therefore an assertion on recorded argv
  *and* on real unresolvability.

- **Plan line 217, "correct native compilation/temp+atomic rename"** — resolved as: the `cc` double creates
  the file named after `-o` (what a real compiler does), so the installer's own "the compiler produced a
  helper" check is exercised rather than bypassed; the test asserts `-O2`, `-dynamiclib`, the
  checkout-owned `anjirlib/core/native/seat_sandbox_check.c` argument, and `-o <lib>/seat_sandbox_check.dylib.new`,
  then that `.new` is gone after the run and the final helper exists.

- **Plan line 217, "failures prevent readiness"** — resolved as three independent failure cases: a nonzero
  compiler, and each of `sandbox-exec` / `log` / `cc` absent. In every case the install exits nonzero, no
  helper (and no `.new`) exists, and the readiness steps after the compile (`~/.local/bin/anjir` symlink,
  `doctor`) are not reached. **The compile runs after `uv sync`, not before it**: the load check
  (`ctypes.CDLL` on the fresh `.new`) needs the provisioned interpreter, and the plan's own command line
  spells `$HOME/.anjir/lib/seat_sandbox_check.dylib.new` with `cc`, not with a venv binary. The test pins the
  order (`uv` before `cc`) instead of asserting the reverse.

- **Plan line 217, "policy/C-source availability from checkout distribution"** — resolved as two separate
  pre-provisioning checks in `install.sh` (`[ -f "$POLICY" ]`, `[ -f "$NATIVE" ]`) with one test case each,
  built from a partial copy of the checkout that contains *both* files and then removes exactly one. The first
  version removed only one file from a checkout that had neither, so the two checks masked each other and both
  mutants survived; that is recorded in `DISPOSITIONS.md` as a test defect, repaired, and re-mutated.

- **Plan line 217, "no launchd/systemd unit, active runs/recorder never killed"** — resolved as a
  `FORBIDDEN_TOOLS` assertion over the recorded argv (`launchctl systemctl service kill killall pkill sudo
  curl wget pip pip3 npm apt apt-get git`), asserted in render-only, Mac full install, VPS full install and
  the VPS self-test. It is a recorded-argv assertion, not a claim about a real host; the plan's own hands-on
  service/recorder checks stay in Tasks 16–18.

- **Plan line 217, "VPS requires exact bwrap version 0.12.0, strace -A/-s/--seccomp-bpf/required syscalls and
  AppArmor/self-test check as dev, no sudo in ordinary install"** — resolved as five independent checks in
  `install.sh`, each with its own test case and its own mutation: (a) `bwrap --version` parsed and compared to
  the literal `0.12.0`; (b) one probe per required strace option; (c) one whole-set `strace -e trace=<set>`
  probe; (d) the bwrap self-test with the production shape
  (`--ro-bind / / --dev /dev --proc /proc --unshare-pid --die-with-parent --new-session`); (e) a diagnostic
  that names `id -un` and the AppArmor sysctl value when that self-test fails. The privileged
  bubblewrap/AppArmor installation stays a separately authorized operator step (spec §16), so the installer
  only *verifies*; `sudo`, `apt` and `apt-get` are in `FORBIDDEN_TOOLS`.

- **Plan line 217/218, "required syscalls"** — resolved as a literal `TRACE_SYSCALLS` string in `install.sh`
  pinned **byte-equal** by the test against `seat_sandbox.TRACE_SYSCALLS`, so the installer's probe and the
  launcher's trace set cannot drift. Reading the list out of the checkout with the venv interpreter was
  rejected: it couples the *pre*-provisioning prerequisite check to the *post*-provisioning venv.

- **Plan line 218, "render `$HOME/.anjir/bin/anjir-pm-claude` and `anjir-pm-pi` from new template,
  executable mode"** — the new template is `scripts/anjir-pm-wrapper.sh` with one placeholder, `@ANJIR@`,
  substituted for `$HOME/.anjir/bin/anjir`. Both wrappers are rendered by the same loop from the same
  template, so their bodies are byte-identical. That is deliberate: the harness family comes from the argv
  after `--`, which the wrapper forwards unchanged (spec §13), so a per-family body would be a second, silently
  divergent spelling of the launcher contract. The test asserts each file exists, is executable, is not a
  symlink, is the template with only the installation path substituted, and forwards
  `pm-launch <argv…>` byte-identically from an unrelated cwd with a path containing a space and a quote.

- **Plan line 218, "Template forwards launcher args before `--` unchanged and actual harness argv after it,
  invoking `anjir pm-launch`; no per-project baked state"** — the template is exactly
  `exec "$ANJIR" pm-launch "$@"`: the launcher's own argument order already places the per-project flags
  before `--` and the harness argv after it (`pm_launcher._launch_argv`), so `"$@"` preserves both halves
  without re-spelling them. The mutation `M24-wrapper-reorders-before-and-after` (pre-extracting `$1..$3` and
  re-appending `"$@"`) is killed, which is the property the plan asks for.

- **Plan line 218, "Retain existing unsupported path-character guard"** — kept verbatim in behaviour
  (`| & \ '` and newline in `$REPO` or `$VENV` → exit 2, nothing written). The test now drives it through
  `ANJIR_VENV` so it can be checked in an owned directory rather than by pointing `HOME` at a bad path (the
  existing `tests/test_packaging.py` case still covers the `HOME`-side form and still passes).

- **Plan line 218, "--render-only returns before compile/network"** — resolved as the *first* statement after
  the wrapper renders (`[ "${1:-}" = "--render-only" ] && exit 0`), before the distribution checks, the
  `uname` branch, the prerequisite probes, `uv` and the compile. The test asserts an empty recorded-argv list
  for a render-only run with a refusal double in place for every forbidden tool *and* for
  `cc`/`uv`/`sandbox-exec`/`log`/`bwrap`/`strace`.

- **Plan line 218, "verify installed wrapper can locate them from any cwd"** — resolved two ways: the
  rendered `anjir` wrapper keeps `REPO='<checkout>'` (spec §16: the policy JSON and the native source stay
  checkout-owned data alongside Python, `pyproject.toml` sets `package = false`), and the test runs
  `<checkout>/anjir.py --version` from an unrelated directory to prove resolution does not depend on the
  caller's cwd. The **PM wrapper** names the installation's `anjir` path absolutely, so it works from any cwd
  too; it carries no venv path of its own (the existing `anjir` wrapper owns venv resolution).

- **Plan line 218, "No new packaging system or dependency"** — nothing is added to `pyproject.toml`,
  `uv.lock` or any packaging metadata; the installer only gains `sed`, `chmod`, `mv`, `mkdir`, `uname`,
  `command -v`, `id` and the existing `uv`.

- **Plan line 218's exact compile command vs the delivered one** — the plan writes
  `cc -O2 -dynamiclib anjirlib/core/native/seat_sandbox_check.c -o "$HOME/.anjir/lib/seat_sandbox_check.dylib.new"`.
  The delivered line is the same compile with the *absolute* source path (`$NATIVE` = `$REPO/anjirlib/...`),
  because `install.sh` runs from anywhere (`REPO=$(cd "$(dirname "$0")/.." && pwd)` is its first act) and a
  relative source path would only work from the checkout root. `-O2 -dynamiclib -o <.new>` are unchanged.

- **`$PLATFORM` is derived from `uname -s` only** — no environment override was added. The first draft used a
  test-only `PX8_PLATFORM` variable, which would have been a production test hook; it was removed and the test
  now pins the real seam with a recording `uname` double instead (`self.platform("Darwin"|"Linux")`). This also
  keeps the suite portable to Linux: on the VPS the same installer code takes the Linux branch.

- **Host: both, but only the Mac steps are done here.** Task 13 is "Host: both"; the VPS run belongs to the
  pm, and the brief forbids claiming it. Real disposable installations are Tasks 16/17 and need pm/user
  authorization, and production installation is Task 18 — so nothing here installs into a real `$HOME`, and
  no real `cc`, `uv`, `sandbox-exec`, `bwrap` or `strace` runs. `DONE.md` lists the exact VPS commands.

- **`tests/support.py` is the sole isolation file** (process §2.3) and this task does not touch it. No mutation
  targets it, so no `env -u` workaround is needed and the `U`/`S` commands ran plainly (case (i)).
