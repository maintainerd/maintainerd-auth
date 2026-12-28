/**
 * User API Service
 *
 * Standard CRUD goes through the shared resource factory; the bespoke endpoints
 * (status, roles, identities, profiles, verification) compose the same
 * unwrap/buildQuery helpers so the whole service is consistent.
 */

import { get, post, put, patch, deleteRequest } from '../client'
import { createResourceApi } from '../_lib/resource'
import { unwrap, assertSuccess } from '../_lib/unwrap'
import { buildQuery } from '../_lib/query'
import { API_ENDPOINTS } from '../config'
import type { ApiResponse } from '../types'
import type {
  UserListResponse,
  UserQueryParams,
  User,
  CreateUserRequest,
  UpdateUserRequest,
  UpdateUserStatusRequest,
  UserRolesQueryParams,
  UserRolesResponse,
  UserIdentitiesQueryParams,
  UserIdentitiesResponse,
  UserProfilesQueryParams,
  UserProfilesResponse,
  CreateUserProfileRequest,
  UpdateUserProfileRequest,
  UserProfile,
  UserActivityQueryParams,
  UserActivityResponse,
  UserSession,
  UserMFAResponse,
  UserConsent,
  TrustedDevice,
  ErasureRequest,
} from './types'

const userApi = createResourceApi<User, CreateUserRequest, UpdateUserRequest, UserListResponse>(
  API_ENDPOINTS.USER,
  {
    list: 'components.services.failed.fetchUsers',
    getById: 'components.services.failed.fetchUser',
    create: 'components.services.failed.createUser',
    update: 'components.services.failed.updateUser',
    remove: 'components.services.failed.deleteUser',
  },
)

// ── Standard CRUD ───────────────────────────────────────────────────────────
export const fetchUsers = (params?: UserQueryParams): Promise<UserListResponse> =>
  userApi.list(params as Record<string, unknown> | undefined)
export const fetchUserById = (userId: string): Promise<User> => userApi.getById(userId)
export const createUser = (data: CreateUserRequest): Promise<User> => userApi.create(data)
export const updateUser = (userId: string, data: UpdateUserRequest): Promise<User> =>
  userApi.update(userId, data)
export const deleteUser = (userId: string): Promise<void> => userApi.remove(userId)

// ── Bespoke endpoints ─────────────────────────────────────────────────────────
const base = API_ENDPOINTS.USER

export const updateUserStatus = (userId: string, data: UpdateUserStatusRequest): Promise<User> =>
  patch<ApiResponse<User>>(`${base}/${userId}/status`, data).then((r) => unwrap(r, 'components.services.failed.updateUserStatus'))

export const fetchUserRoles = (userId: string, params?: UserRolesQueryParams): Promise<UserRolesResponse> =>
  get<ApiResponse<UserRolesResponse>>(`${base}/${userId}/roles${buildQuery(params as Record<string, unknown>)}`).then(
    (r) => unwrap(r, 'components.services.failed.fetchUserRoles'),
  )

export const fetchUserIdentities = (
  userId: string,
  params?: UserIdentitiesQueryParams,
): Promise<UserIdentitiesResponse> =>
  get<ApiResponse<UserIdentitiesResponse>>(
    `${base}/${userId}/identities${buildQuery(params as Record<string, unknown>)}`,
  ).then((r) => unwrap(r, 'components.services.failed.fetchUserIdentities'))

export const assignUserRoles = (userId: string, data: { role_ids: string[] }): Promise<void> =>
  post<ApiResponse<void>>(`${base}/${userId}/roles`, data).then((r) => assertSuccess(r, 'components.services.failed.assignRolesToUser'))

export const removeUserRole = (userId: string, roleId: string): Promise<void> =>
  deleteRequest<ApiResponse<void>>(`${base}/${userId}/roles/${roleId}`).then((r) =>
    assertSuccess(r, 'components.services.failed.removeRoleFromUser'),
  )

export const fetchUserProfiles = (
  userId: string,
  params?: UserProfilesQueryParams,
): Promise<UserProfilesResponse> =>
  get<ApiResponse<UserProfilesResponse>>(
    `${base}/${userId}/profiles${buildQuery(params as Record<string, unknown>)}`,
  ).then((r) => unwrap(r, 'components.services.failed.fetchUserProfiles'))

export const createUserProfile = (userId: string, data: CreateUserProfileRequest): Promise<UserProfile> =>
  post<ApiResponse<UserProfile>>(`${base}/${userId}/profiles`, data).then((r) => unwrap(r, 'components.services.failed.createUserProfile'))

