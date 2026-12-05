# Console ↔ backend parity matrix

Frontend audit 2026-12-03. Scope: `maintainerd-auth/web/console` against the backend changes in `git log 17aecdbc..HEAD` (334 commits) and the fixed tickets' `## Fix` sections. Paths are relative to `maintainerd-auth/web/console/src/` unless they start with `internal/`, which means the Go backend.

Legend: ✅ handled · ⚠️ partial · ❌ missing. "Needed" names the ticket that covers the gap.

Method: reading and grep only. Nothing was built or run (no `node_modules`, no npm). A ✅ means the field or flow is wired in source, not that it was clicked through.

## 1. Step-up and session

| # | Backend change | Commit / ticket | Console | Evidence | Needed |
|---|---|---|---|---|---|
| 1 | Every management write needs step-up (acr=2, fresh `auth_time`) unless listed as exempt | `05e6f955`, `4d7083fc`, ARC-001 | ⚠️ | The interceptor catches 403 `step_up_required` and retries **only the failed request** with the elevated Bearer (`services/api/client.ts:225-236`). The elevated credential is then discarded, so the next write gets 403 again and prompts again. | UIX-002 |
| 2 | Step-up freshness from `auth_time`, per-tenant TTL (default 300 s) | `528a1dca`, AUN-021, `internal/platform/middleware/jwt_middleware.go:226,248-265` | ⚠️ | `StepUpVerifyResult.expires_in` is typed and never read (`services/api/mfa.ts:80-83`). The stale-step-up 403 uses the same code and simply re-prompts. | UIX-002 |
| 3 | Multi-request saves under step-up | consequence of #1 | ❌ | Client save is 1 PUT/POST plus one request per URI, sequential (`pages/clients/form/ClientAddOrUpdateForm.tsx:575,598,607-650`): one prompt per request. Cancelling a later prompt after a create loses the one-time client secret (`:602` vs `:657`, catch at `:661`). | UIX-003 |
| 4 | Admin without a second factor cannot pass step-up | `05e6f955` | ⚠️ | The dialog says "Set up MFA first" with no way to get there (`components/stepup/StepUpDialog.tsx:128-131`). `openIdentityAccount` already exists (`lib/identityAccountUrl.ts:40`). | UIX-002 |
| 5 | Webhook create, URL edit and subscription changes are step-up gated | `943bfb96`, IAM-027 | ✅ | Single write per save (`pages/webhooks/form/WebhookAddOrUpdateForm.tsx:126,144`); covered by the interceptor. | — |
| 6 | WIF writes step-up gated | `28ddab8e`, IAM-020 | ✅ | Single write (`pages/workload-identity/form/WorkloadIdentityAddOrUpdateForm.tsx:176,179`). | — |
| 7 | Tenant member writes and tenant-setting writes step-up gated | `7c506280`, MTN-012, TEN-008 | ✅ | Interceptor; single write per action. | — |
| 8 | CSRF on cookie-borne `/refresh-token` and `/logout` | `9dfd2702`, AUN-012, `internal/authn/routes.go:13-24,126` | ❌ | Console logout POSTs public `/logout` with cookies and **no `X-CSRF-Token`** (`services/api/auth/index.ts:103-105`); no code in the console reads `__Host-csrf`. The 403 is swallowed, the session cookies stay, and `/login` bounces the user back to `/dashboard` (`utils/postAuthRoute.ts:119-121`). | UIX-001 |
| 9 | Cookie-mode token responses omit the tokens from the body | `04ec34c1`, `7d0a4759`, `internal/oauth/cookie_delivery.go:79` | ⚠️ | `setSessionIdTokenHint(response.data.id_token)` (`services/api/oauth/index.ts:158`) now always stores `undefined`, so no `id_token_hint` is ever available for logout. | UIX-001 |
| 10 | RP-initiated logout: hint-less logout asks for confirmation; `end_session` takes the client from the hint | `443dcf94`, `c2b2da50`, OAU-007 | ❌ | The menu calls `logout()` (`components/navigation/AppTopNav.tsx:149`), which never ends the SSO session. `logoutViaIdentity()` (`services/api/auth/index.ts:55-79`) is unused and builds the URL from the env fallback `API_CONFIG.IDENTITY_BASE_URL`, not the tenant's `identityUrl`. | UIX-001 |
| 11 | Front-channel logout (OIDC Front-Channel Logout 1.0) | `ffd81b79`, OAU-021 | ✅ | `frontchannel_logout_uri` field on the client form (`pages/clients/form/ClientAddOrUpdateForm.tsx:195,294,564,591,1197-1199`). | — |
| 12 | Back-channel logout retries, `backchannel_logout_session_required` | `ffd81b79`, `147931ad` | ✅ | Form fields and the schema rule (`lib/validations/clientSchema.ts:278-279`). | — |

