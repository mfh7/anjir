# PX2 — test and tool infrastructure

Status: proposed
Revision: 3.9
Scope: PX2 only. Normative requirements are PX2 points 1, 7, 8, 11, and 12 in `docs/intent/px.md`, the PX2 roadmap row, and cited decision rows. The 2026-09-30 decision **pm session refresh made mechanical** also adds `anjir context`, the PM refresh gate, and the allocated process rule. Process rules are normative only in `docs/process.md`.

## 1. Outcome and invariants

PX2 makes the extraction-test safety net and release/process utilities executable. Point 12 changes test isolation only, not the Claude SessionStart product contract; evidence is the fields consumed by `session_start` and decision row **PX2 design review** in `docs/decisions.md`.

1. A test cannot silently patch or delete a moved public name through the `anjir` facade. The shared guard catches honest module-attribute mistakes, not deliberate evasion such as `object.__setattr__` or dynamic non-literal `__dict__`/`vars()` writes. Literal and keyword `patch.dict` retain existing scanner coverage.
2. The F6–F11/F9 scanners and inventories named in §3 remain frozen. PX2 adds no per-slice static scanner; deleting one needs separate user OK.
3. `tests/support.py:MOVED_NAME_OWNERS` is the sole machine-readable ownership source. Frozen inventories remain scanner inputs only, and their names are a subset of the map.
4. Every shipped check tool has ordinary and mutation tests. A mutation demonstrates its stated non-zero failure and is restored before its control; an in-memory helper alone is not evidence. See the PX1 code-review input in `docs/decisions.md`.
5. The PM selects a PR-ready version. Release automation validates exactly one SemVer step, never selects it, and changes only four declared records after gates pass.
6. `.devrun/` is Git-ignored. `scripts/containment.sh` implements the bounded reach in `docs/process.md` §2.6, not general filesystem or log-text scanning.
7. Context measurement is an advisory, recorded-transcript calculation, not a provider-status API or a security boundary. Only a verified model-window pair produces a percentage; an unavailable percentage never creates the new PM gate refusal. The refusal is limited to the registered Claude caller whose `sessions.name` is `pm` while `pm` is a roster seat; it is not a waiveable control for other callers or the user's terminal.

## 2. Ownership and boundaries

PX2 owns the guard/map, ownership report, containment and release tools, their tests, `anjir context`, the PM refresh extension to `anjir gate`, their offline transcript fixtures, Z.ai-only capacity seam, F8 test-import lint repair, `.devrun/` ignore entry, and the stated process/template/roster pointers. It does not change SessionStart product semantics, `anjirlib/core/handoffs.py`, `anjirlib/core/protocol.py`, live roster files, tags, commits, pushes, rebases, or the PM-owned CHANGELOG entry body; `anjirlib/core/handoffs.py` and `anjirlib/core/protocol.py` have zero PX2 diff.

Implementation amends `docs/process.md` §2.6 to scan each whole stored brief and adds §§2.8–2.11 for forward rules. Section 2.11 is the PM refresh rule: unprompted, at a task or slice boundary, a PM session measured at 40% or more refreshes through wrap, handover, and pm-relay; every slice boundary after merge and tag does that sequence regardless of percentage. `docs/templates/spec.md` points to §§2.1, 2.7, and 2.9; `docs/templates/plan.md` points to §§2.2–2.6, 2.8, 2.10, and 2.11. `roster.example.toml` gives the PM §§2.9–2.11, and its criterion verifies those three pointers. After merge the PM applies live-roster pointers: PM §§2.9–2.11, spec-author §2.9, plan-author §§2.8, 2.10, and 2.11, and plan-review §§2.10–2.11. This allocation is the **PX2 second design review on the release tool** decision in `docs/decisions.md`; the added refresh allocation is **pm session refresh made mechanical**. It does not claim those out-of-scope live-roster files changed here.

## 3. Design

### 3.1 Runtime guard, map, and ownership report

`tests/support.py` owns `MOVED_NAME_OWNERS`: every key maps to one extracted owner module. The frozen inventory union is a subset of this map, so later slices add only map entries. A generic per-key test proves the owner defines the name and the facade re-exports that object by identity. This is forward rule §2.8.

