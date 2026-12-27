#!/usr/bin/env bash
# =============================================================================
#  maintainerd-auth: local setup from the published Docker Hub image.
#
#  This one file is all you need, no git clone and no build:
#
#    mkdir maintainerd-auth && cd maintainerd-auth
#    curl -fsSLO https://raw.githubusercontent.com/maintainerd/maintainerd-auth/main/examples/quickstart/setup.sh
#    bash setup.sh
#
#  It downloads the compose file, sample settings and nginx config next to it,
#  generates your keys and a self-signed TLS certificate with openssl (nothing
#  leaves your machine), adds the .local hostnames to /etc/hosts (asks for sudo),
#  then pulls xreyc/maintainerd-auth and starts it.
#
#  Safe to run again: it keeps your files, keys and data, and pulls the newest
#  image of the tag in docker-compose.yml.
#
#    bash setup.sh --no-start    prepare everything, start nothing
# =============================================================================
set -euo pipefail

BASE_URL="${QUICKSTART_URL:-https://raw.githubusercontent.com/maintainerd/maintainerd-auth/main/examples/quickstart}"
ENV_FILE=.env
CERT_DIR=certs
HOSTS="console.auth.maintainerd.local identity.auth.maintainerd.local console-api.auth.maintainerd.local identity-api.auth.maintainerd.local"
WIZARD=https://console.auth.maintainerd.local/setup/tenant

fail() { echo "✗ $*" >&2; exit 1; }

START=yes
case "${1:-}" in
  "") ;;
  --no-start) START=no ;;
  *) fail "Unknown option: $1 (the only option is --no-start)" ;;
esac

command -v curl >/dev/null || fail "curl is required"
command -v openssl >/dev/null || fail "openssl is required"
if [ "$START" = yes ]; then
  docker compose version >/dev/null 2>&1 || fail "Docker with Compose v2 is required: https://docs.docker.com/get-docker/"
  docker info >/dev/null 2>&1 || fail "Docker is not running, or your user may not use it"
fi

# 1) The files of the stack. One that is already here is yours: never replaced.
for f in docker-compose.yml .env.example nginx.conf; do
  if [ ! -f "$f" ]; then
    curl -fsSL "$BASE_URL/$f" -o "$f.part" || fail "Could not download $BASE_URL/$f"
    mv "$f.part" "$f"
    echo "✓ Downloaded $f"
  fi
done
[ -f "$ENV_FILE" ] || cp .env.example "$ENV_FILE"

# 2) App secrets: RSA JWT keypair + encryption + HMAC keys, appended to .env.
if grep -q '^JWT_PRIVATE_KEY=' "$ENV_FILE"; then
  echo "• Secrets already in $ENV_FILE, kept."
else
  tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
  openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out "$tmp/jwt_private.pem" 2>/dev/null
  openssl pkey -in "$tmp/jwt_private.pem" -pubout -out "$tmp/jwt_public.pem" 2>/dev/null
  {
    echo ""
    echo "# --- generated locally by setup.sh: KEEP SECRET, do not commit ---"
    echo "APP_ENCRYPTION_KEY=base64:$(openssl rand -base64 32)"
    echo "HMAC_SECRET_KEY=base64:$(openssl rand -base64 32)"
    echo "JWT_PRIVATE_KEY=\"$(awk '{printf "%s\\n", $0}' "$tmp/jwt_private.pem")\""
    echo "JWT_PUBLIC_KEY=\"$(awk '{printf "%s\\n", $0}' "$tmp/jwt_public.pem")\""
  } >> "$ENV_FILE"
  echo "✓ Generated your keys in $ENV_FILE"
fi
# The container reads the mounted file as its own non-root user.
chmod a+r "$ENV_FILE"

# 3) Self-signed TLS cert covering the four .local hostnames.
mkdir -p "$CERT_DIR"
if [ -f "$CERT_DIR/auth.maintainerd.local.crt" ]; then
  echo "• TLS certificate already in $CERT_DIR/, kept."
else
  openssl req -x509 -newkey rsa:2048 -nodes -days 825 \
    -keyout "$CERT_DIR/auth.maintainerd.local.key" \
    -out    "$CERT_DIR/auth.maintainerd.local.crt" \
    -subj "/CN=auth.maintainerd.local" \
    -addext "subjectAltName=DNS:console.auth.maintainerd.local,DNS:identity.auth.maintainerd.local,DNS:console-api.auth.maintainerd.local,DNS:identity-api.auth.maintainerd.local,DNS:*.console.auth.maintainerd.local,DNS:*.identity.auth.maintainerd.local" \
    2>/dev/null
  echo "✓ Generated a self-signed TLS certificate in $CERT_DIR/"
fi

# 4) The hostnames, on this machine only.
missing=""
for h in $HOSTS; do
  grep -qE "^[^#]*[[:space:]]${h//./\\.}([[:space:]]|\$)" /etc/hosts || missing="$missing $h"
done
if [ -z "$missing" ]; then
  echo "• Hostnames already in /etc/hosts."
else
  echo "→ Adding to /etc/hosts:  127.0.0.1$missing"
  if [ "$(id -u)" = 0 ]; then
    echo "127.0.0.1$missing" >> /etc/hosts
  elif ! echo "127.0.0.1$missing" | sudo tee -a /etc/hosts >/dev/null; then
    echo "! Not added. Add that line to /etc/hosts yourself."
  fi
fi

if [ "$START" = no ]; then
  echo ""
  echo "Ready. Start it with:  docker compose up -d"
  exit 0
fi

# 5) Pull the released image and start.
docker compose pull
# A container whose port was taken stays behind without its network, and starting
# it again later leaves it unreachable: remove it, so the next run makes a new one.
docker compose up -d || { docker compose rm -sf nginx >/dev/null 2>&1; fail "Could not start, see the message above. If port 80 or 443 is in use, stop the program that uses it, then run this again."; }
printf "Waiting for maintainerd-auth"
for _ in $(seq 1 60); do
  if curl -fsSk --max-time 5 --resolve identity-api.auth.maintainerd.local:443:127.0.0.1 \
    https://identity-api.auth.maintainerd.local/.well-known/openid-configuration >/dev/null 2>&1; then
    echo ""
    echo "✓ Running. Create your first tenant and admin here:"
    echo ""
    echo "    $WIZARD"
    echo ""
    echo "  Your browser warns once about the self-signed certificate; accept it."
    exit 0
  fi
  printf "."
  sleep 2
done
echo ""
fail "It did not become ready. See why with:  docker compose logs auth"
