import * as q from './qa.mjs'
import {execSync} from 'node:child_process'
const sql=s=>execSync(`psql -h 127.0.0.1 -p 5544 -U maintainerd qa -Atc "${s}"`).toString().trim()
const a=await q.user('admin');const W=ms=>a.waitForTimeout(ms)
const id=sql('select user_uuid from users where user_id=11')
const txt=async()=>(await a.locator('main').last().innerText()).replace(/\s+/g,' ')
await a.step('list',async()=>{await a.goto(q.CON+'/users');await W(1500);await a.s('erlist');console.log((await a.getByRole('row').allInnerTexts()).map(x=>x.replace(/\s+/g,' ').slice(0,140)))})
await a.step('page',async()=>{await a.goto(q.CON+'/users/'+id);await W(1500);await a.s('erpage');console.log((await txt()).slice(0,900));await a.getByRole('main').last().getByRole('button',{name:/open menu|actions/i}).first().click().catch(()=>{});await W(400);await a.s('ermenu');console.log(await a.getByRole('menuitem').allInnerTexts());await a.keyboard.press('Escape')})
await a.step('tabs',async()=>{for(const t of await a.getByRole('tab').all()){const n=await t.innerText();await t.click();await W(700);const p=a.getByRole('tabpanel').last();console.log('·',n,'|',(await p.innerText()).replace(/\s+/g,' ').slice(0,160),'|',(await p.getByRole('button').evaluateAll(e=>e.filter(x=>!x.disabled).map(x=>(x.innerText||x.getAttribute('aria-label')||'').trim()))).join(','))}})
await a.step('dcr app',async()=>{await a.goto(q.CON+'/clients/'+sql("select client_uuid from clients where display_name='dcr job' order by 1 desc limit 1"));await W(1500);await a.s('dcrjob');console.log((await txt()).slice(0,700))})
await a.step('html app',async()=>{await a.goto(q.CON+'/clients/'+sql("select client_uuid from clients where display_name like '<img%' limit 1"));await W(1500);await a.s('dcrhtml')})
await a.step('again',async()=>{await a.goto(q.CON+'/users/create');await W(1200);console.log((await a.locator('form').innerText()).replace(/\s+/g,' ').slice(0,400))})
await q.end()
