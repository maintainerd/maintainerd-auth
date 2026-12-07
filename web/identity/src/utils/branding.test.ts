import { afterEach, describe, expect, it } from 'vitest'
import { applyBranding, getBrandingBackground, resolveBrandingLogoUrl } from './branding'

afterEach(() => {
  document.documentElement.removeAttribute('style')
  document.documentElement.removeAttribute('data-md-theme')
  document.documentElement.removeAttribute('data-md-theme-variant')
  document.title = ''
})

describe('applyBranding', () => {
  it('maps the complete tenant palette, font, and reusable component tokens', () => {
    const cleanup = applyBranding({
      layout: 'centered',
      company_name: 'Acme',
      logo_url: '',
      favicon_url: '',
      support_url: '',
      privacy_policy_url: '',
      terms_of_service_url: '',
      metadata: {
        colors: {
          primary: '#2563eb',
          secondary: '#64748b',
          accent: '#0ea5e9',
          appBackground: '#f8fafc',
          topPanelBackground: '#ffffff',
          sidePanelBackground: '#0f172a',
          cardBackground: '#fefefe',
          textPrimary: '#111827',
          textMuted: '#6b7280',
          border: '#e5e7eb',
          authPageBackground: '#eef2f8',
          authFormPanelBackground: '#ffffff',
          authFormPanelBorder: '#cbd5e1',
          authFormPanelText: '#172033',
          authVisualPanelBackground: '#1d4ed8',
          authVisualPanelText: '#f8fafc',
          authVisualPanelOverlay: '#0f172a',
          authDecorativeLight: '#ffffff',
          authDecorativeDark: '#000000',
          authProgressPanelBackground: '#f8fafc',
          authSecurityPanelBackground: '#f9fafb',
        },
        font: { family: 'Inter, system-ui, sans-serif' },
        background: '#f8fafc',
        effects: {
          authFormPanelShadow: '0 20px 60px rgba(15, 23, 42, 0.24)',
        },
        components: {
          primaryButton: {
            background: '#0f172a',
            hoverColor: '#1e293b',
            borderColor: '#334155',
            borderThickness: '2px',
            borderRadius: '6px',
            textColor: '#ffffff',
            size: 'lg',
          },
          card: {
            background: '#fefefe',
            borderColor: '#dbe4ef',
            borderThickness: '1px',
            borderRadius: '8px',
            textColor: '#111827',
            size: 'md',
          },
          input: {
            background: '#ffffff',
            hoverColor: '#f8fafc',
            borderColor: '#cbd5e1',
            borderRadius: '5px',
            textColor: '#111827',
            size: 'sm',
          },
          iconContainer: {
            background: '#e0f2fe',
            borderColor: '#bae6fd',
            textColor: '#075985',
            size: 'md',
          },
          topPanelProfileTrigger: {
            background: '#111827',
            hoverColor: '#1f2937',
            borderColor: '#374151',
            borderThickness: '2px',
            borderRadius: '999px',
            textColor: '#f9fafb',
            size: 'sm',
          },
          sidePanelItem: {
            background: '#0f172a',
            hoverColor: '#1e293b',
            borderColor: '#334155',
            borderRadius: '6px',
            textColor: '#cbd5e1',
            size: 'sm',
          },
          sidePanelItemActive: {
            background: '#2563eb',
            borderColor: '#60a5fa',
            textColor: '#ffffff',
            size: 'sm',
          },
          listingItem: {
            background: '#ffffff',
            hoverColor: '#f8fafc',
            borderColor: '#dbe4ef',
            borderRadius: '8px',
            textColor: '#111827',
          },
          listingItemIcon: {
            background: '#e0f2fe',
            borderColor: '#bae6fd',
            borderRadius: '7px',
            textColor: '#075985',
            size: 'sm',
          },
          listingItemMeta: {
            textColor: '#64748b',
            size: 'sm',
          },
          listingSubContainer: {
            background: '#f8fafc',
            borderColor: '#e2e8f0',
            borderRadius: '6px',
            textColor: '#334155',
          },
          switchSubContainer: {
            background: '#f8fafc',
            hoverColor: '#eef2ff',
            borderColor: '#cbd5e1',
            borderRadius: '6px',
            textColor: '#334155',
          },
          checkboxSubContainer: {
            background: '#f8fafc',
            hoverColor: '#eef2ff',
            borderColor: '#cbd5e1',
            borderRadius: '6px',
            textColor: '#334155',
          },
        },
      },
    })

    const style = document.documentElement.style
    expect(document.documentElement).toHaveAttribute('data-md-theme', 'active')
    expect(document.documentElement).toHaveAttribute('data-md-theme-variant', 'derived')
    expect(style.getPropertyValue('--primary')).toBe('#2563eb')
    expect(style.getPropertyValue('--ring')).toBe('#2563eb')
    expect(style.getPropertyValue('--secondary')).toBe('#64748b')
    expect(style.getPropertyValue('--accent')).toBe('#0ea5e9')
    expect(style.getPropertyValue('--background')).toBe('#f8fafc')
    expect(style.getPropertyValue('--md-top-panel-bg')).toBe('#ffffff')
    expect(style.getPropertyValue('--popover')).toBe('#fefefe')
    expect(style.getPropertyValue('--sidebar')).toBe('#0f172a')
    expect(style.getPropertyValue('--branding-side-panel-foreground')).toBe('#ffffff')
    expect(style.getPropertyValue('--card')).toBe('#fefefe')
    expect(style.getPropertyValue('--foreground')).toBe('#111827')
    expect(style.getPropertyValue('--muted-foreground')).toBe('#6b7280')
    expect(style.getPropertyValue('--border')).toBe('#e5e7eb')
    expect(style.getPropertyValue('--font-family')).toBe('Inter, system-ui, sans-serif')
    expect(style.getPropertyValue('--auth-page-background')).toBe('#f8fafc')
    expect(style.getPropertyValue('--auth-form-panel-background')).toBe('#ffffff')
    expect(style.getPropertyValue('--auth-form-panel-border')).toBe('#cbd5e1')
    expect(style.getPropertyValue('--auth-form-panel-foreground')).toBe('#172033')
    expect(style.getPropertyValue('--auth-visual-panel-background')).toBe('#1d4ed8')
    expect(style.getPropertyValue('--auth-visual-panel-foreground')).toBe('#f8fafc')
    expect(style.getPropertyValue('--auth-visual-panel-overlay')).toBe('#0f172a')
    expect(style.getPropertyValue('--auth-decorative-light')).toBe('#ffffff')
    expect(style.getPropertyValue('--auth-decorative-dark')).toBe('#000000')
    expect(style.getPropertyValue('--auth-progress-panel-background')).toBe('#f8fafc')
    expect(style.getPropertyValue('--auth-security-panel-background')).toBe('#f9fafb')
    expect(style.getPropertyValue('--md-auth-form-shadow')).toBe('0 20px 60px rgba(15, 23, 42, 0.24)')
    expect(style.getPropertyValue('--md-button-primary-bg')).toBe('#0f172a')
    expect(style.getPropertyValue('--md-button-primary-hover')).toBe('#1e293b')
    expect(style.getPropertyValue('--md-button-primary-border')).toBe('#334155')
    expect(style.getPropertyValue('--md-button-primary-border-width')).toBe('2px')
    expect(style.getPropertyValue('--md-button-primary-radius')).toBe('6px')
    expect(style.getPropertyValue('--md-button-primary-text')).toBe('#ffffff')
    expect(style.getPropertyValue('--md-button-primary-height')).toBe('2.75rem')
    expect(style.getPropertyValue('--md-card-bg')).toBe('#fefefe')
    expect(style.getPropertyValue('--md-card-radius')).toBe('8px')
    expect(style.getPropertyValue('--md-input-bg')).toBe('#ffffff')
    expect(style.getPropertyValue('--md-input-height')).toBe('2.25rem')
    expect(style.getPropertyValue('--md-icon-container-bg')).toBe('#e0f2fe')
    expect(style.getPropertyValue('--md-top-profile-bg')).toBe('#111827')
    expect(style.getPropertyValue('--md-top-profile-hover')).toBe('#1f2937')
    expect(style.getPropertyValue('--md-top-profile-border')).toBe('#374151')
    expect(style.getPropertyValue('--md-top-profile-border-width')).toBe('2px')
    expect(style.getPropertyValue('--md-top-profile-radius')).toBe('999px')
    expect(style.getPropertyValue('--md-top-profile-text')).toBe('#f9fafb')
    expect(style.getPropertyValue('--md-top-profile-height')).toBe('2.25rem')
    expect(style.getPropertyValue('--md-sidebar-item-bg')).toBe('#0f172a')
    expect(style.getPropertyValue('--md-sidebar-item-hover')).toBe('#1e293b')
    expect(style.getPropertyValue('--md-sidebar-item-active-bg')).toBe('#2563eb')
    expect(style.getPropertyValue('--md-listing-item-bg')).toBe('#ffffff')
    expect(style.getPropertyValue('--md-listing-item-hover')).toBe('#f8fafc')
    expect(style.getPropertyValue('--md-listing-icon-bg')).toBe('#e0f2fe')
    expect(style.getPropertyValue('--md-listing-icon-height')).toBe('2.25rem')
    expect(style.getPropertyValue('--md-listing-meta-text')).toBe('#64748b')
    expect(style.getPropertyValue('--md-listing-sub-bg')).toBe('#f8fafc')
    expect(style.getPropertyValue('--md-switch-sub-bg')).toBe('#f8fafc')
    expect(style.getPropertyValue('--md-checkbox-sub-bg')).toBe('#f8fafc')

    cleanup()
    expect(style.getPropertyValue('--primary')).toBe('')
    expect(style.getPropertyValue('--font-family')).toBe('')
    expect(style.getPropertyValue('--md-button-primary-bg')).toBe('')
    expect(style.getPropertyValue('--md-top-profile-text')).toBe('')
    expect(style.getPropertyValue('--md-listing-icon-bg')).toBe('')
    expect(style.getPropertyValue('--md-switch-sub-bg')).toBe('')
    expect(document.documentElement).not.toHaveAttribute('data-md-theme')
    expect(document.documentElement).not.toHaveAttribute('data-md-theme-variant')
  })

  it('restores the previous theme scope attributes during cleanup (UIX-210)', () => {
    const root = document.documentElement
    root.setAttribute('data-md-theme', 'previous')
    root.setAttribute('data-md-theme-variant', 'previous-variant')

    const cleanup = applyBranding({ primary: '#abcdef' }, undefined, undefined)
    expect(root).toHaveAttribute('data-md-theme', 'active')
    expect(root).toHaveAttribute('data-md-theme-variant', 'derived')

    cleanup()
    expect(root).toHaveAttribute('data-md-theme', 'previous')
    expect(root).toHaveAttribute('data-md-theme-variant', 'previous-variant')
  })

  it('drops the theme scope without metadata and restores it on cleanup (UIX-210)', () => {
    const root = document.documentElement
    root.setAttribute('data-md-theme', 'active')
    root.setAttribute('data-md-theme-variant', 'derived')

    const cleanup = applyBranding({ company_name: 'Acme', metadata: null } as never)
    expect(root).not.toHaveAttribute('data-md-theme')
    expect(root).not.toHaveAttribute('data-md-theme-variant')

    cleanup()
    expect(root).toHaveAttribute('data-md-theme', 'active')
    expect(root).toHaveAttribute('data-md-theme-variant', 'derived')
  })

  it('restores pre-existing inline theme values during cleanup', () => {
    document.documentElement.style.setProperty('--primary', '#123456')

    const cleanup = applyBranding({ primary: '#abcdef' }, undefined, undefined)
    expect(document.documentElement.style.getPropertyValue('--primary')).toBe('#abcdef')

    cleanup()
    expect(document.documentElement.style.getPropertyValue('--primary')).toBe('#123456')
  })

  it.each([
    ['#2563eb', '#ffffff'],
    ['#1d4ed8', '#ffffff'],
    ['#dc2626', '#ffffff'],
    ['#64748b', '#ffffff'],
    ['#93c5fd', '#0f172a'],
    ['#fde68a', '#0f172a'],
    ['#ffffff', '#0f172a'],
  ])('derives a readable --primary-foreground for primary %s (UIX-204)', (primary, expected) => {
    applyBranding({ primary }, undefined, undefined)
    expect(document.documentElement.style.getPropertyValue('--primary-foreground')).toBe(expected)
    expect(document.documentElement.style.getPropertyValue('--sidebar-primary-foreground')).toBe(expected)
  })

  it.each([
    [{ mode: 'dark' }, 'dark'],
    [{ mode: 'light', colors: { appBackground: '#0d1117' } }, 'light'],
    [{ colors: { appBackground: '#0d1117' } }, 'dark'],
    [{ colors: { appBackground: '#f6f7f9' } }, 'light'],
  ] as const)('sets .dark and color-scheme from the theme mode %j, and cleanup restores light (UIX-205)', (metadata, mode) => {
    const root = document.documentElement
    const cleanup = applyBranding({ layout: 'centered', company_name: 'Acme', metadata } as never)
    expect(root.classList.contains('dark')).toBe(mode === 'dark')
    expect(root.style.getPropertyValue('color-scheme')).toBe(mode)

    cleanup()
    expect(root.classList.contains('dark')).toBe(false)
    expect(root.style.getPropertyValue('color-scheme')).toBe('')
  })

  it('ignores unsafe or malformed theme values', () => {
    applyBranding(
      { primary: 'url(https://example.test/pixel)', appBackground: 'red; color: transparent' },
      { family: 'Inter; display: none' },
      'url(https://example.test/background)',
    )

    const style = document.documentElement.style
    expect(style.getPropertyValue('--primary')).toBe('')
    expect(style.getPropertyValue('--font-family')).toBe('')
    expect(style.getPropertyValue('--auth-page-background')).toBe('')
  })
})

