import { user, CON, end, expect, show } from './qa.mjs'
const p=await user('admin')
await p.goto(CON+'/dashboard'); await p.waitForTimeout(2500); await show(p,'resume')
const go=()=>p.getByRole('button',{name:/Create Profile/})
await p.step('profile empty',async()=>{await go().click();await show(p,'empty')})
await p.step('profile',async()=>{await p.box(/First Name/).fill('Alex');await p.box(/Last Name/).fill('Rivera');await p.pick(p.getByRole('combobox',{name:/Gender/}),'Prefer not to say');await go().click();await p.waitForURL(/console.*dashboard/,{timeout:15000});await p.waitForTimeout(2500);await show(p,'dash',1500);await p.s('dash',{full:true})})
await p.keep(); await end()
