# UIX-239: Browser Back after a successful policy create shows the create form still filled with the submitted policy

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-POL-14) |
| Mode | Both |
| Component | `web/console/src/pages/policies/form/PolicyAddOrUpdateForm.tsx:90-117` (form state outlives the route change), `web/console/src/pages/apis-resources/ApisResourcesPage.tsx` |
| Standard | Back after a create shows an empty form and sends no POST (docs/qa/README.md case J; the Users form does) |
| Found | QA run 2026-12-19, console Services/APIs/Permissions/Policies lane |

## Summary
After Create Policy succeeds the console navigates to /policies. Pressing Back returns to /policies/create with every submitted value (name, version, statements) still in the form, so the person can re-submit what they just created and meet a 409.

## Evidence
- Also seen in C-SVC-14: after creating a service, browser Back shows /services/create with the submitted values still filled in.
- Case C-POL-14: create, then `page.goBack()`; the Policy Name still holds the created name (the Users create form is empty in the same flow, C-USR-14). No second POST is sent by Back itself.

## Impact / failure scenario
A stale filled form invites a duplicate submit and confuses the person about what state they are in.

## Recommended fix
Reset the form on a successful create (before `navigate`), or key the form so it remounts on each visit.

## Acceptance criteria
- [ ] Back after a create shows an empty form.
- [ ] Case C-POL-14 passes without `knownBug`.

## Tests to add
- Console: `PolicyAddOrUpdateForm.test.tsx`. Remove the `knownBug('UIX-239', …)` line from C-POL-14 in `create.spec.ts`.

## Fix 2026-12-19

The policy, service and API create forms `reset()` after a successful create, before navigating.
