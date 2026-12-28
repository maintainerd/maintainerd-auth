import * as q from './qa.mjs'
const x=await q.user('ivan',{fresh:true});const txt=async(l,n=600)=>'> '+(await l.innerText()).replace(/\s*\n+\s*/g,' / ').slice(0,n);const D=()=>x.locator('[role=dialog],[role=alertdialog]').last();const B=()=>x.locator('body')
const login=async()=>{await x.goto(q.IDN+'/login');await x.waitForTimeout(1500);await x.getByRole('textbox',{name:/Email/}).fill('ivan@acme.test');await x.getByLabel(/^Password/).first().fill('Purple-Kite-44!');const t=Date.now();await x.btn('Sign in').click();await x.waitForTimeout(2500);const s=x.btn(/Send code to my email/);if(await s.count()){await s.click();await x.waitForTimeout(1500);const o=await q.otpFrom('ivan@acme.test',t);await x.getByRole('textbox').last().fill(o.code);await x.waitForTimeout(400);const v=x.btn(/^Verify/);if(await v.count()&&await v.isEnabled())await v.click();await x.waitForTimeout(3000)}console.log(x.url().slice(8,80),await txt(B(),350))}
await x.step('sign in',login)
if(/register\/profile/.test(x.url()))await x.step('profile',async()=>{await x.box(/First Name/).fill('Ivan');await x.box(/Last Name/).fill('Ito');await x.btn('Create Profile').click();await x.waitForTimeout(3000);console.log(x.url())})
let t=Date.now()
await x.step('delete page',async()=>{await x.goto(q.IDN+'/account/data');await x.waitForTimeout(1500);console.log(await txt(x.locator('main'),700));await x.goto(q.IDN+'/account/delete');await x.waitForTimeout(1500);console.log(await txt(x.locator('main'),900));await x.s('del',{full:true})})
await x.keep();await q.end()
