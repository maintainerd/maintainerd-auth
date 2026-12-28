import * as q from './qa.mjs'
const GI='https://globex.identity.auth.maintainerd.local';const S=(v,l,n=460)=>q.show(v,l,n)
const w=await q.user('nb');const W=ms=>w.waitForTimeout(ms)
const toLink=async()=>{await w.goto(GI+'/account/profile');await W(1500);const so=w.getByRole('button',{name:/Sign out/}).or(w.getByRole('link',{name:/Sign out/}));if(await so.count()){await so.first().click();await W(2000)}await w.goto(GI+'/login');await W(1500);await w.getByRole('button',{name:/Acme staff/}).first().click();await W(4500)}
await w.step('link',async()=>{await toLink();await S(w,'link page',400);await w.getByRole('link',{name:/Sign in to continue/}).click();await W(1500);await w.getByRole('textbox',{name:/Email/}).fill('nina');await w.getByLabel(/^Password/).first().fill('Globex-New-88!');await w.getByRole('button',{name:'Sign in',exact:true}).click();await W(3500);await S(w,'confirm',600);await w.s('link3');await w.locator('main,body').last().getByRole('button',{name:/Link|Confirm/}).first().click();await W(5000);await S(w,'done');await w.goto(GI+'/account/identities');await W(2500);await S(w,'accounts',700);await w.s('link4')})
await w.step('now straight in',async()=>{await toLink();await S(w,'direct',200)})
await w.step('disconnect',async()=>{await w.goto(GI+'/account/identities');await W(2000);await w.getByRole('button',{name:/Disconnect/}).click();await W(1500);await q.toast(w);await S(w,'after',600)})
await w.keep();await q.end()
