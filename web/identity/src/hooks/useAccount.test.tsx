import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { ReactNode } from 'react'
import { act, renderHook, waitFor } from '@testing-library/react'
import { QueryClientProvider } from '@tanstack/react-query'
import { createTestQueryClient } from '@/test/utils'
import * as account from '@/services/api/account'
import { forgotPassword } from '@/services/api/auth'
import {
  accountKeys,
  useCancelAccountDeletion,
  useChangePassword,
  useChangeUsername,
  useConsents,
  useCreateProfile,
  useDeleteAccount,
  useDeleteProfile,
  useDeleteProfilePicture,
  useInitiateEmailChange,
  useProfiles,
  useRequestDataExport,
  useRevokeAllSessions,
  useRevokeOtherSessions,
  useRevokeSession,
  useRevokeTrustedDevice,
  useSendPasswordResetLink,
  useSendPhoneVerification,
  useSessions,
  useSetDefaultProfile,
  useTrustedDevices,
  useUpdateProfile,
  useUpdateUserSettings,
  useUploadProfilePicture,
  useUserSettings,
  useVerifyEmailChange,
  useVerifyPhone,
  useWithdrawConsent,
} from './useAccount'

vi.mock('@/services/api/account', async () => {
  const actual = await vi.importActual<typeof import('@/services/api/account')>('@/services/api/account')
  const stubbed = Object.fromEntries(
    Object.entries(actual).map(([name, value]) => [name, typeof value === 'function' ? vi.fn() : value]),
  )
  return stubbed
})
vi.mock('@/services/api/auth', () => ({ forgotPassword: vi.fn() }))

function setup() {
  const queryClient = createTestQueryClient()
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  )
  return { queryClient, wrapper }
}

describe('accountKeys', () => {
  it('keeps the literal keys other code shares', () => {
    expect(accountKeys.settings()).toEqual(['account', 'settings'])
    expect(accountKeys.consents()).toEqual(['account', 'consents'])
    expect(accountKeys.profiles()).toEqual(['account', 'profiles'])
    expect(accountKeys.sessions()).toEqual(['account', 'sessions'])
    expect(accountKeys.devices()).toEqual(['account', 'devices'])
    expect(accountKeys.identities()).toEqual(['account', 'identities'])
  })
})

describe('account queries', () => {
  beforeEach(() => vi.clearAllMocks())

  it('reads each list under its key', async () => {
    vi.mocked(account.fetchUserSettings).mockResolvedValue({ language: 'en' })
    vi.mocked(account.fetchConsents).mockResolvedValue([])
    vi.mocked(account.fetchSessions).mockResolvedValue([])
    vi.mocked(account.fetchTrustedDevices).mockResolvedValue([])
    vi.mocked(account.fetchProfiles).mockResolvedValue([])
    const { wrapper } = setup()
    const { result } = renderHook(() => ({
      settings: useUserSettings(),
      consents: useConsents(),
      sessions: useSessions(),
      devices: useTrustedDevices(),
      profiles: useProfiles(),
    }), { wrapper })

    await waitFor(() => expect(result.current.profiles.isSuccess).toBe(true))
    await waitFor(() => expect(result.current.settings.data).toEqual({ language: 'en' }))
    expect(result.current.consents.data).toEqual([])
    expect(result.current.sessions.data).toEqual([])
    expect(result.current.devices.data).toEqual([])
  })

  it('does not fetch profiles while disabled', () => {
    const { wrapper } = setup()
    renderHook(() => useProfiles({ enabled: false }), { wrapper })
    expect(account.fetchProfiles).not.toHaveBeenCalled()
  })
})

