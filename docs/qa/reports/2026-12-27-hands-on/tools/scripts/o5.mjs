import { user, CON, IDN, APP, end, M, D, show, toast, signin, code, otpFrom, stepUp, su, row } from './qa.mjs'
import { readFileSync } from 'node:fs'
const W=(p,ms)=>p.waitForTimeout(ms); const PW='Quiet-River-31!'
const [secret,...backup]=readFileSync('qa/ivy.txt','utf8').split('\n')
const sms=async(t0)=>{for(let i=0;i<40;i++){const l=readFileSync('server.log','utf8').split('\n').filter(x=>/otp|OTP/.test(x)&&/\b\d{6}\b/.test(x)).at(-1);if(l&&Date.parse(JSON.parse(l).time)>=t0)return (l.match(/"(?:otp|code)":"(\d{6})"/i)||l.match(/\b(\d{6})\b(?!.*\b\d{6}\b)/))[1];await new Promise(r=>setTimeout(r,250))}throw new Error('no sms')}
const a=await user('admin')
await a.step('magic link + sms on for pinelog',async()=>{await a.goto(CON+'/clients');await row(a,'Pinelog').getByText('Pinelog').first().click();await W(a,900);await a.btn('Edit').first().click();await W(a,1200);await a.getByRole('switch',{name:/magic-link/i}).click();await a.getByRole('button',{name:/Update|Save/}).click();await su(a);await W(a,1200);await toast(a)})
await a.keep()
const p=await user('ivy4')
const mm=async(l,k=500)=>console.log(`  [${l}] ${p.url().slice(IDN.length)} :: ${(await p.locator('main').last().innerText()).replace(/\s*\n+\s*/g,' / ').slice(0,k)}`)
await p.step('sms enrol',async()=>{await p.goto(IDN+'/account/mfa/sms');await W(p,1000);await mm('sms');await p.s('sms-setup');const i=p.locator('input[type=tel]').first();if(await i.count()){await i.fill('5550002222')}const t0=Date.now()-500;await p.getByRole('main').getByRole('button',{name:/Send|Verify|Set up|Continue/}).first().click();if(await stepUp(p,secret))console.log('su');await W(p,900);await toast(p);await mm('sent');const c=await sms(t0);await p.getByRole('main').getByRole('textbox').last().fill(c);await p.getByRole('main').getByRole('button',{name:/Verify|Confirm|Enable/}).first().click();await W(p,1500);await toast(p);await mm('enrolled')})
const m=await user('magic',{fresh:true})
await m.step('magic link',async()=>{await m.goto(APP);await m.btn('Sign in').click();await m.waitForURL(/identity/);await W(m,900);await show(m,'login',400);await m.s('magic-login');const t0=Date.now();await m.box(/Email/).fill('noah.new@acme.test');await m.getByRole('button',{name:/link/i}).click();await W(m,1200);await show(m,'sent',400);const x=await otpFrom('noah.new@acme.test',t0);const l=x.links.find(y=>/magic/.test(y));console.log(x.subject,l?.slice(0,90));await m.goto(l);await W(m,3000);await show(m,'clicked',250);await m.goto(l);await W(m,1500);await show(m,'link again',300)})
await end()
