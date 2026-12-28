import * as q from './qa.mjs'
const p=await q.user('admin');const go=async u=>{await p.goto(q.CON+'/'+u);await p.waitForTimeout(1200)}
await go('users');await p.s('users');
for(const [l,t] of [['roles','aaaaaaaa'],['services','ssssss'],['apis','pppppp'],['clients','cccccc'],['users','uuuuuu']]){await p.step(l+' detail',async()=>{await go(l);await q.row(p,t).getByText(t).first().click();await p.waitForTimeout(1500);await p.s('detail_'+l,{full:true});const o=await p.evaluate(()=>document.documentElement.scrollWidth-innerWidth);if(o>0)console.log('OVER',o);await p.setViewportSize({width:390,height:844});await p.waitForTimeout(400);await p.s('detail390_'+l);const o2=await p.evaluate(()=>document.documentElement.scrollWidth-innerWidth);if(o2>0)console.log('OVER390',o2);await p.setViewportSize({width:1280,height:800})})}
await q.end()
