// The second half of a record does not load (server fault, refusal, or just slow); the person saves. Nothing they did not see may change.
import * as q from './qa.mjs'
import { execSync } from 'node:child_process'
const sql=s=>execSync(`psql -h 127.0.0.1 -p 5544 -U maintainerd qa -Atc "${s}"`).toString().trim()
const C='01a2b7d5-40b7-78ba-9320-34b7ad2defb7',F='01a2b961-ec5b-77a8-9655-37c489bc8bcf'
const cfg=()=>sql(`select config from clients where client_uuid='${C}'`),roles=()=>sql(`select count(*) from registration_flows f join registration_flow_roles r using(registration_flow_id) where registration_flow_uuid='${F}'`)
const p=await q.user('admin');let mode='503';const N=[]
await p.route(u=>/\/clients\/[^/]+\/config$|registration_flows\/[^/]+\/roles/.test(u.pathname),async r=>{if(r.request().method()!=='GET')return r.continue();if(mode==='slow'){await new Promise(z=>setTimeout(z,6000));return r.continue().catch(()=>{})}r.fulfill({status:+mode,contentType:'application/json',body:'{"success":false,"error":"Service unavailable"}'})})
p.on('response',r=>{if(['PUT','PATCH','POST'].includes(r.request().method())&&/clients|registration/.test(r.url()))N.push(r.request().method()+' '+r.status()+' '+(r.request().postData()||'').replace(/^(.{40}).*("role_ids.*|"config".{80}).*$/,"$1 … $2").slice(0,200))})
p.on('request',r=>{if(/roles/.test(r.url())&&/flows/.test(r.url()))console.log('  GET',new URL(r.url()).pathname)})
for(const [name,url,btn,field,get] of [['client','/clients/'+C+'/edit',/^Update/,'Display Name',cfg],['flow','/registration-flows/'+F+'/edit',/^Update/,'Description',roles]]){
 for(const m of ['503','403','slow']){mode=m;const before=get();await p.goto(q.CON+url);await p.waitForTimeout(3000)
  const f=p.locator('main').getByRole('textbox',{name:new RegExp(field)}).first();const has=await f.count()
  if(has){await f.fill('Pinelog '+m);const b=p.locator('main').getByRole('button',{name:btn}).last();await b.click({timeout:3000}).catch(()=>console.log('button off'));await p.waitForTimeout(1200);await q.stepUp(p,q.sec(),false).catch(()=>{});await p.waitForTimeout(1500)}
  const after=get();console.log(name,m,'form shown:',has,before===after?'KEPT':'LOST',N.splice(0).join(' | '));if(before!==after)console.log('  before',before,'\n  after ',after);else if(!has)console.log('  ',(await p.locator('main').innerText()).replace(/\s+/g,' ').slice(0,170))}}
await p.keep();await q.end()
