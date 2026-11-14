"""R3 R7 -- `anjir ui`: print the token-bearing link of the running local page.

`add_parser` registers the one subcommand on main's subparsers (next to `serve`, whose `--host`/`--port`
defaults it shares); `run` owns the whole decision: the host check against `api_http.LOCAL_HOSTS`, the read
token, the server-state line and the optional browser launch. The API module is imported at call time, exactly
like the `serve` arm, so registering this subtree does not load the operation registry on every CLI run.

The command writes nothing. `api_http.read_token()` is called without `create`, so a missing token file is a
refusal naming its path, never a fresh token; no directory, lock or ledger is touched either. A host outside
`LOCAL_HOSTS` and a refused token exit 2 with one diagnostic (the generic handler prints the `AnjirError`).
A server that is not running is one stderr line and still exit 0, because the printed link is what the page
needs. `--open` keeps the decided one-step `webbrowser.open(URL)` behaviour (spec D13): the token may be
visible in the launcher's process argv while it runs, and the printed URL is itself a secret.
"""
import sys
import webbrowser

from anjirlib.core.errors import AnjirError

NOT_RUNNING = "server not running: start `anjir serve`"
OPEN_FAILED = "could not open a browser; open the printed URL yourself"


def add_parser(subparsers):
    """Register `anjir ui [--host HOST] [--port PORT] [--open]`; the defaults match `serve`."""
    parser = subparsers.add_parser("ui")
    parser.add_argument("--host", default="127.0.0.1")
    parser.add_argument("--port", type=int, default=7788)
    parser.add_argument("--open", action="store_true")
    return parser


def run(args):
    """Print `http://HOST:PORT/ui#token=TOKEN` and return the exit code; every failure is one diagnostic."""
    from anjirlib.api import http as api_http
    if args.host not in api_http.LOCAL_HOSTS:
        raise AnjirError(f"ui binds to localhost only, not {args.host}", 2)
    try:
        token = api_http.read_token()
    except FileNotFoundError:
        raise AnjirError(f"no read token at {api_http.token_path()}; start `anjir serve` first", 2) from None
    except RuntimeError as error:
        raise AnjirError(str(error), 2)
    if api_http.server_state()[0] != "running":
        print(NOT_RUNNING, file=sys.stderr)
    url = f"http://{args.host}:{args.port}/ui#token={token}"
    print(url)
    if args.open and not webbrowser.open(url):
        print(OPEN_FAILED, file=sys.stderr)
        return 1
    return 0
