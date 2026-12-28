# PLT-073: Three web tools have a new major version that needs work first

| Field | Value |
|---|---|
| Status | ⬜ Not started |
| Type | Maintenance |
| Severity | Low |
| Confidence | Confirmed (2026-12-28) |
| Mode | Both |
| Component | web |

## What is waiting

None of these ships with the product as such, and none has a known vulnerability in the version used today.

- **Vite 8 and `@vitejs/plugin-react` 6** (#251): the plugin needs Vite 8, which builds with another bundler. The apps that ship are built with it, so both apps have to be looked at again after the change.
- **ESLint 10** (#253): `eslint-plugin-jsx-a11y`, the accessibility rules, supports ESLint up to 9.
- **`@types/node`** (#252): follows the Node version that builds the apps (22), so 26 would describe functions that are not there.

Dependabot skips these major versions until this is done (`.github/dependabot.yml`).

## Done when

The apps build with Vite 8 and pass all scenarios of the next release, ESLint 10 runs with the accessibility rules, and the entries are gone from `dependabot.yml`.
