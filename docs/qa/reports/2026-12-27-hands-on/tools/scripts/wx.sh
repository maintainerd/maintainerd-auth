API=https://identity-api.auth.maintainerd.local
mint(){ curl -s --cacert ngx/i/c.pem --noproxy issuer.pinelog.test https://issuer.pinelog.test/mint -d "$1"; }
x(){ local l="$1" t="$2"; shift 2; printf '%-34s ' "$l"; curl -sk --noproxy identity-api.auth.maintainerd.local $API/api/v1/oauth/token -d grant_type=urn:ietf:params:oauth:grant-type:token-exchange -d subject_token_type=urn:ietf:params:oauth:token-type:jwt --data-urlencode "subject_token=$t" "$@" | cut -c1-330; echo; }
A=https://orders.acme.test
G=$(mint '{"claims":{"sub":"repo:acme/app:main","aud":"'$A'","jti":"'$RANDOM$RANDOM'"}}')
x good "$G" -d audience=$A
x "same token again" "$G" -d audience=$A
x "no audience asked" "$(mint '{"claims":{"sub":"repo:acme/app:main","aud":"'$A'"}}')"
x "with scope" "$(mint '{"claims":{"sub":"repo:acme/app:main","aud":"'$A'"}}')" -d audience=$A -d scope=orders:read
x "scope not allowed" "$(mint '{"claims":{"sub":"repo:acme/app:main","aud":"'$A'"}}')" -d audience=$A -d scope=openid
x "other repo" "$(mint '{"claims":{"sub":"repo:acme/apps:main","aud":"'$A'"}}')" -d audience=$A
x "case differs" "$(mint '{"claims":{"sub":"REPO:acme/app:main","aud":"'$A'"}}')" -d audience=$A
x "wrong aud" "$(mint '{"claims":{"sub":"repo:acme/app:main","aud":"https://else"}}')" -d audience=$A
x "aud list" "$(mint '{"claims":{"sub":"repo:acme/app:main","aud":["https://else","'$A'"]}}')" -d audience=$A
x "asks other audience" "$(mint '{"claims":{"sub":"repo:acme/app:main","aud":"'$A'"}}')" -d audience=api-iGV3Wp9vHE5p
x expired "$(mint '{"claims":{"sub":"repo:acme/app:main","aud":"'$A'","exp":1700000000}}')" -d audience=$A
x "no exp" "$(mint '{"claims":{"sub":"repo:acme/app:main","aud":"'$A'","exp":null}}')" -d audience=$A
x "not yet valid" "$(mint '{"claims":{"sub":"repo:acme/app:main","aud":"'$A'","nbf":4000000000}}')" -d audience=$A
x "far future iat" "$(mint '{"claims":{"sub":"repo:acme/app:main","aud":"'$A'","iat":4000000000,"exp":4000000300}}')" -d audience=$A
x "wrong key" "$(mint '{"badkey":true,"claims":{"sub":"repo:acme/app:main","aud":"'$A'"}}')" -d audience=$A
x "alg none" "$(mint '{"alg":"none","claims":{"sub":"repo:acme/app:main","aud":"'$A'"}}')" -d audience=$A
x "HS256 with public key" "$(mint '{"alg":"HS256","claims":{"sub":"repo:acme/app:main","aud":"'$A'"}}')" -d audience=$A
x "other issuer" "$(mint '{"claims":{"iss":"https://evil.test","sub":"repo:acme/app:main","aud":"'$A'"}}')" -d audience=$A
x "no sub" "$(mint '{"claims":{"aud":"'$A'"}}')" -d audience=$A
x garbage "abc" -d audience=$A
x "with client_id" "$(mint '{"claims":{"sub":"repo:acme/app:main","aud":"'$A'"}}')" -d audience=$A -d client_id=DFOULRvqh3kD
x "other client_id" "$(mint '{"claims":{"sub":"repo:acme/app:main","aud":"'$A'"}}')" -d audience=$A -d client_id=ZtWHW0d4KPvV
echo "$G" > issuer.tok; curl -sk --noproxy identity-api.auth.maintainerd.local $API/api/v1/oauth/token -d grant_type=urn:ietf:params:oauth:grant-type:token-exchange -d subject_token_type=urn:ietf:params:oauth:token-type:jwt -d "subject_token=$G" -d audience=$A | python3 -c "import sys,json,base64;t=json.load(sys.stdin).get('access_token','..');p=t.split('.')[1];print(base64.urlsafe_b64decode(p+'='*(-len(p)%4)).decode())"
