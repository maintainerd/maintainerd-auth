import { user, CON, end, expect } from './qa.mjs'
const p=await user('admin',{fresh:true}); const txt=async()=>(await p.locator('body').innerText()).replace(/\n+/g,' / ').slice(0,500)
await p.goto(CON); await p.waitForTimeout(1000); console.log('resumes at',p.url())
await p.goto(CON+'/setup/tenant'); await p.waitForTimeout(800); console.log('setup/tenant again ->',p.url())
await p.goto(CON+'/setup/admin'); await p.waitForTimeout(800); console.log(await txt())
const go=p.btn('Complete setup')
await p.step('empty',async()=>{await go.click();await p.s('admin-empty2')})
await p.step('weak + mismatch',async()=>{await p.box(/^Email/).fill('alex@acme.test');await p.getByLabel(/^Password/).first().fill('password');await p.getByLabel(/^Confirm password/).first().fill('passwor');await go.click();await p.waitForTimeout(500);await p.s('admin-weak');console.log(await txt())})
await end()
