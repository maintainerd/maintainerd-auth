import { chromium, expect } from '@playwright/test'
import { writeFileSync } from 'node:fs'
import { totp, step, CON } from './lib.mjs'
import { st } from './op.mjs'
const b=await chromium.launch(); const o={viewport:{width:1280,height:720},deviceScaleFactor:2,ignoreHTTPSErrors:true,locale:'en-US',timezoneId:'Asia/Manila'}
let p; const T=[]; let n=0
const e=(k,v={})=>T.push({k,...v})
const shot=async(dur=0)=>{const f=`f/${String(++n).padStart(4,'0')}.jpg`;await p.screenshot({path:f,type:'jpeg',quality:92,caret:'initial'});e('img',{f,url:p.url(),dur})}
const settle=async(ms=500)=>{await p.waitForLoadState('networkidle').catch(()=>{});await p.waitForTimeout(ms)}
const at=async l=>{const r=await l.boundingBox();return [r.x+r.width/2,r.y+r.height/2,r]}
const move=async(l,dur=.7,fx)=>{const [x,y,r]=await at(l);const X=fx?r.x+fx:x;await p.mouse.move(X,y);await p.waitForTimeout(120);e('move',{x:X,y,dur});await shot(.12)}
const click=async(l,{ms=600,hold=.5,dur=.7,fx}={})=>{await move(l,dur,fx);e('click');await l.click();await settle(ms);await shot(hold)}
const type=async(l,t,per=.045)=>{await l.click();for(const ch of t){await p.keyboard.type(ch);await shot(per)}}
const scroll=async(d,s=10)=>{for(let i=0;i<s;i++){await p.mouse.wheel(0,d/s);await p.waitForTimeout(60);await shot(.045)}await p.waitForTimeout(200);await shot(.2)}
const cap=t=>e('cap',{t}); const zoom=(r,dur=.8)=>e('zoom',{r,dur}); const scene=s=>{e('scene',{s});console.log(s,n)}
// ---- admin signs in off camera
const A=await b.newContext(o); p=await A.newPage(); await p.goto(CON); await p.getByRole('button',{name:'Sign in'}).click()
await p.getByLabel(/Email or username/).fill('alex.rivera'); await p.getByLabel(/^Password/).fill(st.PW); await p.getByRole('button',{name:'Sign in'}).click()
const code=p.getByLabel(/Authenticator app code/); await code.waitFor()
for(let s=step();;s++){while(s>step()+1)await p.waitForTimeout(400);await code.fill(totp(st.secret,s));const v=p.getByRole('button',{name:'Verify'});if(await v.isEnabled().catch(()=>false))await v.click().catch(()=>{});try{await p.waitForURL(/dashboard/,{timeout:6000});break}catch{console.log('retry code')}}
await settle(1200); await p.mouse.move(700,330)
// ---- console
scene('console'); cap('Manage users, apps and security in one console'); e('at',{x:760,y:420}); await shot(1.7)
await click(p.getByRole('link',{name:'Applications',exact:true}).first(),{hold:.6})
cap('Register your app'); await click(p.getByRole('button',{name:'New Client'}).or(p.getByRole('link',{name:'New Client'})).first(),{hold:.4})
const box=r=>p.getByRole('textbox',{name:r}); zoom([190,130,900,506])
await move(box(/^Name\b/),.6,120); e('click'); await type(box(/^Name\b/),'pinelog-web'); await move(box(/^Display Name\b/),.4,120); e('click'); await type(box(/^Display Name\b/),'Pinelog Web')
zoom(null,.7); const con=p.getByRole('switch',{name:/Require Consent/i}); await scroll((await con.boundingBox()).y-330,10); await click(con,{ms:250,hold:.35})
const red=box('Redirect URIs 1'); await scroll((await red.boundingBox()).y-330,8)
cap('Add its address. That’s all the setup it needs.'); const by=(await red.boundingBox()).y; zoom([190,Math.min(Math.max(by-200,0),214),900,506])
await move(red,.6,160); e('click'); await type(red,'https://app.pinelog.test/callback',.035)
zoom(null,.7); const cr=p.getByRole('button',{name:'Create Client'}); await cr.scrollIntoViewIfNeeded(); await p.waitForTimeout(250); await shot(.3)
await click(cr,{ms:900,hold:1.6})
const cl=await p.evaluate(async()=>(await (await fetch('/api/v1/clients?page=1&limit=50',{credentials:'include'})).json())); let id=cl?.data?.rows?.find(r=>r.name==='pinelog-web')?.identifier
if(!id){const {op}=await import('./op.mjs');const {call}=await import('./lib.mjs');const {c,t}=await op();id=(await call(c,'GET','/api/v1/clients?page=1&limit=50',{token:t})).rows.find(r=>r.name==='pinelog-web').identifier}
writeFileSync('app/client.txt',id); console.log('client',id)
// ---- branding
scene('brand'); cap('Put your own brand on the login page'); await p.mouse.move(640,400); await click(p.getByRole('link',{name:'Branding',exact:true}).first(),{hold:.6})
const card=p.getByRole('link',{name:/^pinelog\b/}).locator('xpath=ancestor::div[.//button][1]'); await click(card.getByRole('button',{name:'Open menu'}),{hold:.35})
await p.getByRole('menuitem').allTextContents().then(x=>console.log(x)); await click(p.getByRole('menuitem',{name:/activ/i}),{hold:.4})
const dlg=p.getByRole('dialog').or(p.getByRole('alertdialog')); if(await dlg.isVisible().catch(()=>0)){const bt=dlg.getByRole('button',{name:/activ|confirm|set/i}).last();await click(bt,{ms:1000,hold:1.4})}
await shot(.6)
// ---- the app
const adm=p; const U=await b.newContext(o); p=await U.newPage(); await p.goto('https://app.pinelog.test/'); await settle(400)
scene('app'); cap('Here’s an app on a different domain'); e('at',{x:760,y:300}); await shot(1.5)
cap('It sends people to your login page'); await click(p.getByRole('button',{name:'Sign in'}),{ms:1200,hold:.9}); zoom([320,60,640,360],.8)
const un=p.getByLabel(/Email or username/),pw=p.getByLabel(/^Password/); await move(un,.6,90); e('click'); await type(un,'maya.santos'); await move(pw,.4,90); e('click'); await type(pw,st.NP,.03)
zoom(null,.6); cap('and gets them back, signed in'); await move(p.getByRole('button',{name:'Sign in'}),.5); e('click'); await p.getByRole('button',{name:'Sign in'}).click(); await p.waitForURL(/app\.pinelog\.test\/notes/,{timeout:15000}); await settle(500); await shot(2.4)
// ---- security
p=adm; await p.goto(CON+'/security?tab=mfa'); await settle(700); await p.goto(CON+'/security/mfa/configure'); await settle(900); await p.mouse.move(900,600)
scene('mfa'); cap('Require two-step verification when you need it'); e('at',{x:900,y:560}); await shot(.9)
const md=p.getByRole('combobox').first(); zoom([190,150,900,506]); await click(md,{hold:.5}); console.log(await p.getByRole('option').allTextContents()); await click(p.getByRole('option',{name:/enforced|required/i}),{hold:.8}); zoom(null,.6)
const sv=p.getByRole('button',{name:/save/i}).last(); await sv.scrollIntoViewIfNeeded(); await p.waitForTimeout(250); await shot(.3); await click(sv,{ms:900,hold:1.4})
// ---- people and logs
scene('logs'); cap('See your people and their roles'); await click(p.getByRole('link',{name:'User Management',exact:true}).first(),{hold:1.6})
cap('and every sign-in and change'); await p.getByRole('link',{name:'Monitoring',exact:true}).first().scrollIntoViewIfNeeded(); await p.waitForTimeout(200); await shot(.2); await click(p.getByRole('link',{name:'Monitoring',exact:true}).first(),{ms:900,hold:2.4})
writeFileSync('t.json',JSON.stringify(T)); console.log('events',T.length,'shots',n); await b.close(); process.exit(0)
