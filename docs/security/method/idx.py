import json,os,sys
from concurrent.futures import ProcessPoolExecutor
def one(d):
    out=[]
    for f in os.listdir(d):
        if not f.startswith('CVE'): continue
        try: j=json.load(open(d+'/'+f))
        except Exception: continue
        m=j['cveMetadata']
        if m.get('state')!='PUBLISHED': continue
        c=j['containers'].get('cna',{}); 
        desc=' '.join(x.get('value','') for x in c.get('descriptions',[]) if x.get('lang','en').startswith('en'))
        aff=sorted({((a.get('vendor') or '')+'/'+(a.get('product') or a.get('packageName') or '')).lower() for a in c.get('affected',[])})
        conts=[c]+j['containers'].get('adp',[])
        cwe=sorted({x.get('cweId') for k in conts for p in k.get('problemTypes',[]) for x in p.get('descriptions',[]) if x.get('cweId')})
        sc=[(v.get('baseScore'),k2) for k in conts for me in k.get('metrics',[]) for k2,v in me.items() if isinstance(v,dict) and v.get('baseScore') is not None]
        kev=any('kev' in str(me.get('other',{}).get('type','')).lower() for k in conts for me in k.get('metrics',[]) if isinstance(me.get('other'),dict))
        refs=[r.get('url') for r in c.get('references',[])][:6]
        out.append(dict(id=m['cveId'],date=(m.get('datePublished') or '')[:10],title=c.get('title',''),desc=desc,aff=aff[:8],cwe=cwe,score=max([s for s,_ in sc],default=None),kev=kev,refs=refs))
    return out
if __name__=='__main__':
    ds=[r for r,_,fs in os.walk('cve/cves') if any(x.startswith('CVE') for x in fs)]
    n=0
    with ProcessPoolExecutor(2) as ex, open('idx.jsonl','w') as w:
        for o in ex.map(one,ds,chunksize=8):
            for x in o: w.write(json.dumps(x)+'\n'); n+=1
    print(n)
