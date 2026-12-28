import * as q from './qa.mjs'
import {execSync} from 'node:child_process'
const sql=s=>execSync(`psql -h 127.0.0.1 -p 5544 -U maintainerd qa -Atc "${s}"`).toString().trim()
const a=await q.user('admin');const W=ms=>a.waitForTimeout(ms)
const rows=async()=>(await a.getByRole('row').allInnerTexts()).map(x=>x.replace(/\s+/g,' ').slice(0,150))
await a.step('log',async()=>{await a.goto(q.CON+'/monitoring?search=erased');await W(1500);await a.s('erlog');console.log(a.url(),await rows());await a.goto(q.CON+'/monitoring?search=deleted_');await W(1500);console.log((await rows()).slice(0,5))})
await a.step('role',async()=>{for(const r of sql('select r.role_uuid from user_roles u join roles r using(role_id) where user_id=11').split('\n')){await a.goto(q.CON+'/roles/'+r);await W(1300);console.log((await a.locator('main').last().innerText()).replace(/\s+/g,' ').slice(0,300));const t=a.getByRole('tab',{name:/Users/});if(await t.count()){await t.click();await W(900);await a.s('errole');console.log((await a.getByRole('tabpanel').last().innerText()).replace(/\s+/g,' ').slice(0,300))}}})
await q.end()
