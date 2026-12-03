/**
 * Step-up bridge.
 *
 * Decouples the (non-React) axios interceptor from the React step-up dialog.
 * The dialog provider registers a handler on mount; the interceptor calls
 * `requestStepUp()` when the backend answers a sensitive request with
 * 403 `step_up_required`. The handler runs the challenge/verify ceremony and
 * resolves with an elevated (acr=2) access token, which the interceptor then
 * attaches as a Bearer header to retry the original request.
 *
 * The in-flight ceremony is single-flighted: concurrent gated requests share
 * one prompt instead of stacking dialogs.
 *
 * The elevated token is then REUSED for later writes while it still passes the
 * server's step-up window (UIX-002), so an admin verifies once per window, not
 * once per save. It lives in module memory only, never in storage.
 */

/** The step-up verify result the handler resolves with. */
export interface StepUpCredential {
  access_token: string
  expires_in: number
  /** Seconds the token passes step-up gates (tenant window capped by lifetime). */
  step_up_expires_in?: number
}

/** Resolves with an elevated (acr=2) credential, or rejects if cancelled. */
export type StepUpHandler = () => Promise<StepUpCredential>

/** The user closed the step-up dialog without verifying. */
export class StepUpCancelledError extends Error {
  constructor() {
    super("Step-up authentication was cancelled")
    this.name = "StepUpCancelledError"
  }
}

// Drop the token a little before the server would, so a request in flight at
// the edge of the window does not fail.
const EXPIRY_SKEW_MS = 15_000
// The backend's default window, for a server that does not report one.
const DEFAULT_WINDOW_SECONDS = 300

let handler: StepUpHandler | null = null
let pending: Promise<string> | null = null
let elevated: { token: string; expiresAt: number } | null = null

/**
 * Registers the active step-up handler (called by StepUpProvider on mount).
 * Returns an unregister function for cleanup on unmount.
 */
export function registerStepUpHandler(h: StepUpHandler): () => void {
  handler = h
  return () => {
    if (handler === h) handler = null
  }
}

/** The cached elevated token while it is still inside the step-up window. */
export function getElevatedToken(): string | null {
  if (elevated && Date.now() < elevated.expiresAt) return elevated.token
  elevated = null
  return null
}

/** Forgets the elevated token (401, a rejected reuse, logout). */
export function clearElevatedToken(): void {
  elevated = null
}

/**
 * Requests an elevated access token, prompting the user if needed. Concurrent
 * callers share a single ceremony. Rejects if no handler is mounted or the
 * user cancels.
 */
export function requestStepUp(): Promise<string> {
  if (!handler) {
    return Promise.reject(new Error("Step-up authentication is not available"))
  }
  if (!pending) {
    pending = handler()
      .then((cred) => {
        const windowSeconds = cred.step_up_expires_in ?? Math.min(cred.expires_in, DEFAULT_WINDOW_SECONDS)
        elevated = { token: cred.access_token, expiresAt: Date.now() + windowSeconds * 1000 - EXPIRY_SKEW_MS }
        return cred.access_token
      })
      .finally(() => {
        pending = null
      })
  }
  return pending
}
