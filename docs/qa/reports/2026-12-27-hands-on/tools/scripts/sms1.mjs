import * as q from './qa.mjs'
const a=await q.user('admin');const W=ms=>a.waitForTimeout(ms)
const f=a.locator('form');const open=async()=>{await a.goto(q.CON+'/messaging/sms/configure');await W(1300)}
const pick=async n=>{await f.getByRole('combobox').first().click();await W(300);await a.getByRole('option',{name:n,exact:true}).click();await W(400)}
const errs=async()=>[...new Set((await a.locator('form [role=alert],form [id$=-error]').allInnerTexts()).map(x=>x.replace(/\s+/g,' ').trim()).filter(Boolean))].slice(0,9).join(' ; ')
const save=async l=>{const p=a.waitForResponse(r=>/sms/.test(r.url())&&r.request().method()!=='GET',{timeout:2500}).catch(()=>null);await a.getByRole('button',{name:/Save/}).last().click();const su=await q.stepUp(a,q.sec(),false).catch(()=>false);const r=await p;await W(500);console.log('  ',l,'→',r?r.status()+' '+(await r.text().catch(()=>'')).slice(0,200):'nothing sent','|',await errs(),'|',a.url().replace(q.CON,''));await q.toast(a)}
const fill=async o=>{for(const [k,v] of Object.entries(o)){const e=f.getByLabel(new RegExp(k)).first();if(await e.count())await e.fill(v);else console.log('   no field',k)}}
await a.step('empty',async()=>{for(const n of ['Twilio','AWS SNS','Vonage']){await open();await pick(n);console.log('==',n,(await f.locator('label').allInnerTexts()).map(x=>x.replace(/\s+/g,' ')).join(' | '));await save('empty');await a.s('sms-'+n.replace(/\W/g,''))}})
const N=async(l,p,o)=>{await open();await pick(p);await fill(o);await save(l)}
await a.step('bad input',async()=>{
const T={'Account SID':'AC123','Auth Token':'tok'}
await N('twilio letters as number','Twilio',{...T,'From Number':'hello'});await N('twilio short number','Twilio',{...T,'From Number':'12'});await N('twilio spaces','Twilio',{'Account SID':'   ','Auth Token':'   ','From Number':'9175550100'})
await N('twilio long','Twilio',{'Account SID':'A'.repeat(300),'Auth Token':'t'.repeat(5000),'From Number':'9175550100'})
for(const v of ['-1','1.5','','99999999999','1e5','0'])await N('limit '+JSON.stringify(v),'Twilio',{...T,'From Number':'9175550100','Daily Send Limit':v})
await N('sns bad region','AWS SNS',{'Region':'Virginia'});await N('sns one key','AWS SNS',{'Access Key ID':'AKIA','Region':'us-east-1'});await N('sns sender too long','AWS SNS',{'Sender ID':'ABCDEFGHIJKL','Region':'us-east-1'});await N('sns sender digits','AWS SNS',{'Sender ID':'12345','Region':'us-east-1'});await N('sns sender markup','AWS SNS',{'Sender ID':'<b>x</b>','Region':'us-east-1'})
await N('vonage no sender','Vonage',{'API Key':'k','API Secret':'s'});await N('vonage both','Vonage',{'API Key':'k','API Secret':'s','Sender ID':'Acme','From Number':'9175550100'})
await open();console.log('   secret shown again?',JSON.stringify(await f.getByLabel(/API Secret/).first().inputValue()),(await f.innerText()).replace(/\s+/g,' ').slice(0,420));await a.s('sms-saved')
await N('back to log','Log (testing)',{})})
await q.end()
