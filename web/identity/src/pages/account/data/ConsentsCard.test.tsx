/** UIX-115: the user sees the consents they gave and can withdraw one. */
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/utils'
import { ConsentsCard } from './ConsentsCard'
import { currentConsents } from './currentConsents'

const { fetchMock, withdrawMock } = vi.hoisted(() => ({ fetchMock: vi.fn(), withdrawMock: vi.fn() }))
vi.mock('@/services/api/account', () => ({ fetchConsents: fetchMock, withdrawConsent: withdrawMock }))

const entry = (consent_type: string, accepted: boolean, created_at: string) =>
  ({ uuid: created_at, consent_type, policy_version: '1', accepted, created_at }) as never

describe('ConsentsCard', () => {
  beforeEach(() => vi.clearAllMocks())

  it('keeps only the newest decision per consent type', () => {
    const latest = currentConsents([
      entry('privacy_policy', true, '2026-01-01T00:00:00Z'),
      entry('privacy_policy', false, '2026-02-01T00:00:00Z'),
      entry('terms_of_service', true, '2026-01-01T00:00:00Z'),
    ])
    expect(latest.map((c) => [c.consent_type, c.accepted])).toEqual([['privacy_policy', false], ['terms_of_service', true]])
  })

  it('offers withdrawal only for a consent still given', async () => {
    fetchMock.mockResolvedValue([
      entry('terms_of_service', true, '2026-01-01T00:00:00Z'),
      entry('privacy_policy', false, '2026-02-01T00:00:00Z'),
    ])
    withdrawMock.mockResolvedValue(undefined)
    const user = userEvent.setup()
    renderWithProviders(<ConsentsCard />, { route: '/', path: '/' })

    expect(await screen.findByText('Terms of service')).toBeInTheDocument()
    expect(screen.getByText('Privacy policy')).toBeInTheDocument()
    const buttons = screen.getAllByRole('button', { name: 'Withdraw' })
    expect(buttons).toHaveLength(1)
    await user.click(buttons[0])
    await waitFor(() => expect(withdrawMock).toHaveBeenCalledWith('terms_of_service'))
  })

  it('a withdrawn consent row has no button at all, so none without a name (UIX-318)', async () => {
    fetchMock.mockResolvedValue([entry('privacy_policy', false, '2026-02-01T00:00:00Z')])
    renderWithProviders(<ConsentsCard />, { route: '/', path: '/' })

    expect(await screen.findByText('Privacy policy')).toBeInTheDocument()
    expect(screen.queryAllByRole('button')).toHaveLength(0)
  })

  it('a double click on Withdraw sends one request (UIX-306)', async () => {
    fetchMock.mockResolvedValue([entry('terms_of_service', true, '2026-01-01T00:00:00Z')])
    let release!: () => void
    withdrawMock.mockImplementation(() => new Promise<void>((resolve) => { release = resolve }))
    const user = userEvent.setup()
    renderWithProviders(<ConsentsCard />, { route: '/', path: '/' })

    await user.dblClick(await screen.findByRole('button', { name: 'Withdraw' }))
    expect(withdrawMock).toHaveBeenCalledTimes(1)
    release()
  })
})
