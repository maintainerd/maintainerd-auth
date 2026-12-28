import * as q from './qa.mjs'
const p=await q.user('admin');await p.goto(q.CON+'/settings');await p.waitForTimeout(1500)
p.on('response',async r=>{if(/tenant\?|branding/.test(r.url()))console.log(r.url().slice(0,120),(await r.text()).match(/listingItemMeta.{0,60}/)?.[0],(await r.text()).match(/"textMuted.{0,20}/)?.[0])})
await p.reload();await p.waitForTimeout(2000);await q.end()
