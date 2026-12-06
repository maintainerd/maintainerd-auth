/**
 * Every identity service names its failure by a full catalog key (ARC-017), the
 * same unwrap contract as the console. A call that fails without a server
 * message must show that action's own copy.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest'
import * as account from './account'
import * as auth from './auth'
import * as mfa from './mfa'
import * as oauth from './oauth'

const failed = vi.hoisted(() => () => Promise.resolve({ success: false }))
vi.mock('./client', () => ({
  get: vi.fn(failed),
  post: vi.fn(failed),
  put: vi.fn(failed),
  patch: vi.fn(failed),
  deleteRequest: vi.fn(failed),
  ApiError: class ApiError extends Error {
    constructor({ message }: { message: string }) {
      super(message)
    }
  },
}))

const cases: ReadonlyArray<readonly [string, () => Promise<unknown>, string]> = [
  ...([
    ['fetchProfiles', () => account.fetchProfiles(), 'Failed to fetch profiles'],
    ['createProfile', () => account.createProfile({} as never), 'Failed to create profile'],
    ['updateProfile', () => account.updateProfile('p-1', {} as never), 'Failed to update profile'],
    ['deleteProfile', () => account.deleteProfile('x'), 'Failed to delete profile'],
    ['uploadProfilePicture', () => account.uploadProfilePicture('p-1', new File(['x'], 'a.png')), 'Failed to upload profile picture'],
    ['deleteProfilePicture', () => account.deleteProfilePicture('x'), 'Failed to delete profile picture'],
    ['setDefaultProfile', () => account.setDefaultProfile('x'), 'Failed to set default profile'],
    ['changeUsername', () => account.changeUsername('ada', 'pw'), 'Failed to change username'],
    ['initiateEmailChange', () => account.initiateEmailChange('a@b.c', 'pw'), 'Failed to initiate email change'],
    ['verifyEmailChange', () => account.verifyEmailChange('x'), 'Failed to verify email change'],
    ['revokeSession', () => account.revokeSession('x'), 'Failed to revoke session'],
    ['revokeAllSessions', () => account.revokeAllSessions(), 'Failed to revoke all sessions'],
    ['revokeOtherSessions', () => account.revokeOtherSessions(), 'Failed to revoke other sessions'],
    ['withdrawConsent', () => account.withdrawConsent('marketing' as never), 'Failed to withdraw consent'],
    ['revokeTrustedDevice', () => account.revokeTrustedDevice('x'), 'Failed to revoke device'],
    ['updateUserSettings', () => account.updateUserSettings({} as never), 'Failed to update settings'],
    ['deleteAccount', () => account.deleteAccount('x'), 'Failed to delete account'],
    ['cancelAccountDeletion', () => account.cancelAccountDeletion('x'), 'Failed to cancel account deletion'],
  ] as const),
  ...([
    ['beginMFALoginWebAuthn', () => auth.beginMFALoginWebAuthn('tok'), 'Failed to begin WebAuthn authentication'],
    ['fetchResetPasswordContext', () => auth.fetchResetPasswordContext({} as never), 'Failed to reset password context'],
    ['checkPassword', () => auth.checkPassword({ password: 'x' }), 'Failed to check password'],
    ['fetchInviteContext', () => auth.fetchInviteContext('x'), 'Failed to load this invitation'],
    ['fetchAccountLink', () => auth.fetchAccountLink('x'), 'Failed to read account link'],
    ['confirmAccountLink', () => auth.confirmAccountLink('x'), 'Failed to confirm account link'],
    ['resumeBrokerSession', () => auth.resumeBrokerSession({} as never), 'Failed to resume broker session'],
  ] as const),
  ...([
    ['fetchMFAStatus', () => mfa.fetchMFAStatus(), 'Failed to fetch MFA status'],
    ['beginTOTPEnrollment', () => mfa.beginTOTPEnrollment(), 'Failed to begin TOTP enrollment'],
    ['finishTOTPEnrollment', () => mfa.finishTOTPEnrollment({ code: '123456' } as never), 'Failed to finish TOTP enrollment'],
    ['disableTOTP', () => mfa.disableTOTP(), 'Failed to disable TOTP'],
    ['regenerateBackupCodes', () => mfa.regenerateBackupCodes(), 'Failed to regenerate backup codes'],
    ['beginWebAuthnRegistration', () => mfa.beginWebAuthnRegistration(), 'Failed to begin WebAuthn registration'],
    ['finishWebAuthnRegistration', () => mfa.finishWebAuthnRegistration('Key', {} as never), 'Failed to finish WebAuthn registration'],
    ['beginWebAuthnAuthentication', () => mfa.beginWebAuthnAuthentication(), 'Failed to begin WebAuthn authentication'],
    ['deleteWebAuthnCredential', () => mfa.deleteWebAuthnCredential('x'), 'Failed to delete WebAuthn credential'],
    ['beginSMSEnrollment', () => mfa.beginSMSEnrollment('x'), 'Failed to begin SMS enrollment'],
    ['verifySMSEnrollment', () => mfa.verifySMSEnrollment('+15550100', '123456'), 'Failed to verify SMS enrollment'],
    ['disableSMS', () => mfa.disableSMS(), 'Failed to disable SMS'],
    ['beginEmailOtpEnrollment', () => mfa.beginEmailOtpEnrollment('x'), 'Failed to begin Email OTP enrollment'],
    ['verifyEmailOtpEnrollment', () => mfa.verifyEmailOtpEnrollment('a@b.c', '123456'), 'Failed to verify Email OTP enrollment'],
    ['disableEmailOtp', () => mfa.disableEmailOtp(), 'Failed to disable Email OTP'],
    ['resetAllMFA', () => mfa.resetAllMFA(), 'Failed to reset MFA'],
    ['issueStepUpChallenge', () => mfa.issueStepUpChallenge(), 'Failed to issue step-up challenge'],
    ['sendStepUpSMS', () => mfa.sendStepUpSMS(), 'Failed to send step-up SMS code'],
    ['sendStepUpEmailOtp', () => mfa.sendStepUpEmailOtp(), 'Failed to send step-up Email OTP code'],
    ['verifyStepUp', () => mfa.verifyStepUp('tok', 'totp', { code: '123456' }), 'Failed to verify step-up authentication'],
  ] as const),
  ...([
    ['authorizeOAuth', () => oauth.authorizeOAuth('x'), 'Failed to authorize OAuth request'],
    ['fetchOAuthConnections', () => oauth.fetchOAuthConnections('x'), 'Failed to fetch OAuth connections'],
    ['fetchClientName', () => oauth.fetchClientName('x'), 'Failed to fetch client'],
    ['fetchOAuthConsentChallenge', () => oauth.fetchOAuthConsentChallenge('x'), 'Failed to fetch OAuth consent challenge'],
    ['submitOAuthConsent', () => oauth.submitOAuthConsent('c-1', true), 'Failed to submit OAuth consent'],
    ['listOAuthConsentGrants', () => oauth.listOAuthConsentGrants(), 'Failed to list OAuth consent grants'],
    ['revokeOAuthConsentGrant', () => oauth.revokeOAuthConsentGrant('x'), 'Failed to revoke OAuth consent grant'],
    ['lookupOAuthDevice', () => oauth.lookupOAuthDevice('x'), 'Failed to look up OAuth device request'],
    ['lookupOAuthCIBA', () => oauth.lookupOAuthCIBA('x'), 'Failed to look up OAuth CIBA request'],
    ['approveOAuthDevice', () => oauth.approveOAuthDevice('x'), 'Failed to approve OAuth device request'],
    ['denyOAuthDevice', () => oauth.denyOAuthDevice('x'), 'Failed to deny OAuth device request'],
    ['approveOAuthCIBA', () => oauth.approveOAuthCIBA('x'), 'Failed to approve OAuth CIBA request'],
    ['denyOAuthCIBA', () => oauth.denyOAuthCIBA('x'), 'Failed to deny OAuth CIBA request'],
    ['continueOAuth', () => oauth.continueOAuth('x'), 'Failed to continue OAuth authorize'],
  ] as const),
]

describe('service failure copy', () => {
  beforeEach(() => vi.clearAllMocks())

  it.each(cases)('%s throws its own catalog copy', async (_name, call, copy) => {
    await expect(call()).rejects.toThrow(copy)
  })
})
