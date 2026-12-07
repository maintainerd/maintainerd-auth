import { describe, expect, it } from 'vitest'
import { MFA_METHOD_META, extractMFACode } from './mfaMethods'

describe('MFA_METHOD_META', () => {
  it('reads each label and code label from the catalog', () => {
    expect(Object.fromEntries(Object.entries(MFA_METHOD_META).map(([method, meta]) => [method, [meta.label, meta.codeLabel]]))).toEqual({
      totp: ['Authenticator app', 'Authenticator app code'],
      webauthn: ['Passkey', 'Passkey'],
      sms: ['Text message', 'Text message code'],
      email_otp: ['Email OTP', 'Email OTP code'],
      backup_code: ['Backup code', 'Backup code'],
    })
  })

  it('marks only webauthn as a ceremony and the OTP factors as numeric', () => {
    expect(Object.keys(MFA_METHOD_META).filter((m) => MFA_METHOD_META[m].webauthn)).toEqual(['webauthn'])
    expect(Object.keys(MFA_METHOD_META).filter((m) => MFA_METHOD_META[m].numeric)).toEqual(['totp', 'sms', 'email_otp'])
  })
})

describe('extractMFACode', () => {
  it('takes the first code of a pasted backup-code list', () => {
    expect(extractMFACode('backup_code', '  abcd-1234\nefgh-5678 ')).toBe('abcd-1234')
    expect(extractMFACode('backup_code', '   ')).toBe('')
  })

  it('only trims the other factors', () => {
    expect(extractMFACode('totp', ' 123 456 ')).toBe('123 456')
  })
})
