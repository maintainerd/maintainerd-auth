# Reference production topology

The smallest production layout for one maintainerd-auth deployment, which the public demo (`maintainerd-demo`) follows. [Production Edge & Security Hardening](edge-and-security-hardening.md) has the proxy settings in detail. This page says what goes where.

```
                internet
                   │  TLS (443)
            ┌──────┴──────┐
            │ public edge │  Caddy / nginx / LB
            └──────┬──────┘
   identity-api.<base> ─────────► :8081  data plane: OIDC issuer, /.well-known, /api
   identity.<base>, *.identity.<base> ► :3001  hosted login (identity SPA)

            ┌──────────────┐
  VPN ──────│ private edge │
            └──────┬───────┘
   console.<base>, *.console.<base> ► :3000  console SPA, with the control API at /api (same origin)

   :8080  control plane      never on any edge; the console reaches it in-process
   :8082  metrics / probes   scraped internally
   :50051 gRPC (mTLS)        service mesh only, when enabled
```

## Rules

| Item | Production value | Why |
|---|---|---|
| `APP_ENV` | `production` (also the default when unset) | Enforces HSTS, DB TLS, gRPC TLS and hardened secret stores; refuses `COOKIE_SECURE=false` and `TRUST_ALL_PROXIES` |
| `APP_PUBLIC_HOSTNAME` | `https://identity-api.<base>` | The OIDC issuer. Every token's `iss` and the discovery `issuer` |
| `APP_FRONTEND_IDENTITY_HOSTNAME` | `https://identity.<base>` | System tenant's login host. Tenant `acme` logs in at `https://acme.identity.<base>` |
| `APP_FRONTEND_CONSOLE_HOSTNAME` | `https://console.<base>` | Console host |
| `APP_PRIVATE_HOSTNAME` | the control plane's private URL | Required: auth builds links with it. It does not need a public DNS record or edge route |
| Proxy trust | `TRUSTED_PROXY_CIDRS=<edge's address range>` | Never `TRUST_ALL_PROXIES` (startup fails with it in production). Behind one proxy on a compose network, name that network's subnet |
| Forwarded headers | edge sends `Host`, `X-Forwarded-Proto`, `X-Forwarded-For` | Cookies, the issuer and rate limits depend on them |
| Database | `DB_SSLMODE=verify-full` (`require` is accepted with a warning) | `disable`/`allow`/`prefer` are refused in production |
| TLS for tenant hosts | wildcard certificates for `*.identity.<base>` (and `*.console.<base>`) | ACME issues wildcards only through DNS-01 |
| Host ports | none on the auth container | Only the edges reach it, over the container network |

Things that must **not** happen:

- A public site that proxies to `:8080`. The control plane manages tenants, users, clients, signing keys and dynamic registration. Keep it reachable only from the private edge and the console process.
- The console host on the public edge. The console serves the control API same-origin at `/api/`, so a public console host is a public control plane, protected by application login alone.
- `APP_ENV=development` on a real domain. It turns off HSTS and the TLS requirements above.

## Checks

The demo's deploy workflow fails a deploy on these, and any production repo can copy the same check:

```sh
! grep -Eq '^APP_ENV=development|^TRUST_ALL_PROXIES=true|^DB_SSLMODE=disable' .env
! grep -Eq 'reverse_proxy[[:space:]]+auth:8080' Caddyfile
```

After a deploy:

```sh
curl -s https://identity-api.<base>/.well-known/openid-configuration | jq -r .issuer   # = APP_PUBLIC_HOSTNAME
curl -sI https://identity-api.<base>/ | grep -i strict-transport-security             # HSTS is on
```

## The public demo

`maintainerd-demo` follows this page with one deliberate exception: the console (`console.auth.maintainerd.dev`) is on the public edge so visitors can try it, which also makes its same-origin control API public. Do not copy that part. Put the console behind a VPN or an IP allow-list (Caddy `remote_ip`, nginx `allow`/`deny`).

## See also

- [Production Edge & Security Hardening](edge-and-security-hardening.md): proxy buffers, forwarded headers, timeouts, container security
- [Integrating an external app](../integration.md): what an app needs from this topology
- [Environment variables](../contributing/environment-variables.md)
