import { describe, expect, it, vi } from 'vitest'
import { renderHook } from '@testing-library/react'
import { toast } from 'react-toastify'
import i18n from '@/i18n'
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

describe('useToast copy sources', () => {
  const withDetail = (message: string, detail: string) => i18n.t('errors.withDetail', { message, detail })

  it('reads a string detail, a bare API error, a string and a plain object', () => {
    const { result } = renderHook(() => useToast())
    const { showError } = result.current
    vi.mocked(toast.error).mockClear()

    showError(apiError('the code expired'))
    showError(Object.assign(new Error('ignored'), { responseData: { error: 'Locked' } }))
    showError('Plain sentence')
    showError({ message: 'From an object' })
    showError(undefined, 'Could not revoke session')

    expect(vi.mocked(toast.error).mock.calls.map(([message]) => message)).toEqual([
      withDetail('Validation failed', 'the code expired'),
      'Locked',
      'Plain sentence',
      'From an object',
      'Could not revoke session',
    ])
  })

  it('parses a string detail, a bare API error, a string and the default', () => {
    const { result } = renderHook(() => useToast({ defaultErrorDescription: 'Fallback' }))
    const { parseError } = result.current
    expect(parseError(apiError('the code expired')).message).toBe(withDetail('Validation failed', 'the code expired'))
    expect(parseError({ responseData: { error: 'Locked' } })).toMatchObject({ message: 'Locked', isValidationError: false })
    expect(parseError('Plain sentence').message).toBe('Plain sentence')
    expect(parseError(null).message).toBe('Fallback')
  })

  it('joins a title and a description for the other kinds', () => {
    const { result } = renderHook(() => useToast())
    result.current.showSuccess('Saved')
    result.current.showInfo('Heads up', 'details')
    result.current.showWarning('Careful', 'details')
    expect(toast.success).toHaveBeenCalledWith('Saved')
    expect(toast.info).toHaveBeenCalledWith(withDetail('Heads up', 'details'))
    expect(toast.warning).toHaveBeenCalledWith(withDetail('Careful', 'details'))
  })
})
