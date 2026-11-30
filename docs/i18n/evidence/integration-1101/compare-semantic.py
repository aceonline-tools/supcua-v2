import json,re,gzip
from collections import defaultdict
p='/tmp/integration-1101-evidence/'
src=open('/tmp/integration-1101/docs/i18n/evidence/kich-ban/compare-fit.py').read();exec(src[src.index('def key'):src.index('changes=[]')])
original_key=key
def key(v):
 k=original_key(v);return (k[0],k[1],re.sub(r'\[element-index=\d+\]|\.svelte-[\w-]+','',k[2]),re.sub(r'\[element-index=\d+\]|\.svelte-[\w-]+','',k[3]))
b=json.load(open(p+'baseline/overflow-report.json'));c=json.load(open(p+'matrix/overflow-report.json'));changes=[]
for x in c['combos']:
 old=next(y for y in b['combos'] if (y['scaling'],y['window'])==(x['scaling'],x['window']))
 for family in ['surfaces','loader']:
  for s in x[family]:
   sid=s.get('id',s.get('state'));o=next((y for y in old[family] if y.get('id',y.get('state'))==sid),{})
   for lang in ['en','vi']:
    idx=defaultdict(list)
    for v in o.get(lang+'Violations',[]):idx[key(v)].append(v)
    for v in s.get(lang+'Violations',[]):
     if worse(v,idx[key(v)]):changes.append(dict(scale=x['scaling'],window=x['window'],surface=sid,lang=lang,current=v,baseline=idx[key(v)]))
json.dump(changes,open(p+'comparison-semantic.json','w'),ensure_ascii=False,indent=1);print('new/worse findings',len(changes))
