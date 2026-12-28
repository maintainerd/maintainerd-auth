import * as q from './qa.mjs'
const a=await q.user('admin');const W=ms=>a.waitForTimeout(ms);const m=a.locator('main').last();const T=q.CON+'/branding/email-templates/01a2b7a0-ad83-7f17-b936-18e8adaa0e9e'
const errs=async()=>console.log('   errs:',(await a.locator('main .text-destructive,main [role=alert]').allInnerTexts()).filter(x=>x&&x.trim()!=='*').join(' | ').replace(/\n/g,' ').slice(0,500))
let orig
const save=async()=>{await m.getByRole('button',{name:/^(Save|Update)/}).last().click();await q.su(a);await W(1300);await q.toast(a);await errs();console.log('   at',a.url().slice(-45))}
await a.step('bad templates',async()=>{for(const [f,v] of [['html-content',''],['html-content','<p>{{.InviteURL</p>'],['html-content','<p>{{.Nope}} {{.InviteURL}}</p>'],['html-content','<p>no link at all</p>'],['html-content','<p>{{range .X}}{{.InviteURL}}</p>'],['html-content','<p>{{template "x"}}{{.InviteURL}}</p>'],['html-content','<script>alert(1)</script><a href="{{.InviteURL}}">x</a>'],['subject','{{.InviteURL}}\r\nBcc: x@evil.test'],['subject',''],['subject','x'.repeat(300)],['plain-text-content','{{.Bad'],['plain-text-content','']]){await a.goto(T+'/edit');await W(1300);if(!orig){orig=await a.locator('#html-content').inputValue()}await a.locator('#'+f).fill(v);console.log(f,JSON.stringify(v).slice(0,60));await save()}})
await a.step('restore',async()=>{await a.goto(T+'/edit');await W(1300);await a.locator('#html-content').fill("<p>You are invited. <a href='{{.InviteURL}}'>Accept</a></p>");await a.locator('#subject').fill('You are invited');await save()})
await a.step('state now',async()=>{await a.goto(T);await W(1200);await q.M(a,'tpl',1500);await a.getByRole('tab',{name:/Preview/}).click();await W(900);await a.s('et-preview',{full:true})})
await q.end()
