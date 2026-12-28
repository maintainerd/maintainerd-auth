import * as q from './qa.mjs'
let bodies=[];const ID='https://identity.auth.maintainerd.local',L=ID+'/register?client_id=kPy0IddJXVEF&registration_flow='
const p=await q.user('omar',{fresh:true});const W=ms=>p.waitForTimeout(ms);const errs=async()=>console.log('   errs:',(await p.locator('[role=alert],.text-destructive').allInnerTexts()).filter(x=>x.trim()!=='*').join(' | ').slice(0,400))
p.on('request',r=>{if(/\/register/.test(r.url())&&r.method()==='POST')console.log('POST',r.url().slice(-120),r.postData().replace(/"password":"[^"]*"/,''))});const B=()=>p.getByRole('button',{name:/Create account|Verify|Continue/}).last();let t

await p.step('register',async()=>{await p.goto(L+'beta-testers');await W(1500);await p.getByLabel(/Full name/i).fill('Omar');await p.getByLabel(/Email/i).first().fill('omar@acme.test');await p.getByLabel(/^Password/).first().fill('Early-Bird-55!');await p.getByLabel(/^Confirm/).first().fill('Early-Bird-55!');await p.getByLabel(/Phone/i).first().fill('+639175550199');await p.getByRole('checkbox').first().click();await p.s('reg4');t=Date.now();await B().dblclick();await W(4000);await errs();console.log(p.url().slice(8,170),(await q.T(p,500)).slice(45));await p.s('reg5')})

await p.keep();await q.end()
