import * as q from './qa.mjs'
const a=await q.user('admin');await a.goto(q.CON+'/users?search=ivan');await a.waitForTimeout(2500);console.log('> rows',await a.getByRole('row').count(),(await a.locator('main').last().innerText()).includes('ivan@acme.test'));await a.keep();await q.end()
