/** A user named by an event. */
export interface AuthEventPerson {
  user_id: string
  name: string
  login: string
}

export interface AuthEvent {
  auth_event_id: string
  /** Who did it; absent when nobody was identified. */
  actor?: AuthEventPerson | null
  /** The user it was done to, when that is somebody else. */
  target?: AuthEventPerson | null
  ip_address: string
  user_agent?: string | null
  category: string
  event_type: string
  severity: string
  result: string
  description?: string | null
  error_reason?: string | null
  trace_id?: string | null
  metadata?: Record<string, unknown> | null
  created_at: string
}

export interface AuthEventQueryParams {
  category?: string
  event_type?: string
  severity?: string
  result?: string
  /** One term, matched against the event type or the address (UIX-275). */
  search?: string
  date_from?: string
  date_to?: string
  page?: number
  limit?: number
  sort_by?: string
  sort_order?: 'asc' | 'desc'
  after_id?: number
}

export interface AuthEventListResponse {
  rows: AuthEvent[]
  total: number
  page: number
  limit: number
  total_pages: number
  /** True when `total` is a lower bound: the server stopped counting at its cap (shown as "10,000+"). */
  total_is_estimate?: boolean
}

/** The filters `GET /auth-events/export` accepts. */
export interface AuthEventExportFilters {
  category?: string
  severity?: string
  result?: string
  event_type?: string
  ip_address?: string
  search?: string
  date_from?: string
  date_to?: string
}