Next to the map, `tests/support.py` defines the facade-resolved exemption set exactly as `{"project_id", "register_claude", "send"}`. These are the current names admitted by the frozen F6/F7/F8 facade allow-lists: F6 admits facade `project_id` and `register_claude` seams, and F7 admits the F8 structural test's facade `send` stub. The guard does not block a patch or deletion of an exempt name. A dedicated AST test proves every exempt name is read as a bare global by at least one function defined in `anjir.py`; this is the only basis for an exemption. F12/F13 remove an entry when all such facade callers have moved; later slices must not retain an exemption without that caller.

`_F9FacadeGuard` becomes the map-driven `types.ModuleType` guard. It installs once and idempotently; `__setattr__` and `__delattr__` raise `AssertionError` naming mapped name and owner, except for the facade-resolved exemption set above; otherwise preserve normal behavior. PX2 supplies dedicated guard tests; no pre-existing external F9 guard test is assumed.

Frozen scanner functions are `test_f6_patch_targets_and_mutation_controls` and `test_send_import_graph_and_patch_targets` in `tests/test_sessions.py`, `test_no_protocol_definition_or_facade_patch_target` in `tests/test_protocol.py`, `test_notices_patch_targets_and_assignment_scanner` in `tests/test_notices.py`, `test_f9_whole_suite_patch_target_scan` in `tests/test_outbox.py`, `test_f10_patch_target_scan` in `tests/test_handoffs.py`, and `test_f11_loop_and_cli_stub_patch_scan` in `tests/test_handover.py`. Their frozen inventory constants are `MOVED_NAMES`, `SESSION_NAMES`, `PROTOCOL_NAMES`, `SEND_NAMES`, `NOTICE_NAMES`, `F9_NAMES`, `F10_NAMES`, and `F11_NAMES`; F5 `MOVED_NAMES` is in `MOVED_NAME_OWNERS`. PX2 records zero diff for all of them. A structural test proves every `tests/test_*.py` importing `anjir` or `anjirlib` imports `support`, except `test_atria_usage.py` and `test_quota.py`, which import neither; it proves representative guarded set/delete failure per owner.

Before an extraction spec, the PM supplies §2.9 ownership input through the read-only report:

```text
python3 scripts/ownership.py --root .devrun/px2/ownership-fixture reply_state
# stdout: header plus one tab-separated row for reply_state; the fixture supplies
# one or more definition sites, a bare caller, and a patch target
# exit 0
```

It takes `--root DIR` (default: repository root) and one or more names, then emits one row per argument in argument order. Each nonempty reference cell is lexically sorted `path:line` values joined by `,`; `-` denotes empty. `definition_site` lists every definition site, not only one. It AST-reports definitions and every bare-name or attribute reference under its root in `anjir.py`, `anjirlib/`, and `tests/`. `patch_targets` lists string and attribute targets of `mock.patch`, `patch.object`, `patch.multiple`, `setattr`, and `delattr` in `tests/` that resolve to the requested name. It neither reads a map nor validates ownership. No names, a name defined nowhere, unreadable source, or AST failure emits a diagnostic and exits 2; success exits 0, with no exit-1 case. The PM saves stdout in that run's `.devrun/<slice>/` as mandatory spec input, not a committed ownership source. These report semantics and test seam are decided by **PX2 second design review on the release tool** in `docs/decisions.md`.

`tests/test_ownership.py` scans its fixture tree and asserts definition-listing, bare-call, patch-target, multi-name ordering, empty marker, and exit-2 behavior structurally, without pinning checkout line numbers. Guard tests—not ownership-report tests—cover missing map key, wrong owner, missing `support` import, unguarded assignment, and generic owner/identity behavior.

### 3.2 Containment tool

`scripts/containment.sh ROOT SCRATCH STAMP BRIEFS_DIR` implements §2.6 and its cited containment decision rows. Its literal normative interface is:

