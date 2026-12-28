import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it } from 'vitest'
import { createTestQueryClient } from '@/test/utils'
import ServiceUnavailablePage from './ServiceUnavailablePage'

const open = (state?: unknown) =>
  render(
    <QueryClientProvider client={createTestQueryClient()}>
      <MemoryRouter initialEntries={[{ pathname: '/service-unavailable', state }]}>
        <ServiceUnavailablePage />
      </MemoryRouter>
    </QueryClientProvider>,
  )

describe('ServiceUnavailablePage (TEN-033)', () => {
  it('says that the servers do not answer', () => {
    open()
    expect(screen.getByRole('heading', { name: 'Service unavailable' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument()
  })

  it("shows the tenant's maintenance message as plain text, and the end when there is one", () => {
    open({ from: '/login', maintenance: { message: 'Back at 5. <b>Sorry</b>', until: Date.UTC(2027, 0, 2, 12) } })
    expect(screen.getByRole('heading', { name: 'Under maintenance' })).toBeInTheDocument()
    expect(screen.getByText('Back at 5. <b>Sorry</b>')).toBeInTheDocument()
    expect(screen.getByText(/Expected to be back: Jan 2, 2027/)).toBeInTheDocument()
  })

  it('has words of its own when the tenant gave none', () => {
    open({ from: '/login', maintenance: {} })
    expect(screen.getByText('This service is under maintenance. Please try again later.')).toBeInTheDocument()
    expect(screen.queryByText(/Expected/)).not.toBeInTheDocument()
  })
})
