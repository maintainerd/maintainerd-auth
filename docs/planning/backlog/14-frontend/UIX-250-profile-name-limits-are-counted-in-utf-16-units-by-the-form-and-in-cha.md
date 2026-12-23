# UIX-250: Profile name limits are counted in UTF-16 units by the form and in characters by the server: 100 emoji are refused

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case I-ACC-21) |
| Mode | Both |
| Component | `web/identity/src/pages/account/profiles/ProfileFormPage.tsx` (`maxLength: { value: NAME_MAX_LENGTH }` on first, middle, last and display name; same for the 1000-character avatar URL) |
| Standard | Client and server agree on the same limit, counted in characters (docs/qa/README.md case D) |
| Found | QA run 2026-12-23, identity Account and profile lane |

## Summary
react-hook-form's `maxLength` counts `string.length` (UTF-16 units). The server (`RuneLength 1-100`) counts characters. A first name of 100 emoji (100 characters, 200 units) is accepted by the API (201) and refused by the form with "First name must be at most 100 characters." 100 BMP letters (Cyrillic) pass both.

## Evidence
- I-ACC-21: type 😀×100 in First name → inline error, no request. `POST /profiles {first_name: "😀"×100}` → 201; ×101 → 400.

## Impact / failure scenario
Names and display names written with astral characters (emoji, some CJK extensions) are cut at half the documented length.

## Recommended fix
Validate with `[...value].length` (or `Array.from`) against the same constants.

## Acceptance criteria
- [ ] 100 emoji are accepted by the form and saved; 101 are refused.
- [ ] Case I-ACC-21 passes without `knownBug`.

## Tests to add
- Remove the `knownBug('UIX-250', …)` line from I-ACC-21 in `profiles.spec.ts`; unit test of the length rule.
