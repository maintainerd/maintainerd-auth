# UIX-369: Editing a user in the console rewrites their custom data

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | `web/console/src/hooks/useMetadataFields.ts`, the user, profile and client forms |

## Summary
Custom data (`metadata`) can hold any JSON and is mostly written by applications through the API. The console's editor treated all of it as text of its own making:

1. **Any edit of a user changed the data.** Saving a new email address turned `{"level": 5, "vip": true, "address": {"country": "PH"}}` into `{"level": "5", "vip": "true", "address": "{\"country\":\"PH\"}"}`. The OIDC `address` claim is read from there.
2. **Some users could not be edited at all.** A key such as `employee_id` or `costCenter` broke the editor's own rule, so no field of that user could be saved.
3. **The last field could not be removed.** The console said "saved" and the data stayed.
4. A row with only a key or only a value was dropped, and a key was cut at 25 characters, both behind a "saved". `constructor` and `__proto__` vanished on the way.
5. Changed custom data was lost without a question when leaving the user form.

The profile dialog and the client form share the editor.

## Fix
- An untouched value goes back exactly as it came; an edited one keeps its kind when it still is one.
- Custom data is sent only when it was changed here, so what an application wrote meanwhile stays.
- A key set through the API is left alone. A new key may have letters, numbers, dots, hyphens and underscores, up to 50.
- No row left means `{}`, which removes the last one.
- Unfinished rows and the names that would vanish are reported on save. The message is announced to screen readers.

## Proof
`useMetadataFields.test.ts`; 17 cases by hand against the database (`tools/scripts/meta.mjs`, `meta2.mjs`).
