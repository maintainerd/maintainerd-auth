import * as q from './qa.mjs'
import { readFileSync, existsSync } from 'node:fs'
const [n,u,p,con]=process.env.WHO.split('|')
const x=await q.user(n,{fresh:true});await q.signin(x,u,p,con||q.CON);await x.waitForTimeout(2500)
const f=`qa/${n==='admin'?'admin':n}.secret`
if(existsSync(f)&&!/dashboard/.test(x.url())){const b=x.getByRole('textbox').last();if(await b.count()){await b.fill(await q.code(readFileSync(f,'utf8')));await x.waitForTimeout(600);const v=x.getByRole('button',{name:/^Verify/});if(await v.isEnabled().catch(()=>false))await v.click().catch(()=>{});await x.waitForTimeout(3500)}}
console.log(n,x.url().slice(0,120));await x.s('signed-'+n);await x.keep();await q.end()
