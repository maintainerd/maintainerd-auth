/**
 * UIX-249 / UIX-250: the profile step trims the names, shows catalog sentences
 * for the limits, and never sends a display name the server would refuse.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/utils'
import RegisterProfileForm from './RegisterProfileForm'

const { createMock } = vi.hoisted(() => ({ createMock: vi.fn() }))

vi.mock('@/hooks/useProfile', () => ({ useProfile: () => ({ isLoading: false, createProfileForRegister: createMock }) }))
vi.mock('@/hooks/useAuth', () => ({ useAuth: () => ({ refreshAccount: vi.fn() }) }))
vi.mock('@/hooks/useToast', () => ({
  useToast: () => ({
    parseError: (e: { message?: string; responseData?: { details?: Record<string, string> } }) => ({
      message: e.message ?? '',
      fieldErrors: e.responseData?.details,
    }),
  }),
}))
vi.mock('./RegisterProfileSuccess', () => ({ default: () => <p>done</p> }))
vi.mock('@/components/form', async () => {
  const actual = await vi.importActual<typeof import('@/components/form')>('@/components/form')
  return {
    ...actual,
    FormSelectField: ({ onValueChange }: { onValueChange: (v: string) => void }) => (
      <button type="button" onClick={() => onValueChange('female')}>pick gender</button>
    ),
  }
})

async function fill(user: ReturnType<typeof userEvent.setup>, first: string, last: string) {
  await user.click(screen.getByLabelText(/first name/i))
  await user.paste(first)
  await user.click(screen.getByLabelText(/last name/i))
  await user.paste(last)
}

describe('RegisterProfileForm', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    sessionStorage.clear()
  })

  const render = () => renderWithProviders(<RegisterProfileForm />, { route: '/register/profile', path: '/register/profile' })

  it('refuses a whitespace-only first name', async () => {
    const user = userEvent.setup()
    render()
    await fill(user, '   ', 'Doe')
    await user.click(screen.getByRole('button', { name: /create profile/i }))
    expect(await screen.findByText('First name is required')).toBeInTheDocument()
    expect(createMock).not.toHaveBeenCalled()
  })

  it('names the field and the limit when a name is over 100 characters', async () => {
    const user = userEvent.setup()
    render()
    await fill(user, 'Ada', 'b'.repeat(101))
    await user.click(screen.getByRole('button', { name: /create profile/i }))
    expect(await screen.findByText('Last name must be at most 100 characters')).toBeInTheDocument()
    expect(screen.queryByText(/last_name must be/)).not.toBeInTheDocument()
  })

  it('cuts the composed display name to the server limit for 100 + 100 characters', async () => {
    const user = userEvent.setup()
    createMock.mockResolvedValueOnce(undefined)
    render()
    await fill(user, 'a'.repeat(100), 'b'.repeat(100))
    await user.click(screen.getByRole('button', { name: 'pick gender' }))
    await user.click(screen.getByRole('button', { name: /create profile/i }))
    await waitFor(() => expect(createMock).toHaveBeenCalled())
    const sent = createMock.mock.calls[0][0]
    expect(sent.first_name).toHaveLength(100)
    expect(sent.last_name).toHaveLength(100)
    expect(Array.from(sent.display_name)).toHaveLength(100)
  })

  it('puts a server display_name error on the last-name field', async () => {
    const user = userEvent.setup()
    createMock.mockRejectedValueOnce({ message: 'Validation failed', responseData: { details: { display_name: 'Display name must be at most 100 characters' } } })
    render()
    await fill(user, 'Ada', 'Lovelace')
    await user.click(screen.getByRole('button', { name: 'pick gender' }))
    await user.click(screen.getByRole('button', { name: /create profile/i }))
    expect(await screen.findByText('Display name must be at most 100 characters')).toBeInTheDocument()
  })
})
