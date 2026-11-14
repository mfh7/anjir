import json, glob, os, collections, datetime as dt
# Sum Claude Code usage per day / project / model from local transcripts (dedup by message id).
root = os.path.expanduser("~/.claude/projects")
seen = set(); agg = collections.defaultdict(lambda: [0,0,0,0,0])  # in, out, cache_read, cache_write, msgs
import sys
since = dt.datetime.fromisoformat(sys.argv[1] if len(sys.argv) > 1 else "2026-09-21")
for f in glob.glob(f"{root}/**/*.jsonl", recursive=True):
    proj = f[len(root)+1:].split("/")[0].replace("-Users-user-","")
    try:
        for line in open(f, errors="ignore"):
            if '"usage"' not in line: continue
            try: r = json.loads(line)
            except Exception: continue
            m = r.get("message") or {}
            u = m.get("usage"); mid = m.get("id") or r.get("uuid")
            if not u or not m.get("model") or mid in seen: continue
            seen.add(mid)
            ts = r.get("timestamp","")[:10]
            if not ts or dt.datetime.fromisoformat(ts) < since: continue
            k = (ts, proj, m["model"])
            a = agg[k]; a[0]+=u.get("input_tokens",0); a[1]+=u.get("output_tokens",0)
            a[2]+=u.get("cache_read_input_tokens",0); a[3]+=u.get("cache_creation_input_tokens",0); a[4]+=1
    except Exception: pass
by_day = collections.defaultdict(lambda:[0,0,0,0,0]); by_proj = collections.defaultdict(lambda:[0,0,0,0,0]); by_model = collections.defaultdict(lambda:[0,0,0,0,0])
for (d,p,mo),v in agg.items():
    for t,key in ((by_day,d),(by_proj,p),(by_model,mo)):
        for i in range(5): t[key][i]+=v[i]
fmt = lambda v: f"in={v[0]/1e3:.0f}K out={v[1]/1e3:.0f}K cr={v[2]/1e6:.1f}M cw={v[3]/1e6:.2f}M msgs={v[4]}"
print("== by day"); [print(k, fmt(v)) for k,v in sorted(by_day.items())]
print("== by project (top)"); [print(k, fmt(v)) for k,v in sorted(by_proj.items(), key=lambda x:-x[1][1])[:10]]
print("== by model"); [print(k, fmt(v)) for k,v in sorted(by_model.items(), key=lambda x:-x[1][1])]
