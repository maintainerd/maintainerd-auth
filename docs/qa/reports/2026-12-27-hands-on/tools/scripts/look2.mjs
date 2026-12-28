import * as q from './qa.mjs'
const a=await q.user('admin');const W=ms=>a.waitForTimeout(ms)
for(const u of process.env.URLS.split(' ')){await a.step(u,async()=>{await a.goto(q.CON+u);await W(2300);await q.M(a,u,2600);console.log('   fields',(await a.evaluate(()=>[...document.querySelectorAll('main input:not([type=checkbox]),main textarea,main button[id]')].map(e=>(e.id||e.name)+':'+(e.type||''))).then(x=>x.join(' '))));await a.s('l'+u.replace(/\W+/g,'_'))})}
await q.end()
