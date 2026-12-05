/**
 * Setup Service
 * Service layer for setup-related API calls
 */
import { get, post } from '../client'
import { API_ENDPOINTS } from '../config'
import type {
  CreateTenantRequest,
  CreateTenantResponse,
  CreateAdminRequest,
  CreateAdminResponse,
  SetupStatusResponse,
  CompleteSetupResponse,
} from './types'

// The instance's SETUP_BOOTSTRAP_TOKEN, when status says one is required. Held
// in memory only (never storage), so it lives for this wizard run and no longer.
let setupToken = ''

export function setSetupToken(token: string): void {
  setupToken = token.trim()
}

export function getSetupToken(): string {
  return setupToken
}

function setupHeaders() {
  return setupToken ? { headers: { 'X-Setup-Token': setupToken } } : undefined
}

export async function createTenant(data: CreateTenantRequest): Promise<CreateTenantResponse> {
  return post<CreateTenantResponse>(API_ENDPOINTS.SETUP.CREATE_TENANT, data, setupHeaders())
}

export async function createAdmin(data: CreateAdminRequest): Promise<CreateAdminResponse> {
  return post<CreateAdminResponse>(API_ENDPOINTS.SETUP.CREATE_ADMIN, data, setupHeaders())
}

export async function getSetupStatus(): Promise<SetupStatusResponse> {
  return get<SetupStatusResponse>(API_ENDPOINTS.SETUP.STATUS)
}

export async function completeSetup(): Promise<CompleteSetupResponse> {
  return post<CompleteSetupResponse>(API_ENDPOINTS.SETUP.COMPLETE, {}, setupHeaders())
}

export async function getDefaultTenantMetadata() {
  return {
    application_logo_url: '',
    favicon_url: '',
    language: 'en',
    timezone: 'UTC',
    date_format: 'YYYY-MM-DD',
    time_format: '24h',
    privacy_policy_url: '',
    term_of_service_url: '',
  }
}

export async function createTenantWithDefaults(
  name: string,
  display_name: string,
  description: string,
): Promise<CreateTenantResponse> {
  const defaultMetadata = await getDefaultTenantMetadata()
  return createTenant({
    name,
    display_name,
    description,
    metadata: defaultMetadata,
  })
}
