# PF Task 4 manual mutation dispositions (M14-M18)

Plan: `docs/plans/2026-10-18-anjir-pf.md` revision 1, Task 4, against spec
`docs/specs/2026-10-18-anjir-pf-design.md` revision 2.2. Classification for this slice is **(b)**: the named
focused verifier `tests/test_pf_recorder.py` creates real Git repositories, second worktrees and symlinks with
`pf_helpers`, so no module here has an exclusively in-process verifier and the plan's manual schedule (not
mutmut) is the required evidence. See `classification.txt`.

## Procedure (one subedit at a time)

For every row: the original bytes of `anjirlib/core/preflight.py` were saved to
`.devrun/pf/facts/task-4/mutations/<id>-original`, exactly one subedit was applied in the live file, the focused
command

```sh
/Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -p test_pf_recorder.py < /dev/null
```

was run and its nonzero exit and decisive assertion saved as `<id>-red.log`, the saved bytes were rewritten
over the file (never `git restore`/`git checkout`), the SHA-256 of the restored file was compared with the
original's, and the same command was rerun green (`<id>-green.log`). Machine-readable rows:
`manual-mutations-summary.json` (also `.devrun/pf/facts/task-4/mutations/summary.json`).

**Result: 93 distinct subedits, 93 killed, 0 survivors, 93/93 restored byte-identically.**

## Rows

