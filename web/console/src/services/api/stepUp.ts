/**
 * Step-up bridge.
 *
 * Decouples the (non-React) axios interceptor from the React step-up dialog.
 * The dialog provider registers a handler on mount; the interceptor calls
 * `requestStepUp()` when the backend answers a sensitive request with
 * 403 `step_up_required`. The handler runs the challenge/verify ceremony; the
 * backend puts the elevated (acr=2) token in the httpOnly session cookie, so
 * the interceptor simply retries and page script never holds it (UIX-114).
 *
 * The in-flight ceremony is single-flighted: concurrent gated requests share
 * one prompt instead of stacking dialogs. Later writes inside the server's
 * step-up window pass on the same cookie without prompting again (UIX-002).
 */

import i18n from "@/i18n"

/** Resolves once the session is elevated, or rejects if cancelled. */
export type StepUpHandler = () => Promise<void>

/** The user closed the step-up dialog without verifying. */
export class StepUpCancelledError extends Error {
  constructor() {
    super("Step-up authentication was cancelled")
    this.name = "StepUpCancelledError"
  }
}

let handler: StepUpHandler | null = null
let pending: Promise<void> | null = null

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

/**
 * Elevates the session, prompting the user if needed. Concurrent callers share
 * a single ceremony. Rejects if no handler is mounted or the user cancels.
 */
export function requestStepUp(): Promise<void> {
  if (!handler) {
    return Promise.reject(new Error(i18n.t("components.services.stepUpUnavailable")))
  }
  if (!pending) {
    pending = handler().finally(() => {
      pending = null
    })
  }
  return pending
}
