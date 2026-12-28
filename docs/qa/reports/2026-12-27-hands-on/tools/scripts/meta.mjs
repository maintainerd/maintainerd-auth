import * as q from './qa.mjs'
import {execSync} from 'node:child_process'
const sql=s=>execSync(`psql -h 127.0.0.1 -p 5544 -U maintainerd qa -Atc "${s}"`).toString().trim()
const a=await q.user('admin');const W=ms=>a.waitForTimeout(ms);const f=a.locator('form')
const uid=sql("select user_uuid from users where username='omar'")
const set=async(l,rows)=>{await a.goto(q.CON+'/users/'+uid+'/edit');await W(1300);for(;;){const x=a.getByRole('button',{name:'Remove field'});if(!await x.count())break;await x.first().click()}
 for(const [k,v] of rows){await a.getByRole('button',{name:/Add Field/}).first().click();await a.getByLabel(/Metadata key/).last().fill(k);await a.getByLabel(/Metadata value/).last().fill(v)}
 const r=a.waitForResponse(r=>/users\//.test(r.url())&&r.request().method()==='PUT',{timeout:3000}).catch(()=>null);await f.getByRole('button',{name:/Update/}).click();await q.stepUp(a,q.sec(),false).catch(()=>{});const x=await r;await W(700);console.log(l.padEnd(18),x?x.status()+' '+(x.status()>=400?(await x.text().catch(()=>'')).slice(0,160):''):'nothing sent','|',[...new Set((await a.locator('form [role=alert],form [id$=-error],form .text-destructive').allInnerTexts()).map(s=>s.trim().replace(/\s+/g,' ')).filter(s=>s.length>1))].slice(0,4).join(' ; '),'| db:',sql(`select left(metadata::text,150) from users where username='omar'`))}
await a.step('user',async()=>{
await set('normal',[['department','Engineering']]);await set('two same',[['a','1'],['a','2']]);await set('no key',[['','x']]);await set('no value',[['k','']]);await set('both empty',[['','']]);await set('spaces',[['  k  ','  v  '],['   ','x']]);await set('proto',[['__proto__','x'],['constructor','y'],['toString','z']]);await set('claims',[['sub','evil'],['roles','admin'],['is_admin','true']]);await set('markup',[['<b>x</b>','<img src=x onerror=alert(1)>']]);await set('emoji rtl',[['ключ😀','مرحبا \u202Eabc']]);await set('long',[['k'.repeat(300),'v'.repeat(5000)]]);await set('nul',[['n','a\u0000b']]);await set('dots',[['a.b.c','1'],['a','{"x":1}']]);await a.s('metarows',{full:true})
await set('forty',Array.from({length:40},(_,i)=>['key'+i,'v'+i]));await a.goto(q.CON+'/users/'+uid);await W(1200);await a.getByRole('tab',{name:/Metadata/}).click().catch(()=>console.log('no tab'));await W(700);await a.s('metatab',{full:true});await set('cleared',[])})
await q.end()
