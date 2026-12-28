import * as q from './qa.mjs'
const p=await q.user('admin');await p.setViewportSize({width:320,height:568})
const f=async(b,u)=>{await b.goto(u);await b.waitForTimeout(1500);console.log(u.slice(-30),await b.evaluate(()=>[...document.querySelectorAll('body *')].filter(e=>e.getBoundingClientRect().right>innerWidth+1&&getComputedStyle(e).position!=='fixed').map(e=>e.tagName+'.'+String(e.className).slice(0,90)+' “'+(e.innerText||'').slice(0,25).replace(/\n/g,'/')+'” '+Math.round(e.getBoundingClientRect().right)).slice(0,9)))}
await f(p,q.CON+'/clients/create');await f(p,q.CON+'/events?tab=types');await f(p,q.CON+'/registration-flows/create')
const u=await q.user('wn');await u.setViewportSize({width:320,height:568});await q.signin(u,'nina@acme.test','Early-Bird-55!',q.IDN);await u.waitForTimeout(1500);await f(u,q.IDN+'/account/data');await q.end()
