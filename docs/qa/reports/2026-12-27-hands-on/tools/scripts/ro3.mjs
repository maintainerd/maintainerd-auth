import * as q from './qa.mjs'
const a=await q.user('viewer');const W=ms=>a.waitForTimeout(ms);const m=a.locator('main').last()
await a.step('create profile as viewer',async()=>{await a.goto(q.CON+'/users');await W(1500);await q.row(a,'alex').click();await W(1500);await m.getByRole('button',{name:/Create Profile/}).click();await W(900);await q.D(a,'p',300);console.log(a.url());await a.s('ro-prof')})
await a.step('settings',async()=>{await a.goto(q.CON+'/settings');await W(2500);await q.M(a,'set',900);await a.s('ro-set',{full:true})})
await q.end()
