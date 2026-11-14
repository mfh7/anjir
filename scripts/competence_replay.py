"""COMPETENCE R9: read-only replay of old runs, the evidence for THRESHOLDS.

python3 scripts/competence_replay.py LEDGER_COPY [--out FILE]

The copy is opened through a SQLite read-only URI, never through `db.connect` (which migrates). Only the base
`seat_runs` columns are used, so a ledger without the COMPETENCE columns or table replays the same way.
Nothing is written to the ledger; `--out` writes the printed text to a separate file.
"""
import argparse
import sqlite3
import statistics
import sys
from pathlib import Path

REVIEW_PHASES = ("first-pass", "code-review", "qa")
TABLE_PHASES = ("develop",) + REVIEW_PHASES
DAY = 86400.0


class ReplayError(Exception):
    pass


def _open_readonly(path):
    p = Path(path)
    if not p.is_file():
        raise ReplayError(f"competence_replay: {path}: no such ledger copy")
    try:
        conn = sqlite3.connect(p.resolve().as_uri() + "?mode=ro", uri=True)
    except sqlite3.Error as error:
        raise ReplayError(f"competence_replay: {path}: {error}")
    return conn


def load_runs(path):
    """Executed (`kind` NULL or `seat`) runs of the replayed phases, in a stable order."""
    conn = _open_readonly(path)
    try:
        columns = {row[1] for row in conn.execute("PRAGMA table_info(seat_runs)")}
        if not columns:
            raise ReplayError(f"competence_replay: {path}: no seat_runs table")
        need = {"id", "slice", "phase", "model", "started_at", "ended_at", "verdict"}
        if not need <= columns:
            raise ReplayError(f"competence_replay: {path}: seat_runs lacks {', '.join(sorted(need - columns))}")
        kind = "kind" if "kind" in columns else "NULL"
        project = "project_id" if "project_id" in columns else "NULL"
        marks = ",".join("?" * len(TABLE_PHASES))
        sql = (f"SELECT id, {project}, slice, phase, model, started_at, ended_at, verdict FROM seat_runs "
               f"WHERE ({kind} IS NULL OR {kind}='seat') AND phase IN ({marks}) ORDER BY started_at, id")
        return [tuple(row) for row in conn.execute(sql, TABLE_PHASES)]
    except sqlite3.Error as error:
        raise ReplayError(f"competence_replay: {path}: {error}")
    finally:
        conn.close()


def pairs(runs):
    """-> [(model, result, at)]: each develop run with the first later review run of each review phase
    (same project and slice, verdict `ok` or `blocking`); `blocking` is a fail."""
    by_slice = {}
    for run in runs:
        by_slice.setdefault((run[1], run[2]), []).append(run)
    out = []
    for group in by_slice.values():
        for dev in group:
            if dev[3] != "develop":
                continue
            ready = dev[6] if dev[6] is not None else dev[5]
            for phase in REVIEW_PHASES:
                for rev in group:
                    if rev[3] == phase and rev[7] in ("ok", "blocking") and rev[5] >= ready:
                        out.append((dev[4], "ok" if rev[7] == "ok" else "fail", rev[5]))
                        break
    return out


def _days(values):
    return "-" if not values else f"{min(values):.2f} {statistics.median(values):.2f} {max(values):.2f}"


def render(path):
    runs = load_runs(path)
    found = pairs(runs)
    lines = [f"competence replay: {Path(path).name}",
             f"executed runs read: {len(runs)}",
             "pair: a develop run with the first later run of each phase first-pass, code-review, qa "
             "(same project and slice, verdict ok or blocking); blocking counts as fail",
             "",
             "model | pairs | ok | fail | fail_fraction | spacing_days min median max"]
    models = sorted({m or "-" for m, _, _ in found})
    for model in models:
        mine = sorted(at for m, _, at in found if (m or "-") == model)
        ok = sum(1 for m, r, _ in found if (m or "-") == model and r == "ok")
        fail = len(mine) - ok
        gaps = [(b - a) / DAY for a, b in zip(mine, mine[1:])]
        lines.append(f"{model} | {len(mine)} | {ok} | {fail} | {fail / len(mine):.3f} | {_days(gaps)}")
    if not models:
        lines.append("(no pairs)")
    lines += ["", "model | phase | runs | none | none_fraction"]
    counts = {}
    for run in runs:
        cell = counts.setdefault(((run[4] or "-"), run[3]), [0, 0])
        cell[0] += 1
        cell[1] += run[7] == "none"
    for (model, phase) in sorted(counts, key=lambda k: (k[0], TABLE_PHASES.index(k[1]))):
        total, none = counts[(model, phase)]
        lines.append(f"{model} | {phase} | {total} | {none} | {none / total:.3f}")
    if not counts:
        lines.append("(no runs)")
    return "\n".join(lines) + "\n"


def main(argv=None, stdout=None, stderr=None):
    stdout = stdout or sys.stdout
    stderr = stderr or sys.stderr
    parser = argparse.ArgumentParser(prog="competence_replay.py", add_help=True)
    parser.add_argument("ledger")
    parser.add_argument("--out")
    try:
        args = parser.parse_args(argv)
    except SystemExit as exit_:
        return 2 if exit_.code else 0
    try:
        text = render(args.ledger)
    except ReplayError as error:
        print(str(error).splitlines()[0], file=stderr)
        return 2
    stdout.write(text)
    if args.out:
        try:
            Path(args.out).write_text(text, encoding="utf-8")
        except OSError as error:
            print(f"competence_replay: {args.out}: {error.strerror or error}", file=stderr)
            return 2
    return 0


if __name__ == "__main__":
    sys.exit(main())
