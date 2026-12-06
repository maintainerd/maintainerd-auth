import { errorCopy } from './errorCopy'

export { errorCopy }
// Pages branch on `instanceof ApiError` without importing the HTTP client.
export { ApiError } from './client'

// Thunks reject with a plain {message, code, retryAfter} object rather than an
// ApiError, so both are read structurally.
type ErrorLike = { message?: unknown; code?: unknown } | null | undefined

/**
 * The machine-readable code of a failed API call: the app envelope's `code`,
 * or an RFC 6749 protocol error's `error`. Branch on this, never on the human
 * message (UIX-104).
 */
export function errorCode(err: unknown): string | undefined {
  const code = (err as ErrorLike)?.code
  return typeof code === 'string' && code ? code : undefined
}

/** A sentence for the user: the server's message, else the copy for its code. */
export function errorMessage(err: unknown, fallback: string): string {
  const message = (err as ErrorLike)?.message
  if (typeof message === 'string' && message) return message
  return errorCopy(errorCode(err)) ?? fallback
}
