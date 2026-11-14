"""VERDICT-GUARD mut-1: why the 10 in-scope survivors are equivalent mutants.

Every one of them changes only the CASE of an SQL keyword, a table/column identifier or a column list in a
SQLite statement (or the `PRAGMA` keyword). SQLite's SQL parser is case-insensitive for keywords and for
unquoted identifiers (``sqlite3`` docs, "SQL As Understood By SQLite": ``Keywords and identifiers are
case-insensitive``), and the dict key of a result row comes from the column's declared spelling, so a
`SELECT ID,PHASE` over `seat_runs` still yields the keys `id` and `phase`: the code reads `row["id"]`,
`row["phase"]` and never an upper-case key. This script runs each mutated statement/PRAGMA against an
in-memory ledger of the production declaration and shows the row keys and values are identical.
"""
import sqlite3
import sys

sys.path.insert(0, ".")
import anjirlib.core.db as db  # noqa: E402

COLS = ("id,phase,seat,model,started_at,verdict", "ID,PHASE,SEAT,MODEL,STARTED_AT,VERDICT")
PRAGMAS = ("PRAGMA table_info(seat_runs)", "pragma table_info(seat_runs)", "PRAGMA TABLE_INFO(SEAT_RUNS)")
INSERT_HEAD = ("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,",
               "insert into seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,",
               "INSERT INTO SEAT_RUNS(ID,SLICE,PHASE,SEAT,MODEL,PROJECT_ID,COMMAND,CWD,LOG,STARTED_AT,")
INSERT_TAIL = ("override_reason,actor,seat_address,harness_ref,task) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
               "override_reason,actor,seat_address,harness_ref,task) values(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
               "OVERRIDE_REASON,ACTOR,SEAT_ADDRESS,HARNESS_REF,TASK) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)")


def fresh():
    conn = sqlite3.connect(":memory:", isolation_level=None)
    conn.row_factory = sqlite3.Row
    conn.executescript(db.SCHEMA)
    conn.execute("ALTER TABLE seat_runs ADD COLUMN task TEXT")
    return conn


def rows_for(columns):
    conn = fresh()
    conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,"
                 "ended_at,verdict,task) VALUES('r-b','r3-1','code-review','code-reviewer','claude-opus-5-5',"
                 "'p1','c','/w','/l',2.0,3.0,'blocking','T2')")
    conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,"
                 "ended_at,verdict,task) VALUES('r-a','r3-1','code-review','code-reviewer','claude-opus-5-5',"
                 "'p1','c','/w','/l',1.0,3.0,'ok',NULL)")
    out = [(list(row.keys()), tuple(row)) for row in
           conn.execute(f"SELECT {columns} FROM seat_runs WHERE slice=? AND project_id IS ? AND "
                        "(kind IS NULL OR kind='seat') ORDER BY started_at,id", ("r3-1", "p1"))]
    conn.close()
    return out


def has_task(pragma):
    conn = fresh()
    found = any(row[1] == "task" for row in conn.execute(pragma))
    conn.close()
    return found


def inserted(head, tail):
    conn = fresh()
    conn.execute(head + tail, ("r-new", "r3-1", "code-review", "code-reviewer", "claude-opus-5-5", "p1", "c",
                               "/w", "/l", 1.0, "why", "a-1", "code-reviewer@p1", "h-1", "T7"))
    row = dict(conn.execute("SELECT * FROM seat_runs WHERE id='r-new'").fetchone())
    conn.close()
    return row


def main():
    base = rows_for(COLS[0])
    print("baseline rows:", base)
    for columns in COLS[1:]:
        print(f"columns {columns!r} -> identical: {rows_for(columns) == base}")
    for pragma in PRAGMAS:
        print(f"{pragma!r} -> {has_task(pragma)}")
    base_row = inserted(INSERT_HEAD[0], INSERT_TAIL[0])
    print("baseline inserted:", base_row)
    for head in INSERT_HEAD[1:]:
        print(f"head {head[:40]!r}... -> identical: {inserted(head, INSERT_TAIL[0]) == base_row}")
    for tail in INSERT_TAIL[1:]:
        print(f"tail {tail[:40]!r}... -> identical: {inserted(INSERT_HEAD[0], tail) == base_row}")


main()
