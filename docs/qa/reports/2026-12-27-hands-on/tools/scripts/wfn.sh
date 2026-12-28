API=https://identity-api.auth.maintainerd.local
mint(){ curl -s --cacert ngx/i/c.pem --noproxy issuer.pinelog.test https://issuer.pinelog.test/mint -d "$1"; }
x(){ local l="$1" t="$2"; shift 2; printf '%-34s ' "$l"; curl -sk --noproxy identity-api.auth.maintainerd.local $API/api/v1/oauth/token -d grant_type=urn:ietf:params:oauth:grant-type:token-exchange -d subject_token_type=urn:ietf:params:oauth:token-type:jwt --data-urlencode "subject_token=$t" "$@" | cut -c1-330; echo; }
A=https://orders.acme.test
