import * as q from './qa.mjs'
import {readFileSync} from 'node:fs'
const G='https://globex.console.auth.maintainerd.local',GI='https://globex.identity.auth.maintainerd.local';const sec=readFileSync('qa/olga.secret','utf8')
const a=await q.user('olga');const W=ms=>a.waitForTimeout(ms);const m=a.locator('main').last()
await a.step('connect a client',async()=>{await a.goto(G+'/providers/identity/01a2b976-b451-7897-8ef1-77d09cec4ae3?tab=connected-clients');await W(2500);await a.getByRole('button',{name:/Connect a client/}).or(a.getByRole('link',{name:/Connect a client/})).first().click();await W(1200);console.log(a.url().slice(30));await q.D(a,'connect',700);await q.M(a,'page',600);await a.s('idp-connect')})
const v=await q.user('jules',{fresh:true});const S=()=>q.show(v,'at',330)
await v.step('globex login page',async()=>{await v.goto(GI+'/login');await v.waitForTimeout(2500);await S();await v.s('idp-login')})
await q.end()
