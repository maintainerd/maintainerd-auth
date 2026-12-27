import { QueryClientProvider } from '@tanstack/react-query'
import { act, renderHook } from '@testing-library/react'
import type { ReactNode } from 'react'
import { MemoryRouter } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { sessionQuery } from '@/app/boot'
import { createTestQueryClient } from '@/test/utils'
import { useAuth } from './useAuth'

const services = vi.hoisted(() => ({ validateAuthentication: vi.fn(), login: vi.fn() }))
vi.mock('@/services', async (importOriginal) => ({ ...(await importOriginal<object>()), ...services }))

const known = { user_id: 'u-1', profiles: [{}] }
const limited = Object.assign(new Error('rate limit exceeded'), { status: 429 })

// UIX-354: "could not be read" is neither "signed out" nor "no session yet".
describe('useAuth when the account cannot be read', () => {
  const setup = () => {
    const client = createTestQueryClient({ account: known as never })
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={client}><MemoryRouter>{children}</MemoryRouter></QueryClientProvider>
    )
    return { client, hook: renderHook(() => useAuth(), { wrapper }).result }
  }
  beforeEach(() => {
    services.login.mockResolvedValue({ data: {} })
    services.validateAuthentication.mockRejectedValue(limited)
  })

  it('a sign-in fails with the reason', async () => {
    const { hook } = setup()
    await expect(hook.current.login('a@b.test', 'secret')).rejects.toMatchObject({ message: 'rate limit exceeded' })
  })

  it('a refresh keeps the account; only the verdict "no session" clears it', async () => {
    const { client, hook } = setup()
    await act(async () => expect(await hook.current.refreshAccount()).toBe(known))
    expect(client.getQueryData(sessionQuery.queryKey)).toBe(known)
    services.validateAuthentication.mockResolvedValue(null)
    await act(async () => expect(await hook.current.refreshAccount()).toBeNull())
    expect(client.getQueryData(sessionQuery.queryKey)).toBeNull()
  })
})
