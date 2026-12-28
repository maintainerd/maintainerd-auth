import * as q from './qa.mjs'
const a=await q.user('admin');const W=ms=>a.waitForTimeout(ms);const m=a.locator('main').last();let link
await a.step('invite through the flow',async()=>{await a.goto(q.CON+'/invites/create');await W(2200);console.log((await q.T(a,900)).slice(350));await m.getByRole('textbox',{name:/Email/}).fill('quinn@acme.test');await m.locator('button').filter({hasText:/flow|onboarding/i}).first().click();await W(400);console.log('options',(await a.getByRole('option').allInnerTexts()).join(' | '));await a.getByRole('option',{name:/beta/}).first().click();await a.s('inv-flow');const t=Date.now();await m.getByRole('button',{name:/Send|Create|Invite/}).last().click();await W(900);await q.su(a);await W(1500);await q.toast(a);const o=await q.otpFrom('quinn@acme.test',t);link=o.links.find(l=>/invite/.test(l));console.log(o.subject,!!link)})
const v=await q.user('quinn',{fresh:true})
await v.step('accept',async()=>{await v.goto(link);await v.waitForTimeout(2500);console.log(await q.T(v,600));await v.s('inv-accept')
 for(const [l,x] of [[/Full name/i,'Quinn Doe'],[/Phone/i,'+63 917 555 0188'],[/^Password/,'Early-Bird-55!'],[/^Confirm/,'Early-Bird-55!']]){const f=v.getByLabel(l).first();if(await f.count()&&await f.isEditable())await f.fill(x);else console.log('no field',l)}
 const c=v.getByRole('checkbox');if(await c.count())await c.first().click();await v.getByRole('button',{name:/Create|Accept|Join|Continue/}).last().click();await v.waitForTimeout(3500);console.log(v.url().slice(8,120),await q.T(v,400))})
await q.end()
