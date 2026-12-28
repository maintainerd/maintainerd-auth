import * as q from './qa.mjs'
const G='https://globex.console.auth.maintainerd.local'
const x=await q.user('olga');const sec=(await import('node:fs')).readFileSync('qa/olga.secret','utf8')
const m=x.locator('main').last()
await x.step('own company page',async()=>{await x.goto(G+'/dashboard');await x.waitForTimeout(2500);console.log((await x.locator('nav,aside').first().innerText()).replace(/\s*\n+\s*/g,' / ').slice(0,700));await x.goto(G+'/settings');await x.waitForTimeout(2000);await x.s('gset',{full:true});console.log((await m.innerText()).replace(/\s*\n+\s*/g,' / ').slice(0,900))})
await x.keep();await q.end()
