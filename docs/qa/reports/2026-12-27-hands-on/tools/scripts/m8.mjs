import * as q from './qa.mjs'
import { readFileSync } from 'node:fs'
const G='https://globex.console.auth.maintainerd.local',GI='https://globex.identity.auth.maintainerd.local';const osec=readFileSync('qa/olga.secret','utf8')
const o=await q.user('olga'),s=await q.user('spyu'),a=await q.user('admin');
const txt=async l=>(await l.innerText()).replace(/\s*\n+\s*/g,' / ').slice(0,420);const D=p=>p.locator('[role=dialog],[role=alertdialog]').last()
await s.goto(G+'/dashboard');await s.waitForTimeout(1500)
await o.step('remove sam',async()=>{const m=o.locator('main').last();await o.goto(G+'/settings');await o.waitForTimeout(2500);await m.getByText('@spy.user',{exact:true}).locator('xpath=ancestor::*[.//button][1]').getByRole('button',{name:/Open menu/}).click();await o.getByRole('menuitem',{name:'Remove Member'}).click();await o.waitForTimeout(500);await D(o).getByRole('textbox').fill('spy.user');await D(o).getByRole('button',{name:'Delete'}).click();await o.waitForTimeout(800);console.log('stepup',await q.stepUp(o,osec));await o.waitForTimeout(1000);await q.toast(o);console.log((await txt(m)).slice(-200))})
await s.step('sam afterwards',async()=>{await s.reload();await s.waitForTimeout(3000);console.log(s.url().slice(0,80),await txt(s.locator('body')));await s.s('sam');await q.signin(s,'spy.user','Olive-Tree-88!z',G);console.log('sign in:',await txt(s.locator('body')));await s.s('samin')})
await o.step('users page shows sam',async()=>{await o.goto(G+'/users');await o.waitForTimeout(2000);console.log(await txt(o.locator('main').last()))})
await a.step('suspend globex',async()=>{const m=a.locator('main').last();await a.goto(q.CON+'/tenants');await a.waitForTimeout(2500);console.log(await txt(m));await m.getByText('Globex Corp').first().click();await a.waitForTimeout(2000);console.log(a.url(),await txt(m));await a.s('tenant',{full:true});const b=a.getByRole('button',{name:/Open actions|Actions/});console.log(await b.count());if(await b.count()){await b.first().click();await a.waitForTimeout(400);console.log(await txt(a.getByRole('menu')));await a.s('tmenu')}})
await o.keep();await s.keep();await a.keep();await q.end()
