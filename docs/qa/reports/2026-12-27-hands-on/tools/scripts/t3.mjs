import * as q from './qa.mjs'
const x=await q.user('olga',{fresh:true});await x.goto(process.env.L);await x.waitForTimeout(2500);await q.show(x,'accept',700);await x.s('gaccept',{full:true});
await x.step('fill',async()=>{for(const [n,v] of [[/First name/,'Olga'],[/Last name/,'Petrova'],[/Username/,'olga']]){const e=x.getByRole('textbox',{name:n});if(await e.count()&&await e.isEnabled())await e.fill(v)}
const pw=x.locator('input[type=password]');for(let i=0;i<await pw.count();i++)await pw.nth(i).fill('Snow-Peak-77!x');const cb=x.getByRole('checkbox');if(await cb.count())await cb.first().click();
await x.waitForTimeout(800);await x.s('gfilled');await x.locator('button[type=submit]').dblclick();await x.waitForTimeout(4000);await q.show(x,'accepted',700);await x.s('gaccepted');await x.keep()})
await q.end()
