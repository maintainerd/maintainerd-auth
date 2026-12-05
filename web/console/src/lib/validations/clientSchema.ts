/**
 * Client Form Validation Schema
 *
 * Kept in LOCK-STEP with the backend so the two never disagree about what a valid
 * client is. Backend counterparts:
 *   - internal/client/validation_client.go  — per-field rules
 *   - internal/client/client_matrix.go      — the cross-field validity matrix
 *   - internal/client/redirect_match.go     — redirect-URI rules per client type
 *   - migration/019_create_clients_table.go — CHECK constraints
 *
 * A client's fields are only coherent as a combination: client_type decides
 * whether a secret can exist, which auth methods are legal, which grants make
 * sense, and what a redirect URI may look like. Validating each field alone lets
 * an operator save a client that can never authenticate, so the cross-field rules
 * live here too rather than being discovered as a 400 on save.
 */

import * as yup from 'yup'
import i18n, { lazyT } from '@/i18n'

// ─── Enumerations (mirror the DB CHECK constraints) ─────────────────────────

export const CLIENT_TYPES = ['traditional', 'spa', 'mobile', 'm2m'] as const
export type ClientTypeValue = (typeof CLIENT_TYPES)[number]

/** Public clients cannot keep a secret: their code is readable by the user. */
export const PUBLIC_CLIENT_TYPES: readonly ClientTypeValue[] = ['spa', 'mobile']

export const isPublicClientType = (t?: string): boolean =>
  PUBLIC_CLIENT_TYPES.includes(t as ClientTypeValue)

/**
 * Auth methods the token endpoint can actually perform.
 *
 * tls_client_auth and self_signed_tls_client_auth are deliberately ABSENT: the
 * registry and the CHECK constraint accept them, but there is no
 * certificate-binding implementation, so the backend now refuses them at write
 * time. Offering them here would only produce a client that cannot authenticate.
 */
export const CLIENT_AUTH_METHODS = [
  'none',
  'client_secret_basic',
  'client_secret_post',
  'client_secret_jwt',
  'private_key_jwt',
] as const
export type ClientAuthMethod = (typeof CLIENT_AUTH_METHODS)[number]

/** Methods that authenticate with the shared secret, so one must exist. */
export const SECRET_BASED_AUTH_METHODS: readonly ClientAuthMethod[] = [
  'client_secret_basic',
  'client_secret_post',
  'client_secret_jwt',
]

export const authMethodRequiresSecret = (m?: string): boolean =>
  SECRET_BASED_AUTH_METHODS.includes(m as ClientAuthMethod)

// ─── Field-level patterns ───────────────────────────────────────────────────

/** Mirrors clientDomainPattern: a bare hostname or an absolute https URL. */
const DOMAIN_PATTERN =
  /^(https:\/\/)?[a-zA-Z0-9]([a-zA-Z0-9.-]*[a-zA-Z0-9])?(:[0-9]{1,5})?(\/.*)?$/

const CLIENT_NAME_PATTERN = /^[a-z0-9\-_]+$/

/** Reverse-domain private-use scheme, per RFC 8252 §7.1 (e.g. com.example.app). */
const REVERSE_DOMAIN_SCHEME = /^[a-z0-9]+(\.[a-z0-9-]+)+$/

const LOOPBACK_HOSTS = new Set(['127.0.0.1', '[::1]', '::1'])

/**
 * Validates a redirect URI the way the backend does at registration time
 * (ValidateRegisteredRedirectURI). Returns null when valid, else the reason.
 *
 * The rules differ per client type, which is why this cannot be a single regex:
 * a mobile app legitimately receives the response on a private-use scheme or an
 * ephemeral loopback port, while a browser client must use https.
 */
