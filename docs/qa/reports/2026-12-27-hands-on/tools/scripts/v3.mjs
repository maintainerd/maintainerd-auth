import * as q from './qa.mjs'
import { readFileSync } from 'node:fs'
import { execSync } from 'node:child_process'
const L=JSON.parse(readFileSync('qa/inv.json','utf8'));const sql=s=>execSync(`psql -h 127.0.0.1 -p 5544 -U maintainerd qa -Atc "${s}"`).toString().trim()
const a=await q.user('admin');const m=a.locator('main').last();const D=()=>a.locator('[role=dialog],[role=alertdialog]').last();const txt=async(l,n=420)=>'> '+(await l.innerText()).replace(/\s*\n+\s*/g,' / ').slice(0,n)
L['ivan@acme.test']=(await q.otpFrom('ivan@acme.test',Date.now()-5400000)).links.find(l=>/invite/.test(l));
const open=async(n,link)=>{const x=await q.user(n,{fresh:true});await x.step(n,async()=>{await x.goto(link);await x.waitForTimeout(2500);console.log(x.url().slice(8,60),await txt(x.locator('body')));await x.s('i-'+n)});return x}
const fill=async(x,pw)=>{await x.getByLabel(/^Password/).first().fill(pw);const c=x.getByLabel(/^Confirm/);if(await c.count())await c.first().fill(pw);const cb=x.getByRole('checkbox');if(await cb.count())await cb.first().check();await x.getByRole('button').filter({hasText:/Accept|Create|Register|Sign up|Join/}).last().click();await x.waitForTimeout(3500);console.log('   submitted:',x.url().slice(8,80),await txt(x.locator('body')))}
let x=await open('accept',L['ivan@acme.test']);await fill(x,'Purple-Kite-44!');await x.s('i-accepted')
x=await open('used-again',L['ivan@acme.test']);if(await x.getByLabel(/^Password/).count())await fill(x,'Purple-Kite-45!')
x=await open('tampered',L['ivan@acme.test'].replace('ivan','mallory'))
if(await x.getByLabel(/^Password/).count()){await fill(x,'Purple-Kite-46!');await x.s('i-tampered2')}
console.log(sql("select invited_email,status from invites order by 1").replace(/\n/g,' '))
await a.keep();await q.end()
