/**
 * Permissions Hook
 * Custom hook for fetching permissions using TanStack Query
 */

import { useQuery, useMutation, useQueryClient, keepPreviousData } from '@tanstack/react-query'
import {
  fetchPermissions,
  createPermission,
  updatePermission,
  deletePermission,
} from '@/services/api/permissions'
import type {
  PermissionQueryParams,
  CreatePermissionRequest,
  UpdatePermissionRequest,
} from '@/services/api/permissions/types'
import { fetchAllPages, MAX_PAGE_SIZE } from '@/services/api/fetchAllPages'

/**
 * Query key factory for permissions
 */
export const permissionKeys = {
  all: ['permissions'] as const,
  lists: () => [...permissionKeys.all, 'list'] as const,
  list: (params?: PermissionQueryParams) => [...permissionKeys.lists(), params] as const,
  details: () => [...permissionKeys.all, 'detail'] as const,
  detail: (id: string) => [...permissionKeys.details(), id] as const,
}

/**
 * Hook to fetch permissions with optional filters.
 *
 * `options.enabled` lets a caller hold the request until it is actually wanted
 * (a closed dialog, a picker with no API chosen yet). Without it, callers had
 * to conditionally mount the whole component to avoid fetching every permission
 * in the system on page load.
 *
 * `keepPreviousData` keeps the current rows on screen while a new `name` search
 * resolves, so a server-side search does not blank the list on every keystroke.
 */
export function usePermissions(params?: PermissionQueryParams, options?: { enabled?: boolean }) {
  return useQuery({
    queryKey: permissionKeys.list(params),
    queryFn: () => fetchPermissions(params),
    placeholderData: keepPreviousData,
    enabled: options?.enabled,
  })
}

/** Every permission of one API: its page groups, searches and filters them (UIX-383). */
export function useAllApiPermissions(apiId: string) {
  return useQuery({
    meta: { silent: true }, // the page renders its own error state (UIX-012)
    queryKey: [...permissionKeys.lists(), 'all', apiId] as const,
    queryFn: () => fetchAllPages((page) => fetchPermissions({ api_id: apiId, page, limit: MAX_PAGE_SIZE, sort_by: 'name', sort_order: 'asc' })),
    enabled: !!apiId,
  })
}

/**
 * Hook to create a new permission
 */
export function useCreatePermission() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (data: CreatePermissionRequest) => createPermission(data),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: permissionKeys.lists() })
    },
  })
}

/**
 * Hook to update a permission
 */
export function useUpdatePermission() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: ({ permissionId, data }: { permissionId: string; data: UpdatePermissionRequest }) =>
      updatePermission(permissionId, data),
    onSuccess: (_, variables) => {
      queryClient.invalidateQueries({ queryKey: permissionKeys.detail(variables.permissionId) })
      queryClient.invalidateQueries({ queryKey: permissionKeys.lists() })
    },
  })
}

/**
 * Hook to delete a permission
 */
export function useDeletePermission() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (permissionId: string) => deletePermission(permissionId),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: permissionKeys.lists() })
    },
  })
}

