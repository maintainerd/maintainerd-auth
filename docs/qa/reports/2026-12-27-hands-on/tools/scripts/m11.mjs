import * as q from './qa.mjs'
const G='https://globex.console.auth.maintainerd.local'
const o=await q.user('spyu');await o.goto(G+'/settings');await o.waitForTimeout(2500);console.log('> '+(await o.locator('body').innerText()).replace(/\s*\n+\s*/g,' / ').slice(0,500));await o.keep();await q.end()