describe('getBrandingBackground', () => {
  it('prefers a gradient, then a background, then appBackground', () => {
    expect(getBrandingBackground({
      gradient: 'linear-gradient(180deg, #ffffff 0%, #2563eb 100%)',
      background: '#abcdef',
      colors: { appBackground: '#f8fafc' },
    })).toBe('linear-gradient(180deg, #ffffff 0%, #2563eb 100%)')

    expect(getBrandingBackground({
      background: '#abcdef',
      colors: { appBackground: '#f8fafc' },
    })).toBe('#abcdef')

    expect(getBrandingBackground({ colors: { appBackground: '#f8fafc' } })).toBe('#f8fafc')
  })
})

describe('resolveBrandingLogoUrl', () => {
  it('keeps direct logo URLs unchanged', () => {
    expect(resolveBrandingLogoUrl('https://example.com/logo.png')).toBe('https://example.com/logo.png')
  })

  it('keeps uploaded logo paths relative in the Vite proxy', () => {
    expect(resolveBrandingLogoUrl('/public/branding/acme/logo')).toBe('/public/branding/acme/logo')
  })

  it('returns null when no logo is configured', () => {
    expect(resolveBrandingLogoUrl('')).toBeNull()
    expect(resolveBrandingLogoUrl(null)).toBeNull()
    expect(resolveBrandingLogoUrl(undefined)).toBeNull()
  })
})