export function validateRedirectUri(
  clientType: string | undefined,
  raw: string
): string | null {
  const value = raw.trim()
  if (!value) return i18n.t('validation.client.redirectUriRequired')

  // Code-executing schemes would turn an open redirect into script execution.
  const lower = value.toLowerCase()
  for (const scheme of ['javascript:', 'data:', 'vbscript:', 'file:']) {
    if (lower.startsWith(scheme)) return i18n.t('validation.client.redirectUriForbiddenScheme', { scheme })
  }

  // The authorization response appends its own fragment (OIDC Core §3.1.2.1).
  if (value.includes('#')) return i18n.t('validation.client.redirectUriFragment')

  let url: URL
  try {
    url = new URL(value)
  } catch {
    return i18n.t('validation.client.redirectUriAbsolute')
  }

  if (url.username || url.password) return i18n.t('validation.client.redirectUriCredentials')

  const scheme = url.protocol.replace(':', '').toLowerCase()

  if (scheme === 'https') {
    return url.hostname ? null : i18n.t('validation.client.redirectUriHost')
  }

  if (scheme === 'http') {
    // Loopback only — plain http elsewhere exposes the authorization code.
    return LOOPBACK_HOSTS.has(url.hostname)
      ? null
      : i18n.t('validation.client.redirectUriHttps')
  }

  if (clientType !== 'mobile') {
    return i18n.t('validation.client.redirectUriMobileScheme', { scheme })
  }
  return REVERSE_DOMAIN_SCHEME.test(scheme)
    ? null
    : i18n.t('validation.client.redirectUriReverseDomain')
}

// ─── The form schema ────────────────────────────────────────────────────────

export const clientSchema = yup.object({
  name: yup
    .string()
    .required(lazyT('validation.client.nameRequired'))
    .min(3, lazyT('validation.client.nameMin', { min: 3 }))
    .max(50, lazyT('validation.client.nameMax', { max: 50 }))
    .matches(
      CLIENT_NAME_PATTERN,
      lazyT('validation.client.namePattern')
    ),
  displayName: yup
    .string()
    .required(lazyT('validation.client.displayNameRequired'))
    // Mirrors validation_client.go Length(8, 200).
    .min(8, lazyT('validation.client.displayNameMin', { min: 8 }))
    .max(200, lazyT('validation.client.displayNameMax', { max: 200 })),
  clientType: yup
    .string()
    .required(lazyT('validation.client.clientTypeRequired'))
    .oneOf(CLIENT_TYPES, lazyT('validation.client.clientTypeInvalid')),
  // Optional (TEN-014): the app's host. Tokens are issued by the platform, not
  // by this value, and sign-in works without it.
  domain: yup
    .string()
    .transform((v: string) => (v === '' ? undefined : v))
    .optional()
    .min(3, lazyT('validation.client.domainMin', { min: 3 }))
    // 253 and a host pattern, matching the column and clientDomainPattern.
    .max(253, lazyT('validation.client.domainMax', { max: 253 }))
    .matches(DOMAIN_PATTERN, lazyT('validation.client.domainPattern')),
  status: yup
    .string()
    .required(lazyT('validation.client.statusRequired'))
    .oneOf(['active', 'inactive'], lazyT('validation.client.statusInvalid')),
})

export type ClientFormData = yup.InferType<typeof clientSchema>

// ─── Cross-field OAuth rules ────────────────────────────────────────────────
//
// These fields are held in component state rather than react-hook-form, so they
// cannot be validated by the resolver above. They are validated here instead and
// called explicitly at submit, which keeps every rule in one file alongside the
// backend references — the alternative (rules scattered as ad-hoc checks in the
// submit handler) is how the FE and BE drifted apart in the first place.

export interface ClientOAuthConfigValues {
  clientType?: string
  tokenEndpointAuthMethod?: string
  grantTypes?: string[]
  allowedScopes?: string[]
  accessTokenTtl?: number
  refreshTokenTtl?: number
  sessionIdleTimeout?: number
  sessionAbsoluteTimeout?: number
  backchannelLogoutUri?: string
  backchannelLogoutSessionRequired?: boolean
  redirectUris?: string[]
  /** Inline JWK Set, as the operator typed it. Verified for shape, not for keys. */
  jwks?: string
  jwksUri?: string
}

