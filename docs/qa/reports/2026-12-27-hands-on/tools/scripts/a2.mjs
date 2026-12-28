import { user, CON, end, expect } from './qa.mjs'
const p=await user('admin',{fresh:true})
await p.goto(CON+'/setup/tenant'); await p.waitForTimeout(800)
console.log((await p.locator('body').innerText()).slice(0,900))
for (const l of await p.getByRole('textbox').all()) console.log('field:',await l.evaluate(e=>(e.labels?.[0]?.innerText||e.getAttribute('aria-label')||e.name)+' | '+e.type+' | '+e.placeholder))
await p.getByRole('button').last().click(); await p.s('tenant-empty-submit')
await end()
