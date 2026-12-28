import * as q from './qa.mjs'
import {execSync} from 'node:child_process'
const a=await q.user('admin');const W=ms=>a.waitForTimeout(ms);const act=()=>a.evaluate(()=>document.activeElement.innerText.trim().slice(0,30))
for(const gap of [0,60,250]){await a.goto(q.CON+'/users');await W(1500);const b=a.getByRole('row').nth(1).getByRole('button',{name:/menu/i});await b.focus();await a.keyboard.press('Enter');await W(gap+300);const s=[await act()];for(let i=0;i<6;i++){await a.keyboard.press('ArrowDown');await W(gap);s.push(await act())}console.log(gap,s.join(' > '));await a.keyboard.press('Escape');await W(200)}
await q.end()