## 2. Clients, APIs, providers

| # | Backend change | Commit / ticket | Console | Evidence | Needed |
|---|---|---|---|---|---|
| 13 | `origin_uri` / `login_uri` no longer writable; `cors_origin_uri` is the one origin field | TEN-022, `dc90c1c0` | ✅ | Legacy rows shown read-only with a hint (`pages/clients/details/components/ClientUris.tsx:13-28`); saving converts `origin_uri` (`ClientAddOrUpdateForm.tsx:326-328,645-649`). Cosmetic leftover: `login_uri` still listed as a config key (`pages/clients/clientConfig.ts:27,73`). | UIX-015 (cleanup) |
| 14 | A registered redirect URI is enough for the SPA's browser origin | TEN-012, `dc90c1c0` | ✅ | Help text `ClientUris.tsx:28`. | — |
| 15 | Client domain optional | TEN-014, `00853a27` | ✅ | `lib/validations/clientSchema.ts` (domain not required). | — |
| 16 | Per-client ID-token signing algorithm | TOK-011, `1f756318` | ✅ | `ClientAddOrUpdateForm.tsx:523-525`, `pages/clients/clientConfig.ts:24`. | — |
| 17 | Per-API "permissions in the access token" switch | OAU-027, `1fe095e7` | ✅ | `pages/apis/form/ApiAddOrUpdateForm.tsx:138,163`. | — |
| 18 | API identifier may be an `https://` URI or URN; generated ones are URNs; unique across tenants | `f65be704`, `24cea729`, ECO-017 | ❌ | The create request type has `identifier?` (`services/api/api/types.ts:44`) but the form has no identifier field (`lib/validations/apiSchema.ts`, `ApiAddOrUpdateForm.tsx`), so every API gets a generated URN. Shown read-only on details. | UIX-010 |
| 19 | `allow_token_exchange`: provider flag and per-client connection flag | IDP-015, `8b4cd955` | ✅ | `pages/identity-providers/form/IdentityProviderAddOrUpdateForm.tsx:168,243,512`; `pages/clients/details/components/ClientIdentityProviders.tsx:187-188`. | — |
| 20 | `allowed_tenant_ids` optional on a provider | `66083063` | ✅ | `components/provider-config/providerConfigSchemas.ts:441`. | — |
| 21 | SAML SP key pair; signed AuthnRequests via `sign_authn_requests` | IDP-018, `064ed2f6` | ❌ | No toggle (`grep sign_authn_requests` → 0). Fix note says "set it through the API". SP metadata card exists (`pages/identity-providers/details/components/SamlServiceProviderCard.tsx`). | UIX-010 |
| 22 | SAML sign-in through `/authorize` (broker) | IDP-017, `9102e0d6` | ✅ | No console surface needed; providers already connect to clients. | — |
| 23 | Wildcard refused in a client's `allowed_scopes` | `293c4dff` | ⚠️ | No client-side rule (`lib/validations/clientSchema.ts:245` checks presence only); the server's 400 is the only feedback. | UIX-010 |
| 24 | DCR clients are normal clients (domain, consent, built-in provider) | TEN-013, `fbfca6bd`, `523eca36` | ⚠️ | Listed like any client; nothing marks them as dynamically registered and RFC 7592 read is not surfaced. The backend response has no marker either (`internal/client/types.go`). | UIX-021 |
| 25 | System client keeps the built-in provider; system client URIs locked | `d8448552`, TEN-006 | ✅ | `is_system` checks across client pages (89 files reference `is_system`). | — |
| 26 | WIF may only mint for an API linked to its client | `2f6deb00` | ⚠️ | Form picks a client only (`lib/validations/workloadIdentitySchema.ts:178`); the API-link rule surfaces as a server error. | UIX-010 |