describe('account mutations', () => {
  beforeEach(() => vi.clearAllMocks())

  it('runs the caller onSuccess, then invalidates the list it changed', async () => {
    vi.mocked(account.withdrawConsent).mockResolvedValue(undefined)
    const { queryClient, wrapper } = setup()
    const invalidate = vi.spyOn(queryClient, 'invalidateQueries')
    const onSuccess = vi.fn(() => expect(invalidate).not.toHaveBeenCalled())
    const { result } = renderHook(() => useWithdrawConsent({ onSuccess }), { wrapper })

    await act(async () => {
      await result.current.mutateAsync('privacy_policy')
    })

    expect(account.withdrawConsent).toHaveBeenCalledWith('privacy_policy')
    expect(onSuccess).toHaveBeenCalledOnce()
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ['account', 'consents'] })
  })

  it('invalidates without caller options and leaves it alone on failure', async () => {
    vi.mocked(account.revokeSession).mockResolvedValue(undefined)
    vi.mocked(account.revokeTrustedDevice).mockRejectedValue(new Error('nope'))
    const { queryClient, wrapper } = setup()
    const invalidate = vi.spyOn(queryClient, 'invalidateQueries')
    const onError = vi.fn()
    const { result } = renderHook(() => ({
      session: useRevokeSession(),
      device: useRevokeTrustedDevice({ onError }),
    }), { wrapper })

    await act(async () => {
      await result.current.session.mutateAsync('s1')
      await result.current.device.mutateAsync('d1').catch(() => undefined)
    })

    expect(invalidate).toHaveBeenCalledTimes(1)
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ['account', 'sessions'] })
    expect(onError).toHaveBeenCalledOnce()
  })

  it('invalidates the list each list-changing mutation touches', async () => {
    const { queryClient, wrapper } = setup()
    const invalidate = vi.spyOn(queryClient, 'invalidateQueries')
    const { result } = renderHook(() => ({
      settings: useUpdateUserSettings(),
      others: useRevokeOtherSessions(),
      setDefault: useSetDefaultProfile(),
      deleteProfile: useDeleteProfile(),
    }), { wrapper })

    await act(async () => {
      await result.current.settings.mutateAsync({ language: 'fr' })
      await result.current.others.mutateAsync()
      await result.current.setDefault.mutateAsync('p1')
      await result.current.deleteProfile.mutateAsync('p2')
    })

    expect(account.updateUserSettings).toHaveBeenCalledWith({ language: 'fr' })
    expect(account.setDefaultProfile).toHaveBeenCalledWith('p1')
    expect(account.deleteProfile).toHaveBeenCalledWith('p2')
    expect(invalidate.mock.calls.map(([filters]) => filters?.queryKey)).toEqual([
      ['account', 'settings'],
      ['account', 'sessions'],
      ['account', 'profiles'],
      ['account', 'profiles'],
    ])
  })

  it('passes each service only its own arguments and never invalidates the rest', async () => {
    vi.mocked(account.createProfile).mockResolvedValue({ profile_id: 'p1', is_default: false, created_at: '' })
    vi.mocked(account.deleteAccount).mockResolvedValue({ scheduled_for: 'x', erased: false })
    vi.mocked(account.requestDataExport).mockResolvedValue({ message: 'ok' })
    vi.mocked(forgotPassword).mockResolvedValue({ success: true })
    const file = new File(['x'], 'a.png')
    const { queryClient, wrapper } = setup()
    const invalidate = vi.spyOn(queryClient, 'invalidateQueries')
    const { result } = renderHook(() => ({
      create: useCreateProfile(),
      update: useUpdateProfile(),
      upload: useUploadProfilePicture(),
      removePicture: useDeleteProfilePicture(),
      exportData: useRequestDataExport(),
      deleteAccount: useDeleteAccount(),
      cancelDeletion: useCancelAccountDeletion('tok'),
      revokeAll: useRevokeAllSessions(),
      username: useChangeUsername(),
      email: useInitiateEmailChange(),
      verifyEmail: useVerifyEmailChange(),
      password: useChangePassword(),
      reset: useSendPasswordResetLink('ada@example.com'),
      sendPhone: useSendPhoneVerification(),
      verifyPhone: useVerifyPhone(),
    }), { wrapper })

    await act(async () => {
      await result.current.create.mutateAsync({ first_name: 'Ada' })
      await result.current.update.mutateAsync({ uuid: 'p1', data: { first_name: 'Ada' } })
      await result.current.upload.mutateAsync({ uuid: 'p1', file })
      await result.current.removePicture.mutateAsync('p1')
      await result.current.exportData.mutateAsync()
      await result.current.deleteAccount.mutateAsync('pw')
      await result.current.cancelDeletion.mutateAsync()
      await result.current.revokeAll.mutateAsync()
      await result.current.username.mutateAsync({ username: 'ada', currentPassword: 'pw' })
      await result.current.email.mutateAsync({ newEmail: 'a@b.co', currentPassword: 'pw' })
      await result.current.verifyEmail.mutateAsync('123456')
      await result.current.password.mutateAsync({ currentPassword: 'old', newPassword: 'new' })
      await result.current.reset.mutateAsync()
      await result.current.sendPhone.mutateAsync('+15551234567')
      await result.current.verifyPhone.mutateAsync({ phone: '+15551234567', code: '123456' })
    })

    expect(account.createProfile).toHaveBeenCalledWith({ first_name: 'Ada' })
    expect(account.updateProfile).toHaveBeenCalledWith('p1', { first_name: 'Ada' })
    expect(account.uploadProfilePicture).toHaveBeenCalledWith('p1', file)
    expect(account.deleteProfilePicture).toHaveBeenCalledWith('p1')
    expect(account.requestDataExport).toHaveBeenCalledOnce()
    expect(account.deleteAccount).toHaveBeenCalledWith('pw')
    expect(account.cancelAccountDeletion).toHaveBeenCalledWith('tok')
    expect(account.revokeAllSessions).toHaveBeenCalledOnce()
    expect(account.changeUsername).toHaveBeenCalledWith('ada', 'pw')
    expect(account.initiateEmailChange).toHaveBeenCalledWith('a@b.co', 'pw')
    expect(account.verifyEmailChange).toHaveBeenCalledWith('123456')
    expect(account.changePassword).toHaveBeenCalledWith('old', 'new')
    expect(forgotPassword).toHaveBeenCalledWith({ email: 'ada@example.com' })
    expect(account.sendPhoneVerification).toHaveBeenCalledWith('+15551234567')
    expect(account.verifyPhone).toHaveBeenCalledWith('+15551234567', '123456')
    expect(invalidate).not.toHaveBeenCalled()
  })
})
