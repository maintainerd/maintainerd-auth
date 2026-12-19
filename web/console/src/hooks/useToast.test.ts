import { describe, expect, it, vi } from 'vitest'
import { renderHook } from '@testing-library/react'
import { toast } from 'react-toastify'
import { describeFieldErrors, useToast } from './useToast'

describe('describeFieldErrors (UIX-004)', () => {
  it('labels field errors for a person, never by raw backend key', () => {
    const text = describeFieldErrors({ display_name: 'cannot be blank', redirect_uris: { 0: 'must be a valid URL' } })
    expect(text).toBe('Display name cannot be blank; Redirect uris must be a valid URL')
    expect(text).not.toMatch(/display_name|redirect_uris/)
  })

  it('flattens nested details to their leaf messages (UIX-244)', () => {
    const text = describeFieldErrors({
      document: { statement: { 0: { action: { 0: 'Statement action must be a non-empty name without spaces' } } } },
    })
    expect(text).toBe('Document › Statement › Action Statement action must be a non-empty name without spaces')
    expect(text).not.toContain('[object Object]')
  })

  it('numbers entries only when a list has several', () => {
    const text = describeFieldErrors({ document: { statement: { 0: { action: ['a'] }, 1: { resource: { 0: 'b', 1: 'c' } } } } })
    expect(text).toBe('Document › Statement 1 › Action a; Document › Statement 2 › Resource 1 b; Document › Statement 2 › Resource 2 c')
  })
})

vi.mock('react-toastify', () => ({ toast: { error: vi.fn(), success: vi.fn(), info: vi.fn(), warning: vi.fn() } }))

function apiError(details: unknown) {
  return Object.assign(new Error('Validation failed'), { responseData: { error: 'Validation failed', details } })
}

// `details` is already truthy in that branch, so the object check needs no
// null comparison (CodeQL js/comparison-between-incompatible-types).
describe('useToast object details', () => {
  it('shows labelled field errors', () => {
    const { result } = renderHook(() => useToast())
    result.current.showError(apiError({ display_name: 'cannot be blank' }))
    expect(toast.error).toHaveBeenCalledWith('Validation failed: Display name cannot be blank', expect.anything())
  })

  it('parses them as a validation error', () => {
    const { result } = renderHook(() => useToast())
    const parsed = result.current.parseError(apiError({ email: 'is invalid' }))
    expect(parsed).toMatchObject({ message: 'Validation failed', fieldErrors: { email: 'is invalid' }, isValidationError: true })
  })
})
