/**
 * OAuth2 continuation — the single, shared rule for resuming a pending authorize
 * request after any interactive step (login, signup, email verification, profile
 * creation) completes.
 *
 * The industry-standard server-handle pattern (Ory `login_challenge`, Keycloak
 * auth-session, Auth0 transaction): the pending authorize request lives
 * server-side; a short opaque `request_id` is carried through each interactive
 * step in the URL and resumed via `/oauth/authorize/continue` (`continueOAuth`).
 *
 * The continueOAuth-vs-dashboard branching lives ONLY in `resumeOAuthContinuation`
 * (used by the single convergence point, LoginSuccessPage). Interactive steps use
 * `finishAuthStep`, which either routes to the next required registration detour
 * (threading the handle) or converges on LoginSuccessPage — it never calls
 * `continueOAuth` itself, so there is exactly one continuation attempt and no
 * double-consume race with the route guard.
 */
import type { NavigateFunction } from 'react-router-dom'
import type { AccountEntity } from '@/services/api/auth/types'
import type { TenantEntity } from '@/services/api/tenants/types'
import { continueOAuth } from '@/services/api/oauth'
import { ACCOUNT_ROUTE, LOGIN_SUCCESS_ROUTE, resolvePostAuthRoute } from '@/utils/postAuthRoute'
import {
  clearInviteCallback,
  clearOAuthReturnTo,
  consumeInviteCallback,
  consumeOAuthReturnTo,
  rememberOAuthReturnTo,
  safeAccountLinkReturnTo,
  safeAccountReturnTo,
  safeOAuthReturnTo,
  withRequestId,
} from '@/utils/oauthRedirect'

export type AuthStepOutcome = 'continued' | 'detour' | 'dashboard'

export interface FinishAuthStepInput {
  account: AccountEntity | null | undefined
  tenant?: TenantEntity | null
  requestId?: string
  verificationRequired?: boolean
  /**
   * The `return_to` on the CURRENT url, if any. Present when the route guard
   * bounced an OAuth interaction route here to authenticate (the signal that
   * this sign-in belongs to a pending authorize request), or when an account
   * page asked for a fresh sign-in and wants the user back. Without it
   * we cannot tell "finish the flow I interrupted" from "a stale marker from an
   * abandoned flow", and must clear rather than resume.
   */
  returnTo?: string | null
  navigate: NavigateFunction
}

/**
 * Apply the single continuation rule when an interactive step completes:
 *  - account NOT yet fully registered → next required detour step, with the
 *    request_id threaded into the URL (so the handle survives each hop);
 *  - account fully registered → converge on LoginSuccessPage (threading the
 *    handle), which performs the one OAuth continuation or lands on the
 *    dashboard. When there is no pending handle, the legacy sessionStorage
 *    return-to is cleared here so a stale entry can't hijack a direct login.
 *
 * Returns the outcome so callers can react (e.g. a success toast on 'dashboard').
 */
