/**
 * Service API
 * Handles service-related API calls
 */

import { post, put, deleteRequest } from '../client'
import { createResourceApi } from '../_lib/resource'
import { API_ENDPOINTS } from '../config'
import type { ApiResponse } from '../types'
import type {
  ServiceListResponse,
  ServiceQueryParams,
  ServiceResponse,
  CreateServiceRequest,
  UpdateServiceRequest,
  UpdateServiceStatusRequest
} from './types'
import { unwrap, assertSuccess } from '../_lib/unwrap'

const serviceResource = createResourceApi<ServiceResponse, CreateServiceRequest, UpdateServiceRequest, ServiceListResponse>(API_ENDPOINTS.SERVICE, {
  list: 'components.services.failed.fetchServices',
  getById: 'components.services.failed.fetchService',
  create: 'components.services.failed.createService',
  update: 'components.services.failed.updateService',
  remove: 'components.services.failed.deleteService',
})

export const fetchServices = (params?: ServiceQueryParams): Promise<ServiceListResponse> =>
  serviceResource.list(params as Record<string, unknown> | undefined)
export const fetchServiceById = (serviceId: string): Promise<ServiceResponse> => serviceResource.getById(serviceId)
export const createService = (data: CreateServiceRequest): Promise<ServiceResponse> => serviceResource.create(data)
export const updateService = (serviceId: string, data: UpdateServiceRequest): Promise<ServiceResponse> =>
  serviceResource.update(serviceId, data)
export const deleteService = (serviceId: string): Promise<void> => serviceResource.remove(serviceId)

/**
 * Update service status
 */
export async function updateServiceStatus(serviceId: string, data: UpdateServiceStatusRequest): Promise<ServiceResponse> {
  const endpoint = `${API_ENDPOINTS.SERVICE}/${serviceId}/status`
  const response = await put<ApiResponse<ServiceResponse>>(endpoint, data)

  return unwrap(response, 'components.services.failed.updateServiceStatus')
}

/**
 * Assign a policy to a service
 */
export async function assignPolicyToService(serviceId: string, policyId: string): Promise<void> {
  const endpoint = `${API_ENDPOINTS.SERVICE}/${serviceId}/policies/${policyId}`
  const response = await post<ApiResponse>(endpoint)

  assertSuccess(response, 'components.services.failed.assignPolicyToService')
}

/**
 * Remove a policy from a service
 */
export async function removePolicyFromService(serviceId: string, policyId: string): Promise<void> {
  const endpoint = `${API_ENDPOINTS.SERVICE}/${serviceId}/policies/${policyId}`
  const response = await deleteRequest<ApiResponse>(endpoint)

  assertSuccess(response, 'components.services.failed.removePolicyFromService')
}
