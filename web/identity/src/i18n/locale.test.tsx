import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { Provider } from 'react-redux'
import { configureStore } from '@reduxjs/toolkit'
import { QueryClientProvider } from '@tanstack/react-query'
import i18n from '@/i18n'
import { authReducer } from '@/store/auth/reducers'
import { tenantReducer } from '@/store/tenant/reducers'
import type { TenantEntity } from '@/services/api/tenants/types'
import { createTestQueryClient } from '@/test/utils'
import NotFoundPage from '@/pages/not-found/NotFoundPage'
import fr from '@/test/fixtures/fr.json'
import { resolveLocale } from './locale'
import { useLocaleSync } from './useLocaleSync'

const fetchUserSettings = vi.hoisted(() => vi.fn())
vi.mock('@/services/api/account', () => ({ fetchUserSettings }))

describe('resolveLocale (UIX-117)', () => {
  const supported = ['en', 'fr']

  it('takes ui_locales first, in the order the relying party listed them', () => {
    expect(resolveLocale({ uiLocales: 'de fr-CA en', userPreference: 'en', browser: ['en-US'] }, supported, 'en')).toBe('fr-CA')
  })

  it('then the user preference, the tenant default and the browser', () => {
    expect(resolveLocale({ uiLocales: 'de', userPreference: 'fr', tenantDefault: 'en', browser: ['en'] }, supported, 'en')).toBe('fr')
    expect(resolveLocale({ userPreference: 'de', tenantDefault: 'fr', browser: ['en'] }, supported, 'en')).toBe('fr')
    expect(resolveLocale({ tenantDefault: 'de', browser: ['de-AT', 'en-GB'] }, supported, 'en')).toBe('en-GB')
  })

  it('skips malformed tags and falls back when nothing has a catalog', () => {
    expect(resolveLocale({ uiLocales: 'not_a_tag!! fr', browser: [] }, supported, 'en')).toBe('fr')
    expect(resolveLocale({ uiLocales: 'de', browser: ['ja'] }, supported, 'en')).toBe('en')
  })
})

function Sync() {
  useLocaleSync()
  return <NotFoundPage />
}

function renderAt(route: string, { signedIn = false, tenantDefault }: { signedIn?: boolean; tenantDefault?: string } = {}) {
  const base = configureStore({ reducer: { auth: authReducer, tenant: tenantReducer } }).getState()
  const store = configureStore({
    reducer: { auth: authReducer, tenant: tenantReducer },
    preloadedState: {
      auth: { ...base.auth, status: signedIn ? ('authenticated' as const) : ('anonymous' as const), isAuthenticated: signedIn },
      tenant: { ...base.tenant, currentTenant: { branding: { metadata: { default_locale: tenantDefault } } } as unknown as TenantEntity },
    },
  })
  return render(
    <Provider store={store}>
      <QueryClientProvider client={createTestQueryClient()}>
        <MemoryRouter initialEntries={[route]}>
          <Sync />
        </MemoryRouter>
      </QueryClientProvider>
    </Provider>,
  )
}

describe('useLocaleSync with a French catalog', () => {
  beforeAll(() => {
    i18n.addResourceBundle('fr', 'translation', fr, true, true)
  })

  afterEach(async () => {
    cleanup()
    await i18n.changeLanguage('en-US')
    fetchUserSettings.mockReset()
  })

  it('ui_locales=fr selects the fr catalog and sets <html lang>', async () => {
    renderAt('/missing?ui_locales=fr')

    expect(await screen.findByText('Page introuvable')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Retour à la connexion' })).toBeInTheDocument()
    // A key the fr catalog lacks falls back to English.
    expect(screen.getByText("The page you're looking for doesn't exist or may have moved.")).toBeInTheDocument()
    expect(document.documentElement.lang).toBe('fr')
  })

  it('ui_locales wins over the signed-in user preference', async () => {
    fetchUserSettings.mockResolvedValue({ language: 'en-US' })
    renderAt('/missing?ui_locales=fr', { signedIn: true })

    await waitFor(() => expect(fetchUserSettings).toHaveBeenCalled())
    expect(await screen.findByText('Page introuvable')).toBeInTheDocument()
  })

  it("uses the user's language, then the tenant default, when ui_locales is absent", async () => {
    fetchUserSettings.mockResolvedValue({ language: 'fr' })
    const { unmount } = renderAt('/missing', { signedIn: true, tenantDefault: 'en' })
    expect(await screen.findByText('Page introuvable')).toBeInTheDocument()
    unmount()

    renderAt('/missing', { tenantDefault: 'fr' })
    expect(await screen.findByText('Page introuvable')).toBeInTheDocument()
    expect(fetchUserSettings).toHaveBeenCalledTimes(1)
  })

  it('falls back to the browser language when nothing else is set', async () => {
    renderAt('/missing')
    expect(await screen.findByText('Page not found')).toBeInTheDocument()
    expect(document.documentElement.lang).toBe('en-US')
  })
})
