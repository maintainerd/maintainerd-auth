/**
 * Response unwrapping helpers
 *
 * Every backend response is an `ApiResponse<T>` envelope (`{ success, data, message }`).
 * These helpers centralize the "return data or throw" logic that was previously
 * copy-pasted into every service function.
 */

import type { ParseKeys } from 'i18next'
import i18n from 'i18next'
import { ApiError } from './ApiError'
import type { ApiResponse } from './types'

/**
 * Returns `res.data` when the call succeeded, otherwise throws an ApiError.
 * Uses `!= null` so legitimately falsy payloads (empty array, 0, false, "") are returned.
 * `failure` is the catalog message used when the server sends none.
 */
export function unwrap<T>(res: ApiResponse<T>, failure: ParseKeys, values?: Record<string, unknown>): T {
  if (res.success && res.data != null) {
    return res.data
  }
  throw new ApiError({
    message: serverFailure(res) || i18n.t(failure, values ?? {}),
    status: 0,
  })
}

// Only a failed envelope carries a failure sentence; a success envelope's
// message ("Fetched successfully") must never become an error.
function serverFailure(res: ApiResponse<unknown>): string | undefined {
  if (res.success) return undefined
  return res.message || (typeof res.error === 'string' ? res.error : undefined)
}

/**
 * Asserts a successful response for calls with no meaningful body (e.g. delete).
 */
export function assertSuccess(res: ApiResponse<unknown>, failure: ParseKeys): void {
  if (!res.success) {
    throw new ApiError({
      message: serverFailure(res) || i18n.t(failure),
      status: 0,
    })
  }
}
