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
import { getClientTypeCapability } from '@/pages/clients/form/clientTypeConfig'
import { minChars, maxChars } from './stringLength'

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
//
// One schema for the whole client form (UIX-016): the identity fields, and the
// OAuth, token, key, logout and session settings whose cross-field rules mirror
// ValidateClientOAuthMatrix and the DB CHECK constraints. Where a field has more
// than one rule, the first failing one is shown, so the rules are declared in the
// order of precedence the server's messages have.
//
// Deliberately NOT enforced: "an authorization_code client must have at least
// one redirect URI". It is true at runtime (MatchClientRedirectURI fails closed),
// but the form saves URIs in a second step after the client exists, so blocking
// creation on it would make that workflow impossible. What matters for security
// is the FORMAT of any URI that is provided, which is enforced below.

/** Scopes as the operator typed them: comma- or space-separated. */
const scopeList = (raw: string): string[] =>
  raw.split(/[\s,]+/).map((scope) => scope.trim()).filter(Boolean)

/** An optional seconds field: blank means "inherit the tenant policy". */
export const optionalSeconds = (raw: string): number | null =>
  raw.trim() === '' ? null : Number(raw)

// The server's limits (validation_client_lifetimes.go).
const MONTH_IN_SECONDS = 2_592_000
const YEAR_IN_SECONDS = 31_536_000

const isBlankOrSeconds = (raw: string) => {
  const seconds = optionalSeconds(raw)
  return seconds === null || (Number.isInteger(seconds) && seconds >= 1 && seconds <= YEAR_IN_SECONDS)
}

/** A repeatable URI list (redirect, logout, web origins). */
const uriListSchema = yup.array(yup.object({ uri: yup.string().defined() })).defined()

