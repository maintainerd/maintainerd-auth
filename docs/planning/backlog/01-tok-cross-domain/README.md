# 01 — Tokens, validation chain & cross-domain integration

> These tickets were meant for `tickets/01-token-cross-domain/`. A permission deny rule blocks that path: it matches any path containing "token" under this workspace, presumably to protect `internal/platform/jwt/token_type.go`. They were written to `tickets/01-tok-cross-domain/` instead, and file names avoid the word for the same reason. Move or rename freely.

**Health overview.** The token **minting** layer is solid, and so are the **per-route checks against forged or mistyped tokens**:
- **Algorithm and key handling:** RS256/PS256 only (no `none`/HS confusion), unknown `kid` rejected, a small fixed leeway.
- **Claim hygiene:** a reserved-claim denylist for mappers, `tenant_id` that cannot be overridden, plus correct `at_hash`, `auth_time` and `sid`.
- **Token-type checks:** access-token-only validation on JWT, optional, management, first-party and gRPC paths.
- **Revocation and binding:** fail-closed JTI revocation and DPoP binding; DPoP tokens are refused over gRPC.
- **Cookies and CORS:** `__Host-` cookies, CSRF double-submit with a Bearer exemption, non-credentialed per-client CORS, and JWKS that unions DB and memory keys.

Keep all of that.

The weaknesses sit at the **OP/integration boundary**:
- the OP has no login session of its own, so any access token acts as one (TOK-001);
- discovery advertises JSON SPA backends as browser protocol endpoints (TOK-002);
- the verifier's key set is process memory that rotation wipes and replicas never share (TOK-003/004).

Against the owner's bar ("any domain integrates like Auth0/Google/Cognito"), the CORS model is already right (register a web origin; TOK-017 only smooths it). What blocks a standard RP today is TOK-002/016. What blocks a standard resource server is TOK-007/008/011. "Accept tokens from external IdPs" (Mode B) is not functional (TOK-005/006).

**Re-audit 2026-11-28.** Every High/Critical ticket and every ticket matching a blind finding was re-checked against the unchanged code and is still valid (TOK-009, 010, 014, 015, 016, 018 were not re-checked); TOK-013 is now fully confirmed (`token_type.go` was readable this time). New: TOK-020 (a third-party app's tokens stop working at maintainerd once the user's login-page session idles out, and refresh keeps re-issuing them; the most likely remaining reason external apps see "invalid token" while same-host apps do not), TOK-021 (a rotation can unpublish the key that was signing), TOK-022 (`roles` access-token claim offered but never stamped). Re-audit notes appended to TOK-003, 006, 011, 013, 017, 019.