## 3. IAM

| # | Backend change | Commit / ticket | Console | Evidence | Needed |
|---|---|---|---|---|---|
| 27 | Role policies: `POST/DELETE /roles/{role}/policies/{policy}`; users are policy principals through roles | `3fd1cbd9`, IAM-008, `internal/iam/routes.go:181-184` | ❌ | No role↔policy UI (`grep policies` in `pages/roles`, `services/api/roles`, `hooks/useRoles.ts` → 0). Backend gap too: no GET to list a role's attached policies. | UIX-007 |
| 28 | Policy statements take an optional `sid`; decisions report matched statements | `3fd1cbd9`, `internal/iam/validation_policy.go:28-61` | ⚠️ | Statement schema has `effect/action/resource` only (`lib/validations/policySchema.ts:11-26`); `sid` cannot be seen or edited. | UIX-010 |
| 29 | Strict policy parsing; universal spellings | `d3e8fdbe` | ✅ | Console touched in the same commit (`PolicyAddOrUpdateForm.tsx`). | — |
| 30 | RFC 8693 delegation; `act` replaces `on_behalf_of` | `a0d944d1`, IAM-019 | ✅ | Token-exchange grant offered (`lib/validations/clientSchema.ts:65`); nothing else is configured in the console. | — |
| 31 | Permission names scoped to their service | `c8f3b169` | ✅ | Console touched in the same commit. | — |

## 4. Tenancy

