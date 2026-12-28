import * as q from './qa.mjs'
const u=await q.user('acc4');await q.signin(u,'nina@acme.test','Early-Bird-55!',q.IDN);await u.waitForTimeout(1500)
for(let r=0;r<4;r++){await u.goto(q.IDN+'/account/profile/new');const T=l=>u.getByRole('textbox',{name:l});await T('Avatar URL').fill('ftp://hold.test/');await T('First name').fill('Bound');const c=u.getByRole('button',{name:/Create profile/})
for(const l of ['First name','Middle name','Last name','Display name']){const f=T(l),keep=await f.inputValue();await f.fill('a'.repeat(99));await c.click();await f.fill('a'.repeat(100));await c.click();await f.fill('a'.repeat(101));await c.click();await u.waitForTimeout(r?300:900);const e=u.getByRole('group').filter({has:T(l)}).getByRole('alert');const n=await e.count();if(!n){console.log(r,l,'NO ERROR',u.url(),await u.locator('[role=alert]').allInnerTexts(),(await f.inputValue()).length);await u.s('acc4')}await f.fill(keep)}}
console.log('done');await q.end()
