import * as q from './qa.mjs'
import {readFileSync,existsSync,writeFileSync,rmSync} from 'node:fs'
import {createHmac} from 'node:crypto'
const a=await q.user('admin');const W=ms=>a.waitForTimeout(ms);const m=a.locator('main').last();const U=q.CON+'/webhooks/01a2b9a4-4d7e-757f-9bd7-9581e39dc0f1'
const log=()=>existsSync('hook.log')?readFileSync('hook.log','utf8').trim().split('\n').map(x=>JSON.parse(x)).filter(x=>x.url==='/in'):[]
let secret='';const n0=()=>log().length
const show=l=>{const e=log();const x=e[e.length-1];if(!x)return console.log(l,'nothing');const sig='sha256='+createHmac('sha256',secret).update(x.h['x-maintainerd-timestamp']+'.'+x.b).digest('hex');console.log(l,'n',e.length,x.h['x-maintainerd-event'],'attempt',x.h['x-maintainerd-attempt'],'signature',sig===x.h['x-maintainerd-signature-256'],'age',Math.round(x.t/1000-x.h['x-maintainerd-timestamp']),x.b.slice(0,400))}
const role=async n=>{await a.goto(q.CON+'/roles/create');await W(1500);await m.getByRole('textbox',{name:/Name/}).first().fill(n);const d=m.getByRole('textbox',{name:/Description/});if(await d.count())await d.fill('for a webhook');await m.getByRole('button',{name:/^Create/}).last().click();await q.su(a);await W(1200)}
await a.step('rotate secret',async()=>{await a.goto(U+'/edit');await W(1800);await a.getByRole('switch',{name:/Rotate/}).click();await a.s('wh-edit');await m.getByRole('button',{name:/^(Update|Save)/}).last().click();await q.su(a);await W(1500);secret=await a.evaluate(()=>[...document.querySelectorAll('main *')].map(x=>x.value||(!x.children.length&&x.textContent)||'').filter(t=>/^[\w-]{40,}$/.test(t))[0]);writeFileSync('qa/hook.secret',secret||'');console.log('len',secret?.length,a.url());await a.getByRole('button',{name:/saved it/}).click().catch(()=>console.log('no continue'));await W(900);console.log(a.url())})
await a.step('delivered',async()=>{const b=n0();await role('hook-role-3');await W(8000);console.log('new',n0()-b);show('role.created')})
await a.step('receiver says 500',async()=>{writeFileSync('hook.code','500');await role('hook-role-4');await W(12000);show('500');await a.goto(U+'?tab=deliveries');await W(1500);await q.M(a,'deliveries',1200);await a.s('wh-del')})
rmSync('hook.code',{force:true})
await q.end()
