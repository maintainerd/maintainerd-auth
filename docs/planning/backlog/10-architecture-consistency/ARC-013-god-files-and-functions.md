# ARC-013: God files and god functions — 12 files over 1,000 lines, 91 functions over 100 lines, 63 over cyclomatic complexity 20

| Field | Value |
|---|---|
| Status | 🟨 Partial (worst-function decomposition and 10 files over 1,000 lines still open) |
| Type | Maintainability · Tech debt |
| Severity | Medium |
| Confidence | Confirmed (AST scan: lines = declaration span; cc = 1 + if/for/range/case/&&/\|\|) |
| Component | `internal/{client,user,idp,mfa,authn,oauth,iam,setup,invite,tenant,secpolicy}`, `internal/platform/{jwt,config,cookie}` |

## Summary
Size is concentrated in a few service files. Each of them aggregates several sub-capabilities behind a single 30–40-method interface:
- `ClientService`: 30 methods, file 2,836 lines.
- `UserService`: 32 methods, 2,625 lines.
- `MFAService`: 40 methods, 2,100 lines.
- `federationService`: 50 funcs, 2,205 lines.

The worst functions combine validation, policy lookup, persistence, token minting, events and audit in one body. `RegisterPublic` is 232 lines with cc 57. There is no size or complexity linter, and the 12 largest files keep growing because sibling flows are added next to each other (login → login MFA → login trusted device…). Big files are also where the duplicated-guard drift in ARC-001/ARC-005 hides.

## Evidence
| File | Lines | Funcs | Note |
|---|---|---|---|
| `internal/client/service_client.go` | 2,836 | 48 | `ClientService` 30 methods; `Update` 202 lines / 19 params / cc 36 |
| `internal/user/service_user.go` | 2,625 | 43 | `UserService` 32 methods; `Update` cc 39 |
| `internal/idp/service_federation.go` | 2,205 | 50 | OIDC + OAuth2 + broker + JIT provisioning + JWKS fetch in one file |
| `internal/mfa/service_mfa.go` | 2,100 | 59 | `MFAService` 40 methods |

Contrast: `internal/notifier` (largest file 194 lines) and `internal/tenant` (largest 691 lines) hold the same kind of logic split by sub-resource.

## Target pattern
TARGET-ARCHITECTURE R21. Split a service by sub-capability into `service_<entity>_<capability>.go`, each with its own small interface. `UserService` becomes, for example, `UserAdminService`, `UserIdentityService` and `UserCredentialService`, all composed in `app`. Long flows become a pipeline of named steps (`validate → loadPolicy → persist → issue → emit`), each unit-tested. New code: function ≤ 80 lines, cc ≤ 15, file ≤ 800 lines.

## Checklist — files over 1,000 lines
| # | File | Lines | Status |
|---|---|---|---|
| 1 | `internal/client/service_client.go` | 2,836 | ⬜ Todo |
| 2 | `internal/user/service_user.go` | 2,625 | ⬜ Todo |
| 3 | `internal/idp/service_federation.go` | 2,205 | ⬜ Todo |
| 4 | `internal/mfa/service_mfa.go` | 2,100 | ⬜ Todo |
| 5 | `internal/authn/service_login.go` | 1,575 | ⬜ Todo |
| 6 | `internal/client/handler_client.go` | 1,391 | ⬜ Todo |
| 7 | `internal/oauth` token service file | 1,340 | ⬜ Todo |
| 8 | `internal/platform/jwt/jwt.go` | 1,273 | ⬜ Todo |
| 9 | `internal/user/handler_user.go` | 1,225 | ⬜ Todo |
| 10 | `internal/oauth/service_authorize.go` | 1,199 | ⬜ Todo |
| 11 | `internal/user/service_account.go` | 1,144 | ⬜ Todo |
| 12 | `internal/iam/service_role.go` | 1,075 | ⬜ Todo |

