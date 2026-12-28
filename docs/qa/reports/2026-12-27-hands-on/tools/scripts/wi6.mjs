import * as q from './qa.mjs'
import {execSync} from 'node:child_process'
const a=await q.user('admin');const W=ms=>a.waitForTimeout(ms);const m=a.locator('main').last();const F=q.CON+'/workload-identity/01a2b9c5-6d1c-7e43-974a-15de581710f9',C=q.CON+'/clients/01a2b7d6-da39-7be1-b1da-11efe8af5543'
const x=l=>console.log('  ',l,execSync(`bash -c 'source ./wfn.sh; x try "$(mint "{\\"claims\\":{\\"sub\\":\\"repo:acme/app:main\\",\\"aud\\":\\"$A\\"}}")" -d audience=$A'`).toString().trim().slice(35,190))
const dlg=async n=>{await W(500);const d=a.getByRole('dialog').or(a.getByRole('alertdialog'));if(await d.count()){await q.D(a,'dlg',330);const t=d.last().getByRole('textbox');if(await t.count())await t.first().fill(((await d.last().innerText()).match(/Type\s+([\s\S]*?)\s+to confirm/)||[])[1]||'');await d.last().getByRole('button',{name:n}).last().click()}await q.su(a);await W(900);await q.toast(a)}
await a.step('unlink API used by the federation',async()=>{await a.goto(C+'?tab=apis');await W(1500);await m.getByRole('button',{name:/Open menu/}).first().click();console.log((await a.getByRole('menuitem').allInnerTexts()).join('|'));await a.getByRole('menuitem',{name:/Remove/}).last().click();await dlg(/Delete|Remove/);x('api unlinked');await a.s('cl-unlink')})
await q.end()
