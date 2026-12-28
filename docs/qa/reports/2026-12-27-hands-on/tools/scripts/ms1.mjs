import * as q from './qa.mjs'
const a=await q.user('admin');const W=ms=>a.waitForTimeout(ms);const m=a.locator('main').last()
const errs=async()=>console.log('   errs:',(await a.locator('main .text-destructive,main [role=alert]').allInnerTexts()).filter(x=>x&&x.trim()!=='*').join(' | ').replace(/\n/g,' ').slice(0,600))
const save=async()=>{await m.getByRole('button',{name:/^(Save|Update)/}).last().click();await q.su(a);await W(1500);await q.toast(a);await errs()}
await a.step('email form',async()=>{await a.goto(q.CON+'/messaging/email/configure');await W(1800);console.log((await m.locator('input,textarea,[role=combobox],[role=switch]').evaluateAll(e=>e.map(x=>(x.id||x.name)+'='+String(x.value||x.innerText||x.getAttribute('aria-checked')).slice(0,40)))).join(' ; '));await a.s('em-form',{full:true})})
const F={}
await a.step('bad input',async()=>{for(const o of [{port:'0'},{port:'70000'},{host:''},{host:'http://smtp.x.com'},{host:'smtp x com'},{from:'nobody'},{from:'A <a@b.co>'},{from:"a@b.co\r\nBcc:x@y.z"},{reply:'nope'},{host:'nothere.pinelog.test'}]){await a.goto(q.CON+'/messaging/email/configure');await W(1500);for(const [k,v] of Object.entries(o)){const l={port:/^Port|SMTP Port/i,host:/Host/i,from:/From (Address|Email)/i,reply:/Reply/i}[k];await m.getByLabel(l).first().fill(v).catch(e=>console.log('no field',k,e.message.split('\n')[0]))}console.log(JSON.stringify(o));await save()}})
await a.step('restore',async()=>{await a.goto(q.CON+'/messaging/email/configure');await W(1500);const v={host:'127.0.0.1',port:'4025','from-address':'no-reply@acme.test','reply-to':''};for(const k in v)await a.locator('#'+k).fill(v[k]);await save()})
await q.end()