export function finishAuthStep(input: FinishAuthStepInput): AuthStepOutcome {
  const { account, tenant, requestId, verificationRequired, returnTo, navigate } = input
  const dest = resolvePostAuthRoute(account, tenant, verificationRequired ? { verificationRequired } : undefined)

  if (dest !== LOGIN_SUCCESS_ROUTE) {
    navigate(withRequestId(dest, requestId), { replace: true })
    return 'detour'
  }

  // Account-link continuation: the broker's email-collision page bounced this
  // sign-in through /login with return_to pointing back at /account-link (its
  // confirmation token + broker_session live only in that URL). It is not an
  // OAuth interaction route, so the safeOAuthReturnTo branch below would drop
  // it and clearOAuthReturnTo would strand the link — return to the pending
  // confirmation instead.
  const accountLinkReturnTo = safeAccountLinkReturnTo(returnTo)
  if (accountLinkReturnTo) {
    navigate(accountLinkReturnTo, { replace: true })
    return 'continued'
  }

  if (requestId) {
    navigate(withRequestId(LOGIN_SUCCESS_ROUTE, requestId), { replace: true })
    return 'continued'
  }

  // Re-authentication for an account action (UIX-115): the fresh sign-in
  // returns to the page that asked for it rather than the account home.
  const accountReturnTo = safeAccountReturnTo(returnTo)
  if (accountReturnTo) {
    clearOAuthReturnTo()
    clearInviteCallback()
    navigate(accountReturnTo, { replace: true })
    return 'continued'
  }

  // No server handle, but this sign-in carries a return_to — the guard sent us
  // here from an authorize request that was never allowed to reach the backend,
  // so no request_id could exist. Re-arm the marker (the guard stored it, but a
  // reload may have dropped it) and let LoginSuccessPage resume it. Clearing
  // here is what previously stranded every console→identity SSO login on the
  // identity account page instead of returning to the calling app.
  const pendingReturnTo = safeOAuthReturnTo(returnTo)
  if (pendingReturnTo) {
    rememberOAuthReturnTo(pendingReturnTo)
    navigate(LOGIN_SUCCESS_ROUTE, { replace: true })
    return 'continued'
  }

  // Genuinely direct completion: drop any stale continuation markers so
  // LoginSuccessPage lands on the dashboard rather than resuming an abandoned
  // request, then converge on LoginSuccessPage.
  clearOAuthReturnTo()
  clearInviteCallback()
  navigate(LOGIN_SUCCESS_ROUTE, { replace: true })
  return 'dashboard'
}

/**
 * The sole OAuth continuation attempt (called only by LoginSuccessPage). Resumes
 * the server-side authorize request with the opaque handle + the httpOnly session
 * cookie (sent automatically). Returns true when it initiated a redirect or
 * navigation (the caller must stop); false when there is nothing to continue.
 *
 * Primary mechanism = `request_id` in the URL. The sessionStorage return-to /
 * invite callback are kept ONLY as a defensive fallback (e.g. a mid-flight
 * refresh before the handle was threaded).
 */
export async function resumeOAuthContinuation(
  requestId: string | undefined,
  navigate: NavigateFunction,
): Promise<boolean> {
  if (requestId) {
    try {
      const result = await continueOAuth(requestId)
      if (result.redirect_uri) {
        window.location.assign(result.redirect_uri)
        return true
      }
      if (result.consent_challenge) {
        navigate(`/oauth/consent/${encodeURIComponent(result.consent_challenge)}`, { replace: true })
        return true
      }
    } catch {
      // Continuation failed → fall through to the defensive fallbacks / dashboard.
    }
  }

  const returnTo = consumeOAuthReturnTo()
  if (returnTo && !resumedMomentsAgo(returnTo)) {
    navigate(returnTo, { replace: true })
    return true
  }

  const inviteCallback = consumeInviteCallback()
  if (inviteCallback) {
    window.location.assign(inviteCallback)
    return true
  }

  return false
}

const LAST_RESUME_KEY = 'maintainerd_auth_last_resume'
const RESUME_LOOP_WINDOW_MS = 10_000

/**
 * Loop breaker (UIX-103): resuming the same authorize request twice within a
 * few seconds means the server keeps answering "sign in" to a session it was
 * just given. Stop, so the user lands on their account instead of spinning.
 */
function resumedMomentsAgo(target: string): boolean {
  const now = Date.now()
  let last: { target?: string; at?: number } = {}
  try {
    last = JSON.parse(sessionStorage.getItem(LAST_RESUME_KEY) ?? '{}')
  } catch {
    last = {}
  }
  const loop = last.target === target && typeof last.at === 'number' && now - last.at < RESUME_LOOP_WINDOW_MS
  // Not a secret: target is an /oauth/* return path (safeOAuthReturnTo) holding only public authorize parameters, no token or verifier.
  sessionStorage.setItem(LAST_RESUME_KEY, JSON.stringify({ target, at: now }))
  return loop
}

/** Convenience terminal destination for a finished user with nothing to resume. */
export { ACCOUNT_ROUTE }
