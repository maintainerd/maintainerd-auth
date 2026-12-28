import * as q from './qa.mjs'
const a=await q.user('admin');const W=ms=>a.waitForTimeout(ms);const m=a.locator('main').last()
const errs=async()=>console.log('   errs:',(await a.locator('main .text-destructive,[role=alert]').allInnerTexts()).filter(x=>x&&x.trim()!=='*').join(' | ').slice(0,500))
const open=async()=>{await a.goto(q.CON+'/providers/identity/create');await W(2000)}
const pick=async n=>{await a.locator('#provider').click();await W(250);await a.getByRole('option',{name:n,exact:true}).click();await W(300)}
const save=async()=>{await m.getByRole('button',{name:/^Create Provider/}).click();await q.su(a);await W(1500);await errs();await q.toast(a);console.log('   ',a.url().slice(40))}
const test=async()=>{const b=m.getByRole('button',{name:/Test Connection/});if(await b.count()){await b.click();await q.su(a);await W(4500);console.log('   test:',(await a.locator('main [role=status],main [role=alert]').allInnerTexts()).join(' | ').slice(0,400));await q.toast(a)}else console.log('   no test button')}
await a.step('bad issuer, no secret',async()=>{await open();await pick('Auth0');await a.locator('#name').fill('acme-auth0');console.log('name ->',await a.locator('#name').inputValue());await a.locator('#display-name').fill('Auth0 <b>Demo</b>');await a.getByRole('textbox',{name:/Client ID/}).first().fill('cid');for(const u of ['not a url','http://plain.example.com','javascript:alert(1)','https://127.0.0.1/x','https://169.254.169.254/latest','https://no-such-host.invalid']){await a.locator('#issuer-url').fill(u);console.log(' issuer',u);await test();if(u.length<25)await save();if(!/create/.test(a.url()))break}})
await a.step('domains',async()=>{if(!/create/.test(a.url()))return;await a.locator('#issuer-url').fill('https://tenant.example.auth0.com');await a.locator('#email-domains').fill('acme.test, ,not a domain, @x.com, ACME.test, xn--bcher-kva.example, a..b');await save()})
await q.end()
