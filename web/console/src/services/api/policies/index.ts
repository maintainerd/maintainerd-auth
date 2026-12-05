/**
 * Policy API
 * Handles policy-related API calls
 */

import { get, post, put, deleteRequest } from '../client'
import { API_ENDPOINTS } from '../config'
import type { ApiResponse } from '../types'
import type {
  PolicyListResponse,
  PolicyQueryParams,
  PolicyResponse,
  PolicyDetail,
  CreatePolicyRequest,
  UpdatePolicyRequest,
  UpdatePolicyStatusRequest,
  PolicyVersionHistory,
  PolicyVersionHistoryListResponse,
} from './types'
import type { ServiceListResponse, ServiceQueryParams } from '../services/types'
import { unwrap, assertSuccess } from '../_lib/unwrap'

/**
 * Fetch policies with optional filters and pagination
 */
export async function fetchPolicies(params?: PolicyQueryParams): Promise<PolicyListResponse> {
  const queryParams = new URLSearchParams()

  if (params) {
    Object.entries(params).forEach(([key, value]) => {
      if (value !== undefined && value !== null && value !== '') {
        queryParams.append(key, String(value))
      }
    })
  }

  const endpoint = `${API_ENDPOINTS.POLICY}${queryParams.toString() ? `?${queryParams.toString()}` : ''}`
  const response = await get<ApiResponse<PolicyListResponse>>(endpoint)

  const result = unwrap(response, 'components.services.failed.fetchPolicies')
  return {
    ...result,
    rows: result.rows ?? [],
  }
}

/**
 * Fetch a single policy by ID
 */
export async function fetchPolicyById(policyId: string): Promise<PolicyDetail> {
  const endpoint = `${API_ENDPOINTS.POLICY}/${policyId}`
  const response = await get<ApiResponse<PolicyDetail>>(endpoint)

  return unwrap(response, 'components.services.failed.fetchPolicy')
}

/**
 * Create a new policy
 */
export async function createPolicy(data: CreatePolicyRequest): Promise<PolicyResponse> {
  const endpoint = API_ENDPOINTS.POLICY
  const response = await post<ApiResponse<PolicyResponse>>(endpoint, data)

  return unwrap(response, 'components.services.failed.createPolicy')
}

/**
 * Update an existing policy
 */
export async function updatePolicy(policyId: string, data: UpdatePolicyRequest): Promise<PolicyResponse> {
  const endpoint = `${API_ENDPOINTS.POLICY}/${policyId}`
  const response = await put<ApiResponse<PolicyResponse>>(endpoint, data)

  return unwrap(response, 'components.services.failed.updatePolicy')
}

/**
 * Delete a policy
 */
export async function deletePolicy(policyId: string): Promise<void> {
  const endpoint = `${API_ENDPOINTS.POLICY}/${policyId}`
  const response = await deleteRequest<ApiResponse>(endpoint)

  assertSuccess(response, 'components.services.failed.deletePolicy')
}

/**
 * Update policy status
 */
export async function updatePolicyStatus(policyId: string, data: UpdatePolicyStatusRequest): Promise<PolicyResponse> {
  const endpoint = `${API_ENDPOINTS.POLICY}/${policyId}/status`
  const response = await put<ApiResponse<PolicyResponse>>(endpoint, data)

  return unwrap(response, 'components.services.failed.updatePolicyStatus')
}

/**
 * Fetch services that use a specific policy
 */
export async function fetchServicesByPolicy(policyId: string, params?: ServiceQueryParams): Promise<ServiceListResponse> {
  const queryParams = new URLSearchParams()

  if (params) {
    Object.entries(params).forEach(([key, value]) => {
      if (value !== undefined && value !== null && value !== '') {
        queryParams.append(key, String(value))
      }
    })
  }

  const endpoint = `${API_ENDPOINTS.POLICY}/${policyId}/services${queryParams.toString() ? `?${queryParams.toString()}` : ''}`
  const response = await get<ApiResponse<ServiceListResponse>>(endpoint)

  const result = unwrap(response, 'components.services.failed.fetchServices')
  return {
    ...result,
    rows: result.rows ?? [],
  }
}

/**
 * Fetch the version history of a policy
 */
export async function fetchPolicyHistory(policyId: string): Promise<PolicyVersionHistoryListResponse> {
  const endpoint = `${API_ENDPOINTS.POLICY_HISTORY(policyId)}`
  const response = await get<ApiResponse<PolicyVersionHistoryListResponse>>(endpoint)
  return unwrap(response, 'components.services.failed.fetchPolicyHistory')
}

/**
 * Fetch a specific version of a policy
 */
export async function fetchPolicyHistoryVersion(policyId: string, version: number): Promise<PolicyVersionHistory> {
  const endpoint = `${API_ENDPOINTS.POLICY_HISTORY(policyId)}/${version}`
  const response = await get<ApiResponse<PolicyVersionHistory>>(endpoint)
  return unwrap(response, 'components.services.failed.fetchPolicyVersion')
}
