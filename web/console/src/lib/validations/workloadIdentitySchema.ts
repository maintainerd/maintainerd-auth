/**
 * Workload identity federation validation.
 *
 * Mirrors the backend rules in
 * `internal/federation/validation_workload_identity_federation.go` so the operator
 * sees the same verdict here that the server would give — before a round trip that
 * includes a live OIDC discovery probe of the issuer.
 *
 * The security-relevant rules are `subject_pattern` breadth and the
 * `attribute_mapping` destination names; both are explained where they are defined.
 */

import * as yup from "yup"
import i18n, { lazyT } from "@/i18n"
import { maxChars } from './stringLength'

/** Backend column limits (see migration 028). */
export const WORKLOAD_LIMITS = {
  name: 100,
  description: 2000,
  issuerUrl: 512,
  audience: 512,
  subjectClaim: 100,
  subjectPattern: 512,
  scope: 128,
} as const

/**
 * Claim names the token issuer owns. A mapping that writes one of these forges the
 * token's own identity: `sub` + `client_id` decide which user, tenant and roles the
 * request resolves to, and `svc` is the service principal the gRPC surface
 * authorizes on. The server drops them at issuance and refuses them on write; this
 * refuses them before the request so the operator gets a field error.
 *
 * Keep in sync with `internal/platform/jwt/reserved_claims.go`.
 */
export const RESERVED_CLAIM_NAMES: readonly string[] = [
  "iss", "sub", "aud", "exp", "nbf", "iat", "jti",
  "azp", "nonce", "acr", "amr", "auth_time",
  "at_hash", "c_hash", "s_hash",
  "scope", "scp", "client_id", "sub_type",
  "tenant_id", "permissions", "roles", "sid",
  "cnf",
  "svc", "provider_id", "token_type", "act", "token_use",
]

export const isReservedClaimName = (name: string): boolean =>
  RESERVED_CLAIM_NAMES.includes(name.trim().toLowerCase())

/** A mapped destination claim name must be a plain lowercase identifier. */
const CLAIM_NAME_PATTERN = /^[a-z][a-z0-9_]{0,63}$/

/** Matches the backend's minSubjectPatternLiterals. */
const MIN_SUBJECT_PATTERN_LITERALS = 6

/** Matches the backend's maxAttributeMappingEntries. */
export const MAX_ATTRIBUTE_MAPPING_ENTRIES = 16

/**
 * Validates an issuer URL: absolute https with a host, no trailing slash.
 *
 * Deliberately NOT reusing `isHttpsUrl` from ./regex — that helper permits
 * `http://localhost`, which this backend rule rejects outright, so reusing it would
 * accept a value the server refuses. The trailing-slash rule matches a DB CHECK:
 * OIDC discovery compares the issuer byte-for-byte, so a stored trailing slash can
 * only ever produce a federation that never matches.
 */
export function validateIssuerUrl(raw: string): string | null {
  const value = raw.trim()
  if (!value) return i18n.t('validation.workloadIdentity.issuerUrlRequired')
  if (value.length > WORKLOAD_LIMITS.issuerUrl) {
    return i18n.t('validation.workloadIdentity.issuerUrlMax', { max: WORKLOAD_LIMITS.issuerUrl })
  }
  let url: URL
  try {
    url = new URL(value)
  } catch {
    return i18n.t('validation.workloadIdentity.issuerUrlAbsolute')
  }
  if (url.protocol !== "https:") {
    return i18n.t('validation.workloadIdentity.issuerUrlHttps')
  }
  if (!url.host) return i18n.t('validation.workloadIdentity.issuerUrlHost')
  if (value.endsWith("/")) {
    return i18n.t('validation.workloadIdentity.issuerUrlTrailingSlash')
  }
  return null
}

/**
 * Validates subject-pattern breadth.
 *
 * `subject_pattern` is the ONLY thing that distinguishes one workload from another on
 * a shared issuer. Public issuers like token.actions.githubusercontent.com will issue
 * a token to anyone, and the audience is chosen by the requesting workflow — so an
 * unanchored pattern lets any workload on that issuer exchange its token for this
 * tenant's access token, with no client credentials.
 */
export function validateSubjectPattern(raw: string): string | null {
  const pattern = raw.trim()
  if (!pattern) return i18n.t('validation.workloadIdentity.subjectPatternRequired')
  if (pattern.length > WORKLOAD_LIMITS.subjectPattern) {
    return i18n.t('validation.workloadIdentity.subjectPatternMax', { max: WORKLOAD_LIMITS.subjectPattern })
  }
  // An exact pattern is always safe, however short.
  if (!/[*?]/.test(pattern)) return null

  if (pattern.startsWith("*") || pattern.startsWith("?")) {
    return i18n.t('validation.workloadIdentity.subjectPatternLeadingWildcard')
  }
  const literals = pattern.replace(/[*?]/g, "").length
  if (literals < MIN_SUBJECT_PATTERN_LITERALS) {
    return i18n.t('validation.workloadIdentity.subjectPatternTooBroad')
  }
  return null
}

