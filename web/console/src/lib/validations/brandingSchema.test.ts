import { describe, expect, it } from 'vitest'
import { brandingSchema } from './brandingSchema'

const validBranding = {
  name: 'acme-light',
  layout: 'centered',
  ui_template: 'centered-card',
  company_name: 'Acme Inc.',
  logo_url: '',
  favicon_url: '',
  support_url: '',
  privacy_policy_url: '',
  terms_of_service_url: '',
}

describe('brandingSchema', () => {
  it.each(['centered', 'full_page', 'split'])('accepts the %s layout', async (layout) => {
    await expect(brandingSchema.validate({ ...validBranding, layout })).resolves.toMatchObject({ layout })
  })

  it('rejects an unsupported layout', async () => {
    await expect(
      brandingSchema.validate({ ...validBranding, layout: 'sidebar' }),
    ).rejects.toThrow('Select a valid login layout')
  })

  it('defaults an omitted layout to centered', async () => {
    const { layout } = await brandingSchema.validate({ ...validBranding, layout: undefined })
    expect(layout).toBe('centered')
  })

  it('accepts the configured login template', async () => {
    await expect(
      brandingSchema.validate({ ...validBranding, ui_template: 'split-showcase' }),
    ).resolves.toMatchObject({ ui_template: 'split-showcase' })
  })

  it('defaults an omitted login template to centered card', async () => {
    const { ui_template } = await brandingSchema.validate({ ...validBranding, ui_template: undefined })
    expect(ui_template).toBe('centered-card')
  })

  it('rejects an unsupported login template', async () => {
    await expect(
      brandingSchema.validate({ ...validBranding, ui_template: 'unknown-template' }),
    ).rejects.toThrow('Select a valid login template')
  })
})

describe('brandingSchema field rules', () => {
  /** The first failing rule's message for one field, or undefined. */
  async function errorAt(path: string, value: unknown) {
    try {
      await brandingSchema.validateAt(path, { ...validBranding, [path]: value })
      return undefined
    } catch (error) {
      return (error as Error).message
    }
  }

  it('requires a name of 2 to 100 characters', async () => {
    expect(await errorAt('name', 'ab')).toBeUndefined()
    expect(await errorAt('name', '  ')).toBe('Name is required')
    expect(await errorAt('name', 'a')).toBe('Name must be at least 2 characters')
    expect(await errorAt('name', 'a'.repeat(101))).toBe('Name must not exceed 100 characters')
  })

  it.each([
    ['company_name', 'Company name'],
    ['logo_label', 'Logo label'],
    ['logo_detail', 'Logo detail'],
    ['identity_logo_label', 'Identity logo label'],
  ])('caps %s at 255 characters', async (path, label) => {
    expect(await errorAt(path, 'a'.repeat(255))).toBeUndefined()
    expect(await errorAt(path, 'a'.repeat(256))).toBe(`${label} must not exceed 255 characters`)
  })

  it.each([
    ['logo_url', 'Logo URL'],
    ['favicon_url', 'Favicon URL'],
    ['support_url', 'Support URL'],
    ['privacy_policy_url', 'Privacy policy URL'],
    ['terms_of_service_url', 'Terms of service URL'],
  ])('accepts a blank or http(s) %s up to 2048 characters', async (path, label) => {
    expect(await errorAt(path, '')).toBeUndefined()
    expect(await errorAt(path, 'https://example.com/a')).toBeUndefined()
    expect(await errorAt(path, 'ftp://example.com/a')).toBe(`${label} must start with http:// or https://`)
    expect(await errorAt(path, `https://example.com/${'a'.repeat(2048)}`)).toBe(`${label} must not exceed 2048 characters`)
  })

  it('defaults the editor state to a new theme', async () => {
    const parsed = await brandingSchema.validate(validBranding)
    expect(parsed.logo_mode).toBe('url')
    expect(parsed.logo_data).toBe('')
    expect(parsed.tokens['colors.primary']).toMatch(/^#/)
    expect(parsed.login_pages.login.title).toBeTruthy()
    expect(parsed.presentation.logoPlacement).toBeTruthy()
  })
})
