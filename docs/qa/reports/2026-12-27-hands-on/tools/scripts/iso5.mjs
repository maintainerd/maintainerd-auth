import * as q from './qa.mjs'
import { readFileSync, writeFileSync } from 'node:fs'
const G='https://globex.console.auth.maintainerd.local',GI='https://globex.identity.auth.maintainerd.local'
const x=await q.user('olga');let sec
sec=readFileSync('qa/olga.secret','utf8')
await x.goto(G+'/roles');await x.waitForTimeout(2500)
const api=(m,u,b)=>x.evaluate(async([m,u,b])=>{const c=document.cookie.split('; ').find(s=>/csrf/i.test(s));const r=await fetch('/api/v1'+u,{method:m,credentials:'include',headers:{'Content-Type':'application/json','X-Token-Delivery':'cookie',...(c?{'X-CSRF-Token':decodeURIComponent(c.split('=').slice(1).join('='))}:{})},body:b?JSON.stringify(b):undefined});return [r.status,await r.text()]},[m,u,b])
const ch=JSON.parse((await api('POST','/mfa/step-up/challenge',{}))[1]).data
const v=await api('POST','/mfa/step-up/verify',{challenge_token:ch.challenge_token,method:'totp',code:await q.code(sec)});console.log('second factor',v[0],v[1].slice(0,80))
const I=JSON.parse(readFileSync('qa/acme.json','utf8'));const body={name:'hacked',display_name:'Hacked',description:'hacked by globex',status:'inactive',email:'h@h.test',username:'hacked',version:'v9',role:'member',password:'Hacked-pass-99!',subject:'x',body_html:'x',message:'x',user_uuids:[I.user_uuid],role_uuids:[I.role_uuid],permission_uuids:[I.permission_uuid],permissions:[I.permission_uuid],role_ids:[I.role_uuid]}

const get=async u=>{const r=await api('GET',u);const d=JSON.parse(r[1]).data;return d?.rows??d}
const mine={role:(await get('/roles?limit=50')).find(r=>r.name==='spy'),users:await get('/users?limit=9'),clients:await get('/clients?limit=9'),services:await get('/services'),apis:await get('/apis')}
const me=mine.users[0].user_id,ro=mine.role.role_id,cl=(mine.clients.find(c=>!c.is_system)||mine.clients[0]).client_id
console.log('own',me,ro,cl)
const T=[
['DELETE',`/tenants/${I.tenant_uuid}`,{confirm_name:'acme'}],
['POST',`/clients/${cl}/roles`,{role_id:I.role_uuid}],
['PUT',`/policies/${I.policy_uuid}`,{name:'hacked',description:'hacked by globex',version:'v9',status:'active',document:{version:'v1',statement:[{effect:'allow',action:['auth:user:read'],resource:['auth:user:*']}]}}],
['POST','/invite',{email:'spy3@globex.test',roles:[I.role_uuid]}],
['POST','/policies',{name:'evil',description:'grants tenant powers to myself',version:'v1',status:'active',document:{version:'v1',statement:[{effect:'allow',action:['tenant:*'],resource:['auth:tenant:*']}]}}],
['POST','/policies',{name:'evil2',description:'grants tenant powers to myself',version:'v1',status:'active',document:{version:'v1',statement:[{effect:'allow',action:['auth:*'],resource:['auth:*']}]}}],
]
for(const [m,u,b] of T){const [s,t]=await api(m,u,b);console.log(s<400?'!!':'  ',s,m,u.replace(/[0-9a-f]{8}-[0-9a-f-]{27}/g,a=>Object.values(I).includes(a)?'ACME':'own'),t.replace(/"success":(true|false),?/,'').slice(0,190))}
await x.keep();await q.end()
