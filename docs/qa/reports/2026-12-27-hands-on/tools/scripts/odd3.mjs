import * as q from './qa.mjs'
import {execSync} from 'node:child_process'
const sql=s=>execSync(`psql -h 127.0.0.1 -p 5544 -U maintainerd qa -Atc "${s}"`).toString().trim()
const W=(p,ms)=>p.waitForTimeout(ms)
const u=await q.user('odd-nina2')
await u.step('in',async()=>{await q.signin(u,'nina@acme.test','Early-Bird-55!',q.IDN);await W(u,1500);await q.show(u,'in',200)})
const end=(mail,t)=>{const id=sql(`select user_id from users where email='${mail}' and tenant_id=${t}`);return sql(`update user_sessions set revoked_at=now() where user_id=${id} and revoked_at is null`)}
await u.step('profile typed, session ended elsewhere',async()=>{await u.goto(q.IDN+'/account/profile/new');await W(u,1500);await q.show(u,'form',300);const f=u.getByLabel(/First name/);await f.fill('Typed');console.log(sql("select column_name from information_schema.columns where table_name='user_sessions'").replace(/\n/g,','));
 console.log('  ended',end('nina@acme.test',1));await u.getByRole('button',{name:/Save|Create|Add/}).last().click();await W(u,3500);await q.show(u,'after',400);await u.screenshot({path:'qa/odd_ended.png'})})
await u.step('sign in again, back to the form?',async()=>{await u.getByLabel(/^Password/).first().waitFor({timeout:5000});await u.getByRole('textbox',{name:/Email/}).fill('nina@acme.test');await u.getByLabel(/^Password/).first().fill('Early-Bird-55!');await u.getByRole('button',{name:'Sign in'}).click();await W(u,3500);await q.show(u,'where',250)})
await u.step('leave a form in the account app',async()=>{await u.goto(q.IDN+'/account/profile');await W(u,1300);await u.goto(q.IDN+'/account/security/username');await W(u,1300);await u.getByRole('textbox').first().fill('ninotchka');await u.getByRole('link',{name:/Profile/}).first().click();await W(u,600);await q.D(u,'menu',200);await u.keyboard.press('Escape');await W(u,300);console.log('   kept',await u.getByRole('textbox').first().inputValue());await u.context().setOffline(true);await u.getByRole('button',{name:/Save|Change|Update/}).last().click();await W(u,1800);await q.show(u,'offline save',420);await u.context().setOffline(false)})
await q.end()
