# ECO-014: The JS SDK's "cookie" delivery mode is documented as XSS-immune with no tokens in the body, but the body still carries every token, and the mode cannot work for an app on another domain

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Docs · Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | maintainerd-sdk-javascript `src/oauth.ts`, `README.md`, `docs/browser-auth.md`; maintainerd-auth `internal/oauth/cookie_delivery.go`, `internal/platform/middleware/cors.go` |
| Standard | OAuth 2.0 for Browser-Based Apps (draft-ietf-oauth-browser-based-apps) §6.1 (BFF); Fetch spec CORS-with-credentials |

## Summary
The SDK advertises `tokenDelivery: 'cookie'` as "the most secure option": "auth … returns **no tokens in the body**. Your JavaScript never touches the tokens (immune to token theft via XSS)." In auth, `X-Token-Delivery: cookie` only **adds** `Set-Cookie` headers and then writes the original JSON body with all tokens. Separately, auth's CORS layer never emits `Access-Control-Allow-Credentials`, and the cookies are `__Host-` (host-only on the auth API host). For an SPA on `app.other-domain.com`, the browser discards the credentialed response, so the code exchange "fails", and the cookies would never be sent to the app's own API anyway. The mode only works same-origin behind a proxy, which the docs only hint at ("same-site").

## Evidence
`maintainerd-auth/internal/oauth/cookie_delivery.go:45-76`. Cookies are added and the full body still goes out:
```go
rec := &cookieDeliveryRecorder{ResponseWriter: w, status: http.StatusOK}
next(rec, r)
...
            cookie.SetAuthCookies(w, tokens)
...
w.WriteHeader(rec.status)
_, _ = w.Write(rec.body.Bytes()) // nosemgrep
```
`maintainerd-auth/internal/platform/middleware/cors.go:36-45,58-64` ("ONE TIER, NEVER CREDENTIALED … The reflected origin carries no Access-Control-Allow-Credentials").

`maintainerd-sdk-javascript/src/oauth.ts:145-158`. The mode uses `credentials: 'include'` cross-origin:
```ts
const res = await this.fetchFn(p.token_endpoint, { method: 'POST', credentials: 'include',
  headers: { ..., 'X-Token-Delivery': 'cookie' }, body: body.toString() })
if (!res.ok) throw new Error(`maintainerd: token exchange failed (${res.status})`)
```
`maintainerd-sdk-javascript/docs/browser-auth.md:122-127` ("returns **no tokens in the body**", "immune to token theft via XSS") and `README.md:85-90` ("The app never sees the tokens").

## Impact / failure scenario
- Integrators choose cookie mode for security and get a false guarantee. Injected script can call the token endpoint itself, or read the response of the SDK's own fetch, and receive the tokens.
- A cross-domain SPA that picks cookie mode fails at the callback with a CORS error ("TypeError: Failed to fetch"), which is the owner's "fighting CORS" experience.

## Root cause
Cookie delivery was built for the same-origin admin console and later exposed in the public SDK without documenting its preconditions or matching the server's actual behaviour.

## Recommended fix
- Server (area 01/02): when `X-Token-Delivery: cookie` is honoured, strip `access_token`/`refresh_token`/`id_token` from the body. Allow the mode only for first-party clients (`IsFirstPartyClient`) or same-origin requests.
- SDK: refuse `tokenDelivery: 'cookie'` when `token_endpoint`'s origin differs from `location.origin`, with an explanatory error. Rewrite the docs: cookie mode equals same-origin BFF only, and cross-domain SPAs must use bearer + in-memory storage (or a real BFF).
- Fix the README/docs security claims.

## Acceptance criteria
- [ ] In cookie mode the token response body contains no tokens.
- [ ] The SDK throws a clear configuration error for cross-origin cookie mode.
- [ ] The docs state the same-origin requirement prominently.

## Tests to add
- `cookie_delivery_test.go`: body tokens are stripped when cookies are set.
- `oauth.test.ts`: cross-origin cookie mode is rejected at construction.

## Related
ECO-016 (CORS), ECO-030 (bearer storage). Area 01 (cookies/CORS).

## Fix 2026-12-02 (SDK half)
Checked on auth main: `cookie_delivery.go` still writes the original body with every token, and CORS is still uncredentialed.
- JS `src/oauth.ts`: `new OAuthClient({ tokenDelivery: 'cookie' })` throws a configuration error naming both origins when the page's origin differs from the issuer's (skipped where there is no `window.location.origin`, e.g. Node).
- Docs (`README.md`, `docs/browser-auth.md`, `docs/security.md`): the "no tokens in the body" / "immune to XSS" / "most secure" claims are removed; cookie mode is documented as same-origin only, with the body caveat, and cross-domain SPAs are pointed at bearer + memory or a BFF.
- Test: `oauth.test.ts` `refuses cookie mode when the app is not on the issuer origin (ECO-014)`; it failed before the fix.
- Left open (auth, area 01/02): strip tokens from the body when cookies are set, and limit the mode to first-party clients.

## Fix 2026-11-28 (auth half)
Commit 92ef659e. `deliverAuthCookies` (`internal/oauth/cookie_delivery.go`) honours `X-Token-Delivery: cookie` only for a first-party client (`IsFirstPartyClient` on the client_id from the body or HTTP Basic). A third-party client could otherwise overwrite the IdP's own `__Host-` session cookies with its token; it now gets the usual body and no cookies. When the cookies are set, `access_token`, `id_token` and `refresh_token` are removed from the body (raw and `{data:{…}}` shapes). A nil resolver fails closed. The console and identity SPAs already ignore the body tokens (the console's in-memory id_token logout hint becomes null, which its code already tolerates).
- Tests: `TestDeliverAuthCookies` gains third-party, Basic-auth first-party, no-body-tokens and nil-resolver cases. They fail on the old code (overlay).
- CORS stays uncredentialed by design; cross-origin cookie mode stays unsupported (SDK half already refuses it).
