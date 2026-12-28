export JWT_PRIVATE_KEY="$(cat /tmp/film/keys/jwt.pem)" JWT_PUBLIC_KEY="$(cat /tmp/film/keys/jwt.pub)"
export APP_ENCRYPTION_KEY=0123456789abcdef0123456789abcdef HMAC_SECRET_KEY=$(printf 'f%.0s' $(seq 64)) SETUP_BOOTSTRAP_TOKEN=film-setup-token
export APP_ENV=development LOG_LEVEL=info TRUSTED_PROXY_CIDRS=127.0.0.1/32
export APP_PUBLIC_HOSTNAME=https://identity-api.auth.maintainerd.local APP_PRIVATE_HOSTNAME=https://console-api.auth.maintainerd.local
export APP_FRONTEND_CONSOLE_HOSTNAME=https://console.auth.maintainerd.local APP_FRONTEND_IDENTITY_HOSTNAME=https://identity.auth.maintainerd.local
export DB_HOST=127.0.0.1 DB_PORT=5544 DB_USER=maintainerd DB_PASSWORD=x DB_NAME=qa DB_SSLMODE=disable REDIS_ADDR=127.0.0.1:6399 WEBAUTHN_RP_ID=auth.maintainerd.local
export SSL_CERT_FILE=/tmp/film/ngx/all.pem
export MAINTAINERD_DEV_LOG_OTP=true
cd /tmp/film/keys; exec /tmp/film/auth
