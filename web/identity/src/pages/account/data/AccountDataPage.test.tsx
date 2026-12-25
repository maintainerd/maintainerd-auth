/** IDP-046: the export the server answers with is offered as a file, with no promise of an email. */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/utils'
import AccountDataPage from './AccountDataPage'

const { exportMock, showError } = vi.hoisted(() => ({ exportMock: vi.fn(), showError: vi.fn() }))
vi.mock('@/services/api/account', async () => ({
  ...(await vi.importActual<typeof import('@/services/api/account')>('@/services/api/account')),
  requestDataExport: exportMock,
}))
vi.mock('@/hooks/useToast', () => ({ useToast: () => ({ showError }) }))
vi.mock('@/components/layout/AccountLayout', () => ({ default: ({ children }: { children: React.ReactNode }) => children }))
vi.mock('./ConsentsCard', () => ({ ConsentsCard: () => null }))

const createObjectURL = vi.fn<(blob: Blob) => string>(() => 'blob:export')
const revokeObjectURL = vi.fn()
const original = { createObjectURL: URL.createObjectURL, revokeObjectURL: URL.revokeObjectURL }

beforeEach(() => {
  vi.clearAllMocks()
  Object.assign(URL, { createObjectURL, revokeObjectURL })
})
afterEach(() => void Object.assign(URL, original))

const show = () => renderWithProviders(<AccountDataPage />, { route: '/account/data', path: '/account/data' })

describe('AccountDataPage export', () => {
  it('offers exactly what the server answered as a JSON file, and drops it with the page', async () => {
    const data = { schema_version: '3', email: 'ana@example.com', records: { sessions: [{ id: 's1' }] } }
    exportMock.mockResolvedValue(data)
    const view = show()
    await userEvent.setup().click(screen.getByRole('button', { name: 'Request export' }))

    const link = await screen.findByRole('link', { name: 'Download your export' })
    expect(link).toHaveAttribute('href', 'blob:export')
    expect(link.getAttribute('download')).toMatch(/^account-data-\d{4}-\d{2}-\d{2}\.json$/)
    const blob = createObjectURL.mock.calls[0][0]
    expect(blob.type).toBe('application/json')
    expect(JSON.parse(await blob.text())).toEqual(data)
    expect(screen.queryByText(/email/i)).not.toBeInTheDocument()

    expect(revokeObjectURL).not.toHaveBeenCalled()
    view.unmount()
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:export')
  })

  it('reports a failed export and keeps the button', async () => {
    exportMock.mockRejectedValue(new Error('down'))
    show()
    await userEvent.setup().click(screen.getByRole('button', { name: 'Request export' }))
    await waitFor(() => expect(showError).toHaveBeenCalled())
    expect(screen.queryByRole('link', { name: 'Download your export' })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Request export' })).toBeEnabled()
  })
})
