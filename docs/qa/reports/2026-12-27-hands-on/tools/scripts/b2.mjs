import { user, CON, IDN, end, expect, show } from './qa.mjs'
const p=await user('x',{fresh:true})
await p.goto(CON); await p.btn('Sign in').click(); await p.waitForURL(/identity/)
await p.box(/Email/).fill('nobody@acme.test');await p.getByLabel(/^Password/).first().fill('x');await p.getByRole('button',{name:'Sign in'}).click();await p.waitForTimeout(900)
console.log(await p.getByRole('alert').last().evaluate(e=>{const c=getComputedStyle(e),r=getComputedStyle(document.documentElement);return JSON.stringify({cls:e.className,color:c.color,border:c.borderColor,bg:c.backgroundColor,d:c.getPropertyValue('--destructive'),dt:c.getPropertyValue('--destructive-text'),fe:c.getPropertyValue('--auth-form-error'),html:document.documentElement.outerHTML.slice(0,600)},null,1)}))
await end()
