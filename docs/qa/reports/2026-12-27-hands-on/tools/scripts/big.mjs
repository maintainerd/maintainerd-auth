import * as q from './qa.mjs'
import {execSync} from 'node:child_process'
const sql=s=>execSync(`psql -h 127.0.0.1 -p 5544 -U maintainerd qa -Atc "${s}"`).toString().trim()
const a=await q.user('admin');await a.goto(q.CON+'/roles');await a.waitForTimeout(1500)
const call=async(m,u,b)=>{const r=await a.evaluate(async([m,u,b])=>{const c=document.cookie.split('; ').find(s=>/csrf/i.test(s));const r=await fetch('/api/v1'+u,{method:m,credentials:'include',headers:{'Content-Type':'application/json','X-Token-Delivery':'cookie',...(c?{'X-CSRF-Token':decodeURIComponent(c.split('=').slice(1).join('='))}:{})},body:b?JSON.stringify(b):undefined});return [r.status,(await r.text())]},[m,u,b]);return r}
const ch=JSON.parse((await call('POST','/mfa/step-up/challenge',{}))[1]).data;const v=await call('POST','/mfa/step-up/verify',{challenge_token:ch.challenge_token,method:'totp',code:await q.code(q.sec())});console.log('factor',v[0],v[1].slice(0,100))
const c=sql("select client_uuid from clients where name='pinelog'");const cur=JSON.parse((await call('GET','/clients/'+c))[1]).data
const cfg=JSON.parse((await call('GET','/clients/'+c+'/config'))[1]).data
const T=async(l,...x)=>{const [s,t]=await call(...x);console.log(l.padEnd(34),s,t.slice(0,170))}
console.log(JSON.stringify(cfg).slice(0,300))
const B={name:cur.name,display_name:cur.display_name,client_type:cur.client_type,domain:cur.domain,status:cur.status}
for(const [k,v] of [['access_token_lifetime',99999999999],['access_token_lifetime',-5],['access_token_lifetime',1.5],['access_token_lifetime','x'],['refresh_token_lifetime',99999999999],['session_idle_timeout',99999999999],['session_absolute_timeout',99999999999],['access_token_lifetime',2147483647]])await T(k+' '+v,'PUT','/clients/'+c,{...B,config:{...(cfg.config??cfg),[k]:v}})
await T('restore','PUT','/clients/'+c,{...B,config:cfg.config??cfg})
const cr=(await call('GET',`/clients/${c}/identity_providers`));console.log('conn',cr[0],cr[1].slice(0,200));const conn=JSON.parse(cr[1]).data;const id=(conn?.connections??[])[0]?.client_identity_provider_id
await T('display_order','PUT',`/clients/${c}/identity_providers/${id}`,{display_order:99999999999});await T('display_order 1e400 text','PUT',`/clients/${c}/identity_providers/${id}`,{display_order:"x"})
for(const [u,b] of [['/sms-config',{provider:'log',daily_send_limit:99999999999}],['/tenant-settings/rate-limit',{enabled:true,requests_per_minute:99999999999,burst:99999999999}]])await T(u,'PUT',u,b)
await T('page','GET','/users?page=99999999999999999999');await T('limit','GET','/users?limit=99999999999');await T('page big','GET','/users?page=9223372036854775807&limit=100')
await q.end()
