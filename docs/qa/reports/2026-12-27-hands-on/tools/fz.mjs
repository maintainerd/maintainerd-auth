import * as q from './qa.mjs'
import { writeFileSync } from 'node:fs'
const F={ 'users/create':/Create User/, 'roles/create':/Create Role/, 'services/create':/Create Service/, 'apis/create':/Create API/, 'clients/create':/Create Client/, 'providers/identity/create':/Create Provider/, 'webhooks/create':/Create Webhook/, 'event-routes/create':/Create/, 'workload-identity/create':/Create/, 'policies/create':/Create Policy/, 'registration-flows/create':/Create/, 'branding/templates/create':/Create/, 'tenants/create':/Create Tenant/, 'invites/create':/Send|Invite|Create/, 'messaging/email/configure':/Save/, 'messaging/sms/configure':/Save/, 'security/mfa/configure':/Save/,'security/password/configure':/Save/,'security/session/configure':/Save/,'security/token/configure':/Save/,'security/lockout/configure':/Save/,'security/registration/configure':/Save/,'security/threat/configure':/Save/,'settings?tab=rate-limit':/Save/,'settings?tab=audit':/Save/,'settings?tab=maintenance':/Save/}
const L='L'.repeat(5000)
const P={ empty:null, spaces:{t:'     ',n:''}, long:{t:L,n:'99999999999999999999'}, emoji:{t:'😀👨‍👩‍👧 مرحبا שלום 名前 \u202Eabc\u200B',n:'-1'}, markup:{t:`"><img src=x onerror=alert(1)> {{.X}} ' OR 1=1;-- \${7*7}`,n:'1.5'}, zero:{t:'0',n:'0'}, nul:{t:'a\u0000b\nc',n:'1e5'} }
const only=process.env.ONLY, onlyP=process.env.P?.split(',')
const p=await q.user('admin'); const out=[]
let http=[];p.on('response',async r=>{if(r.request().method()!=='GET'&&!/refresh-token|step-up|stepup/.test(r.url())){let b='';try{b=(await r.text()).slice(0,300)}catch{};http.push([r.status(),r.request().method(),r.url().replace(/^https:\/\/[^/]+\/api\/v1/,''),r.status()>=400?b:''])}})
for(const [f,btn] of Object.entries(F)){ if(only&&!f.includes(only))continue
 for(const [k,v] of Object.entries(P)){ if(onlyP&&!onlyP.includes(k))continue
  http=[]; await p.goto(q.CON+'/'+f); await p.waitForTimeout(1200)
  const main=p.locator('main')
  if(v||k==='empty'){
   const el=main.locator('input:not([type=checkbox]):not([type=radio]):not([type=file]):not([role=combobox]),textarea'); const n=await el.count()
   for(let i=0;i<n;i++){const e=el.nth(i);if(!await e.isVisible()||!await e.isEnabled()||await e.getAttribute('readonly')!==null)continue;const ty=await e.getAttribute('type');const val=v?(ty==='number'?v.n:v.t):'';if(/Search/.test(await e.getAttribute('placeholder')||''))continue
     await e.fill(ty==='number'&&!/^-?[\d.e]*$/.test(val)?'':val,{timeout:3000}).catch(er=>out.push([f,k,'FILL',String(er).slice(0,120)]))}
  }
  const b=main.getByRole('button',{name:btn}).last()
  const dis=await b.isDisabled().catch(()=>null)
  if(dis===false){await b.click({timeout:4000}).catch(()=>{});await p.waitForTimeout(700);const su=await q.stepUp(p,q.sec()).catch(e=>'SU '+String(e).slice(0,80));await p.waitForTimeout(700)}
  const r=await p.evaluate(()=>({url:location.pathname+location.search,al:[...document.querySelectorAll('main [role=alert]')].map(e=>e.innerText.trim().replace(/\s+/g,' ').slice(0,110)).filter(Boolean),toast:[...document.querySelectorAll('[data-sonner-toast]')].map(e=>e.innerText.trim().replace(/\s+/g,' ').slice(0,160)),over:document.documentElement.scrollWidth-innerWidth,focus:document.activeElement?.id||document.activeElement?.tagName,crash:/Something went wrong|Unexpected Application/.test(document.body.innerText),inv:document.querySelectorAll('main [aria-invalid=true]').length,keys:(document.body.innerText.match(/\b[a-z]+(?:\.[a-zA-Z_-]+){2,}\b/g)||[]).slice(0,3)}))
  const line={f,k,dis,...r,http}; out.push(line)
  console.log(`${f} [${k}] ${dis?'BUTTON OFF ':''}${r.crash?'CRASH ':''}inv=${r.inv} focus=${r.focus}${r.over>0?' OVER '+r.over:''} ${r.url!=='/'+f?'-> '+r.url:''}\n    alerts: ${JSON.stringify([...new Set(r.al)])}\n    ${r.toast.length?'toast: '+JSON.stringify(r.toast):''} ${http.map(h=>h.join(' ')).join(' | ')}`)
  if(r.crash||r.over>0||http.some(h=>h[0]>=500))await p.screenshot({path:`qa/fz_${f.replace(/\W+/g,'-')}_${k}.png`,fullPage:true})
 }}
writeFileSync('qa/fz.json',JSON.stringify(out)); await p.keep(); await q.end()
