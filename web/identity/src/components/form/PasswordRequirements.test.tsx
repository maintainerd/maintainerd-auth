/**
 * UIX-113: once the composition rules pass, the server's enforced policy
 * (strength score, context words, common passwords) drives the rest of the
 * checklist, so a fully ticked list is a password the server accepts.
 */
import type { ReactNode } from 'react'
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { render, screen } from '@testing-library/react'
import { QueryClientProvider } from '@tanstack/react-query'
import { createTestQueryClient } from '@/test/utils'
import { PasswordRequirements } from './PasswordRequirements'
import type { PasswordConfigPublic } from '@/services/api/tenants/types'

const { checkPasswordMock } = vi.hoisted(() => ({ checkPasswordMock: vi.fn() }))
vi.mock('@/services/api/auth', async () => {
  const actual = await vi.importActual<typeof import('@/services/api/auth')>('@/services/api/auth')
  return { ...actual, checkPassword: checkPasswordMock }
})

const config: PasswordConfigPublic = {
  min_length: 12, max_length: 128,
  require_uppercase: false, require_lowercase: false, require_number: false, require_symbol: false,
  min_strength_score: 2, reject_common_passwords: true, check_hibp: false,
}

// The server check runs through a query-client mutation.
function wrapper({ children }: { children: ReactNode }) {
  return <QueryClientProvider client={createTestQueryClient()}>{children}</QueryClientProvider>
}

describe('PasswordRequirements', () => {
  beforeEach(() => vi.clearAllMocks())

  it('does not ask the server while the local rules fail', () => {
    render(<PasswordRequirements password="short" config={config} />, { wrapper })
    expect(screen.getByText('Hard to guess')).toBeInTheDocument()
    expect(checkPasswordMock).not.toHaveBeenCalled()
  })

  it('shows the server strength verdict and its other refusals', async () => {
    checkPasswordMock.mockResolvedValue({ valid: false, message: 'password must not contain your email address', strength_score: 3, min_strength_score: 2 })
    render(<PasswordRequirements password="alicewonder-Zq9!x" config={config} identity={{ email: 'alicewonder@example.com' }} />, { wrapper })

    expect(await screen.findByText('Password must not contain your email address')).toBeInTheDocument()
    expect(screen.getByText('Hard to guess').closest('li')).toHaveClass('text-success-text')
    expect(checkPasswordMock).toHaveBeenCalledWith({ password: 'alicewonder-Zq9!x', email: 'alicewonder@example.com', username: undefined })
  })

  it('a weak password is not ticked', async () => {
    checkPasswordMock.mockResolvedValue({ valid: false, message: 'password strength score 1 is below the required minimum of 2', strength_score: 1, min_strength_score: 2 })
    render(<PasswordRequirements password="aaaaaaaaaaaa" config={config} />, { wrapper })

    await vi.waitFor(() => expect(checkPasswordMock).toHaveBeenCalled())
    await vi.waitFor(() => expect(screen.getByText('Hard to guess').closest('li')).not.toHaveClass('text-success-text'))
    expect(screen.queryByText(/strength score/)).not.toBeInTheDocument()
  })
})
