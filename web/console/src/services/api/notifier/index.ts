import { get, put } from "../client"
import { unwrap } from "../_lib/unwrap"
import type { ApiResponse } from "../types"

// ── Types ────────────────────────────────────────────────────────────────────

export interface EmailConfig {
  email_config_id: string
  provider: string
  host: string
  port: number
  username: string
  from_address: string
  /** Whether a password is stored; the value is never sent. */
  password_set?: boolean
  from_name: string
  reply_to: string
  encryption: string
  logo_url: string
  status: string
  created_at: string
  updated_at: string
}

export interface EmailConfigUpdate {
  provider: string
  host?: string
  port?: number
  username?: string
  password?: string
  from_address: string
  from_name?: string
  reply_to?: string
  encryption?: string
  logo_url?: string
}

export async function fetchEmailConfig(): Promise<EmailConfig> {
  const r = await get<ApiResponse<EmailConfig>>("/email-config")
  return unwrap(r, 'components.services.failed.fetchEmailConfig')
}

export async function updateEmailConfig(data: EmailConfigUpdate): Promise<EmailConfig> {
  const r = await put<ApiResponse<EmailConfig>>("/email-config", data)
  return unwrap(r, 'components.services.failed.updateEmailConfig')
}

// ── Delivery status (is the channel configured enough to send?) ──────────────

export interface ConfigStatus {
  configured: boolean
  provider?: string
  status?: string
}

export async function fetchEmailConfigStatus(): Promise<ConfigStatus> {
  const r = await get<ApiResponse<ConfigStatus>>("/email-config/status")
  return unwrap(r, 'components.services.failed.fetchEmailConfigStatus')
}

// ── SMS Config ───────────────────────────────────────────────────────────────

export interface SMSConfig {
  sms_config_id: string
  provider: string
  account_sid: string
  from_number: string
  sender_id: string
  region?: string
  daily_send_limit: number
  status: string
  /** Providers this deployment accepts ("log" only in development, PLT-006). */
  allowed_providers?: string[]
  created_at: string
  updated_at: string
}

export interface SMSConfigUpdate {
  provider: string
  account_sid?: string
  auth_token?: string
  from_number?: string
  sender_id?: string
  region?: string
  daily_send_limit?: number
}

export async function fetchSMSConfig(): Promise<SMSConfig> {
  const r = await get<ApiResponse<SMSConfig>>("/sms-config")
  return unwrap(r, 'components.services.failed.fetchSMSConfig')
}

export async function updateSMSConfig(data: SMSConfigUpdate): Promise<SMSConfig> {
  const r = await put<ApiResponse<SMSConfig>>("/sms-config", data)
  return unwrap(r, 'components.services.failed.updateSMSConfig')
}
