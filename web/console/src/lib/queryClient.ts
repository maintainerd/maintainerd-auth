/**
 * TanStack Query Client Configuration
 * Centralized configuration for React Query
 *
 * Who reports a failure (UIX-012), so each one is shown once:
 *  - a query: this client, with one toast, because a background read has no
 *    call site to report it. A page that renders its own error state sets
 *    `meta: { silent: true }` on the query instead.
 *  - a mutation: the caller (or the mutation hook), which knows whether the
 *    error belongs next to a field, in the form, or in a toast. Never here.
 */

import { QueryCache, QueryClient } from '@tanstack/react-query'
import { toast } from 'react-toastify'
import { isSilentError } from '@/services/api/errors'
import i18n from '@/i18n'

declare module '@tanstack/react-query' {
  interface Register {
    queryMeta: { silent?: boolean }
  }
}

// Statuses that represent a definitive client-side outcome — retrying them just
// wastes a round-trip and delays the error the user needs to see.
const NON_RETRYABLE_STATUSES = new Set([400, 401, 403, 404, 409, 422])

function statusOf(error: unknown): number | undefined {
  return (error as { status?: number } | null | undefined)?.status
}

function messageOf(error: unknown): string {
  if (error instanceof Error && error.message) return error.message
  if (typeof error === 'string' && error) return error
  if (error && typeof error === 'object' && 'message' in error) return String((error as { message: unknown }).message)
  return i18n.t('errors.status.other')
}

// Retry policy: never retry a definitive client error, otherwise allow a single
// retry for transient failures (network / 5xx).
function shouldRetry(failureCount: number, error: unknown): boolean {
  const status = statusOf(error)
  if (status !== undefined && NON_RETRYABLE_STATUSES.has(status)) return false
  return failureCount < 1
}

export const queryClient = new QueryClient({
  queryCache: new QueryCache({
    onError: (error, query) => {
      if (query.meta?.silent || isSilentError(error)) return
      // Deduped by message, so a burst of identical failures shows one toast.
      const message = messageOf(error)
      toast.error(message, { toastId: message })
    },
  }),
  defaultOptions: {
    queries: {
      // Without a connection a request fails at once and says so. The default
      // waits in silence: a list reads "nothing yet" and a save spins (UIX-365).
      networkMode: 'always',
      refetchOnReconnect: true,
      retry: shouldRetry,
      refetchOnWindowFocus: false,
      staleTime: 5 * 60 * 1000, // 5 minutes
    },
    mutations: {
      networkMode: 'always',
      // A write is never replayed on its own: a POST that failed after its side
      // effect (a stored row, a sent mail) would repeat it (UIX-295). A hook
      // whose mutation is idempotent can opt in with its own `retry`.
      retry: false,
    },
  },
})
