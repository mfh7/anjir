import glob, re, collections, os
os.chdir(os.path.expanduser('~/work/worktrees/anjir'))
files=[f for f in sorted(glob.glob('*/.devrun/*/facts/*override*.txt')) if 'rev8-mut' not in f]
# order: non-seat owners first, so "last seat run r-..." host lines are not seat-own
rules=[('foreign-process',r'opencode session outside|host service|outside anjir|of the host|launchd|launchagent|another application|not an anjir|claude session .*agent-orchestrator|plugin cache refresh'),
('brief-token',r'brief token|path token|named in .*brief|named in its brief|briefs/|in a brief|slash command text|not a file'),
('sibling-slice',r'sibling|parallel slice|px4 slice|so2a track|of slice|so2 '),
('pm',r'^pm|pm session|pm-run|pm \(|pm:'),
('harness-runtime',r'runtime cache|harness|compile cache|jiti|daemon'),
('seat-own',r'breach|wrote outside|developer run|developer r-|seat run r-|dsf-|dry-run \d+ seat')]
cnt=collections.Counter(); perfile={}
for f in files:
  c2=collections.Counter()
  for l in open(f,errors='replace'):
    if ' | ' not in l: continue
    o=l.split(' | ',1)[1].strip().lower()
    c=next((k for k,r in rules if re.search(r,o)),'other'); cnt[c]+=1; c2[c]+=1
  perfile[f]=c2
print('files',len(files),'lines',sum(cnt.values())); print(cnt.most_common())
still=[f for f,c in perfile.items() if c['seat-own']]
gone=[f for f,c in perfile.items() if not c['seat-own']]
print('files with seat-own lines (gate still fails, now correctly as a denial):',len(still)); [print(' ',f,dict(perfile[f])) for f in still]
print('files whose override is not needed under PX8 (no seat-own line):',len(gone))
print('files with brief-token lines:',sum(1 for c in perfile.values() if c['brief-token']))
