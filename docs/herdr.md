# herdr for anjir2

herdr is a terminal workspace manager for AI coding agents. anjir2 runs each agent (the writer and the reviewer) in
its own herdr pane, opens the board in one more, and reads the state of each pane to know whether the agent is
working, waiting or gone. Everything on this page was checked with herdr 0.9.5.

The page covers how to install herdr, start it and attach to it, how to start anjir2 in a new repository, what keeps
running when a client or the server stops, how to use herdr over SSH, the daily operations on workspaces, tabs and
panes (including the panes anjir2 owns), and troubleshooting.

## Why anjir2 runs inside herdr

herdr gives each of its panes the environment variable `HERDR_PANE_ID`. When you run `anjir2 run` in a herdr pane,
anjir2 takes that pane as the manager pane:

- it remembers the pane, so the watchdog can read its state;
- it opens the agent panes in a column to the right of it;
- it opens the board, starts the watchdog and feeds the architect pane, if you set one;
- when the task ends, it writes one line with the result into the pane.

If `HERDR_PANE_ID` is empty, because you started `anjir2 run` in a plain terminal, the run is not refused, but it
skips all of the above: no board, no watchdog, no architect feed and no result line. It still asks herdr for a pane
for the agent, and herdr splits whichever pane has focus or opens a new tab. If herdr can do neither, for example
because no herdr server is running, the run fails with an error that contains `pane split and tab create both
failed`. Start anjir2 from a pane inside herdr, as step 2 of the Quick start in the README says.

## Install and check the version

On macOS, herdr is in Homebrew:

```bash
brew install herdr
```

For other systems, follow the install page on herdr's own site, https://herdr.dev.

herdr has two parts: a client (the program you see in your terminal) and a server (the process that owns the panes).
Both must run the same version. Check it with:

```bash
herdr status
```

The output has a `client:` block and a `server:` block. Compare the two `version:` lines, and look for
`endpoint_compatible: yes` in the server block. The same output shows the socket the server listens on.

## Start and attach

```bash
herdr
```

With no arguments, `herdr` starts the persistent default session, or attaches to it when it already runs. The
default session keeps its socket under `~/.config/herdr`.

You can keep more than one session, each with its own name:

```bash
herdr --session <name>        # use or create a named session
herdr session list            # every session, with its status, directory and socket
herdr session attach <name>   # attach to a session
herdr session stop <name>     # stop a session
herdr session delete <name>   # delete a stopped session
```

