import { describe, it, expect } from 'vitest'
import { unwrap, assertSuccess } from './unwrap'
import { ApiError } from '../client'
import type { ApiResponse } from '../types'

describe('unwrap', () => {
  it('returns data on success', () => {
    expect(unwrap({ success: true, data: 42 } as ApiResponse<number>, 'checkPassword')).toBe(42)
  })

  it('returns falsy-but-valid payloads (empty array, 0)', () => {
    expect(unwrap({ success: true, data: [] } as ApiResponse<unknown[]>, 'checkPassword')).toEqual([])
    expect(unwrap({ success: true, data: 0 } as ApiResponse<number>, 'checkPassword')).toBe(0)
  })

  it('throws ApiError with the server message on a failed envelope', () => {
    const res: ApiResponse<number> = { success: false, message: 'boom' }
    expect(() => unwrap(res, 'checkPassword')).toThrow(ApiError)
    expect(() => unwrap(res, 'checkPassword')).toThrow('boom')
  })

  it('falls back to a string error field on a failed envelope', () => {
    expect(() => unwrap({ success: false, error: 'Unknown domain' } as ApiResponse<number>, 'checkPassword')).toThrow('Unknown domain')
  })

  it('ignores a structured error field', () => {
    expect(() => unwrap({ success: false, error: { field: 'x' } } as ApiResponse<number>, 'checkPassword')).toThrow('Failed to check password')
  })

  it("uses the action's copy when a success envelope has no data, never its success message", () => {
    expect(() => unwrap({ success: true } as ApiResponse<number>, 'checkPassword')).toThrow('Failed to check password')
    expect(() => unwrap({ success: true, message: 'Fetched successfully' } as ApiResponse<number>, 'checkPassword')).toThrow('Failed to check password')
  })

  it('accepts a full catalog key for copy outside failedTo', () => {
    expect(() => unwrap({ success: false } as ApiResponse<number>, 'components.api.tenantBootstrapFailed')).toThrow('Failed to bootstrap tenant from domain')
  })

  it('throws with status 0: the HTTP call itself succeeded', () => {
    try {
      unwrap({ success: false } as ApiResponse<number>, 'checkPassword')
    } catch (err) {
      expect(err).toBeInstanceOf(ApiError)
      expect((err as ApiError).status).toBe(0)
    }
    expect.assertions(2)
  })
})

describe('assertSuccess', () => {
  it('does not throw on success', () => {
    expect(() => assertSuccess({ success: true }, 'disableTOTP')).not.toThrow()
  })

  it('throws ApiError with the server message on failure', () => {
    expect(() => assertSuccess({ success: false, message: 'nope' }, 'disableTOTP')).toThrow('nope')
  })

  it('falls back to a string error field, then the copy', () => {
    expect(() => assertSuccess({ success: false, error: 'Mailbox unknown' }, 'components.api.sendSignInLinkFailed')).toThrow('Mailbox unknown')
    expect(() => assertSuccess({ success: false }, 'components.api.sendSignInLinkFailed')).toThrow('Failed to send sign-in link')
    expect(() => assertSuccess({ success: false }, 'disableTOTP')).toThrow('Failed to disable TOTP')
  })
})
