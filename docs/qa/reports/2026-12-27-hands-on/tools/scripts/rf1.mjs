import * as q from './qa.mjs'
const a=await q.user('admin');const W=ms=>a.waitForTimeout(ms)
await a.step('list',async()=>{await a.goto(q.CON+'/registration-flows');await W(2500);await q.M(a,'list',900);await a.s('rf-list')})
await a.step('create page',async()=>{await a.goto(q.CON+'/registration-flows/create');await W(2500);await q.M(a,'create',2500);await a.s('rf-create');console.log('controls',JSON.stringify(await a.evaluate(()=>[...document.querySelectorAll('main input,main button,main textarea,main [role=combobox],main [role=switch]')].map(e=>[e.tagName,e.type||e.getAttribute('role'),e.id||e.name,e.getAttribute('aria-label')||e.innerText.slice(0,40)]))).slice(0,2500))})
await a.step('empty',async()=>{await a.locator('main').last().getByRole('button',{name:/Create/}).last().click();await W(600);console.log((await a.locator('main [role=alert],main .text-destructive').allInnerTexts()).join(' | '));console.log('focus',await a.evaluate(()=>document.activeElement.id))})
await q.end()
