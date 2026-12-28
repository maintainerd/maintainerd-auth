import * as q from './qa.mjs'
import { readFileSync } from 'node:fs'
const G='https://globex.console.auth.maintainerd.local';const sec=readFileSync('qa/olga.secret','utf8')
const o=await q.user('olga');const m=o.locator('main').last();const D=()=>o.locator('[role=dialog],[role=alertdialog]').last()
const txt=async(l,n=400)=>'> '+(await l.innerText()).replace(/\s*\n+\s*/g,' / ').slice(0,n)
await o.step('activate',async()=>{await o.goto(G+'/users');await o.waitForTimeout(2000);console.log(await txt(m));await o.s('gusers');await m.getByRole('row',{name:/spy.user|Sam/}).getByRole('button',{name:/Open menu/}).click();await o.waitForTimeout(300);console.log(await txt(o.getByRole('menu')));await o.getByRole('menuitem',{name:/Activate/}).click();await o.waitForTimeout(600);if(await D().count()){console.log(await txt(D()));await D().getByRole('button',{name:/Activate/}).click()}await o.waitForTimeout(700);console.log(await q.stepUp(o,sec));await o.waitForTimeout(800);await q.toast(o)})
await o.step('add as admin',async()=>{await o.goto(G+'/settings');await o.waitForTimeout(2500);await m.getByRole('button',{name:'Add Member'}).click();await o.waitForTimeout(900);await o.pick(D().getByRole('combobox'),'Admin');await D().getByText('spy@globex.test').click();await D().getByRole('button',{name:'Add Member'}).click();await o.waitForTimeout(1200);console.log(await q.stepUp(o,sec));await o.waitForTimeout(500);await q.toast(o);console.log((await txt(m,900)).slice(-420))})
await o.keep();await q.end()
