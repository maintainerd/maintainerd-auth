# TEN-021: IP restriction rule validation does not match the schema or the matcher: `whitelist`/`blacklist` pass validation and then fail in the database with 500, while CIDR ranges and IPv6, which the column and the matcher support, are rejected

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/secpolicy/validation_ip_restriction_rule.go`, `internal/shared/constants.go`, `internal/platform/database/migration/055_create_ip_restriction_rules_table.go`, `internal/platform/middleware/ip_restriction.go` |
| Standard | — |

## Summary
The IP-rule DTOs accept four types (`allow`, `deny`, `whitelist`, `blacklist`) and only a single IPv4 address. The table was de-duplicated to `CHECK (type IN ('allow','deny'))` and stores `INET` (IPv4, IPv6 and CIDR), and the enforcement matcher handles CIDR. As a result:
- A `whitelist`/`blacklist` rule is accepted by validation, rejected by Postgres, and surfaced as a generic 500.
- An operator cannot express an office range (`203.0.113.0/24`) or any IPv6 rule, so allow-lists are impractical and IPv6 clients are never matched by deny rules.

## Evidence
`internal/secpolicy/validation_ip_restriction_rule.go:15-22`:
```go
validation.Field(&r.Type,
	validation.Required.Error("Type is required"),
	validation.In(shared.IPRuleTypeAllow, shared.IPRuleTypeDeny, shared.IPRuleTypeWhitelist, shared.IPRuleTypeBlacklist)...
validation.Field(&r.IPAddress,
	validation.Required.Error("IP address is required"),
	is.IPv4.Error("Invalid IPv4 address format"),
```
`migration/055_create_ip_restriction_rules_table.go:8-10,20,44-45` — "type enum deduped: dropped 'whitelist' (== 'allow') and 'blacklist' (== 'deny')", `ip_address INET`, `CHECK (type IN ('allow', 'deny'))`.

`internal/secpolicy/service_ip_restriction.go:134-151` — no normalization before `Create`. `internal/platform/response/response.go:197-200` maps the untyped check-violation to 500.

`internal/platform/middleware/ip_restriction.go:172-182` — `matchIP` supports CIDR via `net.ParseCIDR`. `:142-153` only knows `"allow"`/`"deny"`.

## Impact / failure scenario
Admins see 500s for valid-looking input, and cannot configure the ranged or IPv6 allow-lists the feature is meant for. A deny-only policy never blocks IPv6 clients (`ipAllowed` returns true when nothing matches).

## Root cause
The migration was simplified without updating the DTOs and constants.

## Recommended fix
- Accept only `allow`/`deny` (or map the legacy names to them in the service), and remove `IPRuleTypeWhitelist`/`IPRuleTypeBlacklist`.
- Validate `ip_address` with `net.ParseIP || net.ParseCIDR` (IPv4 and IPv6, CIDR), and normalize before storing.

## Acceptance criteria
- [ ] `type:"whitelist"` → 400 (or stored as `allow`); never 500.
- [ ] `ip_address:"203.0.113.0/24"` and `"2001:db8::/32"` are accepted and enforced.

## Tests to add
- Validation table tests for the accepted and rejected forms.
- Middleware test: an IPv6 client against an IPv6 CIDR allow rule.

## Related
TEN-001, TEN-008.

## Fix 2026-11-28
Commit 32a74c94. The IP-rule DTOs accept only `allow`/`deny` (matching `CHECK (type IN ('allow','deny'))`). `shared.IPRuleTypeWhitelist`/`IPRuleTypeBlacklist` are removed. `ip_address` is validated as an IPv4 or IPv6 address or CIDR range (`net.ParseIP || net.ParseCIDR`), which matches the INET column and the CIDR-aware matcher.
- Tests: `TestIPRestrictionRuleCreateRequestDto_Validate/legacy_whitelist/blacklist_types_rejected` and `/ipv6_and_CIDR_accepted`. Both fail without the fix.
- Console: not checked whether its form restricts to IPv4.
