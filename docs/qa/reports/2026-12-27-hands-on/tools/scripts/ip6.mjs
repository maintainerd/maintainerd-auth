import * as q from './qa.mjs'
import {readFileSync} from 'node:fs'
const G='https://globex.console.auth.maintainerd.local',GI='https://globex.identity.auth.maintainerd.local';const sec=readFileSync('qa/olga.secret','utf8')
const a=await q.user('olga');const W=ms=>a.waitForTimeout(ms)
await a.step('connect',async()=>{await a.goto(G+'/providers/identity/01a2b976-b451-7897-8ef1-77d09cec4ae3?tab=connected-clients');await W(2500);await a.getByRole('button',{name:/Connect a client/}).first().click();await W(1000);const d=a.getByRole('dialog').last();await d.getByText('Maintainerd Auth Identity').click();await d.getByRole('button',{name:/^Connect/}).last().click();await q.stepUp(a,sec);await W(1500);await q.toast(a);await a.reload();await W(2000);console.log((await a.locator('main').last().innerText()).replace(/\s*\n+\s*/g,' / ').slice(-300))})
const v=await q.user('jules',{fresh:true});const S=l=>q.show(v,l,420)
v.on('framenavigated',f=>{if(f===v.mainFrame())console.log('   nav',f.url().slice(8,150))})
await v.step('globex login page',async()=>{await v.goto(GI+'/login');await v.waitForTimeout(2500);await S('login');await v.s('idp-login')
 await v.getByRole('button',{name:/Acme staff/}).or(v.getByRole('link',{name:/Acme staff/})).first().click();await v.waitForTimeout(3500);await S('upstream');await v.s('idp-up')
 await v.getByRole('textbox',{name:/Email/}).fill('petra@acme.test');await v.getByLabel(/^Password/).first().fill('Early-Bird-55!');await v.getByRole('button',{name:'Sign in',exact:true}).click();await v.waitForTimeout(4500);await S('after');await v.s('idp-after')})
await v.keep();await q.end()
