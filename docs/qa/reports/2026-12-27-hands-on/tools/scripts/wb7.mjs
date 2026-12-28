import * as q from './qa.mjs'
const a=await q.user('admin');const W=ms=>a.waitForTimeout(ms);const m=a.locator('main').last();const Q=q.CON+'/webhooks/01a2b8ba-e7d0-758b-a747-bc7659e7cc93'
const errs=async()=>console.log('   errs:',(await a.locator('main .text-destructive,main [role=alert]').allInnerTexts()).filter(x=>x&&x.trim()!=='*').join(' | ').replace(/\n/g,' ').slice(0,400))
await a.step('quarantined one',async()=>{await a.goto(Q);await W(1500);await q.M(a,'quarantined',500);await a.s('wh-quar');await a.getByRole('button',{name:/Open actions/}).click();console.log((await a.getByRole('menuitem').allInnerTexts()).join('|'));await a.keyboard.press('Escape')})
await a.step('limits',async()=>{await a.goto(Q+'/edit');await W(1500);for(const [r,t] of [['11','0'],['-1','121'],['1.5','2.5'],['','']]){await m.getByRole('spinbutton',{name:/Max retries/}).fill(r);await m.getByRole('spinbutton',{name:/Timeout/}).fill(t);await m.getByRole('button',{name:/^(Update|Save)/}).last().click();await W(700);console.log(r,t);await errs()}})
await a.step('event routes page',async()=>{await a.goto(q.CON+'/events');await W(1800);console.log((await a.getByRole('tab').allInnerTexts()).join('|'));for(const t of await a.getByRole('tab').all()){await t.click();await W(900);await q.M(a,await t.innerText(),500);await a.s('ev-'+(await t.innerText()).trim().replace(/\W+/g,'_'))}})
await q.end()
