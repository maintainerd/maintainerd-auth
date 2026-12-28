import { user, CON, end, M, D, su, toast, menu, row } from './qa.mjs'
const p=await user('admin'); const W=ms=>p.waitForTimeout(ms)
await p.goto(CON+'/users'); await row(p,'maya').getByText('maya').first().click(); await W(1200); await M(p,'user',1200); await p.s('user-detail',{full:true})
const tabs=await p.getByRole('tab').allInnerTexts(); console.log(tabs)
for(const t of tabs){await p.getByRole('tab',{name:t.trim(),exact:true}).click();await W(700);await M(p,'tab '+t,900);await p.s('user-tab-'+t.replace(/\W+/g,''))}
await end()
