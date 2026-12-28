import * as q from './qa.mjs'
import { readFileSync } from 'node:fs'
const G='https://globex.console.auth.maintainerd.local';const osec=readFileSync('qa/olga.secret','utf8')
const a=await q.user('admin'),o=await q.user('olga'),n=await q.user('anon',{fresh:true}),b=await q.user('admin2',{fresh:true})
const txt=async(l,n=330)=>'> '+(await l.innerText()).replace(/\s*\n+\s*/g,' / ').slice(0,n)
const M=async(p,base,sec,label)=>{const m=p.locator('main').last();await p.goto(base+'/settings?tab=maintenance');await p.waitForTimeout(2500);await m.getByRole('switch').first().click();await m.getByRole('button',{name:/Save/}).last().click();await p.waitForTimeout(900);await q.stepUp(p,sec);await p.waitForTimeout(900);await q.toast(p);console.log(label,await m.getByRole('switch').first().getAttribute('aria-checked'))}
const inn=async(p,id,pw,base,sec)=>{await q.signin(p,id,pw,base);await p.waitForTimeout(1500);const t=p.getByRole('textbox').last();if(/login/.test(p.url())&&await t.count()){await t.fill(await q.code(sec));await p.waitForTimeout(600);const v=p.getByRole('button',{name:/^Verify/});if(await v.isEnabled().catch(()=>false))await v.click().catch(()=>{});await p.waitForTimeout(3500)}console.log(p.url().slice(0,80),await txt(p.locator('body'),160))}
await a.step('root on',()=>M(a,q.CON,q.sec(),'root maintenance'))
await n.step('app user',async()=>{await n.goto(q.APP);await n.btn('Sign in').click();await n.waitForTimeout(3500);console.log(n.url().slice(0,70),await txt(n.locator('body')))})
await n.step('direct',async()=>{await n.goto(q.IDN+'/login');await n.waitForTimeout(2500);console.log(n.url().slice(0,70),await txt(n.locator('body')))})
await b.step('alex signs in',()=>inn(b,'alex@acme.test','Passw0rd!Acme',q.CON,q.sec()))
await a.step('root off',()=>M(a,q.CON,q.sec(),'root maintenance'))
await o.step('rate limit 1 per hour',async()=>{const m=o.locator('main').last();await o.goto(G+'/settings?tab=rate-limit');await o.waitForTimeout(2500);await m.getByRole('switch').first().click();await m.getByLabel(/Requests per Window/).fill('1');await m.getByLabel(/Window Duration/).fill('3600');await m.getByRole('button',{name:/Save/}).last().click();await o.waitForTimeout(900);await q.stepUp(o,osec);await o.waitForTimeout(900);await q.toast(o);await o.s('rl1',{full:true});await o.waitForTimeout(5500);await o.goto(G+'/settings?tab=rate-limit');await o.waitForTimeout(3000);console.log(await txt(o.locator('body'),500));await o.s('rl2')})
await a.keep();await o.keep();await q.end()
