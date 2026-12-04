import { get, put } from '@/services'
import type { RateLimitConfig, RateLimitConfigPayload, RateLimitConfigResponse } from './types'
import { assertSuccess } from '../_lib/unwrap'

export async function fetchRateLimitConfig(): Promise<RateLimitConfig> {
  const response = await get<RateLimitConfigResponse>('/tenant-settings/rate-limit')
  assertSuccess(response, 'fetch rate limit config')
  return response.data
}

export async function updateRateLimitConfig(data: RateLimitConfigPayload): Promise<RateLimitConfig> {
  const response = await put<RateLimitConfigResponse>('/tenant-settings/rate-limit', data)
  assertSuccess(response, 'update rate limit config')
  return response.data
}
