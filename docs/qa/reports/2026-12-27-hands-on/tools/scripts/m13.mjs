import * as q from './qa.mjs'
import { readFileSync } from 'node:fs'
const G='https://globex.console.auth.maintainerd.local';const sec=readFileSync('qa/olga.secret','utf8'),ssec=readFileSync('qa/spyu.secret','utf8')
const o=await q.user('olga');const s=await q.user('spyu');const D=p=>p.locator('[role=dialog],[role=alertdialog]').last()
const txt=async(l,n=400)=>'> '+(await l.innerText()).replace(/\s*\n+\s*/g,' / ').slice(0,n)
const role=async(to)=>{const m=o.locator('main').last();await o.goto(G+'/settings');await o.waitForTimeout(2500);await m.getByText('@spy.user',{exact:true}).locator('xpath=ancestor::*[.//button][1]').getByRole('button',{name:/Open menu/}).click();await o.getByRole('menuitem',{name:'Update Role'}).click();await o.waitForTimeout(500);await o.pick(D(o).getByRole('combobox'),to);if(to==='Admin'){console.log(await txt(D(o)));await o.s('makeadmin')}await D(o).getByRole('button',{name:/Save role/}).click();await o.waitForTimeout(900);await q.stepUp(o,sec);await o.waitForTimeout(900);await q.toast(o)}
await s.step('sam against the owner',async()=>{await s.goto(G+'/users');await s.waitForTimeout(2500)
 const api=(m,u,b)=>s.evaluate(async([m,u,b])=>{const c=document.cookie.split('; ').find(s=>/csrf/i.test(s));const r=await fetch('/api/v1'+u,{method:m,credentials:'include',headers:{'Content-Type':'application/json','X-Token-Delivery':'cookie',...(c?{'X-CSRF-Token':decodeURIComponent(c.split('=').slice(1).join('='))}:{})},body:b?JSON.stringify(b):undefined});return [r.status,(await r.text()).slice(0,130)]},[m,u,b])
 const ch=JSON.parse(await s.evaluate(async()=>{const c=document.cookie.split('; ').find(s=>/csrf/i.test(s));const r=await fetch('/api/v1/mfa/step-up/challenge',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json',...(c?{'X-CSRF-Token':decodeURIComponent(c.split('=').slice(1).join('='))}:{})},body:'{}'});return r.text()})).data
 console.log('second factor',(await api('POST','/mfa/step-up/verify',{challenge_token:ch.challenge_token,method:'totp',code:await q.code(ssec)}))[0])
 const T='01a2b887-d38f-7b86-916f-368e8840ba46';const rows=JSON.parse(await s.evaluate(async u=>(await fetch(u)).text(),'/api/v1/tenants/'+T+'/members?limit=50')).data.rows;const ow=rows.find(r=>r.role==='owner'),me=rows.find(r=>r.role==='admin')

 const U=ow.user.user_id,R=readFileSync('/tmp/routes.txt','utf8').trim().split('\n').map(l=>l.split(' ')).filter(([m,p])=>/\{user_uuid\}/.test(p)&&m!=='GET');
 const det=async u=>{try{return JSON.parse(await s.evaluate(async u=>(await fetch('/api/v1'+u)).text(),u)).data}catch{return null}}
 const ro=await det('/users/'+U+'/roles?limit=50');const sup=(ro?.rows??ro??[]).find(r=>r.name==='super-admin')?.role_id;const pr=await det('/users/'+U+'/profiles');const prof=(pr?.rows??pr??[])[0]?.profile_id;const id=((await det('/users/'+U+'/identities'))||{});const idn=(id.rows??id)[0]?.user_identity_id??(id.rows??id)[0]?.identity_id;const se=await det('/users/'+U+'/sessions');const ses=(se?.rows??se??[])[0];console.log('ids',!!sup,!!prof,idn,Object.keys(ses||{}).slice(0,3))
 for(const [m,p] of R){const u=p.replace('/api/v1','').replace('{user_uuid}',U).replace('{role_uuid}',sup).replace('{profile_uuid}',prof).replace('{identity_uuid}',idn).replace('{session_uuid}',ses?.session_id).replace('{device_uuid}','01a2b7c1-0000-7000-8000-000000000001').replace('{method}','totp').replace(/\{\w+\}/g,'01a2b7c1-0000-7000-8000-000000000001');
  if(/erase|^\/users\/[^/]+$/.test(u)&&m==='DELETE')continue
  const r=await api(m,u,{username:'olga',email:'stolen@globex.test',fullname:'X',first_name:'X',last_name:'Y',display_name:'X',status:'inactive',password:'Stolen-Pass-99!',temporary:false,force:true,roles:[sup],role_uuids:[sup],provider_id:'01a2b7c1-0000-7000-8000-000000000001',sub:'evil',reason:'test',confirm:'olga'});console.log(r[0]<400?'!!':'  ',r[0],m,p.replace('/api/v1',''),r[1].slice(0,120).replace(/\n/g,''))}
})
await o.keep();await s.keep();await q.end()
