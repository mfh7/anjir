# herdr for anjir2

herdr is a terminal workspace manager for AI coding agents. anjir2 runs each agent (the writer and the reviewer) in
its own herdr pane, opens the board in one more, and reads the state of each pane to know whether the agent is
working, waiting or gone. Everything on this page was checked with herdr 0.9.5.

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

Once herdr is open, start a pane inside your repository and run anjir2 there (`anjir2 init` once, then
`anjir2 run "<task>"`).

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
