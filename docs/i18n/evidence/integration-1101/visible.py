import json,re,collections
p='/tmp/integration-1101-evidence/'
b=json.load(open(p+'baseline/visibility-audit.json'))['cases'];c=json.load(open(p+'matrix/visibility-audit.json'))['cases']
completed={(x['scaling'],x['window']) for x in json.load(open(p+'baseline/overflow-report.json'))['combos']}
def key(x):return (x['surface'],x['lang'],x['scaling'],x['window'],re.sub(r'\.svelte-[\w-]+','',x['selector']),x['kind'])
idx=collections.defaultdict(list)
for v in b:idx[key(v)].append(v)
out=[]
for v in c:
 if (v['scaling'],v['window']) not in completed or v.get('artifact'):continue
 old=idx[key(v)]
 if not old or any(v['cut'][a]>max(o['cut'][a] for o in old)+1 for a in ['x','y']):out.append(v)
json.dump(out,open(p+'visible-new.json','w'),ensure_ascii=False,indent=1)
for v in out:print(v['surface'],v['lang'],v['scaling'],v['window'],v['selector'],v['text'][:70],v['cut'],v['screenshot'])
print('new visible',len(out))
