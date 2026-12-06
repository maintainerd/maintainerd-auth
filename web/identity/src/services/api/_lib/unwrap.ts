/**
 * Response unwrapping helpers
 *
 * Every backend response is an `ApiResponse<T>` envelope (`{ success, data, message }`).
 * These helpers centralize the "return data or throw" logic that was previously
 * copy-pasted into every service function.
 */

import type { ParseKeys } from 'i18next'
import i18n from '@/i18n'
import type { en } from '@/i18n/locales/en'
import { ApiError } from '../client'
import type { ApiResponse } from '../types'

/** What the call was doing, named by its "Failed to …" message in the catalog. */
export type ApiAction = keyof typeof en.components.api.failedTo

/** A `failedTo` action, or a full catalog key for copy that lives outside it. */
type Failure = ApiAction | ParseKeys

function failureCopy(failure: Failure): string {
  // Full catalog keys are dotted paths; failedTo actions are bare names.
  return failure.includes('.')
    ? i18n.t(failure as ParseKeys)
    : i18n.t(`components.api.failedTo.${failure as ApiAction}`)
}

// The server's own sentence counts only for a failed envelope; a success
// envelope's message describes the success, not what went wrong.
function failureMessage(res: ApiResponse<unknown>, failure: Failure): string {
  const serverText = res.success ? undefined : (res.message || (typeof res.error === 'string' ? res.error : undefined))
  return serverText || failureCopy(failure)
}

/**
 * Returns `res.data` when the call succeeded, otherwise throws an ApiError.
 * Uses `!= null` so legitimately falsy payloads (empty array, 0, false, "") are returned.
 */
export function unwrap<T>(res: ApiResponse<T>, failure: Failure): T {
  if (res.success && res.data != null) {
    return res.data
  }
  throw new ApiError({ message: failureMessage(res, failure), status: 0 })
}

/**
 * Asserts a successful response for calls with no meaningful body (e.g. delete).
 */
export function assertSuccess(res: ApiResponse<unknown>, failure: Failure): void {
  if (!res.success) {
    throw new ApiError({ message: failureMessage(res, failure), status: 0 })
  }
}
