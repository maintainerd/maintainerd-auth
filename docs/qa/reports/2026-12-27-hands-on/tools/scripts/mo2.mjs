import * as q from './qa.mjs'
import {readFileSync} from 'node:fs'
const a=await q.user('admin');const W=ms=>a.waitForTimeout(ms);const m=a.locator('main').last()
await a.step('list',async()=>{await a.goto(q.CON+'/monitoring');await W(2000);await a.s('mo2-list');await m.getByRole('textbox').first().fill('maya');await W(1500);await q.M(a,'maya',600);await a.s('mo2-maya');await a.getByRole('row').nth(1).click();await W(1500);await q.M(a,'detail',500);await a.s('mo2-detail')})
await a.step('audit',async()=>{await a.goto(q.CON+'/monitoring?tab=audit');await W(2000);await q.M(a,'audit',500);await a.getByRole('row').nth(1).click();await W(1500);await a.s('mo2-audit');await q.M(a,'one',900)})
await a.step('csv',async()=>{await a.goto(q.CON+'/monitoring');await W(1500);await m.getByRole('button',{name:/Export/}).click();const [d]=await Promise.all([a.waitForEvent('download'),a.getByRole('menuitem',{name:/CSV/}).click()]);await d.saveAs('dl.csv');console.log(readFileSync('dl.csv','utf8').split('\n').slice(0,3).map(x=>x.slice(-220)).join('\n'))})
await q.end()
