import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import type { ReactNode } from 'react'
import { act, renderHook, waitFor } from '@testing-library/react'
import { QueryClientProvider } from '@tanstack/react-query'
import { createTestQueryClient } from '@/test/utils'
import * as mfa from '@/services/api/mfa'
import {
  mfaKeys,
  useMfaStatus,
  useBeginSmsEnrollment,
  useVerifySmsEnrollment,
  useDisableSms,
  useBeginEmailOtpEnrollment,
  useVerifyEmailOtpEnrollment,
  useDisableEmailOtp,
  useRegisterPasskey,
  useDeletePasskey,
  useRecoverWithBackupCode,
} from './useMfa'

vi.mock('@/services/api/mfa', () => ({
  fetchMFAStatus: vi.fn().mockResolvedValue({ is_totp_enabled: true }),
  beginSMSEnrollment: vi.fn().mockResolvedValue(undefined),
  verifySMSEnrollment: vi.fn().mockResolvedValue(undefined),
  disableSMS: vi.fn().mockResolvedValue(undefined),
  beginEmailOtpEnrollment: vi.fn().mockResolvedValue(undefined),
  verifyEmailOtpEnrollment: vi.fn().mockResolvedValue(undefined),
  disableEmailOtp: vi.fn().mockResolvedValue(undefined),
  beginWebAuthnRegistration: vi.fn().mockResolvedValue({
    publicKey: {
      rp: { name: 'Acme', id: 'acme.test' },
      user: { name: 'ada', displayName: 'Ada', id: 'dXNlcg' },
      challenge: 'Y2hhbGxlbmdl',
      pubKeyCredParams: [{ type: 'public-key', alg: -7 }],
      timeout: 60000,
    },
  }),
  finishWebAuthnRegistration: vi.fn().mockResolvedValue({ name: 'Laptop' }),
  deleteWebAuthnCredential: vi.fn().mockResolvedValue(undefined),
  recoverWithBackupCode: vi.fn().mockResolvedValue(undefined),
  beginTOTPEnrollment: vi.fn(),
  finishTOTPEnrollment: vi.fn(),
  disableTOTP: vi.fn(),
  regenerateBackupCodes: vi.fn(),
  resetAllMFA: vi.fn(),
}))

vi.mock('@/lib/webauthn', () => ({
  base64urlToBuffer: () => new ArrayBuffer(4),
  serializeCredential: () => ({ id: 'cred-1' }),
}))

function setup() {
  const queryClient = createTestQueryClient()
  const invalidate = vi.spyOn(queryClient, 'invalidateQueries')
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  )
  return { queryClient, invalidate, wrapper }
}

const createCredential = vi.fn()

beforeEach(() => {
  vi.clearAllMocks()
  Object.defineProperty(navigator, 'credentials', { value: { create: createCredential }, configurable: true })
})

afterEach(() => {
  Reflect.deleteProperty(navigator, 'credentials')
})

describe('useMfaStatus', () => {
  it('reads the status under the shared ["mfa", "status"] key', async () => {
    const { wrapper, queryClient } = setup()
    const { result } = renderHook(() => useMfaStatus({ retry: false }), { wrapper })
    await waitFor(() => expect(result.current.isSuccess).toBe(true))
    expect(mfaKeys.status()).toEqual(['mfa', 'status'])
    expect(queryClient.getQueryData(['mfa', 'status'])).toEqual({ is_totp_enabled: true })
  })

  it('does not fetch while disabled', () => {
    const { wrapper } = setup()
    renderHook(() => useMfaStatus({ enabled: false }), { wrapper })
    expect(mfa.fetchMFAStatus).not.toHaveBeenCalled()
  })
})

