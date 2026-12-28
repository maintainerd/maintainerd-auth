import { user, CON, end, show, stepUp, toast, mail, mails } from './qa.mjs'
import { readFileSync } from 'node:fs'
const sec=readFileSync('qa/admin.secret','utf8')
const p=await user('admin')
await p.goto(CON+'/messaging/email/configure')
await p.step('save with step-up',async()=>{await p.box(/^Host/).fill('127.0.0.1');await p.getByLabel(/^Port/).fill('4025');await p.box(/From Address/).fill('no-reply@acme.test');await p.box(/From Name/).fill('Acme');await p.pick(p.getByRole('combobox',{name:/Encryption/}),/None/i);await p.btn('Save Changes').click();console.log('stepup',await stepUp(p,sec));await p.waitForTimeout(1200);await toast(p);await p.s('email-saved2',{full:true});console.log(p.url(),(await p.locator('main').innerText()).replace(/\n+/g,' / ').slice(0,900))})
await p.step('test mail',async()=>{const t=Date.now();const b=p.getByRole('button',{name:/test/i}).first();await b.click();await p.waitForTimeout(800);await p.s('email-test');const d=p.getByRole('dialog');if(await d.count()){const i=d.getByRole('textbox').first();if(await i.count())await i.fill('alex@acme.test');await d.getByRole('button',{name:/send/i}).click()}await p.waitForTimeout(1500);await toast(p);await p.s('email-test2');console.log((await mail('alex@acme.test',t)).slice(0,900))})
await p.keep(); await end()
