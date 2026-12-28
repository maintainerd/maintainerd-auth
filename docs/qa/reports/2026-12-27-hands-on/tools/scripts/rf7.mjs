import * as q from './qa.mjs'
const p=await q.user('omar');const W=ms=>p.waitForTimeout(ms)
await p.step('verify',async()=>{console.log(p.url());await p.goto('https://identity.auth.maintainerd.local/email-verification?client_id=kPy0IddJXVEF&registration_flow=beta-testers');await W(1500);console.log(await q.T(p,300))
 const m=await q.otpFrom('omar@acme.test',0);const i=p.getByRole('textbox');if(await i.count()>1){await i.first().fill('omar@acme.test')}await i.last().fill(m.code);await p.getByRole('button',{name:/Verify/}).click();await W(2500);console.log(await q.T(p,300))})
await q.end()