```sh
# usage: sh containment.sh ROOT SCRATCH STAMP BRIEFS_DIR
# pass = exit 0, no output. Exit 1 lists each unlisted path in a brief, or each file written after STAMP outside
# ROOT and SCRATCH in CONTAINMENT_TMP (except CONTAINMENT_TMP/claude-$(id -u)) or in the directory next to ROOT.
# Exit 2 = bad input (ROOT, ROOT/.devrun, SCRATCH or BRIEFS_DIR not a directory, no brief, STAMP missing) or a tool error.
# Brief scan policy (one scanner, every host): every regular non-symlink file's bytes under
# BRIEFS_DIR are scanned (hidden, ignore-listed, binary and any encoding included); symlinks
# and non-regular entries (FIFO/socket/device) are never opened. An unreadable directory or
# file is a check error (exit 2). Tokens are printed only after a complete scan.
root=$1 scratch=$2 stamp=$3 briefs=$4
tmp=${CONTAINMENT_TMP:-/private/tmp}
[ -d "$root" ] && [ -d "$root/.devrun" ] && [ -d "$scratch" ] && [ -d "$briefs" ] && [ -f "$stamp" ] || { echo "bad input"; exit 2; }
brief_files=$(find "$briefs" -type f -print 2>"$root/.devrun/find.err"); rc=$?
[ $rc -eq 0 ] || { cat "$root/.devrun/find.err"; echo "brief enumeration failed ($rc)"; exit 2; }
[ -n "$brief_files" ] || { echo "no brief in $briefs"; exit 2; }
toks=$(perl -e '
my $root = shift @ARGV // exit 2;
my @tokens;
sub scan_dir {
  my ($d) = @_;
  opendir(my $dh, $d) or do { print STDERR "perl failed (unreadable $d)\n"; exit 2; };
  my @ents = grep { $_ ne "." && $_ ne ".." } readdir($dh);
  closedir($dh);
  for my $e (sort @ents) {
    my $p = "$d/$e";
    next if -l $p;
    if (-d $p) {
      scan_dir($p);
    } elsif (-f $p) {
      open(my $fh, "<", $p) or do { print STDERR "perl failed (unreadable $p)\n"; exit 2; };
      local $/;
      my $buf = <$fh>;
      close($fh);
      next unless defined $buf;
      while ($buf =~ m/(?<![\w.:\/<>-])(?:~?\/[^\s`"\x27<>|(){}\[\],;*]+|\.\.\/[^\s`"\x27<>|(){}\[\],;*]*)/g) {
        push @tokens, $&;
      }
    }
  }
}
scan_dir($root);
print map { "$_\n" } @tokens;
' -- "$briefs"); rc=$?
[ $rc -le 1 ] || { echo "perl failed ($rc)"; exit 2; }
new=$(find "$tmp" "$(dirname "$root")" \( -path "$tmp/claude-$(id -u)" -o -path "$root" -o -path "$scratch" \) -prune -o -type f -newer "$stamp" -user "$(id -u)" -print 2>"$root/.devrun/find.err"); rc=$?
[ $rc -eq 0 ] || [ ! -s "$root/.devrun/find.err" ] || ! grep -qv 'Permission denied' "$root/.devrun/find.err" || { cat "$root/.devrun/find.err"; exit 2; }
out=$(printf '%s\n%s\n' "$toks" "$new" | awk -v r="$root" -v s="$scratch" -v h="$HOME" 'NF{sub(/[.:]+$/,""); if (substr($0,1,2)=="~/") $0=h substr($0,2)} NF && !($0==r || index($0,r"/")==1 || $0==s || index($0,s"/")==1 || $0=="/tmp" || $0=="/private/tmp" || $0=="/dev/null")')
[ -z "$out" ] || { printf '%s\n' "$out" | sort -u; exit 1; }
```

`ROOT`, `ROOT/.devrun`, `SCRATCH`, and `BRIEFS_DIR` must be directories; `STAMP` must be a file; briefs must be nonempty; every whole brief is scanned. `CONTAINMENT_TMP` selects the effect scan, defaults to `/private/tmp`, and is a test seam only. Descendants of `ROOT` and `SCRATCH` are allowed; only paths outside those two trees can be listed as post-stamp effects.

```text
CONTAINMENT_TMP=.devrun/px2/containment-a1/private-tmp sh scripts/containment.sh .devrun/px2/containment-a1/root .devrun/px2/containment-a1/scratch .devrun/px2/containment-a1/stamp .devrun/px2/containment-a1/briefs
# expected stdout: empty
# exit 0
```

The test, not a committed fixture, creates that full temporary tree with `tempfile.mkdtemp(dir=.devrun/px2)` and removes it in cleanup; its generated directory replaces `containment-a1` in the example. It touches `STAMP` after setup. Exit 1 prints sorted unique offending paths for unlisted brief tokens, post-stamp user-owned effects in `CONTAINMENT_TMP`, or effects alongside `ROOT`, excluding `ROOT` and `SCRATCH`. The sole harness exclusion is `$CONTAINMENT_TMP/claude-$(id -u)`. Exit 2 diagnoses invalid input or operational error; `find` permission denial is tolerated only if sole error. `~/` expands via `$HOME` and is allowed only beneath `ROOT` or `SCRATCH`; `~/.anjir` fails. This fixture lifecycle is decided by **PX2 second design review on the release tool** in `docs/decisions.md`.

`tests/test_containment.py` builds isolated trees and covers all exit classes; mutations cover forbidden `../`/`~/`, post-stamp and sibling effects, each non-directory input, missing stamp, empty briefs, and injected `rg` error. Controls include allowed root, scratch, `/tmp`, `/private/tmp`, `/dev/null`, URLs, and `~/` under root or scratch.

### 3.3 Release tool

`scripts/release.sh VERSION SLICE-CODE` validates and applies a PM-selected version:

```text
sh scripts/release.sh 0.17.3 PX2
# stdout on a changed successful run, one path per line:
# pyproject.toml
# uv.lock
# CHANGELOG.md
# docs/roadmap.md
# exit 0
```

This is illustrative only: tests use a temporary Git fixture repository, and no acceptance command mutates the PX2 worktree. VERSION is strict `MAJOR.MINOR.PATCH` SemVer without `v`, prerelease, or build suffix. The latest release is the highest local `vX.Y.Z` Git tag; the PM fetches tags before release. VERSION must be exactly one patch, minor, or major step above it, resetting lower parts. SLICE-CODE identifies one roadmap row but supplies no class; the PM chooses patch/minor/major under the CHANGELOG rule.

Before invocation, the PM writes the entry body under a new top heading `## [Unreleased]`. The script renames that heading to `## [VERSION] - <date +%F>`. A top heading equal to the latest tag exits 1 with `write the CHANGELOG entry under ## [Unreleased] first`; a missing `Unreleased` entry also exits 1. No local `vX.Y.Z` tag exits 2. It edits `pyproject.toml`, the `anjir` line in `uv.lock` offline, and the selected roadmap Release cell: it replaces only the version after `·` with VERSION and preserves the `PR:` portion. It runs no gate before writing candidate content. After writing, it re-reads the four records for mismatch, then runs `uv lock --check` and `python3 -m unittest discover -s tests -t tests -p 'test_packaging.py'`. Invalid arguments exit 2; invalid step, missing/ambiguous row, missing entry, gate failure, or post-run mismatch exits 1. These release conventions are decided by **PX2 second design review on the release tool** in `docs/decisions.md`.

