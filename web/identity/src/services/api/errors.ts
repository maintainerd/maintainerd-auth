import { ApiError } from './client'

/**
 * The machine-readable code of a failed API call: the typed `code` the backend
 * sent, or, for an RFC 6749 protocol error, its `error` member. Branch on this,
 * never on the human message.
 */
export function oauthErrorCode(err: unknown): string | undefined {
  if (err instanceof ApiError) return err.code ?? err.message
  return err instanceof Error ? err.message : undefined
}
