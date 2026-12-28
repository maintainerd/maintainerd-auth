import * as q from './qa.mjs'
import {execSync} from 'node:child_process'
const sql=s=>execSync(`psql -h 127.0.0.1 -p 5544 -U maintainerd qa -Atc "${s}"`).toString().trim()
const u=await q.user('odd-nina');const W=(p,ms)=>p.waitForTimeout(ms)
await u.step('sign in at the account app',async()=>{await q.signin(u,'quinn@acme.test','Early-Bird-55!',q.IDN);await W(u,1500);await q.show(u,'in',300)})
const T=async(l)=>q.show(u,l,420)
await u.step('session ends while typing',async()=>{
 console.log(sql("select user_id from users where email='quinn@acme.test' and tenant_id=1"))
 await u.goto(q.IDN+'/account/profiles');await W(u,1500);await T('profiles')
})
await u.step('offline sign-in page',async()=>{const f=await u.context().browser().newContext({ignoreHTTPSErrors:true});const p=await f.newPage();await p.goto(q.IDN);await p.getByLabel(/^Password/).first().waitFor();await p.getByRole('textbox',{name:/Email/}).fill('quinn@acme.test');await p.getByLabel(/^Password/).first().fill('Early-Bird-55!');await f.setOffline(true);await p.getByRole('button',{name:'Sign in'}).click();await W(p,2500);await q.show(p,'offline sign-in',500);await p.screenshot({path:'qa/odd_offsign.png'});console.log('   kept',await p.getByRole('textbox',{name:/Email/}).inputValue());await p.getByRole('link',{name:/Forgot/}).click();await W(p,2500);await q.show(p,'offline link',400);await p.screenshot({path:'qa/odd_offlink.png'});await f.setOffline(false);await W(p,3500);await q.show(p,'back online',300);await f.close()})
await q.end()
