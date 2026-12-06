/**
 * One error model for the console (UIX-004).
 *
 * Every failure is classified into a kind, first by the backend's machine code,
 * then by HTTP status. Screens branch on the kind, never on a backend sentence.
 */

export type ErrorKind =
  | 'not-found'
  | 'forbidden'
  | 'conflict'
  | 'validation'
  | 'too-large'
  | 'rate-limited'
  | 'unavailable'
  | 'tenant-unavailable'
  | 'session'
  | 'step-up'
  | 'unknown'

/** Backend machine codes (`ErrorWithCode`) and the kind each one means. */
const CODE_KINDS: Record<string, ErrorKind> = {
  step_up_required: 'step-up',
  step_up_cancelled: 'step-up',
  reauthentication_required: 'session',
  invalid_token: 'session',
  tenant_unavailable: 'tenant-unavailable',
  maintenance_mode: 'tenant-unavailable',
  tenant_managed_by_controller: 'forbidden',
  insufficient_scope: 'forbidden',
}

function statusKind(status: number | undefined): ErrorKind {
  if (status === undefined) return 'unknown'
  if (status === 0 || status === 408 || status >= 500) return 'unavailable'
  switch (status) {
    case 400:
    case 422:
      return 'validation'
    case 401:
      return 'session'
    case 403:
      return 'forbidden'
    case 404:
      return 'not-found'
    case 409:
      return 'conflict'
    case 413:
      return 'too-large'
    case 429:
      return 'rate-limited'
    default:
      return 'unknown'
  }
}

export function errorKind(error: unknown): ErrorKind {
  const e = error as { code?: string; status?: number } | null | undefined
  return (e?.code && CODE_KINDS[e.code]) || statusKind(e?.status)
}

// Error code for a step-up the user cancelled. Nothing was changed and the
// user knows why, so no toast is shown for it.
export const STEP_UP_CANCELLED = 'step_up_cancelled'

/**
 * True for errors that need no toast: a step-up the user cancelled, and an
 * unavailable tenant, which the boot layer shows as one screen instead.
 */
export function isSilentError(error: unknown): boolean {
  return (error as { code?: string } | null | undefined)?.code === STEP_UP_CANCELLED || errorKind(error) === 'tenant-unavailable'
}

// The deployment-wide request body ceiling (PLT-022); the upload route allows more.
export const REQUEST_BODY_LIMIT = '1 MiB'

// A tenant that is suspended, inactive or in maintenance answers every request
// the same way; the boot layer shows one screen for it instead of a toast per
// request. Listeners are told once per code.
type UnavailableListener = (code: string) => void
const unavailableListeners = new Set<UnavailableListener>()

export function onTenantUnavailable(listener: UnavailableListener): () => void {
  unavailableListeners.add(listener)
  return () => unavailableListeners.delete(listener)
}

export function reportTenantUnavailable(code: string): void {
  unavailableListeners.forEach((listener) => listener(code))
}

/**
 * The user closed the step-up dialog without verifying. Console only: its
 * client turns this into a silent STEP_UP_CANCELLED ApiError, while identity's
 * step-up callers handle the dialog's rejection themselves (ARC-017).
 */
export class StepUpCancelledError extends Error {
  constructor() {
    super("Step-up authentication was cancelled")
    this.name = "StepUpCancelledError"
  }
}
