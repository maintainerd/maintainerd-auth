export interface OAuthAuthorizeResult {
  redirect_uri?: string
  consent_challenge?: string
}

/** No redirect_uri: nothing has ended yet, the browser must open the endpoint itself. */
export interface OAuthEndSessionResult {
  redirect_uri?: string
}

export interface OAuthConnection {
  identifier: string
  display_name: string
  provider: string
  provider_type: string
  is_default: boolean
  display_order: number
}

export interface OAuthConnections {
  password_enabled: boolean
  registration_enabled: boolean
  /** Passwordless email sign-in, opt-in per client. */
  magic_link_enabled?: boolean
  branding?: OAuthConnectionsBranding
  connections: OAuthConnection[]
}

export interface OAuthConnectionsBranding {
  branding_id: string
  company_name: string
  logo_url: string
  favicon_url: string
  layout: string
  support_url: string
  privacy_policy_url: string
  terms_of_service_url: string
  metadata: Record<string, unknown> | null
}

export interface OAuthConsentChallenge {
  challenge_id: string
  client_name: string
  client_id: string
  scopes: string[]
  redirect_uri: string
  expires_at: number
  /** The client's own identity links (UIX-109); absent when it has none. */
  client_logo_url?: string
  client_uri?: string
  policy_uri?: string
  tos_uri?: string
  /** The API the grant is for (RFC 8707): identifier and display name. */
  audience?: string
  audience_name?: string
}

/** A pending device or CIBA request, as the server recorded it (UIX-108). */
export interface OAuthPendingRequest {
  client_name: string
  client_id: string
  scopes: string[]
  binding_message?: string
  expires_at: number
}

export interface OAuthConsentDecisionResult {
  redirect_uri: string
}

export interface OAuthConsentGrant {
  consent_grant_id: string
  /** The application's own logo: an uploaded picture or a link. */
  client_logo_url?: string
  client_name: string
  client_id: string
  scopes: string[]
  granted_at: string
  updated_at: string
}
