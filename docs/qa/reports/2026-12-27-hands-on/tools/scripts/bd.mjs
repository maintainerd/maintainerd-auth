import * as q from './qa.mjs'
const u=await q.user('bd');await q.signin(u,'nina@acme.test','Early-Bird-55!',q.IDN);await u.waitForTimeout(1500);await u.goto(q.IDN+'/account/profile/new');await u.waitForTimeout(1300);await u.getByLabel(/Birthdate/).focus();await u.keyboard.press('Shift+Tab');await u.keyboard.press('Tab');await u.waitForTimeout(400);await u.s('bd');console.log(await u.evaluate(()=>{const e=document.activeElement,s=getComputedStyle(e);return [e.outerHTML.slice(0,400),s.boxShadow,s.outline]}))
await q.end()
