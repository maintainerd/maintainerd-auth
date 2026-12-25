# PLT-040: The console and identity origins send no HSTS in production, serve `/config.js` without `nosniff`, and their CSP allows images from any HTTPS origin and inline styles

| Field | Value |
|---|---|
| Status | ✅ Done (style-src keeps 'unsafe-inline' by decision, see Fix 2026-12-26) |
| Type | Security hardening |
| Severity | Medium |
| Confidence | Confirmed — ZAP baseline against the release image in production mode (TST-024, Fix 2026-12-07) |
| Mode | Both |
| Component | `internal/webui/webui.go` (`setStaticSecurityHeaders`, the `/config.js` handler) |
| Standard | RFC 6797 (HSTS); OWASP ASVS 4.0.3 V14.4.3 (CSP), V14.4.4 (`nosniff`), V14.4.5 (HSTS); ZAP rules 10035, 10021, 10055 |
| Found | Nightly ZAP baseline, 2026-12-07 |

## Summary
The two SPA servers in the release image (console :3000, hosted login :3001) set their own headers (`setStaticSecurityHeaders`). With `APP_ENV=production`:
1. **No `Strict-Transport-Security`** on any SPA response (ZAP 10035, "systemic"), while the API planes send it (`security_middleware.go:54`). The hosted login page is the one a downgrade attack targets.
2. **`/config.js` has no `X-Content-Type-Options: nosniff`** (ZAP 10021); the handler bypasses `setStaticSecurityHeaders`.
3. **CSP `img-src 'self' data: blob: https:`** allows images from any HTTPS origin (ZAP 10055-4, Medium). With `connect-src 'self'` and `script-src 'self'` this is not a script vector, but an injected `<img>` (e.g. through branding HTML or a markdown field) can beacon to any host.
4. **CSP `style-src 'self' 'unsafe-inline'`** (ZAP 10055-6, Medium) allows injected inline styles (CSS exfiltration and UI redress).

Items 3–4 may be needed today (tenant logos on other hosts; inline styles from UI libraries). If so, the decision and its limits belong in the ticket; otherwise narrow them.

## Evidence
ZAP 2.17.1 baseline, `https://console.stack.test/` and `https://identity.stack.test/` on the CI stack (`tests/load/stack`), 2026-12-07: Medium 10055-4 and 10055-6 on `/`, `/robots.txt`, `/sitemap.xml`; Low 10035 on every response including `/`, `/config.js`, `/logo.svg`; Low 10021 on `/config.js`. Header: `default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob: https:; font-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'`. The two Medium alerts are in `.zap/known-alerts.tsv` under this ticket, so the nightly gate passes until the fix deletes them.

## Recommended fix
- Send `Strict-Transport-Security: max-age=31536000; includeSubDomains` from the SPA servers in production, as the API middleware does.
- Set `nosniff` (and the rest of `setStaticSecurityHeaders`) on `/config.js`.
- `img-src`: `'self' data: blob:` plus the configured asset/CDN origins (branding storage) instead of `https:`.
- `style-src`: drop `'unsafe-inline'` if the built SPAs allow it (Vite emits files; check runtime style injection), otherwise record why it stays.

## Acceptance criteria
- [x] ZAP baseline on both origins reports no 10035 and no 10021.
- [x] 10055-4 and 10055-6: recorded decisions (2026-12-17 and 2026-12-26); their lines stay in `.zap/known-alerts.tsv`.

## Tests to add
- `internal/webui/webui_test.go`: HSTS present in production on `/`, assets and `/config.js`; `nosniff` on `/config.js`; CSP value.

## Related
TST-024 (cases 1–2), PLT-027 (release image).

## Fix 2026-12-17
- `internal/webui/webui.go`: `setStaticSecurityHeaders` sends `Strict-Transport-Security: max-age=31536000; includeSubDomains` when `APP_ENV=production`, and `/config.js` now goes through it (so it gets `nosniff` too).
- `img-src` is `'self' data: blob:` plus the https sources in the new `WEBUI_IMG_SRC_ORIGINS` (the bare `https:` or specific https origins; anything else is dropped). Lead decision (owner rule: industry standard): the default is `https:`, so an off-platform tenant `logo_url` or a client `logo_uri` on the consent screen keeps rendering, as in Auth0 and Keycloak. Operators who want the strict policy list specific origins, or set it to `none` for uploaded (same-origin) logos only. The two 10055-4 lines stay in `.zap/known-alerts.tsv` for the default.
- `style-src 'unsafe-inline'` stays: the shell's loading screen sets an inline `style` attribute and the UI libraries set styles at runtime. Removing it needs a nonce or hash pass over both apps; left open.
- `.zap/known-alerts.tsv`: the two 10055-4 lines are deleted; the two 10055-6 lines stay.
- Tests: `TestSPA_HSTSAndNosniffOnEveryResponse`, `TestSPA_CSPImgSrc` (`internal/webui/webui_test.go`).
- Not run: the ZAP baseline against the release image.

## Fix 2026-12-26

- The baseline scan of run 51788682303 (2026-12-25) passes 10035 (HSTS) and 10021 (`nosniff`) on both SPA origins.
- **Decision: `style-src` keeps `'unsafe-inline'`.** `react-toastify` adds its stylesheet to the page at runtime without a nonce, and the email-template preview is an `srcdoc` iframe, which inherits the page's policy: without inline styles the preview of every template would be unstyled. A nonce would solve neither. `script-src 'self'` has no inline exception, so an injected style cannot run code. Revisit if both are replaced. The two 10055-6 lines stay in `.zap/known-alerts.tsv` with this ticket.
