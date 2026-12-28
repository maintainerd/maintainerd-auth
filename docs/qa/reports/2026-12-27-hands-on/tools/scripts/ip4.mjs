import * as q from './qa.mjs'
import {readFileSync} from 'node:fs'
const G='https://globex.console.auth.maintainerd.local';const sec=readFileSync('qa/olga.secret','utf8')
const a=await q.user('olga');const W=ms=>a.waitForTimeout(ms);const m=a.locator('main').last()
await a.step('detail',async()=>{await a.goto(G+'/providers/identity');await W(2500);await q.menu(a,'Acme staff');await a.getByRole('menuitem',{name:/View/}).click();await W(1800);await q.M(a,'detail',2500);await a.s('idp-detail');for(const t of await m.getByRole('tab').allInnerTexts()){await m.getByRole('tab',{name:t,exact:true}).click();await W(900);await q.M(a,'tab '+t,1500)}const b=a.getByRole('button',{name:/Test/});if(await b.count()){await b.first().click();await q.stepUp(a,sec);await W(2500);console.log((await a.locator('[role=dialog],[role=status],[role=alert]').allInnerTexts()).join(' | ').slice(0,500))}})
await a.step('edit + test',async()=>{await a.goto(a.url().replace(/\?.*/,'')+'/edit');await W(2500);await m.getByRole('button',{name:/Test Connection/}).click();await q.stepUp(a,sec);await W(3000);console.log((await a.locator('main .text-destructive,[role=alert],[role=status]').allInnerTexts()).filter(x=>x&&x.trim()!=='*').join(' | ').slice(0,600));await a.s('idp-test')})
await q.end()
