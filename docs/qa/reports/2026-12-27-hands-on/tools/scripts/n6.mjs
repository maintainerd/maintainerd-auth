import * as q from './qa.mjs'
import { readFileSync } from 'node:fs'
const G='https://globex.console.auth.maintainerd.local';const osec=readFileSync('qa/olga.secret','utf8')
const o=await q.user('olga');const m=o.locator('main').last();const D=()=>o.locator('[role=dialog],[role=alertdialog]').last();const txt=async(l,n=600)=>'> '+(await l.innerText()).replace(/\s*\n+\s*/g,' / ').slice(0,n)
const add=async(ip,type)=>{await o.goto(G+'/security?tab=ip-restrictions');await o.waitForTimeout(2200);await m.getByRole('button',{name:/Add IP Rule/}).first().click();await o.waitForTimeout(800);await D().getByRole('textbox').first().fill(ip);if(type)await o.pick(D().getByRole('combobox').first(),type);await D().getByRole('textbox').nth(1).fill('test '+ip);await D().getByRole('button',{name:'Add Rule'}).click();await o.waitForTimeout(1200);await q.stepUp(o,osec);await o.waitForTimeout(1000);await q.toast(o);if(await D().count())console.log('  dialog:',await txt(D(),500))}
await o.step('deny myself',()=>add('127.0.0.1',/Deny/))
await o.step('allow only others',()=>add('203.0.113.7'))
await o.step('after',async()=>{await o.goto(G+'/users');await o.waitForTimeout(3500);console.log(o.url().slice(0,80),await txt(o.locator('body'),400));await o.s('ipafter')})
await o.keep();const p=await q.user('olgax',{fresh:true});await p.step('sign in',async()=>{await q.signin(p,'olga@globex.test','Snow-Peak-77!x',G);await p.waitForTimeout(1500);console.log(p.url().slice(0,80),await txt(p.locator('body'),400));await p.s('ipin')})
await q.end()
