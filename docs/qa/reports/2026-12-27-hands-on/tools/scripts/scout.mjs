import { chromium } from '@playwright/test'
import { readFileSync } from 'node:fs'
import { totp, step, CON, IDN } from './lib.mjs'
const st=JSON.parse(readFileSync('st.json'))
const b=await chromium.launch(); const x=await b.newContext({viewport:{width:1280,height:720},deviceScaleFactor:1,ignoreHTTPSErrors:true,locale:'en-US'}); const p=await x.newPage()
p.on('pageerror',e=>console.log('ERR',e.message))
const s=async n=>{await p.waitForLoadState('networkidle').catch(()=>{});await p.waitForTimeout(500);await p.screenshot({path:`sc2/${n}.png`})}
await p.goto(CON); await p.getByRole('button',{name:'Sign in'}).click(); await p.getByLabel(/Email or username/).waitFor(); await s('00login')
await p.getByLabel(/Email or username/).fill('alex.rivera'); await p.getByLabel(/^Password/).fill(st.PW); await p.getByRole('button',{name:'Sign in'}).click(); await p.waitForTimeout(2500); await s('01mfa')
const o=p.getByRole('textbox').first(); await o.click(); await p.keyboard.type(totp(st.secret,step()+1)); await p.waitForTimeout(800); const v=p.getByRole('button',{name:/verify|continue|sign in/i}).first(); if(await v.isVisible().catch(()=>0)) await v.click().catch(()=>{}); await p.waitForTimeout(3000); await s('02dash'); console.log(p.url())
await x.storageState({path:'auth.json'})
for(const [n,u] of [['03clients','/clients'],['04create','/clients/create'],['05brand','/branding'],['06brandnew','/branding/templates/create'],['07sec','/security/mfa/configure'],['08users','/users'],['09mon','/monitoring'],['10roles','/roles'],['11idp','/identity-providers/create']]){await p.goto(CON+u);await s(n);console.log(n,p.url())}
await b.close()