Same-version rerun prints `no change` and exits 0 without changing the heading date. A different valid unreleased version renames the branch's unreleased-version heading and replaces all four records. Post-run mismatch is a re-read of all four records after writing: `pyproject.toml`'s version, the `anjir` version in `uv.lock`, the CHANGELOG release heading, and the selected SLICE-CODE roadmap Release cell's version after `·` must each equal VERSION. A selected Release cell lacking a `·` version part is a mismatch. The script lists every divergent file, exits 1, and does not roll back (Git exposes the diff). A gate failure prints the gate output, exits 1, and likewise does not roll back. It neither performs network work nor tags, commits, pushes, rebases, or runs `uv lock`. `tests/test_release.py` uses only temporary Git fixtures, derives next version from tags, and covers arguments, no-tag exit 2, steps, row lookup, `Unreleased` entry precondition, write-then-reread-then-gate order, reruns, mismatch/no-rollback, gate failure/no-rollback, and four-file-only success. After a successful fixture release, a test runs the real repository `tests/test_packaging.py` test against that fixture and expects it to pass. CHANGELOG mismatch evidence comes only from a Mutations-table writer mutation; fixtures cover the divergent-file path for `pyproject.toml`, `uv.lock`, and the roadmap.

The §2.10 forward rule is in `docs/process.md` and pointed to by the plan template: plans call this tool instead of handwritten rebase/version-bump blocks. Plan review enforces it; PX2 adds no test scanning current or historical plan files.

### 3.4 Attended environment, capacity, and lint

Point 12 changes tests only: `TestSessionStartMain` passes a controlled environment rather than inheriting ambient `CLAUDE_CODE_SESSION_ATTENDED`. `anjirlib/core/handoffs.py` has zero PX2 diff, no payload field is added, and `session_start` semantics remain unchanged. Controlled `0` produces no injection; `1` produces injection. The suite also runs with ambient `CLAUDE_CODE_SESSION_ATTENDED=0`, without `env -i`.

