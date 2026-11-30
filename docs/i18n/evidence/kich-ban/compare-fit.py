"""Compare candidate vi findings with main, preserving >1px overflow sensitivity.
Run from repository root after the full layout matrix.
"""
import json,re,pathlib,gzip
from collections import defaultdict
root=pathlib.Path(__file__).parent
def read_report(folder):
    p=root/folder/'overflow-report.json'
    return json.loads(p.read_text() if p.exists() else gzip.decompress(p.with_suffix('.json.gz').read_bytes()))
baseline=read_report('fresh-main')
current=read_report('paired-final')
def key(v):
    selector=re.sub(r'\[aria-label="[^"]*"\]','',v.get('selector','')).replace('.chosen','')
    detail=v.get('detail','')
    ancestor=detail if v['kind']=='text-outside-clip' else ''
    return (v.get('scanTarget','initial'),v['kind'],selector,ancestor)
def worse(v,old):
    if not old:return True
    if 'overflow' in v:
        return any(v['overflow'].get(axis,0)>max(o.get('overflow',{}).get(axis,0) for o in old)+1 for axis in ['x','y'])
    if v['kind']=='wrap':
        n=lambda x: int(re.search(r'-> vi (\d+)',x['detail'])[1])
        return n(v)>max(map(n,old))
    if v['kind']=='layout-jump':
        sizes=lambda x:list(map(int,re.findall(r'\d+',x['detail'])))
        a=sizes(v)
        return all(len(a)!=len(sizes(o)) or any(x>y+1 for x,y in zip(a[2:],sizes(o)[2:])) for o in old)
    return False
changes=[];cells=[]
for c in current['combos']:
    b=next(x for x in baseline['combos'] if x['scaling']==c['scaling'] and x['window']==c['window'])
    count=0
    for family in ['surfaces','loader']:
        for s in c[family]:
            sid=s.get('id',s.get('state'))
            old=next(x for x in b[family] if x.get('id',x.get('state'))==sid)
            # Geometry: compare every Vietnamese finding (including those shared with English).
            # Then compare wrapping/layout/scroll regressions which are outside geometry scanning.
            for scope,values,prior in [('geometry',s['viViolations'],old['viViolations']),('metrics',[v for v in s.get('regressions',[]) if v['kind'] in ['wrap','layout-jump','lines-length-mismatch','scroll']],[v for v in old.get('regressions',[]) if v['kind'] in ['wrap','layout-jump','lines-length-mismatch','scroll']])]:
                indexed=defaultdict(list)
                for previous in prior:
                    indexed[key(previous)].append(previous)
                for v in values:
                    candidates=indexed[key(v)]
                    if worse(v,candidates):
                        count+=1;changes.append({'scale':c['scaling'],'window':c['window'],'surface':sid,'scope':scope,'current':v,'baseline':candidates})
    cells.append({'scale':c['scaling'],'window':c['window'],'newOrWorsened':count})
report={'base':'1ee3284a619efb1dcd6107ea1da876426aff1451','baselineEnvironment':baseline['environment'],'candidateEnvironment':current['environment'],'baselineRawRegressions':baseline['regressions'],'candidateRawRegressions':current['regressions'],'newOrWorsened':len(changes),'complete':len(cells)==6,'cells':cells,'changes':changes}
(root/'fit-comparison.json').write_text(json.dumps(report,ensure_ascii=False,indent=1)+'\n')
print(json.dumps({'newOrWorsened':len(changes),'cells':cells},indent=1))
raise SystemExit(bool(changes) or len(cells)!=6)
