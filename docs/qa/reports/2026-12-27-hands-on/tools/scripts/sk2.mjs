import * as q from './qa.mjs'
import {execSync} from 'node:child_process'
const a=await q.user('admin');const W=ms=>a.waitForTimeout(ms);const m=a.locator('main').last()
const kids=()=>execSync(`curl -sk --noproxy identity-api.auth.maintainerd.local https://identity-api.auth.maintainerd.local/.well-known/jwks.json | python3 -c "import sys,json;print([k['kid'] for k in json.load(sys.stdin)['keys']])"`).toString().trim()
const dlg=async n=>{await W(600);await q.D(a,'dlg',500);const d=a.getByRole('dialog').or(a.getByRole('alertdialog')).last();const t=d.getByRole('textbox');if(await t.count()){const x=((await d.innerText()).match(/Type\s+([\s\S]*?)\s+to confirm/)||[])[1];if(x)await t.first().fill(x)}await d.getByRole('button',{name:n}).last().click();await q.su(a);await W(1500);await q.toast(a)}
const api=async l=>{const r=await a.evaluate(async()=>{const r=await fetch('/api/v1/users?page=1&limit=1',{credentials:'include'});return r.status}).catch(e=>e.message);console.log('  ',l,'session call',r)}
await a.step('retire old',async()=>{await a.goto(q.CON+'/security?tab=signing-keys');await W(1800);await m.getByRole('button',{name:'Retire'}).click();await dlg(/Retire/);console.log(kids());await a.reload();await W(2500);console.log('me',a.url().slice(8,70));await api('after retire')})
await a.step('compromise the signing one',async()=>{if(a.url().includes('login'))return;await a.goto(q.CON+'/security?tab=signing-keys');await W(1800);await m.getByRole('button',{name:/Mark compromised/}).first().click();await dlg(/Mark/);console.log(kids(),a.url().slice(8,70));await a.s('sk-comp');await api('after');await a.reload();await W(3000);console.log('me',a.url().slice(8,70));await a.s('sk-comp2')})
await q.end()
