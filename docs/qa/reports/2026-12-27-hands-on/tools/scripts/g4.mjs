import { user, CON, IDN, end, M, D, su, toast, row, signin, act, show } from './qa.mjs'
const p=await user('admin'); const W=ms=>p.waitForTimeout(ms)
await p.goto(CON+'/users'); await row(p,'maya').getByText('maya.cruz').first().click(); await W(1000)
const tryIn=async(l,pw='Winter-Sun-42!')=>{const q=await user('t'+l.replace(/\W/g,''),{fresh:true});await signin(q,'maya@acme.test',pw,IDN+'/login');await show(q,'maya '+l,350);await q.s('maya-'+l);await q.context().close()}
await p.step('active',()=>tryIn('active'))
await p.step('deactivate',async()=>{await act(p,'Deactivate User',{btn:/Deactivate|Confirm/});await tryIn('inactive')})
await p.step('activate',async()=>{await act(p,'Activate User',{btn:/Activate|Confirm/})})
await p.step('suspend',async()=>{await act(p,'Suspend User',{btn:/Suspend|Confirm/});await tryIn('suspended');await M(p,'susp',60)})
await p.step('reactivate',async()=>{await act(p,'Activate User',{btn:/Activate|Confirm/})})
await p.step('verify email',async()=>{await act(p,'Mark Email as Verified',{btn:/Verif|Confirm/});await M(p,'verified',200)})
await p.step('force pw change',async()=>{await act(p,'Force Password Change',{btn:/Force|Require|Confirm/});await tryIn('forced')})
await p.keep(); await end()
