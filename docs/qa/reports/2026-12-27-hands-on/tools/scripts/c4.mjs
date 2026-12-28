import { user, CON, end, show } from './qa.mjs'
import { execSync } from 'node:child_process'
const sql=q=>execSync(`psql -h 127.0.0.1 -p 5544 -U maintainerd qa -Atc "${q}"`).toString().trim()
const prof=async(p)=>{await p.waitForURL(/register\/profile/);await p.box(/First Name/).fill('Alex');await p.box(/Last Name/).fill('Rivera');await p.pick(p.getByRole('combobox',{name:/Gender/}),'Male');await p.getByRole('button',{name:/Create Profile/}).click();await p.waitForTimeout(7000)}
let p=await user('fresh1',{fresh:true})
sql('delete from profiles')
await p.goto(CON+'/users'); await p.box(/Email/).fill('alex@acme.test');await p.getByLabel(/^Password/).first().fill('Passw0rd!Acme');await p.getByRole('button',{name:'Sign in'}).click()
await prof(p); await show(p,'same tab',150)
sql('delete from profiles'); await p.context().clearCookies({domain:'console.auth.maintainerd.local'})
const q=await p.context().newPage(); q.setDefaultTimeout(15000); q.pick=async(c,o)=>{await c.click();await q.getByRole('option',{name:o,exact:true}).click()}; q.box=(t,o={})=>q.getByRole('textbox',{name:t,...o})
await q.goto(CON+'/roles'); await prof(q).catch(e=>console.log(e.message.slice(0,200))); await show(q,'new tab',200)
await p.keep(); await end()
