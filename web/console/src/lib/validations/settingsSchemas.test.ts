import { describe, expect, it } from 'vitest'
import { auditConfigSchema, AUDIT_MAX_RETENTION_DAYS } from './auditConfigSchema'
import { maintenanceConfigSchema } from './maintenanceConfigSchema'
import { rateLimitConfigSchema, RATE_LIMIT_MAX_REQUESTS, RATE_LIMIT_MAX_WINDOW_SECONDS } from './rateLimitConfigSchema'

// The bounds ValidateRateLimitConfig, ValidateAuditConfig and
// ValidateMaintenanceConfig enforce (internal/tenant/validation_setting.go).
describe('rateLimitConfigSchema (UIX-253)', () => {
  const valid = { enabled: true, requests_per_window: 100, window_duration_seconds: 60, per_ip: true }

  it('accepts the limits themselves and refuses one past them', async () => {
    await expect(rateLimitConfigSchema.validate({ ...valid, requests_per_window: RATE_LIMIT_MAX_REQUESTS })).resolves.toBeTruthy()
    await expect(rateLimitConfigSchema.validate({ ...valid, requests_per_window: RATE_LIMIT_MAX_REQUESTS + 1 })).rejects.toThrow('Cannot exceed 100000')
    await expect(rateLimitConfigSchema.validate({ ...valid, window_duration_seconds: RATE_LIMIT_MAX_WINDOW_SECONDS })).resolves.toBeTruthy()
    await expect(rateLimitConfigSchema.validate({ ...valid, window_duration_seconds: RATE_LIMIT_MAX_WINDOW_SECONDS + 1 })).rejects.toThrow('Cannot exceed 3600')
  })

  it('refuses 0, a fraction and an empty field', async () => {
    await expect(rateLimitConfigSchema.validate({ ...valid, requests_per_window: 0 })).rejects.toThrow('Must be at least 1')
    await expect(rateLimitConfigSchema.validate({ ...valid, requests_per_window: 1.5 })).rejects.toThrow('Must be a whole number')
    await expect(rateLimitConfigSchema.validate({ ...valid, requests_per_window: undefined })).rejects.toThrow('Enter a number')
    await expect(rateLimitConfigSchema.validate({ ...valid, window_duration_seconds: Number.NaN })).rejects.toThrow('Enter a number')
  })
})

describe('auditConfigSchema (UIX-253)', () => {
  const valid = { enabled: true, retention_days: 90, pii_masking: false, log_level: 'info' }

  it('accepts 3650 days and refuses 3651, 0 and an empty field', async () => {
    await expect(auditConfigSchema.validate({ ...valid, retention_days: AUDIT_MAX_RETENTION_DAYS })).resolves.toBeTruthy()
    await expect(auditConfigSchema.validate({ ...valid, retention_days: AUDIT_MAX_RETENTION_DAYS + 1 })).rejects.toThrow('Cannot exceed 3650')
    await expect(auditConfigSchema.validate({ ...valid, retention_days: 0 })).rejects.toThrow('Must be at least 1')
    await expect(auditConfigSchema.validate({ ...valid, retention_days: undefined })).rejects.toThrow('Enter a number')
  })
})

describe('maintenanceConfigSchema (UIX-253)', () => {
  const valid = { enabled: true, message: 'Back shortly.', scheduled_start: null, scheduled_end: null }

  it('refuses a message of only whitespace and an empty one', async () => {
    await expect(maintenanceConfigSchema.validate({ ...valid, message: '     ' })).rejects.toThrow('Message is required')
    await expect(maintenanceConfigSchema.validate({ ...valid, message: '' })).rejects.toThrow('Message is required')
    await expect(maintenanceConfigSchema.validate(valid)).resolves.toBeTruthy()
  })

  it('counts the 500-character limit in characters', async () => {
    await expect(maintenanceConfigSchema.validate({ ...valid, message: '😀'.repeat(500) })).resolves.toBeTruthy()
    await expect(maintenanceConfigSchema.validate({ ...valid, message: '😀'.repeat(501) })).rejects.toThrow('must not exceed 500')
  })
})
