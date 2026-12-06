import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { ReactNode } from 'react'
import { act, renderHook, waitFor } from '@testing-library/react'
import { QueryClientProvider } from '@tanstack/react-query'
import { createTestQueryClient } from '@/test/utils'
import * as auth from '@/services/api/auth'
import { fetchOAuthConnections } from '@/services/api/oauth'
import { getAssertion } from '@/lib/webauthn'
import { useLoginConnections, useLoginMFA, useVerifyMagicLink } from './useLogin'

vi.mock('@/services/api/auth', () => ({
  verifyMagicLink: vi.fn(),
  fetchAccount: vi.fn(),
  beginMFALoginWebAuthn: vi.fn(),
  sendMFALoginSMS: vi.fn(),
  sendMFALoginEmailOtp: vi.fn(),
}))
vi.mock('@/services/api/oauth', () => ({ fetchOAuthConnections: vi.fn() }))
vi.mock('@/lib/webauthn', () => ({ getAssertion: vi.fn() }))

const completeMFALogin = vi.fn()
vi.mock('@/hooks/useAuth', () => ({ useAuth: () => ({ completeMFALogin }) }))

function wrapper({ children }: { children: ReactNode }) {
  return <QueryClientProvider client={createTestQueryClient()}>{children}</QueryClientProvider>
}

describe('useLoginConnections', () => {
  beforeEach(() => vi.clearAllMocks())

  it('reads the client options only when asked to and a client is known', async () => {
    vi.mocked(fetchOAuthConnections).mockResolvedValue({ connections: [] } as never)
    renderHook(() => useLoginConnections(undefined, true), { wrapper })
    renderHook(() => useLoginConnections('app', false), { wrapper })
    expect(fetchOAuthConnections).not.toHaveBeenCalled()

    const { result } = renderHook(() => useLoginConnections('app', true), { wrapper })
    await waitFor(() => expect(result.current.isSuccess).toBe(true))
    expect(fetchOAuthConnections).toHaveBeenCalledWith('app')
  })

  it('does not retry a failure', async () => {
    vi.mocked(fetchOAuthConnections).mockRejectedValue(new Error('down'))
    const { result } = renderHook(() => useLoginConnections('app', true), { wrapper })
    await waitFor(() => expect(result.current.isError).toBe(true))
    expect(fetchOAuthConnections).toHaveBeenCalledTimes(1)
  })
})

describe('useVerifyMagicLink', () => {
  beforeEach(() => vi.clearAllMocks())

  it('reads the issued session after a link that needs no MFA', async () => {
    vi.mocked(auth.verifyMagicLink).mockResolvedValue({ success: true, data: {} })
    vi.mocked(auth.fetchAccount).mockResolvedValue({ user_id: 'u-1' } as never)
    const { result } = renderHook(() => useVerifyMagicLink(), { wrapper })

    let outcome: Awaited<ReturnType<typeof result.current.mutateAsync>> | undefined
    await act(async () => { outcome = await result.current.mutateAsync('token=t') })

    expect(auth.verifyMagicLink).toHaveBeenCalledWith('token=t')
    expect(outcome?.account).toEqual({ user_id: 'u-1' })
  })

  it('does not read a session while MFA is still owed', async () => {
    vi.mocked(auth.verifyMagicLink).mockResolvedValue({ success: true, data: { mfa_required: true, mfa_challenge_token: 'ch' } })
    const { result } = renderHook(() => useVerifyMagicLink(), { wrapper })

    let outcome: Awaited<ReturnType<typeof result.current.mutateAsync>> | undefined
    await act(async () => { outcome = await result.current.mutateAsync('token=t') })

    expect(auth.fetchAccount).not.toHaveBeenCalled()
    expect(outcome?.account).toBeUndefined()
    expect(outcome?.response.data?.mfa_challenge_token).toBe('ch')
  })
})

describe('useLoginMFA', () => {
  beforeEach(() => vi.clearAllMocks())

  it('sends codes for the challenge with its context', async () => {
    const { result } = renderHook(() => useLoginMFA('ch', { tenantId: 'acme' }), { wrapper })
    await act(async () => {
      await result.current.sendSMS.mutateAsync()
      await result.current.sendEmailOtp.mutateAsync()
    })
    expect(auth.sendMFALoginSMS).toHaveBeenCalledWith('ch', { tenantId: 'acme', clientId: undefined })
    expect(auth.sendMFALoginEmailOtp).toHaveBeenCalledWith('ch', { tenantId: 'acme', clientId: undefined })
  })

  it('verifies a passkey with an assertion, not a code', async () => {
    vi.mocked(auth.beginMFALoginWebAuthn).mockResolvedValue({ publicKey: {} } as never)
    vi.mocked(getAssertion).mockResolvedValue({ id: 'cred' } as never)
    completeMFALogin.mockResolvedValue({ account: null })
    const { result } = renderHook(() => useLoginMFA('ch', { clientId: 'app' }), { wrapper })

    await act(async () => { await result.current.verify.mutateAsync({ method: 'webauthn', code: '', rememberDevice: true }) })

    expect(auth.beginMFALoginWebAuthn).toHaveBeenCalledWith('ch', { tenantId: undefined, clientId: 'app' })
    expect(completeMFALogin).toHaveBeenCalledWith('ch', 'webauthn', { assertion: { id: 'cred' } }, undefined, 'app', true)
  })

  it('verifies a code method with the extracted code', async () => {
    completeMFALogin.mockResolvedValue({ account: null })
    const { result } = renderHook(() => useLoginMFA('ch', {}), { wrapper })

    await act(async () => { await result.current.verify.mutateAsync({ method: 'totp', code: '123456', rememberDevice: false }) })

    expect(auth.beginMFALoginWebAuthn).not.toHaveBeenCalled()
    expect(completeMFALogin).toHaveBeenCalledWith('ch', 'totp', { code: '123456' }, undefined, undefined, false)
  })
})
