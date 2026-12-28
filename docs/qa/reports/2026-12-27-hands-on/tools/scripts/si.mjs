import * as q from './qa.mjs'
const p=await q.user('admin',{fresh:true});await q.signin(p,'alex@acme.test','Passw0rd!Acme')
const t=p.getByRole('textbox');if(/login/.test(p.url())&&await t.count()){await t.first().fill(await q.code(q.sec()));const v=p.getByRole('button',{name:/Verify|Continue|Sign in/});if(await v.count())await v.first().click().catch(()=>{});await p.waitForTimeout(4000)}
await q.show(p,'in',200);await p.keep();await q.end()
