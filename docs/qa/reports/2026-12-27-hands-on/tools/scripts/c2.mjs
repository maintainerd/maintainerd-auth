import { user, CON, end, show } from './qa.mjs'
const p=await user('admin')
for(const path of ['/dashboard','/users']){ const t=Date.now(); await p.goto(CON+path); await p.getByRole('navigation').first().waitFor({timeout:20000}); console.log(path,'ready after',Date.now()-t,'ms',p.url())}
// token gone, identity still signed in
await p.context().clearCookies({domain:'console.auth.maintainerd.local'}); const t=Date.now(); await p.goto(CON+'/roles'); await p.getByRole('heading',{name:'Roles'}).waitFor({timeout:20000}); console.log('silent renew',Date.now()-t,'ms',p.url())
await p.waitForTimeout(1500); await show(p,'roles',300); await p.keep(); await end()
