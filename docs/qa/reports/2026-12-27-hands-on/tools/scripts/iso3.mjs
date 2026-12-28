import * as q from './qa.mjs'
import { writeFileSync } from 'node:fs'
const GI='https://globex.identity.auth.maintainerd.local'
const x=await q.user('olga')
await x.step('totp',async()=>{await x.goto(GI+'/account/mfa/totp');await x.waitForTimeout(1500);await x.btn('Begin setup').click();await x.waitForTimeout(1500);const t=await x.locator('main').innerText();const sec=(t.match(/\b[A-Z2-7]{4}(?: ?[A-Z2-7]{4}){3,}\b/)||[''])[0].replace(/ /g,'');console.log('secret length',sec.length);await x.btn(/scanned the code/).click();await x.getByRole('main').getByRole('textbox').last().fill(await q.code(sec));await x.getByRole('button',{name:/^(Verify|Confirm|Enable|Activate|Turn on).*/}).first().click();await x.waitForTimeout(1500);await q.show(x,'done',500);await x.s('olgatotp');writeFileSync('qa/olga.secret',sec)})
await x.keep();await q.end()
