#!/usr/bin/env bash
# Per-run material for the CI stack, in .run/ (never committed): a job CA and a
# leaf for every stack hostname (the TLS edge, Postgres and gRPC serve it), the
# database password, the auth server's JWT keypair, encryption and HMAC keys and
# the setup bootstrap token. Same scheme as tests/conformance/gen-secrets.sh.
set -euo pipefail
cd "$(dirname "$0")"
out=.run
mkdir -p "$out"
[ -f "$out/auth.env" ] && [ -f "$out/tls.crt" ] && { echo "• .run/ already populated"; exit 0; }

hosts="api.stack.test console.stack.test identity.stack.test auth postgres localhost"
openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj "/CN=maintainerd CI stack job CA" \
  -keyout "$out/ca.key" -out "$out/ca.crt" \
  -addext "basicConstraints=critical,CA:TRUE" -addext "keyUsage=critical,keyCertSign,cRLSign" 2>/dev/null
# shellcheck disable=SC2086 # one SAN per word
san=$(printf 'DNS:%s,' $hosts); san=${san%,}
openssl req -newkey rsa:2048 -nodes -subj "/CN=api.stack.test" -keyout "$out/tls.key" -out "$out/tls.csr" 2>/dev/null
printf 'subjectAltName=%s\nextendedKeyUsage=serverAuth\nbasicConstraints=CA:FALSE\n' "$san" > "$out/leaf.ext"
openssl x509 -req -in "$out/tls.csr" -CA "$out/ca.crt" -CAkey "$out/ca.key" -CAcreateserial \
  -days 2 -extfile "$out/leaf.ext" -out "$out/tls.crt" 2>/dev/null
rm -f "$out/tls.csr" "$out/leaf.ext" "$out/ca.srl" "$out/ca.key"
chmod 644 "$out/tls.key" # read by nginx workers and the nonroot auth user; lives for one job

openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out "$out/jwt.pem" 2>/dev/null
openssl pkey -in "$out/jwt.pem" -pubout -out "$out/jwt.pub" 2>/dev/null
db_password=$(openssl rand -hex 24)
echo "POSTGRES_PASSWORD=$db_password" > "$out/db.env"
{
  echo "DB_PASSWORD=$db_password"
  echo "APP_ENCRYPTION_KEY=base64:$(openssl rand -base64 32)"
  echo "HMAC_SECRET_KEY=base64:$(openssl rand -base64 32)"
  echo "SETUP_BOOTSTRAP_TOKEN=$(openssl rand -hex 32)"
  echo "JWT_PRIVATE_KEY=\"$(awk '{printf "%s\\n", $0}' "$out/jwt.pem")\""
  echo "JWT_PUBLIC_KEY=\"$(awk '{printf "%s\\n", $0}' "$out/jwt.pub")\""
} > "$out/auth.env"
rm -f "$out/jwt.pem" "$out/jwt.pub"
echo "✓ job CA, TLS leaf and auth secrets in tests/load/stack/.run/"
