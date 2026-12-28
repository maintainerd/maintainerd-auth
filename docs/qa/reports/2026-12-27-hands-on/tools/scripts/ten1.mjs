import * as q from './qa.mjs'
import {execSync} from 'node:child_process'
const sql=s=>execSync(`psql -h 127.0.0.1 -p 5544 -U maintainerd qa -Atc "${s}"`).toString().trim()
const W=(p,ms)=>p.waitForTimeout(ms);const Z='https://zeta.console.auth.maintainerd.local',ZI='https://zeta.identity.auth.maintainerd.local'
const a=await q.user('admin')
await a.step('create company',async()=>{await a.goto(q.CON+'/tenants/create');await W(a,1300);await a.getByLabel(/Tenant Name/).fill('zeta');await a.getByLabel(/Display Name/).fill('Zeta Works');await a.getByLabel(/Description/).fill('Throwaway');await a.getByRole('button',{name:/Create Tenant/i}).last().click();await q.su(a);await W(a,2500);await q.toast(a);await a.s('zeta');console.log(sql("select tenant_id,name,status from tenants"));await q.M(a,'made',900)})
await a.step('members',async()=>{const id=sql("select tenant_uuid from tenants where name='zeta' and deleted_at is null");await a.goto(q.CON+'/tenants/'+id);await W(a,1500);for(const t of await a.getByRole('tab').all())console.log(await t.innerText());const t=a.getByRole('tab',{name:/Members/});if(await t.count())await t.click();await W(a,900);await q.M(a,'members',900);await a.s('zeta-members')})
await q.end()
