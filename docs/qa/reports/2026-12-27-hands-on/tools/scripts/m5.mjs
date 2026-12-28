import * as q from './qa.mjs'
import { writeFileSync } from 'node:fs'
const G='https://globex.console.auth.maintainerd.local',GI='https://globex.identity.auth.maintainerd.local'
const x=await q.user('spyu',{fresh:true});const m=x.locator('main').last();const dlg=()=>x.locator('[role=dialog],[role=alertdialog]').last()
const txt=async l=>(await l.innerText()).replace(/\s*\n+\s*/g,' / ').slice(0,600)
await q.signin(x,'spy.user','Snow-Peak-77!q',G);await x.waitForTimeout(1500);await x.getByLabel(/^New password/).fill('Olive-Tree-88!z');await x.getByLabel(/^Confirm password/).fill('Olive-Tree-88!z');await x.btn('Set new password').click();await x.waitForTimeout(4000);await x.s('spyin')
await x.step('in',async()=>{if(await x.btn('Sign in').count()&&0){await x.btn('Sign in').click();await x.waitForTimeout(1500)}if(0){await x.getByRole('textbox',{name:/Email/}).fill('spy.user');await x.getByLabel(/^Password/).first().fill('Snow-Peak-77!q');await x.getByRole('button',{name:'Sign in'}).click();await x.waitForTimeout(3500)}
 if(/register\/profile/.test(new URL(x.url()).pathname)){await x.box(/First Name/).fill('Sam');await x.box(/Last Name/).fill('Pike');await x.btn('Create Profile').click();await x.waitForTimeout(4000)}console.log(x.url().slice(0,90),await txt(x.locator('body')))})
await x.step('totp',async()=>{await x.goto(GI+'/account/mfa/totp');await x.waitForTimeout(1500);await x.btn('Begin setup').click();await x.waitForTimeout(1500);const t=await x.locator('main').innerText();const sec=(t.match(/\b[A-Z2-7]{4}(?: ?[A-Z2-7]{4}){3,}\b/)||[''])[0].replace(/ /g,'');await x.btn(/scanned the code/).click();await x.getByRole('main').getByRole('textbox').last().fill(await q.code(sec));await x.getByRole('button',{name:/^(Verify|Confirm|Enable|Activate|Turn on).*/}).first().click();await x.waitForTimeout(1500);console.log('active',await x.getByText('Authenticator app is active').count());writeFileSync('qa/spyu.secret',sec)})
await x.keep();await q.end()
