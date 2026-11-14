import re, sys
from datetime import timedelta, timezone
src = open(sys.argv[1]).read().split("def classify")[0]
sys.argv = ['x']; exec(src)
W = timezone(timedelta(hours=7))
def union(iv):
    iv = sorted(iv); tot = timedelta(); cs = ce = None
    for a, b in iv:
        if cs is None: cs, ce = a, b
        elif a <= ce: ce = max(ce, b)
        else: tot += ce - cs; cs, ce = a, b
    if cs: tot += ce - cs
    return tot
def outname(cmd):
    toks = re.findall(r'(?:\s-o\s+|>\s*)"?([^\s"<>;&|]+\.(?:md|txt|log))', cmd)
    return toks[-1].split('/')[-1].lstrip('$') if toks else ''
PH = [('retro', r'retro'), ('qa', r'qa'), ('code-review', r'(^|[-_])cr\d*([-_.]|$)|code-review'),
      ('dry-run', r'dry'), ('plan-review', r'opus|plan-review'), ('ba', r'(^|[-_])ba\d*([-_.]|$)|ba-spec'),
      ('release', r'(^|[-_])rel([-_.]|$)'), ('dev', r'dev|fix|rebase'), ('plan', r'plan'), ('spec', r'spec|amend')]
def cls(name, sess, t):
    n = name.lower()
    ph = next((p for p, pat in PH if re.search(pat, n)), None)
    m = re.match(r'(?:cr-|qa-|ba-|pr-|dry-)?(f\d+)', n) or re.search(r'(f\d+)', n)
    if m: sl = m.group(1)
    elif n.startswith('s-') and sess == '21cbcf46': sl = 'f4+f5'
    elif n.startswith('s-') and sess == '5b40f0ca' and t.astimezone(W).day == 29: sl = 'f7+f8'
    else: sl = None
    if sl in ('f78',): sl = 'f7+f8'
    if sl in ('f4', 'f5') and n.startswith(('f4-', 'f5-')) and False: pass
    return sl, ph
agg = {}; rows = []
for a, b, cmd, sess in runs:
    if b - a < timedelta(seconds=30): continue
    n = outname(cmd); sl, ph = cls(n, sess, a)
    rows.append((a, b, sl, ph, n))
    if sl and ph: agg.setdefault((sl, ph), []).append((a, b))
if '-v' in sys.argv[1:] or True:
    for a, b, sl, ph, n in sorted(rows):
        if a.astimezone(W).day >= 28: print(a.astimezone(W).strftime('%m-%d %H:%M'), f'{(b-a).seconds//60:4d}m', sl, ph, n, file=sys.stderr)
order = ['spec', 'ba', 'plan', 'plan-review', 'dry-run', 'dev', 'code-review', 'qa', 'release', 'retro']
def m(td): return td.days * 1440 + td.seconds // 60
print('slice | ' + ' | '.join(order) + ' | total')
for sl in ['f3', 'f4+f5', 'f4', 'f5', 'f6', 'f7+f8', 'f7', 'f8', 'f10', 'f11', 'f9']:
    cells = []; alliv = []
    for ph in order:
        iv = agg.get((sl, ph), []); alliv += iv
        cells.append(f'{m(union(iv))}m ({len(iv)})' if iv else '-')
    print(sl + ' | ' + ' | '.join(cells) + f' | {m(union(alliv))}m')