Once herdr is open, follow [Start anjir2 in a new repository](#start-anjir2-in-a-new-repository).

## Start anjir2 in a new repository

From an open herdr to the first task in a repository, with the manager session and the optional architect pane:

1. Open herdr ([Start and attach](#start-and-attach)).
2. Create a workspace for the repository: `prefix+shift+n`, or `herdr workspace create --cwd <repo path>`; the
   Workspaces table under [Daily operations](#daily-operations) holds the details.
3. In the workspace's pane, `cd` into the repository. The working tree must be clean: a run in a dirty repository
   is refused.
4. Once per machine, install the skills: `anjir2 install` writes them into every harness whose config folder
   exists, `anjir2 install <harness>` into one. The two used below are the manager and architect skills:
   `/anjir2-manager` and `/anjir2-architect` in Claude Code, `/skill:anjir2-manager` and `/skill:anjir2-architect`
   in Pi. For Claude Code seats, run `anjir2 install claude`: a bare `anjir2 install` skips Claude
   when its profile folder does not exist yet. The first output line names the Claude profile the skills go to,
   `Claude profile: <dir> (<source>)`. When a bare `claude` in this shell would use another profile, one more line
   follows with `Start each seat session with: CLAUDE_CONFIG_DIR=<dir> claude`; steps 6 and 7 use that
   command. This step runs before `anjir2 init`, so on a new repository the profile is `~/.claude`. If you later set
   `claude.home` for the repository, run `anjir2 install claude` again inside it. Install also offers plugins for
   claude, pi and codex, and it asks before it installs one. Then `anjir2 install claude` offers three anjir2
   hooks for the profile's `settings.json`: the seat context after `/clear` (SessionStart), the guard that keeps the
   manager from opening a question menu (PreToolUse), and the language line (UserPromptSubmit). One `[y/N]` question
   covers them all, default no. The refresh after `/clear` needs the SessionStart hook: answer `y`, or add the
   snippet it prints to that file by hand. For Pi seats, `anjir2 install pi` offers
   the delivery receiver (`[y/N]`, default no). `anjir2 say` reaches a Pi seat directly only with that receiver: answer `y`,
   then start or restart the Pi seat session. If install printed a `PI_CODING_AGENT_DIR` warning, start each Pi
   seat with the command at the end of that warning. Install then checks herdr's agent integration and prints one
   line for each of claude and pi it set up. When a line reads `herdr integration: <h> is not installed in
   <profile>; anjir2 say reaches a <h> seat directly only with it. Run: <prefix>herdr integration install <h>, then
   restart the <h> seat sessions.`, run that command as printed, profile prefix included, then start or restart
   those seat sessions. Without the integration, `anjir2 say` cannot reach the seat directly and falls back to the
   inbox: it writes the message to a file and types a pointer line into the pane. For Claude seats, install may
   also print `note: anjir2 starts Claude workers with --dangerously-skip-permissions. Claude asks once per profile to accept that mode, and a worker pane waits on
   that question. Accept it before your first run: <prefix>claude --dangerously-skip-permissions, answer 'Yes, I
   accept', then /exit.` Do that once per profile before the first run; otherwise the first worker pane waits on
   that question.
5. Once per repository, run `anjir2 init`. It writes `.anjir2/project.toml`, asks for the test command when it
   cannot find one, proposes a writer and a reviewer from the harnesses on your PATH, with a yes or no question
   for each seat, and adds the ledger, the report inbox and the gate folder to the repository's own exclude file,
   `<git common dir>/info/exclude`; `.gitignore` is left alone. While git does not track `.anjir2/project.toml`, init adds
   that file to the exclude file too, so nothing must be committed before the first run. If you choose to track
   `.anjir2/project.toml`, commit it before you ask for work: in the default squash mode a run needs a clean
   repository (apply mode starts on a dirty one; see [Land modes](../README.md#land-modes) in the README). For the seat choice, see the
   [Quick start](../README.md#quick-start) in the README and [seats.md](seats.md).
6. In that pane, start the agent CLI and type the manager skill command: `/anjir2-manager` in Claude Code,
   `/skill:anjir2-manager` in Pi. Pi's skill command is `/skill:<name>`; without it, Pi's model picks skills on its
   own and may load a different one than the pane needs (Pi's own `docs/skills.md`). For Claude Code, start it with
   the command that install printed after `Start each seat session with:`, that is `CLAUDE_CONFIG_DIR=<dir> claude`; a warning line
   ends with a note in parentheses on keeping the shell's profile, which is not part of the command. Plain `claude`
   is right only when install printed the `Claude profile:` line and no `Start each seat session with:` line. If it
   printed no `Claude profile:` line, run `anjir2 install claude` first. For Pi, use the
   `PI_CODING_AGENT_DIR=<dir> pi` command when install printed one, else plain `pi`. Ask for the work in plain words. The
   manager runs `anjir2 run "<task>"` in that pane, which becomes the manager pane, and the board
   and the watchdog start by themselves ([Why anjir2 runs inside herdr](#why-anjir2-runs-inside-herdr)).
7. Optional, an architect pane: open a second pane, for example with a split in the same workspace (`prefix+v`).
   Start the agent CLI there the same way as in step 6 and type `/anjir2-architect` in Claude Code or
   `/skill:anjir2-architect` in Pi. Read that pane's id with `echo $HERDR_PANE_ID` inside it, or with
   `herdr pane list`, then run `anjir2 set architect.pane <pane id>` in the repository. An empty value clears the
   setting.

   You do not have to place the pane yourself. anjir2 moves the architect pane under the manager pane, in the
   manager's tab, so the workers and the board keep the column to the right of the manager. It does so at three
   moments:

   - when `anjir2 set architect.pane` stores the pane and anjir2 already knows the manager pane. Before the first
     `anjir2 run` it does not know the manager pane yet, so the set only stores the pane;
   - when `anjir2 run` starts inside herdr and stores the pane it runs in as the manager pane;
   - right after the split that opens the worker column. This move prints nothing when it fails.

   anjir2 pulls the architect pane in from another tab or another workspace too. herdr gives a pane that comes from
   another workspace a new id; anjir2 stores that id as `architect.pane` and prints `anjir2: architect pane is now
   <id>` on stderr.

   When a move cannot be made, anjir2 prints `anjir2: architect pane not stacked: <reason>` on stderr and goes on.
   It refuses when the architect pane is the manager pane, and when either pane's working directory is not in this
   repository (when it is the architect pane, `anjir2 set` prints `anjir2: architect pane not labelled: <reason>`
   instead and moves nothing). herdr 0.9.5 does not move a pane inside its own tab, so when both panes share a tab,
   anjir2 first moves the architect pane out to a tab of its own. If the move back then fails, the reason may end
   with `; it is in tab <tab id>`; anjir2 adds that part only when herdr can still tell it the pane's tab.

You talk to the manager pane. The panes anjir2 opens for a task are its own while the task runs
([Panes anjir2 owns](#panes-anjir2-owns)).

## What keeps running, and what stops

The herdr server runs in its own session, without a terminal. Your terminal only holds a client.

When the client stops (you close the terminal window, a terminal multiplexer kills the pane that held herdr, or an SSH
link drops), the server and every pane keep running, and so does every agent and every `anjir2 run` inside them. Run
`herdr` again to attach.

`herdr server stop` ends every pane. Every agent anjir2 runs stops with it, and so do your own panes, such as the
one where you ran `anjir2 run`. A crash of the server has the same effect. Do not stop the server while tasks run.

A reboot of the machine stops the server, so it counts as a server stop.

After a server stop or a crash, herdr may restore the panes as empty shells. If the herdr integration for your agent
is installed, it may start the agent again, but idle. anjir2 never starts an agent again by itself. To pick up a task
whose writer was cut off:

1. In the restored pane, in the task's worktree, make sure the agent is there. If it is not, start it with its
   `--continue` option (for example `claude --continue`).
2. Send the agent the prompt `continue`.
3. Run `anjir2 resume T-n`.

If you run `anjir2 resume` too early, its refusal prints the first two steps. If the pane no longer exists at all,
herdr may have restored it under another id. anjir2 does not guess which one: the refusal tells you to find it with
`herdr pane list`, and to close the task with `anjir2 close T-n "<reason>"` or land its worktree by hand.

A task that stopped for a cause outside the work itself, for example a provider quota, goes on with:

```bash
anjir2 continue T-n            # run the stopped task on from its stage boundary
anjir2 continue T-n --dry-run  # print the plan only
```

## Use herdr from another machine over SSH

You can attach to the herdr server of another machine and follow your tasks from there:

```bash
herdr --remote <ssh-target>
herdr --remote <ssh-target> --session <name>
```

`<ssh-target>` is the machine you would give `ssh`. herdr must be installed on both machines, at the same version;
check with `herdr status` on each.

herdr adds SSH keepalive options (an interval of 15 seconds and a count of 4) unless your own SSH config sets them.

To move from a local client to a remote one, attach from the new machine first and check that you see your panes.
Only then close the old client; the panes keep running when it closes.

If the connection drops, run `herdr --remote <ssh-target>` again.

herdr can also keep a list of saved machines: `herdr machine add`, `herdr machine list` and `herdr machine reconnect`
(see `herdr machine --help`).

## Do not start herdr inside herdr

By default herdr refuses to start inside one of its own panes, with the message "nested herdr is disabled by default".
Run `herdr` from a plain terminal, not from a herdr pane.

## Daily operations

herdr arranges terminals in three levels. A workspace holds tabs, and a tab holds panes; each pane is one terminal.
The sidebar lists the workspaces and calls them spaces.

Most keys start with the prefix key, `ctrl+b` by default. A binding written `prefix+x` means: press `ctrl+b`, let go,
then press `x`. `prefix+shift+n` means `ctrl+b`, then `shift+n`. `prefix+?` opens herdr's own help screen.

The keys below are herdr's defaults, checked with herdr 0.9.5. You can change any of them in the `[keys]` table of
`config.toml`; `herdr --help` prints where that file is. `herdr --default-config` prints every action with its default
key. After you edit the file, `prefix+shift+r` or `herdr server reload-config` loads it again, and
`herdr config reset-keys` backs the file up and removes your own key bindings.

The commands work from any pane and talk to the running server. Most of them print JSON. They take ids, which you
read from the list commands; inside a pane, `$HERDR_PANE_ID` holds that pane's id.

```bash
herdr workspace list
herdr tab list --workspace <workspace-id>
herdr pane list --workspace <workspace-id>
```

### Screens and the mouse

- `prefix+?` opens the help screen, and `prefix+s` opens the settings screen.
- `prefix+w` opens the workspace picker, where you choose a workspace to switch to.
- `prefix+b` shows or hides the sidebar.
- With the mouse, you can click in herdr's interface, scroll a pane's scrollback with the wheel, and right-click a
  pane to open herdr's pane menu. Text you select with the mouse is copied. To let your terminal handle clicks instead,
  set `mouse_capture = false` in the `[ui]` table.

### Workspaces

| Operation                    | Default key      | Command                                         |
|------------------------------|------------------|-------------------------------------------------|
| Create a workspace           | `prefix+shift+n` | `herdr workspace create [--cwd PATH] [--label TEXT]` |
| Pick and switch to one       | `prefix+w`       | `herdr workspace focus <workspace-id>`          |
| Rename the workspace         | `prefix+shift+w` | `herdr workspace rename <workspace-id> <label>` |
| Close the workspace          | `prefix+shift+d` | `herdr workspace close <workspace-id>`          |

`workspace create` also takes `--focus` or `--no-focus`. Without `--cwd`, the new workspace starts in the directory
set by `new_cwd` in the `[terminal]` table (by default, the directory of the pane or workspace it came from).
By default herdr asks you to confirm before it closes a workspace (`confirm_close` in the `[ui]` table). Keys to
move to the next or previous workspace, or to switch by number, exist (`next_workspace`, `previous_workspace`,
`switch_workspace`) but have no default; set them in `[keys]` if you want them.

```bash
herdr workspace create --cwd ~/code/my-repo --label my-repo
```

### Tabs

| Operation                | Default key                 | Command                                 |
|--------------------------|-----------------------------|-----------------------------------------|
| New tab                  | `prefix+c`                  | `herdr tab create [--workspace <workspace-id>] [--cwd PATH] [--label TEXT]` |
| Rename the tab           | `prefix+shift+t`            | `herdr tab rename <tab-id> <label>`     |
| Next or previous tab     | `prefix+n`, `prefix+p`      | `herdr tab focus <tab-id>`              |
| Switch to tab 1 to 9     | `prefix+1` to `prefix+9`    | `herdr tab focus <tab-id>`              |
| Close the tab            | `prefix+shift+x`            | `herdr tab close <tab-id>`              |

By default the new-tab key asks for a name first (`prompt_new_tab_name` in `[ui]`). `move_tab_previous` and
`move_tab_next` change a tab's place in the row; they have no default key.

### Panes

| Operation                         | Default key                       | Command                                    |
|-----------------------------------|-----------------------------------|--------------------------------------------|
| Split vertically                  | `prefix+v`                        | see the split command below                |
| Split horizontally                | `prefix+minus`                    | see the split command below                |
| Move focus left, down, up, right  | `prefix+h`, `prefix+j`, `prefix+k`, `prefix+l` | `herdr pane focus --direction left`        |
| Focus the next or previous pane   | `prefix+tab`, `prefix+shift+tab`  |                                            |
| Resize                            | `prefix+r` (resize mode)          | `herdr pane resize --pane <pane-id> --direction left --amount <number>` |
| Zoom the pane in or out           | `prefix+z`                        | `herdr pane zoom <pane-id> --toggle`       |
| Rename the pane                   | `prefix+shift+p`                  | `herdr pane rename <pane-id> <label>`      |
| Close the pane                    | `prefix+x`                        | `herdr pane close <pane-id>`               |
| Swap with a neighbour             |                                   | `herdr pane swap --pane <pane-id> --direction left` |
| Move to another tab or workspace  |                                   | `herdr pane move <pane-id> --tab <tab-id>` |
| Edit the scrollback               | `prefix+e`                        |                                            |
| Detach the client                 | `prefix+q`                        |                                            |

`herdr pane split <pane-id> --direction right` (or `down`) splits a pane by command; `--cwd PATH` sets the new
pane's directory, and `--no-focus` keeps focus where it is. The directions of `focus`, `resize` and `swap` are
`left`, `right`, `up` and `down`. `pane zoom` takes `--on` or `--off` in place of `--toggle`, and
`pane rename <pane-id> --clear` removes a label. `pane move` can also take `--new-tab`, `--workspace <workspace-id>`
or `--new-workspace`. A pane moved into another workspace gets a new pane id.

`prefix+r` opens resize mode. To resize without that mode, bind `resize_pane_left`, `resize_pane_down`,
`resize_pane_up` and `resize_pane_right` in `[keys]` (the default config suggests `ctrl+shift+alt+left` and so on);
they have no default.

Closing the last pane in herdr's interface asks for confirmation; `herdr pane close` does not ask. Detaching
(`prefix+q`) leaves the server and every pane running, as described in
[What keeps running, and what stops](#what-keeps-running-and-what-stops).

### Panes anjir2 owns

`anjir2 run` opens a pane for the writer, one for the reviewer when the task has a review (the reviewed and spec
tiers) and one for the board, and follows each of them by its pane id. Treat these panes as anjir2's while the task runs.

- If you close a writer or reviewer pane while its task runs, `anjir2 resume` refuses that task: see
  [The writer's pane is gone](#the-writers-pane-is-gone).
- Moving one of these panes to another workspace gives it a new id, while anjir2 keeps following the old one.
- anjir2 labels its panes so you can tell them apart: the task id and the seat (for example `T-n code-writer`), and
  `board` for the board. Renaming such a pane changes only what you see. The task goes on, because anjir2 follows
  the pane id and never reads the label.
- The pane where you ran `anjir2 run` is the manager pane: the session in it is where you talk to anjir2's manager,
  and anjir2 writes the task's result line there.
- anjir2 also labels the two panes you open yourself, when they are in the repository (their working directory is
  in the same repository): the manager pane gets `<repo folder name> manager` when `anjir2 run` stores it as
  `manager.pane`, and the architect pane gets `<repo folder name> architect` when `anjir2 set architect.pane <pane
  id>` stores it. A pane in another repository and an empty value get no label. If the rename fails, anjir2 prints
  one line, `anjir2: manager pane not labelled: <error>` or `anjir2: architect pane not labelled: <error>`, and goes
  on. Renaming these panes also changes only what you see.

## Troubleshooting

### The board did not open

The board opens by itself only when `anjir2 run` runs inside a herdr pane, and not after `anjir2 set board off` or
with `--no-board`. To open it by hand, run `anjir2 board` in a pane in the repository, or `anjir2 board --repo DIR`
from anywhere.

### `anjir2 run` started outside herdr

You get no board, no watchdog and no result line, and the agent pane opens next to whichever pane has focus. If no
herdr server runs, the run fails with `pane split and tab create both failed`. Start `herdr`, open a pane in the
repository and run the task again.

### The client and server versions differ

`herdr status` shows two different `version:` lines, or no `endpoint_compatible: yes`. Update herdr with the tool you
installed it with, on every machine you use. A restart of the server is a server stop, so wait until no task runs.

### The writer's pane is gone

`anjir2 resume` refuses a task whose writer pane no longer exists. The work stays in the task's worktree. Close the
task with `anjir2 close T-n "<reason>"`. If the task stopped for an outside cause, `anjir2 continue T-n` may run it
on instead.

### Panes of finished tasks are still open

With `keep_panes` on, anjir2 leaves them open. `anjir2 clean` closes them, and `anjir2 clean T-n` closes only that
task's panes. Panes that are already gone are skipped.