export const clientSchema = yup.object({
  name: yup
    .string()
    .required(lazyT('validation.client.nameRequired'))
    .test(minChars(3, lazyT('validation.client.nameMin', { min: 3 })))
    .test(maxChars(50, lazyT('validation.client.nameMax', { max: 50 })))
    .matches(
      CLIENT_NAME_PATTERN,
      lazyT('validation.client.namePattern')
    ),
  displayName: yup
    .string()
    // Trim first: a display name of blanks is empty (TEN-028).
    .trim()
    .required(lazyT('validation.client.displayNameRequired'))
    // Mirrors validation_client.go Length(2, 200).
    .test(minChars(2, lazyT('validation.client.displayNameMin', { min: 2 })))
    .test(maxChars(200, lazyT('validation.client.displayNameMax', { max: 200 }))),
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
    .test(minChars(3, lazyT('validation.client.domainMin', { min: 3 })))
    // 253 and a host pattern, matching the column and clientDomainPattern.
    .test(maxChars(253, lazyT('validation.client.domainMax', { max: 253 })))
    .matches(DOMAIN_PATTERN, lazyT('validation.client.domainPattern')),
  // An uploaded picture or an address; the server checks it (UIX-386).
  logoUri: yup.string().defined(),
  status: yup
    .string()
    .required(lazyT('validation.client.statusRequired'))
    .oneOf(['active', 'inactive'], lazyT('validation.client.statusInvalid')),

  // ── OAuth flow ──
  grantTypes: yup
    .array(yup.string().defined())
    .defined()
    .test('authorization-code-m2m', lazyT('validation.client.authorizationCodeM2m'), function (grants) {
      return !(grants.includes('authorization_code') && this.parent.clientType === 'm2m')
    })
    .test('client-credentials-public', lazyT('validation.client.clientCredentialsPublic'), function (grants) {
      return !(grants.includes('client_credentials') && isPublicClientType(this.parent.clientType))
    })
    // "none" would let anyone holding the public client ID mint tokens.
    .test('client-credentials-none', lazyT('validation.client.clientCredentialsNone'), function (grants) {
      return !(
        grants.includes('client_credentials') &&
        !isPublicClientType(this.parent.clientType) &&
        this.parent.tokenEndpointAuthMethod === 'none'
      )
    })
    .min(1, lazyT('validation.client.grantTypesRequired')),
  responseTypes: yup
    .array(yup.string().defined())
    .defined()
    .test('response-types-required', lazyT('validation.client.responseTypesRequired'), function (types) {
      return !getClientTypeCapability(this.parent.clientType).showResponseTypes || types.length > 0
    }),
  tokenEndpointAuthMethod: yup
    .string()
    .defined()
    .required(lazyT('validation.client.authMethodRequired'))
    // client_id is public, so "none" on a confidential client leaves the token endpoint open.
    .test('none-confidential', lazyT('validation.client.authMethodNoneConfidential'), function (method) {
      return !(method === 'none' && !isPublicClientType(this.parent.clientType))
    })
    .test('secret-public', lazyT('validation.client.authMethodSecretPublic'), function (method) {
      return !(authMethodRequiresSecret(method) && isPublicClientType(this.parent.clientType))
    }),
  allowedScopes: yup
    .string()
    .defined()
    .test('client-credentials-scopes', lazyT('validation.client.allowedScopesClientCredentials'), function (raw) {
      return !(this.parent.grantTypes?.includes('client_credentials') && scopeList(raw).length === 0)
    })
    // A wildcard scope ("*", "*:*") is refused by the server (ECO-019,
    // internal/client/client_matrix.go): resource servers read it as every permission.
    .test('no-wildcard', function (raw) {
      const wildcard = scopeList(raw).find((scope) => scope.includes('*') && scope.replace(/^[*:]+|[*:]+$/g, '') === '')
      return wildcard === undefined ||
        this.createError({ message: i18n.t('validation.client.allowedScopesWildcard', { scope: wildcard }) })
    }),
  requireConsent: yup.boolean().defined(),
  pkceRequired: yup.boolean().defined(),
  allowRegistration: yup.boolean().defined(),
  allowMagicLink: yup.boolean().defined(),
  brandingId: yup.string().defined(),

  // ── Tokens (chk_clients_token_ttl_order) ──
  accessTokenLifetime: yup
    .number()
    .integer(lazyT('validation.number.wholeNumber'))
    .defined()
    .moreThan(0, lazyT('validation.client.accessTokenTtlPositive'))
    .max(MONTH_IN_SECONDS, lazyT('validation.client.accessTokenTtlMax', { max: MONTH_IN_SECONDS })),
  refreshTokenLifetime: yup
    .number()
    .integer(lazyT('validation.number.wholeNumber'))
    .defined()
    // A refresh token shorter than the access token can never be used.
    .test('refresh-after-access', lazyT('validation.client.refreshTokenTtlOrder'), function (ttl) {
      return ttl >= this.parent.accessTokenLifetime
    })
    .moreThan(0, lazyT('validation.client.refreshTokenTtlPositive'))
    .max(YEAR_IN_SECONDS, lazyT('validation.client.refreshTokenTtlMax', { max: YEAR_IN_SECONDS })),

  // ── Keys (validateAdvancedClientConfig, the private_key_jwt arm of the matrix) ──
  jwks: yup
    .string()
    .defined()
    // RFC 7591 §2: with both set, which source verifies an assertion depends on
    // lookup order rather than on intent.
    .test('one-key-source', lazyT('validation.client.jwksBoth'), function (jwks) {
      return !(jwks.trim() && this.parent.jwksUri.trim())
    })
    // Without keys the token endpoint rejects every client assertion.
    .test('keys-for-private-key-jwt', lazyT('validation.client.jwksRequired'), function (jwks) {
      return this.parent.tokenEndpointAuthMethod !== 'private_key_jwt' || !!jwks.trim() || !!this.parent.jwksUri.trim()
    })
    .test('jwks-shape', function (jwks) {
      const reason = jwks.trim() ? describeInvalidJwks(jwks.trim()) : null
      return reason === null || this.createError({ message: reason })
    }),
  jwksUri: yup
    .string()
    .defined()
    .test('jwks-uri', function (raw) {
      // Both sources set is reported on the JWK Set alone.
      const uri = raw.trim()
      const reason = uri && !this.parent.jwks.trim() ? describeInvalidJwksUri(uri) : null
      return reason === null || this.createError({ message: reason })
    }),

  // ── Service identity, token binding and logout ──
  serviceId: yup.string().defined(),
  dpopRequired: yup.boolean().defined(),
  backchannelLogoutUri: yup.string().defined(),
  // A session requirement is meaningless without an endpoint to notify.
  backchannelLogoutSessionRequired: yup
    .boolean()
    .defined()
    .test('needs-backchannel-uri', lazyT('validation.client.backchannelLogoutUriRequired'), function (required) {
      return !required || !!this.parent.backchannelLogoutUri.trim()
    }),
  frontchannelLogoutUri: yup.string().defined(),

  // ── Step-up and session overrides (chk_clients_session_timeout_order) ──
  requiredAcr: yup.string().defined(),
  idTokenAlg: yup.string().defined(),
  sessionIdleTimeout: yup
    .string()
    .defined()
    .test('seconds', lazyT('validation.client.sessionIdleTimeoutNumber'), isBlankOrSeconds),
  sessionAbsoluteTimeout: yup
    .string()
    .defined()
    .test('seconds', lazyT('validation.client.sessionAbsoluteTimeoutNumber'), isBlankOrSeconds)
    .test('absolute-after-idle', lazyT('validation.client.sessionAbsoluteTimeoutOrder'), function (raw) {
      const idle = optionalSeconds(this.parent.sessionIdleTimeout)
      const absolute = optionalSeconds(raw)
      return idle === null || absolute === null || Number.isNaN(idle) || absolute >= idle
    }),

  // ── Application URIs ──
  // Redirect URIs follow per-type rules: a mobile app may use a private-use
  // scheme or an ephemeral loopback port; a browser client must use https.
  redirectUris: uriListSchema.test('redirect-uris', function (entries) {
    const clientType = this.parent.clientType
    if (!getClientTypeCapability(clientType).showRedirectUris) return true
    for (const { uri } of entries) {
      const reason = uri.trim() ? validateRedirectUri(clientType, uri) : null
      if (reason) return this.createError({ message: reason })
    }
    return true
  }),
  allowedLogoutUrls: uriListSchema,
  corsAllowedOrigins: uriListSchema,
})

export type ClientFormData = yup.InferType<typeof clientSchema>

/**
 * Private-key components that must never be pasted into a JWKS. A JWK Set is the
 * client's PUBLIC keys; a private component means the operator is handing us the
 * signing key, which the server rejects and which would be a credential leak.
 */
const JWK_PRIVATE_COMPONENTS = ['d', 'p', 'q', 'dp', 'dq', 'qi', 'k'] as const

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
