# QA inventory

What the end-to-end QA effort has to cover, derived from the code on `main` (2026-12-06), not from memory:

- console routes: `web/console/src/app/routes.tsx`, pages under `web/console/src/pages`, form schemas in `web/console/src/lib/validations` (yup), page gating in `web/console/src/lib/access.ts`;
- identity routes: `web/identity/src/app/routes.tsx` and `web/identity/src/pages`;
- backend routes, middleware chains and step-up: `internal/server/testdata/route_authz.golden`, each module's `routes.go`, and the request DTOs' `Validate()` methods.

The test plan that applies to every form and action here is [README.md](README.md). Each area's checklist links back to its section below.

## Size

| Surface | Routes | Forms | Actions / flows | Public endpoints |
|---|---|---|---|---|
| Console, setup to registration flows (incl. workload identity) | 49 | 28 | 115 actions | — |
| Console, dashboard to monitoring (users, invites, branding, templates, messaging, security, settings, webhooks, events, audit, monitoring) | 38 (48 with `?tab=` views) | 22 | 110 actions | — |
| Identity app (hosted login and self-service) | 54 (incl. aliases) | 28 (53 fields) | 107 flows | — |
| Public OAuth/OIDC surface | — | — | — | 40 (method + path) |
| **Total** | **141** | **78** | **332** | **40** |

A "form" is one submit unit (a page form or a dialog). An "action" is one row of an area's actions table: create, edit, delete, a status change, an assign/unassign, a bulk action, a filter. There are no multi-select bulk actions in the console today; "Select All" in assign dialogs is the closest.

## Conventions used in the tables


### Console

Source of truth: `web/console/src/app/routes.tsx`, pages under `web/console/src/pages`, hooks `web/console/src/hooks`, services `web/console/src/services/api`, schemas `web/console/src/lib/validations` (**yup**, not zod), English catalog `web/console/src/i18n/locales/en/*.json`. Backend: `internal/server/testdata/route_authz.golden` (middleware chains), per-module `routes.go` (permission names), `validation_*.go` (DTO rules).


- **API base**: the console calls the control plane at `/api/v1` (`services/api/config.ts:32-40`; prod override `VITE_AUTH_API_BASE_URL`). Paths below are relative to `/api/v1`. Token exchange goes to the public plane `/public-api/api/v1` (`config.ts:45-53`).
- **Internal mgmt chain** (golden, router `internal`): `SecurityHeaders → SecurityContext → Logging → Recovery → RequestSizeLimit → Timeout → InternalCORS → EnforceJSONContentType → IncludeTotal → CrossTenantPolicy → TenantRefs → RequireManagementClient → Backstop → JWTAuth → UserContext → Optional → PermissionMiddleware[perm] [→ RequireStepUp]`. Rows below give only `perm` and **SU** (= `RequireStepUp`).
- **Cross-tenant mirror**: users, clients, roles, permissions, policies, services and APIs are ALSO mounted under `/api/v1/admin/tenants/{tenant_uuid}/…` with the same guards plus `CrossTenantRoute` (`internal/server/router.go:127-138`). The console does not call these (no `admin/tenants` string in `web/console/src`).
- **Step-up**: SU routes answer with a step-up challenge; the shared client re-auths and retries (`services/api/stepUp.ts` re-exports `@maintainerd/auth-platform/api/stepUp`; tests `services/api/client.stepup.test.ts`).
- **Confirm dialogs** (`components/data-table/RowActions.tsx:15-36, 106-128`): `confirm.destructive + itemName` → **type-to-confirm** `DeleteConfirmationDialog` (Confirm enabled only when typed text == item name, `components/dialog/DeleteConfirmationDialog.tsx:44`); otherwise a plain `ConfirmationDialog` (red variant for deactivate/suspend).
- **Route gating** (`lib/access.ts:24-67`): `crud(base,res)` ⇒ `base/create` needs `res:create`, `base/:id/edit` needs `res:update`, `base/*` needs `res:read`. Listed per area.
- **Unsaved-changes guard**: every add/edit page uses `useUnsavedChangesGuard(isDirty)` → "Discard changes?" / "Discard changes" / "Keep editing".
- `FormSlugField` = text input that sanitizes to a slug as you type.

---

Scope: `web/console/src` (routes in `app/routes.tsx`) cross-checked against `internal/**` route registrations (`*/routes.go`) and `internal/server/testdata/route_authz.golden`.
Conventions:
- All console API paths are relative to `/api/v1` (internal/management router, port 8080). The golden file shows every one below as `JWTAuthMiddleware, UserContextMiddleware, OptionalMiddleware(rate limit), PermissionMiddleware[, RequireStepUp]`. Permission names come from the `PermissionMiddleware([]string{...})` calls in each package's `routes.go`.
- **SU** means `RequireStepUp`. On a step-up response the shared client interceptor (`services/api/stepUp.ts` → `@maintainerd/auth-platform/api/stepUp`) asks for re-authentication and retries.
- **UI gate** comes from `lib/access.ts` RULES. `crud(base,res)` maps `base/create`→`res:create`, `base/:id/edit`→`res:update`, and `base/*`→`res:read`. A route with no rule is open to any signed-in user.
- Confirm types: **CD** = `ConfirmationDialog` (Cancel / confirm button; it shows "Processing…" while busy). **TCD** = `DeleteConfirmationDialog`, where you type the item name ("Type **{itemName}** to confirm") and the button defaults to "Delete". `RowActions` uses a TCD when `confirm.destructive` is true and a CD otherwise.
- Validation: the console uses **yup**, not zod. Server rules come from ozzo-validation `Validate()` methods.
- Lists use `ResourceListing` + `useServerDataTable` (`components/data-table/useServerDataTable.ts:140-265`). They send `page`, `limit` (default 10; page-size options 10/20/30/40/50), `sort_by`, `sort_order`, the search term on every `searchFields` param, and filters joined with commas. All of this state is mirrored to the URL (`search`, `<filter>`, `sortBy`, `sortOrder`, `page`, `limit`). The server limit is `MaxPageSize = 100` (`internal/platform/pagination/query.go:12`). **No listing has row selection or bulk actions** (no `rowSelection` anywhere in `components/data-table`).

---

### Identity app

Sources: `web/identity/src/app/routes.tsx` (route table; `App.tsx` only mounts `createBrowserRouter(routes)`), `web/identity/src/pages/**`, `services/api/**`, `hooks/**`, `lib/validations/authSchema.ts`, the English locale files `i18n/locales/en/*.json`; backend `internal/server/router.go`, `internal/oauth/routes.go`, `internal/authn/routes.go`, `internal/server/testdata/route_authz.golden`, plus the `validation_*.go` DTO rules.
All paths are relative to `web/identity/src/` unless they start with `internal/`. API paths are under `/api/v1` on the public port (8081).


Conventions that apply to all tables:
- **Rate limits (router.go):** every public route gets `ipRateLimit` (100 req/min per IP, IPv6 per /64). Credential routes (login, MFA-login, register, forgot/reset, magic link, SMS login, email verification, password check, recovery, deletion cancel) add a second `ipRateLimit` of 10 req/min per IP. They also pass the IP-restriction, maintenance and tenant-status gates. `/oauth/token` and `/oauth/introspect` use `OAuthTokenRateLimitMiddleware` (per client, and per IP only on failures).
- **Self-service (`/account/*`, `/profiles`, `/mfa/*`, `/me/devices`, `/user-settings`):** these require `CSRFMiddleware` (the `__Host-csrf` cookie echoed in the `X-CSRF-Token` header), `RequireFirstPartyClient`, a JWT cookie and `PermissionMiddleware`.
- **Step-up kinds (golden file):**
  - **PSU** (`RequirePolicyStepUp`): step-up is needed only when tenant `require_mfa_for_sensitive_actions` is on and the user has a factor.
  - **FSU** (`RequireFreshStepUp`): acr=2 within the freshness window, always.
  - **NFU** (`RequireStepUpForNewFactor`): step-up is needed once the user has at least one factor. A user's first factor stays open.
  - **RRA** (`RequireRecentAuthentication`): recent sign-in at any acr. When stale it returns `step_up_required` or `reauthentication_required`.
  - A 403 `step_up_required` makes the client open the StepUpDialog once and retry (`services/api/client.ts:187-195`). The dialog calls `/mfa/step-up/challenge`, `/send-sms`, `/send-email-otp` and `/verify`.
  - **HLS** (`RequireHostedLoginSession`): the OAuth helper routes need a hosted-login cookie session.
- **Password policy, client side:** `buildPasswordValidation` at `lib/validations/authSchema.ts:22-51` (default min 12 and max 128, counted in code points; uppercase, lowercase, digit and symbol are each optional per tenant `password_config`). The server live check is debounced to `POST /password/check` (`components/form/usePasswordCheck.ts:31`). The server enforces the tenant policy in `internal/secpolicy/password_policy.go`: default 12 characters, breach check on, password history.

---

## Contents


