import { useEffect } from 'react'
import { useQueryClient, type QueryClient } from '@tanstack/react-query'
import { sessionQuery } from '@/app/boot'
import { fetchAccount } from '@/services'

/** Refusals come in bursts, one per query of a page; the account is read once for them. */
const REFRESH_PAUSE_MS = 10_000

function isForbidden(error: unknown): boolean {
  return (error as { status?: number } | null | undefined)?.status === 403
}

/** Reads the caller's account again. A read that fails changes nothing: signing out is not its call. */
export async function readRights(queryClient: QueryClient): Promise<void> {
  const account = await fetchAccount().catch(() => null)
  if (account) queryClient.setQueryData(sessionQuery.queryKey, account)
}

/**
 * Reads the caller's rights again when the server refuses something with 403
 * (UIX-353). Menus and buttons follow the permissions read at the start, so
 * somebody whose role changed since, by their own hand (a transferred
 * ownership) or another admin's, kept every menu of the old role until a reload.
 */
export function useFreshRights(): void {
  const queryClient = useQueryClient()
  useEffect(() => {
    let last = -Infinity
    const onRefusal = (error: unknown) => {
      if (!isForbidden(error) || Date.now() - last < REFRESH_PAUSE_MS) return
      last = Date.now()
      void readRights(queryClient)
    }
    const stops = [
      queryClient.getQueryCache().subscribe((event) => {
        if (event.type === 'updated' && event.action.type === 'error') onRefusal(event.action.error)
      }),
      queryClient.getMutationCache().subscribe((event) => {
        if (event.type === 'updated' && event.action.type === 'error') onRefusal(event.action.error)
      }),
    ]
    return () => stops.forEach((stop) => stop())
  }, [queryClient])
}
