import * as q from './qa.mjs'
const a=await q.user('admin');const W=ms=>a.waitForTimeout(ms);const m=a.locator('main').last()
const btn=a.locator('[data-console-top-create-button]')
await a.step('create menu',async()=>{await a.goto(q.CON+'/dashboard');await W(1500);for(let i=0;i<12;i++){await btn.click();await a.getByRole('menuitem').first().waitFor();const it=a.getByRole('menuitem').nth(i);const n=(await it.innerText()).trim();await it.click();await W(1100);console.log(n.padEnd(18),a.url().slice(40).padEnd(34),(await m.innerText()).replace(/\n+/g,' / ').slice(0,80))}})
await a.step('later page search',async()=>{await a.goto(q.CON+'/monitoring?page=5');await W(1500);await m.getByRole('textbox').first().fill('alex');await W(1500);console.log((await m.innerText()).match(/\d+-\d+ of [\d,+]+|No results/)?.[0]);await a.goto(q.CON+'/users?page=999');await W(1800);console.log((await m.innerText()).match(/\d+-\d+ of [\d,+]+|No results/)?.[0],a.url().slice(40));await a.goto(q.CON+'/users?search=_');await W(1400);console.log('_',(await m.innerText()).match(/\d+-\d+ of [\d,+]+|No results/)?.[0])})
await a.step('signing keys',async()=>{await a.goto(q.CON+'/security?tab=signing-keys');await W(1800);await q.M(a,'keys',900);await a.s('sk')})
await q.end()
