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
const R=readFileSync('/tmp/routesadm.txt','utf8').trim().split('\n').map(l=>l.split(' '));const out={},susp=[]
for(const [m,path] of R){const u=path.replace(/^\/api\/v1/,'').replace(/\{(\w+)\}/g,(_,k)=>I[k]||'01a2b7c1-0000-7000-8000-000000000001').replace(/\/$/,'/');
 const [s,t]=await x.evaluate(async([m,u,b])=>{const c=document.cookie.split('; ').find(s=>/csrf/i.test(s));const r=await fetch('/api/v1'+u,{method:m,credentials:'include',headers:{'Content-Type':'application/json','X-Token-Delivery':'cookie',...(c?{'X-CSRF-Token':decodeURIComponent(c.split('=').slice(1).join('='))}:{})},body:m==='GET'||m==='DELETE'?undefined:JSON.stringify(b)});return [r.status,(await r.text()).slice(0,220)]},[m,u,body]);
 const k=s+' '+(t.match(/"error":"([^"]{0,70})/)||[])[1];(out[k]??=[]).push(m+' '+path.replace('/api/v1',''));if(s<400)susp.push([m,path,s,t])}
for(const [k,v] of Object.entries(out).sort())console.log(k,'×',v.length,v.slice(0,v.length>6?2:6).join(' ; '))
console.log('ANSWERED OK:');for(const s of susp)console.log('  ',s.join(' ').slice(0,330))
await x.keep();await q.end()