| ID | Subedit (applied alone) | Result | Decisive failure |
| --- | --- | --- | --- |
| `M14-a` | lexical containment removed | killed | AssertionError: 'is not under' not found in 'P3: cannot resolve slice worktree: log directory /private/tmp/claude-501/-Users-user-VSCode-anjir/e54c4 |
| `M14-b` | resolved containment removed | killed | AssertionError: Lists differ: [] != ['root'] |
| `M14-c` | log-file resolved containment removed | killed | AssertionError: Lists differ: [] != ['root'] |
| `M14-d` | root project compared only after the convention checks | killed | AssertionError: 'belongs to project cf1634caf8230f8d9525f6ff02509c9937576c9b, not 8592d63481daa43c30d1ae9c59b7b628fa74e4d3' not found in 'P3: cannot r |
| `M14-e` | log-root HEAD instead of cwd HEAD | killed | AssertionError: Tuples differ: ('fail', (Reason(code='head', message='P3: [101 chars]'),)) != ('pass', ()) |
| `M14-f` | case-sensitive HEAD prefix | killed | AssertionError: 'fail' != 'pass' |
| `M14-g` | no-project override allowed | killed | AssertionError: 'no resolvable project' not found in 'P3: cannot resolve slice worktree: /private/tmp/claude-501/-Users-user-VSCode-anjir/e54c4a37-d |
| `M15-a` | unequal stored bytes accepted | killed | AssertionError: Lists differ: [] != [('stored-brief', 'P3: brief /private/tmp/[314 chars]fs')] |
| `M15-b` | stored copy must be tracked | killed | AssertionError: Tuples differ: ('P3', 'fail', (Reason(code='stored-brief', messa[343 chars]'),)) != ('P3', 'pass', ()) |
| `M15-c` | nested stored files skipped | killed | AssertionError: Tuples differ: ('fail', (Reason(code='stored-brief', messa[343 chars]'),)) != ('pass', ()) |
| `M15-d` | escaping symlink followed | killed | AssertionError: Lists differ: [] != ['stored-brief'] |
| `M15-e` | wrong slice searched for the stored copy | killed | AssertionError: Tuples differ: ('fail', (Reason(code='stored-brief', messa[343 chars]'),)) != ('pass', ()) |
| `M15-f` | a fresh snapshot hashed instead of the owned bytes | killed | AssertionError: Lists differ: [] != ['stored-brief'] |
| `M16-a` | unknown harness admitted | killed | KeyError: 'opencode' |
| `M16-b` | unknown option allowed | killed | AssertionError: Lists differ: [('prompt', 'P3: harness argv already carries a positional prompt')] != [('argv', 'P3: unsupported harness argv: unknown |
| `M16-c` | unknown option consumes its value | killed | AssertionError: Lists differ: [] != [('argv', 'P3: unsupported harness argv: unknown option --api-key')] |
| `M16-d` | caller positional prompt allowed | killed | AssertionError: Lists differ: [('model', 'P3: harness model must occur once and equal openai/gpt-6.1-sol')] != [('prompt', 'P3: harness argv already c |
| `M16-e` | repeated switches allowed | killed | AssertionError: Lists differ: [] != [('argv', 'P3: unsupported harness argv: --safe-mode occurs twice')] |
| `M16-f` | model equality removed | killed | AssertionError: Lists differ: [] != [('model', 'P3: harness model must occur once and equal claude-opus-5-5')] |
| `M16-g` | model occurrence removed | killed | AssertionError: Lists differ: [] != [('model', 'P3: harness model must occur once and equal claude-opus-5-5')] |
| `M17-dup-safe-mode` | duplicate --safe-mode admitted | killed | AssertionError: Lists differ: [] != [('argv', 'P3: unsupported harness argv: --safe-mode occurs twice')] |
| `M17-no-safe-mode` | safe-mode refused altogether | killed | AssertionError: Tuples differ: (Reason(code='argv', message='P3: unsuppor[43 chars]d'),) != () |
| `M17-provider` | Pi provider conflict ignored | killed | AssertionError: Lists differ: [] != [('argv', 'P3: unsupported harness argv: p[55 chars]ol')] |
| `M18-a` | in-tree or missing session directory admitted | killed | AssertionError: Lists differ: [] != [('argv', 'P3: unsupported harness argv: s[190 chars]ry')] |
| `M18-b` | continue without a directory allowed | killed | AssertionError: Lists differ: [('ar[31 chars]rgv: no ended executed Pi run of openai/gpt-6.[57 chars]ne')] != [('ar[31 chars]rgv: -c needs --session-d |
| `M18-c` | null historical metadata accepted | killed | AssertionError: Lists differ: [] != ['argv'] |
| `M18-d` | recorded seat filter removed | killed | red |
| `M18-e` | recorded model filter removed | killed | red |
| `M18-f` | recorded slice filter removed | killed | AssertionError: Lists differ: [] != ['argv'] |
| `M18-g` | recorded project filter removed | killed | AssertionError: Lists differ: [] != ['argv'] |
| `M18-h` | open rows admitted to the link | killed | AssertionError: Lists differ: [] != ['argv'] |
| `M18-i` | refusal rows admitted to the link | killed | AssertionError: Lists differ: [] != ['argv'] |
| `M18-j` | mixed continuation aliases allowed | killed | AssertionError: Lists differ: [] != [('argv', 'P3: unsupported harness argv: -c needs --session-dir')] |
| `M18-k` | a continuation switch accepts =VALUE | killed | AssertionError: Lists differ: [] != [('argv', 'P3: unsupported harness argv: --verbose does not take a value')] |
| `M18-l` | pi_session_dir metadata omitted | killed | AssertionError: None != '/private/tmp/claude-501/-Users-user-VS[86 chars]-ext' |
| `M17-del-claude-output-format` | accepted value option --output-format deleted | killed | AssertionError: Tuples differ: ('--setting-sources', '--permission-mode', '-[42 chars]ols') != ('--output-format', '--setting-sources', '--p[61 chars] |
| `M17-swapv-claude-output-format` | value option --output-format treated as a switch | killed | AssertionError: Tuples differ: ('--setting-sources', '--permission-mode', '-[42 chars]ols') != ('--output-format', '--setting-sources', '--p[61 chars] |
| `M17-del-claude-setting-sources` | accepted value option --setting-sources deleted | killed | AssertionError: Tuples differ: ('--o[13 chars], '--permission-mode', '--allowedTools', '--di[21 chars]ols') != ('--o[13 chars], '--setting-sources', ' |
| `M17-swapv-claude-setting-sources` | value option --setting-sources treated as a switch | killed | AssertionError: Tuples differ: ('--o[13 chars], '--permission-mode', '--allowedTools', '--di[21 chars]ols') != ('--o[13 chars], '--setting-sources', ' |
| `M17-del-claude-permission-mode` | accepted value option --permission-mode deleted | killed | AssertionError: Tuples differ: ('--o[34 chars], '--allowedTools', '--disallowedTools', '--tools') != ('--o[34 chars], '--permission-mode', '--allowedT |
| `M17-swapv-claude-permission-mode` | value option --permission-mode treated as a switch | killed | AssertionError: Tuples differ: ('--o[34 chars], '--allowedTools', '--disallowedTools', '--tools') != ('--o[34 chars], '--permission-mode', '--allowedT |
| `M17-del-claude-allowedTools` | accepted value option --allowedTools deleted | killed | AssertionError: Tuples differ: ('--o[43 chars]ission-mode', '--disallowedTools', '--tools') != ('--o[43 chars]ission-mode', '--allowedTools', '--disal |
| `M17-swapv-claude-allowedTools` | value option --allowedTools treated as a switch | killed | AssertionError: Tuples differ: ('--o[43 chars]ission-mode', '--disallowedTools', '--tools') != ('--o[43 chars]ission-mode', '--allowedTools', '--disal |
| `M17-del-claude-disallowedTools` | accepted value option --disallowedTools deleted | killed | AssertionError: Tuples differ: ('--o[43 chars]ission-mode', '--allowedTools', '--tools') != ('--o[43 chars]ission-mode', '--allowedTools', '--disallow |
| `M17-swapv-claude-disallowedTools` | value option --disallowedTools treated as a switch | killed | AssertionError: Tuples differ: ('--o[43 chars]ission-mode', '--allowedTools', '--tools') != ('--o[43 chars]ission-mode', '--allowedTools', '--disallow |
| `M17-del-claude-tools` | accepted value option --tools deleted | killed | AssertionError: Tuples differ: ('--o[43 chars]ission-mode', '--allowedTools', '--disallowedTools') != ('--o[43 chars]ission-mode', '--allowedTools', ' |
| `M17-swapv-claude-tools` | value option --tools treated as a switch | killed | AssertionError: Tuples differ: ('--o[43 chars]ission-mode', '--allowedTools', '--disallowedTools') != ('--o[43 chars]ission-mode', '--allowedTools', ' |
| `M17-del-claude-switch-verbose` | accepted switch --verbose deleted | killed | AssertionError: Tuples differ: ('--safe-mode',) != ('--verbose', '--safe-mode') |
| `M17-swaps-claude-verbose` | switch --verbose treated as a value option | killed | AssertionError: Tuples differ: ('--o[56 chars] '--allowedTools', '--disallowedTools', '--tools', '--verbose') != ('--o[56 chars] '--allowedTools', '-- |
| `M17-del-claude-switch-safe-mode` | accepted switch --safe-mode deleted | killed | AssertionError: Tuples differ: ('--verbose',) != ('--verbose', '--safe-mode') |
| `M17-swaps-claude-safe-mode` | switch --safe-mode treated as a value option | killed | AssertionError: Tuples differ: ('--o[58 chars]--allowedTools', '--disallowedTools', '--tools', '--safe-mode') != ('--o[58 chars]--allowedTools', '--di |
| `M17-del-pi-provider` | accepted value option --provider deleted | killed | AssertionError: Tuples differ: ('--mode', '--thinking', '--tools', '--exclud[36 chars]dir') != ('--provider', '--mode', '--thinking', '--too[50 chars] |
| `M17-swapv-pi-provider` | value option --provider treated as a switch | killed | AssertionError: Tuples differ: ('--mode', '--thinking', '--tools', '--exclud[36 chars]dir') != ('--provider', '--mode', '--thinking', '--too[50 chars] |
| `M17-del-pi-mode` | accepted value option --mode deleted | killed | AssertionError: Tuples differ: ('--provider', '--thinking', '--tools', '--exclude-tools', [26 chars]dir') != ('--provider', '--mode', '--thinking', '- |
| `M17-swapv-pi-mode` | value option --mode treated as a switch | killed | AssertionError: Tuples differ: ('--provider', '--thinking', '--tools', '--exclude-tools', [26 chars]dir') != ('--provider', '--mode', '--thinking', '- |
| `M17-del-pi-thinking` | accepted value option --thinking deleted | killed | AssertionError: Tuples differ: ('--p[19 chars] '--tools', '--exclude-tools', '--extension', '--session-dir') != ('--p[19 chars] '--thinking', '--tools |
| `M17-swapv-pi-thinking` | value option --thinking treated as a switch | killed | AssertionError: Tuples differ: ('--p[19 chars] '--tools', '--exclude-tools', '--extension', '--session-dir') != ('--p[19 chars] '--thinking', '--tools |
| `M17-del-pi-tools` | accepted value option --tools deleted | killed | AssertionError: Tuples differ: ('--p[32 chars], '--exclude-tools', '--extension', '--session-dir') != ('--p[32 chars], '--tools', '--exclude-tools', ' |
| `M17-swapv-pi-tools` | value option --tools treated as a switch | killed | AssertionError: Tuples differ: ('--p[32 chars], '--exclude-tools', '--extension', '--session-dir') != ('--p[32 chars], '--tools', '--exclude-tools', ' |
| `M17-del-pi-exclude-tools` | accepted value option --exclude-tools deleted | killed | AssertionError: Tuples differ: ('--p[32 chars], '--tools', '--extension', '--session-dir') != ('--p[32 chars], '--tools', '--exclude-tools', '--extens |
| `M17-swapv-pi-exclude-tools` | value option --exclude-tools treated as a switch | killed | AssertionError: Tuples differ: ('--p[32 chars], '--tools', '--extension', '--session-dir') != ('--p[32 chars], '--tools', '--exclude-tools', '--extens |
| `M17-del-pi-extension` | accepted value option --extension deleted | killed | AssertionError: Tuples differ: ('--p[32 chars], '--tools', '--exclude-tools', '--session-dir') != ('--p[32 chars], '--tools', '--exclude-tools', '--ex |
| `M17-swapv-pi-extension` | value option --extension treated as a switch | killed | AssertionError: Tuples differ: ('--p[32 chars], '--tools', '--exclude-tools', '--session-dir') != ('--p[32 chars], '--tools', '--exclude-tools', '--ex |
| `M17-del-pi-session-dir` | accepted value option --session-dir deleted | killed | AssertionError: Tuples differ: ('--p[32 chars], '--tools', '--exclude-tools', '--extension') != ('--p[32 chars], '--tools', '--exclude-tools', '--exte |
| `M17-swapv-pi-session-dir` | value option --session-dir treated as a switch | killed | AssertionError: Tuples differ: ('--p[32 chars], '--tools', '--exclude-tools', '--extension') != ('--p[32 chars], '--tools', '--exclude-tools', '--exte |
| `M17-del-pi-switch-no-session` | accepted switch --no-session deleted | killed | AssertionError: Tuples differ: ('--no-extensions', '--no-skills', '--no-prompt-[41 chars]nue') != ('--no-session', '--no-extensions', '--no-skills[57  |
| `M17-swaps-pi-no-session` | switch --no-session treated as a value option | killed | AssertionError: Tuples differ: ('--p[48 chars]exclude-tools', '--extension', '--session-dir', '--no-session') != ('--p[48 chars]exclude-tools', '--ext |
| `M17-del-pi-switch-no-extensions` | accepted switch --no-extensions deleted | killed | AssertionError: Tuples differ: ('--n[13 chars]--no-skills', '--no-prompt-templates', '--no-t[22 chars]nue') != ('--n[13 chars]--no-extensions', '--no- |
| `M17-swaps-pi-no-extensions` | switch --no-extensions treated as a value option | killed | AssertionError: Tuples differ: ('--p[51 chars]lude-tools', '--extension', '--session-dir', '--no-extensions') != ('--p[51 chars]lude-tools', '--extens |
| `M17-del-pi-switch-no-skills` | accepted switch --no-skills deleted | killed | AssertionError: Tuples differ: ('--n[32 chars]--no-prompt-templates', '--no-themes', '-c', '--continue') != ('--n[32 chars]--no-skills', '--no-prompt- |
| `M17-swaps-pi-no-skills` | switch --no-skills treated as a value option | killed | AssertionError: Tuples differ: ('--p[47 chars]-exclude-tools', '--extension', '--session-dir', '--no-skills') != ('--p[47 chars]-exclude-tools', '--ex |
| `M17-del-pi-switch-no-prompt-templates` | accepted switch --no-prompt-templates deleted | killed | AssertionError: Tuples differ: ('--n[42 chars]s', '--no-themes', '-c', '--continue') != ('--n[42 chars]s', '--no-prompt-templates', '--no-themes', '-c |
| `M17-swaps-pi-no-prompt-templates` | switch --no-prompt-templates treated as a value option | killed | AssertionError: Tuples differ: ('--p[57 chars]ools', '--extension', '--session-dir', '--no-prompt-templates') != ('--p[57 chars]ools', '--extension',  |
| `M17-del-pi-switch-no-themes` | accepted switch --no-themes deleted | killed | AssertionError: Tuples differ: ('--n[42 chars]s', '--no-prompt-templates', '-c', '--continue') != ('--n[42 chars]s', '--no-prompt-templates', '--no-th |
| `M17-swaps-pi-no-themes` | switch --no-themes treated as a value option | killed | AssertionError: Tuples differ: ('--p[47 chars]-exclude-tools', '--extension', '--session-dir', '--no-themes') != ('--p[47 chars]-exclude-tools', '--ex |
| `M17-del-pi-switch-c` | accepted switch -c deleted | killed | AssertionError: Tuples differ: ('--n[42 chars]s', '--no-prompt-templates', '--no-themes', '--continue') != ('--n[42 chars]s', '--no-prompt-templates', |
| `M17-swaps-pi-c` | switch -c treated as a value option | killed | AssertionError: Tuples differ: ('--p[38 chars]ools', '--exclude-tools', '--extension', '--session-dir', '-c') != ('--p[38 chars]ools', '--exclude-tool |
| `M17-del-pi-switch-continue` | accepted switch --continue deleted | killed | AssertionError: Tuples differ: ('--n[42 chars]s', '--no-prompt-templates', '--no-themes', '-c') != ('--n[42 chars]s', '--no-prompt-templates', '--no-t |
| `M17-swaps-pi-continue` | switch --continue treated as a value option | killed | AssertionError: Tuples differ: ('--p[46 chars]--exclude-tools', '--extension', '--session-dir', '--continue') != ('--p[46 chars]--exclude-tools', '--e |
| `M17-del-codex-sandbox` | accepted value option --sandbox deleted | killed | AssertionError: Tuples differ: ('--color', '--output-last-message', '-o') != ('--sandbox', '--color', '--output-last-message', '-o') |
| `M17-swapv-codex-sandbox` | value option --sandbox treated as a switch | killed | AssertionError: Tuples differ: ('--color', '--output-last-message', '-o') != ('--sandbox', '--color', '--output-last-message', '-o') |
| `M17-del-codex-color` | accepted value option --color deleted | killed | AssertionError: Tuples differ: ('--sandbox', '--output-last-message', '-o') != ('--sandbox', '--color', '--output-last-message', '-o') |
| `M17-swapv-codex-color` | value option --color treated as a switch | killed | AssertionError: Tuples differ: ('--sandbox', '--output-last-message', '-o') != ('--sandbox', '--color', '--output-last-message', '-o') |
| `M17-del-codex-output-last-message` | accepted value option --output-last-message deleted | killed | AssertionError: Tuples differ: ('--sandbox', '--color', '-o') != ('--sandbox', '--color', '--output-last-message', '-o') |
| `M17-swapv-codex-output-last-message` | value option --output-last-message treated as a switch | killed | AssertionError: Tuples differ: ('--sandbox', '--color', '-o') != ('--sandbox', '--color', '--output-last-message', '-o') |
| `M17-del-codex-o` | accepted value option -o deleted | killed | AssertionError: Tuples differ: ('--sandbox', '--color', '--output-last-message') != ('--sandbox', '--color', '--output-last-message', '-o') |
| `M17-swapv-codex-o` | value option -o treated as a switch | killed | AssertionError: Tuples differ: ('--sandbox', '--color', '--output-last-message') != ('--sandbox', '--color', '--output-last-message', '-o') |
| `M17-del-codex-switch-json` | accepted switch --json deleted | killed | AssertionError: Tuples differ: ('--skip-git-repo-check', '--full-auto') != ('--json', '--skip-git-repo-check', '--full-auto') |
| `M17-swaps-codex-json` | switch --json treated as a value option | killed | AssertionError: Tuples differ: ('--sandbox', '--color', '--output-last-message', '-o', '--json') != ('--sandbox', '--color', '--output-last-message',  |
| `M17-del-codex-switch-skip-git-repo-check` | accepted switch --skip-git-repo-check deleted | killed | AssertionError: Tuples differ: ('--json', '--full-auto') != ('--json', '--skip-git-repo-check', '--full-auto') |
| `M17-swaps-codex-skip-git-repo-check` | switch --skip-git-repo-check treated as a value option | killed | AssertionError: Tuples differ: ('--sandbox', '--color', '--output-last-message', '-o', '--skip-git-repo-check') != ('--sandbox', '--color', '--output- |
| `M17-del-codex-switch-full-auto` | accepted switch --full-auto deleted | killed | AssertionError: Tuples differ: ('--json', '--skip-git-repo-check') != ('--json', '--skip-git-repo-check', '--full-auto') |
| `M17-swaps-codex-full-auto` | switch --full-auto treated as a value option | killed | AssertionError: Tuples differ: ('--sandbox', '--color', '--output-last-message', '-o', '--full-auto') != ('--sandbox', '--color', '--output-last-messa |

## Notes on the table shape

- `M14` covers the root/HEAD binding: lexical and resolved containment (log directory and a symlinked log
  file), the project-before-convention order, cwd HEAD versus log-root HEAD, case sensitivity, and the
  no-project refusal.
- `M15` covers the stored-copy search: unequal/CRLF bytes, the tracking requirement, nested files, an escaping
  symlink, the searched slice, and hashing a fresh read instead of the owned bytes.
- `M16` covers the argv decision: an unsupported harness, an unknown option (with and without consuming its
  value), a caller positional prompt, repeated switches, and model equality/occurrence.
- `M17` is one independent subedit per accepted option plus the two arity swaps per option, so every entry of
  R7's closed table is separately removed, treated as a switch, treated as a value option, and checked for
  duplicate acceptance (`--safe-mode`, `-e`/`--extension`, `-c`/`--continue`, `-o`/`--output-last-message`).
  61 rows: 3 named (duplicate safe-mode, safe-mode refused altogether, Pi provider conflict) + 58 per-option.
- `M18` covers the Pi link: an in-tree or missing session directory, continue without a directory, null
  historical metadata, each of the project/slice/seat/model filters, open and refusal rows, mixed aliases, a
  switch with `=VALUE`, and omitted `pi_session_dir` metadata.
- Two rows first survived and are the reason the follow-up commit `test(pf): root the slice from the log and pin
  per-option arity` exists: "log-root HEAD instead of cwd HEAD" and "wrong slice searched for the stored copy"
  could not be seen while the slice root was taken from cwd. The root is now discovered from the log's parent
  (R7: "enumerate root by Git top-level discovery from the existing log parent") and both rows are killed.
  The per-option loop also asserts that each accepted option survives into the handoff argv, so a table
  deletion is caught behaviourally, not only by the table pin.
