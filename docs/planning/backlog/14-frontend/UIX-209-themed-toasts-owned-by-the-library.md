# UIX-209: Toasts are hard-coded light and use react-toastify's own colours, radius and grey text, outside the design system

| Field | Value |
|---|---|
| Status | ✅ Done (the container JSX stays in each app; see below) |
| Type | Design system |
| Severity | Low |
| Confidence | Confirmed (read in code) |
| Mode | Both |
| Component | `web/console/src/App.tsx:191-202`, `web/identity/src/App.tsx:129-140`, both `src/styles/toast.css`, `maintainerd-ui/src/styles/toast.css`, `console/src/styles/README.md:17` |
| Standard | WCAG 2.2 AA 1.4.3; 4.1.3 (status messages) |
| Found | Frontend audit 2026-12-03 |

## Summary
Both apps mount an identical `ToastContainer` with `theme="light"`. The three `toast.css` copies (byte-identical) only adjust padding. So toasts show:
- react-toastify's palette (`#07bc0c`, `#e74c3c`, `#f1c40f`, `#3498db`): four more hues the product uses nowhere else;
- a 6px radius in a 3px product;
- `#757575` body text (4.61:1);
- a light toast on the dark theme.

`styles/README.md` says the toast library is Sonner. It is react-toastify.

## Impact
The most frequent feedback surface is the least on-brand one, and it breaks the dark theme.

## Recommended fix
1. `@maintainerd/ui` `styles/toast.css` maps the toastify CSS variables to tokens (`DESIGN-SYSTEM.md` §4.8): popover surface, foreground text, semantic solids for the icons and a 3px left accent, `--radius`, `--md-shadow-md`, inherited font. Import it from `styles/index.css` (today the file ships but is not imported).
2. Export `<Toaster />` from the library with the shared props (bottom-right, 5 s, no progress bar, pause on hover or focus loss). `theme` follows `.dark`.
3. Delete both apps' `toast.css` and `ToastContainer` config. Fix the README line.

## Acceptance criteria
- [ ] Toast success, error, warning and info use `--success`, `--destructive`, `--warning` and `--info`. The text is `--foreground` (≥ 4.5:1) in light and dark.
- [ ] Toast radius is 3px.
- [ ] One `Toaster` definition, in the library.

## Tests to add
- Library: `Toaster` renders with `theme="dark"` when `<html class="dark">`.

## Related
UIX-202, UIX-205, UIX-206, UIX-210.

## Fix 2026-12-03
`maintainerd-ui` `styles/toast.css` is now imported from `styles/index.css`, and both apps' `styles/toast.css` are byte copies of it. It maps react-toastify's variables to the tokens:
- popover surface and foreground text;
- `--info`/`--success`/`--warning`/`--destructive` for the icons, plus a 1px border with a 3px left accent in the semantic colour;
- `--radius` (3px), `--elevation-md` and the inherited font.
The toastify palette (`#07bc0c`, `#e74c3c`, `#f1c40f`, `#3498db`), the 6px radius and the `#757575` text are gone. The variables are declared on `:root`, so they follow `.dark`.

`src/lib/toaster.ts` (library and both apps, drift-tested) holds the one container configuration (`toasterProps`: bottom-right, 5 s, no progress bar, pause on hover and focus loss) and `useColorMode()`, which follows `<html class="dark">` through a `MutationObserver`. Both `App.tsx` render `<ToastContainer {...toasterProps} theme={colorMode} />`. `styles/README.md` no longer says Sonner.

Why the JSX stays in the apps: the library's dependency policy keeps the root entry free of optional peers. Shipping `<Toaster />` itself needs `react-toastify` as an optional peer behind a separate `@maintainerd/ui/toast` entry, like `./form`. Do that with the npm switch-over (UIX-210).

Tests: library `toaster.test.tsx` (mode follows `.dark`; shared props) and `css-contract.test.ts` (`toast.css` in the import chain).

Auth commit `feat(ui): themed toasts from one configuration (UIX-209)`. Library patch `09-UIX-209`.
