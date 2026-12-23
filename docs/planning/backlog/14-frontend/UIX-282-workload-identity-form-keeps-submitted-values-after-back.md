# UIX-282: The workload identity form shows the values just submitted when the browser goes Back to it

| Field | Value |
|---|---|
| Status | ✅ Done (#182) |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-WLI-75) |
| Mode | Both |
| Component | `web/console/src/pages/workload-identity/form/WorkloadIdentityAddOrUpdateForm.tsx` (react-hook-form state survives the route change; no `key`/reset on a fresh create) |
| Standard | UIX-239 (the policy form) — Back after a create shows an empty form, never a second submit of the old values |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-d/`), console Events, Audit logs, Monitoring and Workload identity lane |

## Summary
After a successful create the page navigates to the list. Pressing the browser Back returns to `/workload-identity/create` with the name, issuer, audience and pattern still filled in (and the client chosen). Submitting it again would create a duplicate (409 on the name, or a second federation under a new name).

## Evidence
- Case C-WLI-75: create a federation, press Back: no POST is sent, but the Name field holds the submitted name.

## Impact / failure scenario
A person who goes Back to check something finds a filled form that looks unsaved, and may submit it again.

## Recommended fix
Reset the form when the create route mounts (`key` on the form per navigation, or `reset()` in an effect keyed on `location.key`), as the policy form does after UIX-239.

## Acceptance criteria
- [x] Back after a create shows an empty form.
- [x] Case C-WLI-75 passes without `knownBug`.

## Tests to add
- Console: a form test that navigates away and back.
- Remove the `knownBug('UIX-282', …)` line from C-WLI-75.

## Fix
#182 calls `reset()` in `WorkloadIdentityAddOrUpdateForm` after a successful create, before navigating, so Back shows an empty form (the UIX-239 fix). Vitest case "clears the form after a successful create" covers it and fails without the line; the `knownBug('UIX-282', …)` marker is removed from C-WLI-75.
