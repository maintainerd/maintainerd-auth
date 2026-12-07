# Style And Theme Organization

The palette, base styles, runtime-branding rules and toast styles come from
`@maintainerd/maintainerd-ui/styles.css`, imported by `src/index.css`. Do not
copy them back into the app; change them in the package.

The branding rules are scoped under `html[data-md-theme="active"]` (the
package's neutral attribute since 0.3.0; the old `data-console-theme` is
deprecated and goes in 0.4.0). The console does not set
`data-md-theme-variant`.
`consoleTheme.ts` sets that attribute and the tenant's `--md-*` values at
runtime. The toast container props (`toasterProps`, `useColorMode`) come from the
package too.

When adding a themeable component, prefer a stable `data-md-*` or
`data-console-*` attribute on the component over styling Tailwind utility
classes directly. Add its rule to the package's `brand/*.css`, then add the
token defaults in `themeTokens.ts`, map them in `consoleTheme.ts`, and wire
backend seed defaults so new tenants receive the same configurable surface.
