# TEN-018: An admin with `user:read` in any tenant can fetch any other tenant's profile pictures by profile UUID

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/user/handler_profile_picture.go` (`GetPicture`), `internal/user/service_profile_picture.go` (`loadPictureRecord`) |
| Standard | OWASP ASVS 5.0 V8.2.2 (object-level authorization / IDOR), V8.4 (tenant isolation) |

## Summary
`GET …/profiles/{profile_uuid}/picture` serves a user's avatar. For an ordinary caller it checks that the profile belongs to them. A caller holding `user:read` skips that check entirely ("The admin console legitimately renders other people's avatars"), and the service then loads the profile and picture by UUID with no tenant filter. A tenant admin in tenant A can therefore fetch avatars of users in tenant B. Profile UUIDs are not secret once leaked through logs, URLs or shared links.

## Evidence
`internal/user/handler_profile_picture.go:139-150`:
```go
if !middleware.UserHasPermission(auth.User, userReadPermission) {
	if err := h.profileService.EnsureProfileOwnedBy(r.Context(), profileUUID, auth.User.UserID); err != nil {
		...
		resp.Error(w, http.StatusNotFound, "Profile picture not found")
		return
	}
}
```
`internal/user/service_profile_picture.go:218-235` — `s.profileRepo.FindByUUID(profileUUID)` (unscoped `BaseRepository` lookup), then picture by `profile.ProfileID`. `auth.Tenant` is never compared.

Mounted on both planes: `internal/user/routes.go:193` and `:281`.

## Impact / failure scenario
Cross-tenant disclosure of personal images (biometric-adjacent PII under GDPR) to any tenant's user administrators. Low severity because the UUID must be known.

## Root cause
The admin override replaces the ownership check rather than narrowing it to the admin's tenant.

## Recommended fix
For `user:read` holders, require that the profile's user belongs to `auth.Tenant.TenantID` (join `profiles → users.tenant_id`). Return 404 otherwise. Add the tenant predicate in `loadPictureRecord` itself (pass tenantID) so ETag and metadata lookups are scoped too.

## Acceptance criteria
- [ ] A `user:read` admin in tenant A gets 404 for a tenant-B profile picture, including on the `If-None-Match` path.
- [ ] Same-tenant admin access and self access are unchanged.

## Tests to add
- Handler test: admin from tenant A, profile from tenant B → 404.
- ETag path test with a cross-tenant UUID → 404 (no 304 oracle).

## Related
- 🔁 Duplicates merged into this ticket (lead review 2026-10-15): [IDP-033](../06-idp-users-privacy/IDP-033-profile-picture-readable-across-tenants.md)
IAM-001 (gRPC UserProfileService ignores tenant entirely; covers the gRPC profile RPCs). Users area owns `internal/user`. Ticketed here as part of this area's cross-tenant IDOR sweep.

## Fix 2026-11-28
Commit 06a3eea5. `GetPicture` (`internal/user/handler_profile_picture.go`): a `user:read` holder now passes `ProfileService.EnsureProfileInTenant(profileUUID, auth.Tenant.TenantID)`, which loads the profile's user and answers not-found unless `users.tenant_id` matches. Other tenants' avatars return 404. The owner check for everyone else is unchanged.
- Tests: `TestGetPictureAccessScope/a_user_administrator_cannot_fetch_another_tenant's_avatar` (fails without the fix), `TestProfileService_EnsureProfileInTenant`.
