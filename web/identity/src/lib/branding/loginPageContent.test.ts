import { describe, expect, it } from 'vitest'
import i18n from '@/i18n'
import { loginPageCopy } from './loginPageContent'

const t = i18n.t.bind(i18n)

describe('loginPageCopy (per-locale overrides, UIX-117)', () => {
  it('falls back to the catalog when the tenant set nothing', () => {
    expect(loginPageCopy(null, 'login', t, 'en')).toEqual({ title: 'Welcome back', subtitle: 'Sign in to your account to continue.' })
  })

  it('picks the locale, then its language, then English', () => {
    const metadata = {
      login_page_content: {
        login: {
          title: { en: 'Welcome to Acme', fr: 'Bienvenue chez Acme', 'fr-CA': 'Bienvenue, Acme' },
          subtitle: { en: 'Use your Acme account.' },
        },
      },
    }
    expect(loginPageCopy(metadata, 'login', t, 'fr-CA').title).toBe('Bienvenue, Acme')
    expect(loginPageCopy(metadata, 'login', t, 'fr-BE').title).toBe('Bienvenue chez Acme')
    expect(loginPageCopy(metadata, 'login', t, 'de').title).toBe('Welcome to Acme')
    expect(loginPageCopy(metadata, 'login', t, 'fr').subtitle).toBe('Use your Acme account.')
  })

  it('reads a plain string, saved before overrides had locales, as the English copy', () => {
    const metadata = { login_page_content: { login: { title: 'Welcome to Acme' } } }
    expect(loginPageCopy(metadata, 'login', t, 'fr')).toEqual({ title: 'Welcome to Acme', subtitle: 'Sign in to your account to continue.' })
  })

  it('treats blank overrides as unset', () => {
    const metadata = { login_page_content: { login: { title: { en: '  ', fr: '' }, subtitle: '' } } }
    expect(loginPageCopy(metadata, 'login', t, 'fr').title).toBe('Welcome back')
  })
})
