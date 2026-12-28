import * as q from './qa.mjs'
import { readFileSync } from 'node:fs'
import { execSync } from 'node:child_process'
const L=JSON.parse(readFileSync('qa/inv.json','utf8'));const sql=s=>execSync(`psql -h 127.0.0.1 -p 5544 -U maintainerd qa -Atc "${s}"`).toString().trim()
const a=await q.user('admin');const m=a.locator('main').last();const D=()=>a.locator('[role=dialog],[role=alertdialog]').last();const txt=async(l,n=420)=>'> '+(await l.innerText()).replace(/\s*\n+\s*/g,' / ').slice(0,n)
await a.step('409 look',async()=>{await a.goto(q.CON+'/invites/create');await a.waitForTimeout(2000);await m.getByRole('textbox',{name:/Email/}).fill('ivan@acme.test');await m.getByRole('button',{name:/Send Invite/}).click();await a.waitForTimeout(1200);await a.s('inv409');console.log(await txt(m,300))})
const act=async(email,item)=>{await a.goto(q.CON+'/invites');await a.waitForTimeout(2000);await m.getByRole('row',{name:new RegExp(email)}).getByRole('button',{name:/Open menu/}).click();await a.waitForTimeout(300);await a.getByRole('menuitem',{name:item}).click();await a.waitForTimeout(700);if(await D().count()){console.log(await txt(D()));await D().getByRole('button').filter({hasNotText:/Cancel|Close/}).last().click()}await a.waitForTimeout(800);await q.stepUp(a,q.sec());await a.waitForTimeout(1200);await q.toast(a)}
await a.step('revoke irma',()=>act('irma',/Revoke/));let t=Date.now();await a.step('resend igor',()=>act('igor',/Resend/));const igor2=(await q.otpFrom('igor@acme.test',t)).links.find(l=>/invite/.test(l));console.log('new link differs',igor2!==L['igor@acme.test'])
sql("update invites set expires_at=now()-interval '1 hour' where invited_email='iris@acme.test'")
const open=async(n,link)=>{const x=await q.user(n,{fresh:true});await x.step(n,async()=>{await x.goto(link);await x.waitForTimeout(2500);console.log(x.url().slice(8,60),await txt(x.locator('body')));await x.s('i-'+n)});return x}
const fill=async(x,pw)=>{await x.getByLabel(/^Password/).first().fill(pw);const c=x.getByLabel(/^Confirm/);if(await c.count())await c.first().fill(pw);await x.getByRole('button').filter({hasText:/Accept|Create|Register|Sign up|Join/}).last().click();await x.waitForTimeout(3500);console.log('   submitted:',x.url().slice(8,80),await txt(x.locator('body')))}
let x=await open('revoked',L['irma@acme.test']);if(await x.getByLabel(/^Password/).count()){await fill(x,'Purple-Kite-41!');await x.s('i-revoked2')}
x=await open('expired',L['iris@acme.test']);if(await x.getByLabel(/^Password/).count())await fill(x,'Purple-Kite-42!')
x=await open('old-after-resend',L['igor@acme.test']);if(await x.getByLabel(/^Password/).count())await fill(x,'Purple-Kite-43!')
x=await open('accept',L['ivan@acme.test']);await fill(x,'Purple-Kite-44!');await x.s('i-accepted')
x=await open('used-again',L['ivan@acme.test']);if(await x.getByLabel(/^Password/).count())await fill(x,'Purple-Kite-45!')
x=await open('tampered',L['ivan@acme.test'].replace('ivan','mallory'))
console.log(sql("select invited_email,status from invites order by 1").replace(/\n/g,' '))
await a.keep();await q.end()
