import * as q from './qa.mjs'
const a=await q.user('admin');const W=ms=>a.waitForTimeout(ms)
const mk=async n=>{await a.goto(q.CON+'/roles/create');await W(1300);await a.getByLabel(/^Name/).first().fill('toast-'+Date.now()%1e6);await a.getByLabel(/Description/).first().fill('x');await a.getByRole('button',{name:/Create role/i}).last().click();await W(900);console.log(await a.evaluate(()=>{const e=document.querySelector('.Toastify__toast');if(!e)return 'no toast';const s=getComputedStyle(e);return [s.fontFamily.slice(0,40),s.color,s.backgroundColor,s.borderLeftColor,s.borderRadius,s.boxShadow.slice(0,60)]}));await a.s('toast-'+n)}
await mk('light');await a.evaluate(()=>document.documentElement.classList.add('dark'));await a.emulateMedia({colorScheme:'dark'});await mk('dark')
await a.goto(q.CON+'/messaging/sms/configure');await W(1200);await a.context().setOffline(true);await a.locator('form').getByRole('button',{name:/Save/}).last().click().catch(()=>{});await W(1500);await a.s('toast-error');await a.context().setOffline(false)
await q.end()
