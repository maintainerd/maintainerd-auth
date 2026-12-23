/**
 * Setup API Types
 * Type definitions for setup-related API requests and responses
 */
import type { ApiResponse } from '../types'

export interface CreateTenantRequest {
  name: string
  display_name: string
  description?: string
  metadata?: {
    application_logo_url?: string
    favicon_url?: string
    language?: string
    timezone?: string
    date_format?: string
    time_format?: string
    privacy_policy_url?: string
    term_of_service_url?: string
  }
}

export interface TenantData {
  tenant_id: string
  name: string
  display_name: string
  description: string
  identifier: string
  status: string
  is_public: boolean
  is_system: boolean
  metadata: Record<string, unknown> | null
  created_at: string
  updated_at: string
}

export type CreateTenantResponse = ApiResponse<TenantData>

export interface CreateAdminRequest {
  // Optional: the server derives the username from the email (AUN-023).
  username?: string
  fullname?: string
  password: string
  email: string
}

export interface AdminData {
  user_id: string
  username: string
  fullname: string
  email: string
  phone: string
  is_email_verified: boolean
  is_phone_verified: boolean
  is_profile_completed: boolean
  is_account_completed: boolean
  status: string
  metadata: Record<string, unknown> | null
  created_at: string
  updated_at: string
}

export type CreateAdminResponse = ApiResponse<AdminData>

export interface SetupStatusData {
  is_tenant_setup: boolean
  is_admin_setup: boolean
  is_profile_setup: boolean
  is_setup_complete: boolean
  // The control plane owns tenant lifecycle; the console shows it read-only.
  controlled?: boolean
  // The instance has SETUP_BOOTSTRAP_TOKEN set: every setup call must send it.
  setup_token_required?: boolean
}

export type SetupStatusResponse = ApiResponse<SetupStatusData>

export interface CompleteSetupData {
  is_setup_complete: boolean
}

export type CompleteSetupResponse = ApiResponse<CompleteSetupData>
