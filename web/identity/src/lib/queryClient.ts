/**
 * TanStack Query Client Configuration
 * Centralized configuration for React Query
 */

import { MutationCache, QueryCache, QueryClient } from '@tanstack/react-query'
import { checkSession } from '@/app/boot'
import { ApiError } from '@maintainerd/auth-platform/api/ApiError'

// A 401 that names another problem, such as a wrong current password, says
// nothing about the session.
function onError(error: unknown) {
  if (!(error instanceof ApiError) || error.status !== 401) return
  if (!error.code || error.code === 'invalid_token') void checkSession(queryClient)
}

export const queryClient: QueryClient = new QueryClient({
  queryCache: new QueryCache({ onError }),
  mutationCache: new MutationCache({ onError }),
  defaultOptions: {
    queries: {
      // Without a connection a request fails at once and says so. The default
      // waits in silence: a list reads "nothing yet" and a save spins (UIX-365).
      networkMode: 'always',
      refetchOnReconnect: true,
      retry: 1,
      refetchOnWindowFocus: false,
      staleTime: 5 * 60 * 1000, // 5 minutes
    },
    mutations: {
      networkMode: 'always',
    },
  },
})
