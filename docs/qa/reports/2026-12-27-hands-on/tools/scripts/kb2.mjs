import * as q from './qa.mjs'
const p=await q.user('admin');await p.goto(q.CON+'/settings?tab=rate-limit');await p.waitForTimeout(1500)
const st=()=>p.evaluate(()=>{const e=document.activeElement,s=getComputedStyle(e),u=getComputedStyle(e.parentElement);return [e.tagName,(e.innerText||e.ariaLabel||'').slice(0,20),'out',s.outlineStyle,s.outlineWidth,s.outlineColor,'sh',s.boxShadow.slice(0,160),'bd',s.borderColor.slice(0,40)].join(' ')})
for(let i=0;i<22;i++){await p.keyboard.press('Tab');await p.waitForTimeout(250);console.log(await st());if([1,3,14,17,18,20].includes(i))await p.s('kb'+i)}
await q.end()
