import * as q from './qa.mjs'
const p=await q.user('admin');const m=p.locator('main').last();let puts=0;p.on('request',r=>{if(r.method()==='PUT'&&/webhook/.test(r.url()))puts++})
for(const wait of [0,0,300]){puts=0
await p.goto(q.CON+'/webhooks/01a2b8ba-e7d0-758b-a747-bc7659e7cc93/edit');await p.waitForTimeout(2500)
const r=m.getByRole('textbox',{name:/Max retries/}).or(m.getByRole('spinbutton',{name:/Max retries/})),t=m.getByRole('textbox',{name:/Timeout/}).or(m.getByRole('spinbutton',{name:/Timeout/})),d=m.getByRole('textbox',{name:/Description/}),u=m.getByRole('button',{name:/Update Webhook/})
await r.fill('11');await t.fill('121');await d.fill('d'.repeat(501));await u.click();await p.waitForTimeout(700);if(!wait)await p.s('whbad',{full:true})
await r.fill('10');await t.fill('120');await d.fill('d'.repeat(500));await u.scrollIntoViewIfNeeded();const b=await u.boundingBox();const f=await u.evaluate(e=>e.disabled);await p.mouse.move(b.x+b.width/2,b.y+b.height/2);await p.mouse.down();await p.waitForTimeout(120);const b2=await u.boundingBox();await p.mouse.up();console.log('disabled',f,'moved by',Math.round(b2.y-b.y));await p.waitForTimeout(1500);console.log('wait',wait,'PUTs after first click',puts,p.url());await q.toast(p);await p.s('whafter',{full:true})
if(!puts){await u.click();await p.waitForTimeout(1500);console.log('  second click',puts)}}
await p.keep();await q.end()
