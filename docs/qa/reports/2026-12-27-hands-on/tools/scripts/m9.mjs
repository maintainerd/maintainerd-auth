import * as q from './qa.mjs'
const G='https://globex.console.auth.maintainerd.local',GI='https://globex.identity.auth.maintainerd.local',T='01a2b887-d38f-7b86-916f-368e8840ba46'
const o=await q.user('olga'),a=await q.user('admin'),n=await q.user('anon',{fresh:true});
const txt=async(l,n=330)=>(await l.innerText()).replace(/\s*\n+\s*/g,' / ').slice(0,n);const D=p=>p.locator('[role=dialog],[role=alertdialog]').last()
await o.goto(G+'/users');await o.waitForTimeout(2000)
for(const [item,label] of [['Suspend Tenant','suspended'],['Activate Tenant','active again'],['Deactivate Tenant','inactive'],['Activate Tenant','active again']]){
 await a.step(item,async()=>{await a.goto(q.CON+'/tenants/'+T);await a.waitForTimeout(2000);await a.getByRole('button',{name:/Open actions/}).first().click();await a.waitForTimeout(300);await a.getByRole('menuitem',{name:item}).click();await a.waitForTimeout(600);if(await D(a).count()){console.log('dialog:',await txt(D(a),500));const t=D(a).getByRole('textbox');if(await t.count())await t.fill('globex');await a.s(label.replace(/ /g,''));await D(a).getByRole('button').filter({hasNotText:/Cancel|Close/}).last().click()}await a.waitForTimeout(700);console.log('stepup',await q.stepUp(a,q.sec()));await a.waitForTimeout(900);await q.toast(a);console.log(await txt(a.locator('main').last(),90))})
 await o.step('olga while '+label,async()=>{if(o.url().includes('identity')||/active again/.test(label)){await q.signin(o,'olga@globex.test','Snow-Peak-77!x',G).catch(e=>console.log('no sign-in form'))}else{await o.getByRole('link',{name:/Security/}).first().click().catch(()=>{});await o.waitForTimeout(2500)};console.log(o.url().slice(0,70),'::',await txt(o.locator('body'),420));await o.s('olga-'+label.replace(/ /g,''))})
 if(!/again/.test(label))await n.step('a visitor while '+label,async()=>{await n.goto(GI);await n.waitForTimeout(2500);console.log(n.url().slice(0,70),'::',await txt(n.locator('body')));await n.s('visitor-'+label);await n.goto(G);await n.waitForTimeout(2500);console.log(n.url().slice(0,70),'::',await txt(n.locator('body')));await n.s('visitorc-'+label)})
}
await o.keep();await a.keep();await q.end()
