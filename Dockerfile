# =============================================================================
# maintainerd-auth — all-in-one production image (single binary)
#
# Bundles the whole AUTH product in one image: the Go backend with the two SPAs
# (admin console + hosted identity) COMPILED INTO the binary via go:embed. The
# Go process serves each SPA on its own port with its API mounted same-origin
# in-process — no nginx, no process supervisor. One pull, one process.
#
#   :8080  backend control plane (management API)
#   :8081  backend data plane    (OAuth2/OIDC, public API)
#   :3000  admin console SPA      (control plane at /api, data plane at /public-api)
#   :3001  hosted identity SPA    (data plane at /api + /.well-known)
#
# Databases (Postgres/Redis/RabbitMQ) are NOT in this image — provide them via
# your platform. Local development does NOT use this image: it runs the three
# apps in hot-reload mode via the maintainerd-dev repo.
# =============================================================================

# --- Stage 1: install the web workspace (web/) ---
# The two SPAs and the @maintainerd/auth-platform package they share are one
# npm workspace with one lockfile (ARC-017), so the install runs once at web/.
# SPA output is architecture-independent, so build on BUILDPLATFORM (never under
# QEMU emulation for arm64 — npm/vite under emulation is slow and OOM-prone).
FROM --platform=$BUILDPLATFORM node:22-alpine@sha256:c610fcdfb1d5b4740dd70c284ed3cb16bb857e0f7166196e36a5501df7a3aa32 AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
COPY web/platform/package.json ./platform/
COPY web/console/package.json ./console/
COPY web/identity/package.json ./identity/
RUN npm ci --ignore-scripts
COPY web/platform/ ./platform/

# --- Stage 2: build the admin console SPA ---
FROM web AS console
COPY web/console/ ./console/
RUN npm run build --workspace console

# --- Stage 3: build the hosted identity SPA ---
FROM web AS identity
COPY web/identity/ ./identity/
RUN npm run build --workspace identity

# --- Stage 4: build the Go backend with the SPAs embedded ---
# Build on the native BUILDPLATFORM and cross-compile via GOOS/GOARCH so multi-arch
# builds never run this stage under QEMU emulation. The `embedassets` build tag
# turns on the go:embed of the two dist trees copied in below.
FROM --platform=$BUILDPLATFORM golang:1.26.12-alpine@sha256:d34389256c71ba781b9caf896befc399bc5327885fe91de8d3edf449a6c04b2c AS backend
# Build with the digest-pinned toolchain above, never a downloaded one. The
# image's Go must stay >= go.mod's `go` line or this stage fails (PLT-027).
ENV GOTOOLCHAIN=local

RUN apk add --no-cache git ca-certificates
WORKDIR /app
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev

COPY go.mod go.sum ./
# The generated stubs are a nested module that go.mod replaces with ./api (ECO-040).
COPY api/go.mod api/go.sum ./api/
RUN go mod download
COPY . .

# Bake each SPA's built output into the embed dirs the `embedassets` tag reads.
COPY --from=console  /web/console/dist   ./internal/webui/console
COPY --from=identity /web/identity/dist  ./internal/webui/identity

RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build \
    -tags embedassets \
    -trimpath -ldflags="-s -w -X github.com/maintainerd/maintainerd-auth/internal/platform/config.AppVersion=$VERSION" \
    -o /auth ./cmd/server

# --- Stage 5: runtime (just the single binary) ---
# Distroless static: CA certificates, tzdata and a nonroot user (65532), no
# shell or package manager (PLT-027).
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab

ARG VERSION=dev
LABEL org.opencontainers.image.title="maintainerd-auth" \
      org.opencontainers.image.description="All-in-one maintainerd auth stack (backend + console + identity), single binary" \
      org.opencontainers.image.version="$VERSION" \
      org.opencontainers.image.source="https://github.com/maintainerd/maintainerd-auth"

COPY --from=backend /auth /usr/local/bin/auth

# 3000 (console) + 3001 (identity) are the browser-facing ports to publish.
# 8081 (public data plane) is published where the OIDC issuer must resolve.
# 8080 (control plane) and 8082 (management: /metrics + health) should stay
# INTERNAL — firewall them; the console reaches the control plane same-origin
# through the console server, so neither needs public exposure.
EXPOSE 8080 8081 8082 3000 3001

# Generous start-period: the backend runs schema migrations in-process at boot.
# The probe is built in (`auth healthcheck`): the image has no curl.
HEALTHCHECK --interval=30s --timeout=5s --start-period=60s --retries=5 \
    CMD ["/usr/local/bin/auth", "healthcheck"]

USER nonroot:nonroot

# The server reads .env from its working directory, and deployments mount it at
# /.env (examples/quickstart). The base image's own directory is /home/nonroot.
WORKDIR /

# The backend is PID 1 and spawns no children, so no init is needed: on SIGTERM
# it turns readiness to 503, waits SHUTDOWN_DELAY_SECONDS, drains the HTTP
# servers (30s) and the gRPC server (25s), stops every background worker and
# waits for it (30s), then exits.
ENTRYPOINT ["/usr/local/bin/auth"]
