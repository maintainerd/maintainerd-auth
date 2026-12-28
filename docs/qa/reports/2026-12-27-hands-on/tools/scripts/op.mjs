import { readFileSync } from 'node:fs'
import { api, call, totp, step, CON, IDN } from './lib.mjs'
export const st=JSON.parse(readFileSync('/tmp/film/st.json'))
export async function op(){const c=await api(CON),i=await api(IDN);const ch=await call(i,'POST',`/api/v1/login?client_id=${st.cid}`,{body:{username:'alex.rivera',password:st.PW}});let s=step()-1;for(;;s++){while(s>step()+1)await new Promise(r=>setTimeout(r,500));try{return {c,t:(await call(i,'POST',`/api/v1/login/mfa/verify?client_id=${st.cid}`,{body:{mfa_challenge_token:ch.mfa_challenge_token,method:'totp',code:totp(st.secret,s)}})).access_token}}catch(e){if(s>step()+3)throw e}}}
