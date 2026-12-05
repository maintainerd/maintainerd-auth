# UIX-211: The default branding palette is written three times (Go shared, a drifted Go seeder copy, console `DEFAULT_TOKENS`), and existing tenants never receive updated system themes

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Tech debt |
| Severity | Low |
| Confidence | Confirmed (read in code) |
| Mode | Both |
| Component | `maintainerd-auth/internal/shared/branding_theme_defaults.go`, `internal/setup/seeder/015_branding.go:36-412` (a second palette copy: `defaultBrandingMetadata` unused under `lint:ignore U1000`; `light`/`dark` used by `legacySystemBrandingThemes` at `:440-445`) and `:447-497` (`SeedBranding`), `internal/branding/service_branding.go:266,309` (`RestoreSystem`), `web/console/src/pages/branding/templates/themeTokens.ts:369-683` |
| Standard | DRY for design tokens; idempotent seed/migration practice |
| Found | Frontend audit 2026-12-03 |

## Summary
The same palette, about 60 colours per theme, is hand-maintained in:
- `shared/branding_theme_defaults.go` (the live source for seeding);
- a second `themePalette` + `mustBrandingMetadata` copy in `setup/seeder/015_branding.go`. Its `default` is unused (`//lint:ignore U1000`). Its `light` and `dark` still write the metadata when a legacy `maintainerd-light`/`maintainerd-dark` row is renamed (`:440-445`, `:526-533`). This copy has **already drifted**: it lacks the four `TopSearch*` fields that `shared` has, so a renamed legacy theme gets a different top-bar search than a freshly seeded one;
- `themeTokens.ts` `DEFAULT_TOKENS`, the console editor's "reset to default" values.

`SeedBranding` looks system themes up by name and skips existing rows (`015_branding.go:460-471`), so a palette change reaches only tenants created afterwards. Admins can also edit system themes (`service_branding.go:478-491`) and restore them (`RestoreSystem`), so a blind overwrite would destroy their edits.

## Impact
UIX-201/205 must edit three places and add a migration. Any later tweak drifts silently: the editor's "default" will differ from the seeded default, and old tenants keep old system themes forever.

## Recommended fix
1. Delete the seeder copy (`themePalette`, `mustBrandingMetadata`, `componentTheme`, `switchTheme`, `badgeThemes`, and the three metadata vars in `015_branding.go`). `legacySystemBrandingThemes` takes its metadata from `shared.SystemBrandingThemeDefaults()`.
2. Make the Go `SystemBrandingThemeDefaults()` the only source. Expose it to the console:
   - either through the existing branding API (a `GET …/branding/system-defaults` read the editor uses for "reset");
   - or by generating `themeTokens.defaults.json` from Go at build time and importing it in `themeTokens.ts`.
3. Version the system themes: add `metadata.system_version` (integer) and keep a hash of each released default. `SeedBranding` upgrades a system row when its version is lower than the code's **and** its metadata still equals that version's released default. Edited system rows are left as they are and flagged for the console's "Restore to update" hint. Tenant-created themes are never touched. This replaces the one-off migration in UIX-201 with a repeatable rule.
4. Cross-check test: the TS defaults equal the Go defaults (until step 2 removes the TS copy).

## Acceptance criteria
- [ ] One Go definition of the system palettes. No `lint:ignore U1000` palette remains.
- [ ] Bumping `system_version` and restarting updates every tenant's unedited system themes, and leaves edited system themes and custom themes byte-identical.
- [ ] The console "reset to default" equals the seeded default.

## Tests to add
- Go: `TestSeedBranding_UpgradesOutdatedSystemThemes`, `TestSeedBranding_LeavesEditedSystemThemeAlone`, `TestSeedBranding_LeavesCustomThemesAlone` (real Postgres), and `TestLegacyRename_UsesSharedDefaults`.
- Console: `themeTokens.test.ts` equality with the generated JSON.

## Related
UIX-201, UIX-205, UIX-210.

## Fix 2026-12-03
- **One Go definition.** The seeder's palette copy in `015_branding.go` is deleted: `themePalette`, `mustBrandingMetadata`, `componentTheme`, `switchTheme`, `badgeThemes` and the three `lint:ignore U1000` metadata vars. `legacySystemBrandingThemes` takes its metadata from `shared.SystemBrandingThemeDefaults()`, so a renamed legacy theme now gets the `TopSearch*` fields too.
- **Console.** `web/console/src/pages/branding/templates/systemThemeDefaults.json` is generated from the Go defaults. `DEFAULT_TOKENS` is derived from it, replacing the 300-line literal that had drifted on the ghost button text and size and several hover colours. `TestSystemBrandingDefaults_ConsoleCopyIsCurrent` fails when the JSON is stale; `UPDATE_BRANDING_DEFAULTS=1 go test ./internal/shared` regenerates it. The console Docker build needs nothing from Go.
- **Existing tenants.** `shared.OutdatedSystemBrandingDefault` hashes the stored metadata canonically (key order and whitespace do not matter, which handles jsonb). It refreshes a row only when the hash matches one of the released defaults: the four historical versions (`3aa9d6fd`, `d1a8a9f5`, `2b46fe6d`, `bd7f46d7`) plus the legacy-rename copies. This is the ticket's `system_version` rule, done with recorded hashes instead of a new metadata field. `seeder.RefreshSystemBranding` runs at server start (`cmd/server/bootstrap.go`, after migrations; non-fatal) and for each seeded tenant in `SeedBranding`. It is idempotent and logs refreshed and kept counts. Edited system themes and tenant-created themes are never written. `TestReleasedSystemBrandingDefaults_IncludeCurrent` fails until each new default's hash is recorded.

Tests:
- shared: `TestOutdatedSystemBrandingDefault` (unedited/current/edited/cross-theme/custom/invalid), the include-current test and the console-copy test;
- seeder (sqlmock): `TestRefreshSystemBranding_UpgradesOnlyUneditedSystemThemes` and `TestLegacyRename_UsesSharedDefaults`;
- integration (real Postgres): `TestRefreshSystemBranding_KeepsEditsAndCustomThemes` (edited and custom themes byte-identical, idempotent);
- console: `themeTokens.test.ts`, reset to default equals the seeded default for every token.

DB: no schema change and no migration. On the first start after deploy, every tenant's unedited `default`/`light`/`dark` rows take the rebalanced palette.

Auth commit `feat(branding): one source for the system theme defaults; unedited themes follow them (UIX-211)`. Not done: the console "newer default available — Restore" hint for edited system themes.
