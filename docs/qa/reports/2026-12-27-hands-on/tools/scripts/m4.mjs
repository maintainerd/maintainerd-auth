import * as q from './qa.mjs'
const G='https://globex.console.auth.maintainerd.local'
const x=await q.user('spyu');const m=x.locator('main').last();const dlg=()=>x.locator('[role=dialog],[role=alertdialog]').last()
const txt=async l=>(await l.innerText()).replace(/\s*\n+\s*/g,' / ').slice(0,600)
await x.step('verify',async()=>{const t=Date.now()-600000;const o=await q.otpFrom('spy@globex.test',t);console.log('mail:',o.subject,o.code);await x.goto(G);await x.waitForTimeout(3500);if(/login/.test(x.url())||await x.getByLabel(/^Password/).count()){await q.signin(x,'spy.user','Snow-Peak-77!q',G)}
 const t2=Date.now();const f=x.getByLabel(/Verification code/);if(await f.count()){let c=(await q.otpFrom('spy@globex.test',t).catch(()=>({}))).code;await f.fill('000000');await x.btn('Verify email').click();await x.waitForTimeout(900);console.log('wrong:',await txt(m));await f.fill(c);await x.btn('Verify email').click();await x.waitForTimeout(2500);console.log('right:',x.url().slice(0,80),await txt(x.locator('body')))}await x.s('spyv')})
await x.step('sign in',async()=>{const b=x.getByRole('button',{name:'Sign in'});if(await b.count()&&!/identity/.test(x.url()))await b.click();await x.waitForTimeout(1500);if(await x.getByLabel(/^Password/).count()){await x.getByRole('textbox',{name:/Email/}).fill('spy.user');await x.getByLabel(/^Password/).first().fill('Snow-Peak-77!q');await x.getByRole('button',{name:'Sign in'}).click();await x.waitForTimeout(3500)}console.log(x.url().slice(0,90),await txt(x.locator('body')));await x.s('spyin')})
await x.keep();await q.end()
