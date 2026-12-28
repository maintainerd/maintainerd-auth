import * as q from './qa.mjs'
const a=await q.user('admin');const W=ms=>a.waitForTimeout(ms);const m=a.locator('main').last()
const errs=async()=>console.log('   errs:',(await a.locator('main .text-destructive,main [role=alert]').allInnerTexts()).filter(x=>x&&x.trim()!=='*').join(' | ').replace(/\n/g,' ').slice(0,600))
const save=async()=>{await m.getByRole('button',{name:/^(Save|Update|Create)/}).last().click();await q.su(a);await W(1500);await q.toast(a);await errs();console.log('   ',a.url().slice(40,100))}
await a.step('new theme form',async()=>{await a.goto(q.CON+'/branding/templates/create');await W(2000);console.log((await m.locator('input,textarea,[role=combobox],[role=switch]').evaluateAll(e=>e.map(x=>(x.id||x.name||x.getAttribute('aria-label'))+'='+String(x.value||x.innerText||'').slice(0,25)))).join(' ; ').slice(0,2500));await a.s('th-form',{full:true});await save()})
await q.end()
