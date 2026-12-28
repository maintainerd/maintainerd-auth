import * as q from './qa.mjs'
import { readFileSync } from 'node:fs'
const G='https://globex.console.auth.maintainerd.local',GI='https://globex.identity.auth.maintainerd.local';const sec=readFileSync('qa/olga.secret','utf8')
const o=await q.user('olga'),n=await q.user('anon',{fresh:true});const m=o.locator('main').last()
const txt=async(l,n=700)=>'> '+(await l.innerText()).replace(/\s*\n+\s*/g,' / ').slice(0,n)
await o.goto(G+'/settings?tab=maintenance');await o.waitForTimeout(2500);for(const t of [])await o.step(t,async()=>{await o.goto(G+'/settings?tab='+t);await o.waitForTimeout(2000);console.log((await txt(m,1100)));await o.s('set-'+t,{full:true})})
await o.step('maintenance on',async()=>{for(const w of await m.getByRole('switch').all())console.log('switch',await w.getAttribute('id'),await w.getAttribute('aria-label'),await w.getAttribute('aria-checked'));await m.getByRole('switch').first().click();const t=m.getByRole('textbox').first();if(await t.count())await t.fill('Back at 5 pm. <b>Sorry</b> 🙏');await m.getByRole('button',{name:/Save/}).last().click();await o.waitForTimeout(900);console.log('stepup',await q.stepUp(o,sec));await o.waitForTimeout(900);await q.toast(o);await o.s('maint-on',{full:true})})
await n.step('visitor',async()=>{for(const u of [GI,G]){await n.goto(u);await n.waitForTimeout(2500);console.log(n.url().slice(0,70),await txt(n.locator('body'),400));await n.s('maint-visitor')}})
await o.step('owner still in',async()=>{await o.goto(G+'/users');await o.waitForTimeout(2500);console.log(o.url(),await txt(o.locator('body'),300));await o.s('maint-owner')})
await o.step('sign out and in during maintenance',async()=>{const p=await q.user('olga2',{fresh:true});await q.signin(p,'olga@globex.test','Snow-Peak-77!x',G).catch(e=>console.log('no form'));console.log(p.url().slice(0,70),await txt(p.locator('body'),400));await p.s('maint-signin')})
await o.keep();await q.end()
