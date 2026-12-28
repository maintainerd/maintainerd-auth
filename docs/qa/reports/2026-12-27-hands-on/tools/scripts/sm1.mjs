import * as q from './qa.mjs'
import {readFileSync} from 'node:fs'
const ID='https://identity.auth.maintainerd.local';const S=(v,l,n=420)=>q.show(v,l,n)
const code=(n=0)=>{const m=[...readFileSync('server.log','utf8').matchAll(/log provider.*?\D(\d{6})\D/g)].map(x=>x[1]);return m[m.length-1-n]}
const cnt=()=>[...readFileSync('server.log','utf8').matchAll(/SMS \(log provider\)/g)].length
const p=await q.user('smsp',{fresh:true});const W=ms=>p.waitForTimeout(ms)
await p.step('page',async()=>{await p.goto(ID+'/login');await W(1500);console.log('links on login:',(await p.getByRole('link').allInnerTexts()).join(' | '));await p.goto(ID+'/sms-login');await W(1500);await S(p,'sms',400);await p.s('sms1')})
const send=async n=>{await p.getByRole('textbox').first().fill(n);const c=cnt();if(await p.getByRole('button',{name:/Send|Continue/}).first().isDisabled()){console.log('  button off for',JSON.stringify(n));return}await p.getByRole('button',{name:/Send|Continue/}).first().click();await W(1500);console.log(' number',JSON.stringify(n),'sent',cnt()-c,(await q.T(p,420)).slice(45))}
await p.step('bad numbers',async()=>{for(const n of ['','abc','0917','+63 900 000 0000']){await p.goto(ID+'/sms-login');await W(900);await send(n)}})
await p.step('real',async()=>{await p.goto(ID+'/sms-login');await W(900);await send('+63 917 555 0177');await p.s('sms2');const b=()=>p.getByRole('button',{name:/Verify|Sign in/}).first();const i=p.getByRole('textbox').last();for(const c of ['000000','123']){await i.fill(c);if(await b().isEnabled())await b().click();await W(900);console.log('  code',c,(await p.locator('[role=alert],.text-destructive').allInnerTexts()).filter(x=>x&&x.trim()!=='*').join(' | '))}await i.fill(code());if(await b().count()&&await b().isEnabled())await b().click().catch(()=>{});await W(4000);await S(p,'in',200);await p.s('sms3')})
await p.step('same code again elsewhere',async()=>{const v=await q.user('smsp2',{fresh:true});await v.goto(ID+'/sms-login');await v.waitForTimeout(900);const r=await v.request.post(ID+'/api/v1/sms-login/verify?client_id=85CAUDDxqDkdNp5vy1VOf0qhmvlns0wU',{data:{phone:'+639175550177',otp:code()}});console.log(r.status(),(await r.text()).slice(0,150))})
await q.end()
