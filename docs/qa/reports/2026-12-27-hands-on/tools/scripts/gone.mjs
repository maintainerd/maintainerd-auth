// A record page or edit form when the record is unknown (404), the server is down (503), the right is missing (403), or the line is cut.
import * as q from './qa.mjs'
import { readFileSync } from 'node:fs'
const p=await q.user('admin'); const N='00000000-0000-4000-8000-00000000dead'
const B=['apis','clients','policies','roles','services','users','webhooks','tenants','providers/identity','registration-flows','workload-identity','branding/templates','branding/email-templates','branding/sms-templates']
const R=[...B.flatMap(b=>[b+'/'+N,b+'/'+N+'/edit']),'event-routes/'+N+'/edit','logs/'+N,'audit-log/'+N,'invites/'+N].filter(r=>!process.env.ONLY||r.includes(process.env.ONLY))
let mode='404'
await p.route(u=>u.href.includes(N)&&u.pathname.includes('/api/'),r=>mode==='404'?r.continue():mode==='cut'?r.abort():r.fulfill({status:+mode,contentType:'application/json',body:JSON.stringify({success:false,error:mode==='503'?'Service unavailable':'Forbidden'})}))
for(const m of (process.env.M||'404,503,403,cut').split(',')){mode=m;for(const r of R){await p.goto(q.CON+'/'+r);await p.waitForTimeout(m==='503'||m==='cut'?2600:1100)
 const o=await p.evaluate(()=>({t:document.querySelector('main')?.innerText.replace(/\s+/g,' ').slice(0,230),toast:[...document.querySelectorAll('.Toastify__toast,[data-sonner-toast]')].map(e=>e.innerText.trim().replace(/\s+/g,' ')),h1:document.querySelectorAll('h1').length,sk:document.querySelectorAll('main [data-slot=skeleton]').length}))
 console.log(`${m} ${r.replace(N,'ID')} h1=${o.h1}${o.sk?' SKELETON '+o.sk:''} toast=${JSON.stringify(o.toast)}\n   ${o.t}`)}}
await p.keep();await q.end()
