import * as q from './qa.mjs'
import {readFileSync,existsSync,writeFileSync,rmSync} from 'node:fs'
const a=await q.user('admin');const W=ms=>a.waitForTimeout(ms);const m=a.locator('main').last();const U=q.CON+'/webhooks/01a2b9a4-4d7e-757f-9bd7-9581e39dc0f1'
const log=()=>readFileSync('hook.log','utf8').trim().split('\n').map(x=>JSON.parse(x))
await a.step('switch off then replay',async()=>{await a.goto(U+'?tab=deliveries');await W(1500);await a.getByRole('button',{name:/Open actions/}).click();await a.getByRole('menuitem',{name:/Deactivate/}).click();await W(500);const d=a.getByRole('dialog').or(a.getByRole('alertdialog')).last();await d.getByRole('button',{name:/Deactivate/}).click();await q.su(a);await W(1000);await q.toast(a);const n=log().length;await m.getByRole('button',{name:'Replay'}).first().click();await q.su(a);await W(2500);await q.toast(a);console.log('receiver got',log().length-n);await a.s('wh-off')})
await a.step('on again; delete with name',async()=>{await a.getByRole('button',{name:/Open actions/}).click();console.log((await a.getByRole('menuitem').allInnerTexts()).join('|'));await a.getByRole('menuitem',{name:/Activate/}).click();await W(700);const d=a.getByRole('dialog').or(a.getByRole('alertdialog'));if(await d.count())await d.last().getByRole('button',{name:/Activate/}).click();await q.su(a);await W(900);await q.toast(a)})
await q.end()
