# Styles and themes

The look comes from `@maintainerd/maintainerd-ui/styles.css`, imported by
`src/index.css`: the palette, the base styles and the look of every component.
Its default is the look of this app, the way Material UI has one. Do not copy it
into the app; change it in the package.

The font is `web/platform/src/styles/inter.css`, for both apps. `look.css` has
the few rules only the console needs.

Branding is this service's own, and only goes over that default:

- `web/platform/src/theme/settings.ts` lists every value an organization can
  change, with the `--md-*` variable it sets.
- `web/platform/src/theme/theme.ts` reads a saved theme, which holds only what
  was changed, and puts it on the page. Both apps use it.

To make something else themeable: give it a `--md-*` variable in the package,
then add it to `settings.ts` and name it in `i18n/locales/en/branding.json`
(`themes.look`). No default goes into the database.