export const updateUserProfile = (
  userId: string,
  profileId: string,
  data: UpdateUserProfileRequest,
): Promise<UserProfile> =>
  put<ApiResponse<UserProfile>>(`${base}/${userId}/profiles/${profileId}`, data).then((r) =>
    unwrap(r, 'components.services.failed.updateUserProfile'),
  )

export const deleteUserProfile = (userId: string, profileId: string): Promise<void> =>
  deleteRequest<ApiResponse<void>>(`${base}/${userId}/profiles/${profileId}`).then((r) =>
    assertSuccess(r, 'components.services.failed.deleteUserProfile'),
  )

export const setUserProfileAsDefault = (userId: string, profileId: string): Promise<UserProfile> =>
  put<ApiResponse<UserProfile>>(`${base}/${userId}/profiles/${profileId}/set-default`, {}).then((r) =>
    unwrap(r, 'components.services.failed.setProfileAsDefault'),
  )

export const verifyUserEmail = (userId: string): Promise<User> =>
  patch<ApiResponse<User>>(`${base}/${userId}/verify-email`).then((r) => unwrap(r, 'components.services.failed.verifyEmail'))

export const verifyUserPhone = (userId: string): Promise<User> =>
  patch<ApiResponse<User>>(`${base}/${userId}/verify-phone`).then((r) => unwrap(r, 'components.services.failed.verifyPhone'))

// Admin action: reset a user's MFA enrollment (POST /mfa/admin/users/{uuid}/reset).
// Requires the "user:mfa:reset" permission + step-up; clears every factor at once.
export const resetUserMfa = (userId: string): Promise<void> =>
  post<ApiResponse<void>>(`/mfa/admin/users/${userId}/reset`).then((r) => assertSuccess(r, 'components.services.failed.resetMFA'))

// The individual MFA factors an admin can reset for a user.
export type UserMfaMethod = 'totp' | 'sms' | 'email_otp' | 'webauthn' | 'backup_code'

// Admin action: reset a single MFA factor for a user
// (POST /mfa/admin/users/{uuid}/reset/{method}). Same permission + step-up as the
// full reset, but leaves the user's other factors intact.
export const resetUserMfaMethod = (userId: string, method: UserMfaMethod): Promise<void> =>
  post<ApiResponse<void>>(`/mfa/admin/users/${userId}/reset/${method}`).then((r) =>
    assertSuccess(r, 'components.services.failed.resetMFAMethod'),
  )

// Activity: the auth-events recorded against this user (read-only audit trail).
export const fetchUserActivity = (userId: string, params?: UserActivityQueryParams): Promise<UserActivityResponse> =>
  get<ApiResponse<UserActivityResponse>>(
    `${API_ENDPOINTS.AUTH_EVENTS}${buildQuery({ ...params, user: userId } as Record<string, unknown>)}`,
  ).then((r) => unwrap(r, 'components.services.failed.fetchUserActivity'))

// Recent activity: the latest auth-events across the tenant (no actor filter),
// backend-scoped to the caller's session. Powers the dashboard activity feed.
export const fetchRecentActivity = (params?: UserActivityQueryParams): Promise<UserActivityResponse> =>
  get<ApiResponse<UserActivityResponse>>(
    `${API_ENDPOINTS.AUTH_EVENTS}${buildQuery({ ...params } as Record<string, unknown>)}`,
  ).then((r) => unwrap(r, 'components.services.failed.fetchRecentActivity'))

// Sessions: active sessions for this user, with admin revoke.
export const fetchUserSessions = (userId: string): Promise<UserSession[]> =>
  get<ApiResponse<UserSession[]>>(`${base}/${userId}/sessions`).then((r) => unwrap(r, 'components.services.failed.fetchUserSessions'))

export const revokeUserSession = (userId: string, sessionId: string): Promise<void> =>
  deleteRequest<ApiResponse<void>>(`${base}/${userId}/sessions/${sessionId}`).then((r) =>
    assertSuccess(r, 'components.services.failed.revokeSession'),
  )

// Admin: revoke ALL of a user's active sessions (force global sign-out).
export const revokeAllUserSessions = (userId: string): Promise<void> =>
  deleteRequest<ApiResponse<void>>(`${base}/${userId}/sessions`).then((r) =>
    assertSuccess(r, 'components.services.failed.revokeAllSessions'),
  )

// MFA: the user's MFA configuration (TOTP, WebAuthn keys, backup codes).
export const fetchUserMFA = (userId: string): Promise<UserMFAResponse> =>
  get<ApiResponse<UserMFAResponse>>(`${base}/${userId}/mfa`).then((r) => unwrap(r, 'components.services.failed.fetchUserMFA'))

