import * as q from './qa.mjs'
import { readFileSync } from 'node:fs'
const G='https://globex.console.auth.maintainerd.local',GI='https://globex.identity.auth.maintainerd.local';const osec=readFileSync('qa/olga.secret','utf8')
const p=await q.user('olgax',{fresh:true});const txt=async(l,n=400)=>'> '+(await l.innerText()).replace(/\s*\n+\s*/g,' / ').slice(0,n)
await p.step('sign in',async()=>{await q.signin(p,'olga@globex.test','Snow-Peak-77!x',G);await p.waitForTimeout(1500);const t=p.getByRole('textbox').last();if(/login/.test(p.url())&&await t.count()){await t.fill(await q.code(osec));await p.waitForTimeout(600);const v=p.getByRole('button',{name:/^Verify/});if(await v.isEnabled().catch(()=>false))await v.click().catch(()=>{});await p.waitForTimeout(4000)}console.log(p.url().slice(0,90),await txt(p.locator('body')));await p.s('rlin')})
await p.step('account page',async()=>{await p.goto(GI+'/account/profile');await p.waitForTimeout(3000);console.log(p.url().slice(0,90),await txt(p.locator('body')));await p.s('rlacc')})
await q.end()
