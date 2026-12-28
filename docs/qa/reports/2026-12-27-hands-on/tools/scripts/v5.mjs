import * as q from './qa.mjs'
import { readFileSync } from 'node:fs'
const txt=async(l,n=420)=>'> '+(await l.innerText()).replace(/\s*\n+\s*/g,' / ').slice(0,n)
const x=await q.user('ivan',{fresh:true});let t0=Date.now()
await x.step('lockout',async()=>{await x.goto(q.IDN+'/login');await x.waitForTimeout(1500);for(let i=1;i<=4;i++){await x.getByRole('textbox',{name:/Email/}).fill('ivan@acme.test');await x.getByLabel(/^Password/).first().fill(i==4?'Purple-Kite-44!':'wrong-'+i);await x.btn('Sign in').click();await x.waitForTimeout(1500);console.log(i,(await txt(x.locator('body'))).slice(60,330))}await x.s('locked');})
await x.step('mail',async()=>{await x.waitForTimeout(800);const o=await q.otpFrom('ivan@acme.test',t0).catch(()=>null);console.log('mail:',o?.subject)})
const a=await q.user('admin');const m=a.locator('main').last();const D=()=>a.locator('[role=dialog],[role=alertdialog]').last()
await a.step('admin sees and unlocks',async()=>{await a.goto(q.CON+'/users');await a.waitForTimeout(2000);await m.getByRole('row',{name:/ivan/}).getByRole('link').first().click().catch(async()=>{await m.getByText('ivan@acme.test').click()});await a.waitForTimeout(2200);console.log(await txt(m,500));await a.s('lockeduser');await a.getByRole('button',{name:/Open actions/}).first().click();await a.waitForTimeout(300);console.log(await txt(a.getByRole('menu')));await a.getByRole('menuitem',{name:/Unlock/}).click();await a.waitForTimeout(700);if(await D().count()){console.log(await txt(D()));await D().getByRole('button').filter({hasNotText:/Cancel|Close/}).last().click()}await a.waitForTimeout(900);await q.stepUp(a,q.sec());await a.waitForTimeout(900);await q.toast(a)})
await x.step('in after unlock',async()=>{await x.getByRole('textbox',{name:/Email/}).fill('ivan@acme.test');await x.getByLabel(/^Password/).first().fill('Purple-Kite-44!');await x.btn('Sign in').click();await x.waitForTimeout(3500);console.log(x.url().slice(8,80),await txt(x.locator('body'),200))})
await a.step('expired in the list',async()=>{await a.goto(q.CON+'/invites');await a.waitForTimeout(2000);console.log(await txt(m,900))})
await x.keep();await a.keep();await q.end()
