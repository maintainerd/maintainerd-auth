import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import type { BrandingPublic } from '@/services/api/tenants/types'
import { API_CONFIG } from '@/services/api/config'
import { appLogo, applyBranding, darkSurfaceLogoUrl, resolveBrandingLogoUrl } from './branding'

const UPLOADED = '/public/branding/images/1b9d'
const root = document.documentElement
const variable = (name: string) => root.style.getPropertyValue(name)

const branding = (own: Partial<BrandingPublic> = {}): BrandingPublic => ({
  layout: 'centered',
  company_name: 'Acme',
  logo_url: '',
  favicon_url: '',
  support_url: '',
  privacy_policy_url: '',
  terms_of_service_url: '',
  metadata: null,
  ...own,
})

beforeEach(() => {
  document.head.innerHTML = '<link rel="icon" href="/favicon.ico">'
  document.title = 'Sign in'
})

afterEach(() => {
  root.removeAttribute('style')
  root.className = ''
  root.removeAttribute('data-theme-ready')
})

const tabIcon = () => document.querySelector("link[rel~='icon']")?.getAttribute('href')

describe('applyBranding', () => {
  it('writes only what the organization changed, so the rest keeps the look of the package', () => {
    applyBranding(branding({ metadata: { colors: { primary: '#0f766e' } } }))

    expect(variable('--primary')).toBe('#0f766e')
    expect(variable('--primary-foreground')).toBe('#ffffff')
    expect(variable('--background')).toBe('')
    expect(variable('--card')).toBe('')
  })

  it('takes everything away on cleanup', () => {
    const cleanup = applyBranding(branding({ favicon_url: 'https://a.test/i.png', metadata: { mode: 'dark', colors: { primary: '#0f766e' } } }))
    expect(root).toHaveClass('dark')
    expect(tabIcon()).toBe('https://a.test/i.png')

    cleanup()
    expect(root).not.toHaveClass('dark')
    expect(variable('--primary')).toBe('')
    expect(variable('--auth-visual-panel-background')).toBe('')
    expect(document.title).toBe('Sign in')
    expect(tabIcon()).toBe('/favicon.ico')
  })

  it('ignores a value that is not a color', () => {
    applyBranding(branding({ metadata: { colors: { primary: 'url(https://example.test/pixel)', authVisualPanelBackground: 'red; color: transparent' } } }))
    expect(variable('--primary')).toBe('')
    expect(variable('--auth-visual-panel-background')).toBe('')
  })

  it('names the browser tab after the company, and marks it with its icon or else its logo', () => {
    applyBranding(branding({ logo_label: 'Maintainerd', logo_url: UPLOADED }))
    expect(document.title).toBe('Acme')
    expect(tabIcon()).toBe(`${API_CONFIG.BASE_URL}${UPLOADED}`)
  })

  it('shows the page once the look is in place', () => {
    applyBranding(branding())
    expect(root).toHaveAttribute('data-theme-ready')
  })
})

describe('resolveBrandingLogoUrl', () => {
  it('loads an uploaded picture from the public API and a link from its own address', () => {
    expect(resolveBrandingLogoUrl(UPLOADED)).toBe(`${API_CONFIG.BASE_URL}${UPLOADED}`)
    expect(resolveBrandingLogoUrl('https://example.com/logo.png')).toBe('https://example.com/logo.png')
  })

  it.each(['', null, undefined])('is null without a logo (%j)', (url) => {
    expect(resolveBrandingLogoUrl(url)).toBeNull()
  })
})

describe('darkSurfaceLogoUrl', () => {
  it('prefers the logo made for dark surfaces', () => {
    expect(darkSurfaceLogoUrl(branding({ logo_url: 'https://a.test/l.png', metadata: { logo_dark_url: 'https://a.test/d.png' } }))).toBe('https://a.test/d.png')
    expect(darkSurfaceLogoUrl(branding({ logo_url: 'https://a.test/l.png' }))).toBe('https://a.test/l.png')
    expect(darkSurfaceLogoUrl(null)).toBeNull()
  })
})

describe('appLogo', () => {
  it('loads an uploaded logo or an https one, and nothing else a client may have written', () => {
    expect(appLogo(UPLOADED)).toBe(`${API_CONFIG.BASE_URL}${UPLOADED}`)
    expect(appLogo('https://a.test/l.png')).toBe('https://a.test/l.png')
    for (const url of ['http://a.test/l.png', '/account/delete', 'javascript:alert(1)', '//a.test/l.png', '', undefined]) {
      expect(appLogo(url)).toBeUndefined()
    }
  })
})