export const forcePasswordChange = (userId: string): Promise<void> =>
  put<ApiResponse<void>>(`${base}/${userId}/force-password-change`, {}).then((r) =>
    assertSuccess(r, 'components.services.failed.forcePasswordChange'),
  )

export const unlinkUserIdentity = (userId: string, identityId: string): Promise<void> =>
  deleteRequest<ApiResponse<void>>(`${base}/${userId}/identities/${identityId}`).then((r) =>
    assertSuccess(r, 'components.services.failed.unlinkIdentity'),
  )

// The API returns a bare array of all consents for the user (not paginated).
export const fetchUserConsents = (userId: string): Promise<UserConsent[]> =>
  get<ApiResponse<UserConsent[]>>(`${base}/${userId}/consents`).then((r) =>
    unwrap(r, 'components.services.failed.fetchUserConsents') ?? [],
  )

// The API returns a bare array of devices (same shape as identity's /me/devices).
export const fetchUserTrustedDevices = (userId: string): Promise<TrustedDevice[]> =>
  get<ApiResponse<TrustedDevice[]>>(`${base}/${userId}/devices`).then((r) =>
    unwrap(r, 'components.services.failed.fetchUserDevices') ?? [],
  )

export const createErasureRequest = (userId: string): Promise<void> =>
  post<ApiResponse<void>>(`${base}/${userId}/erasure-requests`).then((r) =>
    assertSuccess(r, 'components.services.failed.createErasureRequest'),
  )

/** The user's scheduled erasure, or null. */
export const fetchUserErasure = (userId: string): Promise<ErasureRequest | null> =>
  get<ApiResponse<ErasureRequest | null>>(`${base}/${userId}/erasure-requests`).then((r) => {
    assertSuccess(r, 'components.services.failed.fetchErasure')
    return r.data ?? null
  })

export const cancelUserErasure = (userId: string): Promise<void> =>
  deleteRequest<ApiResponse<void>>(`${base}/${userId}/erasure-requests`).then((r) =>
    assertSuccess(r, 'components.services.failed.cancelErasure'),
  )

// Admin: cancel a user's pending self-service deletion and re-enable the account (D1).
export const cancelUserDeletion = (userId: string): Promise<void> =>
  post<ApiResponse<void>>(`${base}/${userId}/deletion/cancel`).then((r) =>
    assertSuccess(r, 'components.services.failed.cancelAccountDeletion'),
  )

// Admin: revoke a user's trusted device.
export const revokeUserDevice = (userId: string, deviceId: string): Promise<void> =>
  deleteRequest<ApiResponse<void>>(`${base}/${userId}/devices/${deviceId}`).then((r) =>
    assertSuccess(r, 'components.services.failed.revokeDevice'),
  )

// Admin: withdraw a user's consent (GDPR right to withdraw — logged, not erased).
export const withdrawUserConsent = (userId: string, consentType: string): Promise<void> =>
  post<ApiResponse<void>>(`${base}/${userId}/consents/withdraw`, { consent_type: consentType }).then((r) =>
    assertSuccess(r, 'components.services.failed.withdrawConsent'),
  )

// Admin: clear a user's failed-login lockout.
export const unlockUser = (userId: string): Promise<void> =>
  post<ApiResponse<void>>(`${base}/${userId}/unlock`).then((r) =>
    assertSuccess(r, 'components.services.failed.unlockAccount'),
  )

/**
 * Membership candidates: the SYSTEM-tenant users that a tenant may add as
 * members. `CreateByUserUUID` accepts only those, and the ordinary user list is
 * pinned to the caller's own tenant — so this is the only source that yields
 * choices which will actually succeed. The tenant is resolved server-side, so
 * there is nothing to pass and nothing to point elsewhere.
 */
export interface MembershipCandidate {
  user_id: string
  username: string
  email: string
  fullname?: string
}

export interface MembershipCandidateListResponse {
  rows: MembershipCandidate[]
  total: number
  page: number
  limit: number
  total_pages: number
}

export const fetchMembershipCandidates = (
  params?: { search?: string; page?: number; limit?: number },
): Promise<MembershipCandidateListResponse> =>
  get<ApiResponse<MembershipCandidateListResponse>>(
    `${API_ENDPOINTS.USER}/membership-candidates${buildQuery(params)}`,
  ).then((r) => unwrap(r, 'components.services.failed.fetchMembershipCandidates'))
