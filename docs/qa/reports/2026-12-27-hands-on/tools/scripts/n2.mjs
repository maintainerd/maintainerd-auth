import * as q from './qa.mjs'
import { readFileSync } from 'node:fs'
const G='https://globex.console.auth.maintainerd.local',GI='https://globex.identity.auth.maintainerd.local';const sec=readFileSync('qa/olga.secret','utf8')
const n=await q.user('anon',{fresh:true}),p=await q.user('olga',{fresh:true})
const txt=async(l,n=330)=>'> '+(await l.innerText()).replace(/\s*\n+\s*/g,' / ').slice(0,n)
await n.step('visitor',async()=>{for(const u of [GI,GI+'/register',GI+'/forgot-password']){await n.goto(u);await n.waitForTimeout(2000);console.log(n.url().slice(0,70),await txt(n.locator('body')))}await n.s('mv')})
await p.step('owner signs in during maintenance',async()=>{await q.signin(p,'olga@globex.test','Snow-Peak-77!x',G);await p.waitForTimeout(1500);const b=p.getByRole('textbox').last();if(await b.count()){await b.fill(await q.code(sec));await p.waitForTimeout(600);const v=p.getByRole('button',{name:/^Verify/});if(await v.isEnabled().catch(()=>false))await v.click().catch(()=>{});await p.waitForTimeout(3500)}console.log(p.url().slice(0,90),await txt(p.locator('body'),250));await p.s('mo')})
await p.step('switch off',async()=>{await p.goto(G+'/settings?tab=maintenance');await p.waitForTimeout(2500);const m=p.locator('main').last();console.log('on:',await m.getByRole('switch').first().getAttribute('aria-checked'));await m.getByRole('switch').first().click();await m.getByRole('button',{name:/Save/}).last().click();await p.waitForTimeout(900);await q.stepUp(p,sec);await p.waitForTimeout(900);await q.toast(p)})
await n.step('try again after it ended',async()=>{await n.waitForTimeout(5500);await n.btn('Try again').click();await n.waitForTimeout(2500);console.log(n.url().slice(0,70),await txt(n.locator('body')))})
await p.keep();await q.end()