`scripts/capacity.sh` accepts `CAPACITY_SECTIONS`, a comma-separated list of `claude`, `codex`, `kenari`, and `zai` (default: all four), and `ZAI_QUOTA_JSON` (fixture path). An unknown section exits 2. Selecting Z.ai makes the test offline:

```text
CAPACITY_SECTIONS=zai ZAI_QUOTA_JSON=tests/fixtures/zai-quota-null-and-missing.json sh scripts/capacity.sh
# stdout includes: == Z.ai GLM Coding Plan
# stdout includes normalized limit lines with: resets=-
# exit 0
```

Null or absent `nextResetTime` becomes `resets=-`; no secret is printed. When `ZAI_QUOTA_JSON` is set, the Z.ai key file is not read. Z.ai request/read/parse/validation failure prints exactly one Z.ai-section error, continues selected remaining sections, and exits 0. `tests/test_capacity.py` uses both seams with Z.ai only, makes no provider/network call, and covers corrected output, one-line failure, restored-filter mutation, list parsing, and unknown-section exit 2. See **PX2 spec rev 1 pm answers** and **PX2 second design review on the release tool** in `docs/decisions.md` for response and interface evidence.

The F8 repair moves repeated `core_send` import in `tests/test_notices.py` to module scope without changing owner, patched module, or behavior; its test proves one module import and no function-local equivalent.

### 3.5 Caller context and PM refresh gate

`anjir.py` adds `anjir context`; its caller identity is exactly the existing `whoami`/`gate` rule: `CODEX_THREAD_ID` first, then `CLAUDE_CODE_SESSION_ID`, then `sessions.session_by_native`. With neither variable it is not a session and exits 2. A registered Codex caller is a successful `CODEX_THREAD_ID` lookup and wins when both variables exist; it has no measured context-window source and therefore cannot yield a percentage. A registered Claude caller is a successful `CLAUDE_CODE_SESSION_ID` lookup when no Codex caller won. Its transcript is `$CLAUDE_HOME/projects/<encoded sessions.cwd>/<native_id>.jsonl`, where `CLAUDE_HOME` defaults to `~/.claude`, `sessions.cwd` and `native_id` come from that caller's recorded `sessions` row, and `encoded` replaces every character outside `[A-Za-z0-9]` with `-`. It never uses the process cwd, a session name, or a glob-selected transcript. The current `lineages.transcript` may be used only when it equals this canonical path; it is not a fallback to another session's transcript.

The usage record is the last JSONL assistant record in transcript order whose `isSidechain` is not true and whose `message.usage` is an object. Its model is `message.model`; missing `input_tokens`, `cache_read_input_tokens`, and `cache_creation_input_tokens` are zero. Used tokens are exactly `input_tokens + cache_read_input_tokens + cache_creation_input_tokens`; output tokens do not count. PX2's only measured context-window source is the constant mapping `claude-opus-5-5` to `1000000`, established by the 2026-09-30 `claude-63f60c4f` measurement: `624466` used tokens and the simultaneous 62% Claude Code statusline. The displayed percentage is `floor(100 * used / window)`. PX2 adds no Codex window, provider lookup, or inferred window size.

The canonical PM success fixture defines Claude session `name=pm`, `native_id=63f60c4f-4e34-4bfe-a615-8d3daf0d19d5`, and `cwd=/Users/user/.local/share/chezmoi`; its fixture roster contains the real-schema `[seats.pm]` entry. Its transcript path is therefore `tests/fixtures/claude-home/projects/-Users-user--local-share-chezmoi/63f60c4f-4e34-4bfe-a615-8d3daf0d19d5.jsonl`.

```text
CLAUDE_HOME=tests/fixtures/claude-home CLAUDE_CODE_SESSION_ID=63f60c4f-4e34-4bfe-a615-8d3daf0d19d5 anjir context
# stdout: context: 62% (624466/1000000) model=claude-opus-5-5
# exit 0
```

If caller identity, transcript, main-chain usage record, model, or verified window is unavailable, `anjir context` prints `context: unavailable (<reason>)` and exits 2. This makes absence observable without fabricating a percentage. `tests/test_context.py` supplies only fixture JSONL trees through `CLAUDE_HOME`; it never reads a real home directory or calls a provider. It covers the literal PM successful command, one registered non-PM Claude success command, the three-field formula, a sidechain record later than the counted main-chain record, missing usage fields as zero, unsupported Codex/model, missing transcript, the dotted-path encoding above, and unavailable exit 2.

