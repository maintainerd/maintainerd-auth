import { user, CON, end } from './qa.mjs'
const p=await user('x',{fresh:true})
await p.goto(CON); await p.btn('Sign in').click(); await p.waitForURL(/identity/)
await p.box(/Email/).fill('nobody@acme.test');await p.getByLabel(/^Password/).first().fill('x');await p.getByRole('button',{name:'Sign in'}).click();await p.waitForTimeout(900)
console.log(await p.getByRole('alert').last().evaluate(e=>{const out=[];const walk=(rs,ctx)=>{for(const r of rs){if(r.cssRules&&!r.selectorText)walk(r.cssRules,ctx+' '+(r.name||r.conditionText||''));else if(r.selectorText){try{if(e.matches(r.selectorText)&&/color|background|border/.test(r.cssText))out.push(ctx+' | '+r.cssText.slice(0,900))}catch{}}}};for(const s of document.styleSheets)walk(s.cssRules,'');return out.join('\n\n')}))
await end()
