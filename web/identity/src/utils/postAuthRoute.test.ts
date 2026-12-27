import { describe, expect, it } from 'vitest'
import { matchRoutes } from 'react-router-dom'
import { routes } from '@/app/routes'
import { needsSession, resolveGuardRedirect as resolveWithAccess, routeHandleOf, type GuardContext } from './postAuthRoute'
import { hasPendingOAuthReturnTo } from './oauthRedirect'

// The handle the real route table declares for a path (UIX-110).
const handleAt = (pathname: string) => routeHandleOf((matchRoutes(routes, pathname) ?? []).map((m) => ({ handle: m.route.handle })))

// The guard as RouteGuard runs it: with the matched route's declared access.
const resolveGuardRedirect = (ctx: Omit<GuardContext, 'access'>) => resolveWithAccess({ ...ctx, access: handleAt(ctx.pathname).access })

describe('route access (handle.access)', () => {
  it('declares status, callback, linking, logout, invite and deletion pages open', () => {
    for (const pathname of [
      '/no-access', '/service-unavailable', '/account-locked', '/too-many-requests', '/tenant-unavailable',
      '/callback', '/logout', '/account-link', '/oauth/end_session', '/oauth/end-session', '/end-session', '/register/invite',
      '/account/deletion/scheduled', '/account/deletion/cancel',
    ]) {
      expect(handleAt(pathname).access, pathname).toBe('open')
    }
  })

  it('declares sign-in pages guest and the detours by their own access', () => {
    for (const pathname of ['/login', '/register', '/forgot-password', '/reset-password', '/magic-link', '/sms-login', '/recovery']) {
      expect(handleAt(pathname).access, pathname).toBe('guest')
    }
    expect(handleAt('/').access).toBe('home')
    expect(handleAt('/email-verification').access).toBe('verify-email')
    expect(handleAt('/register/profile').access).toBe('profile-setup')
    expect(handleAt('/login-success').access).toBe('continuation')
    expect(handleAt('/authorize').access).toBe('authorize')
    expect(handleAt('/oauth/consent/c1').access).toBe('oauth')
  })

  it('defaults the account area to account, and an unknown path to session', () => {
    for (const pathname of ['/account', '/account/profile', '/account/profile/p1/edit', '/account/delete', '/account/mfa/totp']) {
      expect(handleAt(pathname).access, pathname).toBe('account')
    }
    expect(handleAt('/no/such/page').access).toBe('session')
  })

  it('marks exactly the account pages, the continuation and profile setup as needing the account', () => {
    expect(needsSession(handleAt('/account/security').access)).toBe(true)
    expect(needsSession(handleAt('/login-success').access)).toBe(true)
    expect(needsSession(handleAt('/register/profile').access)).toBe(true)
    expect(needsSession(handleAt('/account/deletion/cancel').access)).toBe(false)
    expect(needsSession(handleAt('/sms-login').access)).toBe(false)
  })

  it('lets sign-in and OAuth pages render without a tenant, account pages not', () => {
    for (const pathname of ['/login', '/magic-link', '/reset-password', '/register', '/register/profile', '/oauth/authorize', '/device', '/service-unavailable']) {
      expect(handleAt(pathname).tenantOptional, pathname).toBe(true)
    }
    expect(handleAt('/forgot-password').tenantOptional).toBe(false)
    expect(handleAt('/account/profile').tenantOptional).toBe(false)
  })
})

