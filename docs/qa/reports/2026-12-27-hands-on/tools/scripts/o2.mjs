import { user, CON, IDN, APP, end, M, D, show, toast, signin, code, otpFrom, mails } from './qa.mjs'
const W=(p,ms)=>p.waitForTimeout(ms)
const p=await user('reg',{fresh:true}); let t0=Date.now()
const go=()=>p.getByRole('button',{name:'Create account'})
const open=async()=>{await p.goto(APP);await p.btn('Sign in').click();await p.waitForURL(/identity/);await p.getByRole('link',{name:'Sign up'}).click();await W(p,700)}
const fill=async e=>{await p.box(/Email/).fill(e);await p.getByLabel(/^Password/).first().fill('Quiet-River-31!');await p.getByLabel(/^Confirm/).first().fill('Quiet-River-31!');await p.getByRole('checkbox').click();t0=Date.now();await go().click();await W(p,2000)}
await p.step('terms links',async()=>{await open();console.log(await p.getByRole('link',{name:/Terms|Privacy/}).evaluateAll(e=>e.map(x=>x.href+' '+x.target)));console.log(await p.getByRole('button',{name:/Terms|Privacy/}).count())})
await p.step('existing email',async()=>{await fill('noah.new@acme.test');await show(p,'dup',400);await p.s('dup2');const m=mails('noah.new@acme.test');console.log('mail to owner:',JSON.parse(m[0]).raw.match(/Subject: .*/)?.[0])})
await p.step('new account',async()=>{await open();await fill('ivy@acme.test');await show(p,'verify',300);const m=await otpFrom('ivy@acme.test',t0);await p.getByLabel(/Verification code/).fill(m.code);await p.btn('Verify email').click();await W(p,2500);await show(p,'next',300);await p.s('after-verify');
 if(/profile/.test(p.url())){await p.box(/First Name/).fill('Ivy');await p.box(/Last Name/).fill('Stone');await p.pick(p.getByRole('combobox',{name:/Gender/}),'Female');await p.btn(/Create Profile/).click();await W(p,3000)}await show(p,'after profile',300);await p.s('consent');await p.btn('Allow').click();await W(p,2000);await show(p,'app',100)})
await p.keep(); await end()