describe('enrolment mutations', () => {
  it('sends codes without touching the status', async () => {
    const { wrapper, invalidate } = setup()
    const sms = renderHook(() => useBeginSmsEnrollment(), { wrapper })
    const email = renderHook(() => useBeginEmailOtpEnrollment(), { wrapper })
    await act(() => sms.result.current.mutateAsync('+15550100'))
    await act(() => email.result.current.mutateAsync('ada@example.com'))
    expect(mfa.beginSMSEnrollment).toHaveBeenCalledWith('+15550100')
    expect(mfa.beginEmailOtpEnrollment).toHaveBeenCalledWith('ada@example.com')
    expect(invalidate).not.toHaveBeenCalled()
  })

  it('refreshes the status, then runs the caller onSuccess, on every factor change', async () => {
    const { wrapper, invalidate } = setup()
    const onSuccess = vi.fn()
    const { result } = renderHook(
      () => ({
        verifySms: useVerifySmsEnrollment({ onSuccess }),
        disableSms: useDisableSms({ onSuccess }),
        verifyEmail: useVerifyEmailOtpEnrollment({ onSuccess }),
        disableEmail: useDisableEmailOtp({ onSuccess }),
        deleteKey: useDeletePasskey({ onSuccess }),
      }),
      { wrapper },
    )
    await act(() => result.current.verifySms.mutateAsync({ phone: '+1', code: '123456' }))
    await act(() => result.current.disableSms.mutateAsync())
    await act(() => result.current.verifyEmail.mutateAsync({ email: 'a@b.c', code: '654321' }))
    await act(() => result.current.disableEmail.mutateAsync())
    await act(() => result.current.deleteKey.mutateAsync('cred-uuid'))

    expect(mfa.verifySMSEnrollment).toHaveBeenCalledWith('+1', '123456')
    expect(mfa.verifyEmailOtpEnrollment).toHaveBeenCalledWith('a@b.c', '654321')
    expect(mfa.deleteWebAuthnCredential).toHaveBeenCalledWith('cred-uuid')
    expect(invalidate).toHaveBeenCalledTimes(5)
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ['mfa', 'status'] })
    expect(onSuccess).toHaveBeenCalledTimes(5)
  })
})

describe('useRegisterPasskey', () => {
  it('registers the created credential under the given name', async () => {
    createCredential.mockResolvedValue({})
    const { wrapper, invalidate } = setup()
    const { result } = renderHook(() => useRegisterPasskey(), { wrapper })
    await act(() => result.current.mutateAsync('Laptop'))
    expect(mfa.finishWebAuthnRegistration).toHaveBeenCalledWith('Laptop', { id: 'cred-1' })
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ['mfa', 'status'] })
  })

  it.each([
    ['the browser returns no credential', () => createCredential.mockResolvedValue(null)],
    ['the user dismisses the prompt', () => createCredential.mockRejectedValue(new DOMException('no', 'NotAllowedError'))],
  ])('reports a cancellation when %s', async (_, arrange) => {
    arrange()
    const { wrapper } = setup()
    const { result } = renderHook(() => useRegisterPasskey(), { wrapper })
    await expect(act(() => result.current.mutateAsync('Laptop'))).rejects.toThrow('Passkey registration was cancelled')
    expect(mfa.finishWebAuthnRegistration).not.toHaveBeenCalled()
  })

  it('passes other failures through unchanged', async () => {
    createCredential.mockRejectedValue(new Error('boom'))
    const { wrapper } = setup()
    const { result } = renderHook(() => useRegisterPasskey(), { wrapper })
    await expect(act(() => result.current.mutateAsync('Laptop'))).rejects.toThrow('boom')
  })
})

describe('useRecoverWithBackupCode', () => {
  it('posts the recovery request', async () => {
    const { wrapper } = setup()
    const { result } = renderHook(() => useRecoverWithBackupCode(), { wrapper })
    const req = { email: 'a@b.c', password: 'pw', code: 'ABCD', client_id: 'app' }
    await act(() => result.current.mutateAsync(req))
    expect(mfa.recoverWithBackupCode).toHaveBeenCalledWith(req)
  })
})
