import * as q from './qa.mjs'
import {execSync} from 'node:child_process'
const sql=s=>execSync(`psql -h 127.0.0.1 -p 5544 -U maintainerd qa -Atc "${s}"`).toString().trim()
const W=(p,ms)=>p.waitForTimeout(ms)
const u=await q.user('admin')
await u.step('console: session ended while typing',async()=>{await u.goto(q.CON+'/roles/create');await W(u,1300);await u.getByLabel(/^Name/).first().fill('typed-before-end');await u.getByLabel(/Description/).first().fill('long text');
const id=sql("select user_id from users where email='alex@acme.test' and tenant_id=1");console.log(sql(`update user_sessions set revoked_at=now() where user_id=${id} and revoked_at is null`));
await u.getByRole('button',{name:/Create role/i}).last().click();await W(u,4000);await q.show(u,'after',300);await u.screenshot({path:'qa/odd_ended_console.png'})})
await q.end()
