# UIX-274: The audit log's Resource filter lists 8 resource types; the log holds many more that cannot be filtered

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-AUD-09) |
| Mode | Both |
| Component | `web/console/src/pages/audit-log/components/AuditLogListing.tsx` (`RESOURCE_TYPES`) |
| Standard | A filter offers every value the list can hold |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-d/`), console Events, Audit logs, Monitoring and Workload identity lane |

## Summary
The filter options are a hard-coded list: user, client, role, policy, tenant, identity_provider, registration_flow, branding. The log also holds `event_route`, `tenant_event_type`, `workload_identity_federation`, `webhook_endpoint`, `email_template`, `sms_template`, `email_config`, `sms_config`, `tenant_setting`, `signing_key`, `session`, `profile`, `route` (the backstop's failures), `user_identity`, `user_consent`, `data_erasure_request` and others.

## Evidence
- Case C-AUD-09: the types in the newest 100 entries include `profile` and `route`, which the Resource filter does not offer.

## Impact / failure scenario
An admin investigating a webhook, a template, a signing key or a federation change cannot narrow the log to it; failures recorded by the backstop (`route`) cannot be isolated either.

## Recommended fix
Source the options from the server (a `GET /management-audit-log/resource-types`, or the distinct values the list already returns), or list every `resource_type` the recorder can write.

## Acceptance criteria
- [ ] Every resource type present in the log can be selected in the filter.
- [ ] Case C-AUD-09 passes without `knownBug`.

## Tests to add
- Console: a listing test with the server-provided options.
- Remove the `knownBug('UIX-274', …)` line from C-AUD-09.
