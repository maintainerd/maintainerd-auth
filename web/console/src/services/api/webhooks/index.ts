/**
 * Webhook API Service
 * Service for managing webhook-endpoint API calls.
 */

import i18n from '@/i18n'
import { get, post, patch, deleteRequest } from '../client'
import { createResourceApi } from '../_lib/resource'
import { API_ENDPOINTS } from '../config'
import type { ApiResponse } from '../types'
import type {
  WebhookQueryParams,
  WebhookListResponse,
  Webhook,
  CreateWebhookRequest,
  UpdateWebhookRequest,
  UpdateWebhookStatusRequest,
  WebhookSubscription,
  SetWebhookSubscriptionRequest,
} from './types'
import { unwrap, assertSuccess } from '../_lib/unwrap'

const webhookResource = createResourceApi<Webhook, CreateWebhookRequest, UpdateWebhookRequest, WebhookListResponse>(API_ENDPOINTS.WEBHOOK_ENDPOINT, {
  list: 'components.services.failed.fetchWebhooks',
  getById: 'components.services.failed.fetchWebhook',
  create: 'components.services.failed.createWebhook',
  update: 'components.services.failed.updateWebhook',
  remove: 'components.services.failed.deleteWebhook',
})

export const fetchWebhooks = (params?: WebhookQueryParams): Promise<WebhookListResponse> =>
  webhookResource.list(params as Record<string, unknown> | undefined)
export const fetchWebhookById = (webhookId: string): Promise<Webhook> => webhookResource.getById(webhookId)
export const createWebhook = (data: CreateWebhookRequest): Promise<Webhook> => webhookResource.create(data)
export const updateWebhook = (webhookId: string, data: UpdateWebhookRequest): Promise<Webhook> =>
  webhookResource.update(webhookId, data)
export const deleteWebhook = (webhookId: string): Promise<void> => webhookResource.remove(webhookId)

/**
 * Update a webhook endpoint's status (enable/disable). Uses PATCH.
 */
export async function updateWebhookStatus(
  webhookId: string,
  data: UpdateWebhookStatusRequest,
): Promise<Webhook> {
  const endpoint = `${API_ENDPOINTS.WEBHOOK_ENDPOINT}/${webhookId}/status`
  const response = await patch<ApiResponse<Webhook>>(endpoint, data)

  return unwrap(response, 'components.services.failed.updateWebhookStatus')
}

/**
 * Fetch subscriptions (event type UUIDs) for a webhook endpoint.
 */
export async function fetchWebhookSubscriptions(webhookId: string): Promise<WebhookSubscription[]> {
  const endpoint = `${API_ENDPOINTS.WEBHOOK_ENDPOINT}/${webhookId}/subscriptions`
  const response = await get<ApiResponse<WebhookSubscription[]>>(endpoint)

  return unwrap(response, 'components.services.failed.fetchWebhookSubscriptions')
}

/**
 * Add an event type subscription to a webhook endpoint.
 */
export async function addWebhookSubscription(
  webhookId: string,
  data: SetWebhookSubscriptionRequest,
): Promise<WebhookSubscription> {
  const endpoint = `${API_ENDPOINTS.WEBHOOK_ENDPOINT}/${webhookId}/subscriptions`
  const response = await post<ApiResponse<WebhookSubscription>>(endpoint, data)

  return unwrap(response, 'components.services.failed.addSubscription')
}

/**
 * Remove an event type subscription from a webhook endpoint.
 */
export async function removeWebhookSubscription(
  webhookId: string,
  data: SetWebhookSubscriptionRequest,
): Promise<void> {
  const endpoint = `${API_ENDPOINTS.WEBHOOK_ENDPOINT}/${webhookId}/subscriptions`
  const response = await deleteRequest<ApiResponse<void>>(endpoint, { data })

  assertSuccess(response, 'components.services.failed.removeSubscription')
}

// Delivery lifecycle states emitted by the backend: `pending` (queued/awaiting
// retry), `success`, or `dead_letter` (retries exhausted or endpoint quarantined).
export type DeliveryFinalStatus = 'pending' | 'success' | 'dead_letter'

export interface DeliveryHistoryItem {
  delivery_history_id: string
  /** The outbox event this delivery carried — the id POST /webhook-replay replays. */
  event_id: string
  event_type: string
  attempt_count: number
  final_status: DeliveryFinalStatus
  response_status?: number | null
  response_summary?: string
  is_replay: boolean
  created_at: string
}

export async function fetchDeliveryHistory(webhookId: string): Promise<DeliveryHistoryItem[]> {
  const response = await get<ApiResponse<DeliveryHistoryItem[]>>(
    `${API_ENDPOINTS.WEBHOOK_ENDPOINT}/${webhookId}/deliveries`
  )
  return response.data ?? []
}

// The backend replays an EVENT to ONE endpoint: its replayRequestDTO reads `event_id`
// and `webhook_endpoint_id`. Without the endpoint id the server would refuse the call
// (it used to replay to every active endpoint of the tenant, UIX-292).
export async function replayDelivery(webhookId: string, eventId: string): Promise<{ message: string }> {
  const response = await post<ApiResponse<{ message: string }>>(API_ENDPOINTS.WEBHOOK_REPLAY, {
    event_id: eventId,
    webhook_endpoint_id: webhookId,
  })
  return response.data ?? { message: response.message ?? i18n.t("components.services.replayInitiated") }
}
