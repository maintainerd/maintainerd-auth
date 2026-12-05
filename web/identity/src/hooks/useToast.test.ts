import { describe, expect, it, vi } from 'vitest'
import { renderHook } from '@testing-library/react'
import { toast } from 'react-toastify'
import { useToast } from './useToast'

vi.mock('react-toastify', () => ({ toast: { error: vi.fn(), success: vi.fn(), info: vi.fn(), warning: vi.fn() } }))

function apiError(details: unknown) {
  return Object.assign(new Error('Validation failed'), { responseData: { error: 'Validation failed', details } })
}

// `details` is already truthy in that branch, so the object check needs no
// null comparison (CodeQL js/comparison-between-incompatible-types).
describe('useToast object details', () => {
  it('shows the field sentences only', () => {
    const { result } = renderHook(() => useToast())
    result.current.showError(apiError({ password: 'is too short' }))
    expect(toast.error).toHaveBeenCalledWith('is too short')
  })

  it('parses them as a validation error', () => {
    const { result } = renderHook(() => useToast())
    const parsed = result.current.parseError(apiError({ email: 'is invalid' }))
    expect(parsed).toMatchObject({ message: 'Validation failed', fieldErrors: { email: 'is invalid' }, isValidationError: true })
  })
})
