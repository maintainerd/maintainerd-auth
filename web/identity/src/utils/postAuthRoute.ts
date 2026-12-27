/**
 * Post-authentication routing
 *
 * Single source of truth for "where should this user go now?" once we have a
 * session (after login, MFA, registration, or email verification). All callers
 * — LoginForm, RegisterForm, VerifyEmailPage, RegisterProfilePage —
 * must use this so the registration/verification flow stays consistent.
 *
 * Decision order (mirrors the backend gating):
 *   1. tenant requires email verification AND email not verified → /email-verification
 *   2. no profile yet                                            → /register/profile
 *   3. otherwise                                                 → /login-success
 */

import type { AccountEntity } from '@/services/api/auth/types'
import type { TenantEntity } from '@/services/api/tenants/types'
import { getRequestId, oauthLoginRoute, rememberOAuthReturnTo, safeAccountLinkReturnTo, safeAccountReturnTo, withRequestId } from '@/utils/oauthRedirect'

export const VERIFY_EMAIL_ROUTE = '/email-verification'
export const REGISTER_PROFILE_ROUTE = '/register/profile'
const REGISTER_ROUTE = '/register'
export const LOGIN_ROUTE = '/login'
export const LOGIN_SUCCESS_ROUTE = '/login-success'
// Shown after an account deletion request, when the session is already gone (D1).
export const ACCOUNT_DELETION_SCHEDULED_ROUTE = '/account/deletion/scheduled'
// The self-service account profile — where a fully-registered, authenticated
// user lands when there is no OAuth redirect (or invite callback) to continue.
export const ACCOUNT_ROUTE = '/account/profile'

/**
 * Who may open a route, declared on the route itself (`handle.access` in
 * app/routes.tsx) rather than kept in path lists (UIX-110):
 *
 *  - `open`         renders for anyone, signed in or not:
 *                   - terminal status pages (no access, outage, locked, rate
 *                     limited, tenant unavailable). The API layer sends the user
 *                     there, so they must be able to sit and read the message;
 *                   - the federated-login callback, which still has to exchange
 *                     its code and routes itself afterwards;
 *                   - account linking, reached from the broker with no session
 *                     by design, its token only in the query string;
 *                   - RP-initiated logout, which must run with the session
 *                     already gone and still send the browser back to the RP;
 *                   - an invite, addressed to an email that may differ from
 *                     whoever is signed in (the form handles that case);
 *                   - the account-deletion pages a signed-out browser opens.
 *  - `home`         `/`: the account, a registration detour, or sign-in.
 *  - `guest`        sign-in pages a fully-registered session never sits on.
 *  - `verify-email` / `profile-setup`  the registration detours.
 *  - `continuation` `/login-success`, which resumes a pending OAuth flow.
 *  - `authorize`    the authorize endpoint, which asks the server first.
 *  - `oauth`        consent, device, CIBA and grants: a visitor signs in and
 *                   comes back.
 *  - `session`      needs a session but can render without the account.
 *  - `account`      the default: the self-service account area.
 */
export type RouteAccess =
  | 'open'
  | 'home'
  | 'guest'
  | 'verify-email'
  | 'profile-setup'
  | 'continuation'
  | 'authorize'
  | 'oauth'
  | 'session'
  | 'account'

export interface RouteHandle {
  access?: RouteAccess
  /** Renders when the domain lookup failed, from an explicit client_id. */
  tenantOptional?: boolean
}

/** The deepest declaration among the matched routes; undeclared routes are account pages. */
export function routeHandleOf(matches: readonly { handle?: unknown }[]): Required<RouteHandle> {
  let access: RouteAccess | undefined
  let tenantOptional: boolean | undefined
  for (let i = matches.length - 1; i >= 0; i--) {
    const handle = matches[i].handle as RouteHandle | undefined
    access ??= handle?.access
    tenantOptional ??= handle?.tenantOptional
  }
  return { access: access ?? 'account', tenantOptional: tenantOptional ?? false }
}

/** Pages that show the signed-in account and are meaningless without it. */
export function needsSession(access: RouteAccess): boolean {
  return access === 'account' || access === 'continuation' || access === 'profile-setup'
}

function loginMustRender(search: string): boolean {
  const params = new URLSearchParams(search)
  if (params.has('mfa_challenge')) return true
  const prompt = (params.get('prompt') ?? '').split(' ')
  return prompt.includes('login') || prompt.includes('select_account')
}

export function loginSuccessRoute(): string {
  return LOGIN_SUCCESS_ROUTE
}

export function resolvePostAuthRoute(
  account: AccountEntity | null | undefined,
  tenant?: TenantEntity | null,
  registration?: { verificationRequired?: boolean },
): string {
  if (!account) {
    return REGISTER_PROFILE_ROUTE
  }

  if ((tenant?.registration_config?.require_email_verification || registration?.verificationRequired) && !account.email_verified) {
    return VERIFY_EMAIL_ROUTE
  }

  if (!account.profiles?.length) {
    return REGISTER_PROFILE_ROUTE
  }

  return LOGIN_SUCCESS_ROUTE
}

