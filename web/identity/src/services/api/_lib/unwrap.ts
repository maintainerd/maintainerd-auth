/**
 * Response unwrapping helpers
 *
 * Every backend response is an `ApiResponse<T>` envelope (`{ success, data, message }`).
 * These helpers centralize the "return data or throw" logic that was previously
 * copy-pasted into every service function.
 */

import i18n from '@/i18n'
import type { en } from '@/i18n/locales/en'
import { ApiError } from '../client'
import type { ApiResponse } from '../types'

/** What the call was doing, named by its "Failed to …" message in the catalog. */
export type ApiAction = keyof typeof en.components.api.failedTo

function failedTo(action: ApiAction): string {
  return i18n.t(`components.api.failedTo.${action}`)
}

/**
 * Returns `res.data` when the call succeeded, otherwise throws an ApiError.
 * Uses `!= null` so legitimately falsy payloads (empty array, 0, false, "") are returned.
 */
export function unwrap<T>(res: ApiResponse<T>, action: ApiAction): T {
  if (res.success && res.data != null) {
    return res.data
  }
  throw new ApiError({
    message: res.message || failedTo(action),
    status: 0,
  })
}

/**
 * Asserts a successful response for calls with no meaningful body (e.g. delete).
 */
export function assertSuccess(res: ApiResponse<unknown>, action: ApiAction): void {
  if (!res.success) {
    throw new ApiError({
      message: res.message || failedTo(action),
      status: 0,
    })
  }
}
