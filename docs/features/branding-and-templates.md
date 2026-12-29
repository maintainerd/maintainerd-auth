# Branding & Templates

> Per-tenant white-label theming for the admin console and hosted identity UI, plus tenant-scoped, DB-backed email and SMS message templates.

| | |
|---|---|
| **Status** | Implemented (branding themes, email templates, SMS templates). Email and SMS templates are edited, not created or deleted: the seeder owns the set. |
| **Code** | `internal/branding` (models, services, handlers, routes, client resolver); `internal/setup/seeder/emailtemplate` (seed HTML bodies); `internal/platform/email` + `internal/platform/sms` (`template.go` renderers); `internal/branding/branding_theme_defaults.go` (seeded theme palettes) |
| **Endpoints** | Control API (`:8080`, VPN-only, base `/api/v1`): `GET/POST /branding`, `PUT/PATCH/DELETE /branding/{branding_uuid}...`, `GET/PUT/PATCH /email_templates...`, `GET/PUT/PATCH /sms_templates...`. Public API (`:8081`, base `/api/v1`, no auth): `GET /public/branding/{branding_id}/logo`, `GET /public/branding/images/{image_id}`. Public branding by tenant comes from the tenant bootstrap (`GET /tenant?domain=`) and `GET /tenant/{name}` |
| **Storage** | Tables `branding` (migration `002_create_branding_table.go`), `brand_images` (`087_...`), `email_templates` (`058_...`), `sms_templates` (`059_...`). Redis for logo + rendered-template caches |
| **Config** | No dedicated env vars. Redis (`RedisClient` in the `email`/`sms` packages) enables template caching when present; degrades to direct DB reads when nil. All theming/template data is **per-tenant rows**, seeded on tenant creation |

## Overview

This feature covers three related, tenant-scoped resources:

1. **Branding themes** — the visual identity (colors, fonts, component tokens, logo, favicon, legal/support URLs, hosted-login layout) applied to both the admin console (`auth-console`) and the hosted identity/login UI (`auth-identity`). A tenant owns **many** branding rows: three undeletable seeded system themes (`default`, `light`, `dark`) plus any number of custom ones, with **exactly one active** at a time.
2. **Email templates** — named, per-tenant HTML/plain-text transactional email bodies (invite, password reset, MFA, device approval, CIBA, email-change, …) rendered with Go `html/template`.
3. **SMS templates** — named, per-tenant SMS message bodies (login OTP, MFA enroll/step-up) rendered with Go `text/template`.

The former singleton `branding` model no longer matches the code: branding is now **multi-theme**, theme tokens live in a `metadata` JSONB (not dedicated color/font columns), and **custom CSS is unsupported** (`002_create_branding_table.go`).

## How it works

### Branding resolution (read path)

1. **Admin console** reads themes through the authenticated `GET /branding` list and edits them via the control-plane endpoints.
2. **Hosted login page** gets non-sensitive branding inside the tenant bootstrap (`GET /tenant?domain=`), and the theme of the app that sent the user from the connections endpoint. `GetPublic` → `brandingService.Get` → `brandingRepo.FindActive(tenantID)` (`repository_branding.go`):
   - `tenant_id = 0` → global system default (`is_system=true AND is_active=true`).
   - Otherwise the tenant's `is_active` row; on miss, falls back to that tenant's `is_system` row.
3. **Per-client theming** for OAuth login flows goes through `ClientBrandingResolver.ResolveForClient(brandingID, tenantID)` (`client_branding_resolver.go`), consumed by the OAuth connections service (`internal/oauth/service_connections.go`): resolve by the client's attached `branding_id` → the tenant's active theme → system fallback (`{}` if none). It returns colors + `layout` + legal URLs + raw `metadata` for the login UI.
4. **Layout** (`centered` / `full_page` / `split`) and logo-label preferences are **not columns** — they are read from `metadata` and defaulted (`layout` → `centered`) so the connections endpoint and the branding API agree (`service_branding.go`, `client_branding_resolver.go`).