1. [Console › Setup (first run, sign-in shell)](#c1)
2. [Console › Tenants](#c2)
3. [Console › Clients](#c3)
4. [Console › APIs and services](#c4)
5. [Console › Permissions](#c5)
6. [Console › Roles](#c6)
7. [Console › Policies](#c7)
8. [Console › Users](#c8)
9. [Console › Identity providers](#c9)
10. [Console › Registration flows](#c10)
11. [Console › Invites](#c11)
12. [Console › Branding](#c12)
13. [Console › Email and SMS templates](#c13)
14. [Console › Security settings](#c14)
15. [Console › Webhooks](#c15)
16. [Console › Events and event routes](#c16)
17. [Console › Audit logs](#c17)
18. [Console › Monitoring and auth-event logs](#c18)
19. [Console › Dashboard](#c19)
20. [Console › Workload identity](#c20)
21. [Console › Messaging (email and SMS providers)](#c21)
22. [Console › Tenant settings](#c22)
23. [Identity › Hosted login and sign-in flows](#c23)
24. [Identity › Registration (sign-up)](#c24)
25. [Identity › Password reset](#c25)
26. [Identity › Sessions](#c26)
27. [Identity › MFA](#c27)
28. [Identity › Account and profile](#c28)
29. [Identity › Consent and grants](#c29)
30. [Identity › Logout](#c30)
31. [Identity › Account deletion](#c31)
32. [Public OAuth/OIDC endpoints](#c32)
33. [Leads for the area lanes (unverified)](#leads)

<a id="c1"></a>

## 1. Console › Setup (first run, sign-in shell)

Public/boot pages (`handle.access` in routes.tsx:111-118: `guest` for `/`,`/login`; `public` for `/logout`; `open` for the rest).

#### Routes
| Path | Page component file | What it shows |
|---|---|---|
| `/` and `/login` | `pages/login/LoginPage.tsx` | "{companyName} Console" title (branding company name, fallback "Maintainerd"), subtitle "Sign in to administer tenants, users, clients, and security settings.", one **Sign in** button (→ "Redirecting…"). Never auto-redirects. Error toast "Unable to start sign in. Please try again." |
| `/auth/callback` | `pages/auth/OAuthCallbackPage.tsx` | Loading "Completing sign-in"; on failure: message mapped from `error` param (access_denied, login_required, interaction_required, consent_required, invalid_request, unauthorized_client, server_error, temporarily_unavailable; default "Sign-in did not complete."), `error_description` shown as text, "This sign-in link has expired or was already used." when state unknown; **Try again** button. Success → `returnTo` or post-auth route. |
| `/logout` | `pages/logout/LogoutPage.tsx` | Landing after RP-initiated logout; if console session POST failed: "Sign-out did not complete" + **Try again** / **Continue to sign in**. |
| `/no-access` | `pages/no-access/NoAccessPage.tsx` | "You don't have access" + **Back to your dashboard** (or **Sign in**). |
| `/service-unavailable` | `pages/service-unavailable/ServiceUnavailablePage.tsx` | "Service unavailable" (or "Console is not configured" when no identity URL — mentions `VITE_AUTH_IDENTITY_BASE_URL`) + **Try again**. Also rendered by boot gate. |
| `/setup/tenant` | `pages/setup/tenant/SetupTenantPage.tsx` + `components/SetupTenantForm.tsx` | Checks setup status; if `is_tenant_setup` → full reload to `/`. Error state "Setup status unavailable" + **Try again**. Form "Create your tenant". |
| `/setup/admin` | `pages/setup/admin/SetupAdminPage.tsx` + `components/SetupAdminForm.tsx` | Same status gate; form "Create admin account". |
| `*` (inside shell) | `pages/not-found/NotFoundPage.tsx` | "Page not found" + **Back to dashboard**. |

#### Forms
**Setup tenant** (`SetupTenantForm.tsx`, schema `lib/validations/setupSchema.ts`; mode onChange)
| Field | Control | Req | Client validation | Server (`internal/setup/validation_setup.go`) |
|---|---|---|---|---|
| Setup token (`setup_token`) | password | only when `/setup/status` says `setup_token_required` | trim + required when `$tokenRequired` (setupSchema.ts:11-17) | sent as `X-Setup-Token` header (`services/api/setup/index.ts:28-29`) |
| Tenant name (`name`) | text, placeholder "e.g. my-org-1" | yes | required, min 2, max 100, `/^[a-z0-9-]+$/` (setupSchema.ts:22-30) | Required, Length(3,63), `^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`, not reserved slug (:74-86). **Mismatch**: client allows 2 chars, 64-100 chars, leading/trailing hyphen, reserved names → server 400. |
| Display name | text | yes | required, min 2, max 100 (:31-35) | Required, Length(2,100) (:87-89) |
| (hidden) description "" + default metadata | — | — | — | Description ≤200; metadata URL ≤500, language `^[a-zA-Z]{2}(-[a-zA-Z]{2})?$` (:13-58) |

**Setup admin** (`SetupAdminForm.tsx`; token field only shown if required AND not already stored from tenant step)
| Field | Control | Req | Client validation | Server (`CreateAdminRequestDTO`, validation_setup.go:134-151) |
|---|---|---|---|---|
| Setup token | password | conditional | as above | header |
| Email | email | yes | required, `.email()`, max 255 (setupSchema.ts:41-45) | Required, valid email, max **100** (client allows 101-255) |
| Password | password | yes | required, min 8, max 128, regex lower+upper+digit+special from `@$!%*?&`, chars limited to `[A-Za-z\d@$!%*?&]` at start (:46-54) | Required, Length(8,**100**) (client allows 101-128) |
| Confirm password | password | yes | required, must equal password (:55-58) | not sent |
| (derived) username = email, fullname = local-part | — | — | `hooks/useSetup.ts:108-113` | Username Length(3,50), `^[a-zA-Z0-9_\-\.]+$` — **no `@` allowed** (:136-141). **Suspected defect**: console sends the email as username, so create_admin should 400 ("Username contains invalid characters"). Verify. |

#### Actions
| Action | UI control | HTTP | Notes |
|---|---|---|---|
| Check setup status | page load / **Try again** | GET `/setup/status` | no auth; `RequestSizeLimit, Timeout` only |
| Create tenant | **Create tenant** ("Creating tenant…") | POST `/setup/create_tenant` | `ipRateLimit`; success toast then navigate `/setup/admin` (useSetup.ts:71-73) |
| Create admin + lock setup | **Complete setup** ("Creating admin…") | POST `/setup/create_admin` then POST `/setup/complete` | `ipRateLimit`; on success full reload `/` (useSetup.ts:114-119). Complete flips tenant from pending. |
| Sign in | **Sign in** | browser → identity `GET /oauth/authorize` (PKCE), then POST `/public-api/api/v1/oauth/token` on callback (`services/api/oauth/index.ts:40-152`) | disabled while `!signIn.canStart` |
| Callback retry | **Try again** | restarts authorize | if `!canStart` → `/login` |
| Logout | (user menu "Log out" elsewhere) / **Try again** on /logout | POST `/logout` (public, CSRF double-submit) then redirect `<identity>/oauth/end_session?client_id&post_logout_redirect_uri=<origin>/logout` (`services/api/auth/index.ts:36-57`) | failure recorded in sessionStorage `maintainerd.console.logout-incomplete` |
| Session probe | boot | GET `/account` | 401/403 → anonymous; `tenant_unavailable` 403 → tenant-unavailable screen |
| Tenant bootstrap | boot | GET `/tenant?domain=<host>` | public/internal `GET /tenant/` (no auth) |

#### Backend routes
| Method | Path | Guard |
|---|---|---|
| GET | `/setup/status` | mgmt base + RequestSizeLimit(1MB)+Timeout(30s); no JWT |
| POST | `/setup/create_tenant`, `/setup/create_admin`, `/setup/complete`, `/setup/register-control-service` | + `ipRateLimit`; setup token header when configured (`internal/setup/routes.go:14-33`) |
| POST | `/logout` (public) ; GET `/oauth/authorize`, POST `/oauth/token`, GET/POST `/oauth/end_session` (public) | public chain (CORSMiddleware) |
| GET | `/account/` (internal) | JWT, no permission |
| GET | `/tenant/`, `/tenant/{name}` | no auth |

---

<a id="c2"></a>

## 2. Console › Tenants

Route gate: `crud("/tenants","tenant",{rootOnly:true})` (access.ts:35) — root tenant only. On a **controlled instance** (`useControlledMode`) create/status/delete are hidden (TEN-017).

#### Routes
| Path | Page file | What it shows |
|---|---|---|
| `/tenants` | `pages/tenants/TenantsPage.tsx` → `components/TenantListing.tsx` | Title "Tenants". Table cols: Tenant, Status, Created (+row menu). Search name/display_name ("Search tenants by name or display name…"); filter **Status** = active/inactive/suspended (no `pending` option although pending tenants exist). Default sort created_at asc. **New Tenant** (hidden if controlled or no `tenant:create`). Empty: "No tenants yet". |
| `/tenants/create` | `pages/tenants/form/TenantAddOrUpdateForm.tsx` | Card "Basic information": Name, Display name, Description, Status. |
| `/tenants/:id` | `pages/tenants/details/TenantDetailsPage.tsx` | `TenantHeader` (Tenant ID, Name, Description, Created, Last updated; status badge; System badge), `TenantUrls` card "Access URLs" (Console URL + **Open console**, Login URL, copyable), tabs: **Members** only (`?tab=members`) → `members/MembersSettings.tsx` ("Tenant Members", search "Search members…", **Invite**, **Add Member**, member rows with role badge / "Added: {date}"). |
| `/tenants/:id/edit` | same form | Name disabled for system tenant / controlled; Status select disabled when editing; Submit disabled for system tenant. |

#### Forms
**Tenant add/edit** (schema `createTenantSchema`, `lib/validations/tenantSchema.ts`; mode onTouched)
| Field | Control | Req | Client validation | Server (`internal/tenant/validation_tenant.go`) |
|---|---|---|---|---|
| Name | FormSlugField | yes | required, min 3, max 63, `/^[a-z0-9]([a-z0-9-]*[a-z0-9])?$/`, not in RESERVED_TENANT_SLUGS (system, console, api, control-api, control, auth, www, admin, root, rabbitmq, prometheus, grafana, signoz) (tenantSchema.ts:23-37, 44, 48-62) | Required, Length(3,63), same regex, reserved (create only) (:72-79); update same minus reserved (:92-98). Rename moves console/login hosts (toast "renamed" with new URL). |
| Display name | text | yes | required, max 255 (:63-77) | no rule (client stricter by design) |
| Description | textarea | yes | required, min 8, max 200 (:78-83) | Required, Length(8,200) (:80-82,101-103) |
| Status | select Active/Inactive/Pending/Suspended | yes | oneOf active/inactive/pending/suspended (:84-87) | In(active,inactive,pending,suspended); required on update |
Server field errors mapped back via `applyServerErrors` (form.tsx ~178).

**Add Member** dialog (`details/members/AddMemberDialog.tsx`)
| Field | Control | Req | Client | Server (`internal/tenant/validation_member.go`) |
|---|---|---|---|---|
| Member Role | select Member/Admin/Owner | yes | — | Required, In(owner,admin,member) (:16-18) |
| Select User | searchable single-select list of membership candidates (system-tenant users, excluding existing members) | yes | "Please select a user"; submit disabled until selected | user_uuid required |

**Change role** dialog (`MemberRoleDialogs.tsx:37-70`): Role select (Member/Admin only); **Save role** disabled when unchanged. Server In(owner,admin,member).
**Invite member** dialog (`MemberRoleDialogs.tsx:86-128`): Email (text) — **Send invitation** disabled unless `/^\S+@\S+\.\S+$/`; Role (Member/Admin). Server: email Required, Length(3,255), Role In(…) (:25-32).
**Transfer Ownership** dialog (`TransferOwnershipDialog.tsx`): Select New Owner (searchable list of other active members; empty: "No other active members…"), Reason textarea (required only when `requireReason`, i.e. root IT reassigning) — submit disabled if no member or missing reason (:44,62). Sends PATCH role=owner + reason.

#### Actions
| Action | UI control | HTTP | Notes |
|---|---|---|---|
| List | listing | GET `/tenants?name&display_name&status&is_system&page&limit&sort_by&sort_order` (hooks/useTenants.ts:25-47) | `tenant:read` |
| View | row menu **View Details** / row click | GET `/tenants/{id}` | `tenant:read` |
| Create | **New Tenant** → **Create Tenant** | POST `/tenants` | `tenant:create` + SU; hidden when controlled |
| Edit | row **Edit Tenant** / header **Edit** → **Update Tenant** | PUT `/tenants/{id}` | `tenant:update` + SU; disabled for system tenant |
| Activate | row/header **Activate Tenant** (from inactive, suspended, pending) | PUT `/tenants/{id}/status` `{status:"active"}` | confirm dialog (plain); `tenant:update` + SU; hidden for system/controlled |
| Deactivate | **Deactivate Tenant** (from active) | PUT `/tenants/{id}/status` inactive | red confirm "Users will no longer be able to sign in." |
| Suspend | **Suspend Tenant** (from active, pending) | PUT `/tenants/{id}/status` suspended | red confirm |
| Delete | row/header **Delete Tenant** | DELETE `/tenants/{id}` body `{confirm_name}` | type-to-confirm tenant name; `tenant:delete` + SU; hidden for system/controlled; backend re-checks confirm_name |
| List members | Members tab | GET `/tenants/{id}/members?…` | `tenant:read` |
| Add member | **Add Member** | GET `/users/membership-candidates` + POST `/tenants/{id}/members` `{user_id, role}` | `tenant:update` + SU |
| Invite member | **Invite** → **Send invitation** | POST `/tenants/{id}/members/invites` `{email, role}` | `tenant:update` + SU; toast "Invitation sent to {email}" |
| Change role | member menu **Update Role** → **Save role** | PATCH `/tenants/{id}/members/{memberId}/role` `{role}` | `tenant:update` + SU; menu items gated by caller's member role (`useMemberPermissions`) |
| Transfer ownership | member menu **Transfer Ownership** | PATCH `/tenants/{id}/members/{newOwnerMemberId}/role` `{role:"owner", reason?}` | `tenant:update` + SU; old owner demoted |
| Remove member | member menu **Remove Member** | DELETE `/tenants/{id}/members/{memberId}` | confirm "Are you sure you want to remove "{name}"…"; deactivates their account in this tenant and signs out sessions; `tenant:update` + SU |

#### Backend routes (`internal/tenant/routes.go:41-102`)
| Method | Path | perm | SU |
|---|---|---|---|
| GET | `/tenants/`, `/tenants/{tenant_uuid}`, `/tenants/{id}/members/` | tenant:read | – |
| POST | `/tenants/` | tenant:create | SU |
| PUT | `/tenants/{id}`, `/tenants/{id}/status` | tenant:update | SU |
| DELETE | `/tenants/{id}` | tenant:delete | SU |
| POST | `/tenants/{id}/members/`, `/tenants/{id}/members/invites` | tenant:update | SU |
| PATCH | `/tenants/{id}/members/{tenant_member_uuid}/role` | tenant:update | SU |
| DELETE | `/tenants/{id}/members/{tenant_member_uuid}` | tenant:update | SU |
| GET | `/users/membership-candidates` (user module) | user perm | – |

---

<a id="c3"></a>

## 3. Console › Clients

Route gates: `/applications` any of client:read / workload-identity-federation:read; `crud("/clients","client")`.

#### Routes
| Path | Page file | What it shows |
|---|---|---|
| `/applications` | `pages/applications/ApplicationsPage.tsx` | Title "Applications"; tabs **Clients** / **Workload Identity** (`?tab=`), default clients |
| `/clients` | same, `defaultTab="clients"` → `pages/clients/components/ClientListing.tsx` | Cols: Client, Type, Status, Created. Search name/display_name. Filters: **Status** (active, inactive), **Client Type** (traditional, spa, mobile, m2m), **Type** (system, regular → `is_system`), **Registration** (self-registered→`registered_via=dcr`, operator→`console`) (hooks/useClients.ts:70-84). **New Client**. |
| `/clients/create` | `pages/clients/form/ClientAddOrUpdateForm.tsx` (+ `ClientOAuthSections.tsx`, `ClientUriSections.tsx`, `ClientCredentialsPanel.tsx`) | Basic Information; OAuth Flow Configuration; Token Configuration; Client Keys (private_key_jwt); Service Identity (m2m); Token Binding & Logout; Step-up & Session Security; Application URIs; Allowed Web Origins (spa); Metadata. After create of a confidential client: "Client created" panel with Client ID + Client secret shown once, **I have stored these credentials**. |
| `/clients/:clientId` | `pages/clients/details/ClientDetailsPage.tsx` | `ClientHeader` (Client UUID, Client Type, Domain, Branding, Allow registration, Created, Last updated; System/Default badges). Tabs: **Overview** (ClientInformation), **Identity Providers**, **Credentials**, **Config** (OAuth & Token Configuration, GET config), **URIs** ("URIs & Origins"), **APIs** ("API Permissions"), **Roles** ("Client Roles"), **Metadata**. |
| `/clients/:clientId/edit` | same form | "Edit {name}"; system clients show warning; includes `expected_updated_at` (optimistic concurrency). |

#### Forms
**Client add/edit** (schema `clientSchema`, `lib/validations/clientSchema.ts`; capabilities per type `pages/clients/form/clientTypeConfig.ts:73-139`)
| Field | Control | Req | Client validation | Server (`internal/client/validation_client.go`) |
|---|---|---|---|---|
| Name | FormSlugField | yes | required, 3–50, `/^[a-z0-9\-_]+$/` (clientSchema.ts:158-166) | Required, Length(3,50) (:23-25) — no pattern server-side |
| Display Name | text | yes | required, 8–200 (:167-172) | Required, Length(8,200) |
| Client Type | select SPA/Traditional/Mobile/M2M | yes | oneOf traditional/spa/mobile/m2m (:173-176) | In(...) |
| Status | select Active/Inactive | yes | oneOf active/inactive (:187-190) | In(active,inactive) |
| Domain | text | no | blank ok; 3–253; `^(https://)?host(:port)?(/.*)?$` (:63-64,179-186) | Length(3,253), clientDomainPattern (:37-42) |
| Grant Types | checkboxes (spa/trad/mobile: authorization_code, refresh_token; m2m: client_credentials) | ≥1 | min 1; no auth_code on m2m; no client_credentials on public (spa/mobile); no client_credentials with auth `none` (:193-210) | ValidateClientOAuthMatrix (client_matrix.go) |
| Response Types | checkbox "Code" (interactive types only) | if shown | ≥1 when shown (:211-216) | matrix |
| Token Endpoint Auth Method | select; public → `none` only (disabled); confidential → client_secret_basic, client_secret_post, private_key_jwt, client_secret_jwt, **tls_client_auth, self_signed_tls_client_auth** | yes | required; `none` forbidden on confidential; secret methods forbidden on public (:217-227) | **mTLS methods refused by server** (`clientAuthMethodIsUnimplemented`, client_matrix.go:44-51) but still offered in UI (`clientTypeConfig.ts:64-71`) and not rejected client-side → 400 on save |
| Allowed Scopes | FormScopeField (comma/space separated, Browse) | when client_credentials | ≥1 scope if client_credentials; no wildcard scope (`*`, `*:*`) (:228-240) | wildcard refused (ECO-019) |
| Require Consent | switch | – | boolean | |
| Branding template | select ("Use tenant's active branding" default) | – | – | branding UUID valid when set |
| Allow registration | switch | – | – | |
| Allow magic-link sign-in | switch | – | – | |
| Require PKCE | switch (forced on, disabled for spa/mobile; hidden for m2m) | – | – | |
| Access Token Lifetime (s) | number | yes | >0 (:248-251) (hint says 300-86400 but not enforced client-side) | config validation |
| Refresh Token Lifetime (s) | number | yes | >0 and ≥ access TTL (:252-259) | `chk_clients_token_ttl_order` |
| Refresh Token Rotation / MRRT | switches | – | – | |
| JWKS URL | url (Client Keys card) | if private_key_jwt and no inline JWKS | absolute, https, no fragment, ≤2048; not both with inline (:280-288,375-394) | validateAdvancedClientConfig |
| Inline JWK Set | textarea | see above | valid JSON object with non-empty `keys[]`, each has `kty`, no private members d/p/q/dp/dq/qi/k; not both sources (:264-279,345-373) | server rejects private JWK |
| Acts as service | select (m2m only; "Not a service credential") | – | – | service UUID valid |
| Require DPoP | switch | – | – | |
| Back-channel Logout URI | url | if "Include session ID" on | – | ≤2048 (:70-74) |
| Include the session ID in back-channel logout | switch | – | requires back-channel URI (:295-300) | |
| Front-channel Logout URI | url | – | – | ≤2048 |
| Required Authentication Level (ACR) | select Inherit / ACR 1 / "Require step-up — MFA (ACR 2)" | – | – | |
| ID Token Signature Algorithm | select (Inherit default…) | – | – | |
| Session Idle / Absolute Timeout (s) | number (blank = inherit) | – | numeric; absolute ≥ idle (:306-318) | `chk_clients_session_timeout_order` |
| Redirect URIs | repeatable URI list (spa/trad/mobile) | – (auth code not enforced at create) | per-type: no javascript:/data:/vbscript:/file:, no `#`, absolute, no userinfo, https; http only loopback 127.0.0.1/[::1]; custom scheme only for mobile & reverse-domain (:81-125,323-331) | ClientURIsReplaceRequestDTO: each 5–2048 chars, ≤100 per type (:156-168) |
| Allowed Logout URLs | repeatable URI list | – | none | same |
| Additional Web Origins | repeatable URI list (spa only) | – | none client-side (hint: origin only) | same |
| Metadata | key/value rows **Add Field** | – | – | config ≤16KB |
Save flow: POST/PUT client, then PUT `/clients/{id}/uris` (replace). On create, URI failure → toast "Client created, but its URIs were not saved…" and navigate to edit (ClientAddOrUpdateForm.tsx:152-240).

**Connect identity providers** dialog (`details/components/ConnectProviderDialog.tsx`): multi-select checklist + search + Select All/Deselect All; "Please select at least one identity provider". Server `AddClientIdentityProviderRequestDTO`: IdP UUID required, display_order ≥0.
**Connection inline edit** (Identity Providers tab, Edit Connection/Done): **Allow token exchange** switch, **Display Order** number (NaN ignored). Server display_order Min(0) (validation_client.go ~186).
**Add API to Client** dialog (`AddClientApiDialog.tsx`): Select an API (searchable), Select Permissions checklist (+Select All, search). Server: APIUUIDs required.
**Add Permissions to {api}** dialog (`AddClientApiPermissionsDialog.tsx`): permission checklist, ≥1 ("Please select at least one permission").
**Assign Roles to Client** dialog (`AssignClientRolesDialog.tsx`): role checklist (System/Default badges), ≥1.

#### Actions
| Action | UI control | HTTP | Notes |
|---|---|---|---|
| List | listing | GET `/clients?…` | client:read |
| View | **View Details** / row click | GET `/clients/{id}` | client:read |
| Create | **New Client** → **Create Client** | POST `/clients` (+ PUT `/clients/{id}/uris`) | client:create + SU; secret shown once |
| Edit | **Edit Client** / header **Edit** → **Update Client** | PUT `/clients/{id}` (+ PUT `/clients/{id}/uris`) | client:update + SU; URI replace needs client:uri:create+update+delete (all three) + SU |
| Activate | **Activate Client** (not system, inactive) | PUT `/clients/{id}/status` `{status:"active"}` | plain confirm; client:update + SU |
| Deactivate | **Deactivate Client** (not system, not default) | PUT `/clients/{id}/status` inactive | red confirm |
| Delete | **Delete Client** (not system/default) | DELETE `/clients/{id}` | type-to-confirm client name; client:delete + SU |
| Rotate secret | Credentials tab **Rotate Secret** → dialog "Rotate Client Secret" | POST `/clients/{id}/rotate-secret` `{grace_period_hours:24}` | client:secret:rotate + SU; server grace 0–168h; new secret shown once with **Copy**; old secret valid 24h |
| Copy client UUID / secret | copy buttons | – | clipboard toast |
| View config | Config tab | GET `/clients/{id}/config` | client:config:read |
| View URIs | URIs tab | GET `/clients/{id}/uris` | client:uri:read |
| Connect IdP(s) | IdP tab **Connect provider** → **Connect** | POST `/clients/{id}/identity_providers` (one per selected) | client:identity_provider:create + SU |
| Update connection | **Edit Connection** (toggle **Allow token exchange**, **Display Order**) | PUT `/clients/{id}/identity_providers/{connId}` | client:identity_provider:update + SU |
| Disconnect IdP | **Disconnect** → "Disconnect Identity Provider" | DELETE `/clients/{id}/identity_providers/{connId}` | confirm; client:identity_provider:delete + SU |
| Add API | APIs tab **Add API** | POST `/clients/{id}/apis` then POST `/clients/{id}/apis/{apiId}/permissions` | client:api:create / client:api:permission:create + SU |
| Add API permission | **Add Permission** | POST `/clients/{id}/apis/{apiId}/permissions` | client:api:permission:create + SU |
| Remove API | **Remove API** → "Remove API from Client" | DELETE `/clients/{id}/apis/{apiId}` | confirm; client:api:delete + SU |
| Remove API permission | **Remove Permission** → **Remove** | DELETE `/clients/{id}/apis/{apiId}/permissions/{permId}` | confirm; client:api:permission:delete + SU |
| Assign roles | Roles tab **Assign Role** → **Assign Roles** | POST `/clients/{id}/roles` (one per role) | client:role:create + SU |
| Remove role | role menu **Remove from Client** | DELETE `/clients/{id}/roles/{roleId}` | confirm "Remove Role from Client"; client:role:delete + SU |

#### Backend routes (`internal/client/routes.go:21-121`)
| Method | Path (`/clients/…`) | perm | SU |
|---|---|---|---|
| GET | `/`, `/{id}` | client:read | – |
| POST | `/` | client:create | SU |
| PUT | `/{id}`, `/{id}/status` | client:update | SU |
| DELETE | `/{id}` | client:delete | SU |
| POST | `/{id}/rotate-secret` | client:secret:rotate | SU |
| GET | `/{id}/config` | client:config:read | – |
| GET | `/{id}/uris` | client:uri:read | – |
| POST / PUT / DELETE | `/{id}/uris`, `/{id}/uris/{uri}`, `/{id}/uris/{uri}` | client:uri:create / update / delete | SU |
| PUT | `/{id}/uris` (replace) | all of uri:create+update+delete (3 PermissionMiddleware) | SU |
| GET/POST/PUT/DELETE | `/{id}/identity_providers[/{conn}]` | client:identity_provider:read/create/update/delete | SU on writes |
| GET/POST/DELETE | `/{id}/apis[/{api}]` | client:api:read/create/delete | SU on writes |
| GET/POST/DELETE | `/{id}/apis/{api}/permissions[/{perm}]` | client:api:permission:read/create/delete | SU on writes |
| GET/POST/DELETE | `/{id}/roles[/{role}]` | client:role:read/create/delete | SU on writes |

---

<a id="c4"></a>

## 4. Console › APIs and services

Route gates: `/apis-resources` any of service:read/api:read/policy:read; `crud("/services","service")`, `crud("/apis","api")`.

#### Routes
| Path | Page file | What it shows |
|---|---|---|
| `/apis-resources` | `pages/apis-resources/ApisResourcesPage.tsx` | "APIs & Resources"; tabs **Services** / **APIs** / **Policies** (`?tab=`) default services |
| `/services` | same, defaultTab services → `pages/services/components/ServiceListing.tsx` | Cols: Service, Status, Version, APIs, Policies, Created. Filters **Status** (active, maintenance, deprecated, inactive), **Type** (system, regular). **New Service**. |
| `/services/create` | `pages/services/form/ServiceAddOrUpdateForm.tsx` | Basic Information |
| `/services/:serviceId` | `pages/services/details/ServiceDetailsPage.tsx` | `ServiceHeader` (Service Name, Version, Created, Last updated, Type System/Custom). Tabs **APIs** ("Service APIs", GET `/apis?service_id=`, row View Details), **Policies** ("Applied Policies", **Add Policy**, Remove from Service). |
| `/services/:serviceId/edit` | same form | |
| `/apis` | ApisResourcesPage defaultTab apis → `pages/apis/components/ApiListing.tsx` | Cols: API, Service, Status, Created. Filters **Status**, **Type**. **New API**. |
| `/apis/create` | `pages/apis/form/ApiAddOrUpdateForm.tsx` | Basic Information |
| `/apis/:apiId` | `pages/apis/details/ApiDetailsPage.tsx` | `ApiHeader` (API Name, Identifier, Service, Created, Last updated, Type System/Custom API). Tab **Permissions** ("Permissions assigned to this API", **Add Permission**, per-row Edit/Delete for non-system). |
| `/apis/:apiId/edit` | same form | Identifier disabled; "Add permissions in the access token" switch (edit only). |

#### Forms
**API add/edit** (`lib/validations/apiSchema.ts`)
| Field | Control | Req | Client | Server (`internal/iam/validation_api.go`) |
|---|---|---|---|---|
| API Name | FormSlugField | yes | 3–50, `/^[a-z0-9-]+$/` (apiSchema.ts:41-52) | Required, Length(3,50) (:15-16) |
| Display Name | text | yes | 3–50 (:53-57) | Required, Length(3,50) |
| Identifier (audience) | text; disabled on edit | no | ≤255; empty or `https://host…` or `urn:…`, no `#`, no surrounding spaces (:27-37,77-82) | Length(0,255) (:35) |
| Description | textarea | no | ≤200 (:60-64) | Length(0,200) |
| Service | searchable select | yes | required (:72-74) | Required |
| Status | select Active/Inactive | yes | oneOf (:65-68) | In(active,inactive) |
| Add permissions in the access token | switch, **edit only** | – | – | `include_permissions_in_token` sent only on update (form.tsx:168-175); create always server default |

**Service add/edit** (`lib/validations/serviceSchema.ts`)
| Field | Control | Req | Client | Server (`validation_service.go`) |
|---|---|---|---|---|
| Service Name | FormSlugField | yes | 3–50, `/^[a-z0-9-]+$/` (:27-35) | Required, Length(3,50) |
| Display Name | text | yes | 3–100 (:36-46) | Length(3,100) |
| Description | textarea | no | ≤255 (:50-56) | ≤255 |
| Version | text | yes | required, ≤20 (:59-62) | Required, Length(1,20) |
| Status | select Active/Maintenance/Deprecated/Inactive | yes | oneOf (:23,63-66) | In(4 values) |

**Permission add/edit** dialog on API details (`pages/apis/details/components/PermissionFormDialog.tsx`, `permissionSchema`) — see Permissions for rules; fields Permission Name, Description, Status; `api_id` from the page.
**Assign Policies to Service** dialog (`pages/services/details/components/PolicyAssignDialog.tsx`): policy checklist + search + Select all; caps display ("Showing the first {shown} of {total}"); ≥1.

#### Actions
| Action | UI control | HTTP | Notes |
|---|---|---|---|
| List services | Services tab | GET `/services?…` | service:read |
| View service | **View Details** | GET `/services/{id}` | |
| Create service | **New Service** → **Create Service** | POST `/services` | service:create (no SU) |
| Edit service | **Edit Service** / **Edit** → **Update Service** | PUT `/services/{id}` | service:update + SU; non-system only |
| Service status | **Activate Service** / **Set Maintenance** / **Deprecate Service** / **Deactivate Service** (all except current) | PUT `/services/{id}/status` `{status}` | confirm; service:update + SU; hidden for system |
| Delete service | **Delete Service** | DELETE `/services/{id}` | type-to-confirm name; service:delete + SU |
| Assign policies | Policies tab **Add Policy** → **Assign Policies** | POST `/services/{id}/policies/{policyId}` (per policy) | service:policy:assign + SU |
| Remove policy | **Remove from Service** → **Remove** | DELETE `/services/{id}/policies/{policyId}` | confirm; service:policy:remove + SU |
| List APIs | APIs tab | GET `/apis?…` | api:read |
| View API | **View Details** | GET `/apis/{id}` | |
| Create API | **New API** → **Create API** | POST `/apis` | api:create (no SU) |
| Edit API | **Edit API** / **Edit** → **Update API** | PUT `/apis/{id}` | api:update + SU; non-system |
| API status | **Activate API** / **Deactivate API** | PUT `/apis/{id}/status` | confirm; api:update + SU; hidden for system |
| Delete API | **Delete API** | DELETE `/apis/{id}` | type-to-confirm name; api:delete + SU; non-system |
| Add permission | API Permissions tab **Add Permission** → **Create Permission** | POST `/permissions` `{…, api_id}` | permission:create |
| Edit permission | **Edit Permission** → **Update Permission** | PUT `/permissions/{id}` | permission:update + SU; non-system |
| Delete permission | **Delete Permission** | DELETE `/permissions/{id}` | type-to-confirm permission name; permission:delete + SU |

#### Backend routes (`internal/iam/routes.go`)
| Method | Path | perm | SU |
|---|---|---|---|
| GET | `/apis/`, `/apis/{id}` | api:read | – |
| POST | `/apis/` | api:create | – |
| PUT | `/apis/{id}`, `/apis/{id}/status` | api:update | SU |
| DELETE | `/apis/{id}` | api:delete | SU |
| GET | `/services/`, `/services/{id}` | service:read | – |
| POST | `/services/` | service:create | – |
| PUT | `/services/{id}`, `/services/{id}/status` | service:update | SU |
| DELETE | `/services/{id}` | service:delete | SU |
| POST / DELETE | `/services/{id}/policies/{policy_uuid}` | service:policy:assign / service:policy:remove | SU |
| GET | `/services/me/policy-bundle`; POST `/authorize` | service token (`requireSelfAudience`, TokenTenantStatus), not console | – |

---

<a id="c5"></a>

## 5. Console › Permissions

Route gate: `/permissions` → permission:read.

#### Routes
| Path | Page file | What it shows |
|---|---|---|
| `/permissions` | `pages/permissions/PermissionsPage.tsx` → `components/PermissionListing.tsx` | Cols: Name, Description, API, Status, Type (System), Created. Search "Search permissions by name or description…". Filters **Status** (active, inactive), **Type** (system, regular). **New Permission** opens dialog. No row actions (edit/delete live on API details). |

#### Forms
**Add Permission** dialog (`components/PermissionCreateDialog.tsx`, `permissionWithApiSchema`)
| Field | Control | Req | Client (`lib/validations/permissionSchema.ts`) | Server (`internal/iam/validation_permission.go`) |
|---|---|---|---|---|
| API | searchable select | yes | required (:63-68) | Required (:87) |
| Permission Name | text ("e.g., users:read, posts:write") | yes | 3–50, `/^[a-z0-9]+([_-][a-z0-9]+)*(:[a-z0-9]+([_-][a-z0-9]+)*)+$/` (:36-47) | Length(3,50), same but **1–3 colon segments** `{1,3}` (:19,47-49) — client accepts 4+ segments (e.g. `a:b:c:d:e`) → server 400 |
| Description | textarea | **yes (client)** | required, ≤200 (:48-51) | optional, ≤200 (:80) |
| Status | select Active/Inactive | yes | oneOf (:52) | In(active,inactive) |

#### Actions
| Action | UI control | HTTP | Notes |
|---|---|---|---|
| List | listing | GET `/permissions?…` | permission:read |
| Create | **New Permission** → **Create Permission** | POST `/permissions` | permission:create (no SU) |
| (Edit/Delete) | via API details | PUT/DELETE `/permissions/{id}` | see APIs |
| (unused by console) | – | PUT `/permissions/{id}/status`, GET `/permissions/{id}` | permission:update+SU / read |

#### Backend routes (`internal/iam/routes.go:57-86`)
| Method | Path | perm | SU |
|---|---|---|---|
| GET | `/permissions/`, `/permissions/{id}` | permission:read | – |
| POST | `/permissions/` | permission:create | – |
| PUT | `/permissions/{id}`, `/permissions/{id}/status` | permission:update | SU |
| DELETE | `/permissions/{id}` | permission:delete | SU |

---

<a id="c6"></a>

## 6. Console › Roles

Route gates: `/user-management` any of user:read/role:read/user:invite; `crud("/roles","role")`.

#### Routes
| Path | Page file | What it shows |
|---|---|---|
| `/roles` | `pages/user-management/UserManagementPage.tsx` defaultTab roles → `pages/roles/components/RoleListing.tsx` | Tabs Users / Roles / Invitations. Roles cols: Role (System + Default badges), Status, Created. Filter **Status**. **New Role**. |
| `/roles/create` | `pages/roles/form/RoleAddOrUpdateForm.tsx` | Basic Information |
| `/roles/:roleId` | `pages/roles/details/RoleDetailsPage.tsx` | `RoleHeader` (Type System/Custom Role, Default "Default role assigned to new users", Created, Last updated). Tabs **Permissions** (grouped, "API: {name}", Add/Remove), **Users** (GET `/users?role_id=…`, Add Users / Remove from Role), **Policies** (Attach policy / Detach; system roles read-only note). |
| `/roles/:roleId/edit` | same form | name disabled for system; submit disabled for system |

#### Forms
**Role add/edit** (`lib/validations/roleSchema.ts`)
| Field | Control | Req | Client | Server (`internal/iam/validation_role.go`) |
|---|---|---|---|---|
| Name | FormSlugField | yes | 3–20, `/^[a-z0-9:-]+$/` (:5-13) | Required, Length(3,20), same regex (:11,16-18) |
| Status | select Active/Inactive | yes | oneOf (:18-21) | In(active,inactive) |
| Description | textarea | no | ≤100 (:14-17) | ≤100 |

**Add Permissions to Role** dialog (`details/components/AddRolePermissionsDialog.tsx`): Select API (searchable, capped "Showing the first {shown} of {total} APIs"), Select Permissions checklist (+Select all, search, capped list); ≥1 ("Please select at least one permission"). Server: permission UUIDs Required, 1–200 per request (validation_role.go:30-35).
**Assign Users to Role** dialog (`AssignUsersToRoleDialog.tsx`): user checklist + Select All; ≥1.
**Attach a policy** dialog (`RolePoliciesTab.tsx:~120-131`): Policy select; **Attach**.

#### Actions
| Action | UI control | HTTP | Notes |
|---|---|---|---|
| List | Roles tab | GET `/roles?…` | role:read |
| View | **View Details** | GET `/roles/{id}` | |
| Create | **New Role** → **Create Role** | POST `/roles` | role:create (no SU) |
| Edit | **Edit Role** / **Edit** → **Update Role** | PUT `/roles/{id}` | role:update + SU |
| Activate | **Activate Role** (not system, inactive) | PUT `/roles/{id}/status` active | plain confirm; role:update + SU |
| Deactivate | **Deactivate Role** (not system, not default) | PUT `/roles/{id}/status` inactive | red confirm "It can no longer be assigned to users." |
| Delete | **Delete Role** (not system/default) | DELETE `/roles/{id}` | type-to-confirm role name; role:delete + SU |
| Add permissions | Permissions tab **Add Permission** → **Add Permissions** | POST `/roles/{id}/permissions` `{permission_ids}` | role:permission:create + SU |
| Remove permission | **Remove Permission** → **Remove** | DELETE `/roles/{id}/permissions/{permId}` | confirm; role:permission:delete + SU |
| Assign users | Users tab **Add Users** → **Assign** | POST `/users/{userId}/roles` `{role_ids:[roleId]}` per user | user module perm + SU |
| Remove user | **Remove from Role** → **Remove** | DELETE `/users/{userId}/roles/{roleId}` | confirm; SU |
| Attach policy | Policies tab **Attach policy** → **Attach** | POST `/roles/{id}/policies/{policyId}` | **role:permission:create** + SU (reuses permission perm) |
| Detach policy | **Detach** → "Detach policy" | DELETE `/roles/{id}/policies/{policyId}` | confirm; role:permission:delete + SU |

#### Backend routes (`internal/iam/routes.go:149-192`)
| Method | Path | perm | SU |
|---|---|---|---|
| GET | `/roles/`, `/roles/{id}`, `/roles/{id}/permissions`, `/roles/{id}/policies` | role:read | – |
| POST | `/roles/` | role:create | – |
| PUT | `/roles/{id}`, `/roles/{id}/status` | role:update | SU |
| DELETE | `/roles/{id}` | role:delete | SU |
| POST / DELETE | `/roles/{id}/permissions[/{perm}]` | role:permission:create / delete | SU |
| POST / DELETE | `/roles/{id}/policies/{policy_uuid}` | role:permission:create / delete | SU |
| GET/POST/DELETE | `/users/{user_uuid}/roles[/{role}]` | user perms | SU on writes |

---

<a id="c7"></a>

## 7. Console › Policies

Route gate: `crud("/policies","policy")`.

#### Routes
| Path | Page file | What it shows |
|---|---|---|
| `/policies` | ApisResourcesPage defaultTab policies → `pages/policies/components/PolicyListing.tsx` | Cols: Policy, Status, Version, Created. Filters **Status**, **Type** (system, regular). **New Policy**. |
| `/policies/create` | `pages/policies/form/PolicyAddOrUpdateForm.tsx` (+ `form/components/StatementField.tsx`) | Basic Information; Policy Statements (**Add Statement**, per statement: Statement ID, Effect, Resources list, Actions list, Remove) |
| `/policies/:policyId` | `pages/policies/details/PolicyDetailsPage.tsx` | `PolicyHeader` (Type, Policy Version, Document Version, Created, Last updated). Tabs **Statements** (expand/collapse, wildcard/pattern annotations), **Services ({count})**, **Roles** ("Attached Roles"), **History** ("Version History", per-version **View**). |
| `/policies/:policyId/edit` | same form | + "Change Reason" card; name disabled for system; submit disabled for system |

#### Forms
**Policy add/edit** (`lib/validations/policySchema.ts`)
| Field | Control | Req | Client | Server (`internal/iam/validation_policy.go`) |
|---|---|---|---|---|
| Policy Name | text | yes | 3–150, `/^[a-z0-9_:/\\-]+$/` (:51,62-70) | Length(3,150), same regex (:40,114-116) |
| Version | text | yes | required, ≤20, non-blank `\S` (:80-86) | Required, Length(1,20) |
| Description | textarea | no | ≤500 (:73-76) | ≤500 |
| Status | select Active/Inactive | yes | oneOf (:87-90) | In(active,inactive) |
| Statements | repeatable group | ≥1 | min 1 (:38-44) | 1–100 statements (`maxPolicyStatements=100`) |
| ↳ Statement ID (sid) | input | no | ≤128, `/^[A-Za-z0-9_.-]*$/` (:14-17); blank omitted on submit | ≤128, same charset (:29,60-61) |
| ↳ Effect | select Allow/Deny | yes | oneOf allow/deny (:18-21) | In(allow,deny) |
| ↳ Resources | repeatable inputs **Add Resource** | ≥1 | each non-empty, min 1 (:27-31) | 1..maxEntries |
| ↳ Actions | repeatable inputs **Add Action** | ≥1 | each non-empty, min 1 (:22-26) | 1..maxEntries, `^[^\s]+$` (no spaces) — client does not reject spaces |
| (document.version) | fixed "v1" | – | – | In("v1") |
| Reason for this change | textarea (edit only) | no | – | `change_reason` stored on history row |

#### Actions
| Action | UI control | HTTP | Notes |
|---|---|---|---|
| List | listing | GET `/policies?…` | policy:read |
| View | **View Details** | GET `/policies/{id}` | |
| Create | **New Policy** → **Create Policy** | POST `/policies` | policy:create (no SU) |
| Edit | **Edit Policy** / **Edit** → **Update Policy** | PUT `/policies/{id}` (+change_reason) | policy:update + SU; non-system |
| Activate | **Activate Policy** | PUT `/policies/{id}/status` | confirm; policy:update + SU; non-system |
| Deactivate | **Deactivate Policy** | PUT `/policies/{id}/status` | red confirm "Services using it will no longer…" |
| Delete | **Delete Policy** | DELETE `/policies/{id}` | type-to-confirm name; policy:delete + SU |
| Services tab | tab | GET `/policies/{id}/services?…` | policy:read |
| Roles tab | tab | GET `/policies/{id}/roles` | policy:read |
| History | tab / **View** | GET `/policies/{id}/history`, `/policies/{id}/history/{version}` | policy:read |

#### Backend routes (`internal/iam/routes.go:99-138`)
| Method | Path | perm | SU |
|---|---|---|---|
| GET | `/policies/`, `/{id}`, `/{id}/services`, `/{id}/roles`, `/{id}/history`, `/{id}/history/{version_number}` | policy:read | – |
| POST | `/policies/` | policy:create | – |
| PUT | `/policies/{id}`, `/policies/{id}/status` | policy:update | SU |
| DELETE | `/policies/{id}` | policy:delete | SU |

---

<a id="c8"></a>

## 8. Console › Users

#### Routes
| path | component | shows |
|---|---|---|
| `/user-management` | `pages/user-management/UserManagementPage.tsx` | "User Management". Tabs "Users" / "Roles" / "Invitations". `?tab=` selects one; changing tabs navigates to `/user-management?tab=X`. UI gate: any of `user:read`, `role:read`, `user:invite`. |
| `/users` | same, `defaultTab="users"` | Users tab (`pages/users/components/UserListing.tsx`). UI gate `user:read`. |
| `/users/create` | `pages/users/form/UserAddOrUpdateForm.tsx` | "Create User". Cards: "Account", "Custom Metadata". UI gate `user:create`. |
| `/users/:userId` | `pages/users/details/UserDetailsPage.tsx` | Header card (name or username, status badge, `@username`; Email + Verified/Not verified, Phone + verified mark or "—", Tenant (display name + slug), Created, Last updated). Deletion notice (when `deletion_scheduled_for` is set). Tabs (`?tab=`, default `profiles`): Profiles, Roles, Identities, MFA, Sessions, Activity, Consents, Trusted Devices, Metadata. Not found: "User not found"-style DetailLayout. |
| `/users/:userId/edit` | `pages/users/form/UserAddOrUpdateForm.tsx` | "Edit {name}" (while loading: "Edit User"). No password field. Not found: "User not found" + back button. UI gate `user:update`. |

**Listing** (`UserListing.tsx`, `UserColumns.tsx`)
- Columns: Username (avatar initials + username), Status (badge; "deleted" when `deleted_at` is set), Created (relative + numeric date), row actions. Sortable via column header; the default sort is `created_at` **ascending** (oldest first).
- Search placeholder "Search users by name, username, email, or phone…". The term is sent as `search=` (server `q.Get("search")`, `internal/user/handler_user.go:72`).
- Filters: **Status** (active, inactive, pending, suspended → `status=`) and **Show** (deleted → `deleted=true` via `useUsersList`, `hooks/useUsers.ts`). Both are single-select (clamped).
- Pagination: server-side, 10 per page by default.
- Row click opens `/users/{id}`, except for a deleted user (no navigation).
- "New User" button appears only if `canAccess("/users/create")` (`user:create`). Empty state: "No users yet" / "Add your first user to start managing accounts, authentication, and security settings."
- **Bulk actions: none.**

#### Forms

**F-U1 User create/edit** (`pages/users/form/UserAddOrUpdateForm.tsx`; schema `lib/validations/userSchema.ts:34-72`; `mode: onTouched`, `reValidateMode: onChange`)

| field | control | req | client validation | server (`internal/user/validation_user.go`) |
|---|---|---|---|---|
| Username ("e.g., john.doe", hint "Unique username for login") | text | yes | required "Username is required"; min 3 "Username must be at least 3 characters"; max 50 "Username must not exceed 50 characters"; regex `/^[a-zA-Z0-9._-]+$/` "Username must contain only letters, numbers, dots, underscores and hyphens" (userSchema.ts:36-46) | Required, Length(3,50) (:26 create, :58 update). Service `valid.UsernameCharset` allows only letters, digits, `. _ -` (service_user.go:440). Duplicate → error mapped onto the field. |
| Email (hint "User's email address") | email | yes | required "Email is required"; max 254 "Email must not exceed 254 characters"; `isValidEmail` = len ≤254 and `/^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$/` → "Invalid email address" (userSchema.ts:47-53; regex.ts:1,72-75) | **Optional** on the server (`*string`, validated only when non-empty, `valid.IsValidEmail`) (:27-36). Client is stricter. |
| Phone ("Optional — select country code and enter local number") | country + number (`FormPhoneFieldWithCountry`) | no | blank → undefined; `isValidPhone`: 7–15 digits and `/^\+?[1-9][\d\s\-().]{6,20}$/` → "Invalid phone number format" (userSchema.ts:54-60; regex.ts:64,77-81) | when non-empty, `valid.IsValidPhoneNumber` ("phone must be a valid phone number") (:37-46) |
| Status ("Select status") | select: Active / Inactive / Pending / Suspended (default Active) | yes | oneOf active/inactive/pending/suspended "Invalid status"; "Status is required" (:68-71) | Required, In(active,inactive,pending,suspended) (:51, :79) |
| Password ("Enter a strong password"), **create only** | password + live policy checklist (`FormPasswordFieldWithPolicy`) | yes (create) | required "Password is required"; min = tenant `password_config.min_length` (default 8) "Password must be at least {min} characters"; max = `max_length` (default 128) "Password must not exceed {max} characters"; when the policy flag is set (default true): `[A-Z]` "…one uppercase letter", `[a-z]` "…one lowercase letter", `[0-9]` "…one number", `[!@#$%^&*()_+\-=[\]{};':"\\|,.<>/?]` "…one special character" (userSchema.ts:6-32,61-67) | Required, Length(1,4096). The tenant password policy (strength, common-password list, HIBP, history) is applied by the service (:47-50). A server rejection is keyword-mapped onto the field. |
| Custom Metadata ("Add Field"; key/value rows) | `MetadataFieldEditor` | no | key ≤25 chars ("\"{key}\" — key must not exceed 25 characters"); `/^[a-z0-9-]+$/` ("\"{key}\" — only lowercase letters, numbers, and hyphens allowed"); duplicates ("Duplicate keys: {keys}"). Blank keys are ignored. An error blocks submit with a toast (`hooks/useMetadataFields.ts:32-79`). | `metadata` must be a JSON object (`metadataObject`, :16-22) |

- Buttons: "Cancel" (guarded) and "Create User" / "Update User". On success: toast "User created successfully" / "User updated successfully", then return to `location.state.from` or `/users`.
- Unsaved-changes guard (back, Cancel, browser leave): "Discard changes?" / "You have unsaved changes. If you leave now, they will be lost." / buttons "Discard changes", "Keep editing".
- Payload: POST `{username,email,phone?,password,status,metadata}`; PUT `{username,email,phone?,status,metadata}`. **QA:** `phone: data.phone || undefined`, so clearing the phone on edit omits the field and the server likely keeps the old number.

**F-U2 Profile create/edit dialog** (`pages/users/details/components/ProfileFormDialog.tsx`; schema `lib/validations/userProfileSchema.ts:26-48`; `mode: onSubmit`)

| field | control | req | client | server (`internal/user/validation_profile.go:13-29`) |
|---|---|---|---|---|
| First Name | text, maxLength 100 | yes | trimmed; "First name is required"; max 100 "First name must be at most 100 characters" | Required, RuneLength 1-100 |
| Middle Name | text, maxLength 100 | no | max 100 | NilOrNotEmpty, ≤100 |
| Last Name | text, maxLength 100 | no | max 100 | ≤100 |
| Display Name | text, maxLength 100 | no | max 100 | ≤100 |
| Gender | select (`genderOptions`) | no | oneOf male/female/other/prefer_not_to_say "Invalid gender" | In(same) |
| Birthdate | date | no | `/^\d{4}-\d{2}-\d{2}$/` "Birthdate must be in YYYY-MM-DD format" | `time.Parse("2006-01-02")` |
| Profile URL ("https://example.com/avatar.png") | url, maxLength 1000 | no | http(s) URL "Enter a valid URL starting with http:// or https://"; max 1000 | `validateProfileURLField`, ≤1000 |
| Custom Metadata (Key / Value rows, "Add Field", remove ×; empty state "noMetadata") | inputs | no | same metadata rules as F-U1; the submit button is disabled while there is a metadata error | — |

- Server-only fields the dialog does not expose: email (≤255), timezone (≤50), language (≤10).
- Buttons: "Cancel"; "Create Profile" / "Update Profile" ("saving" label while busy).
- Toasts: "Profile created successfully" / "Profile updated successfully".

**F-U3 Assign Roles dialog** (`AssignUserRolesDialog.tsx`)

| field | control | req | client | server |
|---|---|---|---|---|
| Roles | checkbox list. It fetches `GET /roles?page=1&limit=100&sort_by=name&sort_order=asc` while open and hides roles already assigned. Search box "Search roles…" filters name/description locally. "Select All" / "Deselect All". Counter "{n} role(s) selected". | ≥1 | empty → toast "Please select at least one role"; the submit button is disabled at 0 | `UserAssignRolesRequestDTO`: `role_ids` Required, **Length(1,10)** (validation_user.go:110-114). **QA: "Select All" can select up to 100 roles → a 400 when more than 10 are selected.** |

- Empty states: "No roles found matching your search" / "All available roles are already assigned". Loading: "Loading roles…".
- Buttons: "Cancel"; "Assign Roles" ("Assigning…" while busy).
- Toast: "{n} role assigned successfully" / "{n} roles assigned successfully".

#### Actions (exact English; confirm = title / body / button)

**Listing row menu** (`pages/users/components/UserActions.tsx`). No per-action permission gating in the UI (only Create is gated).

| action | UI control | HTTP | notes |
|---|---|---|---|
| View | "View Details" | — | `/users/{id}` |
| Edit | "Edit User" | — | `/users/{id}/edit` |
| Activate (from inactive) | "Activate User" | PATCH `/users/{id}/status` `{status:"active"}` | CD "Activate User" / "Are you sure you want to activate this user? They will be able to sign in and access the system." / "Activate User". Toast "User status updated to active". `user:update` + SU. |
| Activate (from suspended) | "Activate User" | same | body "Are you sure you want to activate this suspended user? They will be able to sign in again." |
| Activate (from pending) | "Activate User" | same | body "Are you sure you want to activate this pending user? They will be able to sign in and access the system." |
| Deactivate (active only) | "Deactivate User" (red) | PATCH …/status `{status:"inactive"}` | CD (destructive variant) "Deactivate User" / "Are you sure you want to deactivate this user? They will no longer be able to sign in." / "Deactivate User". Toast "User status updated to inactive". SU. |
| Suspend (active only) | "Suspend User" (red) | PATCH …/status `{status:"suspended"}` | CD "Suspend User" / "Are you sure you want to suspend this user? This is typically used for security concerns or policy violations. They will be immediately logged out and cannot sign in." Toast "User status updated to suspended". SU. |
| Delete | "Delete User" (red, after separator) | DELETE `/users/{id}` | TCD "Delete User" / "This will permanently delete this user account, including their profile, authentication data, and activity history." Type fullname or username; button "Delete". Toast "User deleted successfully". `user:delete` + SU. |
| Request erasure (soft-deleted row only; the only item shown) | "Request Erasure" | POST `/users/{id}/erasure-requests` | TCD "Request Data Erasure" / "This schedules irreversible anonymization of all personal data for this deleted user in 30 days." / "Schedule Erasure". Toast "Data erasure request submitted". `user:delete` + SU. |
| Create | "New User" | — | `/users/create` (gated `user:create`) |

**Details header** (`UserHeader.tsx`). The "Edit" button plus a ⋮ menu ("Open actions").

| action | UI control | HTTP | notes |
|---|---|---|---|
| Edit | "Edit" | — | `/users/{id}/edit` with back label "Back to User Details" |
| Activate (status ≠ active) | "Activate User" | PATCH `/users/{id}/status` | CD "Activate User" / always the *activateInactive* body, even for suspended or pending users (QA: copy mismatch) / "Activate". Toast "User status updated to active". SU. |
| Deactivate (active) | "Deactivate User" | PATCH …/status inactive | CD destructive, button "Deactivate" |
| Suspend (active) | "Suspend User" | PATCH …/status suspended | CD destructive, button "Suspend" |
| Verify email | "Mark Email as Verified" | PATCH `/users/{id}/verify-email` | CD "Verify Email" / "Are you sure you want to mark this user's email as verified?" / "Confirm". Toast "Email verified successfully". `user:update` + SU. Shown even when already verified. |
| Verify phone | "Mark Phone as Verified" | PATCH `/users/{id}/verify-phone` | CD "Verify Phone" / "Are you sure you want to mark this user's phone as verified?". Toast "Phone verified successfully". SU. Shown even when the user has no phone. |
| Reset MFA (all) | "Reset MFA" | POST `/mfa/admin/users/{id}/reset` | CD "Reset MFA" / "This removes all of the user's multi-factor authentication enrollments. They'll be prompted to set up MFA again on next sign-in. Continue?" / "Reset MFA". Toast "MFA reset successfully". perm **`user:mfa:reset`** + SU. |
| Force password change | "Force Password Change" | PUT `/users/{id}/force-password-change` `{}` | CD "Force Password Change" / "This forces the user to change their password on their next login. Continue?" / "Force Change". Toast "Password change forced successfully". `user:update` + SU. |
| Unlock | "Unlock Account" | POST `/users/{id}/unlock` | CD "Unlock Account" / "This clears the user's failed-login lockout so they can sign in again immediately. Continue?" / "Unlock". Toast "Account unlocked". SU. |
| Erase data | "Erase User Data" (red) | POST `/users/{id}/erasure-requests` | TCD "Erase User Data" / "This schedules irreversible anonymization of all personal data for this user in 30 days. The account cannot be restored once erasure begins." / "Schedule Erasure". Toast "Data erasure request submitted". `user:delete` + SU. |
| Delete | "Delete User" (red) | DELETE `/users/{id}` | TCD "Delete User" / "This permanently deletes the user account and all associated data. This action cannot be undone." / "Delete". Toast "User deleted successfully", then go to `/users`. |
| Cancel pending deletion | "Cancel deletion" (inside the alert "Deletion scheduled for {when}") | POST `/users/{id}/deletion/cancel` | Button shown only with `useCan("user:update")`. CD "Cancel Account Deletion" / "This cancels the pending deletion and re-enables the account. The user can sign in again." / "Cancel deletion". Toast "Account deletion cancelled". SU. |
| Reset password (set new password) | **not in the UI** | (backend PUT `/users/{id}/password` exists, `user:update` + SU) | gap: no console control. "Force Password Change" is the only password action. |

**Profiles tab** ("User Profiles"; `UserProfiles.tsx`; GET `/users/{id}/profiles?page&limit=10&sort_by=created_at&sort_order=desc`; server-side pagination; default profile highlighted with a "Default" badge)

| action | UI control | HTTP | notes |
|---|---|---|---|
| Create | "Create Profile" | POST `/users/{id}/profiles` | F-U2. `user:update` + SU. |
| Edit | ⋯ "Edit Profile" | PUT `/users/{id}/profiles/{pid}` | F-U2. SU. |
| Set default (non-default only) | ⋯ "Set As Default" | PUT `/users/{id}/profiles/{pid}/set-default` `{}` | CD "Set Profile as Default" / "Are you sure you want to set \"{name}\" as the default profile?" / "Set as Default". Toast "Profile set as default successfully". **QA BUG: there is no such internal route.** `UserRoute` has only a comment ("Set specific profile as default (admin)", `internal/user/routes.go`), and the golden file has `PUT /profiles/{uuid}/set-default` only on the *public* self-service router. Expect 404/405. |
| Delete (non-default only) | ⋯ "Delete Profile" | DELETE `/users/{id}/profiles/{pid}` | TCD "Delete Profile" / "This permanently deletes this profile. This action cannot be undone." Toast "Profile deleted successfully". Perm **`user:delete`** (not update) + SU. |

**Roles tab** ("User Roles" / "Roles and permissions assigned to this user"; GET `/users/{id}/roles?page&limit=10&sort_by=created_at&sort_order=desc`)

| action | UI control | HTTP | notes |
|---|---|---|---|
| Assign | "Assign Role" | POST `/users/{id}/roles` `{role_ids:[…]}` | F-U3. `user:update` + SU. |
| View role | row click / ⋯ "View Details" | — | `/roles/{roleId}` |
| Unassign | ⋯ "Remove from User" | DELETE `/users/{id}/roles/{roleId}` | CD "Remove Role from User" / "This removes the role from this user. The role itself isn't deleted." / "Remove". Toast `Role "{name}" removed successfully`. SU. |

Empty: "No roles assigned". Load error: "Failed to load roles".

**Identities tab** ("User Identities"; GET `/users/{id}/identities?page&limit…`)

| action | UI control | HTTP | notes |
|---|---|---|---|
| Unlink | ⋯ "Unlink identity" (menu shown only when total identities > 1) | DELETE `/users/{id}/identities/{identityId}` | CD "Unlink identity" / "This removes this authentication method from the user. They will no longer be able to sign in with it. Continue?" / "Unlink". Toast "Identity unlinked". `user:update` + SU. |
| Link identity | **not in the UI** | (backend POST `/users/{id}/identities`) | gap |

**MFA tab** ("Multi-Factor Authentication"; GET `/users/{id}/mfa`). Rows: TOTP, SMS, Email OTP, Passkeys, Backup Codes ("{count} unused recovery codes remaining"), each with an Enabled/Disabled badge. Below them: the registered passkeys list (transport, last used, added) and "enabled on".

| action | UI control | HTTP | notes |
|---|---|---|---|
| Reset all | header menu "Reset MFA" (only when any factor is enabled) | POST `/mfa/admin/users/{id}/reset` | CD "Reset MFA" / "This removes all multi-factor authentication methods for this user. They will be prompted to set up MFA again on their next sign-in." / "Reset MFA". Toast "MFA reset successfully". `user:mfa:reset` + SU. |
| Reset one method (only on enabled rows) | ⋯ "Reset TOTP" / "Reset SMS" / "Reset Email OTP" / "Reset Passkeys" / "Reset Backup Codes" | POST `/mfa/admin/users/{id}/reset/{totp\|sms\|email_otp\|webauthn\|backup_code}` | CD "Reset {method}" / "This removes {method} for this user. They will need to set it up again on their next sign-in. Continue?" / "Reset". Toast "{method} reset for this user". `user:mfa:reset` + SU. |

**Sessions tab** ("Sessions"; GET `/users/{id}/sessions`, a bare array with **client-side** pagination, 10 per page)

| action | UI control | HTTP | notes |
|---|---|---|---|
| Revoke one | ⋯ "Revoke session" | DELETE `/users/{id}/sessions/{sid}` | CD "Revoke session" / "This signs the user out of this session immediately. Continue?" / "Revoke". Toast "Session revoked". SU. |
| Revoke all | header menu "Revoke all sessions" (when ≥1 session) | DELETE `/users/{id}/sessions` | CD "Revoke all sessions?" / "This signs the user out of every device immediately. They will need to sign in again." / "Revoke all". Toast "All sessions revoked". SU. |

Empty: "No active sessions". Row shows the user agent (or unknown device), last used, and started.

**Activity tab** ("Activity"): GET `/auth-events?page&limit=10&sort_by=created_at&sort_order=desc&user={id}` (`auth_event:read`). Read-only, paginated.

**Consents tab** ("Consents"; GET `/users/{id}/consents`)

| action | UI control | HTTP | notes |
|---|---|---|---|
| Withdraw (accepted consents only) | ⋯ "Withdraw consent" | POST `/users/{id}/consents/withdraw` `{consent_type}` | CD "Withdraw consent" / "This records a withdrawal of the user's consent (the original acceptance is kept for the audit trail). Per GDPR, withdrawal must be as easy as granting. Continue?" / "Withdraw". Toast "Consent withdrawn". Server: consent_type In(terms_of_service, privacy_policy, data_processing). `user:update` + SU. |

**Trusted Devices tab** (GET `/users/{id}/devices`)

| action | UI control | HTTP | notes |
|---|---|---|---|
| Revoke device | ⋯ "Revoke device" | DELETE `/users/{id}/devices/{uuid}` | CD "Revoke trusted device" / "The user will need to re-verify this device (e.g. via MFA) the next time they sign in from it. Continue?" / "Revoke". Toast "Device revoked". SU. |

**Metadata tab** ("Custom Metadata"): read-only key/value list. Edit it through the edit form.

#### Backend management routes: users (`internal/user/routes.go` UserRoute + DataErasureAdminRoute; `internal/mfa/routes.go`)
| method path | perm | SU |
|---|---|---|
| GET `/users` (search, status csv, deleted, tenant/role/client uuid, pagination) | user:read | |
| GET `/users/membership-candidates` | tenant:member:create | |
| GET `/users/{u}` | user:read | |
| POST `/users` | user:create | SU |
| PUT `/users/{u}` | user:update | SU |
| PUT `/users/{u}/password` (no UI) | user:update | SU |
| PATCH `/users/{u}/status`, `/verify-email`, `/verify-phone` | user:update | SU |
| DELETE `/users/{u}` | user:delete | SU |
| PUT `/users/{u}/force-password-change` | user:update | SU |
| GET `/users/{u}/roles`, `/mfa`, `/identities`, `/devices`, `/consents`, `/sessions`, `/profiles`, `/profiles/{p}` | user:read | |
| POST `/users/{u}/identities` (no UI); DELETE `/identities/{i}` | user:update | SU |
| DELETE `/users/{u}/devices/{d}` | user:update | SU |
| POST `/users/{u}/consents/withdraw` | user:update | SU |
| DELETE `/users/{u}/sessions/{s}`, DELETE `/users/{u}/sessions` | user:update | SU |
| POST `/users/{u}/unlock` | user:update | SU |
| POST `/users/{u}/roles`; DELETE `/users/{u}/roles/{r}` | user:update | SU |
| POST `/users/{u}/profiles`; PUT `/profiles/{p}` | user:update | SU |
| DELETE `/users/{u}/profiles/{p}` | **user:delete** | SU |
| (missing) PUT `/users/{u}/profiles/{p}/set-default` | — | — |
| POST `/users/{u}/erasure-requests` | user:delete | SU |
| POST `/users/{u}/deletion/cancel` | user:update | SU |
| POST `/mfa/admin/users/{u}/reset`, `/reset/{method}` | user:mfa:reset | SU |

---

<a id="c9"></a>

## 9. Console › Identity providers

Route gates: `/authentication` any of idp:read/registration-flow:read; `crud("/providers/identity","idp")`.

#### Routes
| Path | Page file | What it shows |
|---|---|---|
| `/authentication` | `pages/authentication/AuthenticationPage.tsx` | "Authentication"; tabs **Identity Providers** / **Registration Flows** (`?tab=`) |
| `/providers/identity` | same, defaultTab identity-providers → `pages/identity-providers/components/IdentityProviderListing.tsx` | Cols: Identity Provider (System badge), Provider, Status, Created. Filters **Status**, **Type** (`provider_type`: system, enterprise, social — no `saml` option though server has type saml), **Provider** (maintainerd, saml, cognito, auth0, google, facebook, github, gitlab, microsoft, linkedin, twitter). **New Provider**. |
| `/providers/identity/create` | `pages/identity-providers/form/IdentityProviderAddOrUpdateForm.tsx` (+ `components/provider-config/*`) | Basic Information (+ toggles), Connection (issuer / client id / secret / JIT / email domains), provider-specific config groups, **Test Connection** with per-check Passed/Failed results |
| `/providers/identity/:providerId` | `pages/identity-providers/details/IdentityProviderDetailsPage.tsx` | Header (System Name, Identifier, Provider Type, Issuer, Built-in, Created, Last updated). Tabs **Connection** (Broker Connection; SAML: "Service Provider Details" card with SP Entity ID, ACS URL, SP Metadata URL, Single Logout URL, NameID format, signature requirements, **Copy XML**, **Download**), **Configuration**, **Connected Clients**. Legacy `?tab=` values mapped. |
| `/providers/identity/:providerId/edit` | same form | provider select disabled (`fieldsDisabled`); built-in system provider shows warning |

#### Forms
**Identity provider add/edit** (`lib/validations/identityProviderSchema.ts`)
| Field | Control | Req | Client | Server (`internal/idp/validation_provider.go`) |
|---|---|---|---|---|
| Name | FormSlugField | yes | 3–50, `/^[a-z0-9]([a-z0-9-]*[a-z0-9])?$/` (:54-65) | Required, Length(3,50), same (:18,477-479) |
| Display Name | text | yes | 2–100 (:66-71) | Length(2,100) |
| Provider | select (11 providers) | yes | oneOf list (:72-90) | In(…) + provider_type In(system,social,enterprise,saml) |
| Status | select Active/Inactive | yes | oneOf (:91-94) | In(active,inactive) |
| Allow registration | switch | – | default true | |
| Allow token federation | switch (only if provider supports) | – | default false | |
| Allow token exchange | switch | – | | |
| Allowed audiences | textarea | if token federation + active | required then (:138-145) | |
| Issuer / User Pool Issuer URL | url | if active OIDC social/enterprise OR active token federation | https (http only localhost/127.0.0.1) (`regex.ts:41-53`), host allow-list per provider (cognito regex) (:95-124) | same requirement (:499) |
| Client ID (provider-labelled) | text | if active external | required (:125-132) | required (:508) |
| Client secret | password | create + active external | not in schema; enforced in onSubmit ("Client secret is required when creating an act…", form.tsx:217-225) | required for active social/enterprise (:514) |
| Allow JIT provisioning | switch | – | | |
| Email domains | textarea | no | comma/space/newline list, each `DOMAIN_REGEX` (:50,146-159) | |
| Provider config (dynamic) | per provider: Scopes; OAuth2-only: Authorization/Token/Userinfo endpoints (required); Microsoft: Allowed tenant IDs; SAML: SSO URL*, Entity ID*, Certificate* (PEM), NameID format, Email attribute, Sign AuthnRequests switch (`providerConfigSchemas.ts:248-585`) | as marked | `providerConfig.validate(status)` → "Please complete the required provider configuratio…" | scope tokens `^[A-Za-z0-9._:/-]+$` (:23) |

**Connect a client** dialog (`details/components/ConnectClientDialog.tsx`): client checklist + Select All + search; ≥1 ("Please select at least one client").

#### Actions
| Action | UI control | HTTP | Notes |
|---|---|---|---|
| List | listing | GET `/identity_providers?…` | idp:read |
| View | **View Details** | GET `/identity_providers/{id}` | |
| Create | **New Provider** → **Create Provider** | POST `/identity_providers` | idp:create + SU |
| Edit | **Edit Provider** / **Edit** → **Update Provider** | PUT `/identity_providers/{id}` | idp:update + SU |
| Test connection | **Test Connection** ("Testing…") — OIDC providers only | POST `/identity_providers/test` | **idp:create** + SU |
| Activate | **Activate Provider** → "Activate Identity Provider" | PUT `/identity_providers/{id}/status` | plain confirm; idp:update + SU; not system |
| Deactivate | **Deactivate Provider** | PUT `/identity_providers/{id}/status` | red confirm; not system/default |
| Delete | **Delete Provider** → "Delete Identity Provider" | DELETE `/identity_providers/{id}` | type-to-confirm name; idp:delete + SU; not system/default |
| SAML SP metadata | Connection tab card, **Copy XML**, **Download**, **Try again** | GET `/federation/saml/metadata/{identifier}` (public plane, `services/api/identity-providers/index.ts:155`) | public route |
| Connect client(s) | Connected Clients **Connect a client** → **Connect** | POST `/clients/{clientId}/identity_providers` per client | client:identity_provider:create + SU |
| Disconnect client | **Disconnect** → "Disconnect Client" | DELETE `/clients/{clientId}/identity_providers/{connId}` | confirm; client:identity_provider:delete + SU |

#### Backend routes (`internal/idp/routes.go:96-130`)
| Method | Path | perm | SU |
|---|---|---|---|
| GET | `/identity_providers/`, `/{id}` | idp:read | – |
| POST | `/identity_providers/`, `/identity_providers/test` | idp:create | SU |
| PUT | `/identity_providers/{id}`, `/{id}/status` | idp:update | SU |
| DELETE | `/identity_providers/{id}` | idp:delete | SU |
| GET | `/federation/saml/metadata/{provider_identifier}` (public) | none | – |

---

<a id="c10"></a>

## 10. Console › Registration flows

Route gate: `crud("/registration-flows","registration-flow")`. Authentication page tab shows note linking to `/security?tab=registration` (tenant registration settings, PUT `/security-settings/registration`, out of scope).

#### Routes
| Path | Page file | What it shows |
|---|---|---|
| `/registration-flows` | AuthenticationPage defaultTab registration-flows → `pages/registration-flows/components/RegistrationFlowListing.tsx` | Cols: Registration Flow (Flow name, System badge), Status, Created. Filters **Status**, **Type** (system, regular). **New Registration Flow**. |
| `/registration-flows/create` | `pages/registration-flows/form/RegistrationFlowAddOrUpdateForm.tsx` | Basic Information (Name, Status, Description, Client), Configuration (Require email verification, Required registration fields), Roles |
| `/registration-flows/:registrationFlowId` | `pages/registration-flows/details/RegistrationFlowDetailsPage.tsx` | Header (Client, Created, Last updated), Registration Link card (**Open**, copy; "system flow… no registration link"; "no client attached…"), tabs **Overview** (`config`: Email verification Required/Not required, Required fields or "Username and password only"), **Roles** (Assign Role / Remove Role). |
| `/registration-flows/:registrationFlowId/edit` | same form | Client disabled; name disabled for system; submit disabled for system |

#### Forms
**Registration flow add/edit** (`lib/validations/registrationFlowSchema.ts`)
| Field | Control | Req | Client | Server (`internal/idp/validation_registration_flow.go`) |
|---|---|---|---|---|
| Name | FormSlugField (`sanitizeFlowName`: spaces→`-`, keep `[a-z0-9-_]`) | yes | 2–100, `/^[a-z0-9][a-z0-9]*([-_][a-z0-9]+)*$/` (:28,35-44) | Required, Length(1,100), same regex (:17,53-55) |
| Status | select Active/Inactive | yes | oneOf (:51-54) | In(active,inactive) |
| Description | textarea | no | ≤500 (:45-50) | ≤500 |
| Client | searchable select; disabled on edit | yes | required (:55-57) | auth client UUID Required (create) |
| Require email verification | switch | – | boolean (:58-61) | |
| Required registration fields | checkboxes Email / Full name / Phone | – | subset of fullname,email,phone (:31,62-66) | |
| Roles | checkbox list ("No roles available", "{n} roles selected") | – | array of ids, no max (:67-71) | ≤50 roles (:70,99) |

**Assign Roles to Registration Flow** dialog (`details/components/AssignRegistrationFlowRolesDialog.tsx`): role checklist + Select All/Deselect All; ≥1. Server 1–50 role UUIDs (:144-148).

#### Actions
| Action | UI control | HTTP | Notes |
|---|---|---|---|
| List | listing | GET `/registration_flows?…` | registration-flow:read |
| View | **View Details** | GET `/registration_flows/{id}` | |
| Create | **New Registration Flow** → **Create Registration Flow** | POST `/registration_flows` (`role_ids` included) | :create + SU |
| Edit | **Edit Registration Flow** / **Edit** → **Update Registration Flow** | PUT `/registration_flows/{id}` | :update + SU |
| Activate | **Activate Registration Flow** → **Activate** | PATCH `/registration_flows/{id}/status` | plain confirm; :update + SU; not system |
| Deactivate | **Deactivate Registration Flow** → **Deactivate** | PATCH `/registration_flows/{id}/status` | red confirm; not system |
| Delete | **Delete Registration Flow** | DELETE `/registration_flows/{id}` | type-to-confirm flow name; :delete + SU; not system |
| List roles | Roles tab | GET `/registration_flows/{id}/roles?…` | :read |
| Assign roles | **Assign Role** → **Assign Roles** | POST `/registration_flows/{id}/roles` `{role_ids}` | :update + SU |
| Remove role | **Remove Role** → **Remove** | DELETE `/registration_flows/{id}/roles/{roleId}` | confirm; :update + SU |
| Copy / open link | Registration Link card | – (client-side) | |

#### Backend routes (`internal/idp/routes.go:142-183`)
| Method | Path | perm | SU |
|---|---|---|---|
| GET | `/registration_flows/`, `/{id}`, `/{id}/roles/` | registration-flow:read | – |
| POST | `/registration_flows/` | registration-flow:create | SU |
| PUT | `/registration_flows/{id}` | registration-flow:update | SU |
| PATCH | `/registration_flows/{id}/status` | registration-flow:update | SU |
| DELETE | `/registration_flows/{id}` | registration-flow:delete | SU |
| POST / DELETE | `/registration_flows/{id}/roles/`, `/{id}/roles/{role_uuid}` | registration-flow:update | SU |

---

<a id="c11"></a>

## 11. Console › Invites

#### Routes
| path | component | shows |
|---|---|---|
| `/invites` | `UserManagementPage defaultTab="invitations"` → `pages/invitations/components/InvitationListing.tsx` | Columns: Email, Status, Registration flow (or "Default registration"), Expires, Invited. Search "Search invitations by email…" (`invited_email`). Filter **Status**: pending, accepted, expired, revoked. **Search, filter, sort and pagination all run on the client**: GET `/invite` returns the whole array (`hooks/useInvites.ts` `useInvitesList`). "Invite User" button (gate `user:invite`). Empty: "No invitations yet". |
| `/invites/create` | `pages/invitations/form/InviteForm.tsx` | "Invite User". When email is not configured, a destructive alert "Email delivery is not configured" with the button "Configure email delivery" (→ `/messaging?tab=email`). Card "Invitation". |
| `/invites/:inviteId` | `pages/invitations/details/InviteDetailsPage.tsx` | Header: email, status badge, subtitle ("Onboards via the \"{flow}\" registration flow" / "Onboards via default registration"). Attributes: Registration flow, Invited, Expires, Accepted. "Resend" button and a ⋮ menu (pending only). |

#### Forms
**F-I1 Invite** (`InviteForm.tsx:31-33`)

| field | control | req | client | server (`internal/invite/validation_invite.go:10-18`) |
|---|---|---|---|---|
| Email address ("person@example.com") | email | yes | trim; "Email is required"; yup `.email` → "Enter a valid email address" | Required; **Length(3,100)**; `valid.Email`. The client has no max length (gap). |
| Registration flow | select: "Default registration (no registration flow)" + active flows (`GET /registration-flows?status=active&limit=100&sort_by=name`) | no | — | flow must exist |
| Post-registration callback URL (only when a flow is chosen) | select of the flow client's `redirect_uri`s. Disabled with "No redirect URIs registered on this client" when there are none. | no | — | `MatchRedirectURI` → "invalid callback URL: …" (service_invite.go:232-238) |

- Buttons: "Cancel"; "Send Invite". Toast "Invitation sent to {email}", then go to `/invites`.
- Unsaved guard: same "Discard changes?" copy as users. Only the email field makes the form dirty.

#### Actions
| action | UI control | HTTP | notes |
|---|---|---|---|
| Send | "Send Invite" | POST `/invite` `{email,registration_flow_id?,callback_url?}` | `user:invite` + SU |
| Email status | (auto) | GET `/email-config/status` | `email-config:read` |
| View | row click / ⋯ "View Details" | GET `/invite/{id}` | |
| Resend (pending) | ⋯ "Resend Invitation" / details "Resend" | POST `/invite/{id}/resend` | No confirm. Toast "Invitation resent — a fresh link is on its way". SU. |
| Revoke (pending) | ⋯ "Revoke Invitation" | DELETE `/invite/{id}` | CD "Revoke Invitation" / "Revoke the invitation to {email}? Their sign-up link will stop working." / "Revoke". Toast "Invitation revoked". SU. |

Backend (`internal/invite/routes.go`): GET `/invite`, GET `/invite/{u}` [user:invite]; POST `/invite`, POST `/invite/{u}/resend`, DELETE `/invite/{u}` [user:invite + SU]. Public GET `/invite` serves the invite context.

---

<a id="c12"></a>

## 12. Console › Branding

#### Routes
| path | component | shows |
|---|---|---|
| `/branding` | `pages/branding/BrandingPage.tsx` | "Branding". Tabs "Themes" / "Email Templates" / "SMS Templates" (`?tab=themes|email-templates|sms-templates`). Gate: any of branding/email-template/sms-template `:read`. |
| `/branding?tab=themes` | `pages/branding/templates/index.tsx` | Card grid. Search "Search templates by name or company…" (client-side; GET `/branding` returns an array). "New Template". Empty: "No branding templates" / no-match: "No matching templates". |
| `/branding/templates/create` | `pages/branding/templates/form/BrandingForm.tsx` | "Create Branding Template". Gate `branding:create`. |
| `/branding/templates/:brandingId` | `pages/branding/templates/details/BrandingDetailsPage.tsx` | Header (Type: System/Custom Template, Created, Last updated; Active/Inactive badge). Tabs: Overview (assets/links + selected login template), Theme (tokens, font family), Clients (clients using this branding, via `useClients`). The single item is found in the list GET (`useBranding` = `useBrandings().find`; the backend has **no** GET-by-id). |
| `/branding/templates/:brandingId/edit` | `BrandingForm.tsx` | "Edit {name}". For a system template, the warning "This is a system template. You can edit its values, but it can't be deleted." and the Name field is disabled. Gate `branding:update`. |

#### Forms
**F-B1 Branding template** (schema `lib/validations/brandingSchema.ts:44-101`)

| field | control | req | client | server (`internal/branding/validation_branding.go:26-71`) |
|---|---|---|---|---|
| Name | text (disabled for system) | yes | trim; "Name is required"; min 2; max 100 | Length(0,100); **not required** server-side |
| Company name | text | no | max 255 | ≤255 |
| Logo: URL / "Upload" mode toggle | segmented | — | — | — |
| Logo URL | url | no | max 2048; `^https?://` "Logo URL must start with http:// or https://" | ≤2048; `is.URL` + http/https |
| Logo file | file `image/png,image/jpeg,image/webp` | no | type → "Only PNG, JPEG, or WebP images are allowed."; >262144 B → "File must be 256 KB or smaller." (BrandingLogoFields.tsx:13,30-34) | sent as `logo_data` / `logo_content_type` |
| Console: Logo label / Show label / Logo detail | text / switch / text | no | max 255 each (default label "Maintainerd-Auth") | ≤255 |
| Identity: Logo label / Show label / Logo detail | text / switch / text | no | identity label max 255. The identity "Logo detail" writes `presentation.logoDetail` in metadata (no rule). | ≤255 |
| Favicon / Support / Privacy policy / Terms of service URL | url | no | each max 2048 + `^https?://` | each ≤2048 + URL + http(s) |
| Login template (`ui_template`) | select | yes | oneOf centered-card / split-showcase / stepper-flow / editorial-cover | (stored in metadata) |
| Layout | (derived) | yes | oneOf centered / full_page / split | In(centered, full_page, split) |
| Page preview, Form logo, Visual design, Visual panel title / supporting text / image URL, Page title / Supporting text | selects / text | no | no rules (editor state → metadata) | — |
| Theme tokens (sections editor) | color/text editors | — | no rules | — |

- Buttons: "Cancel"; "Create Template" / "Update Template".
- Toasts: "Branding created successfully" / "Branding updated successfully".
- Discard: "Discard changes?" / "Discard changes" / "Keep editing".

#### Actions
| action | UI control | HTTP | notes |
|---|---|---|---|
| List | (auto) | GET `/branding` | branding:read |
| View / Edit | ⋯ "View Details" / "Edit Branding"; header "Edit" | — | |
| Create / Update | form submit | POST `/branding` / PUT `/branding/{id}` | `branding:create` / `branding:update` + SU |
| Restore defaults (system only) | ⋯ "Restore Defaults"; header "Restore" | PATCH `/branding/{id}/restore` | CD "Restore System Theme" / "Restore \"{name}\" to the seeded system defaults? This replaces edited theme values but keeps the current active theme selection." / "Restore Defaults". Toast `"{name}" restored to the system default`. `branding:update` + SU. |
| Activate (inactive only) | ⋯ / header "Set as Active" | PATCH `/branding/{id}/activate` | CD "Set as Active Branding" / "Make \"{name}\" the active branding? The current active template will be deactivated." / "Set as Active". Toast `"{name}" is now the active branding`. **`branding:activate`** + SU. |
| Delete (non-system only) | ⋯ / header "Delete Branding" | DELETE `/branding/{id}` | TCD (type the branding name) "Delete Branding" / "This will permanently delete this branding template. This action cannot be undone." Toast "Branding deleted successfully". `branding:delete` + SU. |

Backend (`internal/branding/routes.go`): GET `/branding` [branding:read]; POST [branding:create SU]; PUT `/{u}` [branding:update SU]; PATCH `/{u}/restore` [branding:update SU]; PATCH `/{u}/activate` [branding:activate SU]; DELETE `/{u}` [branding:delete SU]. Public: GET `/public/branding/{id}/logo`.

---

<a id="c13"></a>

## 13. Console › Email and SMS templates

#### Routes
| path | component | shows |
|---|---|---|
| `/branding?tab=email-templates` | `pages/branding/email-templates/EmailTemplatesPage.tsx` → `EmailTemplateListing.tsx` | Server list GET `/email_templates`. Search "Search templates by name or subject…" (`name` and `subject` params). Filter Status: active, inactive. No create (system-seeded). |
| `/branding/email-templates/:templateId` | `.../email-templates/details/EmailTemplateDetailsPage.tsx` | Header (Subject, Created, Updated, status). Tabs "Content" / "Preview" (rendered HTML). |
| `/branding/email-templates/:templateId/edit` | `.../email-templates/form/EmailTemplateForm.tsx` | "Edit Email Template". Gate `email-template:update`. |
| `/branding?tab=sms-templates` | `.../sms-templates/SmsTemplatesPage.tsx` | GET `/sms_templates`. Search "Search templates by name…" (`name`). Filter Status. |
| `/branding/sms-templates/:templateId` | `.../sms-templates/details/SmsTemplateDetailsPage.tsx` | Header + content (message). |
| `/branding/sms-templates/:templateId/edit` | `.../sms-templates/form/SmsTemplateForm.tsx` | "Edit SMS Template". Gate `sms-template:update`. |

#### Forms
**F-T1 Email template** (`EmailTemplateForm.tsx:36-41`)

| field | control | req | client | server (`validation_email_template.go`) |
|---|---|---|---|---|
| Name | text, **always disabled** | yes | required, min 3 | not sent |
| Subject | text | yes | "Subject is required"; min 3 | Required; Length(1,255). The client has no max (gap). |
| Status | select Active / Inactive | yes | oneOf active/inactive | In(active,inactive) |
| HTML Content | textarea | yes | "HTML content is required" | Required |
| Plain Text Content | textarea | yes | "Plain text content is required" | optional (`*string`) |

- Buttons: "Cancel"; "Update Template".
- Toast "Email template updated successfully". **QA: shown twice.** The hook `useUpdateEmailTemplate` also calls `showSuccess(components.hooks.emailTemplates.updated)` with the same text (`hooks/useEmailTemplates.ts:72`).

**F-T2 SMS template** (`SmsTemplateForm.tsx:36-40`)

| field | control | req | client | server (`validation_sms_template.go`) |
|---|---|---|---|---|
| Name | text, disabled | yes | required, min 3 | not sent |
| Description | text | yes | "Description is required"; min 3 | optional `*string`, no rule |
| Status | select | yes | oneOf active/inactive | In(active,inactive) |
| Message ("Enter your SMS message here…") | textarea | yes | "Message is required" / "Message cannot be empty" | Required |

- Toast "SMS template updated successfully" (duplicated by the hook, `hooks/useSmsTemplates.ts:72`).

#### Actions
| action | UI control | HTTP | notes |
|---|---|---|---|
| View / Edit | ⋯ "View Details" / "Edit Template"; header "Edit" | — | |
| Save | "Update Template" | PUT `/email_templates/{id}` · PUT `/sms_templates/{id}` | `email-template:update` / `sms-template:update` + SU |
| Activate (non-system, inactive) | ⋯ "Activate Template"; header "Activate" | PATCH `/email_templates/{id}/status` `{status:"active"}` (same for sms) | CD "Activate Email Template" / "Are you sure you want to activate this email template? It will be used for email delivery." / "Activate Template". Toast "Email template activated successfully" (SMS: "SMS template activated successfully"). SU. |
| Deactivate (non-system, active) | ⋯ "Deactivate Template"; header "Deactivate" | PATCH …/status `{status:"inactive"}` | CD "Deactivate Email Template" / "…It will no longer be used for email delivery." Toast "Email template deactivated successfully". SU. System templates have no status actions (`canEditStatus = !isSystem`). |

Backend: `/email_templates` GET `/`, GET `/{u}` [email-template:read]; PUT `/{u}`, PATCH `/{u}/status` [email-template:update SU]. `/sms_templates` follows the same pattern with `sms-template:*`.

---

<a id="c14"></a>

## 14. Console › Security settings

#### Routes
| path | component | shows |
|---|---|---|
| `/security` | `pages/security/SecurityPage.tsx` | "Security". Tabs (`?tab=`, default `password`): Password Policy, Multi-Factor Auth (`mfa`), Account Lockout (`lockout`), Sessions (`sessions`), Tokens (`tokens`), Registration, Threat Protection (`threat`), IP Restrictions (`ip-restrictions`), Signing Keys (`signing-keys`, only for root tenant + `security:rotate-keys`). Each settings tab is a read-only view (`*ViewPage.tsx` / `PasswordPolicyPage.tsx`) with a "Configure" button. Gate `/security/*`: security-setting:read or ip-restriction-rule:read. **The configure pages are gated only by :read**, so a read-only admin can open them and gets a 403 on save. |
| `/security/mfa/configure` | `security/mfa/MfaConfigPage.tsx` | "Configure MFA" |
| `/security/password/configure` | `security/password-policies/PasswordPoliciesPage.tsx` | "Configure Password Policy" |
| `/security/session/configure` | `security/session-management/SessionManagementPage.tsx` | "Configure Sessions" |
| `/security/token/configure` | `security/token/TokenConfigPage.tsx` | "Configure Tokens" |
| `/security/lockout/configure` | `security/lockout/LockoutConfigPage.tsx` | "Configure Account Lockout" |
| `/security/registration/configure` | `security/registration/RegistrationConfigPage.tsx` | "Configure Registration" |
| `/security/threat/configure` | `security/threat-detection/ThreatDetectionPage.tsx` | "Configure Threat Protection" |

Every configure page: submit "Save Changes"; "Cancel"; unsaved-changes guard.

#### Forms (server rules: `internal/secpolicy/validation_setting.go:206-442`)

**F-S1 MFA** (`MfaConfigPage.tsx:31-45`)

| field | control | client | server |
|---|---|---|---|
| Mode | select disabled/optional/enforced | oneOf | oneOf |
| Allowed methods | checkboxes totp, webauthn, sms, email_otp, recovery_code | min 1 "security.mfa.form.selectMethod" | each in set; sms requires allow_sms; email_otp requires allow_email_otp |
| Preferred Method | select of allowed methods | required | must be in allowed_methods |
| Issuer | text | required | required (non-blank) when totp is allowed |
| Digits | select 6/8 | oneOf 6,8 | 6 or 8 |
| Period (seconds) | number | 30–90 | 30–90 |
| Trusted Device (days) | number | ≥0 | **0–365** (client has no max) |
| Enrollment Grace (days) | number | ≥0 | **0–90** |
| Recovery Codes | number | 0–16 | **0 or 8–16** (client accepts 1–7) |
| Admin Grace (days) | number | ≥0 | **0–90** |
| Allow SMS / Allow Email OTP / Step-Up for Sensitive Actions | switches | bool | — |
| Step-Up TTL (minutes) | number | 1–60 | 1–60 |

Toast "MFA configuration saved successfully".

**F-S2 Password policy** (`lib/validations/passwordPoliciesSchema.ts:42-99`; limits :4-15)

| field | client | server |
|---|---|---|
| Minimum Length | required, 1–128 | ≥1; ≤ max_length |
| Maximum Length | required, 64–128; ≥ min_length "maxLengthNotLessThanMin" | 64–128 |
| Require Uppercase / Lowercase / Number / Symbol; Reject Common Passwords; Check HIBP | switches | — |
| Password History Count | 0–24 | 0–24 |
| Minimum Strength Score | 0–4 | 0–4 |
| Max Age (days) | 0–3650 | 0–3650 |
| Temporary Password Validity (hours) | 1–720 | 1–720 |
| Hashing Algorithm | oneOf argon2id, bcrypt, scrypt, pbkdf2 | same |

Toast "Password policy saved successfully".

**F-S3 Sessions** (`sessionSettingsSchema.ts:5-38`)

| field | client | server |
|---|---|---|
| Access Token TTL (minutes) | 1–60 | 1–60 |
| Refresh Token TTL (days) | 1–365 | 1–365 |
| Idle Timeout (minutes) | ≥1 | ≥1 |
| Absolute Timeout (hours) | ≥1 | ≥1 |
| Max Concurrent Sessions | ≥0 | ≥0 |
| Rotate Refresh Tokens | switch | — |
| Reuse Grace (seconds) | ≥0 | ≥0 |
| Secure / HttpOnly / Revoke on Password Change | switches | cookie_secure must be true if SameSite=None (**no client check**) |
| SameSite | Strict / Lax / None | same |

Toast "Session settings saved successfully".

**F-S4 Tokens** (`tokenConfigSchema.ts:5-19`)

| field | client | server |
|---|---|---|
| Signing Algorithm | RS256 / PS256 | same |
| Clock Skew Leeway (seconds) | 0–300 | 0–300 |
| Require PKCE | switch | — |
| Additional ID-token / access-token claims | multi-select from `roles`, `tenant_id` | only known claims; encoded config < 4 KB |

Toast "Token configuration saved successfully".

**F-S5 Lockout** (`lockoutConfigSchema.ts:5-30`)

| field | client | server |
|---|---|---|
| Enable Lockout | switch | — |
| Max Failed Attempts | 1–100 | 1–100 |
| Lockout Duration (minutes) | ≥1 | ≥1 |
| Observation Window (minutes) | ≥1 | ≥1 |
| Max Lockout Duration (minutes) | ≥1 | ≥ lockout_duration (**no client cross-check**) |
| Progressive Lockout | switch | — |
| Progression Reset (hours) | ≥1 | ≥1 |
| Auto Unlock After Duration / Reset Count On Success / Notify User On Lockout | switches | — |

Toast "Lockout configuration saved successfully".

**F-S6 Registration** (`registrationConfigSchema.ts:5-25`)

| field | client | server |
|---|---|---|
| Self Registration | switch | — |
| CAPTCHA on Signup (Coming soon) | switch, disabled unless already on (can only be turned off) | — |
| Rate Limit (per IP per hour) | ≥1 | ≥1 |
| Allowed Email Domains / Blocked Email Domains | tag lists | valid domain pattern; lists must not overlap |
| Require Email Verification / Require Phone Verification / Auto-Confirm Accounts | switches | auto_confirm and require_email_verification cannot both be true (**no client check**) |
| Verification Token TTL (hours) | ≥1 | ≥1 |
| Deletion Grace Period (days) | 0–30 | 0–30 |

Toast "Registration configuration saved successfully".

**F-S7 Threat** (`threatDetectionSettingsSchema.ts:5-30`)

| field | client | server |
|---|---|---|
| Brute Force Detection / Impossible Travel Detection / New Device Notification / Velocity Check / Risk-Based Step-Up / Compromised Credential Monitoring | switches | — |
| Step-Up Threshold, Block Threshold | 0–100 each | 0–100; step-up ≤ block (**no client cross-check**) |
| IP Reputation Check / Block Tor Exit Nodes | switches rendered `checked={false}` and disabled | server rejects `true` (no provider configured) |
| Velocity Limit (failures/IP/hour) / Distinct Accounts Limit (accounts/IP/hour) | ≥1 (blank input becomes 1) | ≥1 |

Toast "Attack protection settings saved successfully".

**F-S8 IP rule dialog** (Security → IP Restrictions; `ip-restrictions/components/IpRuleDialog.tsx:25-36`)

| field | client |
|---|---|
| IP Address/Range ("e.g., 192.168.1.0/24 or 2001:db8::/32") | required; IPv4/IPv6/CIDR test "Enter an IPv4/IPv6 address or CIDR range…" |
| Type | required; Allow (Whitelist) / Deny (Blacklist) |
| Description ("e.g., Office network") | required |
| Status | required; Active / Inactive |

#### Actions
| action | UI control | HTTP | notes |
|---|---|---|---|
| Load each tab | (auto) | GET `/security-settings/{mfa\|password\|session\|token\|lockout\|registration\|threat}` | security-setting:read |
| Configure | "Configure" | — | → `/security/{x}/configure` |
| Save | "Save Changes" | PUT `/security-settings/{x}` | `security-setting:update` + SU; partial-patch semantics on the server (`DecodeSecuritySettingUpdateConfig`) |
| IP rules list | (tab) | GET `/ip-restriction-rules` | ip-restriction-rule:read |
| Add IP rule | "Add IP Rule" | POST `/ip-restriction-rules` | create + SU |
| Edit rule | ⋯ "Edit Rule" | PUT `/ip-restriction-rules/{id}` | update + SU |
| Activate / Deactivate rule | ⋯ "Activate Rule" / "Deactivate Rule" | PATCH `/ip-restriction-rules/{id}/status` | CD "Activate IP Rule" / "Deactivate IP Rule". Toast "IP rule activated successfully" / "IP rule deactivated successfully". SU. |
| Delete rule | ⋯ "Delete Rule" | DELETE `/ip-restriction-rules/{id}` | TCD (type the IP) "Delete IP Rule" / "This will permanently delete this IP restriction rule. This action cannot be undone." Toast "IP rule deleted successfully". SU. |
| Rotate signing key | "Rotate key" | POST `/oauth/signing-keys/rotate` | `security:rotate-keys`, RequireRootTenant, SU |
| Retire key (non-signer) | "Retire" | POST `/oauth/signing-keys/{kid}/retire` | CD "Retire this key" / "Tokens signed by {kid} stop verifying, and it is no longer published." / "Retire key". SU. |
| Mark compromised | "Mark compromised" | POST `/oauth/signing-keys/{kid}/compromise` | confirm dialog; SU |

Backend (`internal/secpolicy/routes.go`): `/security-settings/{mfa,password,session,threat,lockout,registration,token}`: GET [security-setting:read], PUT [security-setting:update SU]. `/ip-restriction-rules`: GET `/`, GET `/{u}` [ip-restriction-rule:read]; POST [create SU]; PUT `/{u}`, PATCH `/{u}/status` [update SU]; DELETE [delete SU]. `/oauth/signing-keys*` [security:rotate-keys, RequireRootTenant, writes SU].

---

<a id="c15"></a>

## 15. Console › Webhooks

#### Routes
| path | component | shows |
|---|---|---|
| `/events?tab=webhooks` | `pages/webhooks/WebhooksPage.tsx` → `components/WebhookListing.tsx` | Server list GET `/webhook-endpoints`. Search "Search webhooks by URL…" (`url`). Filter Status. "New Webhook" (gate `webhook-endpoint:create`). |
| `/webhooks/create` | `pages/webhooks/form/WebhookAddOrUpdateForm.tsx` | "Create Webhook". After save: a one-time secret page with "Signing secret", "Copy", and "I've saved it — continue". |
| `/webhooks/:webhookId` | `pages/webhooks/details/WebhookDetailsPage.tsx` | Header (Events, Max retries, Timeout "{n}s", Last triggered, Created, Last updated). Tabs Overview / Events (per-event-type subscribe switches) / Deliveries (history, "Refresh", per-row "Replay", "Replay" badge on replays). |
| `/webhooks/:webhookId/edit` | same form | "Edit {name}"; extra switch "Rotate signing secret" |

#### Forms
**F-W1 Webhook** (`lib/validations/webhookSchema.ts:9-40`; server `internal/webhook/validation_endpoint.go:33-77`)

| field | control | req | client | server |
|---|---|---|---|---|
| Payload URL | url | yes | required; yup `.url()`; max 2048 | Required; is.URL; **https only + literal-IP / internal-host blocklist (SSRF)** (`security_url.go:25`). The client accepts `http://` (gap). |
| Description | text | no | max 500 | ≤500 |
| Subscribe to all events | switch (default on) | — | bool | — |
| Max retries | number | yes | integer 0–10 | 0–10 |
| Timeout (seconds) | number | yes | integer 1–120 | 1–120 |
| Status | select active/inactive | yes | oneOf | In(active,inactive) |
| Rotate signing secret (edit only) | switch | no | — | — |

- Submit "Create Webhook" / "Update Webhook".
- Toasts: "Webhook created successfully" / "Webhook updated successfully" / "Signing secret copied to clipboard" / "Couldn't copy — copy it manually".

#### Actions
| action | UI control | HTTP | notes |
|---|---|---|---|
| Create | "Create Webhook" | POST `/webhook-endpoints` | `webhook-endpoint:create` + SU + `RateLimitAndCapMiddleware` (golden) |
| Update | "Update Webhook" | PUT `/webhook-endpoints/{id}` (`rotate_secret`) | update + SU |
| View / Edit | ⋯ "View Details" / "Edit Webhook"; header "Edit" | — | |
| Activate | ⋯ "Activate Webhook" | PATCH `/webhook-endpoints/{id}/status` | CD "…It will start receiving event deliveries." / "Activate". Toast "Webhook activated". SU. |
| Deactivate | ⋯ "Deactivate Webhook" | PATCH …/status | CD "Are you sure you want to deactivate this webhook? It will stop receiving event deliveries until reactivated." / "Deactivate". Toast "Webhook deactivated". SU. |
| Delete | ⋯ / header "Delete Webhook" | DELETE `/webhook-endpoints/{id}` | TCD (type the URL) "This action cannot be undone. This will permanently delete the webhook endpoint." Toast "Webhook deleted successfully". `webhook-endpoint:delete` + SU. |
| Subscribe / unsubscribe event | Events tab switch (aria "Subscribe/Unsubscribe {key}") | POST / DELETE `/webhook-endpoints/{id}/subscriptions` `{event_type_id}` | Toasts "Subscribed to {key}" / "Unsubscribed from {key}"; errors "Failed to subscribe" / "Failed to unsubscribe". update + SU. |
| Deliveries | (tab) / "Refresh" | GET `/webhook-endpoints/{id}/deliveries` | read |
| Replay | "Replay" | POST `/webhook-replay` `{event_id, webhook_endpoint_id}` | Toast "Delivery replay initiated" / "Replay failed". update + SU. |

Backend (`internal/webhook/routes.go`): GET `/`, GET `/{u}`, GET `/{u}/subscriptions`, GET `/{u}/deliveries` [webhook-endpoint:read]; POST `/` [create SU + rate cap]; PUT `/{u}`, PATCH `/{u}/status`, POST/DELETE `/{u}/subscriptions` [update SU]; DELETE `/{u}` [delete SU]; POST `/webhook-replay` [update SU].

---

<a id="c16"></a>

## 16. Console › Events and event routes

#### Routes
| path | component | shows |
|---|---|---|
| `/events` | `pages/events/EventsAndWebhooksPage.tsx` | "Events & Webhooks". Tabs filtered by permission: Webhooks (`webhook-endpoint:read`), Event Routes (`event-route:read`), Event Types (either). |
| `/events?tab=routes` | `pages/event-routes/EventRoutesPage.tsx` | GET `/event-routes` (array). Search "Search routes by event key…" (`event_type_key`). Filter Status enabled/disabled. "New Route". |
| `/events?tab=types` | `pages/event-types/index.tsx` | Catalog by category with a per-type enable switch. Search "Search event types by key, category, or description…". Master-switch notice. |
| `/event-routes/create` | `pages/event-routes/form/EventRouteForm.tsx` | "Create Event Route" |
| `/event-routes/:routeId/edit` | same | "Edit {event_type_key}". Event type shown read-only; "Enabled" switch. |

#### Forms
**F-E1 Event route** (`EventRouteForm.tsx`; RHF `rules` only)

| field | control | req | client | server (`internal/event/validation_config.go:17-21`) |
|---|---|---|---|---|
| Event type (create only) | select of types without a route. Disabled + "allRouted" placeholder when none are left. | yes | "Event type is required" (:107) | event_type_id must be a UUID (not Required in the DTO) |
| Enabled (edit only) | switch | — | — | — |

- Submit "Create Route" / "Update Route" ("saving" label while busy).
- Toasts: "Route created" / "Route updated"; on error "Failed to save route".

#### Actions
| action | UI control | HTTP | notes |
|---|---|---|---|
| Create | "Create Route" | POST `/event-routes` `{event_type_id}` | `event-route:create` + SU |
| Update | "Update Route" | PUT `/event-routes/{id}` `{enabled}` | `event-route:update` + SU |
| Edit | ⋯ "Edit Route" | — | |
| Disable | ⋯ "Disable Route" | PUT `/event-routes/{id}` `{enabled:false}` | CD "{key} events will stop being published to {channel} until the route is enabled again." / "Disable". Toast "Route disabled". SU. |
| Enable | ⋯ "Enable Route" | PUT … `{enabled:true}` | no confirm. Toast "Route enabled". |
| Delete | ⋯ "Delete Route" | DELETE `/event-routes/{id}` | TCD (type the event key) "This removes the route. Its events stop being published until a new route is created." Toast "Route deleted". `event-route:delete` + SU. |
| Toggle event type | switch (aria "Enable {key}" / "Disable {key}") | PUT `/tenant-event-types` | Toasts "eventTypes.page.toast.enabled/disabled" and "…updateFailed". **`webhook-endpoint:update`** + SU. |
| Load types | (auto) | GET `/event-types` [webhook-endpoint:read OR event-route:read]; GET `/tenant-event-types` [webhook-endpoint:read] | |

Backend (`internal/event/routes.go`): `/event-routes` GET `/`, GET `/{u}` [event-route:read]; POST [event-route:create SU]; PUT `/{u}` [event-route:update SU]; DELETE `/{u}` [event-route:delete SU]. `/event-types` GET. `/tenant-event-types` GET / PUT (SU).

---

<a id="c17"></a>

## 17. Console › Audit logs

#### Routes
| path | component | shows |
|---|---|---|
| `/monitoring?tab=audit` | `pages/audit-log/AuditLogPage.tsx` → `components/AuditLogListing.tsx` | "Audit Log". Server list GET `/management-audit-log`. Search "Search audit entries by action or resource type…". Filters: **Resource** (user, client, role, policy, tenant, identity_provider, registration_flow, branding), **Outcome** (success, failure, partial). Row click → details. |
| `/audit-log/:uuid` | `pages/audit-log/details/AuditLogDetailsPage.tsx` | "Details" card (Action, Actor, Resource Type, Resource ID, Outcome, IP Address, Timestamp) and "Changes" card. Not found: "Audit entry not found". Back: "Back to Audit Log". |

#### Forms
None (read-only).

#### Actions
| action | UI control | HTTP | notes |
|---|---|---|---|
| List / search / filter / paginate | toolbar | GET `/management-audit-log?resource_type&action&outcome&page&limit&sort_by&sort_order` | `audit:read`. **QA BUG:** the search term is written to both `resource_type` and `action` (`SEARCH_FIELDS`, AuditLogListing.tsx:10). The repository matches both by **exact equality** joined with AND (`repository_management_audit_log.go:73-78`), so free-text search almost never returns rows. The Resource filter also overwrites the search's `resource_type`. |
| View entry | row click | GET `/management-audit-log/{uuid}` | audit:read |

Backend (`internal/auditlog/routes.go`): GET `/management-audit-log/`, GET `/{audit_log_uuid}` [audit:read].

---

<a id="c18"></a>

## 18. Console › Monitoring and auth-event logs

#### Routes
| path | component | shows |
|---|---|---|
| `/monitoring` | `pages/monitoring/MonitoringPage.tsx` | "Monitoring". Tabs "Sign-in Logs" (`logs`) / "Audit Log" (`audit`). Gate auth_event:read or audit:read. |
| `/monitoring?tab=logs` | `pages/log-monitoring/LogMonitoringPage.tsx` → `components/AuthEventListing.tsx` | Server list GET `/auth-events`. Search "Search events by type or IP…". Filters **Category** (AUTHN, AUTHZ, SESSION, USER, SYSTEM), **Severity** (INFO, WARN, CRITICAL), **Result** (success, failure). "Export" menu: CSV / JSON. |
| `/logs/:eventId` | `pages/log-monitoring/details/AuthEventDetailsPage.tsx` | "Event Details": Event ID, Category, Severity, Result, Timestamp, IP Address, User agent, Trace ID, Error reason, Metadata. Back: "Back to Monitoring". |

#### Forms
None.

#### Actions
| action | UI control | HTTP | notes |
|---|---|---|---|
| List / filter / paginate | toolbar | GET `/auth-events?event_type&ip_address&category&severity&result&page&limit&sort_*` | `auth_event:read`. **QA BUG:** search sets both `event_type` and `ip_address`. The repository ANDs `event_type ILIKE term%` with `host(ip_address) ILIKE term%` (`repository_event.go:116-120`), so a type search ("authn…") or an IP search matches nothing. |
| Export | "Export" → "CSV" / "JSON" | GET `/auth-events/export?format=csv\|json&…filters` | `auth_event:read`. **QA BUG:** `buildExportUrl` builds `"/auth-events/export?…"` without the `/api/v1` base (`AuthEventListing.tsx:21-27`) and `window.open`s it, so the request goes to the SPA (Not Found), not the API. |
| View event | row click | GET `/auth-events/{id}` | auth_event:read |
| Count (dashboard) | — | GET `/auth-events/count?event_type=` | auth_event:read |

Backend (`internal/authevent/routes.go`): GET `/auth-events/`, `/count`, `/export`, `/{auth_event_uuid}` [auth_event:read]. The handler accepts `user`, `category`, `severity`, `result`, `event_type`, `ip_address`, `date_from`, `date_to` (`handler_event.go:170-200`).

---

<a id="c19"></a>

## 19. Console › Dashboard

#### Routes
| path | component | shows |
|---|---|---|
| `/dashboard` | `pages/dashboard/DashboardPage.tsx` | Header "Dashboard". MFA banner ("Secure your account with two-factor authentication" + "Set up MFA", or "Two-factor authentication is enabled"). 4 stat tiles: Users ("{active} active / {pending} pending"), Applications ("{active} active clients"), Sign-ins (24h), Failed sign-ins (24h) (shows "{n} account lockouts to date" when the viewer has `auth_event:read`; on error the tile reads "Unavailable"). "IAM Shortcuts". "Application Access". "Security Posture". "Recent Activity" (latest 5 events). |

#### Forms
None.

#### Actions
| action | UI control | HTTP | notes |
|---|---|---|---|
| Load summary | (auto) | GET `/dashboard/summary` | perm `tenant:read`. The route has no UI rule, so a user without `tenant:read` sees "Unavailable" tiles. |
| Lockout count | (auto) | GET `/auth-events/count?event_type=authn_login_lock` | `auth_event:read`; only called when the viewer holds it |
| Own MFA status | (auto) | GET `/mfa/status` | `account:mfa:read:self` |
| Recent activity | (auto) | GET `/auth-events?page=1&limit=5&sort_by=created_at&sort_order=desc` | `auth_event:read` |
| Set up MFA | "Set up MFA" | — | opens the identity app account page (`openIdentityAccount(identityUrl,"mfa")`) |
| Shortcut | "Users & Roles" / "Security Policies" / "Services & APIs" / "Identity Providers" | — | navigates to `/users`, `/security`, `/services`, `/providers/identity` |
| Create OAuth client | "Create OAuth Client" | — | navigates to `/clients` (the list, **not** `/clients/create`) |
| View docs | "View Documentation" | — | **QA: no onClick, so the button does nothing** (`DashboardPage.tsx:~292`) |
| Security shortcut | "Multi-Factor Auth" / "Password Policy" / "Sessions" / "Threat Protection" / "IP Restrictions" | — | `/security?tab=mfa|password|sessions|threat|ip-restrictions` |
| View all activity | "View all" | — | `/monitoring?tab=logs` |

Backend: `GET /dashboard/summary` [tenant:read].

---

<a id="c20"></a>

## 20. Console › Workload identity

Route gate: `crud("/workload-identity","workload-identity-federation")`.

#### Routes
| Path | Page file | What it shows |
|---|---|---|
| `/workload-identity` | ApplicationsPage defaultTab workload-identity → `pages/workload-identity/components/WorkloadIdentityListing.tsx` | Cols: Federation, Subject Pattern, Scopes ("None"), Status, Created. Filter **Status** (`is_active`). **New Federation**. |
| `/workload-identity/create` | `pages/workload-identity/form/WorkloadIdentityAddOrUpdateForm.tsx` | "New Workload Identity Federation": Basic Information, Trust, Issued Token (Allowed scopes, Attribute mapping) |
| `/workload-identity/:federationId` | `pages/workload-identity/details/WorkloadIdentityDetailsPage.tsx` | Header (Issuer, Subject claim, Created; **Edit** only — no header menu). Tabs **Trust** (Issuer, Audience, Subject claim, Subject pattern), **Issued Token** (Allowed scopes, Attribute mapping). |
| `/workload-identity/:federationId/edit` | same form | Client select disabled |

#### Forms
**Federation add/edit** (`lib/validations/workloadIdentitySchema.ts`)
| Field | Control | Req | Client | Server (`internal/federation/validation_workload_identity_federation.go`) |
|---|---|---|---|---|
| Name | text | yes | required, ≤100 (:180-183) | Required, Length(1,100) (:183-184) |
| Description | textarea | no | ≤2000 (:184-190) | ≤2000 |
| Client | select (first 100 clients only, `useClients({limit:100})`, form.tsx:68-75); disabled on edit | yes | required (:179) | client_uuid Required |
| Active | switch | – | boolean default true | – |
| Issuer URL | url | yes | ≤512, absolute, https, has host, no trailing `/` (:67-87) | Required, ≤512 (+URL checks) |
| Audience | text + "Linked APIs:" quick-fill buttons | yes | required, ≤512 (:197-203); must be identifier of an active API linked to the client ("Must be the identifier of an active API linked to t…", form.tsx:187) | Length(1,512) |
| Subject claim | text | no | default "sub", ≤100 (:204-210) | ≤100 |
| Subject pattern | text | yes | ≤512; if contains `*`/`?`: must not start with wildcard and ≥6 literal chars (:98-115) | Length(1,512) |
| Allowed scopes | FormScopeField | no | each ≤128 (:152-167) | |
| Attribute mapping | key/value editor **Add** / **Remove mapping** | no | ≤16 entries; source non-empty ≤128; target required, not reserved (iss, sub, aud, exp, …, roles, permissions, act, token_use…), `/^[a-z][a-z0-9_]{0,63}$/` (:36-56,123-149) | server mirrors |

#### Actions
| Action | UI control | HTTP | Notes |
|---|---|---|---|
| List | listing | GET `/workload-identity-federations?…` | workload-identity-federation:read |
| View | **View Details** | GET `/workload-identity-federations/{id}` | |
| Create | **New Federation** → **Create Federation** | POST `/workload-identity-federations` | :create + SU |
| Edit | **Edit Federation** / **Edit** → **Save Changes** | PUT `/workload-identity-federations/{id}` | :update + SU |
| Activate | **Activate Federation** → **Activate** | PUT `/workload-identity-federations/{id}` (full body, `is_active:true`) | no status endpoint; plain confirm |
| Deactivate | **Deactivate Federation** → **Deactivate** | PUT full body `is_active:false` (WorkloadIdentityActions.tsx:30-44) | red confirm |
| Delete | **Delete Federation** | DELETE `/workload-identity-federations/{id}` | type-to-confirm name; :delete + SU (row menu only) |

#### Backend routes (`internal/federation/routes.go:20-38`)
| Method | Path | perm | SU |
|---|---|---|---|
| GET | `/workload-identity-federations/`, `/{id}` | workload-identity-federation:read | – |
| POST | `/workload-identity-federations/` | …:create | SU |
| PUT | `/workload-identity-federations/{id}` | …:update | SU |
| DELETE | `/workload-identity-federations/{id}` | …:delete | SU |

---

<a id="c21"></a>

## 21. Console › Messaging (email and SMS providers)

#### Routes
| path | component | shows |
|---|---|---|
| `/messaging` | `pages/messaging/MessagingPage.tsx` | "Messaging". Tabs "Email Delivery" / "SMS Delivery" (`?tab=email|sms`). Gate email-config:read or sms-config:read. |
| `?tab=email` | `messaging/email/EmailDeliveryPage.tsx` | Provider, Host, Port, Encryption, Username, From Address/Name, Reply-To, Created, Last updated, Test mode badge. Empty state with "Configure". |
| `?tab=sms` | `messaging/sms/SMSDeliveryPage.tsx` | Provider and SMS settings; "Configure". |
| `/messaging/email/configure` | `messaging/email/EmailConfigPage.tsx` | "Configure Email Delivery" (SMTP only). Gate `email-config:update`. |
| `/messaging/sms/configure` | `messaging/sms/SMSConfigPage.tsx` | "Configure SMS Delivery". Gate `sms-config:update`. |

#### Forms
**F-M1 Email (SMTP)** (`EmailConfigPage.tsx:45-63`; payload always `provider:"smtp"`; password is sent only when non-empty)

| field | control | req | client | server (`internal/notifier/validation_email_config.go`) |
|---|---|---|---|---|
| Host ("smtp.example.com") | text | no | — | ≤255 |
| Port ("587") | number | no | 1–65535 "Port must be between 1 and 65535" | when ≠0: Min 1, Max 65535 |
| Encryption | select TLS / SSL / None | no | — | when set: In(tls,ssl,none) |
| Username / Password | text / secret ("•••••••• (unchanged)"; "Leave blank to keep the stored value…") | no | — | Username ≤255 |
| From Address ("noreply@example.com") | email | yes | yup email "Enter a valid email address"; "From address is required" | Required; email; ≤255 |
| From Name | text | no | — | ≤255 |
| Reply-To ("support@example.com") | email | no | yup email | email; ≤255 |
| Logo URL | url | no | max 2048 + `^https?://` | — |
| Test mode | switch | no | — | — |

- Submit "Save Changes". Toast "Email delivery settings saved". Discard dialog uses the messaging.shared copy.

**F-M2 SMS** (`SMSConfigPage.tsx:34-44`; `smsProviders.ts`)

| field | control | req | client | server (`validation_sms_config.go`) |
|---|---|---|---|---|
| SMS Provider | select Twilio / AWS SNS / Vonage (+ "Log (testing)" only if the server lists it as allowed) | yes | "Provider is required" | Required; In(twilio,sns,vonage[,log only when APP_ENV=development]) |
| Account SID (label varies by provider) | text | no | max 255 "Must not exceed 255 characters" | ≤255 |
| Auth Token (label varies) | secret | required **only when the provider changed** | — | — |
| From Number (twilio, vonage) | phone | no | max 50; `isValidPhone` "Invalid phone number format" | ≤50 |
| Sender ID (sns, vonage) | text | no | max 50 | ≤50 |
| Daily Send Limit | number | no | ≥0 "Must be zero or greater" | — |
| Test mode | switch | no | — | — |

- Toast "SMS delivery settings saved".

#### Actions
| action | UI control | HTTP | notes |
|---|---|---|---|
| Load | (auto) | GET `/email-config`, GET `/sms-config` | `email-config:read`, `sms-config:read` |
| Status | (auto, also used by Invites) | GET `/email-config/status`, `/sms-config/status` | read |
| Configure | "Configure" | — | → configure pages |
| Save | "Save Changes" | PUT `/email-config` / PUT `/sms-config` | `email-config:update` / `sms-config:update` + SU |
| Cancel | "Cancel" | — | guarded |

---

<a id="c22"></a>

## 22. Console › Tenant settings

#### Routes
| path | component | shows |
|---|---|---|
| `/settings` | `pages/tenant-settings/TenantSettingsPage.tsx` | "Tenant Settings". Tabs (`?tab=`; the default tab is omitted from the URL), filtered by permission: **General** (`tenant:read`: TenantUrls (console + identity URLs) and "Tenant Members"), **Rate Limits**, **Audit**, **Maintenance** (`tenant-setting:read`). Gate: tenant-setting:read or tenant:read. |

#### Forms (`components/SettingsPanels.tsx`; server `internal/tenant/validation_setting.go:20-140`)
| form | field | control | client | server |
|---|---|---|---|---|
| F-TS1 Rate limit (`rateLimitConfigSchema.ts:11-14`) | Enabled | switch | bool | bool |
| | Requests per Window | number | ≥1, integer | **1–100000** |
| | Window Duration (seconds) | number | ≥1, integer | **1–3600** |
| | Per IP | switch | bool | bool; unknown keys rejected |
| F-TS2 Audit (`auditConfigSchema.ts:5-8`) | Enabled / PII Masking | switches | bool | bool |
| | Retention (days) | number | ≥1, integer | **1–3650** |
| | Log Level | select debug/info/warn/critical | oneOf "Invalid log level" | same |
| F-TS3 Maintenance (`maintenanceConfigSchema.ts:5-24`) | Enabled | switch | — | bool |
| | Maintenance Message | textarea | required "Message is required"; max 500 | non-empty string |
| | Scheduled Start / Scheduled End | datetime | end after start "Scheduled end must be after scheduled start" | RFC3339 |

Each panel: submit "Save Changes". Toasts "Rate limit config saved successfully" / "Audit config saved successfully" / "Maintenance config saved successfully". On load failure the panel shows an error instead of the form (it never saves defaults).

#### Actions
| action | UI control | HTTP | notes |
|---|---|---|---|
| Load / Save rate limit | "Save Changes" | GET / PUT `/tenant-settings/rate-limit` | `tenant-setting:read` / `tenant-setting:update` + SU |
| Load / Save audit | "Save Changes" | GET / PUT `/tenant-settings/audit` | same |
| Load / Save maintenance | "Save Changes" | GET / PUT `/tenant-settings/maintenance` | same |
| Members list | (General tab) | GET `/tenants/{t}/members` | tenant:read |
| Add member | "Add Member" (dialog "Add Member to Tenant"; candidates from GET `/users/membership-candidates`) | POST `/tenants/{t}/members` `{user_id,role}` | tenant:update + SU (candidates need `tenant:member:create`) |
| Invite member | "Invite" (dialog "Invite member") | POST `/tenants/{t}/members/invites` `{email,role}` | tenant:update + SU |
| Change role / transfer ownership | "Update Role" ("Change role") / transfer dialog | PATCH `/tenants/{t}/members/{m}/role` | tenant:update + SU |
| Remove member | "Remove Member" | DELETE `/tenants/{t}/members/{m}` | tenant:update + SU |

---

<a id="c23"></a>

## 23. Identity › Hosted login and sign-in flows

#### Routes
| Path | Page file | Purpose |
|---|---|---|
| `/` | routes.tsx (Navigate) | Redirects to `/login` (access `home`) |
| `/login` | pages/login/LoginPage.tsx → components/LoginForm.tsx | Password sign-in, social buttons, magic-link send, MFA step, forced password change step |
| `/magic-link` | pages/magic-link/MagicLinkPage.tsx | Verifies a magic-link token from email and finishes sign-in |
| `/sms-login` | pages/sms-login/SMSLoginPage.tsx | Passwordless SMS OTP sign-in |
| `/recovery` | pages/recovery/BackupCodeRecoveryPage.tsx | Account recovery with email + password + backup code (resets MFA) |
| `/account-link` | pages/account-link/AccountLinkPage.tsx | Confirms linking a social/broker identity to an existing account |
| `/callback` | pages/oauth/callback/OAuthCallbackPage.tsx | First-party broker return: exchanges code+PKCE at `/oauth/token` (cookie delivery) |
| `/authorize`, `/oauth/authorize` | pages/oauth/authorize/OAuthAuthorizePage.tsx | Hosted authorize: probes `/oauth/authorize`, routes to login, consent, step-up or redirect |
| `/login-success` | pages/login-success/LoginSuccessPage.tsx | Post-auth continuation: resumes the OAuth `request_id`, otherwise goes to `/account/profile` |
| `/account-locked` | pages/account-locked/AccountLockedPage.tsx | Static lockout notice. **No in-app navigation to it was found**; lockout is shown inline in LoginForm.tsx:270-273/495-499 |
| `/too-many-requests` | pages/too-many-requests/TooManyRequestsPage.tsx | 429 page with a countdown from `location.state.retryAfter` (line 16). **No in-app navigation to it was found** |
| `/tenant-unavailable` | pages/tenant-unavailable/TenantUnavailablePage.tsx | Suspended or inactive tenant; reached from boot (app/boot.ts:91) |
| `/service-unavailable` | pages/service-unavailable/ServiceUnavailablePage.tsx | Boot failure page with a "Try again" button (app/boot.ts:91) |
| `/no-access` | pages/no-access/NoAccessPage.tsx | Copy differs for guests and signed-in users. **No in-app navigation to it was found** |
| `*` | pages/not-found/NotFoundPage.tsx | 404 (access `session`) |

#### Forms
| Form / field | Control | Req | Client-side validation (file:line) | Server rule |
|---|---|---|---|---|
| Login: Email or username | text (FormInputField, not email type) | Y | required, max 255 (authSchema.ts:62-65) | `Username` required, 1-255 (internal/authn/validation_login.go:14-16) |
| Login: Password | password | Y | required only, no policy check at login (authSchema.ts:69) | required, 1-128 (validation_login.go:18-20). Lockout returns `account_locked`; throttling returns `rate_limited` |
| Login MFA: Verification method | radio cards (totp, webauthn, sms, email_otp, backup_code) | Y | the first allowed method is preselected (LoginMFAStep.tsx:52-53) | method required, 1-32 (validation_mfa_login.go:19) |
| Login MFA: Code | FormCodeField | Y (not for webauthn) | numeric methods need exactly 6 digits, or `mfa_totp_digits` (8) for TOTP (LoginMFAStep.tsx:74-79) | challenge token 1-2048 and code 0-64 (validation_mfa_login.go:18-20) |
| Login MFA: Trust this device | checkbox | N | none (line 191) | sets the trusted-device cookie |
| Forced password change: New password / Confirm | password + policy checklist | Y | buildResetPasswordSchema: policy plus matching confirm (LoginPasswordChangeStep.tsx:37,47; authSchema.ts:171-178) | tenant password policy |
| SMS login: Phone number | FormPhoneField | Y | non-empty guard before send (SMSLoginPage.tsx:46) | required, 1-20, `valid.Phone` (validation_sms_login.go:12) |
| SMS login: Verification code | FormCodeField numeric | Y | digits only, max 6, verify disabled below 6 (SMSLoginPage.tsx:62,165,175) | OTP exactly 6 (validation_sms_login.go:20) |
| Recovery: Email address | email | Y | `EMAIL_PATTERN` (BackupCodeRecoveryPage.tsx:17,185) | required, `valid.Email` (internal/user/validation_account.go:98) |
| Recovery: Password | password | Y | non-empty (BackupCodeRecoveryPage.tsx:84,206) | required (validation_account.go:99) |
| Recovery: Backup code | text | Y | trimmed and non-empty, plus `client_id` must be present (lines 84,206) | code required, client_id required (validation_account.go:100-101) |
| Magic link | none (token comes from the URL) | n/a | invalid if the query is incomplete (MagicLinkPage.tsx:47) | the server verifies the token |
| Account link | none (confirm button) | n/a | needs a session, otherwise shows "Sign in to continue" (AccountLinkPage.tsx:106-114) | token checked by validateAccountLinkToken; JWT required on confirm |

#### Flows / Actions
| Step / action | UI control (EN) | API | Notes |
|---|---|---|---|
| Boot: resolve tenant and client | none | GET `/tenant?host=&client_id=` (tenants/index.ts:34), GET `/client?client_id=` | Failures route to `/tenant-unavailable` or `/service-unavailable` |
| Session probe | none | GET `/account` | Drives the route-access guard |
| Load social providers | provider buttons | GET `/oauth/connections?client_id=` | Shows "or continue with email" divider |
| Password sign-in | "Sign in" ("Signing in…") | POST `/login?client_id\|tenant_id` | Credential limit of 10/min/IP. Results: success, `mfa_required`, `password_change_required`, `email_verification_required` (→ `/email-verification`), phone verification required (→ `/sms-login`), `rate_limited` or `account_locked` (inline countdown "You can try again in N seconds") |
| Forgot link | "Forgot password?" | none | Goes to `/forgot-password` and keeps the query string |
| Magic link send | "Email me a sign-in link" ("Sending sign-in link…") | POST `/magic-link/send` | Needs the identifier to be an email (login.form.magicLinkEmailRequired). Success view has "Back to password sign in" |
| Magic link verify | "Continue" (auto-redirect) | POST `/magic-link/verify?<query>` | Errors: invalid link, or expired with "Back to sign in" |
| Social / broker sign-in | "Continue with {name}" | navigates to `/oauth/authorize?...&idp_hint=` → upstream → GET `/oauth/callback/{idp}` → `/callback` → POST `/oauth/token` (authorization_code + PKCE, `X-Token-Delivery: cookie`) | Callback errors: provider declined, incomplete, expired |
| Broker account-link prompt | notice "…account link…" on login | none | Shown when `return_to` points at `/account-link` |
| Account link describe | none | GET `/account-link/{token}` | Broker binding cookie, no session |
| Account link confirm | "Link {provider} account" ("Linking accounts…") / "Cancel" | POST `/account-link/{token}/confirm`, then POST `/oauth/broker/resume` | JWT required on confirm; resume is HLS |
| MFA: choose method | "Verification method" radio: Authenticator app / Passkey / Text message / Email OTP / Backup code | none | Methods come from `mfa_allowed_methods` |
| MFA: send SMS | "Send code to my phone" / "Resend code" | POST `/login/mfa/send-sms` | 10/min/IP; `rate_limited` shows a countdown |
| MFA: send email OTP | "Send code to my email" / "Resend code" | POST `/login/mfa/send-email-otp` | same limits |
| MFA: passkey | "Use passkey" ("Waiting for device…") | POST `/login/mfa/webauthn/begin`, then POST `/login/mfa/verify` (method=webauthn) | WebAuthn ceremony |
| MFA: verify TOTP / SMS / email / backup code | "Verify" ("Verifying…"), "Trust this device…" | POST `/login/mfa/verify` | Issues an acr=2 session. Backup code uses only the first token of a pasted list (lib/mfaMethods.ts) |
| MFA: cancel | "Cancel" / "Back to login" | none | |
| Forced password change | "Set new password" ("Saving…"), "Back to sign in" | POST `/password/check` (live), POST `/login/password-change?<ticket>` | Can lead to MFA afterwards |
| SMS login send | "Send Code" ("Sending…") | POST `/sms-login/send` | 10/min/IP |
| SMS login verify | "Verify & Sign In" / "Resend code" / "Back to login" | POST `/sms-login/verify` | May return `mfa_required`, which shows the MFA step |
| Backup-code recovery | "Recover Account" ("Verifying…"), then "Go to sign in" | POST `/recovery/backup-code` | 10/min/IP; resets MFA |
| Authorize probe | none, or "Try again" / "Set up two-step verification" / "Back to sign in" on error | GET `/oauth/authorize?<query>` | Results: `login_required` → `/login?request_id`; `consent_required` → `/oauth/consent/:id`; `step_up_required` → in-place step-up then one retry; prompt=none posts the error to the RP |
| Login success continuation | none (spinner "login.success.signingIn") | POST `/oauth/authorize/continue {request_id}` | HLS; falls back to `/account/profile` |
| Silent token refresh | none | POST `/refresh-token` | CSRF when cookie-authenticated |
| Locked / 429 / tenant / no-access pages | "Back to sign in" / "Back to the app" / "Try again" | none | 429 counts down from `retryAfter` |

---

<a id="c24"></a>

## 24. Identity › Registration (sign-up)

#### Routes
| Path | Page file | Purpose |
|---|---|---|
| `/register` | pages/register/RegisterPage.tsx → components/RegisterForm.tsx | Self sign-up driven by the registration context |
| `/register/invite` | pages/register/invite/RegisterInvitePage.tsx → components/RegisterInviteForm.tsx | Invite acceptance (signed `invite_token`, `expires`, `sig`) |
| `/email-verification` | pages/register/verify-email/VerifyEmailPage.tsx | Email OTP verification after sign-up or login (access `verify-email`) |
| `/register/profile` | pages/register/profile/RegisterProfilePage.tsx | Post-registration profile setup (access `profile-setup`) |

#### Forms
| Form / field | Control | Req | Client-side validation (file:line) | Server rule |
|---|---|---|---|---|
| Register: Full name | text | only if the context's `required_fields` includes fullname | trim, max 255 (authSchema.ts:102-104; RegisterForm.tsx:42) | Fullname 0-255; the flow enforces required_fields (internal/authn/validation_register.go:29-30) |
| Register: Phone | phone | only if required_fields includes phone | 7-15 digits and `PHONE_SHAPE` (authSchema.ts:91-98,105-115) | phone validator (validation_register.go:44-46) |
| Register: Email | email | Y | required, email, max 255 (authSchema.ts:116-120) | email validator, plus Username required 1-255 with charset (validation_register.go:24-34) |
| Register: Password | password + checklist + live check | Y | tenant policy (authSchema.ts:121) | 8-128 in the DTO (validation_register.go:56-58) plus tenant policy (default 12) |
| Register: Confirm password | password | Y | must match (authSchema.ts:122-125) | none |
| Register: Terms/Privacy consent | FormConsentCheckbox | Y | `oneOf([true])` (authSchema.ts:15-20; RegisterForm.tsx:243) | consent recorded at registration |
| Invite: Email | read-only (from the invite) | n/a | none | bound to the invite |
| Invite: Password / Confirm / Consent | password, password, checkbox | Y | policy, match, consent (RegisterInviteForm.tsx:27-35) | `invite_token` 1-500, `expires` 1-50, `sig` 1-500 required (validation_register.go:117-127) |
| Verify email: Verification code | text | Y | required, exactly 6 (VerifyEmailPage.tsx:22) | OTP 4-12, email required (validation_email_verification.go:26-33) |
| Profile setup: First Name / Last Name | text | Y | required, 1-100 (RegisterProfileForm.tsx:18-19) | first name 1-100 (internal/user/validation_profile.go:15-17) |
| Profile setup: Gender | select (genderOptions) | Y | required (RegisterProfileForm.tsx:20) | In(male, female, other, prefer_not_to_say) (validation_profile.go:23) |

#### Flows / Actions
| Step / action | UI control (EN) | API | Notes |
|---|---|---|---|
| Load registration context | "Retry" on failure ("We could not confirm this sign-up link's requirements…") | GET `/registration_context?client_id&registration_flow` | Sets required_fields and verification_required |
| `screen_hint=signup` redirect | none | none | LoginForm.tsx:151-159 sends the user to `/register` |
| Live password policy check | checklist | POST `/password/check` | debounced |
| Create account | "Create account" ("Creating account…") | POST `/register?client_id\|tenant_id\|registration_flow` | 10/min/IP. `email_verification_required` leads to `/email-verification`. Server field errors are mapped onto the fields |
| Sign in instead | "Sign in instead" | none | |
| Invite context | "Checking your invitation…" | GET `/invite?invite_token=` | Invalid invite shows "This invitation is no longer valid." with "Back to sign in" |
| Invite: signed in as someone else | "Sign out to continue" ("Signing out…") | POST `/logout` | |
| Invite accept | "Create account" | POST `/register/invite?invite_token&expires&sig` | 10/min/IP |
| Verify email | "Verify email" ("Verifying…") | POST `/email-verification/verify` | 10/min/IP |
| Resend verification | "Didn't receive a code? Resend" | POST `/email-verification/send` | 10/min/IP |
| Create profile | "Create Profile" ("Creating…"), then "Continue" (auto-redirect) | POST `/profile` | JWT + CSRF |

---

<a id="c25"></a>

## 25. Identity › Password reset

#### Routes
| Path | Page file | Purpose |
|---|---|---|
| `/forgot-password` | pages/forgot-password/ForgotPasswordPage.tsx → components/ForgotPasswordForm.tsx | Request a reset email |
| `/reset-password` | pages/reset-password/ResetPasswordPage.tsx → components/ResetPasswordForm.tsx | Set a new password from the signed link |

#### Forms
| Form / field | Control | Req | Client-side validation (file:line) | Server rule |
|---|---|---|---|---|
| Forgot: Email | email | Y | required, email, max 255 (authSchema.ts:161-167) | required, 1-255, email; `request_id` must be a UUID (internal/authn/validation_forgot_password.go:15-20) |
| Reset: New password | password + checklist | Y | tenant policy (authSchema.ts:171-173) | required (validation_reset_password.go:9) plus tenant policy and history |
| Reset: Confirm password | password | Y | must match (authSchema.ts:174-177) | none |

#### Flows / Actions
| Step / action | UI control (EN) | API | Notes |
|---|---|---|---|
| Request reset | "Send reset instructions" ("Sending…") | POST `/forgot-password?client_id\|tenant_id` | 10/min/IP. Success: "Password reset instructions have been sent to your email" |
| Back | "Back to login" | none | |
| Validate link and load policy | none, or "Invalid or expired reset link" + "Request new reset link" | POST `/reset-password/context?<link query>` | |
| Submit new password | "Reset password" ("Resetting…") | POST `/password/check` (live), POST `/reset-password?<link query>` | 10/min/IP. Success shows "Go to login" |
| Reset from account | "Send password reset link" (ChangePasswordPage.tsx:129) | POST `/forgot-password` | Link "Forgot your current password?" |

---

<a id="c26"></a>

## 26. Identity › Sessions

#### Routes
| Path | Page file | Purpose |
|---|---|---|
| `/account/sessions` | pages/account/sessions/AccountSessionsPage.tsx | Lists active sessions; revoke one, others or all |

#### Forms
| Form / field | Control | Req | Client-side validation | Server rule |
|---|---|---|---|---|
| (none, buttons with confirmation only) | n/a | n/a | n/a | n/a |

#### Flows / Actions
| Step / action | UI control (EN) | API | Notes |
|---|---|---|---|
| List sessions | rows show "{browser} on {os}", "Signed in {date}", "Last active {date}", "Unknown IP" | GET `/account/sessions` | Empty state: "No active sessions found." |
| Revoke one session | "Revoke" → "Confirm revoke" / "Cancel" | DELETE `/account/sessions/{uuid}` | PSU; toast "Session revoked" |
| Sign out other devices | "Sign out other devices" ("Signing out…") | DELETE `/account/sessions/others` | PSU |
| Sign out everywhere | "Sign out everywhere" → confirm "Sign out everywhere" / "Cancel" | DELETE `/account/sessions` | PSU; then local logout and navigation |

---

<a id="c27"></a>

## 27. Identity › MFA

#### Routes
| Path | Page file | Purpose |
|---|---|---|
| `/account/mfa` | pages/account/mfa/MFAPage.tsx | Overview with protected status, method rows, backup-code count, "Reset MFA" |
| `/account/mfa/totp` | pages/account/mfa/TOTPSetupPage.tsx | Authenticator app enrol/remove, backup codes |
| `/account/mfa/passkeys` | pages/account/mfa/PasskeySetupPage.tsx | Passkey register/list/remove |
| `/account/mfa/sms` | pages/account/mfa/SMSSetupPage.tsx | SMS factor enrol/remove |
| `/account/mfa/email-otp` | pages/account/mfa/EmailOtpSetupPage.tsx | Email OTP factor enrol/remove |
| (dialog) | components/stepup/StepUpDialog.tsx | Global step-up prompt |

#### Forms
| Form / field | Control | Req | Client-side validation (file:line) | Server rule |
|---|---|---|---|---|
| TOTP: Verification code | FormCodeField | Y | length must equal the tenant digits, 6 or 8 (TOTPSetupPage.tsx:343,350) | 6-8 characters, digits only (internal/mfa/validation_mfa.go:13) |
| Passkey: Passkey name (optional) | text | N | empty becomes "Security Key" (PasskeySetupPage.tsx:67,73) | `name` query param on register/finish |
| SMS: Phone number | text | Y | trimmed non-empty (SMSSetupPage.tsx:113,125) | required, valid.Phone (validation_mfa.go:20) |
| SMS: Verification code | text numeric | Y | exactly 6, maxLength 6 (SMSSetupPage.tsx:144-155) | 4-10 (validation_mfa.go:28) |
| Email OTP: Email address | FormEmailField | Y | trimmed non-empty (EmailOtpSetupPage.tsx:115,126) | 3-254, valid.Email (validation_mfa.go:35) |
| Email OTP: Verification code | FormCodeField | Y | exactly 6 (EmailOtpSetupPage.tsx:147,154) | 4-10 (validation_mfa.go:43) |
| Step-up: method + code | radio + code | Y | numeric codes must be full length (StepUpDialog.tsx:109) | challenge token 1-2048, method 1-32, code 0-64 (validation_mfa.go:51-53) |

#### Flows / Actions
| Step / action | UI control (EN) | API | Notes |
|---|---|---|---|
| Load status | "Set up" / "Manage" per method; "Active" / "Inactive" | GET `/mfa/status` | |
| TOTP begin | "Begin setup" ("Preparing…") / "Cancel" | POST `/mfa/totp/enroll` | NFU |
| TOTP scan | "I've scanned the code" / "Back"; "Manual entry key" | none | QR code |
| TOTP verify | "Verify & enable" ("Verifying…") | POST `/mfa/totp/verify` | NFU; returns backup codes |
| Backup codes view | "Reveal codes", "Copy all" / "Copied!", "Download", "Done" | none | |
| Regenerate backup codes | "Regenerate" ("Generating…") | POST `/mfa/backup-codes/regenerate` | FSU |
| Remove TOTP | "Remove authenticator app" → MfaShell "Remove" ("Removing…") / "Cancel" | DELETE `/mfa/totp` | FSU |
| Register passkey | "Register passkey" ("Waiting for device…") | POST `/mfa/webauthn/register/begin`, POST `/mfa/webauthn/register/finish?name=` | NFU; toast `Passkey "{name}" registered` |
| Remove passkey | "Remove passkey {name}" | DELETE `/mfa/webauthn/{uuid}` | FSU |
| SMS send | "Send verification code" ("Sending code…") | POST `/mfa/sms/enroll {phone}` | NFU |
| SMS verify | "Verify & enable" / "Back" | POST `/mfa/sms/verify` | NFU |
| SMS remove | "Remove SMS authentication" → "Remove" | DELETE `/mfa/sms` | FSU |
| Email OTP send | "Send verification code" | POST `/mfa/email-otp/enroll {email}` | NFU |
| Email OTP verify | "Verify & enable" | POST `/mfa/email-otp/verify` | NFU |
| Email OTP remove | "Remove Email OTP authentication" → "Remove" | DELETE `/mfa/email-otp` | FSU |
| Reset all MFA | "Reset MFA" → confirm "Reset MFA" ("Resetting…") | POST `/mfa/reset` | FSU |
| Step-up: start | dialog ("Preparing verification…") | POST `/mfa/step-up/challenge` | "No second factor is available…" when the user has none |
| Step-up: send | "Send code to my phone" / "Send code to my email" / "Resend code" | POST `/mfa/step-up/send-sms`, POST `/mfa/step-up/send-email-otp` | |
| Step-up: verify | "Verify" / "Use passkey" / "Cancel" | POST `/mfa/webauthn/auth/begin` (passkey), POST `/mfa/step-up/verify` | Retries the original request once |
| Back to hub | "Back to Two-Factor Authentication" | none | |
| Not used by the UI | none | GET `/mfa/backup-codes/count`, GET `/mfa/webauthn/{uuid}/download` (FSU), POST `/mfa/webauthn/auth/finish` | Backend-only surface; test it through the API |

---

<a id="c28"></a>

## 28. Identity › Account and profile

#### Routes
| Path | Page file | Purpose |
|---|---|---|
| `/account` | routes.tsx (Navigate) | Redirects to `/account/profile` |
| `/account/profile` | pages/account/profiles/AccountProfilesPage.tsx | Lists profiles: default, edit, set default, delete |
| `/account/profile/new` | pages/account/profiles/ProfileFormPage.tsx | Create profile |
| `/account/profile/:profileId/edit` | pages/account/profiles/ProfileFormPage.tsx (+ AvatarField.tsx) | Edit profile and avatar |
| `/account/security` | pages/account/security/AccountSecurityPage.tsx | Hub with a "Change" row each for email, username and password |
| `/account/security/email` | pages/account/security/ChangeEmailPage.tsx | Two-step email change |
| `/account/security/username` | pages/account/security/ChangeUsernamePage.tsx | Username change |
| `/account/security/password` | pages/account/security/ChangePasswordPage.tsx | Password change, or send a reset link |
| `/account/phone` | pages/account/phone/VerifyPhonePage.tsx | Verify a phone number |
| `/account/identities` | pages/account/identities/LinkedIdentitiesPage.tsx | Connected social accounts: link and unlink |
| `/account/devices` | pages/account/devices/AccountDevicesPage.tsx | Trusted (MFA-remembered) devices |
| `/account/settings` | pages/account/settings/AccountSettingsPage.tsx | Timezone and language preferences |
| `/account/data` | pages/account/data/AccountDataPage.tsx (+ ConsentsCard.tsx) | Data export, consents ledger, entry point for deletion |

Sidebar (components/layout/AccountLayout.tsx:14-23): Profile, Security, Sessions, Devices, MFA, Identities, Connected apps (`/oauth/grants`), Settings, Data, and "Sign out" (POST `/logout`).

#### Forms
| Form / field | Control | Req | Client-side validation (file:line) | Server rule |
|---|---|---|---|---|
| Profile: Avatar URL | FormUrlField | N | absolute http(s) URL; max 1000; cannot be cleared once set (ProfileFormPage.tsx:39-50,194-199) | URL or uploaded path, 0-1000 (internal/user/validation_profile.go:27) |
| Profile: Avatar image | file picker (AvatarField) | N | PNG, JPEG, WebP or GIF; compressed to at most 2 MB (AvatarField.tsx:14,17,87,96-98) | multipart upload |
| Profile: First name | text | Y | trimmed non-empty, max 100 (ProfileFormPage.tsx:209-215) | 1-100 runes (validation_profile.go:15-17) |
| Profile: Middle / Last / Display name | text | N | max 100; cannot be cleared once set (ProfileFormPage.tsx:223-244) | NilOrNotEmpty, 0-100 (validation_profile.go:19-21) |
| Profile: Gender | select | N | none (ProfileFormPage.tsx:248) | In(male, female, other, prefer_not_to_say) (validation_profile.go:23) |
| Profile: Birthdate | date | N | cannot be cleared once set (ProfileFormPage.tsx:261) | date format (validation_profile.go:22,35) |
| Change email: New email address | email | Y | required; `/^[^\s@]+@[^\s@]+\.[^\s@]+$/` (ChangeEmailPage.tsx:130-134) | required, valid.Email (internal/user/validation_account.go:14) |
| Change email: Current password | password | Y | required (ChangeEmailPage.tsx:142) | required (validation_account.go:15); 401 shows "incorrect" |
| Change email: Verification code | text numeric | Y | required, `^\d{6}$`, maxLength 6 (ChangeEmailPage.tsx:95-100) | OTP exactly 6 (validation_account.go:21) |
| Change username: New username | text | Y | required, 3-50 (ChangeUsernamePage.tsx:64-67) | 3-50 plus UsernameCharset (validation_account.go:28); "taken" error |
| Change username: Current password | password | Y | required (ChangeUsernamePage.tsx:76) | required (validation_account.go:29) |
| Change password: Current / New / Confirm | password ×3 (new one has the policy checklist) | Y | all required (ChangePasswordPage.tsx:148,156,162); confirm must match (84-85); new must differ from current (88-89) | both required (validation_account.go:40-41) plus tenant policy (length, breach, history); policy errors shown on the new-password field |
| Verify phone: Phone number | text inputMode=tel | Y | non-empty (VerifyPhonePage.tsx:92,105-107) | required, validateAccountPhoneNumber (validation_account.go:63) |
| Verify phone: Verification code | text numeric | Y | non-empty (VerifyPhonePage.tsx:114,125-127) | required (validation_account.go:72) |
| Settings: Timezone / Language | select ×2 | N | trimmed, empty sends undefined (AccountSettingsPage.tsx:53) | timezone 0-50; preferred_language and locale 2-10 (internal/user/validation_setting.go:9-11) |

#### Flows / Actions
| Step / action | UI control (EN) | API | Notes |
|---|---|---|---|
| List profiles | none | GET `/profiles` | |
| Add profile | "Add profile" → "Create profile" ("Saving…") | POST `/profiles` | toast "Profile created" |
| Edit profile | "Edit" → "Save changes" | PUT `/profiles/{uuid}` | toast "Profile updated" |
| Set default | "Set as default" (menu "Open menu") | PUT `/profiles/{uuid}/set-default` | |
| Delete profile | "Delete" → confirm "Delete" ("Deleting…") / "Cancel" | DELETE `/profiles/{uuid}` | |
| Upload avatar | "Choose image" / "Change image" ("Preparing…") | POST `/profiles/{uuid}/picture` (multipart) | client-side compression |
| Remove avatar | "Remove" | DELETE `/profiles/{uuid}/picture` | |
| Email change, step 1 | "Send verification code" ("Sending…") | POST `/account/email/change` | PSU. 403 `step_up_required` opens the dialog; "That email address is already in use." |
| Email change, step 2 | "Confirm email" ("Confirming…") / "Use a different email address" | POST `/account/email/verify` | PSU |
| Change username | "Save" ("Saving…") / "Cancel" / "Back to security" | PUT `/account/username` | PSU |
| Change password | submit ("Changing…") | PUT `/account/password` | PSU. May return `reauthentication_required`, which forces sign-in again (ChangePasswordPage.tsx:50). Throttling shows a form-level message |
| Send reset link from account | "Send password reset link" | POST `/forgot-password` | |
| Phone: send code | "Send code" ("Sending…") / "Resend" | POST `/account/phone/send-verification` | PSU |
| Phone: verify | "Verify" ("Verifying…") | POST `/account/phone/verify` | PSU |
| List linked identities | none | GET `/account/identities`, GET `/oauth/connections?client_id` | Built-in account shown as "Your sign-in account" |
| Connect provider | "Add account" → "Connect {name}" ("Redirecting…") | POST `/account/identities/link/start`, then on return POST `/account/identities/link/callback {state, code}` | toast "Account connected" |
| Disconnect provider | "Disconnect {name}" | DELETE `/account/identities/{uuid}` | Shows a warning when it is the only account |
| List trusted devices | none | GET `/me/devices` | "This device", "Last used", "Trusted", "Expires" |
| Revoke trusted device | "Revoke" → "Confirm revoke" / "Cancel" | DELETE `/me/devices/{uuid}` | toast "Device trust revoked" |
| Save preferences | "Save preferences" ("Saving…") / "Cancel" | GET and POST `/user-settings` | |
| Request data export | "Request export" ("Requesting…"), then "Download your export" | GET `/account/export` | Async: "Your export is being prepared…" |
| Withdraw consent | "Withdraw" | GET `/account/consents`, POST `/account/consents/withdraw {consent_type}` | consent_type in terms_of_service, privacy_policy, data_processing |
| Sign out (sidebar) | "Sign out" | POST `/logout` | CSRF when cookie-authenticated |

---

<a id="c29"></a>

## 29. Identity › Consent and grants

#### Routes
| Path | Page file | Purpose |
|---|---|---|
| `/oauth/consent/:challengeId` | pages/oauth/consent/OAuthConsentPage.tsx | Third-party consent screen (client logo, links, requested access) |
| `/oauth/grants` | pages/oauth/grants/OAuthGrantsPage.tsx | Self-service list of connected apps and revoke |
| `/device`, `/oauth/device` | pages/oauth/device/OAuthDevicePage.tsx | RFC 8628 user-code entry and approve/deny |
| `/ciba`, `/oauth/ciba` | pages/oauth/ciba/OAuthCIBAPage.tsx | CIBA approve/deny (`auth_req_id`) |

#### Forms
| Form / field | Control | Req | Client-side validation (file:line) | Server rule |
|---|---|---|---|---|
| Consent decision | Allow / Deny buttons | n/a | none | `{challenge_id, approved}`; single-use challenge |
| Device: User code | FormCodeField | Y | trimmed (OAuthDevicePage.tsx:59-63) | lookup returns invalid or expired: "This code is not valid or has expired…" |

#### Flows / Actions
| Step / action | UI control (EN) | API | Notes |
|---|---|---|---|
| Load consent challenge | "Not you?", "Website", "Privacy policy", "Terms of service", "This will allow {client} to:" | GET `/oauth/consent/{challenge_id}` | HLS |
| Not you | "Not you?" | POST `/logout` | goes back to login |
| Approve | "Allow" ("Approving…") | POST `/oauth/consent {challenge_id, approved:true}` | Redirects to the RP; "Return to {host}" |
| Deny | "Deny" ("Denying…") | POST `/oauth/consent {approved:false}` | RP receives `access_denied` |
| List grants | none ("No connected applications.") | GET `/oauth/consent/grants` | HLS |
| Revoke grant | "Revoke access for {client}" | DELETE `/oauth/consent/grants/{uuid}` | toast "Access revoked" |
| Device lookup | "Continue" | GET `/oauth/device/lookup?user_code=` | HLS; prefilled from `?user_code` |
| Device approve | "Approve" ("Approving…") | POST `/oauth/device` (form `user_code`) | "{client} will be able to:" |
| Device deny | "Deny" | POST `/oauth/device/deny` | |
| Device change code | "Use a different code" | none | |
| CIBA lookup | none | GET `/oauth/ciba/lookup?auth_req_id=` | "Authentication request is missing." / "This request is no longer pending." |
| CIBA approve / deny | "Approve" / "Deny" | POST `/oauth/ciba/approve`, POST `/oauth/ciba/deny` | HLS |

---

<a id="c30"></a>

## 30. Identity › Logout

#### Routes
| Path | Page file | Purpose |
|---|---|---|
| `/oauth/end_session`, `/oauth/end-session`, `/end-session` | pages/oauth/end-session/OAuthEndSessionPage.tsx | RP-initiated logout confirmation. Auto-confirms when signed out or when `id_token_hint` is present, then navigates the browser to backend `/api/v1/oauth/end_session` |
| `/logout` | pages/logout/LogoutPage.tsx | Post-logout landing ("oauth-end-session" copy), or a refused view when `?error=` is set |

#### Forms
| Form / field | Control | Req | Client-side validation | Server rule |
|---|---|---|---|---|
| End-session confirm | Sign out / Stay buttons | n/a | none | `id_token_hint`, `client_id`, `post_logout_redirect_uri`, `state` (internal/oauth/handler_session.go:35-38) |

#### Flows / Actions
| Step / action | UI control (EN) | API | Notes |
|---|---|---|---|
| Confirm RP logout | "Sign out" | browser navigation to GET `/api/v1/oauth/end_session?<query>` | Shows the client name via GET `/client?client_id=` |
| Stay signed in | "Stay signed in" | none | goes to `/` |
| Logged-out landing | "Sign in again" / "Continue" | none | refused variant: login.logout.refusedTitle |
| App sign out | "Sign out" (account sidebar) | POST `/logout` | |

---

<a id="c31"></a>

## 31. Identity › Account deletion

#### Routes
| Path | Page file | Purpose |
|---|---|---|
| `/account/delete` | pages/account/delete/DeleteAccountPage.tsx | Two-click delete with a grace period (`account_deletion_grace_days`, default 14) |
| `/account/deletion/scheduled` | pages/account-deletion/DeletionScheduledPage.tsx | Confirmation (`?on=`, `?erased=1`) |
| `/account/deletion/cancel` | pages/account-deletion/CancelDeletionPage.tsx | Cancel via the emailed `?token=` |

#### Forms
| Form / field | Control | Req | Client-side validation (file:line) | Server rule |
|---|---|---|---|---|
| Delete: Current password | password | N (empty is allowed for passwordless accounts) | none; the first submit only switches to confirming (DeleteAccountPage.tsx:121-127,140) | 0-1024 (internal/user/validation_account.go:50); 401 means wrong password |
| Cancel deletion: token | URL param | Y | missing token shows "Back to sign in" (CancelDeletionPage.tsx:21) | 1-256 (validation_account.go:56) |

#### Flows / Actions
| Step / action | UI control (EN) | API | Notes |
|---|---|---|---|
| Entry | "Delete my account" on `/account/data` | none | |
| Arm | "Delete my account" → text "Are you sure? Your account will be disabled now and erased {days}…" | none | |
| Confirm | "Yes, delete my account" ("Deleting…") / "Cancel" / "Back to data & privacy" | DELETE `/account {current_password}` | RRA. `reauthentication_required` shows "Sign in again"; a stale acr=2 session gets step-up. On success: logout, then `/account/deletion/scheduled` |
| Scheduled page | "Back to sign in" | none | |
| Cancel deletion | "Cancel the deletion" ("Cancelling…"), then "Sign in" | POST `/account/deletion/cancel {token}` | Unauthenticated; 10/min/IP |

---

<a id="c32"></a>

## 32. Public OAuth/OIDC endpoints

Discovery (`internal/oauth/handler_discovery.go:57-115`):
- `response_types` code; `response_modes` query.
- PKCE `S256` only.
- Token auth methods: `client_secret_basic`, `client_secret_post`, `none`, `private_key_jwt`, `client_secret_jwt`. Introspection auth is the same list without `none`.
- ID token algorithms RS256 and PS256.
- acr_values 1 and 2; prompt values none, login, consent, select_account.
- DPoP algorithms RS/ES 256/384/512.
- `request` and `request_uri` (RP-hosted) are **not supported**; only PAR URNs work.
- Back-channel and front-channel logout supported, with sid.
- The `authorization_endpoint` and `end_session_endpoint` are the hosted-login URLs (`/oauth/authorize`, `/oauth/end_session`).
- Dynamic Client Registration (`/oauth/register`) and signing-key management are **internal-plane only**.

| # | Method | Path | Auth | Notable params | Spec |
|---|---|---|---|---|---|
| 1 | GET | `/.well-known/openid-configuration` | none (100/min/IP) | none | OIDC Discovery 1.0 |
| 2 | GET | `/.well-known/oauth-authorization-server` | none | none | RFC 8414 |
| 3 | GET | `/.well-known/jwks.json` | none | none | RFC 7517 |
| 4 | GET | `/api/v1/oauth/authorize` | optional user cookie (OptionalUserContext); IP, maintenance and tenant gates | response_type=code, client_id, redirect_uri, scope, state, nonce, code_challenge(+S256), prompt, max_age, acr_values, login_hint, ui_locales, idp_hint, screen_hint, audience/resource, request_uri (PAR URN) | RFC 6749 §4.1, OIDC Core §3.1.2, RFC 7636, RFC 8707 |
| 5 | POST | `/api/v1/oauth/par` | client auth | same as authorize (handler_par.go:27-43) | RFC 9126 |
| 6 | POST | `/api/v1/oauth/token` | client auth: basic, post, none, private_key_jwt, client_secret_jwt; optional `DPoP` header; per-client limit | `grant_type` read from the body only (routes.go:148) | RFC 6749 §3.2, RFC 9449 (DPoP, nonce gate §8), RFC 7523 |
| 6a | | grant `authorization_code` | as above | code, redirect_uri (required), code_verifier, client_id; `X-Token-Delivery: cookie` for first-party clients | RFC 6749 §4.1.3, RFC 7636 |
| 6b | | grant `refresh_token` | as above | refresh_token, scope (rotation, absolute lifetime) | RFC 6749 §6 |
| 6c | | grant `client_credentials` | confidential client | scope, audience/resource | RFC 6749 §4.4 |
| 6d | | grant `urn:ietf:params:oauth:grant-type:device_code` | client | device_code, client_id | RFC 8628 §3.4 |
| 6e | | grant `urn:ietf:params:oauth:grant-type:token-exchange` | client, or workload identity (`subject_issuer`) | subject_token, subject_token_type, actor_token(+type), requested_token_type, audience/resource, scope | RFC 8693 |
| 6f | | grant `urn:openid:params:grant-type:ciba` | client | auth_req_id | CIBA Core §10.1 |
| 7 | GET | `/api/v1/oauth/userinfo` | Bearer access token (JWT; `WWW-Authenticate` challenge) | none | OIDC Core §5.3, RFC 6750 |
| 8 | POST | `/api/v1/oauth/userinfo` | Bearer | none | OIDC Core §5.3.1 |
| 9 | POST | `/api/v1/oauth/introspect` | confidential client auth only (no `none`); per-client limit | token, token_type_hint | RFC 7662 |
| 10 | POST | `/api/v1/oauth/revoke` | client auth | token, token_type_hint | RFC 7009 |
| 11 | GET | `/api/v1/oauth/end_session` | none (keyed on id_token_hint) | id_token_hint, client_id, post_logout_redirect_uri, state | OIDC RP-Initiated Logout 1.0 (front-channel frames to RPs) |
| 12 | POST | `/api/v1/oauth/end_session` | none | same, form-encoded | OIDC RP-Initiated Logout 1.0 |
| 13 | POST | `/api/v1/oauth/logout/backchannel` | logout_token JWT | logout_token | OIDC Back-Channel Logout 1.0 §2.5 |
| 14 | POST | `/api/v1/oauth/device_authorization` | client auth | client_id, scope, audience, resource | RFC 8628 §3.1 |
| 15 | POST | `/api/v1/oauth/ciba` | client auth | scope, login_hint, binding_message, audience, resource | CIBA Core §7.1 (poll mode only) |
| 16 | GET | `/api/v1/oauth/connections` | none | client_id | hosted-login helper |
| 17 | GET | `/api/v1/oauth/callback/{idp_identifier}` | none (broker state) | code, state | upstream OAuth/OIDC broker leg |
| 18 | POST | `/api/v1/oauth/authorize/continue` | JWT + HLS | request_id | helper |
| 19 | POST | `/api/v1/oauth/broker/resume` | JWT + HLS | broker session | helper |
| 20 | GET | `/api/v1/oauth/consent/{challenge_id}` | JWT + HLS | none | helper (consent UI) |
| 21 | POST | `/api/v1/oauth/consent` | JWT + HLS | challenge_id, approved | helper |
| 22 | GET | `/api/v1/oauth/consent/grants` | JWT + HLS | none | helper (grant management) |
| 23 | DELETE | `/api/v1/oauth/consent/grants/{grant_uuid}` | JWT + HLS | none | helper |
| 24 | GET | `/api/v1/oauth/device/lookup` | JWT + HLS | user_code | RFC 8628 §3.3 UI |
| 25 | POST | `/api/v1/oauth/device` | JWT + HLS | user_code | RFC 8628 §3.3 (approve) |
| 26 | POST | `/api/v1/oauth/device/deny` | JWT + HLS | user_code | RFC 8628 §3.3 (deny) |
| 27 | GET | `/api/v1/oauth/ciba/lookup` | JWT + HLS | auth_req_id | CIBA user approval |
| 28 | POST | `/api/v1/oauth/ciba/approve` | JWT + HLS | auth_req_id | CIBA |
| 29 | POST | `/api/v1/oauth/ciba/deny` | JWT + HLS | auth_req_id | CIBA |
| 30 | GET | `/api/v1/federation/hrd` | none | email/domain | home-realm discovery |
| 31 | POST | `/api/v1/federation/token` | upstream credential (Optional middleware) | external token | external-token exchange (mints a user JWT) |
| 32 | GET | `/api/v1/federation/saml/initiate` | none | provider | SAML 2.0 SP-initiated SSO |
| 33 | POST | `/api/v1/federation/saml/acs/{provider_identifier}` | IdP-signed assertion | SAMLResponse, RelayState | SAML 2.0 ACS |
| 34 | POST | `/api/v1/federation/saml/exchange` | one-time code | code | SAML code → token |
| 35 | GET | `/api/v1/federation/saml/metadata/{provider_identifier}` | none | none | SAML Metadata |
| 36 | GET | `/api/v1/federation/saml/slo/{provider_identifier}` | IdP | SAMLRequest/Response | SAML SLO (redirect binding) |
| 37 | POST | `/api/v1/federation/saml/slo/{provider_identifier}` | IdP | same | SAML SLO (POST binding) |
| 38 | GET | `/api/v1/federation/saml/logout` | none | none | SP-initiated SAML logout |
| 39 | POST | `/api/v1/federation/saml/logout` | none | none | SP-initiated SAML logout |
| 40 | POST | `/api/v1/federation/oidc/backchannel-logout/{provider_identifier}` | upstream logout_token | logout_token | OIDC Back-Channel Logout 1.0 (inbound from an upstream IdP) |

Also public and outside the count:
- `/health`, `/healthz`, `/livez`, `/ready` and `/readyz`, unthrottled.
- The bootstrap lookups GET `/client`, `/client/console`, `/tenant/` and `/tenant/{name}`.
- GET `/public/branding/{id}/logo`.

#### QA notes found while building this inventory
1. **Pages nothing links to:** `/account-locked`, `/too-many-requests` and `/no-access` have no in-app navigation (no backend or client code found). Lockout and 429 show inline on `/login`. Test them by direct URL, or treat them as dead routes.
2. **Backend endpoints the identity UI never calls:**
   - GET `/mfa/backup-codes/count`
   - GET `/mfa/webauthn/{id}/download`
   - POST `/mfa/webauthn/auth/finish`
   - POST `/account/identities/link`
   - POST `/account/consent`
   - DELETE `/user-settings`
   - GET, PUT and DELETE `/profile`
   - the federation endpoints

   These need API-level tests.
3. **Register password minimum:** the DTO allows 8-128 (validation_register.go:58), but the client and tenant policy default is 12. Test that the server applies the tenant policy, not just the DTO minimum.
4. **Profile field limits:** client name maximum 100 matches the server. Registration profile first and last name are required on the client (RegisterProfileForm.tsx:18-19), but the server makes last_name optional.
5. **Code-length mismatches:** SMS and email-OTP enrolment codes are fixed at 6 on the client, while the server accepts 4-10. The verify-email code is 6 on the client and 4-12 on the server.

<a id="leads"></a>

## Leads for the area lanes (unverified)

These came out of reading the code while building the inventory. None has been run: each area lane turns the ones in its area into cases, and files a ticket only when a case reproduces it. The console Users leads were run in the reference area; see [the 2026-12-06 report](reports/2026-12-06/summary.md).

### Console, setup to registration flows

1. **Setup admin username** (high): console sends `username = email` (`hooks/useSetup.ts:108-113`); server `CreateAdminRequestDTO` username regex `^[a-zA-Z0-9_\-\.]+$` forbids `@` (`internal/setup/validation_setup.go:136-141`). First-run admin creation likely fails. Verify end-to-end.
2. Setup tenant name: client min 2 / max 100 / `^[a-z0-9-]+$`, no reserved check vs server 3–63 DNS slug + reserved (`setupSchema.ts:22-30` vs `validation_setup.go:76-86`). Admin email max 255 vs 100; password max 128 vs 100.
3. Client auth method: `tls_client_auth` / `self_signed_tls_client_auth` offered in select (`clientTypeConfig.ts:70-71`) but refused by server (`client_matrix.go:49-51`).
4. Permission name: client allows unlimited `:` segments; server max 3 (`permissionSchema.ts:36` vs `validation_permission.go:19`). Description required client-side, optional server-side.
5. Policy actions: server rejects whitespace in actions (`policyActionPattern ^[^\s]+$`); client only checks non-empty.
6. Registration flow roles: no client max; server ≤50.
7. Listing filters: Tenants status filter lacks `pending`; IdP Type filter lacks `saml`.
8. Workload identity client picker loads only the first 100 clients.
9. API "Add permissions in the access token" switch only on edit; create cannot set it.
10. Role ↔ policy attach/detach is guarded by `role:permission:create/delete`, not a policy-specific permission (`iam/routes.go:188-192`).

### Console, dashboard to monitoring

1. **Profile "Set As Default" → no admin route.** PUT `/users/{u}/profiles/{p}/set-default` is not registered (`internal/user/routes.go`, comment only); expect 404/405.
2. **Assign roles "Select All"** can send more than 10 `role_ids`; the server enforces Length(1,10) → 400.
3. **Auth-event export URL** is missing the `/api/v1` base (opens the SPA).
4. **Audit-log search** uses exact-match AND on resource_type + action, so it is effectively broken. **Auth-event search** ANDs the event_type and IP prefixes, also broken.
5. **Dashboard "View Documentation"** button has no handler.
6. **Email/SMS template save** shows a duplicate success toast (form + hook).
7. Client/server rule gaps:
   - invite email max 100 (server);
   - webhook URL must be https and pass the SSRF check (server);
   - MFA recovery_codes 0 or 8–16, grace periods ≤90, trusted device ≤365;
   - rate limit ≤100000 / window ≤3600, audit retention ≤3650;
   - session SameSite=None needs Secure;
   - lockout max ≥ duration;
   - risk step-up ≤ block;
   - registration auto-confirm vs. email verification;
   - email template subject ≤255;
   - user email is required on the client but optional on the server.
8. User header "Activate User" always uses the inactive-user body text. Verify-email / verify-phone are shown even when already verified or when there is no phone.
9. The security configure pages are gated on `:read`, not `:update`. The user row actions (status, delete) are not permission-gated in the UI.
10. Clearing a phone on user edit sends no `phone` field, so it may not clear.
