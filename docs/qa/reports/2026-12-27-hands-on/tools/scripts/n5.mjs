import * as q from './qa.mjs'
import { readFileSync } from 'node:fs'
const G='https://globex.console.auth.maintainerd.local';const osec=readFileSync('qa/olga.secret','utf8')
const o=await q.user('olga');const m=o.locator('main').last();const D=()=>o.locator('[role=dialog],[role=alertdialog]').last();const txt=async(l,n=600)=>'> '+(await l.innerText()).replace(/\s*\n+\s*/g,' / ').slice(0,n)
await o.step('limit off',async()=>{await o.goto(G+'/settings?tab=rate-limit');await o.waitForTimeout(2500);await m.getByRole('switch').first().click();await m.getByRole('button',{name:/Save/}).last().click();await o.waitForTimeout(900);await q.stepUp(o,osec);await o.waitForTimeout(900);await q.toast(o)})
await o.step('ip rules',async()=>{await o.goto(G+'/security?tab=ip-restrictions');await o.waitForTimeout(2500);console.log(await txt(m,900));await m.getByRole('button',{name:/Add|New|Create/}).first().click();await o.waitForTimeout(1200);console.log(o.url(),await txt(await D().count()?D():m,900));await o.s('ipform')})
await o.keep();await q.end()