| # | Backend change | Commit / ticket | Console | Evidence | Needed |
|---|---|---|---|---|---|
| 32 | Owner vs member: only the owner renames, changes status, re-roles, transfers | `7c506280`, TEN-003 | ⚠️ | Transfer offered on the owner row to any viewer (`pages/settings/components/MembersSettings.tsx:160-171`); the console never knows the viewer's own member role. No "update role" action is ever passed (`MemberItem.tsx:17,43`). Role picker still offers `admin` (`AddMemberDialog.tsx:32,129`), which the backend accepts but treats like `member` for owner-only rules. | UIX-008 |
| 33 | Ownership transfer: current owner only, to an active member | `7c506280`, MTN-007/009 | ⚠️ | `TransferOwnershipDialog.tsx:33-62` works; no client-side owner check; the candidate list does not filter inactive members. | UIX-008 |
| 34 | Suspended or inactive tenant admits no sign-in, its console included; post-auth 403 `tenant_unavailable` | MTN-003, `d14d62ac` | ❌ | `validateAuthentication` maps every 401/403 to "anonymous" (`services/api/auth/index.ts:173-178`), so a suspended tenant's admin is sent through silent SSO, then identity, then back, with no "tenant suspended" screen. No code branches on `tenant_unavailable`. | UIX-005 |
| 35 | Root tenant identity and status immutable (schema + Go guard) | `6c830bfd`, `33f17baa`, MTN-011 | ⚠️ | Name disabled for `is_system` (`pages/tenants/form/TenantAddOrUpdateForm.tsx:273`). Status and delete row actions still offered on the root tenant (`pages/tenants/components/TenantActions.tsx:107-160`, no `is_system` check). | UIX-008 |
| 36 | Root display name edit refused while `name` is re-sent | MTN-022 (⬜ backend) | ⚠️ | Form always sends `name` and `status` (`TenantAddOrUpdateForm.tsx:136-141`). Omitting unchanged `name` lets root IT edit the display name before MTN-022 lands. | UIX-008 |
| 37 | Tenant update writes only name/display name/description; status via `SetStatus` | `9b45c891`, `c88259f4` | ✅ | Status disabled on edit (`TenantAddOrUpdateForm.tsx:311`); status changes go through `useUpdateTenantStatus`. | — |
| 38 | Root-IT cross-tenant authorizer (tenant CRUD, members, status) | MTN-004 (🟨) | ⚠️ | Tenant pages work, but they are shown in every tenant's console (`components/sidebar/constants.tsx:117-123`, `data/features.json:189-193`), and the top-nav `TenantSwitcher` lists all tenants and "switches" by logging out (`components/navigation/TenantSwitcher.tsx:43,69`). Owner decision UIX-099: remove the switcher; reach tenants only through Tenants → details. | UIX-099, UIX-009 |
| 39 | Tenant console and login URLs per tenant | ECO-002, UIX-099 | ❌ | Tenant details has no URLs (`pages/tenants/details/components/` = `TenantHeader`, `TenantMembers`); `tenantConsoleUrl` is used only by the switcher (`utils/tenant.ts:43`). | UIX-099 |
| 40 | Controlled mode: lifecycle belongs to the control plane | `cf2a0bd5`, TEN-017 | ✅ | `useControlledMode` hides status and delete (`TenantActions.tsx:96,122,161`). | — |
| 41 | Rename moves system clients to the new slug's hosts | `a943558c`, TEN-005 | ⚠️ | After renaming the tenant you are signed in to, the console stays on the old host; nothing tells the operator the console URL changed. | UIX-008 |
| 42 | Tenant settings GET→PUT round trip refused | MTN-021 (⬜ backend) | ⚠️ | Console settings pages PUT what they GET; they will fail until MTN-021 lands. Track only. | — (backend) |
| 43 | Public tenant endpoints no longer disclose status; branding lookup by internal id dropped | TEN-025, MTN-016, `7af7259c` | ✅ | Bootstrap uses `GET /tenant?domain=` (`services/api/tenants/index.ts:32-41`); nothing reads `currentTenant.status`. | — |
| 44 | Adding a member adopts only a verified, active same-email row; removing a member deactivates their account | `1802caf4`, `90d9a91d` | ⚠️ | Generic toast on 409/400; the remove dialog does not say the account is deactivated and its sessions end. | UIX-008 |

## 5. Errors and limits

