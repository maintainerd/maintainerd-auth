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
const try_=async l=>{const o=[];for(const [m,u,b] of [['POST','/tenants',{name:'evil',display_name:'Evil Corp',description:'made by a tenant owner',status:'active',is_public:true}],['GET','/tenants/'+I.tenant_uuid],['GET',`/tenants/${I.tenant_uuid}/members`],['PUT',`/tenants/${I.tenant_uuid}`,{name:'acme',display_name:'Hacked',description:'hacked by globex',status:'active',is_public:true}],['DELETE',`/tenants/${I.tenant_uuid}`,{confirm_name:'acme'}],['GET','/users/'+I.user_uuid],['POST','/oauth/signing-keys/rotate',{}],['POST','/oauth/signing-keys/maintainerd-auth-key-1/retire',{}]]){const [s,t]=await api(m,u,b);o.push(`${m} ${u.replace(I.tenant_uuid,'ACME').replace(I.user_uuid,'ACME').slice(0,34)}=${s}${s<400?' !!'+t.slice(0,120):''}`)}console.log(l,'\n    '+o.join('\n    '))}
await try_('before')
const pol=await get('/policies?limit=20');for(const p of pol){const r=await api('POST',`/roles/${ro}/policies/${p.policy_id}`,{});console.log('attach',p.name,r[0],r[1].slice(0,120))}
const ol=mine.users.find(u=>u.username==='olga')?.user_id;const d=(await api('POST',`/users/${ol}/roles`,{roles:[ro],role_uuids:[ro],role_ids:[ro]}));console.log('role to self',d[0],d[1].slice(0,160))
await api('POST','/refresh-token',{});await x.reload();await x.waitForTimeout(3000)
await try_('after')
await x.keep();await q.end()
