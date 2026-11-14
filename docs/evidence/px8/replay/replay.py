import glob, re, collections, os
os.chdir(os.path.expanduser('~/work/worktrees/anjir'))
files=[f for f in sorted(glob.glob('*/.devrun/*/facts/*override*.txt')) if 'rev8-mut' not in f]
rules=[('seat-own-breach',r'breach|wrote outside|developer run|seat run r-|dsf-'),
('harness-runtime',r'runtime cache|harness|compile cache|jiti|daemon'),
('foreign-process',r'opencode session outside|host service|outside anjir'),
('brief-token',r'brief token|path token|named in .*brief|named in its brief|briefs/'),
('sibling-slice',r'sibling|parallel slice|px4 slice|so2a track|of slice'),
('pm',r'^pm|pm session|pm-run|pm \(')]
cnt=collections.Counter(); per=collections.defaultdict(collections.Counter); other=collections.Counter(); lines=0
for f in files:
  for l in open(f,errors='replace'):
    if ' | ' not in l: continue
    lines+=1; o=l.split(' | ',1)[1].strip().lower()
    c=next((k for k,r in rules if re.search(r,o)),'other'); cnt[c]+=1; per[f.split('/')[0]][c]+=1
    if c=='other': other[o[:110]]+=1
print('files',len(files),'lines',lines); print(cnt.most_common())
for k,v in per.items(): print(k,dict(v))
print('OTHER:'); [print(n,o) for o,n in other.most_common(15)]
