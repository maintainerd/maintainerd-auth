import { useQuery, useMutation, useQueryClient, keepPreviousData } from "@tanstack/react-query"
import { get } from "@/services/api/client"
import i18n from "@/i18n"
import { API_ENDPOINTS } from "@/services/api/config"
import {
  fetchTenantById,
  createTenant,
  updateTenant,
  updateTenantStatus,
  deleteTenant,
} from "@/services/api/tenants"
import type {
  TenantEntity,
  TenantListParams,
  CreateTenantRequest,
  UpdateTenantRequest,
} from "@/services/api/tenants/types"
import type { ApiResponse, PaginatedResponse } from "@/services/api/types"

export interface TenantListResult {
  rows: TenantEntity[]
  total: number
}

async function fetchTenantsForListing(
  params: TenantListParams = {},
): Promise<TenantListResult> {
  const qp = new URLSearchParams()
  if (params.search) qp.set("search", params.search)
  if (params.name) qp.set("name", params.name)
  if (params.display_name) qp.set("display_name", params.display_name)
  if (params.description) qp.set("description", params.description)
  if (params.status) qp.set("status", params.status)
  if (params.is_system !== undefined) qp.set("is_system", String(params.is_system))
  if (params.page) qp.set("page", String(params.page))
  if (params.limit) qp.set("limit", String(params.limit))
  if (params.sort_by) qp.set("sort_by", params.sort_by)
  if (params.sort_order) qp.set("sort_order", params.sort_order)

  const url = `${API_ENDPOINTS.TENANT}s${qp.toString() ? `?${qp.toString()}` : ""}`
  const response = await get<ApiResponse<PaginatedResponse<TenantEntity>>>(url)

  if (!response.success || !response.data) {
    throw new Error(response.message || i18n.t("components.services.failed.fetchTenants"))
  }

  return { rows: response.data.rows, total: response.data.total }
}

export const tenantKeys = {
  all: ["tenants"] as const,
  lists: () => [...tenantKeys.all, "list"] as const,
  list: (params?: TenantListParams) => [...tenantKeys.lists(), params] as const,
  details: () => [...tenantKeys.all, "detail"] as const,
  detail: (id: string) => [...tenantKeys.details(), id] as const,
}

export function useTenants(params?: TenantListParams) {
  return useQuery({
    queryKey: tenantKeys.list(params),
    queryFn: () => fetchTenantsForListing(params),
    placeholderData: keepPreviousData,
  })
}

/** Single tenant by id — disabled until an id is available. */
export function useTenantById(tenantId?: string) {
  return useQuery({
    meta: { silent: true }, // the page says why the record did not load (UIX-371)
    queryKey: tenantKeys.detail(tenantId ?? ""),
    queryFn: () => fetchTenantById(tenantId as string),
    enabled: !!tenantId,
  })
}

export function useCreateTenant() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (data: CreateTenantRequest) => createTenant(data),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: tenantKeys.lists() })
    },
  })
}

export function useUpdateTenant() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: ({ tenantId, data }: { tenantId: string; data: UpdateTenantRequest }) =>
      updateTenant(tenantId, data),
    onSuccess: (_result, { tenantId }) => {
      queryClient.invalidateQueries({ queryKey: tenantKeys.lists() })
      queryClient.invalidateQueries({ queryKey: tenantKeys.detail(tenantId) })
    },
  })
}

export function useUpdateTenantStatus() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: ({ tenantId, status }: { tenantId: string; status: string }) =>
      updateTenantStatus(tenantId, status),
    // The details header reads the tenant's own query: without this it keeps the
    // old badge and the old menu after a change (UIX-265).
    onSuccess: (_result, { tenantId }) => {
      queryClient.invalidateQueries({ queryKey: tenantKeys.lists() })
      queryClient.invalidateQueries({ queryKey: tenantKeys.detail(tenantId) })
    },
  })
}

export function useDeleteTenant() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: ({ tenantId, confirmName }: { tenantId: string; confirmName: string }) => deleteTenant(tenantId, confirmName),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: tenantKeys.lists() })
    },
  })
}
