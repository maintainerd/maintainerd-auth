import * as q from './qa.mjs'
import { readFileSync } from 'node:fs'
const G='https://globex.console.auth.maintainerd.local';const sec=readFileSync('qa/olga.secret','utf8')
const x=await q.user('olga');const m=x.locator('main').last();const dlg=()=>x.locator('[role=dialog],[role=alertdialog]').last()
const txt=async l=>(await l.innerText()).replace(/\s*\n+\s*/g,' / ').slice(0,700)
await x.goto(G+'/settings');await x.waitForTimeout(2500)
await x.step('add member dialog',async()=>{await m.getByRole('button',{name:'Add Member'}).click();await x.waitForTimeout(1200);console.log(await txt(dlg()));await x.s('add');const s=dlg().getByRole('textbox').first();await s.fill('alex');await x.waitForTimeout(1200);console.log('search alex ->',await txt(dlg()));await s.fill('spy');await x.waitForTimeout(1200);await dlg().getByRole('checkbox').first().check();await x.s('add2');const b=dlg().getByRole('button',{name:'Add Member'});await q.show(x,'x',10);await b.dblclick();await x.waitForTimeout(800);console.log('stepup',await q.stepUp(x,sec));await x.waitForTimeout(1200);await q.toast(x);console.log(await txt(m))})
await x.step('menu of the new member',async()=>{await m.getByRole('button',{name:/Open menu/}).last().click();await x.waitForTimeout(400);console.log(await txt(x.getByRole('menu')));await x.s('menu');await x.keyboard.press('Escape');await m.getByRole('button',{name:/Open menu/}).first().click();await x.waitForTimeout(400);console.log('first:',await txt(x.getByRole('menu')));await x.keyboard.press('Escape')})
await x.step('add again',async()=>{await m.getByRole('button',{name:'Add Member'}).click();await x.waitForTimeout(1000);console.log(await txt(dlg()));await x.keyboard.press('Escape')})
await x.keep();await q.end()
