import { writeFileSync } from 'node:fs'
import { api, call, totp, step, CON, IDN } from './lib.mjs'
const c=await api(CON), i=await api(IDN), h={'X-Setup-Token':'film-setup-token'}
const PW='Film-Admin-Pass-9!x', UP='Film-User-Pass-7!q', NP='Film-Maya-Pass-3!k'
await call(c,'POST','/api/v1/setup/create_tenant',{headers:h,body:{name:'pinelog',display_name:'Pinelog'}})
await call(c,'POST','/api/v1/setup/create_admin',{headers:h,body:{username:'alex.rivera',password:PW,email:'alex@pinelog.test'}})
const cid=(await call(c,'GET','/api/v1/tenant?domain=console.auth.maintainerd.local')).client.client_id
const login=(x,id,u,p)=>call(x,'POST',`/api/v1/login?client_id=${id}`,{body:{username:u,password:p}})
const a=await login(i,cid,'alex.rivera',PW)
await call(i,'POST','/api/v1/profile',{token:a.access_token,body:{first_name:'Alex',last_name:'Rivera',display_name:'Alex Rivera',gender:'female'}})
const {secret}=await call(i,'POST','/api/v1/mfa/totp/enroll',{token:a.access_token,body:{}})
await call(i,'POST','/api/v1/mfa/totp/verify',{token:a.access_token,body:{code:totp(secret,step()-1)}})
const ch=await login(i,cid,'alex.rivera',PW)
const op=(await call(i,'POST',`/api/v1/login/mfa/verify?client_id=${cid}`,{body:{mfa_challenge_token:ch.mfa_challenge_token,method:'totp',code:totp(secret,step())}})).access_token
const rows=(await call(c,'GET','/api/v1/clients?page=1&limit=50',{token:op})).rows
const idc=rows.find(r=>r.name==='auth-identity').identifier
for(const r of [['editor','Editor','Can write and publish notes'],['support','Support','Can look up accounts'],['billing','Billing','Can see invoices']]) await call(c,'POST','/api/v1/roles',{token:op,body:{name:r[0],display_name:r[1],description:r[2],status:'active'}}).catch(e=>console.log(String(e).slice(0,300)))
const names='maya.santos,kenji.mori,julia.nowak,marco.bianchi,eva.lindqvist,adam.clarke,rosa.mendes,alice.moore,omar.haddad,nina.petrov,lucas.weber,priya.nair'.split(',')
for(const u of names){const x=await call(c,'POST','/api/v1/users',{token:op,body:{username:u,email:`${u}@example.com`,password:UP,status:'active'}});await call(c,'PATCH',`/api/v1/users/${x.user_id}/verify-email`,{token:op,body:{}})
 const p=await api(IDN);const t=(await login(p,idc,u,UP)).password_change_params;const tk=(await call(p,'POST',`/api/v1/login/password-change?${new URLSearchParams(t)}`,{body:{new_password:NP}})).access_token
 const [f,l]=u.split('.').map(s=>s[0].toUpperCase()+s.slice(1));await call(p,'POST','/api/v1/profile',{token:tk,body:{first_name:f,last_name:l,display_name:`${f} ${l}`,gender:'female'}})}
writeFileSync('st.json',JSON.stringify({cid,idc,secret,PW,NP}));console.log('seeded');process.exit(0)
