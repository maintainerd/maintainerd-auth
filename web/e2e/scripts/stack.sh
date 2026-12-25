#!/usr/bin/env bash
# Boots the real stack the Playwright suite drives: the all-in-one binary
# (backend + both SPAs embedded, as the release image) against Postgres 17 and
# Redis 7, configured the way tests/integration/harness configures the Go e2e
# tier (APP_ENV=development, throwaway keys, loopback proxy trusted), behind a
# TLS edge as in examples/quickstart.
#
#   web/e2e/scripts/stack.sh build   # build both SPAs and the embedassets binary
#   web/e2e/scripts/stack.sh run     # run the binary in the foreground
#   web/e2e/scripts/stack.sh tls     # run the TLS edge in the foreground
#
# Browser origins: console https://console.e2e.localhost:4000, identity
# https://identity.e2e.localhost:4001, a stand-in relying party
# https://rp.e2e.localhost:4002. Separate hosts, as in production: cookies
# ignore ports, so two ports on one host would share one session jar. One parent
# domain with the issuer keeps the system clients first-party (ADR 0001).
# Chromium resolves *.localhost to loopback by itself.
#
# Postgres and Redis come from the environment (CI service containers, or local
# ones): DB_HOST/DB_PORT/DB_USER/DB_PASSWORD/DB_NAME and REDIS_ADDR. The
# database must be empty: global-setup.ts runs first-run setup.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../../.." && pwd)"
BIN="${E2E_BIN:-$ROOT/web/e2e/.stack/auth}"
KEYS="$(dirname "$BIN")/keys"

case "${1:-}" in
build)
  for app in console identity; do
    (cd "$ROOT/web/$app" && npm run build)
    rm -rf "$ROOT/internal/webui/$app"
    cp -r "$ROOT/web/$app/dist" "$ROOT/internal/webui/$app"
  done
  mkdir -p "$(dirname "$BIN")"
  (cd "$ROOT" && go build -tags embedassets -o "$BIN" ./cmd/server)
  ;;
run)
  mkdir -p "$KEYS"
  [ -f "$KEYS/jwt.pem" ] || openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out "$KEYS/jwt.pem" 2>/dev/null
  openssl pkey -in "$KEYS/jwt.pem" -pubout -out "$KEYS/jwt.pub" 2>/dev/null
  # Throwaway per-run values; nothing here is a real secret.
  export JWT_PRIVATE_KEY="$(cat "$KEYS/jwt.pem")"
  export JWT_PUBLIC_KEY="$(cat "$KEYS/jwt.pub")"
  export APP_ENCRYPTION_KEY="${APP_ENCRYPTION_KEY:-$(openssl rand -hex 16)}"
  export HMAC_SECRET_KEY="${HMAC_SECRET_KEY:-$(openssl rand -hex 32)}"
  export SETUP_BOOTSTRAP_TOKEN="${SETUP_BOOTSTRAP_TOKEN:?SETUP_BOOTSTRAP_TOKEN must be set (playwright.config.ts sets it)}"
  export APP_ENV=development LOG_LEVEL="${LOG_LEVEL:-warn}" TRUSTED_PROXY_CIDRS="127.0.0.1/32,::1/128"
  export APP_PUBLIC_HOSTNAME=http://api.e2e.localhost:8081 APP_PRIVATE_HOSTNAME=http://localhost:8080
  export APP_FRONTEND_CONSOLE_HOSTNAME=https://console.e2e.localhost:4000
  export APP_FRONTEND_IDENTITY_HOSTNAME=https://identity.e2e.localhost:4001
  export DB_HOST="${DB_HOST:-127.0.0.1}" DB_PORT="${DB_PORT:-5432}" DB_USER="${DB_USER:-maintainerd}"
  export DB_PASSWORD="${DB_PASSWORD:-maintainerd}" DB_NAME="${DB_NAME:-maintainerd}" DB_SSLMODE=disable
  export REDIS_ADDR="${REDIS_ADDR:-127.0.0.1:6379}"
  # Passkeys: the id must cover the identity host; the default is the API host.
  export WEBAUTHN_RP_ID=e2e.localhost
  # SMS: no provider is configured, so the development build logs each login
  # OTP it could not deliver (MAINTAINERD_DEV_LOG_OTP, development only); the
  # SMS spec reads the code from this log as a developer would (lib/sms.ts).
  export MAINTAINERD_DEV_LOG_OTP=true
  cd "$(dirname "$BIN")" # no stray .env from the repo root
  : > server.log
  exec "$BIN" > >(tee -a server.log)
  ;;
tls)
  mkdir -p "$KEYS"
  [ -f "$KEYS/tls.pem" ] || openssl req -x509 -newkey rsa:2048 -nodes -days 7 -subj /CN=localhost \
    -addext "subjectAltName=DNS:localhost,DNS:*.localhost,DNS:*.e2e.localhost" \
    -keyout "$KEYS/tls.key" -out "$KEYS/tls.pem" 2>/dev/null
  exec node "$ROOT/web/e2e/scripts/tls-proxy.mjs" "$KEYS/tls.pem" "$KEYS/tls.key" 4000:3000 4001:3001 4002:rp
  ;;
*)
  echo "usage: $0 build|run|tls" >&2
  exit 2
  ;;
esac
