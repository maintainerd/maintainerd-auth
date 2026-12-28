import * as q from './qa.mjs'
const a=await q.user('admin');const W=ms=>a.waitForTimeout(ms)
await a.goto(q.CON+'/dashboard');await W(1500)
const reg=async(l,b,raw)=>{const r=await a.evaluate(async([b,raw])=>{const h={'Content-Type':'application/json'};const c=document.cookie.match(/csrf[^=]*=([^;]+)/i);if(c)h['X-CSRF-Token']=decodeURIComponent(c[1]);const r=await fetch('/api/v1/oauth/register',{method:'POST',headers:h,credentials:'include',body:raw??JSON.stringify(b)});return [r.status,(await r.text()).slice(0,420)]},[b,raw]);console.log(l.padEnd(26),r.join(' '));try{return JSON.parse(r[1])}catch{return {}}}
const ok={client_name:'dcr app',redirect_uris:['https://dcr.pinelog.test/cb'],grant_types:['authorization_code','refresh_token'],response_types:['code'],token_endpoint_auth_method:'none'}
await a.step('dcr',async()=>{let c=await reg('good public',ok);if(!c.client_id){await a.goto(q.CON+'/users/create');}
await reg('confidential',{...ok,client_name:'dcr web',token_endpoint_auth_method:'client_secret_basic'})
await reg('m2m',{client_name:'dcr job',scope:'orders:read',grant_types:['client_credentials'],token_endpoint_auth_method:'client_secret_post'})
await reg('empty',{});await reg('garbage',null,'{nope');await reg('no redirect',{...ok,redirect_uris:[]})
await reg('http redirect',{...ok,redirect_uris:['http://evil.test/cb']});await reg('javascript redirect',{...ok,redirect_uris:['javascript:alert(1)']});await reg('fragment',{...ok,redirect_uris:['https://a.test/cb#x']});await reg('wildcard',{...ok,redirect_uris:['https://*.a.test/cb']});await reg('localhost http',{...ok,client_name:'dcr cli',redirect_uris:['http://127.0.0.1/cb']})
await reg('password grant',{...ok,grant_types:['password']});await reg('implicit',{...ok,grant_types:['implicit'],response_types:['token']});await reg('unknown auth',{...ok,token_endpoint_auth_method:'magic'});await reg('html name',{...ok,client_name:'<img src=x onerror=alert(1)>'});await reg('long name',{...ok,client_name:'x'.repeat(5000)});await reg('extra scope',{...ok,client_name:'dcr scope',scope:'openid user:delete'});await reg('jwks+uri',{...ok,jwks_uri:'http://169.254.169.254/',jwks:{keys:[]}});await reg('same name again',ok)})
await a.step('list',async()=>{await a.goto(q.CON+'/clients');await W(1500);console.log((await a.getByRole('row').allInnerTexts()).slice(1).map(x=>x.replace(/\s+/g,' ').slice(0,70)))})
await q.end()
