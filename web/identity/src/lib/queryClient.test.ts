import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '@maintainerd/auth-platform/api/ApiError'
import { checkSession } from '@/app/boot'
import { queryClient } from './queryClient'

vi.mock('@/app/boot', () => ({ checkSession: vi.fn() }))

const fail = (error: unknown) => queryClient.fetchQuery({ queryKey: ['x'], queryFn: () => Promise.reject(error), retry: false }).catch(() => undefined)

describe('a refused request rechecks the session (UIX-356)', () => {
  beforeEach(() => vi.mocked(checkSession).mockClear())

  it('for a query and a mutation', async () => {
    await fail(new ApiError({ message: 'no', status: 401 }))
    expect(checkSession).toHaveBeenCalledWith(queryClient)
    const mutation = queryClient.getMutationCache().build(queryClient, {
      mutationFn: () => Promise.reject(new ApiError({ message: 'no', status: 401, code: 'invalid_token' })),
    })
    await mutation.execute(undefined).catch(() => undefined)
    expect(checkSession).toHaveBeenCalledTimes(2)
  })

  it('not for a wrong password, another status or another error', async () => {
    await fail(new ApiError({ message: 'wrong', status: 401, code: 'invalid_password' }))
    await fail(new ApiError({ message: 'down', status: 500 }))
    await fail(new Error('boom'))
    expect(checkSession).not.toHaveBeenCalled()
  })
})