`anjirlib/core/context.py` provides the shared measurement helper used by both `anjir context` and the PM refresh rule, a function returning `(rc, lines)`. `anjirlib/core/protocol.py` has zero PX2 diff; its `gate` keeps its existing open-block/orphan behavior and its docstring's “Not a security boundary” boundary unchanged. The `anjir gate` CLI path in `anjir.py`, the only caller of `protocol.gate`, runs unchanged `protocol.gate`, then the PM refresh rule, and refuses (exit 10, stderr) if either returns 1. The PM refresh rule resolves the same caller identity and resolves the seat before measuring context. It measures context only when the resolved caller is a registered Claude session whose `sessions.name` is `pm` and `load_roster()` contains the `pm` seat. It adds a refusal when that percentage is at least 50. A missing roster produces no `pm` seat and no refusal. A `RosterError` from `load_roster()` fails open: the rule prints `anjir gate: roster unavailable; PM refresh gate not enforced` and does not add this refusal; the unchanged `protocol.gate` result still applies. No other seat, unregistered caller, user's terminal, or Codex caller is measured or refused by this PM rule. The refusal applies wherever `anjir gate` runs: pre-commit, pre-merge-commit, pre-push, and pre-rebase. The gate cannot distinguish those hooks; push and rebase are PM boundary actions the successor performs.

The sole lift fact is that the caller no longer holds the `pm` seat. An accepted handover renames the former holder's `sessions` row, so its name is no longer `pm` and it does not meet the pre-measurement seat condition. A claimed handoff row, whether or not it has a timestamp, does not lift the refusal while its caller's name remains `pm`. PX2 does not query `handoffs` for this rule and must not edit `anjirlib/core/handoffs.py` or `anjirlib/core/protocol.py`; both have zero PX2 diff.

```text
CLAUDE_HOME=tests/fixtures/claude-home CLAUDE_CODE_SESSION_ID=63f60c4f-4e34-4bfe-a615-8d3daf0d19d5 anjir gate
# stderr includes: pm context 62%: commits, pushes, and rebases are refused until wrap and handover ran
# PM refresh rule returns 1; CLI exit 10
```

When its current Claude `pm` holder's percentage computation is unavailable, the PM refresh rule prints `anjir gate: context percentage unavailable; PM refresh gate not enforced` and does not add this refusal; the unchanged `protocol.gate` result still applies. It emits no new context line for non-PM, terminal, unregistered, or Codex callers. The gate never performs wrap, handover, or pm-relay itself. The sole model-window mapping rests on one `claude-opus-5-5` measurement; a same-ID session with a smaller actual window can under-report. A Codex PM or PM on any non-Opus model is therefore unenforced. There is no waive path beyond the user's terminal; at 50% or more the PM's uncommitted work is committed by the successor after accepted handover. `tests/test_context.py` calls the PM refresh rule directly with the stated fixture transcript, database connection, and environment to prove: 49% permits, 50% refuses only the Claude caller named `pm` while `[seats.pm]` exists, non-PM/terminal/unregistered/Codex callers receive neither this refusal nor its context fail-open line, and a missing roster produces no refusal. An invalid roster prints the stated roster fail-open line and adds no refusal. After accepted handover renames the former holder's row, the same native ID at 62% gets exit 0 with no context line; a successor holding `pm` at a lower percentage is permitted. A claimed handoff without that rename does not lift. The ordinary gate tests continue to prove pre-existing block and orphan refusals, and one CLI test proves exit 10 and stderr when the PM refresh rule refuses. Source mutations change the 50 threshold, omit one of the three usage terms, accept a sidechain record, or remove the PM-seat condition; their corresponding threshold, formula, sidechain, or PM-only test must fail before the source is restored.

## 4. Baseline and acceptance criteria

Recorded pre-change host baseline: `Ran 546` and `OK`. Final count is above 546 because PX2 adds tests; actual count and `OK` are recorded in `.devrun/px2/`.

```text
CLAUDE_CODE_SESSION_ATTENDED=0 python3 -m unittest discover -s tests -t tests < /dev/null
# expected: Ran >546; OK; exit 0
```

