import http from 'node:http';import {generateKeyPairSync,createSign,createHmac} from 'node:crypto'
const {publicKey,privateKey}=generateKeyPairSync('rsa',{modulusLength:2048});const other=generateKeyPairSync('rsa',{modulusLength:2048})
const I='https://issuer.pinelog.test';const jwk={...publicKey.export({format:'jwk'}),kid:'k1',use:'sig',alg:'RS256'};const b=x=>Buffer.from(typeof x==='string'?x:JSON.stringify(x)).toString('base64url')
http.createServer((q,s)=>{const u=new URL(q.url,I);const j=o=>{s.setHeader('content-type','application/json');s.end(JSON.stringify(o))}
if(u.pathname==='/.well-known/openid-configuration')return j({issuer:I,jwks_uri:I+'/jwks',authorization_endpoint:I+'/a',token_endpoint:I+'/t',id_token_signing_alg_values_supported:['RS256'],response_types_supported:['id_token'],subject_types_supported:['public']})
if(u.pathname==='/jwks')return j({keys:[jwk]})
if(u.pathname==='/mint'){let d='';q.on('data',c=>d+=c);return q.on('end',()=>{const o=JSON.parse(d||'{}');const n=Math.floor(Date.now()/1000);const h={alg:o.alg||'RS256',kid:'k1',typ:'JWT'};const p={iss:I,iat:n,exp:n+300,...o.claims};for(const k in p)if(p[k]===null)delete p[k];const i=b(h)+'.'+b(p);let sig='';if(h.alg==='RS256')sig=createSign('RSA-SHA256').update(i).sign(o.badkey?other.privateKey:privateKey).toString('base64url');if(h.alg==='HS256')sig=createHmac('sha256',publicKey.export({type:'spki',format:'pem'})).update(i).digest('base64url');s.end(i+'.'+sig)})}
s.writeHead(404);s.end()}).listen(4041,'127.0.0.1')
