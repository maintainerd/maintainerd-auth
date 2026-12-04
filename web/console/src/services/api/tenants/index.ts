/**
 * Tenant Service
 * Handles tenant API calls and storage operations
 */

import { get, post, put, deleteRequest } from '../client'
import { API_ENDPOINTS } from '../config'
import type {
  TenantEntity,
  TenantResponse,
  CreateTenantRequest,
  UpdateTenantRequest,
  TenantBootstrapData,
  TenantBootstrapResponse,
} from './types'

/**
 * Bootstrap the console for the current host.
 *
 * Calls the CONTROL plane `GET /api/v1/tenant?domain=<host>` via the same `get()`
 * client every other console admin call uses, which resolves the tenant from the
 * FULL host (the console no longer parses a slug client-side) and returns the
 * tenant summary, branding, surface, the per-tenant identity/console origins,
 * and — for a console host — the tenant's CONSOLE OAuth client used to start the
 * login flow.
 *
 * IMPORTANT: the `?domain=` form is what returns this shape; omitting it returns
 * the legacy shape without a client. Always pass the domain.
 */
export async function fetchTenantBootstrap(domain: string): Promise<TenantBootstrapData> {
  const query = new URLSearchParams({ domain }).toString()
  const response = await get<TenantBootstrapResponse>(`${API_ENDPOINTS.TENANT}?${query}`)
  if (!response.success || !response.data) {
    throw new Error(
      typeof response.error === 'string' ? response.error : 'Failed to bootstrap tenant',
    )
  }
  return response.data
}

/**
 * Fetch tenant by ID
 * @param tenantId - Tenant ID
 * @returns Promise<TenantEntity>
 */
export async function fetchTenantById(tenantId: string): Promise<TenantEntity> {
  const response = await get<TenantResponse>(`${API_ENDPOINTS.TENANT}s/${tenantId}`)

  if (response.success && response.data) {
    return response.data
  }

  throw new Error(`Failed to fetch tenant with ID: ${tenantId}`)
}

/**
 * Create a new tenant
 * @param data - Tenant creation data
 * @returns Promise<TenantEntity>
 */
export async function createTenant(data: CreateTenantRequest): Promise<TenantEntity> {
  const response = await post<TenantResponse>(`${API_ENDPOINTS.TENANT}s`, data)

  if (response.success && response.data) {
    return response.data
  }

  throw new Error('Failed to create tenant')
}

/**
 * Update tenant
 * @param tenantId - Tenant ID
 * @param data - Tenant update data
 * @returns Promise<TenantEntity>
 */
export async function updateTenant(tenantId: string, data: UpdateTenantRequest): Promise<TenantEntity> {
  const response = await put<TenantResponse>(`${API_ENDPOINTS.TENANT}s/${tenantId}`, data)

  if (response.success && response.data) {
    return response.data
  }

  throw new Error('Failed to update tenant')
}

/**
 * Delete tenant
 * @param tenantId - Tenant ID
 * @returns Promise<void>
 */
export async function updateTenantStatus(
  tenantId: string,
  status: string,
): Promise<void> {
  await put(`${API_ENDPOINTS.TENANT}s/${tenantId}/status`, { status })
}

/**
 * Deletes a tenant. The backend requires `confirm_name` to repeat the tenant's
 * name (its slug), so a mistyped id cannot delete the wrong tenant.
 */
export async function deleteTenant(tenantId: string, confirmName: string): Promise<void> {
  await deleteRequest(`${API_ENDPOINTS.TENANT}s/${tenantId}`, { data: { confirm_name: confirmName } })
}

/**
 * Fetch default tenant
 * @returns Promise<TenantEntity>
 */
export async function fetchDefaultTenant(): Promise<TenantEntity> {
  const response = await get<TenantResponse>(API_ENDPOINTS.TENANT)

  if (response.success && response.data) {
    return response.data
  }

  throw new Error('Failed to fetch default tenant')
}

/**
 * Fetch tenant by identifier
 * @param identifier - Tenant identifier
 * @returns Promise<TenantEntity>
 */
export async function fetchTenantByIdentifier(identifier: string): Promise<TenantEntity> {
  const response = await get<TenantResponse>(`${API_ENDPOINTS.TENANT}/${identifier}`)

  if (response.success && response.data) {
    return response.data
  }

  throw new Error(`Failed to fetch tenant with identifier: ${identifier}`)
}

/**
 * Fetch tenant based on identifier (or default if no identifier)
 * @param identifier - Optional tenant identifier
 * @returns Promise<TenantEntity>
 */
export async function fetchTenant(identifier?: string): Promise<TenantEntity> {
  if (identifier) {
    return await fetchTenantByIdentifier(identifier)
  } else {
    return await fetchDefaultTenant()
  }
}
