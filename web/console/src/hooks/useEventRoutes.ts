import { useMemo } from 'react'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import {
  fetchEventRoutes,
  fetchEventRouteById,
  createEventRoute,
  updateEventRoute,
  deleteEventRoute,
} from '@/services/api/event-routes'
import type {
  CreateEventRouteRequest,
  UpdateEventRouteRequest,
  EventRoute,
} from '@/services/api/event-routes/types'

export const eventRouteKeys = {
  all: ['event-routes'] as const,
  list: () => [...eventRouteKeys.all, 'list'] as const,
  detail: (id: string) => [...eventRouteKeys.all, 'detail', id] as const,
}

export function useEventRoutes() {
  return useQuery({
    queryKey: eventRouteKeys.list(),
    queryFn: fetchEventRoutes,
  })
}

/**
 * The shared listing's data hook. The API returns the tenant's whole route list
 * (at most one per event type), so search, the status filter, sorting and
 * paging run here over that one response.
 */
export function useEventRoutesList(params: Record<string, unknown>) {
  const query = useEventRoutes()
  const data = useMemo(() => {
    if (!query.data) return undefined
    const search = String(params.event_type_key ?? '').toLowerCase()
    const status = String(params.status ?? '')
    const sortBy = (params.sort_by as keyof EventRoute | undefined) ?? 'created_at'
    const dir = params.sort_order === 'desc' ? -1 : 1
    const page = Number(params.page ?? 1)
    const limit = Number(params.limit ?? 10)
    const rows = query.data
      .filter((r) => !search || r.event_type_key.toLowerCase().includes(search))
      .filter((r) => !status || (status === 'enabled') === r.enabled)
      .sort((a, b) => String(a[sortBy]).localeCompare(String(b[sortBy])) * dir)
    return { rows: rows.slice((page - 1) * limit, page * limit), total: rows.length }
  }, [query.data, params])
  return { data, isLoading: query.isLoading, error: query.error }
}

export function useEventRoute(routeId: string | undefined) {
  return useQuery({
    meta: { silent: true }, // the page says why the record did not load (UIX-371)
    queryKey: eventRouteKeys.detail(routeId ?? ''),
    queryFn: () => fetchEventRouteById(routeId!),
    enabled: !!routeId,
  })
}

export function useCreateEventRoute() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (data: CreateEventRouteRequest) => createEventRoute(data),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: eventRouteKeys.all })
    },
  })
}

export function useUpdateEventRoute() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: ({ uuid, data }: { uuid: string; data: UpdateEventRouteRequest }) =>
      updateEventRoute(uuid, data),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: eventRouteKeys.all })
    },
  })
}

export function useDeleteEventRoute() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (uuid: string) => deleteEventRoute(uuid),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: eventRouteKeys.all })
    },
  })
}
