import json,re
A=json.load(open('A.json'))
BAD=re.compile(r'nixos/hydra|input-output-hk|go-kratos|apache storm|storm nimbus|jenkins|fuse 7|camel|okta access gateway|okta verify|opendj|minecraft|wordpress|sentinelone|nginx passport|jboss|process automation|data grid|hypr/|laravel passport ui|apache hydra|hydra ?core|facebook.*hydra|hydra-|cisco|oracle|netiq|thc|hydra booking|datto|desktop single|ping identity/ping(id|one) (desktop|mfa integration|for windows)|windows login|radius|directory server|serverless|passport.*(india|visa)|clerk\.io|gitlab',re.I)
keep=[];drop=[]
for x in A:
    s=' '.join(x['aff'])
    ok=not BAD.search(s) or re.search(r'red hat build of keycloak|n/a/keycloak|jboss ?keycloak|jboss/keycloak|^/keycloak|node-jose|red hat/red hat single sign|red hat/keycloak|keycloak_|single sign',s,re.I)
    # a platform bug in a bundle that only lists keycloak among many products
    t=x['title']+' '+x['desc']
    if ok and 'keycloak' in x['peer'] and len(x['peer'])==1 and not re.search('keycloak|\brh-?sso',t,re.I): ok=False
    (keep if ok else drop).append(x)
json.dump(keep,open('core.json','w')); print(len(keep),len(drop))
import collections; print(collections.Counter(a for x in drop for a in x['aff'][:1]).most_common(40))
def short(x):
    t=x['title'] or ''
    t=re.sub(r'^((org\.)?keycloak[\w./-]*: ?)+','',t,flags=re.I); t=re.sub(r'^(red hat build of keycloak|zitadel|authentik|better auth|casdoor|ory \w+)[:\' s]*','',t,flags=re.I)
    if len(t)<28: t=(t+' — ' if t else '')+x['desc']
    return re.sub(r'\s+',' ',t)[:150]
keep.sort(key=lambda x:(x['peer'][:1] or ['~lib'],x['id']))
with open('core.txt','w') as f:
    last=None
    for x in keep:
        p=(x['peer'] or ['lib'])[0]
        if p!=last: f.write(f'\n## {p}\n'); last=p
        f.write(f"{x['id'][4:]} {short(x)}\n")
print(sum(len(l) for l in open('core.txt')))