| Scope item | Verifiable acceptance criterion |
| --- | --- |
| Point 1 guard/map | Guard tests prove inventory-subset-of-map, generic owner-definition/facade-identity, import order, guarded mutation, the exact three-name facade-resolved exemption set, each exemption's `anjir.py` AST bare-global caller, its removal rule, and listed mutations. |
| Frozen scanners | The seven named scanner functions and eight named inventories have zero PX2 diff; existing tests pass. |
| Point 8 ownership input | The §3.1 fixture invocation emits its asserted structural header/row and exits 0; `tests.test_ownership` passes definition/caller/patch-target format and exit-2 cases. |
| Containment | `tests.test_containment` builds its `.devrun/px2/` tree, runs the literal §3.2 interface with `CONTAINMENT_TMP`, and passes controls/mutations, including allowed root/scratch descendants and the `$CONTAINMENT_TMP/claude-$(id -u)` exclusion. |
| Point 7 release | `tests.test_release` passes only in temporary Git fixtures, with no hard-coded next version, including reruns, entries, write-then-reread-then-gate order, gate failure without rollback, and a post-write re-read mismatch for each of the four records. The `pyproject.toml`, `uv.lock`, and selected Release-cell fixtures cover the divergent-file path (including a Release cell with no `·` version part); CHANGELOG mismatch evidence is a Mutations-table writer mutation only. After a successful fixture release, the real repository `tests/test_packaging.py` test passes against that fixture. |
| Forward rules | `docs/process.md` has §§2.8–2.11; the spec and plan templates have the §2 pointers allocated in §2; `roster.example.toml` verifies PM §§2.9–2.11; plan review, not a scanner, checks §§2.10–2.11. |
| Point 11 ignore | `.gitignore` has exactly one `.devrun/` and `git check-ignore .devrun/px2/example` succeeds. |
| Point 12 | Suite command exits 0 with `Ran >546` and `OK`; handoff tests prove controlled 0/1 and `anjirlib/core/handoffs.py` has zero PX2 diff. |
| PM context and refresh gate | The PM fixture defines `name=pm`, native UUID `63f60c4f-4e34-4bfe-a615-8d3daf0d19d5`, cwd `/Users/user/.local/share/chezmoi`, and a real-schema `[seats.pm]` roster entry. Fixture-only `anjir context` reads the resulting dotted-path canonical transcript, emits exactly `context: 62% (624466/1000000) model=claude-opus-5-5`, exits 0, proves formula/main-chain/model-window failures, and has one registered non-PM Claude success case. `tests/test_context.py` calls the PM refresh rule directly with fixture connection and environment to check that the registered Claude caller's name is `pm` and `[seats.pm]` exists before measuring, refuses exactly that current holder at 50% or above in every gate-hook context, and fails open with the stated line on invalid roster; a missing roster has no PM and no refusal. One `anjir gate` CLI test verifies exit 10 and stderr when the rule refuses. After accepted handover renames the former holder's row, the same native ID at 62% exits 0 with no context line; a claimed handoff without that rename does not lift. Unavailable calculation prints the stated context line only for the current PM holder and adds no refusal. Mutations of the 50 threshold, each three-field-sum term, the sidechain filter, and PM-only condition each fail their named test. `anjirlib/core/handoffs.py` and `anjirlib/core/protocol.py` have zero PX2 diff. |
| PM refresh process rule | `docs/process.md` has §2.11 requiring the PM, unprompted, to refresh at 40% or more at the next task or slice boundary and to run wrap/handover/pm-relay after every merged-and-tagged slice boundary; the spec and plan templates and `roster.example.toml` carry the §2.11 pointers allocated in §2. |
| Z.ai | §3.4 invocation has heading, `resets=-`, exit 0; capacity tests are offline and pass output/failure/mutation cases. |
| F8 lint | `python3 -m unittest tests.test_notices` passes import-location assertion. |

## 5. Open questions

None. N1–N11 are resolved by **PX2 design review** in `docs/decisions.md`; PR-ready version values remain PM inputs, not open product decisions.

## 6. Change log

### Revision 1

Initial proposed PX2 specification.

### Revision 1.1

Resolved Z.ai response/null-reset behavior, packaging gate, and release-version authority from the PM decision.

### Revision 2

Applied the then-decided BA findings 1–11.

### Revision 3

