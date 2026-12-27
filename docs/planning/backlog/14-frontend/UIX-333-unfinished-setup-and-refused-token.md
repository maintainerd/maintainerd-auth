# UIX-333: A setup left half-way cannot be finished, and a wrong setup token is not explained

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (hands-on test on an empty database) |
| Mode | Standalone |
| Component | `web/console/src/app/boot.ts`, `AppBootstrap`, `pages/setup`, `hooks/useSetup.ts` |

## Summary
Closing the wizard after "Create your tenant" left an instance with a tenant and no admin. Opening the console again showed "Sign in", with no account to sign in with and no way back to the wizard.

A wrong setup token was shown in a corner message written for API callers ("send the SETUP_BOOTSTRAP_TOKEN value in the X-Setup-Token header"). On the admin step a refused token could not be typed again.

## Acceptance criteria
- [x] The console of the system tenant returns to the step that is left when setup is not complete.
- [x] Once setup is complete, the wizard's addresses lead to the sign-in page.
- [x] A refused token is marked on its own field, in plain words, on both steps, and can be typed again.
