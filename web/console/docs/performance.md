# Performance — bundle budget

This app is a React 19 + Vite SPA. Route components are lazily loaded
(route-based code-splitting, F4), so only the shell + the visited route's chunk
load on first paint. Heavy third-party libraries are split into dedicated vendor
chunks (`react-vendor`, `data-vendor`, `ui-vendor`, `form-vendor`,
`util-vendor`) so they cache independently of app code.

## Bundle budget

**Budget: no single emitted chunk may exceed 500 KB raw (uncompressed).**

This matches Vite's default `chunkSizeWarningLimit` (500 KB). A build that emits
a chunk larger than 500 KB is a signal that a heavy dependency needs its own
manual chunk or a route needs further splitting. The 500 KB ceiling is on the
raw byte size; gzipped transfer sizes are far smaller (see below).

## Current measured chunk sizes

Measured from `npm run build` for v0.2.0 (production, no source maps). Largest files:

| File | Raw | Gzip |
|-------|-----|------|
| `index-*.js` (app entry) | 373.7 KB | 109.0 KB |
| `ui-vendor-*.js` (Radix / icons / cmdk) | 217.9 KB | 71.0 KB |
| `i18n-catalog-*.js` (English messages) | 207.2 KB | 55.7 KB |
| `index-*.css` (styles) | 174.6 KB | 25.0 KB |
| `data-vendor-*.js` (react-query / table / redux / axios) | 149.2 KB | 46.8 KB |
| `i18n-vendor-*.js` (i18next / react-i18next / ICU) | 118.4 KB | 38.8 KB |
| `react-vendor-*.js` | 96.5 KB | 32.7 KB |
| `form-vendor-*.js` (react-hook-form / resolvers / yup) | 78.6 KB | 26.4 KB |

Every other chunk belongs to one route or component and is under 85 KB. No chunk is over
500 KB, so the budget is met. Nothing in CI enforces it; Vite prints a warning.

## Lighthouse

There is no automated Lighthouse run. Run it by hand against the production preview
(`npm run build && npm run preview`, then audit `/login`).
