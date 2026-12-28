import * as q from './qa.mjs'
const API='https://identity-api.auth.maintainerd.local/api/v1/oauth',ID='https://identity.auth.maintainerd.local'
const p=await q.user('dev',{fresh:true});const W=ms=>p.waitForTimeout(ms)
const post=async(path,form,h={})=>{const r=await p.request.post(API+path,{form,headers:h});let j;try{j=await r.json()}catch{j=await r.text()}return {s:r.status(),j}}
const poll=async(label,form,h)=>{const r=await post('/token',form,h);console.log(`   token [${label}]`,r.s,r.j.error||Object.keys(r.j).join(','),r.j.error_description||'');return r}
const login=async()=>{await p.getByRole('textbox',{name:/Email/}).fill('noah.lee');await p.getByLabel(/^Password/).first().fill('Summer-Leaf-99!');await p.getByRole('button',{name:'Sign in'}).click();await W(3500)}
const G='urn:ietf:params:oauth:grant-type:device_code',C='lnVXu4rFNNAx'
const start=async()=>{const r=await post('/device_authorization',{client_id:C,scope:'openid profile'});console.log('  start',r.s,JSON.stringify({...r.j,device_code:'…'}));return r.j}
let d
const CG='urn:openid:params:grant-type:ciba',B={authorization:'Basic '+Buffer.from('ZtWHW0d4KPvV:intranet-secret-1').toString('base64')}
const ciba=async(f)=>{const t=Date.now();const r=await post('/ciba',{scope:'openid profile',...f},B);console.log('  ciba',JSON.stringify(f).slice(0,90),r.s,JSON.stringify(r.j).slice(0,220));return {t,...r.j}}
await p.step('approval on another device',async()=>{await p.goto(ID+'/login');await login();await ciba({});await ciba({login_hint:'nobody@acme.test'});await ciba({login_hint:'noah.new@acme.test',binding_message:'x'.repeat(5000)});await ciba({login_hint:'noah.new@acme.test',scope:'openid admin:everything'});const c=await ciba({login_hint:'noah.new@acme.test',binding_message:'Code <b>42</b> 🌲'});const m=await q.otpFrom('noah.new@acme.test',c.t);console.log('  mail:',m.subject,m.links);await poll('pending',{grant_type:CG,auth_req_id:c.auth_req_id},B);const l=m.links.find(x=>/ciba/.test(x));await p.goto(l);await W(2000);console.log(p.url().slice(8,60),await q.T(p,500));await p.s('ciba1');await p.btn('Approve').click();await W(1500);console.log(await q.T(p,150));await W(5000);await poll('approved',{grant_type:CG,auth_req_id:c.auth_req_id},B);await p.goto(l);await W(2000);console.log('link again',await q.T(p,400));await p.s('ciba2')})
await p.step('somebody else opens the link',async()=>{const c=await ciba({login_hint:'maya@acme.test'});await p.goto(ID+'/ciba?auth_req_id='+c.auth_req_id);await W(2000);console.log(await q.T(p,400));await p.goto(ID+'/ciba');await W(1500);console.log('no id',await q.T(p,300))})
await q.end()
