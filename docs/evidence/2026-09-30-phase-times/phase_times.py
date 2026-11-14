# Extract headless seat runs (codex exec / codex-p / claude -p / opencode run) from anjir transcripts,
# classify by slice and phase, report active time per phase (union of run intervals).
import json, glob, re, sys, os
from datetime import datetime, timezone, timedelta
D = os.path.expanduser('~/.claude/projects/-Users-user-VSCode-anjir')
RUNNER = re.compile(r'(codex exec|codex-p \w+ exec|claude -p|opencode run)')
def ts(s): return datetime.fromisoformat(s.replace('Z', '+00:00'))
runs = []
for f in glob.glob(D + '/*.jsonl'):
    uses, bg, done, res = {}, {}, {}, {}
    for line in open(f, errors='ignore'):
        try: d = json.loads(line)
        except Exception: continue
        t = d.get('timestamp'); m = d.get('message')
        if not t or not isinstance(m, dict): continue
        c = m.get('content')
        if isinstance(c, str):
            for tid in re.findall(r'<task-id>(\w+)</task-id>.*?<status>(completed|failed|killed)', c, re.S):
                done.setdefault(tid[0], t)
            continue
        if not isinstance(c, list): continue
        for x in c:
            if x.get('type') == 'tool_use' and x.get('name') == 'Bash':
                cmd = x.get('input', {}).get('command', '')
                if RUNNER.search(cmd): uses[x['id']] = (t, cmd)
            elif x.get('type') == 'tool_result':
                txt = json.dumps(x.get('content'))
                mm = re.search(r'background with ID: (\w+)', txt)
                if mm: bg[x['tool_use_id']] = mm.group(1)
                else: res[x['tool_use_id']] = t
            elif x.get('type') == 'text':
                for tid in re.findall(r'<task-id>(\w+)</task-id>.*?<status>(completed|failed|killed)', x.get('text', ''), re.S):
                    done.setdefault(tid[0], t)
    for uid, (t0, cmd) in uses.items():
        t1 = done.get(bg[uid]) if uid in bg else res.get(uid)
        if not t1: continue
        runs.append((ts(t0), ts(t1), cmd, os.path.basename(f)[:8]))
def classify(cmd):
    outs = re.findall(r'(?:-o|>)\s*"?[\w$/{}.-]*?([\w.-]+\.(?:md|txt|log))', cmd)
    tail = (outs[-1] if outs else cmd[-1500:] + ' ' + cmd[:400])
    s = re.findall(r'(f\d{1,2})(?=[-_.a-z0-9])', tail.lower())
    slice_ = s[-1] if s else '?'
    k = tail.lower()
    for ph, pat in [('retro', r'retro'), ('qa', r'\bqa-|qa_'), ('code-review', r'(^|-)cr\d*-|code-review'),
                    ('dry-run', r'dry'), ('plan-review', r'plan-review|pr\d*-opus|^pr-f'), ('ba-review', r'\bba-'),
                    ('dev', r'dev|fix|rel'), ('plan', r'plan'), ('spec', r'spec|amend')]:
        if re.search(pat, k): return slice_, ph
    return slice_, 'other'
def union(iv):
    iv = sorted(iv); tot = timedelta(); cs, ce = None, None
    for a, b in iv:
        if cs is None: cs, ce = a, b
        elif a <= ce: ce = max(ce, b)
        else: tot += ce - cs; cs, ce = a, b
    if cs: tot += ce - cs
    return tot
agg = {}
for a, b, cmd, sess in runs:
    if (b - a) < timedelta(seconds=20): continue
    sl, ph = classify(cmd)
    agg.setdefault((sl, ph), []).append((a, b))
WIB = timezone(timedelta(hours=7))
if '-v' in sys.argv:
    for a, b, cmd, sess in sorted(runs):
        sl, ph = classify(cmd); print(a.astimezone(WIB).strftime('%m-%d %H:%M'), f'{(b-a).seconds//60:4d}m', sl, ph, sess, (re.findall(r'(?:-o|>)\s*"?[\w$/{}.-]*?([\w.-]+\.(?:md|txt|log))', cmd) or ['-'])[-1])
order = ['spec', 'ba-review', 'plan', 'plan-review', 'dry-run', 'dev', 'code-review', 'qa', 'retro', 'other']
slices = sorted({k[0] for k in agg}, key=lambda s: (len(s), s))
print('slice,' + ','.join(order) + ',total_min')
for sl in slices:
    row = []; alliv = []
    for ph in order:
        iv = agg.get((sl, ph), []); alliv += iv
        row.append(f'{union(iv).seconds//60 + union(iv).days*1440}m/{len(iv)}' if iv else '-')
    tot = union(alliv); print(sl + ',' + ','.join(row) + f',{tot.seconds//60 + tot.days*1440}')
