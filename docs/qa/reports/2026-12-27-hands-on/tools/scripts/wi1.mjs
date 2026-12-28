import * as q from './qa.mjs'
const a=await q.user('admin');const W=ms=>a.waitForTimeout(ms);const m=a.locator('main').last()
const errs=async()=>console.log('   errs:',(await a.locator('main .text-destructive,main [role=alert]').allInnerTexts()).filter(x=>x&&x.trim()!=='*').join(' | ').replace(/\n/g,' ').slice(0,600))
await a.step('list',async()=>{await a.goto(q.CON+'/workload-identity');await W(1800);await q.M(a,'list',700)})
await a.step('empty form',async()=>{await a.goto(q.CON+'/workload-identity/create');await W(1800);await q.M(a,'form',1500);console.log((await m.getByRole('textbox').evaluateAll(e=>e.map(x=>x.id+':'+x.placeholder+':'+x.value))).join(' ; '));await a.s('wi-form',{full:true});await m.getByRole('button',{name:/^Create/}).last().click();await W(700);await errs();await a.s('wi-empty',{full:true})})
await q.end()
