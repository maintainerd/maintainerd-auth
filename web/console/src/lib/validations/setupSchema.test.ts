import { describe, expect, it } from 'vitest'
import { setupAdminSchema, setupTenantSchema } from './setupSchema'
import { RESERVED_TENANT_SLUGS } from './tenantSchema'

// The rules of CreateTenantRequestDTO and CreateAdminRequestDTO
// (internal/setup/validation_setup.go) — UIX-260.
describe('setupTenantSchema', () => {
  const valid = { name: 'acme-corp', display_name: 'Acme' }

  it('accepts 3 to 63 characters and refuses 2 and 64', async () => {
    await expect(setupTenantSchema.validate({ ...valid, name: 'abc' })).resolves.toBeTruthy()
    await expect(setupTenantSchema.validate({ ...valid, name: 'a'.repeat(63) })).resolves.toBeTruthy()
    await expect(setupTenantSchema.validate({ ...valid, name: 'ab' })).rejects.toThrow('at least 3')
    await expect(setupTenantSchema.validate({ ...valid, name: 'a'.repeat(64) })).rejects.toThrow('exceed 63')
  })

  it('refuses a hyphen at either edge but keeps the character-set message for other characters', async () => {
    for (const name of ['-abc', 'abc-']) {
      await expect(setupTenantSchema.validate({ ...valid, name })).rejects.toThrow('start and end with a letter or number')
    }
    await expect(setupTenantSchema.validate({ ...valid, name: 'Acme_Corp' })).rejects.toThrow('only contain lowercase letters')
  })

  it('refuses every reserved name', async () => {
    for (const name of RESERVED_TENANT_SLUGS) {
      await expect(setupTenantSchema.validate({ ...valid, name })).rejects.toThrow(/reserved/i)
    }
  })
})

describe('setupAdminSchema', () => {
  const valid = { email: 'admin@acme.test', password: 'Abcdef1!', confirmPassword: 'Abcdef1!' }
  const email = (n: number) => `${'a'.repeat(n - '@e.test'.length)}@e.test`

  it('stops the email at 100 characters', async () => {
    await expect(setupAdminSchema.validate({ ...valid, email: email(100) })).resolves.toBeTruthy()
    await expect(setupAdminSchema.validate({ ...valid, email: email(101) })).rejects.toThrow('exceed 100')
  })

  it('stops the password at 100 characters', async () => {
    const password = (n: number) => `Ab1!${'a'.repeat(n - 4)}`
    await expect(setupAdminSchema.validate({ ...valid, password: password(100), confirmPassword: password(100) })).resolves.toBeTruthy()
    await expect(setupAdminSchema.validate({ ...valid, password: password(101), confirmPassword: password(101) })).rejects.toThrow('exceed 100')
  })
})
