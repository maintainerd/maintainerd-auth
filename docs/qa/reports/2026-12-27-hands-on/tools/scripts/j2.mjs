import { user, CON, end, M, D, su, toast, menu, row, act } from './qa.mjs'
const p=await user('admin'); const W=ms=>p.waitForTimeout(ms)
await p.step('service untouched submit',async()=>{await p.goto(CON+'/services/create');await p.box(/^Version/).waitFor();await p.btn('Create Service').click();await W(500);await M(p,'empty',600)})
await p.step('role gets permission',async()=>{await p.goto(CON+'/roles');await row(p,'editor').getByText('editor').first().click();await W(900);await p.btn('Add Permission').first().click();const d=p.getByRole('dialog');await d.getByRole('combobox').click();await W(500);await p.getByRole('option',{name:/Notes API/}).click();await W(800);await D(p,'perms',500);await d.getByText('notes:read').click();await d.getByRole('button',{name:/^Add Permission/}).click();await su(p);await W(1000);await toast(p);await M(p,'role',700);await p.s('role-perm')})
await p.step('role duplicate assign hides',async()=>{await p.btn('Add Permission').first().click();const d=p.getByRole('dialog');await d.getByRole('combobox').click();await p.getByRole('option',{name:/Notes API/}).click();await W(800);await D(p,'again',500);await p.keyboard.press('Escape')})
await p.step('client create',async()=>{await p.goto(CON+'/clients/create');await p.btn('Create Client').click();await W(500);await M(p,'empty',2500);await p.s('client-empty',{full:true})})
await p.keep(); await end()
