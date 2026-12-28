import * as q from './qa.mjs'
const a=await q.user('admin');const W=ms=>a.waitForTimeout(ms);const m=a.locator('main').last()
const errs=async()=>console.log('   errs:',(await a.locator('main .text-destructive,main [role=alert]').allInnerTexts()).filter(x=>x&&x.trim()!=='*').join(' | ').replace(/\n/g,' ').slice(0,400))
await a.step('make viewer role',async()=>{await a.goto(q.CON+'/roles');await W(1500);console.log((await a.getByRole('row').allInnerTexts()).map(x=>x.split('\n')[0]).join(','))})
await a.step('system roles perms',async()=>{for(const n of ['viewer','read','auditor']){await a.goto(q.CON+'/roles?search='+n);await W(1200);console.log(n,(await a.getByRole('row').allInnerTexts()).slice(1).map(x=>x.replace(/\s+/g,' ').slice(0,100)))}})
await q.end()