### What a theme holds

The look of the apps is the default of the UI library, [`@maintainerd/maintainerd-ui`](https://github.com/maintainerd/maintainerd-ui). A theme stores **only the values someone changed** (UIX-387), and `web/platform/src/theme` puts them on top as `--md-*` variables. So a better default reaches every tenant. The seeded `default` theme changes nothing, `dark` only says that it is dark, and `light` has a light top bar. Migration `089` took the unchanged values out of the themes saved up to v0.2.1.

### Pictures (UIX-386)

- The branding form has every picture of an organization: logo, logo on dark backgrounds, tab icon, sign-in picture and the picture of the user card. Each is an uploaded file or a link. The last two and the dark logo are in `metadata` (`split_showcase_image_url`, `user_card_image_url`, `logo_dark_url`) and follow the same rule as the logo.
- `POST /branding/images` (multipart field `file`) stores **PNG, JPEG, WebP or GIF up to 2 MB** in `brand_images` and returns its address, `/public/branding/images/{image_id}`. The type comes from the content of the file, not from its name or header. An SVG is refused, since it can hold a script.
- `GET /public/branding/images/{image_id}` serves it to everyone, as the sign-in page and emails need, with `nosniff` and a cache of a year: a new picture gets a new address.
- An application has a logo of its own: `PUT /clients/{client_uuid}/logo`. It goes before the logo of the theme on the consent page, except when the application registered itself (RFC 7591).

### Emails in the look of the tenant (UIX-388)

`email.BrandFrom` gives every template `LogoURL`, `CompanyName`, `BrandColor` and `BrandTextColor` from the active theme. `BrandTextColor` is white, or dark ink where white cannot be read on the colour. A theme that cannot be read never stops an email.

### Logo of a theme sent with the request (older way)

- On create/update, the request may carry `logo_data` (base64) + `logo_content_type`. `storeLogoUpload` decodes and calls `SetLogoData`, which enforces **PNG/JPEG/WebP only** and **< 256 KB** (`service_branding.go`), stores the bytes in the `logo_data` BYTEA column, and rewrites `logo_url` to `/public/branding/{uuid}/logo`.
- `GET /public/branding/{branding_id}/logo` (`ServeLogo`) streams the bytes with `Cache-Control: public, max-age=3600` and an `ETag` of the branding UUID. Bytes are additionally cached in Redis (`branding:logo:{uuid}`, 1h TTL); the cache is invalidated on update/restore/delete.
- Theming reads deliberately **exclude** the logo bytes (`FindPublicByID`) — the browser fetches the image separately so login-page renders don't pull up to 256 KB per request.

### Branding lifecycle rules

| Action | System theme (`is_system`) | Custom theme |
|---|---|---|
| Create (`POST /branding`) | n/a (only seeded) | Allowed; never active/system on create; `layout` validated + defaulted to `centered` |
| Update colors (`PUT /branding/{uuid}`) | Allowed (name is immutable) | Allowed |
| Legacy upsert (`brandingService.Update`) | **Rejected** — "create a custom branding instead" | Allowed |
| Activate (`PATCH /{uuid}/activate`) | Allowed (light/dark are switchable) | Allowed — `DeactivateAll` then activate, so exactly one active |
| Restore to seeded defaults (`PATCH /{uuid}/restore`) | Allowed (resets metadata + clears logo/URLs) | **Rejected** — system-only |
| Delete (`DELETE /{uuid}`) | **Rejected** — undeletable | Allowed (soft delete) |

### Email/SMS template rendering (send path)

Feature flows resolve a template by a **name key** at send time:

1. Caller invokes `email.RenderTemplate(ctx, mailer, name, tenantID, data)` or `sms.RenderTemplate(...)` with a name like `user:invite`, `user:password:reset`, `user:mfa:stepup`, `sms:login:otp`, `sms:mfa:enroll` (callers: `internal/mfa`, `internal/authn`, `internal/user`, `internal/oauth`).
2. `fetchTemplate` looks up Redis (`email_tpl:{tenant}:{name}` / `sms_tpl:{tenant}:{name}`, 15m TTL), else queries the table `WHERE name = ? AND tenant_id = ? AND status = 'active' AND deleted_at IS NULL`.
3. The body is parsed and executed with the caller's `data` struct — **the email HTML part uses `html/template`** (auto-escaping); **SMS and the email `body_plain` part use `text/template`**, so links stay byte for byte. Password reset, magic link, verification and invite call `branding.RenderEmail`, which falls back to the system tenant's template; both end in `email.Render`.
4. On template edit/status change the service calls `Invalidate` on its injected `email.TemplateCache` / `sms.TemplateCache` so the next render re-reads the DB.

System templates (`is_system=true`) reject `Update`/`UpdateStatus`/`Delete` in the service layer.

## Implementation

### Branding

| Concern | Location |
|---|---|
| Model / table | `internal/branding/model_branding.go` (`Branding`, `TableName()` → `branding`) |
| DTOs + metadata keys | `internal/branding/types.go` (`BrandingResponseDTO`, `BrandingUpdateRequestDTO`, `BrandingMetadata*` keys) |
| Service | `internal/branding/service_branding.go` (`Get`, `List`, `Create`, `Update`, `UpdateByUUID`, `Activate`, `RestoreSystem`, `Delete`, `GetPublic`, `GetPublicByID`, `GetLogoData`, `SetLogoData`) |
| Repository | `internal/branding/repository_branding.go` (`FindActive`, `FindSystem`, `FindSystemDefault`, `DeactivateAll`, `FindPublicByID`, …) |
| Handler | `internal/branding/handler_branding.go` (`List`, `Create`, `Update`, `Activate`, `RestoreSystem`, `Delete`, `GetPublic`, `ServeLogo`; logo Redis cache helpers) |
| Routes | `internal/branding/routes.go` (`BrandingRoute`, `BrandingPublicRoute`); mounted at `internal/server/router.go` (control) and (public) |
| Client resolver | `internal/branding/client_branding_resolver.go` |
| Validation | `internal/branding/validation_branding.go` (URL fields must be http/https; length caps; layout enum) |
| Seeded system themes | `internal/branding/branding_theme_defaults.go` (what `default`/`light`/`dark` change) + seeder `internal/setup/seeder/015_branding.go` |
| Migration | `internal/platform/database/migration/002_create_branding_table.go` |

**`branding` table columns:** `branding_id` (BIGSERIAL PK), `branding_uuid` (UUID unique), `tenant_id` (FK → `tenants`, `ON DELETE CASCADE`), `name`, `company_name`, `logo_url`, `logo_data` (BYTEA), `logo_content_type`, `favicon_url`, `support_url`, `privacy_policy_url`, `terms_of_service_url`, `metadata` (JSONB, default `'{}'`), `is_system`, `is_active`, `created_by`/`updated_by` (FK → `users`, added in migration 026), `created_at`/`updated_at`, `deleted_at` (soft delete).

**`metadata` JSONB holds:** `colors` (primary/secondary/accent, app/top-panel/side-panel/auth-form/auth-visual backgrounds, borders, text), `font.family`, `effects`, `components` (per-component background/hover/border/radius/text/size tokens incl. buttons, tables, inputs, badges, switch), `layout`, `logo_label`, `show_logo_label`, `logo_detail`, `identity_logo_label`, `identity_show_logo_label`, `login_form_logo_detail`, `login_form_logo_placement`. Preferences with no column are merged in via `mergeBrandingPreferences` (`handler_branding.go`).

**Branding endpoints (control API, `/api/v1`):**

| Method | Path | Permission | Handler |
|---|---|---|---|
| GET | `/branding` | `branding:read` | `List` |
| POST | `/branding` | `branding:create` | `Create` |
| PUT | `/branding/{branding_uuid}` | `branding:update` | `Update` |
| PATCH | `/branding/{branding_uuid}/restore` | `branding:update` | `RestoreSystem` |
| PATCH | `/branding/{branding_uuid}/activate` | `branding:activate` | `Activate` |
| DELETE | `/branding/{branding_uuid}` | `branding:delete` | `Delete` |
| POST | `/branding/images` | any of `branding:create`, `branding:update`, `client:create`, `client:update` | `BrandImageHandler.Upload` |
| GET | `/public/branding/images/{image_id}` | none (public `:8081`) | `BrandImageHandler.Serve` |
| GET | `/public/branding/{branding_id}/logo` | none (public `:8081`) | `ServeLogo` |

### Email templates

| Concern | Location |
|---|---|
| Model / table | `internal/branding/model_email_template.go` (`EmailTemplate` → `email_templates`) |
| Service | `internal/branding/service_email_template.go` (`GetAll`, `GetByUUID`, `Create`, `Update`, `UpdateStatus`, `Delete`) |
| Repository | `internal/branding/repository_email_template.go` |
| Handler | `internal/branding/handler_email_template.go` |
| Routes | `internal/branding/routes.go` `EmailTemplateRoute` (mounted `router.go`) |
| Validation | `internal/branding/validation_email_template.go` (name ≤100, subject ≤255, body required, status ∈ {active,inactive}) |
| Renderer | `internal/platform/email/template.go` (`RenderTemplate`, `fetchTemplate`, `TemplateCache`) |
| Seed bodies | `internal/setup/seeder/emailtemplate/*.go` + seeder `internal/setup/seeder/010_email_template.go` |
| Migration | `internal/platform/database/migration/058_create_email_templates_table.go` |

**Table columns:** `email_template_id` (BIGSERIAL PK), `email_template_uuid`, `tenant_id` (FK CASCADE), `name`, `subject`, `body_html`, `body_plain`, `parameters_doc`, `status` (CHECK `active|inactive`, default `active`), `is_default`, `is_system`, `created_by`/`updated_by`, timestamps, `deleted_at`.

**Seeded template names** (per tenant, `is_system`, `010_email_template.go`): `user:invite`, `user:password:reset`, `user:email:verification`, `user:magic_link`, `user:ciba:notification`, `user:device:approved`, `user:email:change`, `user:email:changed`, `user:mfa:enroll`, `user:mfa:stepup`, `user:security:notice`, `user:account:deletion` (the scheduled-deletion notice with its cancel link, D1).

**Email endpoints (control API, `/api/v1`):**

| Method | Path | Permission | Handler |
|---|---|---|---|
| GET | `/email_templates` | `email-template:read` | `GetAll` (paginated; filters: name, status, is_default, is_system) |
| GET | `/email_templates/{email_template_uuid}` | `email-template:read` | `Get` |
| PUT | `/email_templates/{email_template_uuid}` | `email-template:update` | `Update` |
| PATCH | `/email_templates/{email_template_uuid}/status` | `email-template:update` | `UpdateStatus` |

> There is no route that creates or deletes a template: the messages the product sends are a fixed set, seeded for every tenant. Same for SMS below.

### SMS templates

| Concern | Location |
|---|---|
| Model / table | `internal/branding/model_sms_template.go` (`SMSTemplate` → `sms_templates`) |
| Service / Repo / Handler | `internal/branding/service_sms_template.go`, `repository_sms_template.go`, `handler_sms_template.go` |
| Routes | `internal/branding/routes.go` `SMSTemplateRoute` (mounted `router.go`) |
| Validation | `internal/branding/validation_sms_template.go` |
| Renderer | `internal/platform/sms/template.go` (`text/template`) |
| Seed | `internal/setup/seeder/011_sms_template.go` |
| Migration | `internal/platform/database/migration/059_create_sms_templates_table.go` |

**Table columns:** `sms_template_id`, `sms_template_uuid`, `tenant_id`, `name`, `description`, `message`, `parameters_doc`, `status`, `is_default`, `is_system`, `created_by`/`updated_by`, timestamps, `deleted_at`. **Seeded names:** `sms:login:otp`, `sms:mfa:enroll`, `sms:mfa:stepup`.

**SMS endpoints (control API, `/api/v1`):** `GET /sms_templates` (`sms-template:read`), `GET /sms_templates/{sms_template_uuid}` (read), `PUT /sms_templates/{sms_template_uuid}` (`sms-template:update`), `PATCH /sms_templates/{sms_template_uuid}/status` (update).

### Login page layout

The look of the hosted login page comes from the branding theme: `metadata.layout` (`centered`, `full_page` or `split`) and the theme tokens. There are no separate login templates.

## Configuration

- **No dedicated branding/template env vars.** All theming and message content is stored as **per-tenant DB rows**, seeded on tenant creation (`SeedEmailTemplates`, `SeedSMSTemplates`, `015_branding.go`).
- **Redis** (the injected `email.TemplateCache` / `sms.TemplateCache` / branding logo cache via `platform/cache`): when configured, enables the 15-minute rendered-template cache and the 1-hour logo cache. When nil, everything falls back to direct DB reads (no failure).
- **Per-tenant settings** are the rows themselves: the active branding theme, custom themes, and any edited/added email and SMS templates.
- **Endpoint exposure**: management endpoints live on the internal control API (`:8080`, VPN-only) behind JWT + tenant-context + permission middleware; only the two public branding reads live on `:8081`.

## Security considerations

- **Tenant isolation**: every service method scopes by `tenant_id`; cross-tenant UUIDs resolve to `not found`. Management routes require JWT auth, tenant-context middleware, and granular permissions (`branding:*`, `email-template:*`, `sms-template:*`).
- **Public surface is intentionally minimal**: there is no `GET /public/branding`; it selected a tenant by internal id, which let anyone enumerate every tenant (MTN-016). The bootstrap's `branding` returns colors, layout, logo/favicon URLs, and legal URLs only — never logo bytes, `created_by`, or internal IDs beyond the UUID. Logo bytes are served from separate cached endpoints.
- **Upload hardening**: an allowlist of picture types and a size cap (`POST /branding/images`: by content, 2 MB; `logo_data`: PNG/JPEG/WebP, 256 KB) block oversized or script-bearing uploads; bytes are stored in Postgres, not on a filesystem/URL fetch, avoiding SSRF from remote logo URLs.
- **URL validation**: logo/favicon/support/privacy/terms URLs must parse as `http`/`https` with a host (`validation_branding.go`), and are length-capped at 2048.
- **Template injection surface**: email bodies render through `html/template` (contextual auto-escaping). **SMS bodies render through `text/template` with no escaping** — acceptable for plain-text SMS, but template authors control the body and interpolated `data` comes from server-side flow structs, not raw end-user input.
- **Immutable system content**: seeded system branding themes and system email/SMS templates cannot be deleted (and system messages cannot be edited), preserving working auth flows even if an admin misconfigures a custom theme.
- **Custom CSS is unsupported** by design — there is no CSS-injection vector; theming is confined to structured token values in `metadata`.

## Related

- `./clients.md` — OAuth clients can attach a `branding_id`; the connections endpoint resolves per-client branding via `ClientBrandingResolver`.
- Email/SMS **delivery** (SMTP transport, provider config) is a separate subsystem in `internal/notifier` + `internal/platform/email`/`internal/platform/sms` — this doc covers only the template content those flows render.
- Consuming flows: `internal/mfa`, `internal/authn` (SMS login), `internal/user` (invite, email change, phone verify), `internal/oauth` (device approval, CIBA) call the template renderers.
