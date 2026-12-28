import * as q from './qa.mjs'
const b=await q.user('anon',{fresh:true});const t0=Date.now()
await b.step('ask for a reset',async()=>{await b.goto(q.IDN+'/forgot-password');await b.waitForTimeout(1500);await b.getByRole('textbox').first().fill('quinn@acme.test');await b.getByRole('button',{name:/Send|Reset/}).first().click();await b.waitForTimeout(3000);await q.show(b,'reset',200);const x=await q.otpFrom('quinn@acme.test',t0).catch(e=>({subject:'NO MAIL '+e.message}));console.log('mail',x.subject)})
await q.end()
