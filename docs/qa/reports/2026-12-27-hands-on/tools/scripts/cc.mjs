import * as q from './qa.mjs'
const p=await q.user('admin')
const f=()=>p.evaluate(()=>{const h=document.documentElement;const e=document.querySelector('[data-md-listing-meta] span');return [h.style.getPropertyValue('--md-listing-meta-text'),e&&getComputedStyle(e).color,localStorage.length+':'+Object.keys(localStorage).join()].join(' ')})
await p.addInitScript(()=>{window.__h=[];new MutationObserver(()=>{const v=document.documentElement?.style.getPropertyValue('--md-listing-meta-text');if(window.__h.at(-1)?.[1]!==v)window.__h.push([Math.round(performance.now()),v])}).observe(document,{subtree:true,attributes:true,attributeFilter:['style']})})
for(const r of ['security?tab=signing-keys','settings','security?tab=signing-keys','dashboard','settings','settings']){await p.goto(q.CON+'/'+r);for(const w of [600,900,1500]){await p.waitForTimeout(w);console.log(r,w,await f().catch(()=>'nav'),p.url().slice(8,60))}console.log(JSON.stringify(await p.evaluate(()=>window.__h).catch(()=>0)))}
await q.end()
