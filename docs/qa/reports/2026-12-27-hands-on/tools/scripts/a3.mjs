import { user, CON, end, expect } from './qa.mjs'
const p=await user('admin',{fresh:true}); const txt=async()=>(await p.locator('main,body').last().innerText()).replace(/\n+/g,' / ').slice(0,600)
await p.goto(CON+'/setup/tenant'); await p.waitForTimeout(800)
const tok=p.getByLabel(/Setup token/).first(), name=p.box(/Tenant name/), disp=p.box(/Display name/), go=p.btn('Create tenant')
await p.step('wrong token refused',async()=>{await tok.fill('nope');await name.fill('acme');await disp.fill('Acme Inc');await go.click();await p.waitForTimeout(700);console.log(await txt());await p.s('wrong-token')})
await p.step('bad tenant name',async()=>{await tok.fill('film-setup-token');await name.fill('Acme Corp!');await go.click();await p.waitForTimeout(500);console.log(await txt());await p.s('bad-name')})
await p.step('create tenant',async()=>{await name.fill('acme');await go.click();await p.waitForURL(/setup\/admin/);await p.s('admin-step');console.log(await txt())})
await p.step('admin weak password',async()=>{for(const l of await p.getByRole('textbox').all())console.log('field:',await l.evaluate(e=>(e.labels?.[0]?.innerText||'').replace(/\s+/g,' ')+' | '+e.type));await p.getByRole('button').last().click();await p.s('admin-empty')})
await end()