/**
 * Validates the external-claim → token-claim mapping.
 *
 * The VALUES are destination claim names in the issued token, which is why a
 * reserved value is refused rather than silently ignored.
 */
export function validateAttributeMapping(
  mapping: Record<string, string>,
): string | null {
  const entries = Object.entries(mapping)
  if (entries.length === 0) return null
  if (entries.length > MAX_ATTRIBUTE_MAPPING_ENTRIES) {
    return i18n.t('validation.workloadIdentity.attributeMappingMaxEntries', { max: MAX_ATTRIBUTE_MAPPING_ENTRIES })
  }
  for (const [externalClaim, internalClaim] of entries) {
    const external = externalClaim.trim()
    const internal = internalClaim.trim()
    if (!external) return i18n.t('validation.workloadIdentity.attributeMappingEmptyKey')
    if (external.length > 128) {
      return i18n.t('validation.workloadIdentity.attributeMappingKeyMax', { max: 128 })
    }
    if (!internal) {
      return i18n.t('validation.workloadIdentity.attributeMappingNoTarget', { claim: external })
    }
    if (isReservedClaimName(internal)) {
      return i18n.t('validation.workloadIdentity.attributeMappingReserved', { claim: internal })
    }
    if (!CLAIM_NAME_PATTERN.test(internal)) {
      return i18n.t('validation.workloadIdentity.attributeMappingInvalidClaim', { claim: internal })
    }
  }
  return null
}

/** Splits the comma/space separated scope input into a normalized list. */
export function parseAllowedScopes(raw?: string | null): string[] {
  if (!raw) return []
  return raw
    .split(/[\s,]+/)
    .map((scope) => scope.trim())
    .filter(Boolean)
}

export function validateAllowedScopes(scopes: string[]): string | null {
  for (const scope of scopes) {
    if (scope.length > WORKLOAD_LIMITS.scope) {
      return i18n.t('validation.workloadIdentity.allowedScopesMax', { max: WORKLOAD_LIMITS.scope })
    }
  }
  return null
}

/**
 * The react-hook-form schema. `attribute_mapping` is deliberately absent: it is
 * edited with the shared metadata editor (structured key/value rows), so an
 * unparseable state is impossible by construction and its rules run in
 * validateAttributeMapping at submit time.
 */
export const workloadIdentitySchema = yup.object({
  // Required only: the value comes from a select of real clients, and yup's .uuid()
  // enforces the RFC 4122 version/variant nibbles, which would reject legitimate
  // UUIDs the server accepts (the backend uses a plain is.UUID check).
  client_id: yup.string().required(lazyT("validation.workloadIdentity.clientIdRequired")),
  name: yup
    .string()
    .required(lazyT("validation.workloadIdentity.nameRequired"))
    .test(maxChars(WORKLOAD_LIMITS.name, lazyT("validation.workloadIdentity.nameMax", { max: WORKLOAD_LIMITS.name }))),
  description: yup
    .string()
    .default("")
    .test(maxChars(
      WORKLOAD_LIMITS.description,
      lazyT("validation.workloadIdentity.descriptionMax", { max: WORKLOAD_LIMITS.description }),
    )),
  issuer_url: yup
    .string()
    .required(lazyT("validation.workloadIdentity.issuerUrlRequired"))
    .test("issuer-url", ({ value }) => validateIssuerUrl(String(value ?? "")) ?? "", (value) =>
      validateIssuerUrl(String(value ?? "")) === null,
    ),
  audience: yup
    .string()
    .required(lazyT("validation.workloadIdentity.audienceRequired"))
    .test(maxChars(
      WORKLOAD_LIMITS.audience,
      lazyT("validation.workloadIdentity.audienceMax", { max: WORKLOAD_LIMITS.audience }),
    )),
  subject_claim: yup
    .string()
    .default("sub")
    .test(maxChars(
      WORKLOAD_LIMITS.subjectClaim,
      lazyT("validation.workloadIdentity.subjectClaimMax", { max: WORKLOAD_LIMITS.subjectClaim }),
    )),
  subject_pattern: yup
    .string()
    .required(lazyT("validation.workloadIdentity.subjectPatternRequired"))
    .test(
      "subject-pattern",
      ({ value }) => validateSubjectPattern(String(value ?? "")) ?? "",
      (value) => validateSubjectPattern(String(value ?? "")) === null,
    ),
  allowed_scopes: yup
    .string()
    .default("")
    .test(
      "allowed-scopes",
      ({ value }) => validateAllowedScopes(parseAllowedScopes(String(value ?? ""))) ?? "",
      (value) => validateAllowedScopes(parseAllowedScopes(String(value ?? ""))) === null,
    ),
  is_active: yup.boolean().default(true),
})

export type WorkloadIdentityFormData = yup.InferType<typeof workloadIdentitySchema>
