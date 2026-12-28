import * as q from './qa.mjs'
const x=await q.user('olga');await x.goto('https://globex.identity.auth.maintainerd.local/account/mfa/totp');await x.waitForTimeout(2500);console.log(x.url());console.log((await x.locator('body').innerText()).slice(0,900));if(await x.btn(/Begin setup/i).count()){await x.btn(/Begin setup/i).click();await x.waitForTimeout(1500);console.log('-----',(await x.locator('body').innerText()).slice(0,1200))}
await x.s('olgatotp');await x.keep();await q.end()
