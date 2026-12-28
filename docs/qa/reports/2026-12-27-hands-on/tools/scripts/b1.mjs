import { user, CON, IDN, end, expect, show } from './qa.mjs'
const p=await user('admin',{fresh:true})
const email=()=>p.box(/Email|Username/).first(), pass=()=>p.getByLabel(/^Password/).first(), go=()=>p.getByRole('button',{name:/^(Sign in|Login|Log in|Continue)$/}).first()
await p.goto(CON); await p.btn('Sign in').click(); await p.waitForURL(/identity/); await p.waitForTimeout(900); await show(p,'login'); await p.s('login')
await p.step('empty',async()=>{await go().click();await p.s('empty');await show(p,'empty')})
await p.step('unknown user',async()=>{await email().fill('nobody@acme.test');await pass().fill('Whatever1!');await go().click();await p.waitForTimeout(900);await show(p,'unknown');await p.s('unknown')})
await p.step('wrong password',async()=>{await email().fill('alex@acme.test');await pass().fill('Whatever1!');await go().click();await p.waitForTimeout(900);await show(p,'wrong')})
await p.step('good',async()=>{await pass().fill('Passw0rd!Acme');await go().click();await p.waitForTimeout(3500);await show(p,'good');await p.s('after-login')})
await p.keep(); await end()
