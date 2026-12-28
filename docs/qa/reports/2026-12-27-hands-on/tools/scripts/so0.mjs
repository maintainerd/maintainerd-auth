import * as q from './qa.mjs'
import {readFileSync} from 'node:fs'
const v=await q.user('visitor0');let r=readFileSync(process.env.MF,'utf8');try{r=JSON.parse(r).raw}catch{}
r=r.replace(/=\r?\n/g,'').replace(/=3D/g,'=').replace(/&amp;/g,'&');const l=[...r.matchAll(/https:\/\/[^\s"<>]+/g)].map(x=>x[0]).find(x=>/cancel|delet/.test(x));console.log(!!l)
const txt=async(l,n=400)=>'> '+(await l.innerText()).replace(/\s*\n+\s*/g,' / ').slice(0,n)
await v.step('cancel by the mailed link',async()=>{await v.goto(l);await v.waitForTimeout(2500);console.log(await txt(v.locator('body')));const b=v.getByRole('button',{name:/Keep|Cancel/}).first();if(await b.count()){await b.click();await v.waitForTimeout(2500);console.log(await txt(v.locator('body')))}})
await q.end()
