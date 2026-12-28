import * as q from './qa.mjs'
import {totp,step} from './lib.mjs'
const a=await q.user('quinn2',{fresh:true});const W=ms=>a.waitForTimeout(ms)
await a.step('enrol',async()=>{await a.goto(q.IDN+'/login');await W(1500);await a.box(/Email/).fill('quinn@acme.test');await a.locator('input[type=password]').fill('Early-Bird-55!');await a.btn('Sign in').click();await W(2500);
await q.show(a,'2fa',300);
if(await a.btn(/Send code to my email/).count()){const t0=Date.now();await a.btn(/Send code to my email/).click();const m=await q.otpFrom('quinn@acme.test',t0);await a.getByRole('textbox').first().fill(m.code);await a.btn('Verify').click();await W(2500)}
await a.goto(q.IDN+'/account/mfa/totp');await W(1500);
if(await a.btn(/Remove authenticator/).count()){await a.btn(/Remove authenticator/).click();await W(500);await a.getByRole('dialog').or(a.getByRole('alertdialog')).last().getByRole('button',{name:/Remove/}).last().click();await W(1500);await q.show(a,'removed',600);await a.goto(q.IDN+'/account/mfa/totp');await W(1000)}
await a.btn(/Begin setup/).click();const s=await a.locator('.select-all').innerText();await a.btn(/scanned/).click();await a.locator('#totp-code').fill(totp(s,step()));await a.btn(/Verify & enable/).click();const d=a.getByRole('dialog',{name:'Save your backup codes'});await d.getByRole('button',{name:'Reveal codes'}).click();await d.getByRole('button',{name:'Done'}).click();await a.waitForURL(/account\/mfa$/);await a.goBack();for(const t of [50,300,1500,3000]){await W(t);console.log(t,a.url().slice(-18),(await a.locator('main').last().innerText()).replace(/\n+/g,' / ').slice(0,200))}})
await q.end()
