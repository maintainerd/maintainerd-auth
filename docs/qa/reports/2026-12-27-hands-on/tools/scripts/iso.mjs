import * as q from './qa.mjs'
const G='https://globex.console.auth.maintainerd.local'
const a=await q.user('admin');await a.goto(q.CON+'/dashboard');await a.waitForTimeout(2000)
const x=await q.user('olga');await x.goto(G+'/users');await x.waitForTimeout(2500)
const call=(p,m,u,b,h={})=>p.evaluate(async([m,u,b,h])=>{const c=document.cookie.split('; ').map(s=>s.split('=')).find(([k])=>/csrf/i.test(k));const r=await fetch('/api/v1'+u,{method:m,credentials:'include',headers:{'Content-Type':'application/json',...(c?{'X-CSRF-Token':decodeURIComponent(c.slice(1).join('='))}:{}),...h},body:b?JSON.stringify(b):undefined});const t=await r.text();return [r.status,t]},[m,u,b,h])
const L={users:'user_id',roles:'role_id',clients:'client_id',services:'service_id',apis:'api_id',permissions:'permission_id',policies:'policy_id','identity-providers':'identity_provider_id','registration-flows':'registration_flow_id',branding:'branding_id','email-templates':'email_template_id','sms-templates':'sms_template_id','ip-restriction-rules':'ip_restriction_rule_id',invites:'invite_id','webhook-endpoints':'webhook_endpoint_id','event-routes':'event_route_id','auth-events':'auth_event_id','audit-logs':'uuid','workload-identity-federations':'workload_identity_federation_id',tenants:'tenant_id'}
const mine={},theirs={};let bad=0
for(const [r,k] of Object.entries(L)){const [s,t]=await call(a,'GET',`/${r}?limit=50`);let rows=[];try{const d=JSON.parse(t).data;rows=d.rows??d}catch{};if(!Array.isArray(rows))rows=[];const [s2,t2]=await call(x,'GET',`/${r}?limit=50`);let r2=[];try{const d=JSON.parse(t2).data;r2=d.rows??d}catch{};if(!Array.isArray(r2))r2=[]
 const ids=rows.map(o=>o[k]).filter(Boolean),ids2=r2.map(o=>o[k]).filter(Boolean);const shared=ids.filter(i=>ids2.includes(i));console.log(r,'acme',s,ids.length,rows.length&&!ids.length?'KEY? '+Object.keys(rows[0]).slice(0,4):'','| globex',s2,ids2.length,shared.length?'SHARED '+shared.length:'');mine[r]=ids}
const verbs=[['GET',''],['PUT',''],['PATCH',''],['DELETE',''],['PUT','/status'],['PATCH','/status']]
const tally={}
for(const [r,ids] of Object.entries(mine))for(const id of ids.slice(0,3))for(const [m,suf] of verbs){const [s,t]=await call(x,m,`/${r}/${id}${suf}`,m==='GET'||m==='DELETE'?undefined:{name:'hacked',status:'inactive',display_name:'hacked'});tally[r+' '+m+suf]=(tally[r+' '+m+suf]||'')+s+' ';if(s<400){bad++;console.log('!!! LEAK',m,r,id,s,t.slice(0,200))}}
console.log(Object.entries(tally).map(([k,v])=>k+': '+[...new Set(v.trim().split(' '))]).join('\n'));console.log('BAD',bad)
await a.keep();await x.keep();await q.end()
