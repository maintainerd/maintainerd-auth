import * as q from './qa.mjs'
import { writeFileSync } from 'node:fs'
const a=await q.user('admin');const m=a.locator('main').last();const D=()=>a.locator('[role=dialog],[role=alertdialog]').last();const txt=async(l,n=600)=>'> '+(await l.innerText()).replace(/\s*\n+\s*/g,' / ').slice(0,n)
const links={}
const invite=async(email)=>{const t=Date.now();await a.goto(q.CON+'/invites/create');await a.waitForTimeout(2200);await m.getByRole('textbox',{name:/Email/}).fill(email);await m.getByRole('button',{name:/Send|Create|Invite/}).last().click();await a.waitForTimeout(900);await q.stepUp(a,q.sec());await a.waitForTimeout(1500);await q.toast(a);const o=await q.otpFrom(email,t).catch(e=>null);links[email]=o?.links?.find(l=>/invite/.test(l));console.log(email,a.url().slice(30,90),(links[email]||'NO LINK').slice(0,120))}
await a.step('form',async()=>{await a.goto(q.CON+'/invites/create');await a.waitForTimeout(2200);console.log(await txt(m,900));await a.s('inv',{full:true})})
for(const e of ['ivan','irma','iris','igor'])await a.step(e,()=>invite(e+'@acme.test'))
await a.step('same again',()=>invite('ivan@acme.test'));await a.step('existing user',()=>invite('ivy@acme.test'));await a.step('upper case',()=>invite('IVAN@ACME.TEST'))
await a.step('list',async()=>{await a.goto(q.CON+'/invites');await a.waitForTimeout(2200);console.log(await txt(m,1500));await a.s('invlist',{full:true});await m.getByRole('row').nth(1).getByRole('button',{name:/Open menu/}).click();await a.waitForTimeout(300);console.log(await txt(a.getByRole('menu')))})
writeFileSync('qa/inv.json',JSON.stringify(links));await a.keep();await q.end()
