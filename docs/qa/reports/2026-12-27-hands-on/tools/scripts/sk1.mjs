import * as q from './qa.mjs'
import {execSync} from 'node:child_process'
const a=await q.user('admin');const W=ms=>a.waitForTimeout(ms);const m=a.locator('main').last()
const kids=()=>execSync(`curl -sk --noproxy identity-api.auth.maintainerd.local https://identity-api.auth.maintainerd.local/.well-known/jwks.json | python3 -c "import sys,json;print([k['kid'] for k in json.load(sys.stdin)['keys']])"`).toString().trim()
const dlg=async n=>{await W(600);await q.D(a,'dlg',500);const d=a.getByRole('dialog').or(a.getByRole('alertdialog')).last();const t=d.getByRole('textbox');if(await t.count()){const x=((await d.innerText()).match(/Type\s+([\s\S]*?)\s+to confirm/)||[])[1];if(x)await t.first().fill(x)}await d.getByRole('button',{name:n}).last().click();await q.su(a);await W(1500);await q.toast(a)}
const api=async l=>{const r=await a.evaluate(async()=>{const r=await fetch('/api/v1/users?page=1&limit=1',{credentials:'include'});return r.status}).catch(e=>e.message);console.log('  ',l,'session call',r)}
await a.step('rotate',async()=>{console.log('before',kids());await a.goto(q.CON+'/security?tab=signing-keys');await W(1800);await api('before');await m.getByRole('button',{name:/Rotate key/}).click();await dlg(/Rotate/);await W(800);await q.M(a,'after',900);await a.s('sk-rot',{full:true});console.log('after',kids());await api('after')})
await a.step('still signed in after reload',async()=>{await a.goto(q.CON+'/users');await W(2000);console.log(a.url().slice(8,60));const b=await q.user('anon',{fresh:true});await q.signin(b,'maya@acme.test',process.env.MP||'x',q.IDN+'/login').catch(()=>{});await q.show(b,'other user',150)})
await a.step('retire/compromise the old',async()=>{await a.goto(q.CON+'/security?tab=signing-keys');await W(1800);console.log((await m.getByRole('button').allInnerTexts()).join('|'))})
await q.end()