| # | Backend change | Commit / ticket | Console | Evidence | Needed |
|---|---|---|---|---|---|
| 45 | Cross-tenant lookups answer 404, like a missing record | MTN-020, `d3539dd2` | ⚠️ | Every detail page shows "not found" for **any** error, 403 and 5xx included (`components/details/DetailLayout.tsx:47-55`, e.g. `pages/clients/details/ClientDetailsPage.tsx:45`). | UIX-004 |
| 46 | RFC 6749 error shape on protocol endpoints; errors reach the client's `redirect_uri` | OAU-015, OAU-013, `04a91c7f`, `c81be1ae` | ❌ | `/auth/callback?error=…&error_description=…` is treated as "no code" and lands on `/no-access` with no message (`pages/auth/OAuthCallbackPage.tsx:27-33,57-61`). The token exchange uses raw axios and logs only (`services/api/oauth/index.ts:150`, `OAuthCallbackPage.tsx:51-53`). | UIX-005 |
| 47 | New machine codes: `tenant_unavailable`, `maintenance_mode`, `reauthentication_required`, `tenant_managed_by_controller`, `insufficient_scope`, `invalid_token` | MTN-003, TEN-017, IDP-020 | ❌ | Only `step_up_required` is branched on (`services/api/client.ts:226`). | UIX-004 |
| 48 | 1 MiB body cap; 10 MiB on the upload route | `d21bba8b`, PLT-022 | ⚠️ | 413 falls to "Something went wrong" (`services/api/client.ts:38-57`). Uploads are capped client-side (256 KB logo, `pages/branding/templates/form/BrandingForm.tsx:443`). | UIX-004 |
| 49 | Platform per-tenant management API ceiling `MANAGEMENT_TENANT_RATE_LIMIT_PER_MINUTE` (600) and per-route keys | `fdfef4ad`, MTN-019 | ✅ | 429 + `Retry-After` handled (`services/api/client.ts:248-258`); no retry on 4xx (`lib/queryClient.ts:11,35-38`). | — |
| 50 | SMS `log` provider development-only; messagebird dropped | `99a5b2ac`, PLT-006 | ⚠️ | "Log (testing)" offered in every environment (`pages/messaging/sms/SMSConfigPage.tsx:40`); the label map still names MessageBird (`pages/messaging/sms/SMSDeliveryPage.tsx:18`). | UIX-010 |
| 51 | IP rules accept IPv6 and CIDR | `21ef3ca9`, TEN-021 | ❌ | IPv4-only regex blocks IPv6 before it reaches the server (`pages/security/ip-restrictions/components/IpRuleDialog.tsx:25-31`). | UIX-010 |
| 52 | Deployment-wide and per-tenant SMS ceilings | `464a6072`, `fd7c0066` | ✅ | Env only; no console setting in the backend. | — |

## 6. Keys, users, notices

| # | Backend change | Commit / ticket | Console | Evidence | Needed |
|---|---|---|---|---|---|
| 53 | Signing-key lifecycle: list, rotate, retire, compromise (root tenant only, step-up) | TOK-003/004/021, PLT-017, `internal/oauth/routes.go:289-301` | ❌ | No page, hook or service (`grep -ri signing-key` → 0). Operators must curl the API during an incident. | UIX-006 |
| 54 | Security-change notices; template `user:security:notice` | IDP-005/022, `c9aeebf9` | ✅ | Email templates are listed generically, so the new template appears. No variable hints (`{{.Change}}`) exist for any template. | — |
| 55 | Verified phone unique per tenant (409) | `c9aeebf9` | ✅ | Generic 409 message. | — |
| 56 | Admin unlink of the last sign-in method refused | `b62e6768`, IDP-035 | ✅ | Server message shown by toast. | — |
| 57 | Erasure reaches soft-deleted accounts | `1a0d74f5`, `3134aac0` | ⚠️ | Erasure only from a live user's header (`pages/users/details/components/UserHeader.tsx:74,325`); a deleted user cannot be found in the console. Backend listing has no deleted filter either. | UIX-021 |
| 58 | Erasure pseudonymises the audit trail (`[erased]`) | `8a54aeae` | ✅ | Rendered as text. | — |
| 59 | User listing pages by offset with totals | `7734d5f4` | ✅ | `total_pages` read across hooks (35 files). | — |
| 60 | Root closed to self-registration by default; CreateProfile setup step removed | `2f819f06`, `49fb6db1` | ✅ | `hooks/useSetup.ts:92-101`. | — |
| 61 | Silent auth error now reaches the iframe as an OAuth error | OAU-013, ECO-021 | ✅ | `services/api/oauth/index.ts:94-97` treats `message.error` as "not signed in". | — |

## Summary

| Status | Rows |
|---|---|
| ✅ handled | 29 |
| ⚠️ partial | 20 |
| ❌ missing | 12 |

The ❌ rows that matter most: logout (#8, #10), suspended-tenant and OAuth error screens (#34, #46, #47), signing keys (#53), role policies (#27), IPv6 rules (#51), API identifier (#18). The ⚠️ that hurts every day is step-up reuse (#1–#3).
