import * as q from './qa.mjs'
import {execSync} from 'node:child_process'
const sql=s=>execSync(`psql -h 127.0.0.1 -p 5544 -U maintainerd qa -At`,{input:s}).toString().trim()
const a=await q.user('admin');const W=ms=>a.waitForTimeout(ms);const f=a.locator('form')
const uid=sql("select user_uuid from users where username='omar'")
const try1=async(l,m)=>{sql(`update users set metadata='${JSON.stringify(m)}' where username='omar'`);await a.goto(q.CON+'/users/'+uid+'/edit');await W(1500);const e=a.getByLabel(/^Phone/).first();const cur=await a.getByLabel(/^Email/).first().inputValue();await a.getByLabel(/^Email/).first().fill(cur==='omar@acme.test'?'omar2@acme.test':'omar@acme.test');await f.getByRole('button',{name:/Update/}).click();await q.stepUp(a,q.sec(),false).catch(()=>{});await W(1300);console.log(l.padEnd(10),a.url().includes('/edit')?'REFUSED '+[...new Set(await a.locator('form .text-destructive,form [role=alert]').allInnerTexts())].filter(x=>x.length>2).join(' ; ').slice(0,200):'saved','| before',JSON.stringify(m),'| after',sql("select metadata from users where username='omar'"))}
await a.step('data set through the API, then another field is edited',async()=>{await try1('types',{level:5,vip:true,address:{locality:'Cebu',country:'PH'},tags:['a','b'],nothing:null});await try1('names',{employee_id:'E-1',costCenter:'77'})})
await q.end()
