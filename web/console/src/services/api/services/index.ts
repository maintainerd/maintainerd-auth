/**
 * Service API
 * Handles service-related API calls
 */

import { get, post, put, deleteRequest } from '../client'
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

/**
 * Fetch services with optional filters and pagination
 */
export async function fetchServices(params?: ServiceQueryParams): Promise<ServiceListResponse> {
  const queryParams = new URLSearchParams()

  if (params) {
    Object.entries(params).forEach(([key, value]) => {
      if (value !== undefined && value !== null && value !== '') {
        queryParams.append(key, String(value))
      }
    })
  }

  const endpoint = `${API_ENDPOINTS.SERVICE}${queryParams.toString() ? `?${queryParams.toString()}` : ''}`
  const response = await get<ApiResponse<ServiceListResponse>>(endpoint)

  return unwrap(response, 'fetch services')
}

/**
 * Fetch a single service by ID
 */
export async function fetchServiceById(serviceId: string): Promise<ServiceResponse> {
  const endpoint = `${API_ENDPOINTS.SERVICE}/${serviceId}`
  const response = await get<ApiResponse<ServiceResponse>>(endpoint)

  return unwrap(response, 'fetch service')
}

/**
 * Create a new service
 */
export async function createService(data: CreateServiceRequest): Promise<ServiceResponse> {
  const endpoint = API_ENDPOINTS.SERVICE
  const response = await post<ApiResponse<ServiceResponse>>(endpoint, data)

  return unwrap(response, 'create service')
}

/**
 * Update an existing service
 */
export async function updateService(serviceId: string, data: UpdateServiceRequest): Promise<ServiceResponse> {
  const endpoint = `${API_ENDPOINTS.SERVICE}/${serviceId}`
  const response = await put<ApiResponse<ServiceResponse>>(endpoint, data)

  return unwrap(response, 'update service')
}

/**
 * Delete a service
 */
export async function deleteService(serviceId: string): Promise<void> {
  const endpoint = `${API_ENDPOINTS.SERVICE}/${serviceId}`
  const response = await deleteRequest<ApiResponse<void>>(endpoint)

  assertSuccess(response, 'delete service')
}

/**
 * Update service status
 */
export async function updateServiceStatus(serviceId: string, data: UpdateServiceStatusRequest): Promise<ServiceResponse> {
  const endpoint = `${API_ENDPOINTS.SERVICE}/${serviceId}/status`
  const response = await put<ApiResponse<ServiceResponse>>(endpoint, data)

  return unwrap(response, 'update service status')
}

/**
 * Assign a policy to a service
 */
export async function assignPolicyToService(serviceId: string, policyId: string): Promise<void> {
  const endpoint = `${API_ENDPOINTS.SERVICE}/${serviceId}/policies/${policyId}`
  const response = await post<ApiResponse>(endpoint)

  assertSuccess(response, 'assign policy to service')
}

/**
 * Remove a policy from a service
 */
export async function removePolicyFromService(serviceId: string, policyId: string): Promise<void> {
  const endpoint = `${API_ENDPOINTS.SERVICE}/${serviceId}/policies/${policyId}`
  const response = await deleteRequest<ApiResponse>(endpoint)

  assertSuccess(response, 'remove policy from service')
}
