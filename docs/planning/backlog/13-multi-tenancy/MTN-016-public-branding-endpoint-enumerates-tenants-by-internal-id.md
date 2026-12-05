# MTN-016: The public branding endpoint takes the internal tenant id, so anyone can enumerate every tenant's branding (company name, URLs, metadata) by counting from 1

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/branding/handler_branding.go` (`GetPublic`), `internal/branding/routes.go` (`BrandingPublicRoute`), `internal/server/router.go` (public router) |
| Standard | MTN-001 item 7 (no enumeration of tenants), RFC 9068 least disclosure (the internal PK is deliberately kept out of tokens) |
| Found | Multi-tenancy review 2026-12-03 |

## Summary
`GET /api/v1/public/branding?tenant_id=<n>` on the public port parses `tenant_id` as the **internal bigint primary key** and returns that tenant's active branding:
- company name and logo URL;
- support, privacy and terms URLs;
- the metadata JSON;
- the branding UUID and timestamps.

Tenant ids are sequential, so a loop over 1..N lists every customer on the platform, including suspended and inactive ones. Neither first-party frontend calls this variant; they get branding from the host bootstrap (`GET /tenant?domain=`). The rest of the design keeps the internal PK private: tokens carry the UUID for that reason.

## Evidence
`internal/branding/handler_branding.go:113-122`:
```go
func (h *BrandingHandler) GetPublic(w http.ResponseWriter, r *http.Request) {
	tenantID := int64(0)
	if v := r.URL.Query().Get("tenant_id"); v != "" {
		if tid, err := strconv.ParseInt(v, 10, 64); err == nil {
```
- Mounted unauthenticated on the public port: `internal/branding/routes.go:40` and `internal/server/router.go:332`.
- No status filter: `branding/service_branding.go:335-337` → `Get` → `FindActive(tenantID)`.
- Frontends use only `/public/branding/{uuid}/logo`: `web/console/src/utils/branding.ts:6-11`, `web/identity/src/utils/branding.ts:36-41`.

## Impact
An anonymous caller can list every tenant's organisation name and contact URLs, and from the absence of a tenant id learn which tenants were deleted. Customer lists of a SaaS IdP are confidential. Keycloak and Cognito do not expose an enumerable realm or pool index publicly.

## Root cause
A legacy public endpoint kept an internal-id selector after the bootstrap response took over its job.

## Recommended fix
Remove the `GET /public/branding` route, keeping `/public/branding/{branding_id}/logo`. If a non-bootstrap caller needs it, select by the request host (trusted resolution) or by a public `client_id`, never by a numeric id, and return only `toBrandingPublic` fields. Return 404 for a tenant that is not `active`, as the status gate does.

Preserves: the logo route, the bootstrap branding, and client-attached themes.

## Acceptance criteria
- [ ] No public endpoint accepts an internal tenant id.
- [ ] The identity and console apps still render branding.

## Tests to add
- Router test: `GET /api/v1/public/branding?tenant_id=1` → 404 (route gone) or 400.
- Arch or grep test: no public handler parses `tenant_id` with `strconv.ParseInt`.

## Related
TEN-025, MTN-005 (R1: no tenant selector in request parameters).

## Fix 2026-12-03
Commit `875841c9`. Removed `GET /api/v1/public/branding?tenant_id=<internal id>` and `BrandingHandler.GetPublic`. Nothing called it: the identity and console apps (`web/identity`, `web/console`) and the other repos get branding by public identifier from the tenant bootstrap (`GET /tenant?domain=<host>`) and `GET /tenant/{name}`, which already serve it; the frontends use only `/public/branding/{uuid}/logo`, which stays. No frontend change needed. `BrandingService.GetPublic` stays (the bootstrap uses it).
- Test (fails without the fix): `TestPublicRouterHasNoInternalTenantIDBrandingLookup`. OpenAPI spec, `docs/features/branding-and-templates.md` and the route golden updated.
- Not changed: `/tenant/{name}` and the bootstrap return branding for non-active tenants too (pre-existing; by slug, not enumerable by counting).
