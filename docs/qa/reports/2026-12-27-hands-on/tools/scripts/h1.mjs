import { user, CON, IDN, end, M, D, su, toast, row, signin, act, show, mail, mails } from './qa.mjs'
const a=await user('admin'); 
await a.goto(CON+'/users/create'); for(const [f,v] of [[/^Username/,'noah'],[/^Email/,'noah@acme.test']]) await a.box(f).fill(v); await a.getByLabel(/^Password/).first().fill('Winter-Sun-42!'); await a.btn('Create User').click(); await su(a); await a.waitForTimeout(1000); await toast(a); await a.keep()
const p=await user('noah',{fresh:true}); const t=Date.now()
await p.step('login by username, unverified',async()=>{await signin(p,'noah','Winter-Sun-42!',CON);await show(p,'verify',400);await p.s('verify-ask');await p.box(/Email/).fill('noah@acme.test');await p.btn('Send code').click();await p.waitForTimeout(900);await show(p,'code step',400);await p.s('verify-code')})
const m=await mail('noah@acme.test',t); const msg=JSON.parse(m); console.log(Object.keys(msg),msg.subject,(msg.text||msg.body||m).slice(0,700)); const c=(m.match(/\b\d{6}\b/)||[])[0]; console.log('code',!!c)
await p.step('wrong code',async()=>{await p.getByLabel(/Verification code/).fill('000000');await p.btn('Verify email').click();await p.waitForTimeout(700);await show(p,'wrong',300);await p.s('verify-wrong')})
await p.step('right code',async()=>{await p.getByLabel(/Verification code/).fill(c);await p.btn('Verify email').click();await p.waitForTimeout(900);await show(p,'ok',300);await p.btn('Sign in').click();await p.waitForTimeout(800);await p.box(/Email/).fill('noah');await p.getByLabel(/^Password/).first().fill('Winter-Sun-42!');await p.btn('Sign in').click();await p.waitForTimeout(3500);await show(p,'signed in',300)})
await p.keep(); await end()
