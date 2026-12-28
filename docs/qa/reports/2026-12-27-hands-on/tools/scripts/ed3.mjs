import * as q from './qa.mjs'
const p=await q.user('admin');const go=async u=>{await p.goto(q.CON+'/'+u);await p.waitForTimeout(1200)}
const over=async l=>{const o=await p.evaluate(()=>document.documentElement.scrollWidth-innerWidth);if(o>0){console.log('OVER',l,o);await p.s('over_'+l.replace(/\W+/g,'-'))}}
for(const [l,t] of [['roles','aaaaaaaa'],['services','ssssss'],['apis','pppppp'],['clients','cccccc'],['users','uuuuuu']])await p.step(l,async()=>{
 await go(l);await q.row(p,t).getByText(t).first().click();await p.waitForTimeout(1200);const u=p.url();const tabs=p.locator('main [role=tab]');const n=await tabs.count();
 for(let i=0;i<Math.max(n,1);i++){if(n){await tabs.nth(i).click();await p.waitForTimeout(700)}const nm=n?await tabs.nth(i).innerText():'-';await over(l+' '+nm);await p.setViewportSize({width:390,height:844});await p.waitForTimeout(250);await over(l+' 390 '+nm);await p.setViewportSize({width:1280,height:800})}
 console.log('  tabs',l,(await tabs.allInnerTexts()).join('|'));
 await p.goto(u.split('?')[0]+'/edit');await p.waitForTimeout(1200);await over(l+' edit');await p.setViewportSize({width:390,height:844});await p.waitForTimeout(250);await over(l+' edit 390');await p.setViewportSize({width:1280,height:800})})
// deletes
let w=[];p.on('response',async r=>{if(r.request().method()=='DELETE')w.push(r.status()+' '+r.url().replace(/^.*api\/v1/,'').slice(0,50)+' '+(r.status()>=400?(await r.text()).slice(0,160):''))})
for(const [l,t] of [['roles','aaaaaaaa'],['services','ssssss'],['apis','pppppp'],['clients','cccccc'],['users','uuuuuu'],['services','Notes Service'],['apis','Notes API']])await p.step('delete '+l+' '+t,async()=>{
 w=[];await go(l);await q.menu(p,t);await p.getByRole('menuitem',{name:/^Delete/}).click();await p.waitForTimeout(500);await q.D(p,'del',420);await p.s('deldlg_'+l);const d=p.locator('[role=dialog],[role=alertdialog]').last();const b=d.getByRole('button',{name:/^Delete/});const tb=d.getByRole('textbox');
 if(await tb.count()){console.log('   delete before typing: disabled =',await b.isDisabled());const want=(await d.locator('label span').first().innerText().catch(()=>''));await tb.fill('wrong');console.log('   wrong name: disabled =',await b.isDisabled());await tb.fill(want);await tb.press('Enter')}else await b.click();
 await p.waitForTimeout(700);await q.su(p);await p.waitForTimeout(1300);console.log('   ',w.join(' | ')||'NO DELETE',' dialog open:',await p.locator('[role=dialog],[role=alertdialog]').count(),' row left:',await p.getByRole('row').filter({hasText:t}).count());await p.s('afterdel_'+l);await p.keyboard.press('Escape')})
await p.keep();await q.end()
