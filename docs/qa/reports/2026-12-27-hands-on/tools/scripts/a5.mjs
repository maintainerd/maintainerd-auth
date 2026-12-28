import { user, CON, end, expect } from './qa.mjs'
const p=await user('admin',{fresh:true}); const txt=async()=>(await p.locator('body').innerText()).replace(/\n+/g,' / ').slice(0,400)
await p.step('unfinished setup resumes',async()=>{await p.goto(CON);await p.waitForURL(/setup\/admin/);await p.waitForTimeout(500);await p.s('resume')})
const fill=async(t)=>{await p.getByLabel(/Setup token/).first().fill(t);await p.box(/^Email/).fill('alex@acme.test');await p.getByLabel(/^Password/).first().fill('Passw0rd!Acme');await p.getByLabel(/^Confirm password/).first().fill('Passw0rd!Acme');await p.btn('Complete setup').click()}
await p.step('wrong token',async()=>{await fill('nope');await p.waitForTimeout(600);await p.s('admin-wrong-token');console.log(await txt())})
await p.step('complete',async()=>{await fill('film-setup-token');await p.waitForURL(u=>!/setup/.test(u.pathname),{timeout:20000});await p.waitForTimeout(1500);console.log(p.url(),await txt());await p.s('after-setup')})
await p.step('setup closed now',async()=>{await p.goto(CON+'/setup/admin');await p.waitForTimeout(1500);console.log(p.url());await p.goto(CON+'/setup/tenant');await p.waitForTimeout(1500);console.log(p.url())})
await end()
