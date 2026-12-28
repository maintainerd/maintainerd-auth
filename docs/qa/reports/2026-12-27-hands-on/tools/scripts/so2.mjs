import * as q from './qa.mjs'
const GI='https://globex.identity.auth.maintainerd.local'
const o=await q.user('olga');const txt=async(l,n=350)=>'> '+(await l.innerText()).replace(/\s*\n+\s*/g,' / ').slice(0,n)
const ctx=o.context();const c=await ctx.newPage()
c.on('response',r=>{if(/api\/v1/.test(r.url()))console.log('  tab2',r.status(),r.request().method(),r.url().replace(/.*api\/v1/,'').slice(0,60))})
await o.step('account pages in two tabs',async()=>{await o.goto(GI+'/account/profile');await o.waitForTimeout(2000);await c.goto(GI+'/account/profile');await c.waitForTimeout(2000);console.log('--- sign out');await o.getByRole('button',{name:/Sign out/}).or(o.getByRole('link',{name:/Sign out/})).first().click();await o.waitForTimeout(3000);console.log(o.url(),await txt(o.locator('body'),250));
 for(const n of ['Sessions','Trusted Devices','Profile']){await c.getByRole('link',{name:n}).first().click().catch(e=>console.log('no link',n));await c.waitForTimeout(3500);console.log(n,c.url().slice(8,90),await txt(c.locator('main'),500))}await c.screenshot({path:'qa/out3.png'})})
await q.end()
