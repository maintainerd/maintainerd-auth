import * as q from './qa.mjs'
const p=await q.user('admin');const m=p.locator('main').last()
await p.goto(q.CON+'/webhooks/create');await p.waitForTimeout(2500)
await m.getByRole('textbox',{name:/URL/}).fill('https://hooks.pinelog.test/a'+Date.now());
const sub=m.getByRole('checkbox').first();console.log(await m.innerText().then(t=>t.replace(/\s*\n+\s*/g,' / ').slice(0,700)));
for(const c of await m.getByRole('switch').all())console.log('switch',await c.getAttribute('aria-label')||await c.getAttribute('id'),await c.getAttribute('aria-checked'))
if(await sub.count())await sub.check()
await m.getByRole('button',{name:/Create Webhook/}).click();await p.waitForTimeout(2500);console.log(await q.stepUp(p,q.sec()),p.url());await q.toast(p);await p.s('wh1',{full:true})
await p.keep();await q.end()