1. N1: makes `scripts/ownership.py` a read-only TSV report with defined cells and only exits 0/2; separates guard-map mutations.
2. N2: defines highest SemVer Git tag as baseline, removes slice-class inference, and confines release tests to temporary Git fixtures.
3. N3: makes containment tests build/stamp a deterministic `.devrun/px2/` tree and names the seam-specific harness exclusion.
4. N4: changes equality to inventory-subset-of-map and adds generic owner-definition/facade-identity validation.
5. N5: states tests-only attended isolation, zero `anjirlib/core/handoffs.py` diff, and controlled 0/1 results.
6. N6: assigns whole-brief scanning to §2.6 and defines `$CONTAINMENT_TMP/claude-$(id -u)`.
7. N7: assigns release-rule enforcement to process/template and plan review, with no plan-file scanner.
8. N8: names actual F6–F11/F9 and F8 scanners and replaces the nonexistent external F9 guard-test claim with dedicated tests.
9. N9: adds `CAPACITY_SECTIONS`; capacity tests select only Z.ai with JSON seam and remain offline.
10. N10: removes worktree-mutating hard-coded release acceptance; defines entry author/date, rerun stdout, and mismatch/no-rollback.
11. N11: adds Ownership and boundaries and records process/template/live-roster pointer allocation.

### Revision 3.1

1. R1: adopts the `## [Unreleased]` entry convention, defines no-tag/date/rerun behavior, and defines Release-cell replacement and mismatch.
2. R2: adds `--root`, complete definition and patch-target reporting, and fixture-structural ownership assertions.
3. R3: names all eight inventories, includes F5 in the map and frozen scanner set, and removes the undefined duplicate-name mutation.
4. R4: allocates each spec/plan template pointer and adds the `roster.example.toml` PM-pointer criterion.
5. R5: assigns live plan-review the §2.10 pointer after merge.
6. R6: makes containment fixture creation/cleanup collision-safe and defines capacity-list parsing, unknown-section exit, and Z.ai key-file bypass.

### Revision 3.2

1. Adds the exact facade-resolved exemption set, its AST caller proof, and its F12/F13 removal rule.
2. Makes the containment command a literal normative interface with `CONTAINMENT_TMP`, its per-user Claude exclusion, and allowed root/scratch descendants.
3. Defines release mismatch as post-write re-reading of all four records, including a Release cell without a `·` version part.

### Revision 3.3

Removes the pre-content release gate; requires write, four-record re-read, then packaging gate, with mismatch and gate failures both retaining the diff. It adds the successful-fixture run of the real packaging test and confines CHANGELOG mismatch evidence to a writer mutation.

### Revision 3.4

Applies **pm session refresh made mechanical**: adds the fixture-tested `anjir context` calculation and the 60% PM-only courtesy refusal, defines the claimed post-measurement handoff fact that lifts it and its fail-open path, preserves zero PX2 diff in `anjirlib/core/handoffs.py`, and allocates the 50%/every-slice-boundary refresh rule to new process §2.11.

### Revision 3.5

Applies all nine answered findings of the BA revision 3.4 review: transcript lookup uses recorded `sessions.cwd` with all non-alphanumeric characters encoded as `-`; the literal fixture defines native UUID, dotted cwd, session name, and PM roster; the lift is the accepted-handover seat transfer rather than a claimed-handoff timestamp; the PM seat check precedes measurement and owns the fail-open line; refusal scope covers every `anjir gate` hook; the one-measurement and no-waive assumptions, four mutations, and unprompted §2.11 process criterion are explicit.

### Revision 3.6

Applies BA re-review N1–N4 as decided by **PX2 design review on spec §3.5**: the PM fixture and predicate use `sessions.name=pm` plus real-schema `[seats.pm]`; invalid and missing rosters fail open without a PM refusal; accepted handover is verified by the former holder's same native ID exiting 0 without a context line; and `anjir context` has a registered non-PM Claude success case.

### Revision 3.7

Erratum: §3.5 now distinguishes `gate()` returning 1 from the `anjir gate` CLI writing refusal lines to stderr and exiting 10; it also records the shared `anjirlib/core/context.py` measurement helper.

### Revision 3.8

Applies **pm refresh thresholds lowered**: the unprompted process refresh threshold is 40%, the PM gate refusal threshold is 50%, the threshold boundary tests are 49%/50%, and the threshold mutation is 50; the canonical 62% example remains a refusal.

### Revision 3.9

Applies **PX2 design review on Task 6 placement**: the PM refresh rule is the `(rc, lines)` function in `anjirlib/core/context.py`; the `anjir gate` CLI runs unchanged `protocol.gate` then that rule and refuses on either refusal; `anjirlib/core/protocol.py`, alongside `anjirlib/core/handoffs.py`, has zero PX2 diff.
