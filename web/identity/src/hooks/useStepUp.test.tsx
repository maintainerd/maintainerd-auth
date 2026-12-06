import { describe, expect, it, vi, beforeEach } from 'vitest'
import type { ReactNode } from 'react'
import { act, renderHook } from '@testing-library/react'
import { QueryClientProvider } from '@tanstack/react-query'
import { createTestQueryClient } from '@/test/utils'
import * as mfa from '@/services/api/mfa'
import { requestStepUp } from '@/services/api/stepUp'
import { getAssertion } from '@/lib/webauthn'
import { useStepUpBridge, useVerifyStepUp } from './useStepUp'

vi.mock('@/services/api/mfa', () => ({
  issueStepUpChallenge: vi.fn(),
  sendStepUpSMS: vi.fn(),
  sendStepUpEmailOtp: vi.fn(),
  beginWebAuthnAuthentication: vi.fn().mockResolvedValue({ challenge: 'c' }),
  verifyStepUp: vi.fn().mockResolvedValue({ expires_in: 60, step_up_expires_in: 60 }),
}))

vi.mock('@/lib/webauthn', () => ({
  getAssertion: vi.fn().mockResolvedValue({ id: 'assertion' }),
}))

const wrapper = ({ children }: { children: ReactNode }) => (
  <QueryClientProvider client={createTestQueryClient()}>{children}</QueryClientProvider>
)

beforeEach(() => vi.clearAllMocks())

describe('useStepUpBridge', () => {
  it('opens on a step-up request and resolves it once verified', async () => {
    const { result } = renderHook(() => useStepUpBridge(), { wrapper })
    let pending!: Promise<void>
    act(() => { pending = requestStepUp() })
    expect(result.current.open).toBe(true)
    act(() => result.current.verified())
    await expect(pending).resolves.toBeUndefined()
  })

  it('rejects the request when cancelled', async () => {
    const { result } = renderHook(() => useStepUpBridge(), { wrapper })
    let pending!: Promise<void>
    act(() => { pending = requestStepUp() })
    act(() => result.current.cancel())
    await expect(pending).rejects.toThrow('Step-up authentication was cancelled')
  })

  it('unregisters on unmount', async () => {
    const { unmount } = renderHook(() => useStepUpBridge(), { wrapper })
    unmount()
    await expect(requestStepUp()).rejects.toThrow()
  })
})

describe('useVerifyStepUp', () => {
  it('verifies a typed code', async () => {
    const { result } = renderHook(() => useVerifyStepUp(), { wrapper })
    await act(() => result.current.mutateAsync({ challengeToken: 't1', method: 'totp', code: '123456' }))
    expect(mfa.verifyStepUp).toHaveBeenCalledWith('t1', 'totp', { code: '123456' })
    expect(mfa.beginWebAuthnAuthentication).not.toHaveBeenCalled()
  })

  it('runs the passkey ceremony for webauthn', async () => {
    const { result } = renderHook(() => useVerifyStepUp(), { wrapper })
    await act(() => result.current.mutateAsync({ challengeToken: 't1', method: 'webauthn', code: '' }))
    expect(getAssertion).toHaveBeenCalledWith({ challenge: 'c' })
    expect(mfa.verifyStepUp).toHaveBeenCalledWith('t1', 'webauthn', { assertion: { id: 'assertion' } })
  })
})
