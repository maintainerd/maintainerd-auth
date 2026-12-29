# PLT-073: New major versions of the web packages are taken over together

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Maintenance |
| Severity | Low |
| Confidence | Confirmed (2026-12-28) |
| Mode | Both |
| Component | web |

## What is waiting

`npm audit` reports no known vulnerability in the versions used today. Each new major version changes how something works, so it needs its own look, and those that ship with the apps need the scenarios of a release.

| Package | From | To | What to look at |
|---|---|---|---|
| `vite`, `@vitejs/plugin-react` (#251) | 7, 5 | 8, 6 | Another bundler builds both apps: look at every page again |
| `@hookform/resolvers` (#258) | 5 | 7 | Ships. The validation of every form |
| `intl-messageformat` (#259) | 12 | 13 | Ships. Plurals and dates in every text |
| `@tanstack/react-table` | 8 | 9 | Ships. Every list |
| `typescript` (#256) | 5.9 | 7 | The new compiler; the lint packages have to support it |
| `eslint`, `@eslint/js` (#253) | 9 | 10 | `eslint-plugin-jsx-a11y`, the accessibility rules, supports ESLint up to 9 |
| `eslint-plugin-react-hooks` | 5 | 7 | New rules |
| `globals` (#257), `jsdom` | 16, 30 | 17, 31 | Tests and lint only |
| `@types/node` (#252) | 24 | 26 | Follows the Node version that builds the apps (22), so not before Node moves |

Dependabot brings fixes and small updates in one pull request a week and leaves major versions to this ticket (`.github/dependabot.yml`). Look at this list for every release.

## Looked at for v0.2.2 (2026-12-29)

Left for the release after it: `npm audit` still reports nothing, and v0.2.2 changes the look of every page already. A new bundler and new form, text and list packages in the same release would make it hard to say what a problem comes from.

## Done when

Each row is taken over, or has a reason why it waits.
