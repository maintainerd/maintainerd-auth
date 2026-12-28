import * as q from './qa.mjs'
const p=await q.user('admin');const $=(n)=>p.locator('main').getByRole('textbox',{name:n})
let w=[];p.on('response',r=>{if(!['GET','HEAD'].includes(r.request().method())&&!/refresh-token|step/.test(r.url()))w.push(r.status()+' '+r.request().method()+' '+r.url().replace(/^.*api\/v1/,'').slice(0,60))})
const save=async(btn,dbl)=>{w=[];const b=p.locator('main').getByRole('button',{name:btn}).last();dbl?await b.dblclick():await b.click();await p.waitForTimeout(500);await q.stepUp(p,q.sec());await p.waitForTimeout(1300);const al=await p.locator('main [role=alert]').allInnerTexts();console.log('   writes',w.join(' | '),'alerts',JSON.stringify(al.map(x=>x.replace(/\s+/g,' ')).slice(0,4)),p.url().replace(q.CON,''))}
const E='🚀 Équipe d’été — العربية 名前 "quotes" & <b>bold</b> '
const go=async u=>{await p.goto(q.CON+'/'+u);await p.waitForTimeout(1200)}
// role 20 chars
await p.step('role max',async()=>{await go('roles/create');await $(/^Name/).fill('a'.repeat(17)+':b9');await $(/Description/).fill((E+'x'.repeat(100)).slice(0,100));await save(/Create Role/,true)})
await p.step('role duplicate',async()=>{await go('roles/create');await $(/^Name/).fill('a'.repeat(17)+':b9');await $(/Description/).fill('dup');await save(/Create Role/);await p.s('roledup')})
await p.step('service max',async()=>{await go('services/create');await $(/^Service Name/).fill('s'.repeat(50));await $(/Display Name/).fill((E+'y'.repeat(100)).slice(0,100));await $(/Description/).fill('d'.repeat(255));await $(/Version/).fill('v'.repeat(20));await save(/Create Service/,true)})
await p.step('service duplicate',async()=>{await go('services/create');await $(/^Service Name/).fill('s'.repeat(50));await $(/Display Name/).fill('Other');await $(/Version/).fill('v1');await save(/Create Service/);await p.s('svcdup')})
await p.step('api max',async()=>{await go('apis/create');await $(/^API Name/).fill('p'.repeat(50));await $(/Display Name/).fill((E+'z'.repeat(50)).slice(0,50));await $(/Description/).fill('d'.repeat(200));await $(/Identifier/).fill('https://'+'h'.repeat(240)+'.co');await p.getByRole('combobox',{name:/Service/}).click();await p.getByRole('option').first().click();await save(/Create API/,true);await p.s('apimax')})
await p.step('client max',async()=>{await go('clients/create');await $(/^Name/).fill('c'.repeat(50));await $(/Display Name/).fill((E+'w'.repeat(200)).slice(0,200));await $(/Domain/).fill('d'.repeat(60)+'.example.com');await save(/Create Client/,true);await p.s('climax',{full:true})})
await p.step('client duplicate',async()=>{await go('clients/create');await $(/^Name/).fill('c'.repeat(50));await $(/Display Name/).fill('dup');await save(/Create Client/);await p.s('clidup')})
await p.step('user max',async()=>{await go('users/create');await $(/Username/).fill('u'.repeat(50));await $(/^Email/).fill('e'.repeat(60)+'@'+'d'.repeat(60)+'.'+'k'.repeat(60)+'.example.com');await p.locator('main input[type=password]').first().fill('🦊Long-Pass w0rd 名前 ok');await save(/Create User/,true);await p.s('usermax',{full:true})})
await p.step('user duplicate',async()=>{await go('users/create');await $(/Username/).fill('MAYA.cruz');await $(/^Email/).fill('MAYA@acme.test');await p.locator('main input[type=password]').first().fill('Winter-Sun-42!x');await save(/Create User/);await p.s('userdup')})
for(const u of ['roles','services','apis','clients','users']){await go(u);await p.s('list_'+u)}
await p.keep();await q.end()