/**
 * Returns a message per invalid field, or an empty object when the combination is
 * valid. Mirrors ValidateClientOAuthMatrix and the DB CHECK constraints, so the
 * operator sees the same verdict the server would give — before saving.
 */
export function validateClientOAuthConfig(
  v: ClientOAuthConfigValues
): Record<string, string> {
  const errors: Record<string, string> = {}
  const publicClient = isPublicClientType(v.clientType)
  const method = v.tokenEndpointAuthMethod
  const grants = v.grantTypes ?? []

  // "none" means no credential, which only a client incapable of holding one may
  // use — client_id is public, so anything else leaves the token endpoint open.
  if (method === 'none' && !publicClient) {
    errors.tokenEndpointAuthMethod = i18n.t('validation.client.authMethodNoneConfidential')
  }
  if (authMethodRequiresSecret(method) && publicClient) {
    errors.tokenEndpointAuthMethod = i18n.t('validation.client.authMethodSecretPublic')
  }
  if (!method) {
    errors.tokenEndpointAuthMethod = i18n.t('validation.client.authMethodRequired')
  }

  if (grants.length === 0) {
    errors.grantTypes = i18n.t('validation.client.grantTypesRequired')
  }
  if (grants.includes('client_credentials')) {
    if (publicClient) {
      errors.grantTypes = i18n.t('validation.client.clientCredentialsPublic')
    } else if (method === 'none') {
      errors.grantTypes = i18n.t('validation.client.clientCredentialsNone')
    }
    if ((v.allowedScopes?.length ?? 0) === 0) {
      errors.allowedScopes = i18n.t('validation.client.allowedScopesClientCredentials')
    }
  }
  // A wildcard scope ("*", "*:*") is refused by the server (ECO-019,
  // internal/client/client_matrix.go): resource servers read it as every permission.
  const wildcard = v.allowedScopes?.find((scope) => {
    const t = scope.trim()
    return t.includes('*') && t.replace(/^[*:]+|[*:]+$/g, '') === ''
  })
  if (wildcard !== undefined && !errors.allowedScopes) {
    errors.allowedScopes = i18n.t('validation.client.allowedScopesWildcard', { scope: wildcard })
  }
  if (grants.includes('authorization_code') && v.clientType === 'm2m') {
    errors.grantTypes = i18n.t('validation.client.authorizationCodeM2m')
  }

  // Mirrors chk_clients_token_ttl_order and chk_clients_session_timeout_order.
  if (v.accessTokenTtl != null && v.accessTokenTtl <= 0) {
    errors.accessTokenTtl = i18n.t('validation.client.accessTokenTtlPositive')
  }
  if (v.refreshTokenTtl != null && v.refreshTokenTtl <= 0) {
    errors.refreshTokenTtl = i18n.t('validation.client.refreshTokenTtlPositive')
  }
  if (
    v.accessTokenTtl != null &&
    v.refreshTokenTtl != null &&
    v.refreshTokenTtl < v.accessTokenTtl
  ) {
    errors.refreshTokenTtl = i18n.t('validation.client.refreshTokenTtlOrder')
  }
  if (
    v.sessionIdleTimeout != null &&
    v.sessionAbsoluteTimeout != null &&
    v.sessionAbsoluteTimeout < v.sessionIdleTimeout
  ) {
    errors.sessionAbsoluteTimeout = i18n.t('validation.client.sessionAbsoluteTimeoutOrder')
  }

  // A session requirement is meaningless without an endpoint to notify.
  if (v.backchannelLogoutSessionRequired && !v.backchannelLogoutUri?.trim()) {
    errors.backchannelLogoutSessionRequired = i18n.t('validation.client.backchannelLogoutUriRequired')
  }

  // Redirect URIs follow per-type rules: a mobile app may use a private-use
  // scheme or an ephemeral loopback port; a browser client must use https.
  for (const uri of v.redirectUris ?? []) {
    if (!uri.trim()) continue
    const reason = validateRedirectUri(v.clientType, uri)
    if (reason) {
      errors.redirectUris = reason
      break
    }
  }

  Object.assign(errors, validateClientKeys(v))

  // Deliberately NOT enforced here: "an authorization_code client must have at
  // least one redirect URI". It is true at runtime — MatchClientRedirectURI fails
  // closed with "no redirect URIs registered" — but the form creates URIs in a
  // second step after the client exists, so blocking creation on it would make a
  // legitimate two-phase workflow impossible. What matters for security is the
  // FORMAT of any URI that is provided, which is enforced above.

  return errors
}

