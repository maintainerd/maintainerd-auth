/**
 * Account Hooks
 * The signed-in user's self-service data: profiles, preferences, consents,
 * sessions, trusted devices, data export, deletion and credential changes.
 */

import { useMutation, useQuery, useQueryClient, type QueryKey, type UseMutationOptions } from '@tanstack/react-query'
import {
  cancelAccountDeletion,
  changePassword,
  changeUsername,
  createProfile,
  deleteAccount,
  deleteProfile,
  deleteProfilePicture,
  fetchConsents,
  fetchProfiles,
  fetchSessions,
  fetchTrustedDevices,
  fetchUserSettings,
  initiateEmailChange,
  requestDataExport,
  revokeAllSessions,
  revokeOtherSessions,
  revokeSession,
  revokeTrustedDevice,
  sendPhoneVerification,
  setDefaultProfile,
  updateProfile,
  updateUserSettings,
  uploadProfilePicture,
  verifyEmailChange,
  verifyPhone,
  withdrawConsent,
  type AccountDeletionResult,
  type ChangePasswordResult,
  type ConsentType,
  type ProfileRequest,
  type UserProfile,
  type UserSettings,
} from '@/services/api/account'
import { forgotPassword } from '@/services/api/auth'
import type { ForgotPasswordResponse } from '@/services/api/auth/types'

/**
 * Query key factory for the account. `['account', 'settings']` is shared with
 * useLocaleSync, so a saved language applies at once.
 */
export const accountKeys = {
  all: ['account'] as const,
  settings: () => [...accountKeys.all, 'settings'] as const,
  consents: () => [...accountKeys.all, 'consents'] as const,
  profiles: () => [...accountKeys.all, 'profiles'] as const,
  sessions: () => [...accountKeys.all, 'sessions'] as const,
  devices: () => [...accountKeys.all, 'devices'] as const,
  identities: () => [...accountKeys.all, 'identities'] as const,
}

/** Mutation options a page supplies for its own feedback and navigation. */
export type MutationOptions<TData, TVariables = void> = Omit<UseMutationOptions<TData, Error, TVariables>, 'mutationFn'>

/**
 * Runs the caller's onSuccess, then marks `key` stale. The invalidation is not
 * awaited, so the mutation settles as soon as the caller's onSuccess does.
 */
export function useInvalidatingMutation<TData, TVariables>(
  key: QueryKey,
  mutationFn: (variables: TVariables) => Promise<TData>,
  options?: MutationOptions<TData, TVariables>,
) {
  const queryClient = useQueryClient()
  return useMutation({
    ...options,
    mutationFn,
    onSuccess: (...args) => {
      const result = options?.onSuccess?.(...args)
      void queryClient.invalidateQueries({ queryKey: key })
      return result
    },
  })
}

// ---------------------------------------------------------------------------
// Preferences
// ---------------------------------------------------------------------------

export function useUserSettings() {
  return useQuery({ queryKey: accountKeys.settings(), queryFn: fetchUserSettings })
}

export function useUpdateUserSettings(options?: MutationOptions<void, UserSettings>) {
  return useInvalidatingMutation(accountKeys.settings(), (data: UserSettings) => updateUserSettings(data), options)
}

// ---------------------------------------------------------------------------
// Consents and data export
// ---------------------------------------------------------------------------

export function useConsents() {
  return useQuery({ queryKey: accountKeys.consents(), queryFn: fetchConsents })
}

export function useWithdrawConsent(options?: MutationOptions<void, ConsentType>) {
  return useInvalidatingMutation(accountKeys.consents(), (type: ConsentType) => withdrawConsent(type), options)
}

export function useRequestDataExport(options?: MutationOptions<{ download_url?: string; message?: string }>) {
  return useMutation({ ...options, mutationFn: requestDataExport })
}

// ---------------------------------------------------------------------------
// Account deletion
// ---------------------------------------------------------------------------

export function useDeleteAccount(options?: MutationOptions<AccountDeletionResult, string>) {
  return useMutation({ ...options, mutationFn: (currentPassword: string) => deleteAccount(currentPassword) })
}

export function useCancelAccountDeletion(token: string) {
  return useMutation({ mutationFn: () => cancelAccountDeletion(token) })
}

// ---------------------------------------------------------------------------
// Sessions and trusted devices
// ---------------------------------------------------------------------------