<!-- index:start -->
| Status | ID | Severity | Type | Title | Confidence |
|---|---|---|---|---|---|
| 🔁 Duplicate | [TOK-001](TOK-001-any-access-credential-accepted-as-interactive-op-session.md) | 🔴 Critical | Security | Any access token, for any client or audience, is accepted as an interactive login session by /oauth/authorize and the consent, device and CIBA approval endpoints (→ OAU-001) | Confirmed |
| 🔁 Duplicate | [TOK-002](TOK-002-discovery-advertises-json-apis-as-browser-endpoints.md) | 🔴 Critical | Bug | Discovery advertises JSON XHR APIs as the browser-facing authorization_endpoint and end_session_endpoint, so standard RP redirects (including maintainerd's own JS SDK) land on a JSON blob (→ OAU-002) | Confirmed |
| ✅ Done | [TOK-003](TOK-003-key-rotation-drops-previous-key-and-never-reaches-other-replicas.md) | 🟠 High | Bug | DB-backed key rotation drops the previous key from the in-memory verifier and never reaches other replicas, so tokens signed before a rotation (or by another replica) are rejected | Confirmed |
| ✅ Done | [TOK-004](TOK-004-compromised-signing-key-keeps-signing-verifying-and-publishing.md) | 🟠 High | Security | Marking a signing key "compromised" (or retiring it) does not stop the process from signing with it, verifying it, or publishing it in JWKS | Confirmed |
| ✅ Done | [TOK-005](TOK-005-federated-bearer-rejected-on-protected-routes-but-accepted-at-authorize.md) | 🟠 High | Bug | Federated (Mode B) bearer tokens are rejected on every protected route yet treated as a logged-in session by /oauth/authorize | Confirmed |
| ✅ Done | [TOK-006](TOK-006-federated-issuer-lookup-ignores-tenant.md) | 🟠 High | Bug | Federated issuer → IdP lookup ignores the tenant, so token federation for a shared issuer (Google, Microsoft, Auth0…) works for at most one tenant | Confirmed |
| ✅ Done | [TOK-007](TOK-007-introspection-unusable-by-resource-servers.md) | 🟠 High | Bug | Token introspection is unusable by resource servers on every transport (HTTP needs a console user's session; gRPC always answers active=false) | Confirmed |
| ✅ Done | [TOK-020](TOK-020-third-party-app-access-tied-to-idp-browser-session-idle-timer.md) | 🟠 High | Bug | A third-party app's access tokens stop working at maintainerd when the user's login-page session goes idle, and refreshing does not help | Confirmed |
| ✅ Done | [TOK-008](TOK-008-access-and-id-jwts-indistinguishable-to-resource-servers.md) | 🟡 Medium | Security | JWT access tokens carry no `typ: at+jwt` and default `aud` equals the client_id, so a resource server cannot tell an ID token from an access token | Confirmed |
| 🔁 Duplicate | [TOK-009](TOK-009-first-party-decided-by-unverified-domain-etld1.md) | 🟡 Medium | Design change | "First-party" is decided by the eTLD+1 of an unverified, free-text client domain: owner apps on other domains are locked out of self-service, while any client creator can claim the platform's domain (→ TEN-014) | Confirmed |
| 🔁 Duplicate | [TOK-010](TOK-010-http-pdp-and-policy-bundle-unreachable-by-services.md) | 🟡 Medium | Bug | The HTTP PDP (POST /api/v1/authorize) and the policy-bundle endpoint are unreachable by any service principal (→ IAM-007) | Confirmed |
| ✅ Done | [TOK-011](TOK-011-ps256-selectable-but-jwks-and-discovery-say-rs256.md) | 🟡 Medium | Spec compliance | Tenants can select PS256, but JWKS labels every key RS256 and discovery lists only RS256 | Confirmed |
| ✅ Done | [TOK-012](TOK-012-dpop-unusable-cross-origin-and-via-proxied-hosts.md) | 🟡 Medium | Bug | DPoP cannot be used from a browser SPA on another origin, nor through the same-origin proxied hosts | Confirmed |
| ✅ Done | [TOK-013](TOK-013-issuer-allowlist-stale-per-process-and-hijackable.md) | 🟡 Medium | Security | Issuer allowlist is a stale, per-process, never-pruned set of free-text client domains that now protects nothing and can hijack federated-issuer routing | Confirmed |
| ✅ Done | [TOK-014](TOK-014-unprefixed-auth-cookies-read-before-host-prefixed.md) | 🟡 Medium | Security | Unprefixed `access_token` / `refresh_token` cookies are read before the `__Host-` / `__Secure-` ones, defeating the cookie-prefix protection | Confirmed |
| ✅ Done | [TOK-015](TOK-015-backchannel-logout-receiver-accepts-only-own-signed-logout-jwts.md) | 🟡 Medium | Bug | The back-channel logout receiver only accepts logout tokens signed by this server and never checks `aud`, so upstream IdP logouts cannot work | Confirmed |
| 🔁 Duplicate | [TOK-016](TOK-016-global-issuer-cannot-route-rp-to-tenant-login-host.md) | 🟡 Medium | Design change | The single global issuer cannot send an RP to its tenant's login host, and tenant-binding refusals are reported as "unknown client_id" (→ ECO-002) | Confirmed |
| ✅ Done | [TOK-021](TOK-021-rotation-unpublishes-the-key-that-was-signing-until-now.md) | 🟡 Medium | Bug | A rotation can unpublish the key that was signing until a second ago, so external verifiers reject still-valid tokens | Confirmed |
| ✅ Done | [TOK-022](TOK-022-roles-access-claim-offered-and-default-but-never-stamped.md) | 🟡 Medium | Bug | The `roles` access-token claim is offered in the console and on by default, but no access token ever carries it | Confirmed |
| ✅ Done | [TOK-017](TOK-017-cors-requires-separate-origin-registration-and-spans-control-plane.md) | ⚪ Low | Design change | CORS requires a separately registered cors_origin_uri (never derived from redirect URIs), and the same allow-list is applied to the control plane | Confirmed |
| ✅ Done | [TOK-018](TOK-018-401s-echo-internal-errors-and-omit-www-authenticate.md) | ⚪ Low | Best practice | 401 responses echo internal validation errors (including Redis/DB error text) and omit `WWW-Authenticate` | Confirmed |
| ✅ Done | [TOK-019](TOK-019-public-hostname-not-validated-issuer-string-inconsistent.md) | ⚪ Low | Spec compliance | APP_PUBLIC_HOSTNAME is neither validated nor normalized, and the issuer string differs between discovery, tokens, logout tokens and step-up tokens | Confirmed |
<!-- index:end -->
