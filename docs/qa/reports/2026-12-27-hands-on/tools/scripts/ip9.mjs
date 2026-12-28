import * as q from './qa.mjs'
import {readFileSync} from 'node:fs'
const GI='https://globex.identity.auth.maintainerd.local';const S=(v,l,n=460)=>q.show(v,l,n)
const w=await q.user('nb');const W=ms=>w.waitForTimeout(ms)
await w.step('collide again and link',async()=>{await w.goto(GI+'/login');await W(2000);await w.getByRole('button',{name:/Acme staff/}).first().click();await W(4500);await S(w,'link page',600);await w.getByRole('button',{name:/Sign in to continue/}).or(w.getByRole('link',{name:/Sign in to continue/})).click();await W(1500);await S(w,'login');await w.getByRole('textbox',{name:/Email/}).fill('nina');await w.getByLabel(/^Password/).first().fill('Wrong-one-11!');await w.getByRole('button',{name:'Sign in',exact:true}).click();await W(1500);await w.getByLabel(/^Password/).first().fill('Globex-Own-77!');await w.getByRole('button',{name:'Sign in',exact:true}).click();await W(4000);await S(w,'signed in',600);await w.s('link2')})
await w.keep();await q.end()
