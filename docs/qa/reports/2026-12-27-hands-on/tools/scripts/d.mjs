import { chromium } from '@playwright/test'
const b=await chromium.launch(); const x=await b.newContext({viewport:{width:1280,height:720},ignoreHTTPSErrors:true}); const p=await x.newPage()
p.on('console',m=>console.log('C',m.text().slice(0,250)));p.on('response',r=>{if(!/assets/.test(r.url()))console.log(r.status(),r.url().slice(0,160))});p.on('requestfailed',r=>console.log('F',r.url().slice(0,140),r.failure().errorText))
await p.goto('https://console.auth.maintainerd.local/'); await p.waitForTimeout(6000); console.log(p.url()); await p.screenshot({path:'d.png'}); await b.close()
