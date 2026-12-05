#!/usr/bin/env bash
# Generates the per-run material in .run/ (never committed):
#   - a job CA and one leaf certificate for every hostname of the stack, so the
#     suite's browser and back channel reach the OP over TLS they can verify;
#   - the auth server's JWT keypair, encryption and HMAC keys, and the setup
#     bootstrap token, written as the auth container's env_file.
set -euo pipefail
cd "$(dirname "$0")"
out=.run
mkdir -p "$out"
[ -f "$out/auth.env" ] && [ -f "$out/tls.crt" ] && { echo "• .run/ already populated"; exit 0; }

hosts="op.conformance.test login.conformance.test suite.conformance.test"
openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj "/CN=maintainerd conformance job CA" \
  -keyout "$out/ca.key" -out "$out/ca.crt" \
  -addext "basicConstraints=critical,CA:TRUE" -addext "keyUsage=critical,keyCertSign,cRLSign" 2>/dev/null
san=$(printf 'DNS:%s,' $hosts); san=${san%,}
openssl req -newkey rsa:2048 -nodes -subj "/CN=op.conformance.test" \
  -keyout "$out/tls.key" -out "$out/tls.csr" 2>/dev/null
printf 'subjectAltName=%s\nextendedKeyUsage=serverAuth\nbasicConstraints=CA:FALSE\n' "$san" > "$out/leaf.ext"
openssl x509 -req -in "$out/tls.csr" -CA "$out/ca.crt" -CAkey "$out/ca.key" -CAcreateserial \
  -days 2 -extfile "$out/leaf.ext" -out "$out/tls.crt" 2>/dev/null
rm -f "$out/tls.csr" "$out/leaf.ext" "$out/ca.srl"
# The leaf's SPKI hash: the runner's Chromium trusts exactly this key.
openssl x509 -in "$out/tls.crt" -pubkey -noout | openssl pkey -pubin -outform der \
  | openssl dgst -sha256 -binary | base64 > "$out/tls.spki"
chmod 644 "$out/tls.key" # read by the unprivileged nginx workers; the key lives for one job

openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out "$out/jwt.pem" 2>/dev/null
openssl pkey -in "$out/jwt.pem" -pubout -out "$out/jwt.pub" 2>/dev/null
{
  echo "APP_ENCRYPTION_KEY=base64:$(openssl rand -base64 32)"
  echo "HMAC_SECRET_KEY=base64:$(openssl rand -base64 32)"
  echo "SETUP_BOOTSTRAP_TOKEN=$(openssl rand -hex 32)"
  echo "JWT_PRIVATE_KEY=\"$(awk '{printf "%s\\n", $0}' "$out/jwt.pem")\""
  echo "JWT_PUBLIC_KEY=\"$(awk '{printf "%s\\n", $0}' "$out/jwt.pub")\""
} > "$out/auth.env"
rm -f "$out/jwt.pem" "$out/jwt.pub"
echo "✓ job CA, TLS leaf and auth secrets in tests/conformance/.run/"
