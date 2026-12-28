import { user, CON, end, M, D, su, toast, menu, row, act, T } from './qa.mjs'
import { writeFileSync } from 'node:fs'
const p=await user('admin'); const W=ms=>p.waitForTimeout(ms)
const make=async(name,disp,type,uris={})=>{await p.goto(CON+'/clients/create');await p.box(/^Name/).fill(name);await p.box(/^Display Name/).fill(disp);if(type)await p.pick(p.getByRole('combobox',{name:/Client Type/}),type);for(const [l,v] of Object.entries(uris))await p.box(l,{exact:true}).fill(v);await p.btn('Create Client').click();await su(p);await W(1200);await toast(p);await D(p,'after create',500)}
await p.step('spa bad redirect',async()=>{await make('pinelog','Pinelog',null,{'Redirect URIs 1':'http://app.pinelog.test/callback'});await M(p,'bad uri',1);console.log(await p.locator('[role=alert],[data-slot=field-error]').allInnerTexts());await p.box('Redirect URIs 1',{exact:true}).fill('https://app.pinelog.test/callback');await p.btn('Create Client').click();await su(p);await W(1200);await toast(p);await D(p,'x');await M(p,'list',500);await p.s('spa-made')})
await p.step('web app',async()=>{await make('intranet','Intranet','Traditional Web Application',{'Redirect URIs 1':'https://intranet.pinelog.test/cb'});await p.s('web-made')})
await p.step('m2m',async()=>{await p.keyboard.press('Escape');await make('nightly-job','Nightly job','Machine to Machine');await p.s('m2m-made')})
await p.step('native',async()=>{await p.keyboard.press('Escape');await make('phone-app','Phone App','Native Mobile Application',{'Redirect URIs 1':'com.pinelog.app:/callback'});await p.s('native-made')})
await p.keep(); await end()
