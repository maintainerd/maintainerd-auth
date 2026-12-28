import * as q from './qa.mjs'
import { readFileSync } from 'node:fs'
const G='https://globex.console.auth.maintainerd.local';const sec=readFileSync('qa/olga.secret','utf8')
const x=await q.user('olga');const m=x.locator('main').last();const dlg=()=>x.locator('[role=dialog],[role=alertdialog]').last()
const txt=async l=>(await l.innerText()).replace(/\s*\n+\s*/g,' / ').slice(0,600)
const members=async()=>console.log('  members:',(await txt(m)).match(/Invite \/ Add Member \/ (.*?) \/ Rows/)?.[1]||await txt(m))
const open=async(who,item)=>{await m.getByText('@'+who,{exact:true}).locator('xpath=ancestor::*[.//button][1]').getByRole('button',{name:/Open menu/}).click();await x.waitForTimeout(300);await x.getByRole('menuitem',{name:item}).click();await x.waitForTimeout(700)}
await x.goto(G+'/settings');await x.waitForTimeout(2500)
await x.step('role to admin',async()=>{await open('spy.user','Update Role');console.log(await txt(dlg()));await x.s('role');await x.pick(dlg().getByRole('combobox'),'Admin');const b=dlg().getByRole('button',{name:/Update|Save|Change/}).last();await b.click();console.log('stepup',await q.stepUp(x,sec));await x.waitForTimeout(1200);await q.toast(x);await members()})
await x.step('transfer',async()=>{await open('olga','Transfer Ownership');console.log(await txt(dlg()));await x.s('transfer');const cb=dlg().getByRole('combobox');if(await cb.count()){await cb.click();await x.waitForTimeout(300);console.log('options',await x.getByRole('option').allInnerTexts());await x.getByRole('option').first().click()}else{await dlg().getByRole('checkbox').or(dlg().getByRole('radio')).first().click()}await x.waitForTimeout(300);await dlg().getByRole('button',{name:/Transfer/}).last().click();await x.waitForTimeout(800);console.log(await txt(dlg()));await x.s('transfer2');console.log('stepup',await q.stepUp(x,sec));await x.waitForTimeout(1500);await q.toast(x);await members();await x.s('after-transfer',{full:true})})
await x.step('what olga can still do',async()=>{await x.reload();await x.waitForTimeout(2500);await members();console.log('menus',await m.getByRole('button',{name:/Open menu/}).count());console.log((await x.locator('nav,aside').first().innerText()).replace(/\s*\n+\s*/g,' / ').slice(0,400))})
await x.keep();await q.end()
