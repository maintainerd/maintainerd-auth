# IDP-033: Any holder of `user:read` in any tenant can fetch any tenant's profile pictures by profile UUID

> 🔁 **Duplicate of [TEN-018](../04-tenancy-clients-setup/TEN-018-profile-picture-readable-across-tenants.md)** (lead review 2026-10-15). Fix and track on TEN-018; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | 🔁 Duplicate of [TEN-018](../04-tenancy-clients-setup/TEN-018-profile-picture-readable-across-tenants.md) |
| Type | Security |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/user/handler_profile_picture.go` (`GetPicture`), `internal/user/service_profile_picture.go` |
| Standard | OWASP API1:2023 (BOLA) / ASVS V4.2.1 |

## Summary
`GET /profiles/{profile_uuid}/picture` lets the owner read their own avatar and lets "a caller who administers users" read anyone's. The admin bypass checks only that the caller holds `user:read` — in *their* tenant — and then loads the picture by profile UUID with no tenant predicate. An admin of tenant A can therefore read avatars of tenant B's users if they learn a profile UUID (UUIDs appear in profile URLs, exports and API responses shared with integrations).

## Evidence
`internal/user/handler_profile_picture.go:139-150, 162`
```go
if !middleware.UserHasPermission(auth.User, userReadPermission) {
	if err := h.profileService.EnsureProfileOwnedBy(r.Context(), profileUUID, auth.User.UserID); err != nil {
		resp.Error(w, http.StatusNotFound, "Profile picture not found")
		return
	}
}
...
picture, err := h.profileService.GetProfilePicture(r.Context(), profileUUID)
```
Mounted on both surfaces (`internal/user/routes.go` `ProfileSelfReadRoute` and `ProfileRoute`).

## Impact / failure scenario
Cross-tenant disclosure of biometric-adjacent personal data (face photos) given a UUID; low likelihood because UUIDs are unguessable.

## Root cause
The admin bypass reuses a tenant-local permission without a tenant check on the resource.

## Recommended fix
When bypassing the owner check, require that the profile's user belongs to `auth.Tenant.TenantID` (e.g. `EnsureProfileInTenant(profileUUID, tenantID)`), returning 404 otherwise.

## Acceptance criteria
- [ ] A `user:read` admin of tenant A gets 404 for a tenant-B profile picture.

## Tests to add
- `handler_profile_picture_test.go`: admin of tenant A, profile of tenant B → 404; same tenant → 200.

## Related
- 🔁 Duplicate of TEN-018 (area 04).
- IDP-002 (gRPC profile RPCs ignore tenant).