## Checklist — worst functions (cc > 28 or > 200 lines; 91 functions exceed 100 lines in total)
| # | Function (file:line) | Lines | cc | Status |
|---|---|---|---|---|
| 1 | `registerService.RegisterPublic` (`internal/authn/service_register.go:387`) | 232 | 57 | ⬜ Todo |
| 2 | `validateMFAConfig` (`internal/secpolicy/validation_setting.go:248`) | 59 | 40 | ⬜ Todo |
| 3 | `userService.Update` (`internal/user/service_user.go:558`) | 184 | 39 | ⬜ Todo |
| 4 | `inviteService.SendInvite` (`internal/invite/service_invite.go:83`) | 181 | 38 | ⬜ Todo |
| 5 | `mfaService.verifyFactor` (`internal/mfa/service_mfa.go:1602`) | 115 | 38 | ⬜ Todo |
| 6 | `clientService.Update` (`internal/client/service_client.go:1086`) | 202 | 36 | ⬜ Todo |
| 7 | `clientService.Create` (`internal/client/service_client.go:604`) | 224 | 35 | ⬜ Todo |
| 8 | `resetPasswordService.ResetPassword` (`internal/authn/service_reset_password.go:64`) | 221 | 35 | ⬜ Todo |
| 9 | `SetAuthCookies` (`internal/platform/cookie/cookie.go:140`) | 82 | 35 | ⬜ Todo |
| 10 | `tenantMemberService.UpdateRole` (`internal/tenant/service_member.go:348`) | 122 | 35 | ⬜ Todo |
| 11 | `loginService.LoginPublic` (`internal/authn/service_login.go:205`) | 215 | 34 | ⬜ Todo |
| 12 | `oauthTokenService.exchangeAuthorizationCode` / `exchangeRefreshToken` (oauth token service `:131`, `:356`) | 223 / 217 | 34 / 33 | ⬜ Todo |
| 13 | `config.Init` (`internal/platform/config/config.go:127`) | 181 | 34 | ⬜ Todo |
| 14 | `setupService.CreateAdmin` (`internal/setup/service_setup.go:262`) | 240 | 34 | ⬜ Todo |
| 15 | `registerService.RegisterInvitePublic` (`internal/authn/service_register.go:624`) | 201 | 33 | ⬜ Todo |
| 16 | `generateIDTokenWithContext` (`internal/platform/jwt/jwt.go:673`) | 153 | 33 | ⬜ Todo |
| 17 | `federationService.HandleSAMLResponse` (`internal/idp/service_saml.go:113`) | 158 | 32 | ⬜ Todo |
| 18 | `loginService.loginMFAChallengeResponse` (`internal/authn/service_login.go:679`) | 140 | 31 | ⬜ Todo |
| 19 | `oauthTokenExchangeService.Exchange` (`internal/oauth/service_token_exchange.go:81`) | 200 | 31 | ⬜ Todo |
| 20 | `userService.Create` (`internal/user/service_user.go:351`) | 206 | 31 | ⬜ Todo |
| 21 | `federationService.ExchangeOAuth2Code` / `provisionUser` (`internal/idp/service_federation.go:508,1499`) | 144 / 205 | 30 / 26 | ⬜ Todo |
| 22 | `initServices` (`internal/app/services.go:135`) | 386 | 4 | ⬜ Todo (split by domain group) |

Per-package count of functions over 100 lines: authn 17, oauth 16, user 12, client 9, idp 9, iam 7, setup 6, server 4, federation/invite/mfa/tenant/app 1 each.

## How to enforce going forward
golangci `funlen` (lines 80, statements 50), `gocyclo` (15), `gocognit` (20), and `revive` `max-public-structs`/`file-length-limit` (800), all with `issues.new-from-rev`. Track the existing offenders in this table.

## Related
ARC-001, ARC-005, ARC-012

## Re-audit 2026-11-28 (HYG)
Still valid; file sizes are unchanged (line counts match). Frontend is not in the list: `web/console/src/pages/branding/templates/form/BrandingForm.tsx` is 3,449 lines (larger than any Go file), then `web/console/src/pages/clients/form/ClientAddOrUpdateForm.tsx` 1,422, `web/console/src/lib/branding/loginPageContent.ts` 1,035, `web/identity/src/components/layout/LoginLayout.tsx` 680. Add them to the checklist under the same split-by-concern rule.

## Fix 2026-12-04
Pure moves, no code change, tests moved with their code:
- Row 1: `client/service_client.go` 3,088 -> 1,327 (`service_client_{uri,connection,api,role,public,secret,access}.go`).
- Row 2: `user/service_user.go` 2,920 -> 1,307 (`service_user_{role,session,credential,identity,anonymize,access,membership}.go`).
- Row 3: `idp/service_federation.go` 2,400 -> 761 (`service_federation_{exchange,broker,oidc,hrd,mstenant,unlink,tokens,jit}.go`).
- Row 4: `mfa/service_mfa.go` 2,210 -> 750 (`service_mfa_{totp,backup_code,sms,email_otp,stepup,trusted_device,admin}.go`, `service_otp_throttle.go`, `model_trusted_device.go`).
- Row 5: `authn/service_login.go` 1,841 -> 826 (`service_login_{mfa,lockout,trusted_device,password_change,recovery}.go`, `service_logout.go`).
- Open: rows 6–12 (handler_client, oauth token/authorize, jwt, handler_user, service_account, service_role, service_setup_provision) and every worst-function row (splitting a 200-line function into steps is a behaviour-risking refactor; left for per-function tickets with tests pinned first).
- `.gitleaksignore` gains the moved alg:none test JWT (`internal/authn/service_logout_test.go:jwt:459`, staged and commit `6e761588` fingerprints). If the branch is rebased the commit fingerprint changes.

**Tests:** new `tests/arch/size_test.go`: `TestSourceFilesStayUnderTheCeiling` (non-test file over 1,000 lines; 10 allow-listed). Ran `./internal/{client,user,idp,mfa,authn}`, `./tests/arch`.

**DB:** none