describe('resolveGuardRedirect OAuth broker routing', () => {
  const unauthenticated = {
    isAuthenticated: false,
    account: null,
    tenant: null,
  }
  const authenticated = {
    isAuthenticated: true,
    account: {
      user_id: 'user-1',
      email: 'user@example.com',
      phone: '',
      email_verified: true,
      phone_verified: false,
      profiles: [{ profile_id: 'profile-1', first_name: 'Test', last_name: null, display_name: 'Test', default: true }],
      roles: [],
      permissions: [],
      tenant: { tenant_id: 'tenant-1', name: 'system', display_name: 'System', identifier: 'system' },
    },
    tenant: {
      tenant_id: 'tenant-1',
      name: 'system',
      display_name: 'System',
      description: '',
      identifier: 'system',
      status: 'active' as const,
      is_default: true,
      is_system: true,
      created_at: '',
      updated_at: '',
    },
  }

  // The SMS smoke found these bounced to /login: a signed-out visitor could
  // never use SMS sign-in or a backup code (UIX-118).
  it('renders SMS sign-in and backup-code recovery for a signed-out visitor, keeping the flow', () => {
    for (const pathname of ['/sms-login', '/recovery']) {
      expect(resolveGuardRedirect({ ...unauthenticated, pathname, search: '?client_id=external&request_id=r1' }), pathname).toBeNull()
    }
  })

  it('lets every authorize request reach the backend before login (OIDC Core 3.1.2.6)', () => {
    // The server decides: login_required with a request_id, or an error for the
    // client (prompt=none, unregistered redirect_uri), never a login form first.
    for (const search of [
      '?client_id=external&response_type=code&idp_hint=google',
      '?client_id=external&response_type=code',
      '?client_id=external&response_type=code&prompt=none',
    ]) {
      expect(resolveGuardRedirect({ ...unauthenticated, pathname: '/authorize', search })).toBeNull()
      expect(resolveGuardRedirect({ ...unauthenticated, pathname: '/oauth/authorize', search })).toBeNull()
    }
  })

  it('still sends other OAuth interaction routes to the login flow', () => {
    expect(resolveGuardRedirect({ ...unauthenticated, pathname: '/oauth/consent/challenge-1', search: '' }))
      .toMatch(/^\/login\?/)
  })

  // UIX-115: the guard must agree with finishAuthStep, or it races the fresh
  // sign-in to the account home.
  it('sends a signed-in user on /login to the allowlisted re-auth return path', () => {
    expect(resolveGuardRedirect({
      ...authenticated,
      pathname: '/login',
      search: '?return_to=%2Faccount%2Fdelete',
    })).toBe('/account/delete')
  })

  it.each([false, true])('sends a signed-in user on /login back to the page that links accounts (IDP-056), pending app %s', (pendingContinuation) => {
    const link = '/account-link?token=t1&broker_session=b1'
    expect(resolveGuardRedirect({
      ...authenticated,
      pathname: '/login',
      search: `?return_to=${encodeURIComponent(link)}`,
      pendingContinuation,
    })).toBe(link)
  })

  it('ignores a re-auth return path that is not allowlisted', () => {
    for (const value of ['//evil.example/account/delete', '/account/sessions', 'https://evil.example/']) {
      expect(resolveGuardRedirect({
        ...authenticated,
        pathname: '/login',
        search: `?return_to=${encodeURIComponent(value)}`,
      }), value).toBe('/account/profile')
    }
  })

  it('allows authenticated users to resume authorize instead of no-access', () => {
    expect(resolveGuardRedirect({
      ...authenticated,
      pathname: '/authorize',
      search: '?client_id=external&response_type=code',
    })).toBeNull()
  })

  it('allows authenticated users to complete OAuth consent instead of no-access', () => {
    expect(resolveGuardRedirect({
      ...authenticated,
      pathname: '/oauth/consent/challenge-1',
      search: '',
    })).toBeNull()
  })

  it('blocks direct registration when the client registration gate is disabled', () => {
    expect(resolveGuardRedirect({
      ...unauthenticated,
      pathname: '/register',
      registrationEnabled: false,
    })).toBe('/login')
  })

  it('keeps the app request when closed sign-up sends the user to sign in, without the hint that would loop (UIX-326)', () => {
    expect(resolveGuardRedirect({
      ...unauthenticated,
      pathname: '/register',
      search: '?client_id=app&request_id=abc&screen_hint=signup',
      registrationEnabled: false,
    })).toBe('/login?client_id=app&request_id=abc')
  })

  it('routes unverified accounts through verification when the client flow requires it', () => {
    expect(resolveGuardRedirect({
      ...authenticated,
      account: { ...authenticated.account, email_verified: false },
      pathname: '/register/profile',
      verificationRequired: true,
    })).toBe('/email-verification')
  })

  it('sends an already-authenticated user landing on / to the account profile', () => {
    expect(resolveGuardRedirect({ ...authenticated, pathname: '/' })).toBe('/account/profile')
  })

  it('sends an already-authenticated user on the login page to the account profile', () => {
    expect(resolveGuardRedirect({ ...authenticated, pathname: '/login' })).toBe('/account/profile')
  })

  // UIX-104: a suspended tenant's status page renders with or without a session.
  it.each(['/oauth/end_session', '/oauth/end-session', '/end-session'])(
    'lets %s render without a session, so RP-initiated logout reaches the server', (pathname) => {
      const search = '?client_id=console&post_logout_redirect_uri=https%3A%2F%2Fconsole.example%2Flogout'
      expect(resolveGuardRedirect({ ...unauthenticated, pathname, search })).toBeNull()
      expect(resolveGuardRedirect({ ...authenticated, pathname, search })).toBeNull()
    },
  )

  it('lets the tenant-unavailable page render for any session state', () => {
    expect(resolveGuardRedirect({ ...authenticated, pathname: '/tenant-unavailable' })).toBeNull()
    expect(resolveGuardRedirect({ ...authenticated, isAuthenticated: false, account: null, pathname: '/tenant-unavailable' })).toBeNull()
  })

  it('shows the login form over a session when the authorize request asked prompt=login (OAU-014)', () => {
    expect(resolveGuardRedirect({ ...authenticated, pathname: '/login', search: '?prompt=login&request_id=r1' })).toBeNull()
    expect(resolveGuardRedirect({ ...authenticated, pathname: '/login', search: '?prompt=select_account' })).toBeNull()
    expect(resolveGuardRedirect({ ...authenticated, pathname: '/login', search: '?mfa_challenge=t' })).toBeNull()
  })

  it('redirects the deleted account overview page to the account profile', () => {
    expect(resolveGuardRedirect({ ...authenticated, pathname: '/account' })).toBe('/account/profile')
  })

  it('lets an authenticated user render the account profile without redirecting', () => {
    expect(resolveGuardRedirect({ ...authenticated, pathname: '/account/profile' })).toBeNull()
  })

  it('still renders login-success (it performs OAuth/invite continuation itself)', () => {
    expect(resolveGuardRedirect({ ...authenticated, pathname: '/login-success' })).toBeNull()
  })

  it('lets an anonymous invitee render the invite registration page', () => {
    expect(resolveGuardRedirect({
      ...unauthenticated,
      pathname: '/register/invite',
      search: '?client_id=abc&email=invitee%40example.com',
    })).toBeNull()
  })

  it('renders the invite page even for an already-signed-in user (does not bounce to the account profile)', () => {
    expect(resolveGuardRedirect({
      ...authenticated,
      pathname: '/register/invite',
      search: '?client_id=abc&email=invitee%40example.com',
    })).toBeNull()
  })

  describe('finishing a registration detour with a pending continuation', () => {
    it('routes a completed user off /register/profile to /login-success when a continuation is pending', () => {
      expect(resolveGuardRedirect({
        ...authenticated,
        pathname: '/register/profile',
        pendingContinuation: true,
      })).toBe('/login-success')
    })

    it('routes a completed user off /register/profile to /account/profile when no continuation is pending', () => {
      expect(resolveGuardRedirect({
        ...authenticated,
        pathname: '/register/profile',
        pendingContinuation: false,
      })).toBe('/account/profile')
    })

    it('defaults to /account/profile off /register/profile when pendingContinuation is unset', () => {
      expect(resolveGuardRedirect({
        ...authenticated,
        pathname: '/register/profile',
      })).toBe('/account/profile')
    })

    it('routes a completed user off /email-verification to /login-success when a continuation is pending', () => {
      expect(resolveGuardRedirect({
        ...authenticated,
        pathname: '/email-verification',
        pendingContinuation: true,
      })).toBe('/login-success')
    })

    it('routes a completed user off /email-verification to /account/profile when no continuation is pending', () => {
      expect(resolveGuardRedirect({
        ...authenticated,
        pathname: '/email-verification',
        pendingContinuation: false,
      })).toBe('/account/profile')
    })
  })

  it('remembers the app when its request meets an unfinished registration (OAU-049)', () => {
    sessionStorage.clear()
    const unfinished = { ...authenticated, account: { ...authenticated.account, profiles: [] } }
    expect(resolveGuardRedirect({ ...unfinished, pathname: '/account/security', search: '' })).toBe('/register/profile')
    expect(hasPendingOAuthReturnTo()).toBe(false)
    expect(resolveGuardRedirect({ ...unfinished, pathname: '/oauth/authorize', search: '?client_id=app' })).toBe('/register/profile')
    expect(hasPendingOAuthReturnTo()).toBe(true)
  })

  describe('threads the request_id handle through guard redirects', () => {
    it('carries request_id onto the login-success convergence for a completed detour', () => {
      expect(resolveGuardRedirect({
        ...authenticated,
        pathname: '/register/profile',
        search: '?request_id=abc',
        pendingContinuation: true,
      })).toBe('/login-success?request_id=abc')
    })

    it('carries request_id onto the next detour hop (verify → profile)', () => {
      expect(resolveGuardRedirect({
        ...authenticated,
        account: { ...authenticated.account, profiles: [] },
        pathname: '/email-verification',
        search: '?request_id=abc',
        pendingContinuation: true,
      })).toBe('/register/profile?request_id=abc')
    })

    it('does not thread request_id onto the account profile (no pending continuation)', () => {
      expect(resolveGuardRedirect({
        ...authenticated,
        pathname: '/register/profile',
        search: '?request_id=abc',
        pendingContinuation: false,
      })).toBe('/account/profile')
    })
  })
})

// D1: the deletion pages are opened signed out (the session ends with the
// request, and the cancel link arrives by email), so the guard lets them render.
describe('resolveGuardRedirect account deletion pages', () => {
  const signedOut = { search: '', isAuthenticated: false, account: null, tenant: null }

  it.each(['/account/deletion/scheduled', '/account/deletion/cancel'])('renders %s without a session', (pathname) => {
    expect(resolveGuardRedirect({ ...signedOut, pathname })).toBeNull()
  })

  it('still sends a signed-out visitor of the delete form to sign in', () => {
    expect(resolveGuardRedirect({ ...signedOut, pathname: '/account/delete' })).toBe('/login')
  })
})
