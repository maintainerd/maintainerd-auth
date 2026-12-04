/**
 * UIX-112: keyboard and screen-reader basics of the sign-in flows.
 */
import { describe, expect, it, vi } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes, useNavigate } from 'react-router-dom'
import { FormPasswordField } from '@/components/form'
import { RouteAnnouncer } from './RouteAnnouncer'

vi.mock('@/hooks/useTenant', () => ({ useTenant: () => ({ currentTenant: { name: 'acme', display_name: 'Acme' } }) }))

describe('password visibility toggle', () => {
  it('is in the tab order and reports its state', async () => {
    const user = userEvent.setup()
    render(<FormPasswordField label="Password" />)

    await user.tab()
    expect(screen.getByLabelText('Password')).toHaveFocus()
    await user.tab()
    const toggle = screen.getByRole('button', { name: 'Show password' })
    expect(toggle).toHaveFocus()
    expect(toggle).toHaveAttribute('aria-pressed', 'false')

    await user.keyboard('{Enter}')
    expect(toggle).toHaveAttribute('aria-pressed', 'true')
    expect(screen.getByLabelText('Password')).toHaveAttribute('type', 'text')
  })
})

function Next() {
  const navigate = useNavigate()
  return <button onClick={() => navigate('/next')}>Go</button>
}

describe('RouteAnnouncer', () => {
  it('focuses the new page heading and titles the document after it', async () => {
    const user = userEvent.setup()
    render(
      <MemoryRouter initialEntries={['/start']}>
        <RouteAnnouncer />
        <Routes>
          <Route path="/start" element={<main><h1>Sign in</h1><Next /></main>} />
          <Route path="/next" element={<main><h1>Check your email</h1></main>} />
        </Routes>
      </MemoryRouter>,
    )

    await user.click(screen.getByRole('button', { name: 'Go' }))

    await waitFor(() => expect(screen.getByRole('heading', { name: 'Check your email' })).toHaveFocus())
    expect(document.title).toBe('Check your email – Acme')
  })
})
