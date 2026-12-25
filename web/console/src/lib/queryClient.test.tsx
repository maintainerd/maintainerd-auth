import { describe, expect, it, vi, beforeEach } from 'vitest'
import type { ReactNode } from 'react'
import { act, renderHook, waitFor } from '@testing-library/react'
import { QueryClientProvider, useMutation, useQuery } from '@tanstack/react-query'
import { toast } from 'react-toastify'
import { useToast } from '@/hooks/useToast'
import { ApiError } from '@/services/api/client'
import { STEP_UP_CANCELLED } from '@/services/api/errors'
import { queryClient } from './queryClient'

vi.mock('react-toastify', () => ({ toast: { error: vi.fn(), success: vi.fn(), info: vi.fn(), warning: vi.fn() } }))

const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
const conflict = () => new ApiError({ message: 'Name already taken', status: 409 })

beforeEach(() => {
  queryClient.clear()
  vi.mocked(toast.error).mockClear()
})

describe('one owner per failure (UIX-012)', () => {
  it('a failed save that its caller reports shows exactly one toast', async () => {
    const { result } = renderHook(() => ({ save: useMutation({ mutationFn: () => Promise.reject(conflict()) }), toast: useToast() }), { wrapper })
    await act(async () => {
      try {
        await result.current.save.mutateAsync()
      } catch (error) {
        result.current.toast.showError(error)
      }
    })
    expect(toast.error).toHaveBeenCalledTimes(1)
    expect(toast.error).toHaveBeenCalledWith('Name already taken', { toastId: 'Name already taken' })
  })

  it('a cancelled step-up shows nothing', async () => {
    const cancelled = new ApiError({ message: 'Verification was cancelled. Nothing was changed.', status: 403, code: STEP_UP_CANCELLED })
    const { result } = renderHook(() => ({ save: useMutation({ mutationFn: () => Promise.reject(cancelled) }), toast: useToast() }), { wrapper })
    await act(async () => {
      await result.current.save.mutateAsync().catch(result.current.toast.showError)
    })
    expect(toast.error).not.toHaveBeenCalled()
  })

  it('a failed background read toasts once', async () => {
    renderHook(() => useQuery({ queryKey: ['loud'], queryFn: () => Promise.reject(conflict()) }), { wrapper })
    await waitFor(() => expect(toast.error).toHaveBeenCalledTimes(1))
  })

  it('a read whose page renders the error itself does not toast', async () => {
    const { result } = renderHook(
      () => useQuery({ queryKey: ['quiet'], queryFn: () => Promise.reject(conflict()), meta: { silent: true } }),
      { wrapper },
    )
    await waitFor(() => expect(result.current.isError).toBe(true))
    expect(toast.error).not.toHaveBeenCalled()
  })
})

describe('retry policy (UIX-295)', () => {
  it('sends a mutation that fails with a 5xx exactly once', async () => {
    const mutationFn = vi.fn().mockRejectedValue(new ApiError({ message: 'boom', status: 500 }))
    const { result } = renderHook(() => useMutation({ mutationFn }), { wrapper })
    await act(async () => {
      await result.current.mutateAsync(undefined).catch(() => undefined)
    })
    expect(mutationFn).toHaveBeenCalledTimes(1)
  })

  it('still retries a read once on a 5xx and never on a 4xx', () => {
    const retry = queryClient.getDefaultOptions().queries?.retry as (count: number, error: unknown) => boolean
    expect(retry(0, { status: 500 })).toBe(true)
    expect(retry(1, { status: 500 })).toBe(false)
    expect(retry(0, { status: 409 })).toBe(false)
  })
})
