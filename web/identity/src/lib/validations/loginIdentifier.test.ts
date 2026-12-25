import { describe, it, expect } from 'vitest'
import { buildLoginSchema, buildRegisterSchema, forgotPasswordSchema } from './authSchema'

/**
 * Sign-in accepts a USERNAME or an email. The backend looks the identifier up by
 * username first and falls back to email (authn.service_login), and usernames
 * are only length-checked — so admin-created accounts routinely have identifiers
 * that are not email-shaped.
 *
 * This schema enforced .email(), which rejected those before the request was
 * ever sent. The field was labelled "Email", so there was no clue either.
 */
describe('login identifier validation', () => {
  const schema = buildLoginSchema()
  const check = (email: string) => schema.validateAt('email', { email, password: 'x' })

  it('accepts a plain username', async () => {
    await expect(check('ada')).resolves.toBeDefined()
    await expect(check('ada.lovelace')).resolves.toBeDefined()
    await expect(check('admin_1')).resolves.toBeDefined()
  })

  it('still accepts an email address', async () => {
    await expect(check('ada@example.com')).resolves.toBeDefined()
  })

  it('rejects an empty identifier', async () => {
    await expect(check('')).rejects.toThrow(/required/i)
  })

  it('rejects an over-length identifier', async () => {
    await expect(check('a'.repeat(256))).rejects.toThrow(/exceed/i)
  })
})

// UIX-247 / UIX-248: the client limits are the server's (internal/authn, valid.IsValidEmail).
describe('client limits agree with the server', () => {
  it('login password: 128 characters pass, 129 are refused with the limit', async () => {
    const schema = buildLoginSchema()
    await expect(schema.validateAt('password', { email: 'a', password: 'p'.repeat(128) })).resolves.toBeDefined()
    await expect(schema.validateAt('password', { email: 'a', password: 'p'.repeat(129) })).rejects.toThrow('128 characters')
  })

  it('email: 254 characters pass, 255 are refused on sign-up and forgot-password', async () => {
    const at = (len: number) => `${'a'.repeat(len - 12)}@example.com`
    expect(at(254)).toHaveLength(254)
    const register = buildRegisterSchema()
    await expect(register.validateAt('email', { email: at(254) })).resolves.toBeDefined()
    await expect(register.validateAt('email', { email: at(255) })).rejects.toThrow('254 characters')
    await expect(forgotPasswordSchema.validateAt('email', { email: at(255) })).rejects.toThrow('254 characters')
  })
})
