import { user, IDN, end, show, T } from './qa.mjs'
import { createHmac } from 'node:crypto'; import { writeFileSync } from 'node:fs'
export const totp=(s,at=Date.now())=>{const a='ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';let bits='';for(const c of s.replace(/[\s=]/g,''))bits+=a.indexOf(c).toString(2).padStart(5,'0');const k=Buffer.from(bits.match(/.{8}/g).map(x=>parseInt(x,2)));const b=Buffer.alloc(8);b.writeBigUInt64BE(BigInt(Math.floor(at/30000)));const h=createHmac('sha1',k).update(b).digest(),o=h[19]&15;return String((h.readUInt32BE(o)&0x7fffffff)%1e6).padStart(6,'0')}
const p=await user('admin')
await p.goto(IDN+'/account/mfa/totp'); await p.waitForTimeout(1500); await show(p,'totp',1500); await p.s('totp-setup',{full:true})
for(const b of await p.getByRole('button').all()) console.log('btn',await b.innerText())
await end()