/**
 * Private-key components that must never be pasted into a JWKS. A JWK Set is the
 * client's PUBLIC keys; a private component means the operator is handing us the
 * signing key, which the server rejects and which would be a credential leak.
 */
const JWK_PRIVATE_COMPONENTS = ['d', 'p', 'q', 'dp', 'dq', 'qi', 'k'] as const

/**
 * Mirrors validateAdvancedClientConfig and the private_key_jwt arm of
 * ValidateClientOAuthMatrix. Without registered keys the token endpoint rejects
 * every client assertion, so a private_key_jwt client saved without them can never
 * authenticate — the server refuses the write, and this reports it before the round
 * trip.
 */
export function validateClientKeys(v: ClientOAuthConfigValues): Record<string, string> {
  const errors: Record<string, string> = {}
  const jwks = v.jwks?.trim() ?? ''
  const jwksUri = v.jwksUri?.trim() ?? ''

  // RFC 7591 §2 — with both set, which source verifies an assertion depends on
  // lookup order rather than on intent.
  if (jwks && jwksUri) {
    errors.jwks = i18n.t('validation.client.jwksBoth')
    return errors
  }

  if (v.tokenEndpointAuthMethod === 'private_key_jwt' && !jwks && !jwksUri) {
    errors.jwks = i18n.t('validation.client.jwksRequired')
    return errors
  }

  if (jwks) {
    const reason = describeInvalidJwks(jwks)
    if (reason) errors.jwks = reason
  }

  if (jwksUri) {
    const reason = describeInvalidJwksUri(jwksUri)
    if (reason) errors.jwksUri = reason
  }

  return errors
}

function describeInvalidJwks(raw: string): string | null {
  let parsed: unknown
  try {
    parsed = JSON.parse(raw)
  } catch {
    return i18n.t('validation.client.jwksJson')
  }
  if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) {
    return i18n.t('validation.client.jwksObject')
  }
  const keys = (parsed as { keys?: unknown }).keys
  if (!Array.isArray(keys) || keys.length === 0) {
    return i18n.t('validation.client.jwksKeys')
  }
  for (const [index, key] of keys.entries()) {
    if (typeof key !== 'object' || key === null || Array.isArray(key)) {
      return i18n.t('validation.client.jwksKeyObject', { index })
    }
    const jwk = key as Record<string, unknown>
    if (typeof jwk.kty !== 'string' || !jwk.kty.trim()) {
      return i18n.t('validation.client.jwksKeyKty', { index })
    }
    const priv = JWK_PRIVATE_COMPONENTS.find((component) => component in jwk)
    if (priv) {
      return i18n.t('validation.client.jwksKeyPrivate', { index, component: priv })
    }
  }
  return null
}

function describeInvalidJwksUri(raw: string): string | null {
  let url: URL
  try {
    url = new URL(raw)
  } catch {
    return i18n.t('validation.client.jwksUriAbsolute')
  }
  // The keys it serves decide whether an assertion is accepted, so the fetch must
  // be authenticated and tamper-proof.
  if (url.protocol !== 'https:') {
    return i18n.t('validation.client.jwksUriHttps')
  }
  if (url.hash) {
    return i18n.t('validation.client.jwksUriFragment')
  }
  if (raw.length > 2048) {
    return i18n.t('validation.client.jwksUriMax', { max: 2048 })
  }
  return null
}
