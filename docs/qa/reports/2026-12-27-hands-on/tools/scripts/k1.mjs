import { user, CON, end, M, D, su, toast, menu, row, act } from './qa.mjs'
import { writeFileSync } from 'node:fs'
const p=await user('admin'); const W=ms=>p.waitForTimeout(ms)
await p.step('service version cleared',async()=>{await p.goto(CON+'/services/create');await W(1500);await p.box(/^Version/).fill('');await p.btn('Create Service').click();await W(800);await M(p,'empty',600)})
await p.step('SPA client',async()=>{await p.goto(CON+'/clients/create');await p.box(/^Name/).fill('pinelog');await p.box(/^Display Name/).fill('Pinelog');await p.box(/^Domain/).fill('app.pinelog.test');console.log(await p.getByRole('main').last().getByRole('textbox').evaluateAll(e=>e.map(x=>(x.labels?.[0]?.innerText||x.getAttribute('aria-label')||x.placeholder||x.name).replace(/\s+/g,' '))));console.log((await p.locator('main').last().innerText()).replace(/\s*\n+\s*/g,' / ').slice(2600,4600));await p.s('client-form',{full:true})})
await end()
