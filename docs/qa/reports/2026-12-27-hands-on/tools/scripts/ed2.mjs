import * as q from './qa.mjs'
import {readFileSync} from 'node:fs'
const a=await q.user('admin');const W=ms=>a.waitForTimeout(ms);const L=JSON.parse(readFileSync('/tmp/edit.json','utf8'))
for(const u of L.filter(x=>/registration-flows|branding\/templates/.test(x))){await a.goto(q.CON+'/'+u);await W(1800);await q.M(a,u.slice(0,20),500);console.log(await a.locator('main').getByRole('button').evaluateAll(e=>e.map(x=>x.innerText+(x.disabled?' (off)':''))));await a.s('ed-'+u.slice(0,8).replace(/\W/g,''))}
await a.step('metadata',async()=>{await a.goto(q.CON+'/users/create');await W(1300);const f=a.locator('form');const add=a.getByRole('button',{name:/Add Field/});await add.click();await add.click();await W(400);await a.s('meta');console.log(await f.locator('input').evaluateAll(e=>e.map(x=>x.id+'|'+x.placeholder+'|'+x.getAttribute('aria-label'))));console.log((await f.innerText()).replace(/\s+/g,' ').slice(-400))})
await q.end()
