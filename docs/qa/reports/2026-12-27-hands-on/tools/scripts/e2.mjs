import { user, CON, end, show } from './qa.mjs'
const p=await user('admin')
await p.goto(CON+'/messaging/email/configure')
await p.step('save -> second factor needed',async()=>{await p.box(/^Host/).fill('127.0.0.1');await p.getByLabel(/^Port/).fill('4025');await p.box(/From Address/).fill('no-reply@acme.test');await p.box(/From Name/).fill('Acme');await p.pick(p.getByRole('combobox',{name:/Encryption/}),/None/i);await p.btn('Save Changes').click();await p.getByRole('dialog').waitFor();await p.s('stepup-none');
 const [pop]=await Promise.all([p.context().waitForEvent('page'),p.btn(/Set up a second factor/).click()]);await pop.waitForLoadState();await pop.waitForTimeout(2500);await show(pop,'mfa page',900);await pop.screenshot({path:'qa/msg_11_mfa.png',fullPage:true})})
await p.step('cancel gives the form back',async()=>{await p.getByRole('dialog').getByRole('button',{name:'Cancel'}).click();await p.waitForTimeout(700);await p.s('cancelled');await p.box(/^Host/).fill('127.0.0.1',{timeout:2000})})
await p.keep(); await end()