export interface GuardContext {
  /** The matched route's declared access. */
  access: RouteAccess
  pathname: string
  search?: string
  isAuthenticated: boolean
  account: AccountEntity | null | undefined
  tenant: TenantEntity | null | undefined
  registrationEnabled?: boolean
  verificationRequired?: boolean
  /**
   * Whether there is a pending continuation (an OAuth authorize return-to or an
   * invite callback) waiting to be resumed. Computed by the caller from a
   * non-consuming peek so this function stays pure. When true, a finished user
   * on a registration detour is routed to /login-success (which consumes the
   * continuation and forwards to the callback) instead of the account profile.
   */
  pendingContinuation?: boolean
}

/**
 * The single source of truth for "should this URL be allowed to render, and if
 * not, where should we send the user?" — given the current path and session.
 *
 * Returns a path to redirect to, or `null` to render the requested route.
 * Used by the app bootstrap gate on first load/reload and by the runtime route
 * guard, so all of login / register / email-verification / profile / success
 * gating lives here instead of being scattered across pages.
 *
 * Callers must only invoke this once auth+tenant initialization has completed
 * (otherwise account/tenant are not yet known).
 */
export function resolveGuardRedirect(ctx: GuardContext): string | null {
  const { access, pathname, search = '', isAuthenticated, account, tenant, registrationEnabled, verificationRequired, pendingContinuation } = ctx

  if (access === 'open') return null

  // `home` is the sentinel used to detect incomplete-registration detours
  // (verify email / create profile). A fully-registered session resolves to
  // LOGIN_SUCCESS_ROUTE.
  const home = isAuthenticated ? resolvePostAuthRoute(account, tenant, { verificationRequired }) : LOGIN_ROUTE

  // The opaque authorize handle rides through every guard redirect so it survives
  // each interactive-step hop (login → verify → profile → login-success) and the
  // final continuation resumes the server-side authorize request.
  const requestId = getRequestId(search)

  // Where a fully-registered, authenticated user actually lands. Normally the
  // account profile — but when a continuation is pending (a request_id handle,
  // or the legacy OAuth return-to / invite callback fallback), route to
  // /login-success instead: that page resumes the authorize request and forwards
  // to the caller's callback URL. Without this, finishing a registration detour
  // (create profile / verify email) during an OAuth flow would be coerced to the
  // profile page before the continuation ran. Detour homes also carry the handle.
  // An account page that asked for a fresh sign-in (UIX-115) is where the user
  // goes once signed in, so the guard agrees with finishAuthStep instead of
  // racing it to the account home. The page that links an account at a provider
  // comes before anything pending, as there: losing that race left the two
  // accounts apart (IDP-056).
  const returnTo = new URLSearchParams(search).get('return_to')
  const linkReturn = safeAccountLinkReturnTo(returnTo)
  const reauthReturn = safeAccountReturnTo(returnTo)
  const authenticatedHome = home === LOGIN_SUCCESS_ROUTE
    ? linkReturn ?? (pendingContinuation ? withRequestId(LOGIN_SUCCESS_ROUTE, requestId) : reauthReturn ?? ACCOUNT_ROUTE)
    : withRequestId(home, requestId)

  if (access === 'home') {
    return authenticatedHome
  }

  if (
    pathname === REGISTER_ROUTE &&
    !isAuthenticated &&
    (registrationEnabled === false || tenant?.registration_config?.self_registration_enabled === false)
  ) {
    // Keep the app's authorize request, or signing in never returns to the app
    // (UIX-326). Without screen_hint, which would send /login back here.
    const params = new URLSearchParams(search)
    params.delete('screen_hint')
    const query = params.toString()
    return query ? `${LOGIN_ROUTE}?${query}` : LOGIN_ROUTE
  }

  if (access === 'guest') {
    // prompt=login / select_account must show the form even over a live session,
    // or the continuation answers login_required forever (OAU-014); a federated
    // sign-in's MFA step must render too (OAU-006).
    if (isAuthenticated && pathname === LOGIN_ROUTE && loginMustRender(search)) return null
    return isAuthenticated ? authenticatedHome : null
  }

  if (access === 'verify-email') {
    if (!isAuthenticated) return null
    return home === VERIFY_EMAIL_ROUTE ? null : authenticatedHome
  }

  if (access === 'profile-setup') {
    if (!isAuthenticated) return LOGIN_ROUTE
    return home === REGISTER_PROFILE_ROUTE ? null : authenticatedHome
  }

  if (access === 'continuation') {
    if (!isAuthenticated) return LOGIN_ROUTE
    return null
  }

  if (!isAuthenticated) {
    // The authorize page asks the server first: it answers login_required with
    // a resumable request_id for an interactive request, and returns
    // prompt=none and invalid-request errors to the client instead of a login
    // form (OIDC Core 3.1.2.6; OpenID conformance oidcc-prompt-none-not-logged-in).
    if (access === 'authorize') return null
    if (access === 'oauth') return oauthLoginRoute(pathname, search)
    return LOGIN_ROUTE
  }

  // Authenticated but mid-registration (verify email / create profile) — the
  // detour takes precedence over whatever route was requested. An app's request
  // is remembered, or finishing the detour ends on the account page instead of
  // in the app (OAU-049).
  if (home !== LOGIN_SUCCESS_ROUTE) {
    if (access === 'authorize' || access === 'oauth') rememberOAuthReturnTo(`${pathname}${search}`)
    return home
  }

  if (pathname === '/account') {
    return ACCOUNT_ROUTE
  }

  // Fully-registered authenticated user on any other route: OAuth interaction
  // routes (authorize / consent / device / …) render as-is so the OAuth2
  // redirect continues; every other valid account route renders too.
  return null
}
