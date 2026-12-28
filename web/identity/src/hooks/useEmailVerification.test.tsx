import { describe, expect, it, vi } from 'vitest'
import type { ReactNode } from 'react'
import { act, renderHook } from '@testing-library/react'
import { QueryClientProvider } from '@tanstack/react-query'
import { createTestQueryClient } from '@/test/utils'
import { sendEmailVerification, verifyEmail } from '@/services/api/auth'
import { useResendEmailVerification, useVerifyEmail } from './useEmailVerification'

vi.mock('@/services/api/auth', () => ({
  verifyEmail: vi.fn().mockResolvedValue(undefined),
  sendEmailVerification: vi.fn().mockResolvedValue(undefined),
}))

function wrapper({ children }: { children: ReactNode }) {
  return <QueryClientProvider client={createTestQueryClient()}>{children}</QueryClientProvider>
}

describe('useEmailVerification', () => {
  it('verifies with the email and code', async () => {
    const { result } = renderHook(() => useVerifyEmail(), { wrapper })
    await act(() => result.current.mutateAsync({ email: 'a@b.c', otp: '123456' }))
    expect(verifyEmail).toHaveBeenCalledWith('a@b.c', '123456', undefined)
  })

  it('resends to the email', async () => {
    const { result } = renderHook(() => useResendEmailVerification(), { wrapper })
    await act(() => result.current.mutateAsync('a@b.c'))
    expect(sendEmailVerification).toHaveBeenCalledWith('a@b.c')
  })
})