export function useSessions() {
  return useQuery({ queryKey: accountKeys.sessions(), queryFn: fetchSessions })
}

export function useRevokeSession(options?: MutationOptions<void, string>) {
  return useInvalidatingMutation(accountKeys.sessions(), (uuid: string) => revokeSession(uuid), options)
}

/** Ends every session, this browser's included; the caller signs out locally. */
export function useRevokeAllSessions(options?: MutationOptions<void>) {
  return useMutation({ ...options, mutationFn: revokeAllSessions })
}

export function useRevokeOtherSessions(options?: MutationOptions<void>) {
  return useInvalidatingMutation(accountKeys.sessions(), revokeOtherSessions, options)
}

export function useTrustedDevices() {
  return useQuery({ queryKey: accountKeys.devices(), queryFn: fetchTrustedDevices })
}

export function useRevokeTrustedDevice(options?: MutationOptions<void, string>) {
  return useInvalidatingMutation(accountKeys.devices(), (uuid: string) => revokeTrustedDevice(uuid), options)
}

// ---------------------------------------------------------------------------
// Profiles
// ---------------------------------------------------------------------------

export function useProfiles(options?: { enabled?: boolean }) {
  return useQuery({ queryKey: accountKeys.profiles(), queryFn: fetchProfiles, enabled: options?.enabled })
}

export function useSetDefaultProfile(options?: MutationOptions<UserProfile, string>) {
  return useInvalidatingMutation(accountKeys.profiles(), (uuid: string) => setDefaultProfile(uuid), options)
}

export function useDeleteProfile(options?: MutationOptions<void, string>) {
  return useInvalidatingMutation(accountKeys.profiles(), (uuid: string) => deleteProfile(uuid), options)
}

// Create, update and the avatar calls do not invalidate: the form saves the
// profile and its avatar as one step and refreshes the list once at the end.
export function useCreateProfile() {
  return useMutation({ mutationFn: (data: ProfileRequest) => createProfile(data) })
}

export function useUpdateProfile() {
  return useMutation({
    mutationFn: ({ uuid, data }: { uuid: string; data: ProfileRequest }) => updateProfile(uuid, data),
  })
}

export function useUploadProfilePicture() {
  return useMutation({
    mutationFn: ({ uuid, file }: { uuid: string; file: File }) => uploadProfilePicture(uuid, file),
  })
}

export function useDeleteProfilePicture() {
  return useMutation({ mutationFn: (uuid: string) => deleteProfilePicture(uuid) })
}

// ---------------------------------------------------------------------------
// Credentials
// ---------------------------------------------------------------------------

export function useChangeUsername(options?: MutationOptions<void, { username: string; currentPassword: string }>) {
  return useMutation({
    ...options,
    mutationFn: ({ username, currentPassword }) => changeUsername(username, currentPassword),
  })
}

export function useInitiateEmailChange(options?: MutationOptions<void, { newEmail: string; currentPassword: string }>) {
  return useMutation({
    ...options,
    mutationFn: ({ newEmail, currentPassword }) => initiateEmailChange(newEmail, currentPassword),
  })
}

export function useVerifyEmailChange(options?: MutationOptions<void, string>) {
  return useMutation({ ...options, mutationFn: (otp: string) => verifyEmailChange(otp) })
}

export function useChangePassword(
  options?: MutationOptions<ChangePasswordResult, { currentPassword: string; newPassword: string }>,
) {
  return useMutation({
    ...options,
    mutationFn: ({ currentPassword, newPassword }) => changePassword(currentPassword, newPassword),
  })
}

/** Emails a reset link to the signed-in account's own address. */
export function useSendPasswordResetLink(email: string, options?: MutationOptions<ForgotPasswordResponse>) {
  return useMutation({ ...options, mutationFn: () => forgotPassword({ email }) })
}

// ---------------------------------------------------------------------------
// Phone verification
// ---------------------------------------------------------------------------

export function useSendPhoneVerification(options?: MutationOptions<void, string>) {
  return useMutation({ ...options, mutationFn: (phone: string) => sendPhoneVerification(phone) })
}

export function useVerifyPhone(options?: MutationOptions<void, { phone: string; code: string }>) {
  return useMutation({ ...options, mutationFn: ({ phone, code }) => verifyPhone(phone, code) })
}
