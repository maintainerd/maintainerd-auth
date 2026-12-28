import * as q from './qa.mjs'
const a=await q.user('admin');await a.goto(q.CON+'/roles');await a.waitForTimeout(1500);await a.keyboard.press('Tab');await a.waitForTimeout(300);await a.s('skip');await a.keyboard.press('Enter');await a.waitForTimeout(200);console.log(await a.evaluate(()=>document.activeElement.id),a.url().slice(-40));await a.keyboard.press('Tab');await a.waitForTimeout(300);await a.s('skip-tab');await a.keyboard.press('Tab');await a.waitForTimeout(300);await a.s('skip-panel')
await a.keyboard.press('Control+Home');await q.end()
