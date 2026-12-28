import { user, CON, end, M, D, su, toast, menu, row, act, T } from './qa.mjs'
import { writeFileSync } from 'node:fs'
const p=await user('admin'); const W=ms=>p.waitForTimeout(ms)
await p.step('m2m scopes',async()=>{await p.goto(CON+'/clients/create');await p.box(/^Name/).fill('nightly-job');await p.box(/^Display Name/).fill('Nightly job');await p.pick(p.getByRole('combobox',{name:/Client Type/}),'Machine to Machine');await p.btn(/Browse/).click();await W(700);console.log((await p.locator('[data-radix-popper-content-wrapper]').innerText()).replace(/\n+/g,' / ').slice(0,500));await p.s('scopes');await p.keyboard.press('Escape');await p.box(/Allowed Scopes/).fill('notes:read');await p.btn('Create Client').click();await su(p);await W(1200);await toast(p);await M(p,'m2m made',500)})
await p.step('spa details',async()=>{await p.goto(CON+'/clients');p.once('dialog',()=>{});await row(p,'Pinelog').getByText('Pinelog').first().click();await W(1200);await M(p,'pinelog',900);await p.s('spa-details',{full:true});for(const t of await p.getByRole('tab').allInnerTexts()){await p.getByRole('tab',{name:t.trim(),exact:true}).click();await W(600);await M(p,'tab '+t,900)}
 const id=(await p.locator('main').last().innerText()).match(/CLIENT ID\s*\n+\s*(\S+)/i);console.log('client id',id?.[1]);if(id)writeFileSync('app/client.txt',id[1])})
await p.keep(); await end()
