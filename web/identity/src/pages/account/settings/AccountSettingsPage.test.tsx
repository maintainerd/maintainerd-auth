import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { beforeAll, describe, expect, it, vi } from 'vitest'
import userEvent from '@testing-library/user-event'
import { updateUserSettings } from '@/services/api/account'
import AccountSettingsPage from './AccountSettingsPage'

vi.mock('@/hooks/useTenant', () => ({
  useTenant: () => ({
    currentTenant: {
      branding: {
        company_name: 'Acme',
        logo_label: 'Acme ID',
        show_logo_label: true,
        logo_url: '',
      },
    },
  }),
}))

// AccountLayout signs out through the auth store rather than the bare API call,
// so the shell it wraps this page in needs useAuth stubbed.
vi.mock('@/hooks/useAuth', () => ({
  useAuth: () => ({ logout: vi.fn().mockResolvedValue(undefined) }),
}))

vi.mock('@/services/api/account', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/services/api/account')>()
  return {
    ...actual,
    fetchUserSettings: vi.fn().mockResolvedValue({ language: 'en-US', timezone: 'UTC' }),
    updateUserSettings: vi.fn().mockResolvedValue(undefined),
  }
})

function renderPage() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })

  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={['/account/settings']}>
        <AccountSettingsPage />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('AccountSettingsPage', () => {
  it('uses the console-style preferences shape without an identity theme switch', async () => {
    renderPage()

    expect(await screen.findByText('Localization')).toBeInTheDocument()
    expect(screen.getByText('Your timezone and language preferences.')).toBeInTheDocument()
    await waitFor(() => expect(screen.getByText('Timezone')).toBeInTheDocument())
    expect(screen.getByText('Language')).toBeInTheDocument()
    expect(screen.queryByText('Theme')).not.toBeInTheDocument()
    expect(screen.queryByText('Notifications')).not.toBeInTheDocument()
  })

  describe('editing', () => {
    // jsdom lacks the pointer-capture and scroll APIs Radix Select calls on open.
    beforeAll(() => {
      Element.prototype.hasPointerCapture ??= () => false
      Element.prototype.setPointerCapture ??= () => {}
      Element.prototype.releasePointerCapture ??= () => {}
      Element.prototype.scrollIntoView ??= () => {}
    })

    async function changeTimezone(user: ReturnType<typeof userEvent.setup>) {
      const trigger = await screen.findByRole('combobox', { name: 'Timezone' })
      await waitFor(() => expect(trigger).not.toBeDisabled())
      trigger.focus()
      await user.keyboard('{Enter}{ArrowDown}{Enter}')
    }

    it('asks before a reload drops an edited form, and not for a clean one (UIX-315)', async () => {
      const user = userEvent.setup()
      const unload = () => {
        const event = new Event('beforeunload', { cancelable: true })
        window.dispatchEvent(event)
        return event.defaultPrevented
      }
      renderPage()
      await screen.findByRole('combobox', { name: 'Timezone' })
      expect(unload()).toBe(false)

      await changeTimezone(user)

      await waitFor(() => expect(unload()).toBe(true))
    })

    it('a double click on Save sends one request, with the API\'s own keys on the wire (UIX-306, UIX-314)', async () => {
      const user = userEvent.setup()
      vi.mocked(updateUserSettings).mockClear()
      renderPage()
      await changeTimezone(user)

      await user.dblClick(await screen.findByRole('button', { name: 'Save preferences' }))

      await waitFor(() => expect(updateUserSettings).toHaveBeenCalledTimes(1))
      expect(vi.mocked(updateUserSettings).mock.calls[0][0]).toMatchObject({ language: 'en-US' })
    })
  })
})
