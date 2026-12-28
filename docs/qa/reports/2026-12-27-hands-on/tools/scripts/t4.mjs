import * as q from './qa.mjs'
const G='https://globex.console.auth.maintainerd.local',GI='https://globex.identity.auth.maintainerd.local'
const x=await q.user('olga');await x.goto(GI+'/register/profile');await x.waitForTimeout(2000);
await x.step('profile',async()=>{await x.box(/First Name/).fill('Olga');await x.box(/Last Name/).fill('Petrova');await x.s('prof');await x.btn('Create Profile').click();await x.waitForTimeout(3000);await q.show(x,'after profile',300)})
await x.step('console',async()=>{await x.goto(G);await x.waitForTimeout(4000);await q.show(x,'console',500);await x.s('gconsole',{full:true})})
await x.step('pages',async()=>{for(const r of ['users','roles','clients','apis','tenants','settings','security','branding','monitoring']){await x.goto(G+'/'+r);await x.waitForTimeout(1500);console.log(r,'::',(await x.locator('main').last().innerText()).replace(/\s*\n+\s*/g,' / ').slice(0,260))}await x.s('gsettings')})
await x.keep();await q.end()
