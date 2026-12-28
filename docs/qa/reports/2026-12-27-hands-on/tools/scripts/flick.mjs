import { chromium } from '@playwright/test'; import { writeFileSync } from 'node:fs'; import { createHash } from 'node:crypto'
import { st } from './op.mjs'
const out=process.argv[2]; const b=await chromium.launch(); const x=await b.newContext({viewport:{width:960,height:540},ignoreHTTPSErrors:true}); const p=await x.newPage()
await x.route('**/*',async r=>{await new Promise(s=>setTimeout(s,/\/api\//.test(r.request().url())?140:/assets/.test(r.request().url())?25:60));await r.continue().catch(()=>{})})
const c=await x.newCDPSession(p); const fr=[]; let last=''
c.on('Page.screencastFrame',async f=>{c.send('Page.screencastFrameAck',{sessionId:f.sessionId}).catch(()=>{});const h=createHash('md5').update(f.data).digest('hex');if(h!==last){last=h;fr.push([f.metadata.timestamp,f.data])}})
const run=async(name,go)=>{fr.length=0;last='';await c.send('Page.startScreencast',{format:'jpeg',quality:60,everyNthFrame:1});await go();await p.waitForTimeout(700);await c.send('Page.stopScreencast').catch(()=>{});const t0=fr[0]?.[0]??0;fr.forEach(([t,d],i)=>writeFileSync(`${out}/${name}_${String(i).padStart(3,'0')}_${Math.round((t-t0)*1000)}.jpg`,Buffer.from(d,'base64')));console.log(name,fr.length,'distinct frames',fr.map(([t])=>Math.round((t-t0)*1000)).join(' '))}
await run('1open',async()=>{await p.goto('https://console.auth.maintainerd.local/');await p.getByRole('button',{name:'Sign in'}).waitFor()})
await run('2tologin',async()=>{await p.getByRole('button',{name:'Sign in'}).click();await p.getByLabel(/^Password/).waitFor()})
await p.goto('https://app.pinelog.test/'); await p.waitForTimeout(500)
await run('3app',async()=>{await p.getByRole('button',{name:'Sign in'}).click();await p.getByLabel(/^Password/).waitFor()})
await p.getByLabel(/Email or username/).fill('maya.santos'); await p.getByLabel(/^Password/).fill(st.NP)
await run('4submit',async()=>{await p.getByRole('button',{name:'Sign in'}).click();await p.waitForURL(/app\.pinelog\.test\/notes/,{timeout:6000}).catch(()=>console.log('  not back at the app:',p.url().slice(0,80)))})
await b.close()
