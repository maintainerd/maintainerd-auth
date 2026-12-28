import * as q from './qa.mjs'
const a=await q.user('admin');const W=ms=>a.waitForTimeout(ms)
await a.step('list',async()=>{await a.goto(q.CON+'/providers/identity');await W(2500);await q.M(a,'list',700)})
await a.step('create',async()=>{await a.goto(q.CON+'/providers/identity/create');await W(2500);await q.M(a,'create',2500);await a.s('idp-create');console.log(JSON.stringify(await a.evaluate(()=>[...document.querySelectorAll('main input,main button,main textarea')].map(e=>[e.tagName[0],e.type,e.id||e.name,e.innerText.slice(0,30)]))).slice(0,2500));await a.locator('main').last().getByRole('button',{name:/^Create/}).last().click();await W(700);console.log((await a.locator('main .text-destructive,[role=alert]').allInnerTexts()).filter(x=>x.trim()!=='*').join(' | '))})
await q.end()
