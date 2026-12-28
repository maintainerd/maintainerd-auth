import * as q from './qa.mjs'
import { audit } from './aud.mjs'
import {readFileSync} from 'node:fs'
const T=process.env.TAG||'i';const rd=f=>JSON.parse(readFileSync('qa/'+f,'utf8'))
const u=await q.user('nn-'+T);const run=async R=>{for(const [w,h] of [[1280,800],[820,1180],[390,844]]){await u.setViewportSize({width:w,height:h});for(const r of R){await u.goto(q.IDN+'/'+r);await u.waitForTimeout(1000);const l=(await audit(u,`identity ${T} ${w} /${r}`).catch(e=>['AUDIT '+e.message.slice(0,150)])).filter(x=>!/cut \["(Skip to content|Sign out)"?/.test(x));if(l.length)console.log(`${T} ${w} /${r}\n${l.join('\n')}`);await u.screenshot({path:`qa/${T}${w}_${r.replace(/\//g,'-')}.png`,fullPage:true})}}}
await run(rd('idn0.json'));await q.signin(u,'nina@acme.test','Early-Bird-55!',q.IDN);await u.waitForTimeout(1500);console.log(u.url());await run(rd('idn.json'))
await q.end()
