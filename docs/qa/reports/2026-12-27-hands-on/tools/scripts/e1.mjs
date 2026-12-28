import { user, CON, end, show, mail, mails, T } from './qa.mjs'
const p=await user('admin'); const toast=async()=>console.log('   toast:',(await p.locator('[data-sonner-toast],[role=status],.Toastify__toast').allInnerTexts()).join(' | ').slice(0,300))
await p.goto(CON+'/messaging/email/configure')
await p.step('invalid values',async()=>{await p.box(/^Host/).fill('127.0.0.1');await p.getByLabel(/^Port/).fill('99999');await p.box(/From Address/).fill('nope');await p.btn('Save Changes').click();await p.waitForTimeout(600);await p.s('email-invalid',{full:true});await show(p,'inv',900)})
await p.step('save',async()=>{await p.getByLabel(/^Port/).fill('4025');await p.box(/From Address/).fill('no-reply@acme.test');await p.box(/From Name/).fill('Acme');await p.pick(p.getByRole('combobox',{name:/Encryption/}),/None/i);await p.btn('Save Changes').click();await p.waitForTimeout(1200);await toast();await show(p,'saved',900);await p.s('email-saved',{full:true})})
await p.step('test mail',async()=>{const b=p.getByRole('button',{name:/test/i}).first();await b.click();await p.waitForTimeout(600);await show(p,'test',900);await p.s('email-test')})
await p.keep(); await end()
