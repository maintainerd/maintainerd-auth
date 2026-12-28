import * as q from './qa.mjs'
import {readFileSync} from 'node:fs'
const who=process.env.WHO||'admin',B=process.env.BASE||q.CON
const R=JSON.parse(readFileSync(process.env.LIST||'qa/routes.json','utf8'));const p=await q.user(who);const seenShell=new Set();let pages=0,stops=0
await p.addInitScript(()=>{window.__f=()=>{const e=document.activeElement;if(!e||e===document.body)return null;const r=e.getBoundingClientRect(),s=getComputedStyle(e);const lab=e.getAttribute('aria-label')||(e.getAttribute('aria-labelledby')||'').split(' ').map(i=>document.getElementById(i)?.innerText||'').join(' ').trim()||(e.labels&&[...e.labels].map(l=>l.innerText).join(' '))||e.innerText||e.title||e.getAttribute('placeholder')||'';
 const ring=x=>{const c=getComputedStyle(x);return (c.outlineStyle!=='none'&&parseFloat(c.outlineWidth)>0&&!/rgba\(\d+, \d+, \d+, 0\)|transparent/.test(c.outlineColor))||(/rgb/.test(c.boxShadow)&&c.boxShadow.split(/,(?![^(]*\))/).some(s=>!/rgba\(0, 0, 0, 0\)/.test(s)&&/ [1-9][\d.]*px( inset)?$/.test(s.trim())&&!/rgba\(15, 23, 42/.test(s)))}
 const top=document.elementFromPoint(Math.min(innerWidth-2,Math.max(1,r.left+r.width/2)),Math.min(innerHeight-2,Math.max(1,r.top+r.height/2)));
 return {t:e.tagName.toLowerCase()+(e.getAttribute('role')?'['+e.getAttribute('role')+']':''),n:lab.trim().replace(/\s+/g,' ').slice(0,50),shell:!e.closest('main'),w:Math.round(r.width),h:Math.round(r.height),off:r.bottom<=0||r.top>=innerHeight||r.right<=0||r.left>=innerWidth,ring:ring(e)||(e.parentElement&&ring(e.parentElement))||(e.nextElementSibling&&ring(e.nextElementSibling)),cover:!!top&&!e.contains(top)&&!top.contains(e)&&!(e.labels&&[...e.labels].some(l=>l.contains(top))),k:e.tagName+e.id+'|'+Math.round(r.left+scrollX)+','+Math.round(r.top+(document.querySelector('main')?.scrollTop||0)+scrollY)}}})
if(process.env.IN){const [m,w]=process.env.IN.split(' ');await q.signin(p,m,w,B);await p.waitForTimeout(1500);console.log('in',p.url())}
for(const r of R){await p.goto(B+'/'+r);await p.waitForTimeout(1100);pages++;const bad=[];const keys=[];let last='',same=0
 for(let i=0;i<160;i++){await p.keyboard.press('Tab');await p.waitForTimeout(190);const f=await p.evaluate(()=>window.__f());if(!f){break}if(f.k===last){if(++same>8){bad.push('STUCK '+f.t+' '+f.n);break}}else same=0;last=f.k;if(keys.includes(f.k)&&i>6&&keys[0]===f.k)break;keys.push(f.k);stops++
  const id=f.t+' "'+f.n+'"';if(f.shell){if(seenShell.has(id))continue;seenShell.add(id)}
  if(!f.n)bad.push('NO NAME '+f.t+' '+f.w+'x'+f.h);if(f.off)bad.push('OFF SCREEN '+id);else if(f.w<2||f.h<2)bad.push('TINY '+id);else if(!f.ring)bad.push('NO RING '+id);else if(f.cover)bad.push('COVERED '+id)}
 if(bad.length)console.log('/'+r.replace(/[0-9a-f-]{36}/,'ID')+' ('+keys.length+')\n   '+[...new Set(bad)].slice(0,12).join('\n   '))}
console.log(pages,'pages',stops,'stops')
await q.end()
