import * as q from './qa.mjs'
const a=await q.user('admin');const W=ms=>a.waitForTimeout(ms);const m=a.locator('main').last()
a.on('request',r=>{const u=r.url();if(/\/api\/v1\/(users|auth-events|roles)\?/.test(u))console.log('   req',u.replace(/.*v1/,'').slice(0,150))})
await a.step('sort',async()=>{await a.goto(q.CON+'/users');await W(1500);for(const n of ['Username','Status','Created']){for(let i=0;i<2;i++){await a.getByRole('columnheader',{name:n}).getByRole('button').click();await W(900);console.log(n,(await a.getByRole('row').allInnerTexts()).slice(1).map(x=>x.replace(/\s+/g,' ').split(' ')[1]).join(','))}}})
await a.step('percent',async()=>{for(const t of ['%25','_','\\','a_ex','al%25']){await a.goto(q.CON+'/users?search='+t);await W(1200);console.log(t,(await m.innerText()).match(/\d+-\d+ of \d+|No results/)?.[0])}})
await a.step('filter from page 5',async()=>{await a.goto(q.CON+'/monitoring');await W(1500);for(let i=0;i<4;i++){await a.getByRole('button',{name:/next page/i}).click();await W(700)}await m.getByRole('button',{name:/Filters/}).click();await W(300);await a.getByRole('checkbox',{name:/Failure/}).click();await W(1200);console.log(a.url().split('?')[1],(await m.innerText()).match(/\d+-\d+ of \d+|No results/)?.[0])})
await a.step('search from page 5',async()=>{await a.goto(q.CON+'/monitoring?page=5');await W(1500);await m.getByRole('textbox').first().fill('alex');await W(1500);console.log(a.url().split('?')[1],(await m.innerText()).match(/\d+-\d+ of \d+|No results/)?.[0])})
await q.end()
