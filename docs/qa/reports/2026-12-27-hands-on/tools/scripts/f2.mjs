import { user, IDN, CON, end, show, raw, code, stepUp, toast } from './qa.mjs'
import { writeFileSync } from 'node:fs'
const p=await user('admin'); let sec=''
await p.goto(IDN+'/account/mfa/totp'); await p.btn('Begin setup').click(); await p.waitForTimeout(1000); await p.s('qr',{full:true})
const t=await p.locator('main').innerText(); sec=(t.match(/\b[A-Z2-7]{4}(?: ?[A-Z2-7]{4}){3,}\b/)||[''])[0].replace(/ /g,''); console.log('secret length',sec.length); await show(p,'qr',1200)
await p.btn(/scanned the code/).click(); await p.step('wrong code',async()=>{const i=p.getByRole('main').getByRole('textbox').last();await i.fill('000000');await p.getByRole('button',{name:/^(Verify|Confirm|Enable|Activate|Turn on).*/}).first().click();await p.waitForTimeout(700);await p.s('wrong')})
await p.step('right code',async()=>{const i=p.getByRole('main').getByRole('textbox').last();await i.fill(await code(sec));await p.getByRole('button',{name:/^(Verify|Confirm|Enable|Activate|Turn on).*/}).first().click();await p.waitForTimeout(1200);await show(p,'done',1500);await p.s('backup',{full:true});writeFileSync('qa/admin.secret',sec)})
await p.keep(); await end()
