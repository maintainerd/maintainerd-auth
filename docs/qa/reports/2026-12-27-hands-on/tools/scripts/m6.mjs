import * as q from './qa.mjs'
import { readFileSync } from 'node:fs'
const G='https://globex.console.auth.maintainerd.local';const sec=readFileSync('qa/spyu.secret','utf8')
const x=await q.user('spyu');const m=x.locator('main').last();const dlg=()=>x.locator('[role=dialog],[role=alertdialog]').last()
const txt=async l=>(await l.innerText()).replace(/\s*\n+\s*/g,' / ').slice(0,700)
const open=async(who,item)=>{await m.getByText('@'+who,{exact:true}).locator('xpath=ancestor::*[.//button][1]').getByRole('button',{name:/Open menu/}).click();await x.waitForTimeout(300);await x.getByRole('menuitem',{name:item}).click();await x.waitForTimeout(700)}
await x.goto(G+'/settings');await x.waitForTimeout(3000)
if(0)await x.step('remove dialog',async()=>{await open('olga','Remove Member');console.log(await txt(dlg()));await x.s('remove');await dlg().getByRole('button',{name:/Cancel/}).click()})
await x.step('transfer',async()=>{await open('spy.user','Transfer Ownership');await dlg().getByText('olga@globex.test').click();await x.waitForTimeout(300);console.log(await txt(dlg()));await x.s('transfer');await dlg().getByRole('button',{name:/Transfer/}).last().click();await x.waitForTimeout(1200);console.log('stepup',await q.stepUp(x,sec));await x.waitForTimeout(1000);await q.toast(x);await x.waitForTimeout(800);await x.s('after',{full:true});console.log('page:',await txt(m));console.log('menu:',await txt(x.locator('nav,aside').first()))})
await x.keep();await q.end()
